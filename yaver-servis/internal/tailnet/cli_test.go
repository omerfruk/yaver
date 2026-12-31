package tailnet

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type sahteDosyaBilgisi struct {
	ad     string
	mod    fs.FileMode
	klasor bool
}

func (s sahteDosyaBilgisi) Name() string       { return s.ad }
func (s sahteDosyaBilgisi) Size() int64        { return 100 }
func (s sahteDosyaBilgisi) Mode() fs.FileMode  { return s.mod }
func (s sahteDosyaBilgisi) ModTime() time.Time { return time.Time{} }
func (s sahteDosyaBilgisi) IsDir() bool        { return s.klasor }
func (s sahteDosyaBilgisi) Sys() any           { return nil }

func yardimciOrtamAyarla(t *testing.T, kip string) {
	t.Helper()
	t.Setenv(yardimciKipOrtamDegiskeni, kip)
	// -race ile derlenmiş yardımcı ikili çıkışta 1 sn beklemesin.
	t.Setenv("GORACE", "atexit_sleep_ms=0")
}

func TestCLIBulSirasi(t *testing.T) {
	uygulama := "/Applications/Tailscale.app/Contents/MacOS/Tailscale"
	homebrew := "/opt/homebrew/bin/tailscale"
	sarmalayici := "/usr/local/bin/tailscale"

	ornekler := []struct {
		ad          string
		dosyalar    map[string]sahteDosyaBilgisi
		beklenenYol string
		beklenenErr error
	}{
		{
			ad: "hepsi var uygulama paketi secilir",
			dosyalar: map[string]sahteDosyaBilgisi{
				uygulama:    {ad: "Tailscale", mod: 0o755},
				homebrew:    {ad: "tailscale", mod: 0o755},
				sarmalayici: {ad: "tailscale", mod: 0o755},
			},
			beklenenYol: uygulama,
		},
		{
			ad: "yalniz homebrew ve sarmalayici var",
			dosyalar: map[string]sahteDosyaBilgisi{
				homebrew:    {ad: "tailscale", mod: 0o755},
				sarmalayici: {ad: "tailscale", mod: 0o755},
			},
			beklenenYol: homebrew,
		},
		{
			ad: "yalniz sarmalayici var",
			dosyalar: map[string]sahteDosyaBilgisi{
				sarmalayici: {ad: "tailscale", mod: 0o755},
			},
			beklenenYol: sarmalayici,
		},
		{
			ad: "ilk aday klasorse atlanir",
			dosyalar: map[string]sahteDosyaBilgisi{
				uygulama:    {ad: "Tailscale", mod: fs.ModeDir | 0o755, klasor: true},
				homebrew:    {ad: "tailscale", mod: 0o755},
				sarmalayici: {ad: "tailscale", mod: 0o755},
			},
			beklenenYol: homebrew,
		},
		{
			ad: "calistirilamaz dosya atlanir",
			dosyalar: map[string]sahteDosyaBilgisi{
				uygulama:    {ad: "Tailscale", mod: 0o644},
				homebrew:    {ad: "tailscale", mod: 0o600},
				sarmalayici: {ad: "tailscale", mod: 0o750},
			},
			beklenenYol: sarmalayici,
		},
		{
			ad:          "hicbiri yok",
			dosyalar:    map[string]sahteDosyaBilgisi{},
			beklenenErr: ErrCLIYok,
		},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			bilgi := func(yol string) (fs.FileInfo, error) {
				fi, ok := o.dosyalar[yol]
				if !ok {
					return nil, os.ErrNotExist
				}
				return fi, nil
			}
			yol, err := cliBul(varsayilanCLIAdaylari, bilgi)
			if o.beklenenErr != nil {
				if !errors.Is(err, o.beklenenErr) {
					t.Fatalf("beklenen hata %v, alınan %v", o.beklenenErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("beklenmeyen hata: %v", err)
			}
			if yol != o.beklenenYol {
				t.Fatalf("beklenen yol %q, alınan %q", o.beklenenYol, yol)
			}
		})
	}
}

func TestGercekCalistiriciOrtamDegiskenleri(t *testing.T) {
	ikili, err := os.Executable()
	if err != nil {
		t.Fatalf("test ikilisi bulunamadı: %v", err)
	}
	yardimciOrtamAyarla(t, "ortam")
	t.Setenv("TAILSCALE_BE_CLI", "false")
	t.Setenv("LC_ALL", "tr_TR.UTF-8")
	t.Setenv("TZ", "Europe/Istanbul")

	ctx, iptal := context.WithTimeout(context.Background(), 3*time.Second)
	defer iptal()

	cikti, err := (gercekCalistirici{}).Calistir(ctx, ikili)
	if err != nil {
		t.Fatalf("Calistir hata verdi: %v", err)
	}
	metin := string(cikti)
	for _, beklenen := range []string{"TAILSCALE_BE_CLI=true", "LC_ALL=C", "TZ=UTC"} {
		if !strings.Contains(metin, beklenen) {
			t.Fatalf("çıktıda %q yok; alınan: %q", beklenen, metin)
		}
	}
}

func TestGercekSurecSIGTERMVeSIGKILL(t *testing.T) {
	ikili, err := os.Executable()
	if err != nil {
		t.Fatalf("test ikilisi bulunamadı: %v", err)
	}

	t.Run("SIGTERM ile kapanan surec", func(t *testing.T) {
		yardimciOrtamAyarla(t, "sigterm-uy")
		surec, err := (gercekCalistirici{}).Baslat(ikili)
		if err != nil {
			t.Fatalf("Baslat hata verdi: %v", err)
		}
		t.Cleanup(func() {
			_ = surec.Sinyal(syscall.SIGKILL)
		})

		okuyucu := bufio.NewReader(surec.Stdout())
		satir, err := okuyucu.ReadString('\n')
		if err != nil || !strings.HasPrefix(satir, "PID=") {
			t.Fatalf("başlangıç satırı okunamadı: %q (%v)", satir, err)
		}

		if err := surec.Sinyal(syscall.SIGTERM); err != nil {
			t.Fatalf("SIGTERM hatası: %v", err)
		}
		_, _ = io.Copy(io.Discard, okuyucu)
		_, _ = io.Copy(io.Discard, surec.Stderr())
		if err := surec.Bekle(); err != nil {
			t.Fatalf("temiz çıkış beklendi, alınan hata: %v", err)
		}
		if err := surec.Sinyal(syscall.SIGTERM); !errors.Is(err, os.ErrProcessDone) {
			t.Fatalf("Bekle sonrası os.ErrProcessDone beklendi, alınan: %v", err)
		}
	})

	t.Run("SIGTERM yok sayilinca SIGKILL ile kapanir", func(t *testing.T) {
		yardimciOrtamAyarla(t, "sigterm-yoksay")
		surec, err := (gercekCalistirici{}).Baslat(ikili)
		if err != nil {
			t.Fatalf("Baslat hata verdi: %v", err)
		}
		t.Cleanup(func() {
			_ = surec.Sinyal(syscall.SIGKILL)
		})

		okuyucu := bufio.NewReader(surec.Stdout())
		satir, err := okuyucu.ReadString('\n')
		if err != nil || !strings.HasPrefix(satir, "PID=") {
			t.Fatalf("başlangıç satırı okunamadı: %q (%v)", satir, err)
		}

		if err := surec.Sinyal(syscall.SIGTERM); err != nil {
			t.Fatalf("SIGTERM hatası: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
		if err := syscall.Kill(surec.Pid(), 0); err != nil {
			t.Fatalf("SIGTERM yok sayan süreç hâlâ yaşıyor olmalıydı: %v", err)
		}
		if err := surec.Sinyal(syscall.SIGKILL); err != nil {
			t.Fatalf("SIGKILL hatası: %v", err)
		}
		_, _ = io.Copy(io.Discard, okuyucu)
		_, _ = io.Copy(io.Discard, surec.Stderr())
		if err := surec.Bekle(); err == nil {
			t.Fatalf("SIGKILL sonrası hata bekleniyordu")
		}
		if err := surec.Sinyal(syscall.SIGKILL); !errors.Is(err, os.ErrProcessDone) {
			t.Fatalf("Bekle sonrası os.ErrProcessDone beklendi, alınan: %v", err)
		}
	})

	t.Run("akislari kapatip yasayan surec Bekle sirasinda SIGKILL ile oldurulur", func(t *testing.T) {
		yardimciOrtamAyarla(t, "akis-kapat-sigterm-yoksay")
		surec, err := (gercekCalistirici{}).Baslat(ikili)
		if err != nil {
			t.Fatalf("Baslat hata verdi: %v", err)
		}
		gs := surec.(*gercekSurec)
		t.Cleanup(func() {
			_ = syscall.Kill(surec.Pid(), syscall.SIGKILL)
		})

		okuyucu := bufio.NewReader(surec.Stdout())
		satir, err := okuyucu.ReadString('\n')
		if err != nil || !strings.HasPrefix(satir, "PID=") {
			t.Fatalf("başlangıç satırı okunamadı: %q (%v)", satir, err)
		}
		// Süreç iki akışını da kapattığı için ikisi de EOF'a ulaşır ama süreç hâlâ yaşar.
		_, _ = io.Copy(io.Discard, okuyucu)
		_, _ = io.Copy(io.Discard, surec.Stderr())

		bekleErr := make(chan error, 1)
		go func() {
			bekleErr <- surec.Bekle()
		}()

		// Bekle'nin toplamaya başladığını kilit üzerinden doğrularız.
		son := time.Now().Add(time.Second)
		for {
			gs.kilit.Lock()
			basladi := gs.toplanmayaBaslandi
			gs.kilit.Unlock()
			if basladi {
				break
			}
			if time.Now().After(son) {
				t.Fatalf("Bekle başlamadı")
			}
			time.Sleep(time.Millisecond)
		}

		if err := surec.Sinyal(syscall.SIGTERM); err != nil {
			t.Fatalf("Bekle sırasında SIGTERM hatası: %v", err)
		}
		if err := surec.Sinyal(syscall.SIGKILL); err != nil {
			t.Fatalf("Bekle sırasında SIGKILL hatası: %v", err)
		}

		select {
		case err := <-bekleErr:
			if err == nil {
				t.Fatalf("SIGKILL sonrası Bekle hata dönmeliydi")
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("Bekle SIGKILL sonrasında dönmedi")
		}

		surecOlduMuDogrula(t, surec.Pid())
		if err := surec.Sinyal(syscall.SIGKILL); !errors.Is(err, os.ErrProcessDone) {
			t.Fatalf("toplanmış süreçte os.ErrProcessDone beklendi, alınan: %v", err)
		}
	})
}

// Sıfırıncı sinyal yalnızca varlık sorar: denetim bozulsa bile test hiçbir süreci öldüremez.
func TestSinyalYollaTehlikeliNumaralariReddeder(t *testing.T) {
	for _, pid := range []int{1, 0, -1} {
		err := (gercekCalistirici{}).SinyalYolla(pid, 0)
		if err == nil || errors.Is(err, syscall.EPERM) {
			t.Errorf("pid %d çekirdeğe ulaştı: %v", pid, err)
		}
	}
}

func TestVarsayilanSertifikaBekleYanitsizSunucudaSureyiAsmaz(t *testing.T) {
	dinleyici, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("dinleyici açılamadı: %v", err)
	}
	defer func() { _ = dinleyici.Close() }()

	ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(&sahteCalistirici{}))
	ist.sureler = hizliSureler()
	sonucCh := make(chan error, 1)
	go func() { sonucCh <- ist.sertifikaBekle(context.Background(), dinleyici.Addr().String()) }()
	select {
	case err := <-sonucCh:
		if err == nil {
			t.Fatalf("el sıkışma tamamlanmadan başarı döndü")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("yanıt vermeyen sunucu beklemeyi asılı bıraktı")
	}
}

func TestGercekSurecSarmalayiciGrubuOldurur(t *testing.T) {
	ikili, err := os.Executable()
	if err != nil {
		t.Fatalf("test ikilisi bulunamadı: %v", err)
	}
	yardimciOrtamAyarla(t, "sigterm-uy")

	// exec kullanmayan bir sh sarmalayıcısı oluşturuyoruz.
	sarmalayiciYolu := filepath.Join(t.TempDir(), "sarmalayici.sh")
	icerik := "#!/bin/sh\n\"" + ikili + "\" \"$@\"\n"
	if err := os.WriteFile(sarmalayiciYolu, []byte(icerik), 0o700); err != nil {
		t.Fatalf("sarmalayıcı yazılamadı: %v", err)
	}

	surec, err := (gercekCalistirici{}).Baslat(sarmalayiciYolu)
	if err != nil {
		t.Fatalf("Baslat hata verdi: %v", err)
	}

	var asilPid int
	t.Cleanup(func() {
		_ = surec.Sinyal(syscall.SIGKILL)
		if asilPid > 1 {
			_ = syscall.Kill(asilPid, syscall.SIGKILL)
		}
	})

	okuyucu := bufio.NewReader(surec.Stdout())
	satir, err := okuyucu.ReadString('\n')
	if err != nil {
		t.Fatalf("asıl süreç numarası okunamadı: %v", err)
	}
	asilPid, err = strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(satir), "PID="))
	if err != nil || asilPid <= 1 {
		t.Fatalf("geçersiz PID satırı: %q (%v)", satir, err)
	}
	if asilPid == surec.Pid() {
		t.Fatalf("sarmalayıcı ile asıl süreç numarası aynı olmamalıydı (%d)", asilPid)
	}

	if err := surec.Sinyal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM hatası: %v", err)
	}
	_, _ = io.Copy(io.Discard, okuyucu)
	_, _ = io.Copy(io.Discard, surec.Stderr())
	_ = surec.Bekle()

	surecOlduMuDogrula(t, asilPid)
}

func TestGercekCalistirZamanAsimindaTorunuOldurur(t *testing.T) {
	ikili, err := os.Executable()
	if err != nil {
		t.Fatalf("test ikilisi bulunamadı: %v", err)
	}

	torunPidDosyasi := filepath.Join(t.TempDir(), "torun.pid")
	yardimciOrtamAyarla(t, "torun-asili")
	t.Setenv(yardimciTorunPidOrtamDegiskeni, torunPidDosyasi)

	var torunPid int
	t.Cleanup(func() {
		if torunPid > 1 {
			_ = syscall.Kill(torunPid, syscall.SIGKILL)
		}
	})

	ctx, iptal := context.WithCancel(context.Background())
	defer iptal()

	sonucCh := make(chan error, 1)
	go func() {
		_, calistirErr := (gercekCalistirici{}).Calistir(ctx, ikili)
		sonucCh <- calistirErr
	}()

	// Torun süreç numarası dosyada görününce iptal ediyoruz; sabit süreye bağlı kalmaz.
	son := time.Now().Add(3 * time.Second)
	for {
		if veri, okumaErr := os.ReadFile(torunPidDosyasi); okumaErr == nil {
			if p, parseErr := strconv.Atoi(strings.TrimSpace(string(veri))); parseErr == nil && p > 1 {
				torunPid = p
				break
			}
		}
		if time.Now().After(son) {
			iptal()
			t.Fatalf("torun süreç pid dosyası zamanında oluşmadı")
		}
		time.Sleep(5 * time.Millisecond)
	}

	iptalAni := time.Now()
	iptal()

	select {
	case err = <-sonucCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("Calistir torun süreç yüzünden asılı kaldı")
	}
	if gecen := time.Since(iptalAni); gecen > 2*time.Second {
		t.Fatalf("Calistir torun süreç yüzünden yavaş döndü (%v)", gecen)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("context.Canceled bekleniyordu, alınan: %v", err)
	}

	surecOlduMuDogrula(t, torunPid)
}

func TestGercekPSAyristirma(t *testing.T) {
	ikili, err := os.Executable()
	if err != nil {
		t.Fatalf("test ikilisi bulunamadı: %v", err)
	}
	yardimciOrtamAyarla(t, "ps-hedef")

	baslatmaZamani := time.Now().UTC()
	surec, err := (gercekCalistirici{}).Baslat(ikili, "serve", "--https=7443", "http://127.0.0.1:7717")
	if err != nil {
		t.Fatalf("Baslat hata verdi: %v", err)
	}

	okuyucu := bufio.NewReader(surec.Stdout())
	t.Cleanup(func() {
		_ = surec.Sinyal(syscall.SIGKILL)
		_, _ = io.Copy(io.Discard, okuyucu)
		_, _ = io.Copy(io.Discard, surec.Stderr())
		_ = surec.Bekle()
	})

	satir, err := okuyucu.ReadString('\n')
	if err != nil || strings.TrimSpace(satir) != "HAZIR" {
		t.Fatalf("yardımcı hazır satırı okunamadı: %q (%v)", satir, err)
	}

	ctx, iptal := context.WithTimeout(context.Background(), 3*time.Second)
	defer iptal()

	cikti, err := (gercekCalistirici{}).Calistir(ctx, psKomutYolu, "-axww", "-o", "pid=,ppid=,pgid=,uid=,lstart=,command=")
	if err != nil {
		t.Fatalf("ps çalıştırılamadı: %v", err)
	}
	satirlar := psCiktisiniAyristir(cikti)
	if len(satirlar) == 0 {
		t.Fatalf("ps çıktısından hiç satır ayrıştırılamadı")
	}

	bulundu := false
	for _, s := range satirlar {
		if s.pid != surec.Pid() {
			continue
		}
		bulundu = true
		if s.pgid != surec.Pid() {
			t.Errorf("beklenen pgid %d, alınan %d", surec.Pid(), s.pgid)
		}
		if s.uid != os.Getuid() {
			t.Errorf("beklenen uid %d, alınan %d", os.Getuid(), s.uid)
		}
		fark := s.baslangic.Sub(baslatmaZamani)
		if fark < -10*time.Second || fark > 10*time.Second {
			t.Errorf("lstart zamanı beklenenden uzak: %v (referans %v)", s.baslangic, baslatmaZamani)
		}
		if !bizimServeKomutuMu(s.komut, []string{ikili}, 7443) {
			t.Errorf("başlatılan yardımcı komut biçimi doğrulanamadı")
		}
		break
	}
	if !bulundu {
		t.Fatalf("başlatılan yardımcı süreç (%d) ps çıktısında bulunamadı", surec.Pid())
	}
}

func surecOlduMuDogrula(t *testing.T, pid int) {
	t.Helper()
	son := time.Now().Add(1 * time.Second)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(son) {
			t.Fatalf("süreç %d hâlâ yaşıyor (son kill(0) sonucu: %v)", pid, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
