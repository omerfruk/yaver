package tailnet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

const (
	yardimciKipOrtamDegiskeni      = "YAVER_TAILNET_YARDIMCI"
	yardimciTorunPidOrtamDegiskeni = "YAVER_TAILNET_TORUN_PID_DOSYASI"
)

// TestMain, gerçek süreç testleri için test ikilisinin sahte CLI olarak çalışmasını sağlar.
func TestMain(m *testing.M) {
	if kip := os.Getenv(yardimciKipOrtamDegiskeni); kip != "" {
		os.Exit(yardimciCalistir(kip))
	}
	os.Exit(m.Run())
}

func yardimciCalistir(kip string) int {
	switch kip {
	case "ortam":
		fmt.Printf("TAILSCALE_BE_CLI=%s\n", os.Getenv("TAILSCALE_BE_CLI"))
		fmt.Printf("LC_ALL=%s\n", os.Getenv("LC_ALL"))
		fmt.Printf("TZ=%s\n", os.Getenv("TZ"))
		return 0

	case "sigterm-uy":
		sinyalCh := make(chan os.Signal, 1)
		signal.Notify(sinyalCh, syscall.SIGTERM)
		fmt.Printf("PID=%d\n", os.Getpid())
		<-sinyalCh
		return 0

	case "sigterm-yoksay":
		sinyalCh := make(chan os.Signal, 4)
		signal.Notify(sinyalCh, syscall.SIGTERM)
		fmt.Printf("PID=%d\n", os.Getpid())
		// SIGKILL gelene kadar bekler; gelen SIGTERM sinyallerini yutar.
		for {
			<-sinyalCh
		}

	case "akis-kapat-sigterm-yoksay":
		sinyalCh := make(chan os.Signal, 4)
		signal.Notify(sinyalCh, syscall.SIGTERM)
		fmt.Printf("PID=%d\n", os.Getpid())
		// Standart çıktı ve hata borularını kapatıp yaşamayı sürdürür.
		_ = syscall.Close(1)
		_ = syscall.Close(2)
		for {
			<-sinyalCh
		}

	case "torun-asili":
		ikili, err := os.Executable()
		if err != nil {
			return 2
		}
		torun := exec.Command(ikili)
		torun.Env = append(os.Environ(), yardimciKipOrtamDegiskeni+"=torun-uyku")
		// Torun süreç aynı stdout/stderr borularını miras alır.
		torun.Stdout = os.Stdout
		torun.Stderr = os.Stderr
		if err := torun.Start(); err != nil {
			return 3
		}
		if dosya := os.Getenv(yardimciTorunPidOrtamDegiskeni); dosya != "" {
			_ = os.WriteFile(dosya, []byte(strconv.Itoa(torun.Process.Pid)+"\n"), 0o600)
		}
		time.Sleep(60 * time.Second)
		return 0

	case "torun-uyku":
		time.Sleep(60 * time.Second)
		return 0

	case "ps-hedef":
		sinyalCh := make(chan os.Signal, 1)
		signal.Notify(sinyalCh, syscall.SIGTERM)
		fmt.Println("HAZIR")
		<-sinyalCh
		return 0

	default:
		return 99
	}
}

const testCLIYolu = "/Applications/Tailscale.app/Contents/MacOS/Tailscale"

func hizliSureler() sureler {
	return sureler{
		durumKomutu:             200 * time.Millisecond,
		serveStatusKomutu:       200 * time.Millisecond,
		psKomutu:                200 * time.Millisecond,
		kapiKontrolAraligi:      5 * time.Millisecond,
		yoklamaBaslangic:        5 * time.Millisecond,
		yoklamaAzami:            20 * time.Millisecond,
		acilisZamanAsimi:        120 * time.Millisecond,
		etagBekleme:             5 * time.Millisecond,
		sertifikaBaglanti:       50 * time.Millisecond,
		sertifikaToplam:         200 * time.Millisecond,
		sigtermBekleme:          40 * time.Millisecond,
		sigkillBekleme:          40 * time.Millisecond,
		kapanisDogrulamaAraligi: 5 * time.Millisecond,
		kapanisDogrulamaToplam:  60 * time.Millisecond,
		artikYoklamaAraligi:     5 * time.Millisecond,
		artikSigtermBekleme:     30 * time.Millisecond,
		artikSigkillBekleme:     30 * time.Millisecond,
	}
}

type sahteSaat struct {
	kilit sync.Mutex
	an    time.Time
}

func yeniSahteSaat(t time.Time) *sahteSaat {
	return &sahteSaat{an: t}
}

func (s *sahteSaat) simdi() time.Time {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.an
}

func (s *sahteSaat) ilerlet(d time.Duration) {
	s.kilit.Lock()
	s.an = s.an.Add(d)
	s.kilit.Unlock()
}

type komutKaydi struct {
	yol        string
	argumanlar []string
}

type sinyalKaydi struct {
	pid    int
	sinyal syscall.Signal
}

type sahteCalistirici struct {
	kilit sync.Mutex

	calistirCagrilari []komutKaydi
	baslatCagrilari   []komutKaydi
	sinyalCagrilari   []sinyalKaydi

	durumIslevi       func(ctx context.Context) ([]byte, error)
	serveStatusIslevi func(ctx context.Context) ([]byte, error)
	psIslevi          func(ctx context.Context) ([]byte, error)
	baslatIslevi      func(yol string, argumanlar []string) (Surec, error)
}

func (sc *sahteCalistirici) Calistir(ctx context.Context, yol string, argumanlar ...string) ([]byte, error) {
	sc.kilit.Lock()
	sc.calistirCagrilari = append(sc.calistirCagrilari, komutKaydi{
		yol:        yol,
		argumanlar: slices.Clone(argumanlar),
	})
	durumFn := sc.durumIslevi
	serveStatusFn := sc.serveStatusIslevi
	psFn := sc.psIslevi
	sc.kilit.Unlock()

	if yol == psKomutYolu {
		// -ww olmadan komut satırı kesilir ve kendi sürecimizi tanıyamayız.
		if !slices.Equal(argumanlar, []string{"-axww", "-o", "pid=,ppid=,pgid=,uid=,lstart=,command="}) {
			return nil, fmt.Errorf("beklenmeyen ps argümanları: %v", argumanlar)
		}
		if psFn != nil {
			return psFn(ctx)
		}
		return nil, errors.New("sahte ps işlevi tanımlı değil")
	}
	if len(argumanlar) == 2 && argumanlar[0] == "status" && argumanlar[1] == "--json" {
		if durumFn != nil {
			return durumFn(ctx)
		}
		return []byte(ornekCalisanDurumJSON), nil
	}
	if len(argumanlar) == 3 && argumanlar[0] == "serve" && argumanlar[1] == "status" && argumanlar[2] == "--json" {
		if serveStatusFn != nil {
			return serveStatusFn(ctx)
		}
		return []byte(`{}`), nil
	}
	return nil, fmt.Errorf("beklenmeyen komut: %s %v", yol, argumanlar)
}

func (sc *sahteCalistirici) Baslat(yol string, argumanlar ...string) (Surec, error) {
	sc.kilit.Lock()
	sc.baslatCagrilari = append(sc.baslatCagrilari, komutKaydi{
		yol:        yol,
		argumanlar: slices.Clone(argumanlar),
	})
	fn := sc.baslatIslevi
	sc.kilit.Unlock()

	if fn != nil {
		return fn(yol, argumanlar)
	}
	return yeniSahteSurec(4242, false), nil
}

func (sc *sahteCalistirici) SinyalYolla(pid int, sinyal syscall.Signal) error {
	sc.kilit.Lock()
	sc.sinyalCagrilari = append(sc.sinyalCagrilari, sinyalKaydi{pid: pid, sinyal: sinyal})
	sc.kilit.Unlock()
	return nil
}

func (sc *sahteCalistirici) baslatSayisi() int {
	sc.kilit.Lock()
	defer sc.kilit.Unlock()
	return len(sc.baslatCagrilari)
}

func (sc *sahteCalistirici) offKullanilmadiginiDogrula(t *testing.T) {
	t.Helper()
	sc.kilit.Lock()
	defer sc.kilit.Unlock()
	for _, k := range sc.calistirCagrilari {
		for _, a := range k.argumanlar {
			if strings.EqualFold(a, "off") {
				t.Fatalf("off argümanı kullanıldı: %s %v", k.yol, k.argumanlar)
			}
		}
	}
	for _, k := range sc.baslatCagrilari {
		for _, a := range k.argumanlar {
			if strings.EqualFold(a, "off") {
				t.Fatalf("off argümanı kullanıldı: %s %v", k.yol, k.argumanlar)
			}
		}
	}
}

type sahteSurec struct {
	pid           int
	sigtermYoksay bool
	sigkillYoksay bool

	stdoutOku *io.PipeReader
	stdoutYaz *io.PipeWriter
	stderrOku *io.PipeReader
	stderrYaz *io.PipeWriter

	bitirCh    chan struct{}
	bekleBitti chan struct{}

	kilit       sync.Mutex
	sinyaller   []syscall.Signal
	kapandi     bool
	cikisHatasi error
	bekleSayisi int
}

func yeniSahteSurec(pid int, sigtermYoksay bool) *sahteSurec {
	outR, outW := io.Pipe()
	errR, errW := io.Pipe()
	return &sahteSurec{
		pid:           pid,
		sigtermYoksay: sigtermYoksay,
		stdoutOku:     outR,
		stdoutYaz:     outW,
		stderrOku:     errR,
		stderrYaz:     errW,
		bitirCh:       make(chan struct{}),
		bekleBitti:    make(chan struct{}),
	}
}

func (s *sahteSurec) Pid() int          { return s.pid }
func (s *sahteSurec) Stdout() io.Reader { return s.stdoutOku }
func (s *sahteSurec) Stderr() io.Reader { return s.stderrOku }

func (s *sahteSurec) stdoutSatirYaz(satir string) {
	_, _ = io.WriteString(s.stdoutYaz, satir+"\n")
}

func (s *sahteSurec) stderrSatirYaz(satir string) {
	_, _ = io.WriteString(s.stderrYaz, satir+"\n")
}

func (s *sahteSurec) kapandiMi() bool {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.kapandi
}

func (s *sahteSurec) bitir(err error) {
	s.kilit.Lock()
	if s.kapandi {
		s.kilit.Unlock()
		return
	}
	s.kapandi = true
	s.cikisHatasi = err
	s.kilit.Unlock()

	_ = s.stdoutYaz.Close()
	_ = s.stderrYaz.Close()
	close(s.bitirCh)
}

func (s *sahteSurec) Bekle() error {
	s.kilit.Lock()
	s.bekleSayisi++
	ilkCagri := s.bekleSayisi == 1
	s.kilit.Unlock()

	<-s.bitirCh
	s.kilit.Lock()
	err := s.cikisHatasi
	s.kilit.Unlock()
	if ilkCagri {
		close(s.bekleBitti)
	}
	return err
}

func (s *sahteSurec) bekleSayisiDogrula(t *testing.T) {
	t.Helper()
	<-s.bekleBitti
	s.kilit.Lock()
	sayi := s.bekleSayisi
	s.kilit.Unlock()
	if sayi != 1 {
		t.Errorf("süreç %d için Bekle 1 kez çağrılmalıydı, alınan: %d", s.pid, sayi)
	}
}

func (s *sahteSurec) Sinyal(sinyal syscall.Signal) error {
	s.kilit.Lock()
	s.sinyaller = append(s.sinyaller, sinyal)
	kapandi := s.kapandi
	sigtermYoksay := s.sigtermYoksay
	sigkillYoksay := s.sigkillYoksay
	s.kilit.Unlock()

	if kapandi {
		return os.ErrProcessDone
	}
	if sinyal == syscall.SIGTERM && !sigtermYoksay {
		s.bitir(&KomutHatasi{Kod: -1, Err: errors.New("SIGTERM ile sonlandı")})
	}
	if sinyal == syscall.SIGKILL && !sigkillYoksay {
		s.bitir(&KomutHatasi{Kod: -1, Err: errors.New("SIGKILL ile sonlandı")})
	}
	return nil
}

func (s *sahteSurec) alinanSinyaller() []syscall.Signal {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return slices.Clone(s.sinyaller)
}

type olayToplayici struct {
	ch chan ServeOlayi
}

func yeniOlayToplayici() *olayToplayici {
	return &olayToplayici{ch: make(chan ServeOlayi, 32)}
}

func (o *olayToplayici) bildir(olay ServeOlayi) {
	o.ch <- olay
}

func (o *olayToplayici) sonraki(t *testing.T) ServeOlayi {
	t.Helper()
	select {
	case olay := <-o.ch:
		return olay
	case <-time.After(2 * time.Second):
		t.Fatalf("beklenen serve olayı zamanında gelmedi")
		return ServeOlayi{}
	}
}

func (o *olayToplayici) olayYok(t *testing.T, bekleme time.Duration) {
	t.Helper()
	select {
	case olay := <-o.ch:
		t.Fatalf("beklenmeyen serve olayı geldi: %+v", olay)
	case <-time.After(bekleme):
	}
}

// yeniServeDuzeni, Baslat çağrılınca kapıyı otomatik açık gösteren ve süreç bitince
// kapalı gösteren ortak test düzeneğini kurar.
func yeniServeDuzeni(t *testing.T, surecler ...*sahteSurec) (*Istemci, *sahteCalistirici, string) {
	t.Helper()
	klasor := t.TempDir()

	var baslatSayaci atomic.Int32
	var aktifSurec atomic.Pointer[sahteSurec]
	var baslatilanKilit sync.Mutex
	var baslatilanlar []*sahteSurec

	sc := &sahteCalistirici{}
	sc.serveStatusIslevi = func(context.Context) ([]byte, error) {
		s := aktifSurec.Load()
		if s != nil && !s.kapandiMi() {
			return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
		}
		return []byte(`{}`), nil
	}
	sc.baslatIslevi = func(string, []string) (Surec, error) {
		idx := int(baslatSayaci.Add(1)) - 1
		var s *sahteSurec
		if idx < len(surecler) {
			s = surecler[idx]
		} else {
			s = yeniSahteSurec(5000+idx, false)
		}
		aktifSurec.Store(s)
		baslatilanKilit.Lock()
		baslatilanlar = append(baslatilanlar, s)
		baslatilanKilit.Unlock()
		return s, nil
	}

	ist := testIstemcisi(t, sc, KlasorIle(klasor))
	t.Cleanup(func() {
		sc.offKullanilmadiginiDogrula(t)
		baslatilanKilit.Lock()
		liste := slices.Clone(baslatilanlar)
		baslatilanKilit.Unlock()
		for _, s := range liste {
			if s.kapandiMi() {
				s.bekleSayisiDogrula(t)
			}
		}
	})
	return ist, sc, klasor
}

const ornekCalisanDurumJSON = `{
	"BackendState": "Running",
	"Self": {
		"ID": "nOrnekMac1CNTRL",
		"HostName": "Örnek Mac",
		"DNSName": "ornek-mac.tail1234.ts.net.",
		"OS": "macOS",
		"UserID": 1001,
		"TailscaleIPs": ["100.64.0.1"],
		"LastSeen": "0001-01-01T00:00:00Z",
		"Online": true
	},
	"Peer": {
		"nodekey:aaaa": {
			"ID": "nOrnekTel1CNTRL",
			"HostName": "ornek-iphone",
			"DNSName": "ornek-iphone.tail1234.ts.net.",
			"OS": "iOS",
			"UserID": 1001,
			"LastSeen": "2026-12-26T19:30:00.1Z",
			"Online": false
		}
	},
	"User": {
		"1001": {
			"ID": 1001,
			"LoginName": "Kullanici@Example.com",
			"DisplayName": "Örnek"
		}
	},
	"MagicDNSSuffix": "tail1234.ts.net",
	"CertDomains": ["ornek-mac.tail1234.ts.net"]
}`

func onPlanServeJSON(kapi int, dnsAdi, hedef string) []byte {
	return []byte(fmt.Sprintf(
		`{"Foreground":{"2d5f90e1eee1fb17":{"TCP":{"%d":{"HTTPS":true}},"Web":{"%s:%d":{"Handlers":{"/":{"Proxy":"%s"}}}}}}}`,
		kapi, dnsAdi, kapi, hedef,
	))
}

// TestYasakSozcuklerYok, paketin hiçbir kaynak veya test dosyasında tehlikeli Tailscale
// komut ve bayrak sözcüklerinin geçmediğini doğrular.
func TestYasakSozcuklerYok(t *testing.T) {
	yasaklar := []string{
		"re" + "set",
		"--" + "bg",
		"fun" + "nel",
	}

	dosyalar, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("dosyalar listelenemedi: %v", err)
	}
	if len(dosyalar) == 0 {
		t.Fatalf("hiç .go dosyası bulunamadı")
	}

	for _, dosya := range dosyalar {
		veri, err := os.ReadFile(dosya)
		if err != nil {
			t.Fatalf("%s okunamadı: %v", dosya, err)
		}
		kucuk := strings.ToLower(string(veri))
		for _, yasak := range yasaklar {
			if strings.Contains(kucuk, yasak) {
				t.Errorf("%s dosyasında yasak sözcük bulundu: %q", dosya, yasak)
			}
		}
	}
}
