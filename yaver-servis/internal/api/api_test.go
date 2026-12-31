package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	testDisKapi = 7443
	testDNSAdi  = "ornek-mac.tail1234.ts.net"
	testSonek   = "tail1234.ts.net"
	testHost    = "ornek-mac.tail1234.ts.net:7443"
	testSahip   = "kullanici@example.com"
)

type sahteKimlikKaynagi struct {
	sahip  string
	dnsAdi string
	sonek  string
}

func (s sahteKimlikKaynagi) Sahip() (string, bool) { return s.sahip, s.sahip != "" }
func (s sahteKimlikKaynagi) DNSAdi() string        { return s.dnsAdi }
func (s sahteKimlikKaynagi) Sonek() string         { return s.sonek }

func (sahteKimlikKaynagi) Cihaz(adres netip.Addr) (string, bool) {
	// Kimlik dolu dönse de tamam=false reddedilmelidir.
	return testCihazID, adres.String() == testAdres
}

func (s sahteKimlikKaynagi) SahibininAdi(ad string) bool {
	return ad == s.dnsAdi || ad == "obur-mac.tail1234.ts.net"
}

// taninmayan, isteği sahibin listesinde olmayan bir cihazdan gelmiş gibi yapar.
func taninmayan(r *http.Request) *http.Request {
	r.Header.Set("X-Forwarded-For", "100.64.0.99")
	return r
}

func testYetkisi() Yetki {
	return Yetki{
		Kimlik: sahteKimlikKaynagi{
			sahip:  testSahip,
			dnsAdi: testDNSAdi,
			sonek:  testSonek,
		},
		Kapi: testDisKapi,
	}
}

const ornekHTML = "<!doctype html><html lang=\"tr\"><title>Yaver</title></html>"

func testSunucusu(y Yetki, is Islemler) *http.Server {
	return kopruluSunucu(y, is, &sahteEkran{}, &sahteTerminal{})
}

func kopruluSunucu(y Yetki, is Islemler, e Ekran, term Terminal) *http.Server {
	return YeniSunucu(Secenekler{
		Surum:    "0.9.0",
		Arayuz:   fstest.MapFS{"index.html": {Data: []byte(ornekHTML)}},
		Yetki:    y,
		Islemler: is,
		Ekran:    e,
		Terminal: term,
		Kayit:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func yetkiliIstek(yontem, yol string) *http.Request {
	r := httptest.NewRequest(yontem, yol, nil)
	r.Host = testHost
	r.Header.Set("X-Forwarded-Host", testHost)
	r.Header.Set("X-Forwarded-For", testAdres)
	r.Header.Set("Tailscale-User-Login", testSahip)
	if yontem == http.MethodGet || yontem == http.MethodHead {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	} else {
		r.Header.Set("Origin", "https://"+testHost)
	}
	return r
}

func TestDinleYerelAdresVeDisIPv4Reddi(t *testing.T) {
	dinleyici, err := Dinle(0)
	if err != nil {
		t.Fatalf("Dinle(0) hata verdi: %v", err)
	}
	defer dinleyici.Close()

	tcpAdres, ok := dinleyici.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("beklenen *net.TCPAddr, alınan %T", dinleyici.Addr())
	}
	if !tcpAdres.IP.Equal(net.IPv4(127, 0, 0, 1)) {
		t.Fatalf("beklenen 127.0.0.1, alınan %s", tcpAdres.IP)
	}
	if tcpAdres.Port <= 0 {
		t.Fatalf("geçersiz seçilen port: %d", tcpAdres.Port)
	}

	sunucu := testSunucusu(Yetki{Kapi: testDisKapi}, &sahteIslemler{})
	go func() {
		_ = sunucu.Serve(dinleyici)
	}()
	defer sunucu.Close()

	yerelBaglanti, err := net.DialTimeout("tcp4", dinleyici.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("127.0.0.1 bağlantısı başarısız: %v", err)
	}
	_ = yerelBaglanti.Close()

	disAdresler := loopbackDisiIPv4ler(t)
	if len(disAdresler) == 0 {
		t.Skip("loopback dışı IPv4 adresi bulunamadı")
	}

	for _, a := range disAdresler {
		hedef := net.JoinHostPort(a.ip.String(), strconv.Itoa(tcpAdres.Port))
		baglanti, err := net.DialTimeout("tcp4", hedef, 2*time.Second)
		if err == nil {
			_ = baglanti.Close()
			t.Fatalf("loopback dışı arayüzden (%s) bağlantı kabul edildi", a.arayuz)
		}
	}
	t.Logf("loopback dışı %d IPv4 adresi denendi, hiçbiri bağlanamadı", len(disAdresler))
}

type disIPv4 struct {
	arayuz string
	ip     net.IP
}

func loopbackDisiIPv4ler(t *testing.T) []disIPv4 {
	t.Helper()
	arayuzler, err := net.Interfaces()
	if err != nil {
		t.Fatalf("ağ arayüzleri okunamadı: %v", err)
	}
	var sonuc []disIPv4
	for _, a := range arayuzler {
		if a.Flags&net.FlagUp == 0 || a.Flags&net.FlagLoopback != 0 {
			continue
		}
		adresler, err := a.Addrs()
		if err != nil {
			continue
		}
		for _, adr := range adresler {
			var ip net.IP
			switch v := adr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			v4 := ip.To4()
			if v4 == nil || v4.IsLoopback() {
				continue
			}
			sonuc = append(sonuc, disIPv4{arayuz: a.Name, ip: v4})
		}
	}
	return sonuc
}

func TestDinleDoluPorttaSiradakineGecer(t *testing.T) {
	tutucu, err := Dinle(0)
	if err != nil {
		t.Fatalf("ilk Dinle(0) hata verdi: %v", err)
	}
	defer tutucu.Close()

	doluPort := tutucu.Addr().(*net.TCPAddr).Port
	ikinci, err := Dinle(doluPort)
	if err != nil {
		t.Fatalf("Dinle(%d) sıradaki porta geçemedi: %v", doluPort, err)
	}
	defer ikinci.Close()

	secilenPort := ikinci.Addr().(*net.TCPAddr).Port
	if secilenPort <= doluPort || secilenPort > min(doluPort+azamiPortArtisi, azamiPort) {
		t.Fatalf("beklenmeyen port seçildi: %d (dolu port: %d)", secilenPort, doluPort)
	}
}

func TestDinleAralikSinirlariVeHatalar(t *testing.T) {
	t.Run("butun aday portlar dolu", func(t *testing.T) {
		var denenenler []string
		_, err := dinleAralik(10000, azamiPortArtisi, func(adres string) (net.Listener, error) {
			denenenler = append(denenenler, adres)
			return nil, syscall.EADDRINUSE
		})
		if err == nil {
			t.Fatalf("tüm portlar doluyken hata bekleniyordu")
		}
		if len(denenenler) != azamiPortArtisi+1 {
			t.Fatalf("beklenen deneme sayısı %d, alınan %d", azamiPortArtisi+1, len(denenenler))
		}
		if denenenler[0] != "127.0.0.1:10000" || denenenler[len(denenenler)-1] != "127.0.0.1:10020" {
			t.Fatalf("beklenmeyen port aralığı: ilk=%s son=%s", denenenler[0], denenenler[len(denenenler)-1])
		}
	})

	t.Run("65535 ust siniri asilmaz", func(t *testing.T) {
		var denenenler []string
		_, err := dinleAralik(65530, azamiPortArtisi, func(adres string) (net.Listener, error) {
			denenenler = append(denenenler, adres)
			return nil, syscall.EADDRINUSE
		})
		if err == nil {
			t.Fatalf("hata bekleniyordu")
		}
		if len(denenenler) != 6 {
			t.Fatalf("65530..65535 arası 6 deneme bekleniyordu, alınan %d (%v)", len(denenenler), denenenler)
		}
		if denenenler[len(denenenler)-1] != "127.0.0.1:65535" {
			t.Fatalf("son denenen adres 127.0.0.1:65535 olmalıydı, alınan %s", denenenler[len(denenenler)-1])
		}
	})

	t.Run("EADDRINUSE disindaki hata hemen doner", func(t *testing.T) {
		deneme := 0
		_, err := dinleAralik(10000, azamiPortArtisi, func(adres string) (net.Listener, error) {
			deneme++
			return nil, syscall.EACCES
		})
		if !errors.Is(err, syscall.EACCES) {
			t.Fatalf("beklenen EACCES, alınan %v", err)
		}
		if deneme != 1 {
			t.Fatalf("EADDRINUSE dışındaki hatada tek deneme bekleniyordu, alınan %d", deneme)
		}
	})

	t.Run("gecersiz port reddedilir", func(t *testing.T) {
		if _, err := Dinle(-1); err == nil {
			t.Fatalf("-1 için hata bekleniyordu")
		}
		if _, err := Dinle(65536); err == nil {
			t.Fatalf("65536 için hata bekleniyordu")
		}
	})
}

func TestHTTPAnasayfaKimlikVeRet(t *testing.T) {
	sunucu := testSunucusu(testYetkisi(), &sahteIslemler{})

	if sunucu.ReadHeaderTimeout <= 0 || sunucu.IdleTimeout <= 0 || sunucu.MaxHeaderBytes <= 0 {
		t.Fatalf("sunucu zaman aşımı/başlık sınırları ayarlanmamış: %+v", sunucu)
	}
	if sunucu.ReadTimeout != 0 || sunucu.WriteTimeout != 0 {
		t.Fatalf("ReadTimeout ve WriteTimeout 0 kalmalıdır: read=%v write=%v", sunucu.ReadTimeout, sunucu.WriteTimeout)
	}
	if !sunucu.DisableGeneralOptionsHandler {
		t.Fatalf("DisableGeneralOptionsHandler true olmalıdır")
	}
	if sunucu.ErrorLog == nil {
		t.Fatalf("ErrorLog atanmamış")
	}

	t.Run("GET kok", func(t *testing.T) {
		istek := yetkiliIstek(http.MethodGet, "/")
		kaydedici := httptest.NewRecorder()
		sunucu.Handler.ServeHTTP(kaydedici, istek)

		if kaydedici.Code != http.StatusOK {
			t.Fatalf("beklenen 200, alınan %d", kaydedici.Code)
		}
		if ct := kaydedici.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("beklenen text/html; charset=utf-8, alınan %q", ct)
		}
		if kaydedici.Body.String() != ornekHTML {
			t.Fatalf("gövde eşleşmedi: %q", kaydedici.Body.String())
		}
	})

	t.Run("GET api kimlik", func(t *testing.T) {
		istek := yetkiliIstek(http.MethodGet, "/api/kimlik")
		kaydedici := httptest.NewRecorder()
		sunucu.Handler.ServeHTTP(kaydedici, istek)

		if kaydedici.Code != http.StatusOK {
			t.Fatalf("beklenen 200, alınan %d", kaydedici.Code)
		}
		if ct := kaydedici.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Fatalf("beklenen application/json; charset=utf-8, alınan %q", ct)
		}

		var ham map[string]any
		if err := json.Unmarshal(kaydedici.Body.Bytes(), &ham); err != nil {
			t.Fatalf("geçersiz JSON: %v (%s)", err, kaydedici.Body.String())
		}

		beklenenAd := makineAdi()
		if ham["ad"] != beklenenAd {
			t.Fatalf("beklenen ad %q, alınan %v", beklenenAd, ham["ad"])
		}
		if ham["surum"] != "0.9.0" {
			t.Fatalf("beklenen surum 0.9.0, alınan %v", ham["surum"])
		}
		if ham["api"] != float64(2) {
			t.Fatalf("beklenen api 2, alınan %v", ham["api"])
		}

		ozellikler, ok := ham["ozellikler"].(map[string]any)
		if !ok {
			t.Fatalf("ozellikler nesne değil: %T", ham["ozellikler"])
		}
		beklenenAdlar := []string{"ekran", "terminal", "tmux", "dosya", "pano", "ajan"}
		if len(ozellikler) != len(beklenenAdlar) {
			t.Fatalf("ozellikler alan sayısı yanlış: %v", ozellikler)
		}
		for _, k := range beklenenAdlar {
			if ozellikler[k] != (k == "terminal") {
				t.Fatalf("yalnızca terminal açık olmalıydı, %q: %v", k, ozellikler[k])
			}
		}
	})

	t.Run("403 bilinmeyen yol ve yanlis yontem", func(t *testing.T) {
		istekler := []struct {
			yontem string
			yol    string
		}{
			{http.MethodGet, "/olmayan"},
			{http.MethodGet, "/api/kimlik/ek"},
			{http.MethodPost, "/api/kimlik"},
			{http.MethodPut, "/api/kimlik"},
			{http.MethodDelete, "/"},
			{http.MethodPost, "/"},
		}
		for _, i := range istekler {
			istek := yetkiliIstek(i.yontem, i.yol)
			kaydedici := httptest.NewRecorder()
			sunucu.Handler.ServeHTTP(kaydedici, istek)

			if kaydedici.Code != http.StatusForbidden {
				t.Fatalf("%s %s için 403 bekleniyordu, alınan %d", i.yontem, i.yol, kaydedici.Code)
			}
			if ct := kaydedici.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("%s %s için JSON Content-Type bekleniyordu, alınan %q", i.yontem, i.yol, ct)
			}
			var yanit hataYaniti
			if err := json.Unmarshal(kaydedici.Body.Bytes(), &yanit); err != nil {
				t.Fatalf("%s %s geçersiz JSON: %v", i.yontem, i.yol, err)
			}
			if yanit.Hata != "izin-yok" || yanit.Mesaj != "Bu isteğe izin verilmiyor." {
				t.Fatalf("%s %s beklenmeyen hata gövdesi: %+v", i.yontem, i.yol, yanit)
			}
		}
	})
}

func TestIsleyiciKurListesizVeKapaliUclar(t *testing.T) {
	t.Run("muxa dogrudan eklenen gizli uc calismaz", func(t *testing.T) {
		mux := http.NewServeMux()
		gizliCagrildi := false
		mux.HandleFunc("GET /api/gizli", func(w http.ResponseWriter, r *http.Request) {
			gizliCagrildi = true
			w.WriteHeader(http.StatusOK)
		})

		uclar := []uc{
			{
				Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: yetki.SinifKimlik},
				isleyici: func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) },
			},
		}
		isleyici := isleyiciKur(mux, uclar, testYetkisi())

		rec := httptest.NewRecorder()
		isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodGet, "/api/gizli"))
		if rec.Code != http.StatusForbidden || gizliCagrildi {
			t.Fatalf("listesiz /api/gizli 403 olmalı ve çalışmamalıydı: durum=%d çağrıldı=%v", rec.Code, gizliCagrildi)
		}
		var yanit hataYaniti
		if err := json.Unmarshal(rec.Body.Bytes(), &yanit); err != nil || yanit.Hata != "izin-yok" {
			t.Fatalf("beklenen izin-yok gövdesi, alınan: %q", rec.Body.String())
		}
	})

	t.Run("parametreli uc altinda muxa dogrudan eklenen gizli uc calismaz", func(t *testing.T) {
		mux := http.NewServeMux()
		gizliCagrildi := false
		dosyaCagrildi := false
		mux.HandleFunc("GET /api/dosyalar/gizli", func(w http.ResponseWriter, r *http.Request) {
			gizliCagrildi = true
			w.WriteHeader(http.StatusOK)
		})

		uclar := []uc{
			{
				Uc: yetki.Uc{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: yetki.SinifKimlik},
				isleyici: func(w http.ResponseWriter, r *http.Request) {
					dosyaCagrildi = true
					w.WriteHeader(http.StatusOK)
				},
			},
		}
		isleyici := isleyiciKur(mux, uclar, testYetkisi())

		recGizli := httptest.NewRecorder()
		isleyici.ServeHTTP(recGizli, yetkiliIstek(http.MethodGet, "/api/dosyalar/gizli"))
		if recGizli.Code != http.StatusForbidden || gizliCagrildi {
			t.Fatalf("parametreli uç altındaki gizli uç 403 olmalı ve çalışmamalıydı: durum=%d çağrıldı=%v", recGizli.Code, gizliCagrildi)
		}
		var yanit hataYaniti
		if err := json.Unmarshal(recGizli.Body.Bytes(), &yanit); err != nil || yanit.Hata != "izin-yok" {
			t.Fatalf("beklenen izin-yok gövdesi, alınan: %q", recGizli.Body.String())
		}

		recNormal := httptest.NewRecorder()
		isleyici.ServeHTTP(recNormal, yetkiliIstek(http.MethodGet, "/api/dosyalar/ornek.txt"))
		if recNormal.Code != http.StatusOK || !dosyaCagrildi {
			t.Fatalf("normal parametreli istek geçmeliydi: durum=%d çağrıldı=%v", recNormal.Code, dosyaCagrildi)
		}
	})

	t.Run("sinifi yazilmadan listeye eklenen uc 403", func(t *testing.T) {
		mux := http.NewServeMux()
		cagrildi := false
		uclar := []uc{
			{
				Uc: yetki.Uc{Yontem: http.MethodGet, Yol: "/api/sinifsiz"},
				isleyici: func(w http.ResponseWriter, r *http.Request) {
					cagrildi = true
					w.WriteHeader(http.StatusOK)
				},
			},
		}
		isleyici := isleyiciKur(mux, uclar, testYetkisi())

		rec := httptest.NewRecorder()
		isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodGet, "/api/sinifsiz"))
		if rec.Code != http.StatusForbidden || cagrildi {
			t.Fatalf("sınıfsız uç 403 olmalı ve çalışmamalıydı: durum=%d çağrıldı=%v", rec.Code, cagrildi)
		}
	})
}

func TestGercekSunucuHamTCPIstekleri(t *testing.T) {
	dinleyici, err := Dinle(0)
	if err != nil {
		t.Fatalf("Dinle(0) hata verdi: %v", err)
	}
	defer dinleyici.Close()

	sunucu := testSunucusu(testYetkisi(), &sahteIslemler{})
	go func() {
		_ = sunucu.Serve(dinleyici)
	}()
	defer sunucu.Close()

	hamGonder := func(t *testing.T, ham string) *http.Response {
		t.Helper()
		bag, err := net.DialTimeout("tcp4", dinleyici.Addr().String(), 2*time.Second)
		if err != nil {
			t.Fatalf("TCP bağlantısı kurulamadı: %v", err)
		}
		defer bag.Close()
		_ = bag.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := io.WriteString(bag, ham); err != nil {
			t.Fatalf("ham istek yazılamadı: %v", err)
		}
		yanit, err := http.ReadResponse(bufio.NewReader(bag), nil)
		if err != nil {
			t.Fatalf("yanıt okunamadı: %v", err)
		}
		_, _ = io.ReadAll(yanit.Body)
		_ = yanit.Body.Close()
		return yanit
	}

	t.Run("OPTIONS yildiz 403", func(t *testing.T) {
		ham := "OPTIONS * HTTP/1.1\r\n" +
			"Host: " + testHost + "\r\n" +
			"X-Forwarded-Host: " + testHost + "\r\n" +
			"Tailscale-User-Login: " + testSahip + "\r\n" +
			"Origin: https://" + testHost + "\r\n" +
			"Access-Control-Request-Method: GET\r\n" +
			"Connection: close\r\n\r\n"
		yanit := hamGonder(t, ham)
		if yanit.StatusCode != http.StatusForbidden {
			t.Fatalf("OPTIONS * için 403 bekleniyordu, alınan %d", yanit.StatusCode)
		}
	})

	t.Run("ust dizin iceren yol 403 (301 degil)", func(t *testing.T) {
		ham := "GET /a/../api/kimlik HTTP/1.1\r\n" +
			"Host: " + testHost + "\r\n" +
			"X-Forwarded-Host: " + testHost + "\r\n" +
			"Tailscale-User-Login: " + testSahip + "\r\n" +
			"Sec-Fetch-Site: same-origin\r\n" +
			"Connection: close\r\n\r\n"
		yanit := hamGonder(t, ham)
		if yanit.StatusCode != http.StatusForbidden {
			t.Fatalf("/a/../api/kimlik için 403 bekleniyordu (301 değil), alınan %d", yanit.StatusCode)
		}
	})

	t.Run("cift Host satiri 400", func(t *testing.T) {
		ham := "GET /api/kimlik HTTP/1.1\r\n" +
			"Host: " + testHost + "\r\n" +
			"Host: evil.example:7717\r\n" +
			"X-Forwarded-Host: " + testHost + "\r\n" +
			"Tailscale-User-Login: " + testSahip + "\r\n" +
			"Connection: close\r\n\r\n"
		yanit := hamGonder(t, ham)
		if yanit.StatusCode != http.StatusBadRequest {
			t.Fatalf("çift Host için 400 bekleniyordu, alınan %d", yanit.StatusCode)
		}
	})
}

func TestMakineAdiCoz(t *testing.T) {
	ornekler := []struct {
		ham      string
		err      error
		beklenen string
	}{
		{"ornek-mac.local", nil, "ornek-mac"},
		{"yaver-mac", nil, "yaver-mac"},
		{".local", nil, "Mac"},
		{"   ", nil, "Mac"},
		{"hata", errors.New("yok"), "Mac"},
	}
	for _, o := range ornekler {
		if alinan := makineAdiCoz(o.ham, o.err); alinan != o.beklenen {
			t.Fatalf("makineAdiCoz(%q, %v) = %q, beklenen %q", o.ham, o.err, alinan, o.beklenen)
		}
	}
}
