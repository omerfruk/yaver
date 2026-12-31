package servis

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

// Buradaki testlerde yalnızca Tailscale'in komutu sahtedir; tailnet, yetki, gecis, kayit
// ve api paketleri gerçektir ve istekler ileti borusundan, HTTP'den girer.

// acilisPayi, tailnet paketinin serve'ün açıldığını görmesine yeten sanal süredir.
const acilisPayi = time.Second

// macAdresi, bu Mac'in kendi tailnet adresidir.
const macAdresi = "100.64.0.1"

const sahteDurumJSON = `{
	"BackendState": "Running",
	"Self": {"ID": "nMac", "HostName": "Örnek", "DNSName": "ornek-mac.tail1234.ts.net.", "OS": "macOS", "UserID": 1, "Online": true, "TailscaleIPs": ["100.64.0.1", "fd7a:115c:a1e0::1"]},
	"Peer": {
		"a": {"ID": "nTel", "HostName": "tel", "DNSName": "ornek-telefon.tail1234.ts.net.", "OS": "iOS", "UserID": 1, "Online": true, "TailscaleIPs": ["100.64.0.7", "fd7a:115c:a1e0::7"]},
		"b": {"ID": "nBaska", "HostName": "baska", "DNSName": "baskasi.tail1234.ts.net.", "OS": "linux", "UserID": 2, "Online": true, "TailscaleIPs": ["100.64.0.9"]}
	},
	"User": {"1": {"ID": 1, "LoginName": "Kullanici@example.com"}, "2": {"ID": 2, "LoginName": "baska@example.com"}},
	"MagicDNSSuffix": "tail1234.ts.net",
	"CertDomains": ["ornek-mac.tail1234.ts.net"]
}`

type sahteKomut struct {
	kilit  sync.Mutex
	surec  *sahteSurec
	acilis int
}

func (k *sahteKomut) acikSurec() *sahteSurec {
	k.kilit.Lock()
	defer k.kilit.Unlock()
	if k.surec == nil || k.surec.bittiMi() {
		return nil
	}
	return k.surec
}

func (k *sahteKomut) Calistir(_ context.Context, _ string, argumanlar ...string) ([]byte, error) {
	switch strings.Join(argumanlar, " ") {
	case "status --json":
		return []byte(sahteDurumJSON), nil
	case "serve status --json":
		s := k.acikSurec()
		if s == nil {
			return []byte("{}"), nil
		}
		return fmt.Appendf(nil, `{"Foreground":{"x":{"TCP":{"7443":{"HTTPS":true}},"Web":{"ornek-mac.tail1234.ts.net:7443":{"Handlers":{"/":{"Proxy":%q}}}}}}}`, s.hedef), nil
	}
	return nil, fmt.Errorf("beklenmeyen komut: %v", argumanlar)
}

func (k *sahteKomut) Baslat(_ string, argumanlar ...string) (tailnet.Surec, error) {
	if len(argumanlar) != 3 || argumanlar[0] != "serve" || argumanlar[1] != "--https=7443" {
		return nil, fmt.Errorf("beklenmeyen serve komutu: %v", argumanlar)
	}
	oku, yaz := io.Pipe()
	s := &sahteSurec{hedef: argumanlar[2], stdout: oku, stdoutYaz: yaz, bitti: make(chan struct{})}
	k.kilit.Lock()
	k.surec = s
	k.acilis++
	k.kilit.Unlock()
	return s, nil
}

func (k *sahteKomut) SinyalYolla(int, syscall.Signal) error { return nil }

type sahteSurec struct {
	hedef     string
	stdout    *io.PipeReader
	stdoutYaz *io.PipeWriter
	birKez    sync.Once
	bitti     chan struct{}
}

func (s *sahteSurec) Pid() int          { return 4242 }
func (s *sahteSurec) Stdout() io.Reader { return s.stdout }
func (s *sahteSurec) Stderr() io.Reader { return strings.NewReader("") }
func (s *sahteSurec) Bekle() error      { <-s.bitti; return nil }
func (s *sahteSurec) Sinyal(syscall.Signal) error {
	s.birKez.Do(func() {
		close(s.bitti)
		_ = s.stdoutYaz.Close()
	})
	return nil
}

func (s *sahteSurec) bittiMi() bool {
	select {
	case <-s.bitti:
		return true
	default:
		return false
	}
}

// koprusuz, iki köprünün de yerini tutar; onların uçtan uca testleri kendi paketlerindedir.
type koprusuz struct{}

func (koprusuz) ServeHTTP(http.ResponseWriter, *http.Request) {}
func (koprusuz) Acik() bool                                   { return false }
func (koprusuz) TmuxVar() bool                                { return true }

type tamDuzenek struct {
	*duzenek
	komut  *sahteKomut
	stdin  *io.PipeWriter
	http   http.Handler
	gunluk *satirlar
	pano   *bellekPano
	ortak  string // ortak klasör; testin geçici klasörünün altındadır
}

// tamKur, main'in kurduğu bağlantıları kurar.
func tamKur(t *testing.T, klasor string) *tamDuzenek {
	t.Helper()
	komut := &sahteKomut{}
	k, err := kayit.Ac(filepath.Join(klasor, "kayit"))
	if err != nil {
		t.Fatal(err)
	}
	cikti, gunluk := &satirlar{}, &satirlar{}
	yazici := ileti.YeniYazici(cikti)
	terminaller := &sahteTerminal{yol: testTmux}
	tailscale := tailnet.Yeni(
		tailnet.CLIYoluIle("/sahte/tailscale"),
		tailnet.CalistiriciIle(komut),
		tailnet.KlasorIle(klasor),
		tailnet.KapiIle(testKapi),
		tailnet.SertifikaIle(func(context.Context, string) error { return nil }),
	)
	panosu, ortak := &bellekPano{}, filepath.Join(klasor, "ortak")
	srv := Yeni(Secenekler{
		VeriKlasoru: klasor,
		Kapi:        testKapi,
		Tailnet:     tailscale,
		Terminal:    terminaller,
		Kurulum:     sahteKurulum(tailscale),
		Yazici:      yazici,
		Kayit:       k,
		DosyaKok:    ortak,
		Pano:        panosu,
	})
	sunucu := api.YeniSunucu(api.Secenekler{
		Surum:    "1.2.3",
		Arayuz:   fstest.MapFS{"index.html": {Data: []byte("sayfa")}},
		Yetki:    api.Yetki{Kimlik: srv.KimlikKaynagi(), Bilet: srv.BiletDenetcisi(), Kapi: testKapi, RedBildir: srv.RedKaydet},
		Islemler: srv,
		Ekran:    koprusuz{},
		Terminal: koprusuz{},
		Kayit:    slog.New(slog.NewTextHandler(gunluk, nil)),
	})
	srv.Baslat(testPort)

	oku, yaz := io.Pipe()
	okumaBitti := make(chan struct{})
	go func() {
		defer close(okumaBitti)
		_ = ileti.Oku(oku, yazici, srv.Isleyiciler())
	}()
	d := &tamDuzenek{
		duzenek: &duzenek{t: t, srv: srv, terminal: terminaller, cikti: cikti, klasor: klasor},
		komut:   komut, stdin: yaz, http: sunucu.Handler, gunluk: gunluk, pano: panosu, ortak: ortak,
	}
	t.Cleanup(func() {
		_ = yaz.Close()
		<-okumaBitti
		d.kapat()
		_ = k.Kapat()
	})
	return d
}

func (d *tamDuzenek) yolla(satir string) {
	d.t.Helper()
	if _, err := io.WriteString(d.stdin, satir+"\n"); err != nil {
		d.t.Fatal(err)
	}
}

// iste, tailscale serve'ün arka uca ilettiği biçimde istek yollar.
func (d *tamDuzenek) iste(yontem, yol string, govde any) (int, map[string]any) {
	d.t.Helper()
	var icerik bytes.Buffer
	if govde != nil {
		if err := json.NewEncoder(&icerik).Encode(govde); err != nil {
			d.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(yontem, yol, &icerik)
	r.Host = testDNS + ":7443"
	r.Header.Set("X-Forwarded-Host", r.Host)
	r.Header.Set("X-Forwarded-For", telefonAdresi.String())
	r.Header.Set("Tailscale-User-Login", testSahip)
	r.Header.Set("Origin", testAdres)
	if govde != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	d.http.ServeHTTP(rec, r)
	var yanit map[string]any
	if yol != "/" {
		if err := json.Unmarshal(rec.Body.Bytes(), &yanit); err != nil {
			d.t.Fatalf("%s %s JSON dönmeliydi: %d %q", yontem, yol, rec.Code, rec.Body.String())
		}
	}
	return rec.Code, yanit
}

func (d *tamDuzenek) isteDogrula(yontem, yol string, govde any, durum int, hata string) map[string]any {
	d.t.Helper()
	alinan, yanit := d.iste(yontem, yol, govde)
	if alinan != durum || (hata != "" && yanit["hata"] != hata) {
		d.t.Fatalf("%s %s: beklenen %d %s, alınan %d %v", yontem, yol, durum, hata, alinan, yanit)
	}
	return yanit
}

func TestUctanUca(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		klasor := t.TempDir()
		d := tamKur(t, klasor)
		d.bekle(satirKapali, satirKimseYok)

		herYol := []struct{ yontem, yol string }{
			{"GET", "/"}, {"GET", "/api/kimlik"}, {"GET", "/api/cihazlar"}, {"POST", "/api/bilet"},
			{"GET", "/api/dosyalar"}, {"POST", "/api/dosyalar"}, {"GET", "/api/dosyalar/a.txt"}, {"GET", "/api/pano"}, {"POST", "/api/pano"},
		}
		hepsiKapali := func() {
			t.Helper()
			for _, u := range herYol {
				if durum, _ := d.iste(u.yontem, u.yol, nil); durum != 403 {
					t.Fatalf("erişim kapalıyken %s 403 olmalıydı: %d", u.yol, durum)
				}
			}
		}
		hepsiKapali()

		d.yolla(`{"tip":"erisim","acik":true}`)
		time.Sleep(acilisPayi)
		d.bekle(satirHazirlaniyor, satirAcik)
		if s := d.komut.acikSurec(); s == nil || s.hedef != fmt.Sprintf("http://127.0.0.1:%d", testPort) {
			t.Fatalf("serve gerçek porta yönelmeliydi: %+v", s)
		}
		if durum, _ := d.iste("GET", "/", nil); durum != 200 {
			t.Fatalf("arayüz açılmalıydı: %d", durum)
		}
		// Telefon hiçbir ön iş yapmadan, yalnızca Tailscale kimliğiyle her uca ulaşır.
		if kimlik := d.isteDogrula("GET", "/api/kimlik", nil, 200, ""); kimlik["ad"] != "ornek-mac" || kimlik["surum"] != "1.2.3" {
			t.Fatalf("beklenmeyen kimlik: %v", kimlik)
		}
		cihazlar := d.isteDogrula("GET", "/api/cihazlar", nil, 200, "")["cihazlar"].([]any)
		if len(cihazlar) != 2 || cihazlar[0].(map[string]any)["buCihaz"] != true {
			t.Fatalf("yalnızca sahibin cihazları, bu Mac başta bekleniyordu: %v", cihazlar)
		}
		// Kalkan eşleştirme ucu hiçbir şey yapmaz.
		d.isteDogrula("POST", "/api/eslestir", map[string]string{"kod": "000000", "cihazAdi": "x"}, 403, "izin-yok")
		d.bekle()
		d.yolla(`{"tip":"cihazlariIste"}`)
		if alinan := d.al(); len(alinan) != 1 || !strings.Contains(alinan[0], "ornek-telefon") || strings.Contains(alinan[0], "baskasi") {
			t.Fatalf("tailnet cihazları bekleniyordu: %v", alinan)
		}
		bilet := d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "ekran"}, 200, "")["bilet"].(string)
		d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "baska"}, 400, "tur-gecersiz")
		if id, _, tamam := d.srv.BiletDenetcisi().BiletKullan(bilet, "ekran", ""); !tamam || id != telefon.ID {
			t.Fatalf("bilet isteyen telefonun olmalıydı: %q", id)
		}

		kesildi := make(chan struct{})
		d.baglantiAc(telefon.ID, gecis.TurEkran, func() { close(kesildi) })
		if alinan := d.al(); len(alinan) != 2 || !strings.Contains(alinan[0], `"tip":"bagliCihazlar","cihazlar":[{"id":"nTel","ad":"ornek-telefon"`) {
			t.Fatalf("bağlanan telefon bildirilmeliydi: %v", alinan)
		}
		d.yolla(`{"tip":"baglantilariKes","id":"nTel"}`)
		d.bekle(satirKimseYok, satirAcik)
		<-kesildi

		// Erişimi kapatma: açık bağlantı ve her uç aynı anda biter.
		ikinciKesildi := make(chan struct{})
		d.baglantiAc(telefon.ID, gecis.TurTerminal, func() { close(ikinciKesildi) })
		d.al()
		d.yolla(`{"tip":"erisim","acik":false}`)
		alinan := d.al()
		// Kapanan bağlantının bildirimi ile "kapali" durumu ayrı yollardan gelir; hangisinin önce
		// yazılacağı belli değildir. Bağlayıcı olan son durumun "kapali" olmasıdır.
		sonDurum := ""
		for _, satir := range alinan {
			if strings.HasPrefix(satir, `{"tip":"durum"`) {
				sonDurum = satir
			}
		}
		if sonDurum != satirKapali || !slices.Contains(alinan, satirKimseYok) {
			t.Fatalf("kapali durumu ve boş liste bekleniyordu: %v", alinan)
		}
		<-ikinciKesildi
		if d.komut.acikSurec() != nil {
			t.Fatal("serve süreci kapanmalıydı")
		}
		hepsiKapali()

		// Kayıtta ve günlükte ne bilet ne telefonun adresi vardır.
		d.kapat()
		metin := d.kayitMetni() + d.gunluk.al()
		for ad, sir := range map[string]string{"bilet": bilet, "adres": telefonAdresi.String()} {
			if strings.Contains(metin, sir) {
				t.Errorf("%s kayda düşmüş:\n%s", ad, metin)
			}
		}
		for _, olay := range []string{"erisim-acildi", "baglantilar-kesildi", "erisim-kapandi", "yetki-reddi", "baglanti-basladi"} {
			if !strings.Contains(metin, "olay="+olay+" ") && !strings.Contains(metin, "olay="+olay+"\n") {
				t.Errorf("kayıtta %s olayı yok", olay)
			}
		}
		dosyaIzniDogrula(t, filepath.Join(klasor, ayarDosyaAdi))
	})
}

func dosyaIzniDogrula(t *testing.T, yol string) {
	t.Helper()
	bilgi, err := os.Stat(yol)
	if err != nil || bilgi.Mode().Perm() != 0o600 {
		t.Fatalf("%s yalnızca sahibine açık olmalı: %v %v", filepath.Base(yol), bilgi, err)
	}
}

// Başka birinin makinesindeki sayfayı telefonunda açan kullanıcı, o sayfaya Mac'ini açmaz.
func TestUctanUcaBaskasininSayfasi(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := tamKur(t, t.TempDir())
		d.yolla(`{"tip":"erisim","acik":true}`)
		time.Sleep(acilisPayi)
		d.al()
		for kaynak, durum := range map[string]int{
			"https://ornek-telefon.tail1234.ts.net:7443": 200, "https://baskasi.tail1234.ts.net:7443": 403,
		} {
			rec := d.hamIste("POST", "/api/bilet", "application/json", `{"tur":"terminal"}`, func(r *http.Request) { r.Header.Set("Origin", kaynak) })
			if rec.Code != durum {
				t.Errorf("%s: beklenen %d, alınan %d", kaynak, durum, rec.Code)
			}
		}
	})
}

// Yabancı biri tailnet'ten ulaşsa da zincir bağlıyken sahibin uçlarını göremez.
func TestUctanUcaBaskaKullanici(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := tamKur(t, t.TempDir())
		d.yolla(`{"tip":"erisim","acik":true}`)
		time.Sleep(acilisPayi)
		d.al()
		r := httptest.NewRequest("GET", "/api/kimlik", nil)
		r.Host = testDNS + ":7443"
		r.Header.Set("X-Forwarded-Host", r.Host)
		r.Header.Set("Tailscale-User-Login", "baska@example.com")
		rec := httptest.NewRecorder()
		d.http.ServeHTTP(rec, r)
		if rec.Code != 403 {
			t.Fatalf("başka kullanıcı reddedilmeliydi: %d", rec.Code)
		}
	})
}

func TestUctanUcaServeOlurseYenidenAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := tamKur(t, t.TempDir())
		d.yolla(`{"tip":"erisim","acik":true}`)
		time.Sleep(acilisPayi)
		d.al()
		_ = d.komut.acikSurec().Sinyal(syscall.SIGKILL)
		d.bekle(satirHazirlaniyor)
		d.isteDogrula("GET", "/api/kimlik", nil, 403, "izin-yok")
		time.Sleep(2 * time.Second)
		d.bekle(satirAcik)
		d.isteDogrula("GET", "/api/kimlik", nil, 200, "")
		if d.komut.acilis != 2 {
			t.Fatalf("serve bir kez daha başlatılmalıydı: %d", d.komut.acilis)
		}
	})
}
