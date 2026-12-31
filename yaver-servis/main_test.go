package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/ekran"
	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal/yalitim"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminalkoprusu"
)

const (
	testSurumu       = "1.2.3-test"
	beklemeUstSuresi = 10 * time.Second
)

// Testler gerçek Tailscale'e dokunmaz: test ikilisi, tailscale komutlarıyla çağrılınca sahte
// Tailscale, bu ortam değişkeniyle çağrılınca da servisin kendisi olur. Uygulamanın uyum testleri
// de (YaverMac/Tests/YaverTests/UyumTests.swift) servisi bu ikiliyle açar.
const (
	ikiliOrtami       = "YAVER_TEST_IKILI"
	sahteKlasorOrtami = "YAVER_TEST_TAILSCALE" // açık sahte serve süreçlerinin yazıldığı klasör
	inatciOrtami      = "YAVER_TEST_INATCI"    // doluysa sahte serve SIGTERM'e uymaz
	ekranOrtami       = "YAVER_TEST_EKRAN"     // sahte Ekran Paylaşma'nın adresi; "sahte" ise ikili kendisi açar
	tmuxOrtami        = "YAVER_TEST_TMUX"      // yalıtılmış tmux'un sarmalayıcısı
)

func TestMain(m *testing.M) {
	surum = testSurumu
	// Ortam değişkeninden önce bakılır: bu süreçte koşan servisler de Tailscale'e sorar ve
	// çocuklarına onu vermezler; sahte Tailscale yerine bütün takım yeniden koşardı.
	if len(os.Args) > 1 && (os.Args[1] == "status" || os.Args[1] == "serve") {
		os.Exit(sahteTailscale(os.Args[1:], os.Getenv(sahteKlasorOrtami)))
	}
	if os.Getenv(ikiliOrtami) == "" {
		os.Exit(evsizCalistir(m))
	}
	os.Exit(calistir(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, testOrtami(varsayilanKapanisSuresi)))
}

// evsizCalistir, HOME'u geçici klasöre çevirir: testlerden biri --veri'siz bir servisi bu
// süreçte başlatacak kadar yanlış giderse de kullanıcının gerçek klasörlerine yazılmaz.
func evsizCalistir(m *testing.M) int {
	ev, err := os.MkdirTemp("", "yaver-test-ev-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(ev)
	if err := os.Setenv("HOME", ev); err != nil {
		panic(err)
	}
	return m.Run()
}

func testOrtami(kapanisSuresi time.Duration) ortam {
	ikili, err := os.Executable()
	if err != nil {
		panic(err)
	}
	// Verilmediyse kimsenin dinlemediği bir kapıdır: testler bu Mac'in gerçek Ekran
	// Paylaşma'sına bağlanmaz.
	hedef := cmp.Or(os.Getenv(ekranOrtami), "127.0.0.1:1")
	if hedef == "sahte" {
		// Uygulamanın uyum testleri Go kodu çalıştıramaz; giriş yapılabilen sahte sunucu burada
		// açılır ve süreçle birlikte kapanır.
		rfb, err := sahterfb.Dinle(sahterfb.Bekle)
		if err != nil {
			panic(err)
		}
		hedef = rfb.Adres()
	}
	return ortam{
		kapanisSuresi: kapanisSuresi,
		ekran:         []ekran.Secenek{ekran.HedefIle(hedef)},
		// Verilmediyse tmux yoktur: testler geliştiricinin tmux sunucusuna dokunmaz.
		terminal: []terminal.Secenek{
			terminal.TmuxYolu(cmp.Or(os.Getenv(tmuxOrtami), "/yok/tmux")),
			terminal.KabukYolu("/bin/sh"),
		},
		kapiAcik: func(context.Context, int) (bool, error) { return false, nil },
		pano:     sahtePano(ikili),
		tailnet: []tailnet.Secenek{
			tailnet.CLIYoluIle(ikili),
			tailnet.SertifikaIle(func(context.Context, string) error { return nil }),
		},
	}
}

// sahtePano, pbcopy ve pbpaste'in yerini sürecin belleğindeki tek bir değerle tutar: testler
// kullanıcının gerçek panosunu okumaz ve ezmez. Araç yolu olarak var olan bir dosya verilir ki
// servis panoyu kullanılabilir saysın; o dosya hiç çalıştırılmaz.
func sahtePano(varOlanDosya string) []pano.Secenek {
	var (
		kilit  sync.Mutex
		icerik []byte
	)
	return []pano.Secenek{
		pano.IkiliYollari(varOlanDosya, varOlanDosya),
		pano.CalistiriciIle(func(_ context.Context, k pano.Komut) error {
			kilit.Lock()
			defer kilit.Unlock()
			if k.Girdi != nil {
				veri, err := io.ReadAll(k.Girdi)
				icerik = veri
				return err
			}
			_, err := k.Cikti.Write(icerik)
			return err
		}),
	}
}

// sahteTailscale, servisin kullandığı üç komutu taklit eder. Açık serve'ler, süreç
// numarasıyla adlandırılmış dosyalardır; gerçeğinde olduğu gibi süreç ölünce ayarı da gider.
// Klasördeki durum.json "status"un yanıtının yerine geçer; onay dosyası varsa serve, içindeki
// adreste onay ister.
func sahteTailscale(argumanlar []string, klasor string) int {
	switch strings.Join(argumanlar, " ") {
	case "status --json":
		if durum, err := os.ReadFile(filepath.Join(klasor, "durum.json")); klasor != "" && err == nil {
			_, _ = os.Stdout.Write(durum)
			return 0
		}
		fmt.Println(`{"BackendState":"Running","Self":{"ID":"nMac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":1,"Online":true,"TailscaleIPs":["100.64.0.1"]},` +
			`"Peer":{"tel":{"ID":"nTel","DNSName":"ornek-telefon.tail1234.ts.net.","OS":"iOS","UserID":1,"Online":true,"TailscaleIPs":["100.64.0.7"]}},` +
			`"User":{"1":{"ID":1,"LoginName":"kullanici@example.com"}},"MagicDNSSuffix":"tail1234.ts.net","CertDomains":["ornek-mac.tail1234.ts.net"]}`)
		return 0
	case "serve status --json":
		var oturumlar []string
		for pid, satir := range acikServeler(klasor) {
			kapi, hedef, _ := strings.Cut(satir, " ")
			oturumlar = append(oturumlar, fmt.Sprintf(`"%d":{"TCP":{"%s":{"HTTPS":true}},"Web":{"ornek-mac.tail1234.ts.net:%s":{"Handlers":{"/":{"Proxy":"%s"}}}}}`, pid, kapi, kapi, hedef))
		}
		fmt.Printf(`{"Foreground":{%s}}`, strings.Join(oturumlar, ","))
		return 0
	}

	kapi, tamam := strings.CutPrefix(argumanlar[1], "--https=")
	if len(argumanlar) != 3 || !tamam || klasor == "" {
		return 99
	}
	sinyaller := make(chan os.Signal, 1)
	signal.Notify(sinyaller, syscall.SIGTERM)
	if adres, err := os.ReadFile(filepath.Join(klasor, "onay")); err == nil {
		fmt.Printf("Serve is not enabled on your tailnet.\nTo enable, visit:\n\n         %s\n\n", bytes.TrimSpace(adres))
		<-sinyaller
		return 0
	}
	dosya := filepath.Join(klasor, strconv.Itoa(os.Getpid()))
	if err := os.WriteFile(dosya, []byte(kapi+" "+argumanlar[2]), 0o600); err != nil {
		return 98
	}
	fmt.Println("Press Ctrl+C to exit.")
	for {
		<-sinyaller
		if os.Getenv(inatciOrtami) == "" {
			_ = os.Remove(dosya)
			return 0
		}
	}
}

func acikServeler(klasor string) map[int]string {
	acik := map[int]string{}
	dosyalar, _ := os.ReadDir(klasor)
	for _, d := range dosyalar {
		pid, err := strconv.Atoi(d.Name())
		if err != nil || syscall.Kill(pid, 0) != nil {
			continue
		}
		if icerik, err := os.ReadFile(filepath.Join(klasor, d.Name())); err == nil {
			acik[pid] = string(icerik)
		}
	}
	return acik
}

// Bu süreçte koşan servis sahte Tailscale'i hiçbir ortam değişkeni vermeden çağırır.
func TestSahteTailscaleOrtamIstemez(t *testing.T) {
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	komut := exec.CommandContext(ctx, os.Args[0], "status", "--json")
	komut.Env = append(slices.DeleteFunc(os.Environ(), func(satir string) bool { return strings.HasPrefix(satir, "YAVER_TEST_") }), "GORACE=atexit_sleep_ms=0")
	if cikti, err := komut.Output(); err != nil || !json.Valid(cikti) {
		t.Fatalf("test ikilisi Tailscale gibi yanıt vermeliydi: %v %.200s", err, cikti)
	}
}

// altOrtam, bir testin alt süreçlerinin paylaştığı klasörlerdir. HOME da geçicidir ki yanlış
// giden bir test kullanıcının gerçek klasörlerine yazamasın.
type altOrtam struct {
	ev, veri, serveler string
	ek                 []string
}

func yeniAltOrtam(t *testing.T) *altOrtam {
	t.Helper()
	o := &altOrtam{ev: t.TempDir(), veri: t.TempDir(), serveler: t.TempDir()}
	t.Cleanup(func() {
		for pid := range acikServeler(o.serveler) {
			t.Errorf("sahte serve süreci arkada kaldı: %d", pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return o
}

func (o *altOrtam) komut(argumanlar ...string) *exec.Cmd {
	k := exec.Command(os.Args[0], argumanlar...)
	k.Env = append(os.Environ(), ikiliOrtami+"=1", "HOME="+o.ev, sahteKlasorOrtami+"="+o.serveler,
		// Yarış denetimli ikili çıkışta 1 sn uyur; kapanış süresi ölçülürken yanıltır.
		"GORACE=atexit_sleep_ms=0")
	k.Env = append(k.Env, o.ek...)
	return k
}

type altSurec struct {
	komut       *exec.Cmd
	stdin       io.WriteCloser
	stdoutSatir chan string
	// kurulum iletileri ayrı durur: ilki açılışta kendiliğinden gelir ve öbürlerinin arasında
	// nerede duracağı belli değildir.
	kurulum       chan string
	stdoutBitti   chan []string
	adresKanali   chan string
	stderrKilit   sync.Mutex
	stderrSatir   []string
	stderrGuncel  chan struct{}
	stderrKapandi bool
	cikisKanali   chan error
}

// altSurecBaslat, servisi testin kendi veri klasörüyle başlatır.
func altSurecBaslat(t *testing.T, o *altOrtam, argumanlar ...string) *altSurec {
	t.Helper()
	return komutBaslat(t, o.komut(append([]string{"--veri", o.veri}, argumanlar...)...))
}

func komutBaslat(t *testing.T, komut *exec.Cmd) *altSurec {
	t.Helper()
	stdin, err := komut.StdinPipe()
	if err != nil {
		t.Fatalf("stdin borusu açılamadı: %v", err)
	}
	stdout, err := komut.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout borusu açılamadı: %v", err)
	}
	stderr, err := komut.StderrPipe()
	if err != nil {
		t.Fatalf("stderr borusu açılamadı: %v", err)
	}

	if err := komut.Start(); err != nil {
		t.Fatalf("ikili başlatılamadı: %v", err)
	}

	s := &altSurec{
		komut:        komut,
		stdin:        stdin,
		stdoutSatir:  make(chan string, 64),
		kurulum:      make(chan string, 64),
		stdoutBitti:  make(chan []string, 1),
		adresKanali:  make(chan string, 1),
		stderrGuncel: make(chan struct{}, 1),
		cikisKanali:  make(chan error, 1),
	}

	var okuyucular sync.WaitGroup
	okuyucular.Add(2)

	go func() {
		defer okuyucular.Done()
		var tumu []string
		tarayici := bufio.NewScanner(stdout)
		for tarayici.Scan() {
			satir := tarayici.Text()
			tumu = append(tumu, satir)
			if strings.HasPrefix(satir, `{"tip":"kurulum"`) {
				s.kurulum <- satir
				continue
			}
			s.stdoutSatir <- satir
		}
		close(s.stdoutSatir)
		s.stdoutBitti <- tumu
	}()

	go func() {
		defer okuyucular.Done()
		adresGonderildi := false
		tarayici := bufio.NewScanner(stderr)
		for tarayici.Scan() {
			satir := tarayici.Text()
			s.stderrKilit.Lock()
			s.stderrSatir = append(s.stderrSatir, satir)
			s.stderrKilit.Unlock()
			select {
			case s.stderrGuncel <- struct{}{}:
			default:
			}
			if !adresGonderildi {
				if adres := stderrAdresAyikla(satir); adres != "" {
					adresGonderildi = true
					s.adresKanali <- adres
				}
			}
		}
		close(s.adresKanali)
		s.stderrKilit.Lock()
		s.stderrKapandi = true
		s.stderrKilit.Unlock()
		select {
		case s.stderrGuncel <- struct{}{}:
		default:
		}
	}()

	go func() {
		// StdoutPipe/StderrPipe sözleşmesi gereği Wait, borular EOF görene kadar beklenir.
		okuyucular.Wait()
		s.cikisKanali <- komut.Wait()
	}()

	t.Cleanup(func() {
		if komut.Process != nil {
			_ = komut.Process.Kill()
		}
	})

	return s
}

func stderrIcerikBekle(t *testing.T, s *altSurec, aranan string) {
	t.Helper()
	sonTarih := time.NewTimer(beklemeUstSuresi)
	defer sonTarih.Stop()

	for {
		s.stderrKilit.Lock()
		for _, satir := range s.stderrSatir {
			if strings.Contains(satir, aranan) {
				s.stderrKilit.Unlock()
				return
			}
		}
		kapandi := s.stderrKapandi
		s.stderrKilit.Unlock()
		if kapandi {
			t.Fatalf("stderr %q satırı görülmeden kapandı", aranan)
		}

		select {
		case <-s.stderrGuncel:
		case <-sonTarih.C:
			t.Fatalf("stderr'de %q beklenirken zaman aşımına uğradı", aranan)
		}
	}
}

func stderrAdresAyikla(satir string) string {
	var j map[string]any
	if err := json.Unmarshal([]byte(satir), &j); err == nil {
		if adr, ok := j["adres"].(string); ok && strings.HasPrefix(adr, "127.0.0.1:") {
			return adr
		}
	}
	for _, alan := range strings.Fields(satir) {
		if deger, ok := strings.CutPrefix(alan, "adres="); ok {
			deger = strings.Trim(deger, `"`)
			if strings.HasPrefix(deger, "127.0.0.1:") {
				return deger
			}
		}
	}
	return ""
}

func satirBekle(t *testing.T, kanal <-chan string) string {
	t.Helper()
	select {
	case s, ok := <-kanal:
		if !ok {
			t.Fatalf("stdout beklenmedik şekilde kapandı")
		}
		return s
	case <-time.After(beklemeUstSuresi):
		t.Fatalf("stdout satırı zaman aşımına uğradı")
		return ""
	}
}

func adresBekle(t *testing.T, kanal <-chan string) string {
	t.Helper()
	select {
	case adr, ok := <-kanal:
		if !ok || adr == "" {
			t.Fatalf("stderr kaydından dinleme adresi okunamadı")
		}
		return adr
	case <-time.After(beklemeUstSuresi):
		t.Fatalf("stderr dinleme adresi zaman aşımına uğradı")
		return ""
	}
}

func cikisBekle(t *testing.T, kanal <-chan error) error {
	t.Helper()
	select {
	case err := <-kanal:
		return err
	case <-time.After(beklemeUstSuresi):
		t.Fatalf("süreç kapanışı zaman aşımına uğradı")
		return nil
	}
}

func tumStdoutJSONDogrula(t *testing.T, satirlar []string) {
	t.Helper()
	if len(satirlar) == 0 {
		t.Fatalf("stdout'ta en az bir JSON satırı bekleniyordu")
	}
	for i, satir := range satirlar {
		var nesne map[string]any
		if err := json.Unmarshal([]byte(satir), &nesne); err != nil {
			t.Fatalf("stdout satır %d geçersiz JSON (%v): %q", i, err, satir)
		}
		tip, ok := nesne["tip"].(string)
		if !ok || tip == "" {
			t.Fatalf("stdout satır %d geçerli 'tip' taşımıyor: %q", i, satir)
		}
	}
}

const (
	satirSurum        = `,"surum":"` + testSurumu + `"}`
	satirKapali       = `{"tip":"durum","erisim":false,"erisimDurumu":"kapali","adres":"","bagliSayisi":0` + satirSurum
	satirHazirlaniyor = `{"tip":"durum","erisim":true,"erisimDurumu":"hazirlaniyor","adres":"","bagliSayisi":0` + satirSurum
	satirKimseYok     = `{"tip":"bagliCihazlar","cihazlar":[]}`
)

func satirAcik(kapi int) string {
	return fmt.Sprintf(`{"tip":"durum","erisim":true,"erisimDurumu":"acik","adres":"https://ornek-mac.tail1234.ts.net:%d","bagliSayisi":0%s`, kapi, satirSurum)
}

func (s *altSurec) yolla(t *testing.T, satir string) {
	t.Helper()
	if _, err := io.WriteString(s.stdin, satir+"\n"); err != nil {
		t.Fatalf("stdin yazma hatası: %v", err)
	}
}

func (s *altSurec) satirlar(t *testing.T, beklenenler ...string) {
	t.Helper()
	for _, beklenen := range beklenenler {
		if alinan := satirBekle(t, s.stdoutSatir); alinan != beklenen {
			t.Fatalf("beklenen %s, alınan %s", beklenen, alinan)
		}
	}
}

// serveBasliklari, tailscale serve'ün telefondan gelen isteğe eklediği başlıklardır.
func serveBasliklari(kapi int) (host string, basliklar http.Header) {
	host = fmt.Sprintf("ornek-mac.tail1234.ts.net:%d", kapi)
	return host, http.Header{"X-Forwarded-Host": {host}, "X-Forwarded-For": {"100.64.0.7"}, "Tailscale-User-Login": {"kullanici@example.com"}}
}

func serveIstegi(t *testing.T, adres, yol string, kapi int) *http.Response {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	istek, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+adres+yol, nil)
	if err != nil {
		t.Fatal(err)
	}
	istek.Host, istek.Header = serveBasliklari(kapi)
	yanit, err := http.DefaultClient.Do(istek)
	if err != nil {
		t.Fatalf("%s isteği başarısız: %v", yol, err)
	}
	_, _ = io.Copy(io.Discard, yanit.Body)
	_ = yanit.Body.Close()
	return yanit
}

// jsonYolla, telefon arayüzü gibi POST atıp yanıtı hedefe çözer.
func jsonYolla(t *testing.T, adres, yol, govde string, hedef any) {
	t.Helper()
	istek, err := http.NewRequest(http.MethodPost, "http://"+adres+yol, strings.NewReader(govde))
	if err != nil {
		t.Fatal(err)
	}
	istek.Host, istek.Header = serveBasliklari(disKapi)
	istek.Header.Set("Origin", "https://"+istek.Host)
	istek.Header.Set("Content-Type", "application/json")
	yanit, err := http.DefaultClient.Do(istek)
	if err != nil {
		t.Fatal(err)
	}
	defer yanit.Body.Close()
	if err := json.NewDecoder(yanit.Body).Decode(hedef); err != nil || yanit.StatusCode != http.StatusOK {
		t.Fatalf("POST %s başarısız: %d %v", yol, yanit.StatusCode, err)
	}
}

func (s *altSurec) ekranaBaglan(t *testing.T) *websocket.Conn {
	t.Helper()
	return s.telefonuBagla(t, "ekran", "")
}

// telefonuBagla, yeni başlatılmış serviste erişimi açar ve telefonun verilen
// türdeki bağlantısını kurar. Bağlantısı uygulamaya bildirilince döner.
func (s *altSurec) telefonuBagla(t *testing.T, tur, sorgu string) *websocket.Conn {
	t.Helper()
	s.satirlar(t, satirKapali, satirKimseYok)
	s.yolla(t, `{"tip":"erisim","acik":true}`)
	s.satirlar(t, satirHazirlaniyor, satirAcik(disKapi))
	adres := adresBekle(t, s.adresKanali)

	var bilet struct{ Bilet string }
	jsonYolla(t, adres, "/api/bilet", `{"tur":"`+tur+`"}`, &bilet)

	host, basliklar := serveBasliklari(disKapi)
	basliklar.Set("Origin", "https://"+host)
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	ws, _, err := websocket.Dial(ctx, "ws://"+adres+"/ws/"+tur+"?bilet="+bilet.Bilet+sorgu, &websocket.DialOptions{Host: host, HTTPHeader: basliklar})
	if err != nil {
		t.Fatalf("%s bağlantısı açılmalıydı: %v", tur, err)
	}
	t.Cleanup(func() { _ = ws.CloseNow() })
	for !strings.Contains(satirBekle(t, s.stdoutSatir), `"bagliSayisi":1,`) {
	}
	return ws
}

// yankiBekle, giden'i yollar (boşsa yollamaz) ve beklenen gelene dek okur.
func yankiBekle(t *testing.T, ws *websocket.Conn, giden, beklenen string) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	if giden != "" {
		if err := ws.Write(ctx, websocket.MessageBinary, []byte(giden)); err != nil {
			t.Fatal(err)
		}
	}
	var gelen []byte
	for len(gelen) < len(beklenen) {
		_, veri, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("%q beklenirken: %v", beklenen, err)
		}
		gelen = append(gelen, veri...)
	}
	if string(gelen) != beklenen {
		t.Fatalf("beklenen %q, alınan %q", beklenen, gelen)
	}
}

// ekranaGir, köprüye sahte sunucunun hesabıyla girer ve köprünün telefona karşı yürüttüğü RFB
// selamını geçer; sonrasında yollanan her bayt sahte sunucuya aynen ulaşır.
func ekranaGir(t *testing.T, ws *websocket.Conn) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	giris, _ := json.Marshal(map[string]any{
		"tip": "giris", "kullanici": sahterfb.Kullanici, "parola": base64.StdEncoding.EncodeToString([]byte(sahterfb.Parola)), "hatirla": false,
	})
	if err := ws.Write(ctx, websocket.MessageText, giris); err != nil {
		t.Fatal(err)
	}
	for _, adim := range [][2]string{{"", sahterfb.IstemciSurumu}, {sahterfb.IstemciSurumu, "\x01\x01"}, {"\x01", "\x00\x00\x00\x00"}} {
		yankiBekle(t, ws, adim[0], adim[1])
	}
}

// Açık köprü servisin kapanışını uzatmaz; telefon nedenini, kayıt da bitişini kaçırmaz.
func TestIkiliAcikEkranlaKapanis(t *testing.T) {
	for _, orn := range []struct {
		ad     string
		okuyor bool
		sinir  time.Duration
	}{
		{"okuyan telefon", true, time.Second},
		{"yanit vermeyen telefon", false, 2 * time.Second},
	} {
		t.Run(orn.ad, func(t *testing.T) {
			t.Parallel()
			rfb := sahterfb.Baslat(t, sahterfb.Yanki)
			o := yeniAltOrtam(t)
			o.ek = []string{ekranOrtami + "=" + rfb.Adres()}
			s := altSurecBaslat(t, o, "--port", "0")
			ws := s.ekranaBaglan(t)
			const sir = "gizli-parola-9f3a"
			ekranaGir(t, ws)
			yankiBekle(t, ws, sir, sir)

			kapanis := make(chan websocket.StatusCode, 1)
			if orn.okuyor {
				go func() {
					for {
						if _, _, err := ws.Read(context.Background()); err != nil {
							kapanis <- websocket.CloseStatus(err)
							return
						}
					}
				}()
			}
			basla := time.Now()
			if err := s.stdin.Close(); err != nil {
				t.Fatal(err)
			}
			if err := cikisBekle(t, s.cikisKanali); err != nil {
				t.Fatalf("çıkış kodu 0 bekleniyordu: %v", err)
			}
			if sure := time.Since(basla); sure > orn.sinir {
				t.Errorf("kapanış %v içinde bitmeliydi, %v sürdü", orn.sinir, sure)
			}
			if orn.okuyor {
				if kod := <-kapanis; kod != kopru.ErisimKapandi.Kod {
					t.Errorf("telefon kapanışın nedenini öğrenmeliydi: %d", kod)
				}
			}
			metin := kayitMetni(t, filepath.Join(o.veri, "kayit"))
			basladi, bitti, kapandi := strings.Index(metin, "olay=baglanti-basladi"), strings.Index(metin, "olay=baglanti-bitti"), strings.Index(metin, "olay=servis-kapandi")
			if basladi < 0 || bitti < basladi || kapandi < bitti {
				t.Errorf("bağlantının bittiği, servis kapanmadan yazılmalıydı:\n%s", metin)
			}

			// Köprüden geçen ne kayda ne stderr'e düşer; başka satır da yazılmaz.
			s.stderrKilit.Lock()
			hataAkisi := strings.Join(s.stderrSatir, "\n")
			adet := len(s.stderrSatir)
			s.stderrKilit.Unlock()
			if adet != 2 || strings.Contains(metin+hataAkisi, sir) {
				t.Errorf("stderr'de yalnızca açılış ve kapanış satırı olmalıydı:\n%s", hataAkisi)
			}
		})
	}
}

// metinBekle, akışta metin görünene dek okur; tmux ekranı parça parça çizer.
func metinBekle(t *testing.T, ws *websocket.Conn, metin string) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	var gelen []byte
	for !bytes.Contains(gelen, []byte(metin)) {
		_, veri, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("%q beklenirken: %v", metin, err)
		}
		gelen = append(gelen, veri...)
	}
}

// --tmux-soket oturumları ayrı sunucuda açtırır; servis kapanınca oturum yaşar, kapanış açık
// terminali beklemez ve terminalden geçen hiçbir yere yazılmaz.
func TestIkiliTerminal(t *testing.T) {
	t.Parallel()
	o := yeniAltOrtam(t)
	tmux := yalitim.Yeni(t, o.ev)
	o.ek = []string{tmuxOrtami + "=" + tmux.Yol}
	s := altSurecBaslat(t, o, "--port", "0", "--gelistirme", "--tmux-soket", tmux.Soket)
	ws := s.telefonuBagla(t, "terminal", "&oturum=proje")
	const sir = "gizli-parola-9f3a"
	if err := ws.Write(context.Background(), websocket.MessageBinary, []byte("export SIR="+sir+"; clear; printf 'OKU%s\\n' NDU\n")); err != nil {
		t.Fatal(err)
	}
	metinBekle(t, ws, "OKUNDU")
	s.yolla(t, `{"tip":"oturumlariIste"}`)
	if alinan := satirBekle(t, s.stdoutSatir); !strings.Contains(alinan, `"tmuxYolu":"`+tmux.Yol+`"`) || !strings.Contains(alinan, `"ad":"proje"`) || !strings.Contains(alinan, `"telefonda":1}`) {
		t.Fatalf("telefonda açık oturum bekleniyordu: %s", alinan)
	}

	kapanis := make(chan websocket.StatusCode, 1)
	go func() {
		for {
			if _, _, err := ws.Read(context.Background()); err != nil {
				kapanis <- websocket.CloseStatus(err)
				return
			}
		}
	}()
	basla := time.Now()
	if err := s.komut.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Fatalf("çıkış kodu 0 bekleniyordu: %v", err)
	}
	if sure := time.Since(basla); sure > time.Second {
		t.Errorf("kapanış bir saniyede bitmeliydi, %v sürdü", sure)
	}
	if kod := <-kapanis; kod != kopru.ErisimKapandi.Kod {
		t.Errorf("telefon kapanışın nedenini öğrenmeliydi: %d", kod)
	}
	if adlar, err := tmux.Dene("list-sessions", "-F", "#{session_name} #{session_attached}"); err != nil || adlar != "proje 0" {
		t.Errorf("oturum servisle birlikte bitmemeliydi: %q %v", adlar, err)
	}

	metin := kayitMetni(t, filepath.Join(o.veri, "kayit"))
	if strings.Count(metin, "olay=baglanti-basladi") != 1 || strings.Count(metin, " tur=terminal sure=") != 1 {
		t.Errorf("bağlantının başı ve sonu kayda geçmeliydi:\n%s", metin)
	}
	s.stderrKilit.Lock()
	hataAkisi := s.stderrSatir
	s.stderrKilit.Unlock()
	if strings.Contains(metin+strings.Join(hataAkisi, "\n")+strings.Join(<-s.stdoutBitti, "\n"), sir) {
		t.Error("terminalden geçen hiçbir yere yazılmamalıydı")
	}
	// Geliştirme kipinde kayıt stderr'e de yazılır; geri kalan yalnızca açılış ve kapanıştır.
	diger := slices.DeleteFunc(slices.Clone(hataAkisi), func(satir string) bool { return strings.HasPrefix(satir, "zaman=") })
	if len(diger) != 2 || strings.Count(metin, "\n") != 6 {
		t.Errorf("köprü ne kayda ne stderr'e başka satır yazmalıydı:\n%s\n%s", strings.Join(diger, "\n"), metin)
	}
}

func TestIkiliIlkDurumVeStdinKapanisi(t *testing.T) {
	o := yeniAltOrtam(t)
	s := altSurecBaslat(t, o, "--port", "0")
	s.satirlar(t, satirKapali, satirKimseYok)

	// Erişim kapalıyken bütün başlıkları taklit eden yerel bir süreç de giremez.
	adres := adresBekle(t, s.adresKanali)
	for _, yol := range []string{"/", "/api/kimlik"} {
		if yanit := serveIstegi(t, adres, yol, disKapi); yanit.StatusCode != http.StatusForbidden {
			t.Fatalf("%s için 403 bekleniyordu, alınan %d", yol, yanit.StatusCode)
		}
	}

	// İlki açılışta kendiliğinden gelir, ikincisi istek üzerine.
	ilkKurulum := satirBekle(t, s.kurulum)
	if strings.Count(ilkKurulum, `"id":`) != 6 || !strings.Contains(ilkKurulum, `"baslik":"Tailscale açık","durum":"tamam"`) || !strings.Contains(ilkKurulum, `"baslik":"tmux yok"`) {
		t.Fatalf("altı madde bekleniyordu: %s", ilkKurulum)
	}
	s.yolla(t, `{"tip":"kurulumDenetle"}`)
	if alinan := satirBekle(t, s.kurulum); alinan != ilkKurulum {
		t.Fatalf("istek aynı sonuçla yanıtlanmalıydı: %s", alinan)
	}
	s.yolla(t, `{"tip":"oturumlariIste"}`)
	s.satirlar(t, `{"tip":"oturumlar","tmux":false,"oturumlar":[]}`)
	s.yolla(t, `{"tip":"cihazlariIste"}`)
	if alinan := satirBekle(t, s.stdoutSatir); !strings.Contains(alinan, `"buCihaz":true`) {
		t.Fatalf("tailnet cihazları bekleniyordu: %s", alinan)
	}

	if err := s.stdin.Close(); err != nil {
		t.Fatalf("stdin kapatılamadı: %v", err)
	}
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Fatalf("stdin kapanınca çıkış kodu 0 bekleniyordu, alınan hata: %v", err)
	}
	tumStdoutJSONDogrula(t, <-s.stdoutBitti)

	if girdiler, err := os.ReadDir(o.ev); err != nil || len(girdiler) != 0 {
		t.Fatalf("--veri verilince ev klasörüne yazılmamalıydı: %v %v", girdiler, err)
	}
	kayitlar := kayitMetni(t, filepath.Join(o.veri, "kayit"))
	for _, olay := range []string{"olay=servis-basladi surum=" + testSurumu, "olay=servis-kapandi", "olay=yetki-reddi neden=sahip-bilinmiyor"} {
		if !strings.Contains(kayitlar, olay) {
			t.Errorf("kayıtta %q yok:\n%s", olay, kayitlar)
		}
	}
}

type sabitKimlik struct{}

func (sabitKimlik) Sahip() (string, bool)           { return "kullanici@example.com", true }
func (sabitKimlik) DNSAdi() string                  { return "ornek-mac.tail1234.ts.net" }
func (sabitKimlik) Sonek() string                   { return "tail1234.ts.net" }
func (sabitKimlik) SahibininAdi(string) bool        { return true }
func (sabitKimlik) Cihaz(netip.Addr) (string, bool) { return "nTel", true }

// Gömülü kitaplıklar gerçek sunucudan ve yetki zincirinden geçerek denenir: yanlış türle gelen
// modülü tarayıcı çalıştırmaz, zincirin dışında kalan dosya da ağdaki herkese açılır.
func TestUcuncuTarafDosyalariSunulur(t *testing.T) {
	arayuz := arayuzDosyalari()
	isleyici := api.YeniSunucu(api.Secenekler{
		Arayuz:   arayuz,
		Yetki:    api.Yetki{Kimlik: sabitKimlik{}, Kapi: disKapi},
		Ekran:    ekran.Yeni(nil),
		Terminal: terminalkoprusu.Yeni(nil, terminal.Yeni(terminal.TmuxYolu("/yok/tmux"))),
		Kayit:    slog.New(slog.DiscardHandler),
	}).Handler
	iste := func(yol string, kimlikli bool) *httptest.ResponseRecorder {
		istek := httptest.NewRequest(http.MethodGet, "/", nil)
		istek.URL.Path = yol
		istek.Host, istek.Header = serveBasliklari(disKapi)
		if !kimlikli {
			istek.Header.Del("Tailscale-User-Login")
		}
		yanit := httptest.NewRecorder()
		isleyici.ServeHTTP(yanit, istek)
		return yanit
	}

	const js, css = "text/javascript; charset=utf-8", "text/css; charset=utf-8"
	// Telefon arayüzünün içe aktardığı giriş dosyaları; güncellemede yer değiştirirlerse görülsün.
	for yol, tur := range map[string]string{
		"/ucuncu-taraf/novnc/core/rfb.js":                     js,
		"/ucuncu-taraf/novnc/vendor/pako/lib/zlib/inflate.js": js,
		"/ucuncu-taraf/xterm/lib/xterm.mjs":                   js,
		"/ucuncu-taraf/xterm/addon-fit/lib/addon-fit.mjs":     js,
		"/ucuncu-taraf/xterm/css/xterm.css":                   css,
	} {
		if yanit := iste(yol, true); yanit.Code != http.StatusOK || yanit.Header().Get("Content-Type") != tur {
			t.Errorf("%s %q türüyle sunulmalıydı: %d %q", yol, tur, yanit.Code, yanit.Header().Get("Content-Type"))
		}
	}

	turler := map[string]string{".js": js, ".mjs": js, ".css": css}
	err := fs.WalkDir(arayuz, "ucuncu-taraf", func(dosya string, girdi fs.DirEntry, err error) error {
		if err != nil || girdi.IsDir() {
			return err
		}
		icerik, err := fs.ReadFile(arayuz, dosya)
		if err != nil {
			return err
		}
		yanit := iste("/"+dosya, true)
		if yanit.Code != http.StatusOK || !bytes.Equal(yanit.Body.Bytes(), icerik) {
			t.Errorf("%s olduğu gibi sunulmalıydı: %d", dosya, yanit.Code)
		}
		if tur, betik := turler[path.Ext(dosya)]; betik && yanit.Header().Get("Content-Type") != tur {
			t.Errorf("%s türü %q olmalıydı: %q", dosya, tur, yanit.Header().Get("Content-Type"))
		}
		if yanit := iste("/"+dosya, false); yanit.Code != http.StatusForbidden || bytes.Contains(yanit.Body.Bytes(), icerik) {
			t.Errorf("%s kimliksiz isteğe verilmemeliydi: %d", dosya, yanit.Code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, yol := range []string{
		"/ucuncu-taraf", "/ucuncu-taraf/", "/ucuncu-taraf/novnc/core", "/ucuncu-taraf/novnc/core/olmayan.js",
		"/ucuncu-taraf/xterm/lib/xterm.mjs.map", "/ucuncu-taraf/../index.html", "/ucuncu-taraf/novnc/core/RFB.js",
	} {
		if yanit := iste(yol, true); yanit.Code != http.StatusForbidden {
			t.Errorf("%s listede yok, 403 almalıydı: %d", yol, yanit.Code)
		}
	}
}

func kayitMetni(t *testing.T, klasor string) string {
	t.Helper()
	dosyalar, err := filepath.Glob(filepath.Join(klasor, "*.log"))
	if err != nil || len(dosyalar) == 0 {
		t.Fatalf("kayıt dosyası bulunamadı: %v %v", klasor, err)
	}
	var metin strings.Builder
	for _, d := range dosyalar {
		icerik, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		metin.Write(icerik)
	}
	return metin.String()
}

// Serve süreci servisten ayrı bir süreç grubundadır; kapatılmazsa Mac'in kapısı açık kalır.
func TestIkiliKapanistaServeKalmaz(t *testing.T) {
	ornekler := []struct {
		ad         string
		kapi       int
		argumanlar []string
		inatci     bool
		kapat      func(*altSurec) error
		sinir      time.Duration
	}{
		{ad: "stdin", kapi: disKapi, kapat: func(s *altSurec) error { return s.stdin.Close() }, sinir: time.Second},
		{ad: "SIGTERM ve baska dis kapi", kapi: 7448, argumanlar: []string{"--gelistirme", "--dis-kapi", "7448"},
			kapat: func(s *altSurec) error { return s.komut.Process.Signal(syscall.SIGTERM) }, sinir: time.Second},
		// Hem serve hem yarım bir HTTP isteği birer saniye bekletir; art arda beklenselerdi
		// uygulamanın SIGTERM'i (2. saniye) gelmeden bitmezdi.
		{ad: "SIGTERM'e uymayan serve ve yarim istek", kapi: disKapi, inatci: true,
			kapat: func(s *altSurec) error { return s.stdin.Close() }, sinir: 2 * time.Second},
	}
	for _, orn := range ornekler {
		t.Run(orn.ad, func(t *testing.T) {
			t.Parallel()
			o := yeniAltOrtam(t)
			if orn.inatci {
				o.ek = []string{inatciOrtami + "=1"}
			}
			s := altSurecBaslat(t, o, append([]string{"--port", "0"}, orn.argumanlar...)...)
			s.satirlar(t, satirKapali, satirKimseYok)
			s.yolla(t, `{"tip":"erisim","acik":true}`)
			s.satirlar(t, satirHazirlaniyor, satirAcik(orn.kapi))

			adres := adresBekle(t, s.adresKanali)
			yanit := serveIstegi(t, adres, "/", orn.kapi)
			csp := yanit.Header.Get("Content-Security-Policy")
			if yanit.StatusCode != http.StatusOK || !strings.Contains(csp, fmt.Sprintf(":%d", orn.kapi)) {
				t.Fatalf("gömülü arayüz aynı kapıya izin vererek sunulmalıydı: %d %q", yanit.StatusCode, csp)
			}
			acik := acikServeler(o.serveler)
			if len(acik) != 1 {
				t.Fatalf("tek serve süreci bekleniyordu: %v", acik)
			}
			for _, satir := range acik {
				if satir != fmt.Sprintf("%d http://%s", orn.kapi, adres) {
					t.Fatalf("serve gerçek porta yönelmeliydi: %q (dinleyici %s)", satir, adres)
				}
			}

			if orn.inatci {
				yarim, err := net.Dial("tcp4", adres)
				if err != nil {
					t.Fatal(err)
				}
				defer yarim.Close()
				if _, err := io.WriteString(yarim, "GET / HTTP/1.1\r\nHost: x\r\n"); err != nil {
					t.Fatal(err)
				}
			}

			basla := time.Now()
			if err := orn.kapat(s); err != nil {
				t.Fatal(err)
			}
			if err := cikisBekle(t, s.cikisKanali); err != nil {
				t.Fatalf("çıkış kodu 0 bekleniyordu: %v", err)
			}
			if sure := time.Since(basla); sure > orn.sinir {
				t.Errorf("kapanış %v içinde bitmeliydi, %v sürdü", orn.sinir, sure)
			} else {
				t.Logf("kapanış %v sürdü", sure.Round(time.Millisecond))
			}
			if acik := acikServeler(o.serveler); len(acik) != 0 {
				t.Errorf("serve süreci kalmamalıydı: %v", acik)
			}
			if _, err := os.Stat(filepath.Join(o.veri, "serve.pid")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("süreç dosyası silinmeliydi: %v", err)
			}
		})
	}
}

// Servis çökerse serve süreci yaşar; yeniden açılan servis onu temizleyip erişimi kendisi açar.
func TestIkiliCokmeSonrasiErisimGeriGelir(t *testing.T) {
	t.Parallel()
	o := yeniAltOrtam(t)
	ilk := altSurecBaslat(t, o, "--port", "0")
	ilk.satirlar(t, satirKapali, satirKimseYok)
	ilk.yolla(t, `{"tip":"erisim","acik":true}`)
	ilk.satirlar(t, satirHazirlaniyor, satirAcik(disKapi))
	if err := ilk.komut.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cikisBekle(t, ilk.cikisKanali)
	artiklar := acikServeler(o.serveler)
	if len(artiklar) != 1 {
		t.Fatalf("çöken servisin serve süreci arkada kalmış olmalıydı: %v", artiklar)
	}

	ikinci := altSurecBaslat(t, o, "--port", "0")
	ikinci.satirlar(t, satirHazirlaniyor, satirKimseYok, satirAcik(disKapi))
	acik := acikServeler(o.serveler)
	for pid := range artiklar {
		if _, yasiyor := acik[pid]; yasiyor {
			t.Fatalf("artık süreç temizlenmeliydi: %d", pid)
		}
	}
	if len(acik) != 1 {
		t.Fatalf("yalnızca yeni serve açık olmalıydı: %v", acik)
	}
	if err := ikinci.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cikisBekle(t, ikinci.cikisKanali); err != nil {
		t.Fatal(err)
	}
}

func TestIkiliVarsayilanKlasorler(t *testing.T) {
	ornekler := []struct {
		ad          string
		argumanlar  []string
		veri, kayit string
		olmayan     string
	}{
		{"uygulama", nil, "Library/Application Support/Yaver", "Library/Logs/Yaver", "Library/Application Support/Yaver-gelistirme"},
		{"gelistirme", []string{"--gelistirme"}, "Library/Application Support/Yaver-gelistirme", "Library/Logs/Yaver/gelistirme", "Library/Application Support/Yaver"},
	}
	for _, orn := range ornekler {
		t.Run(orn.ad, func(t *testing.T) {
			o := yeniAltOrtam(t)
			s := komutBaslat(t, o.komut(append([]string{"--port", "0"}, orn.argumanlar...)...))
			s.satirlar(t, satirKapali, satirKimseYok)
			s.yolla(t, `{"tip":"erisim","acik":false}`)
			s.satirlar(t, satirKapali)
			if err := s.komut.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			if err := cikisBekle(t, s.cikisKanali); err != nil {
				t.Fatal(err)
			}
			bilgi, err := os.Stat(filepath.Join(o.ev, orn.veri))
			if err != nil || bilgi.Mode().Perm() != 0o700 {
				t.Fatalf("veri klasörü yalnızca sahibine açık olmalıydı: %v %v", bilgi, err)
			}
			if _, err := os.Stat(filepath.Join(o.ev, orn.veri, "ayarlar.json")); err != nil {
				t.Fatalf("ayar veri klasörüne yazılmalıydı: %v", err)
			}
			kayitMetni(t, filepath.Join(o.ev, orn.kayit))
			if _, err := os.Stat(filepath.Join(o.ev, orn.olmayan)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("öbür kipin klasörüne dokunulmamalıydı: %v", err)
			}
		})
	}
}

// Kayıt klasörü açılamasa da servis çalışır.
func TestIkiliKayitsizCalisir(t *testing.T) {
	o := yeniAltOrtam(t)
	if err := os.WriteFile(filepath.Join(o.veri, "kayit"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := altSurecBaslat(t, o, "--port", "0")
	s.satirlar(t, satirKapali, satirKimseYok)
	stderrIcerikBekle(t, s, "kayıtsız sürülüyor")
	_ = s.stdin.Close()
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Fatal(err)
	}
}

func TestIkiliSinyalKapanisi(t *testing.T) {
	sinyaller := []struct {
		ad     string
		sinyal syscall.Signal
	}{
		{ad: "SIGINT", sinyal: syscall.SIGINT},
		{ad: "SIGTERM", sinyal: syscall.SIGTERM},
	}

	for _, o := range sinyaller {
		t.Run(o.ad, func(t *testing.T) {
			s := altSurecBaslat(t, yeniAltOrtam(t), "--port", "0")
			_ = satirBekle(t, s.stdoutSatir)
			_ = adresBekle(t, s.adresKanali)

			if err := s.komut.Process.Signal(o.sinyal); err != nil {
				t.Fatalf("%s gönderilemedi: %v", o.ad, err)
			}
			if err := cikisBekle(t, s.cikisKanali); err != nil {
				t.Fatalf("%s sonrası çıkış kodu 0 bekleniyordu, alınan hata: %v", o.ad, err)
			}

			tumStdoutJSONDogrula(t, <-s.stdoutBitti)
		})
	}
}

func TestIkiliGelistirmeKipiStdinSonrasiYasar(t *testing.T) {
	s := altSurecBaslat(t, yeniAltOrtam(t), "--port", "0", "--gelistirme")
	_ = satirBekle(t, s.stdoutSatir)
	adres := adresBekle(t, s.adresKanali)

	if err := s.stdin.Close(); err != nil {
		t.Fatalf("stdin kapatılamadı: %v", err)
	}
	stderrIcerikBekle(t, s, "geliştirme kipinde çalışmayı sürdürüyor")

	istekCtx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()

	istek, err := http.NewRequestWithContext(istekCtx, http.MethodGet, "http://"+adres+"/api/kimlik", nil)
	if err != nil {
		t.Fatalf("istek kurulamadı: %v", err)
	}
	yanit, err := http.DefaultClient.Do(istek)
	if err != nil {
		t.Fatalf("stdin kapandıktan sonra HTTP isteği başarısız: %v", err)
	}
	govde, _ := io.ReadAll(yanit.Body)
	_ = yanit.Body.Close()
	if yanit.StatusCode != http.StatusForbidden {
		t.Fatalf("beklenen 403, alınan %d (%s)", yanit.StatusCode, govde)
	}

	kokIstek, err := http.NewRequestWithContext(istekCtx, http.MethodGet, "http://"+adres+"/", nil)
	if err != nil {
		t.Fatalf("kök istek kurulamadı: %v", err)
	}
	kokYanit, err := http.DefaultClient.Do(kokIstek)
	if err != nil {
		t.Fatalf("kök istek başarısız: %v", err)
	}
	_ = kokYanit.Body.Close()
	if kokYanit.StatusCode != http.StatusForbidden {
		t.Fatalf("kök için 403 bekleniyordu, alınan %d", kokYanit.StatusCode)
	}

	if err := s.komut.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM gönderilemedi: %v", err)
	}
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Fatalf("SIGTERM sonrası çıkış kodu 0 bekleniyordu, alınan hata: %v", err)
	}

	tumStdoutJSONDogrula(t, <-s.stdoutBitti)
}

func TestIkiliUygulamaCokmesiKopukStdout(t *testing.T) {
	o := yeniAltOrtam(t)
	komut := o.komut("--veri", o.veri, "--port", "0")
	stdin, err := komut.StdinPipe()
	if err != nil {
		t.Fatalf("stdin borusu açılamadı: %v", err)
	}
	stdout, err := komut.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout borusu açılamadı: %v", err)
	}
	stderr, err := komut.StderrPipe()
	if err != nil {
		t.Fatalf("stderr borusu açılamadı: %v", err)
	}

	if err := komut.Start(); err != nil {
		t.Fatalf("ikili başlatılamadı: %v", err)
	}
	t.Cleanup(func() {
		if komut.Process != nil {
			_ = komut.Process.Kill()
		}
	})

	stderrBitti := make(chan struct{})
	go func() {
		defer close(stderrBitti)
		_, _ = io.Copy(io.Discard, stderr)
	}()

	ilkSatirKanali := make(chan string, 1)
	go func() {
		okuyucu := bufio.NewReader(stdout)
		satir, err := okuyucu.ReadString('\n')
		if err == nil {
			ilkSatirKanali <- strings.TrimSuffix(satir, "\n")
		}
		close(ilkSatirKanali)
	}()

	ilk := satirBekle(t, ilkSatirKanali)
	if ilk != satirKapali {
		t.Fatalf("beklenmeyen ilk satır: %s", ilk)
	}

	// Uygulama çökmesini benzet: stdout okuma ucunu kapat, servis kopuk boruya yazsın, ardından stdin kapansın.
	if err := stdout.Close(); err != nil {
		t.Fatalf("stdout kapatılamadı: %v", err)
	}
	if _, err := io.WriteString(stdin, `{"tip":"cihazlariIste"}`+"\n"); err != nil {
		t.Fatalf("stdin yazma hatası: %v", err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatalf("stdin kapatılamadı: %v", err)
	}

	cikisKanali := make(chan error, 1)
	go func() {
		<-stderrBitti
		cikisKanali <- komut.Wait()
	}()

	if err := cikisBekle(t, cikisKanali); err != nil {
		t.Fatalf("kopuk stdout sonrası süreç sinyalle ölmeden 0 ile bitmeliydi, alınan: %v", err)
	}
}

func TestSurumVeGecersizBayraklar(t *testing.T) {
	kos := func(argumanlar ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		kod := calistir(argumanlar, strings.NewReader(""), &stdout, &stderr, testOrtami(0))
		return kod, stdout.String(), stderr.String()
	}
	if kod, stdout, stderr := kos("--surum"); kod != 0 || strings.TrimSpace(stdout) != surum || stderr != "" {
		t.Fatalf("sürüm yazılıp 0 ile çıkılmalıydı: %d %q %q", kod, stdout, stderr)
	}

	ornekler := []struct {
		argumanlar []string
		neden      string
	}{
		{[]string{"--port", "-1"}, "geçersiz port"},
		{[]string{"--port", "65536"}, "geçersiz port"},
		{[]string{"--dis-kapi", "7448"}, "yalnızca --gelistirme"},
		{[]string{"--dis-kapi", "7443"}, "yalnızca --gelistirme"},
		{[]string{"--gelistirme", "--dis-kapi", "0"}, "geçersiz dış kapı"},
		{[]string{"--gelistirme", "--dis-kapi", "65536"}, "geçersiz dış kapı"},
		{[]string{"--veri", ""}, "--veri boş olamaz"},
		{[]string{"--tmux-soket", "deneme"}, "yalnızca --gelistirme"},
		{[]string{"--tmux-soket", ""}, "yalnızca --gelistirme"},
		{[]string{"--gelistirme", "--tmux-soket", ""}, "geçersiz tmux soketi"},
		{[]string{"--gelistirme", "--tmux-soket", "../x"}, "geçersiz tmux soketi"},
		// Kullanıcının kendi sunucusunun adıdır.
		{[]string{"--gelistirme", "--tmux-soket", "default"}, "geçersiz tmux soketi"},
		{[]string{"--gelistirme", "--tmux-soket", "Default"}, "geçersiz tmux soketi"},
		{[]string{"--dosya-kok", "/tmp/yaver-deneme"}, "yalnızca --gelistirme"},
		{[]string{"--dosya-kok", ""}, "yalnızca --gelistirme"},
		{[]string{"--gelistirme", "--dosya-kok", ""}, "geçersiz ortak klasör"},
		{[]string{"--gelistirme", "--dosya-kok", "goreli/klasor"}, "geçersiz ortak klasör"},
		{[]string{"--pano-adi", "find"}, "yalnızca --gelistirme"},
		{[]string{"--pano-adi", ""}, "yalnızca --gelistirme"},
		{[]string{"--gelistirme", "--pano-adi", ""}, "geçersiz pano adı"},
		{[]string{"--gelistirme", "--pano-adi", "baska"}, "geçersiz pano adı"},
		{[]string{"--gelistirme", "--pano-adi", "General"}, "geçersiz pano adı"},
		{[]string{"fazla"}, "beklenmeyen argüman"},
		{[]string{"--olmayan"}, "olmayan"},
	}
	for _, o := range ornekler {
		if kod, stdout, stderr := kos(o.argumanlar...); kod != 2 || stdout != "" || !strings.Contains(stderr, o.neden) {
			t.Errorf("%v: 2 kodu ve %q bekleniyordu: %d %q %q", o.argumanlar, o.neden, kod, stdout, stderr)
		}
	}
}

type pipeKosusu struct {
	stdinYaz       *io.PipeWriter
	ilkSatirKanali chan string
	adresKanali    chan string
	sonucKanali    chan int
}

func pipeCalistir(t *testing.T, kapanisSuresi time.Duration) *pipeKosusu {
	t.Helper()
	argumanlar := []string{"--port", "0", "--veri", t.TempDir()}
	stdinOku, stdinYaz := io.Pipe()
	stdoutOku, stdoutYaz := io.Pipe()
	stderrOku, stderrYaz := io.Pipe()

	k := &pipeKosusu{
		stdinYaz:       stdinYaz,
		ilkSatirKanali: make(chan string, 1),
		adresKanali:    make(chan string, 1),
		sonucKanali:    make(chan int, 1),
	}

	go func() {
		tarayici := bufio.NewScanner(stdoutOku)
		if tarayici.Scan() {
			k.ilkSatirKanali <- tarayici.Text()
		}
		for tarayici.Scan() {
		}
		close(k.ilkSatirKanali)
	}()

	go func() {
		tarayici := bufio.NewScanner(stderrOku)
		gonderildi := false
		for tarayici.Scan() {
			if !gonderildi {
				if adr := stderrAdresAyikla(tarayici.Text()); adr != "" {
					gonderildi = true
					k.adresKanali <- adr
				}
			}
		}
		close(k.adresKanali)
	}()

	go func() {
		kod := calistir(argumanlar, stdinOku, stdoutYaz, stderrYaz, testOrtami(kapanisSuresi))
		_ = stdoutYaz.Close()
		_ = stderrYaz.Close()
		k.sonucKanali <- kod
	}()

	return k
}

func TestAnaDonguPipeVeAcikBaglantiKapanisi(t *testing.T) {
	t.Run("stdin kapaninca doner", func(t *testing.T) {
		k := pipeCalistir(t, varsayilanKapanisSuresi)

		ilk := satirBekle(t, k.ilkSatirKanali)
		if ilk != satirKapali {
			t.Fatalf("beklenmeyen ilk satır: %s", ilk)
		}

		_ = k.stdinYaz.Close()
		select {
		case kod := <-k.sonucKanali:
			if kod != 0 {
				t.Fatalf("beklenen çıkış kodu 0, alınan %d", kod)
			}
		case <-time.After(beklemeUstSuresi):
			t.Fatalf("calistir stdin kapanınca dönmedi")
		}
	})

	t.Run("acik HTTP baglantisi varken sure sinirinda doner", func(t *testing.T) {
		k := pipeCalistir(t, 250*time.Millisecond)

		_ = satirBekle(t, k.ilkSatirKanali)
		adres := adresBekle(t, k.adresKanali)

		// Yarım bırakılmış HTTP isteği bağlantıyı etkin durumda tutar;
		// Shutdown süresinin dolup Close'a düşerek bağlantıyı zorla kapatması sınanır.
		baglanti, err := net.DialTimeout("tcp4", adres, 2*time.Second)
		if err != nil {
			t.Fatalf("sunucuya bağlanılamadı: %v", err)
		}
		defer baglanti.Close()
		if _, err := io.WriteString(baglanti, "GET /api/kimlik HTTP/1.1\r\nHost: 127.0.0.1\r\n"); err != nil {
			t.Fatalf("yarım istek yazılamadı: %v", err)
		}

		baslangic := time.Now()
		_ = k.stdinYaz.Close()

		select {
		case kod := <-k.sonucKanali:
			if kod != 0 {
				t.Fatalf("beklenen çıkış kodu 0, alınan %d", kod)
			}
		case <-time.After(beklemeUstSuresi):
			t.Fatalf("açık HTTP bağlantısı kapanışı asılı bıraktı")
		}

		if gecen := time.Since(baslangic); gecen > 5*time.Second {
			t.Fatalf("kapanış çok uzun sürdü: %v", gecen)
		}

		_ = baglanti.SetReadDeadline(time.Now().Add(2 * time.Second))
		var tampon [1]byte
		_, err = baglanti.Read(tampon[:])
		if err == nil {
			t.Fatalf("kapanış sonrası istemci bağlantısı hâlâ veri veriyor")
		}
		var agHatasi net.Error
		if errors.As(err, &agHatasi) && agHatasi.Timeout() {
			t.Fatalf("kapanış sonrası istemci bağlantısı kapatılmamış (okuma zaman aşımına uğradı)")
		}
	})

	t.Run("stdin okuma hatasi kapanis gibi ele alinir", func(t *testing.T) {
		k := pipeCalistir(t, varsayilanKapanisSuresi)

		_ = satirBekle(t, k.ilkSatirKanali)
		_ = k.stdinYaz.CloseWithError(errors.New("yapay okuma hatası"))

		select {
		case kod := <-k.sonucKanali:
			if kod != 0 {
				t.Fatalf("stdin okuma hatasında çıkış kodu 0 bekleniyordu, alınan %d", kod)
			}
		case <-time.After(beklemeUstSuresi):
			t.Fatalf("calistir stdin okuma hatasında dönmedi")
		}
	})
}
