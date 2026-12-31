package yetki

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestYukseltmeDenetimi(t *testing.T) {
	t.Run("SinifKimlik ve SinifCihaz yukseltme ret", func(t *testing.T) {
		durumlar := []struct {
			ad      string
			istek   func() *http.Request
			duzenle func(*http.Request)
		}{
			{
				ad:    "SinifKimlik tam WS yukseltme",
				istek: func() *http.Request { return gecerliKimlikIstegi(http.MethodGet, "/api/kimlik") },
				duzenle: func(r *http.Request) {
					r.Header.Set("Connection", "Upgrade")
					r.Header.Set("Upgrade", "websocket")
				},
			},
			{
				ad:      "SinifKimlik yalnizca Upgrade",
				istek:   func() *http.Request { return gecerliKimlikIstegi(http.MethodGet, "/api/kimlik") },
				duzenle: func(r *http.Request) { r.Header.Set("Upgrade", "h2c") },
			},
			{
				ad:      "SinifCihaz yalnizca Connection upgrade",
				istek:   func() *http.Request { return gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi") },
				duzenle: func(r *http.Request) { r.Header.Set("Connection", "keep-alive, Upgrade") },
			},
		}
		for _, d := range durumlar {
			t.Run(d.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := d.istek()
				d.duzenle(r)
				rec := o.calistir(r)
				redDogrula(t, o, rec, http.StatusForbidden, RedYukseltme)
			})
		}
	})

	t.Run("SinifBiletli duz GET ve eksik yukseltme ret ve bilet harcanmaz", func(t *testing.T) {
		durumlar := []struct {
			ad      string
			duzenle func(*http.Request)
		}{
			{
				ad: "duz GET",
				duzenle: func(r *http.Request) {
					r.Header.Del("Connection")
					r.Header.Del("Upgrade")
				},
			},
			{
				ad:      "Connection upgrade yok",
				duzenle: func(r *http.Request) { r.Header.Set("Connection", "keep-alive") },
			},
			{
				ad:      "Upgrade baska protokol",
				duzenle: func(r *http.Request) { r.Header.Set("Upgrade", "h2c") },
			},
			{
				ad:      "cift Upgrade basligi",
				duzenle: func(r *http.Request) { r.Header.Add("Upgrade", "websocket") },
			},
		}
		for _, d := range durumlar {
			t.Run(d.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
				d.duzenle(r)
				rec := o.calistir(r)
				redDogrula(t, o, rec, http.StatusForbidden, RedYukseltme)
				if o.bilet.cagriSayisi.Load() != 0 {
					t.Fatalf("yükseltme reddinde bilet harcanmamalıydı")
				}
			})
		}
	})

	t.Run("Connection keep-alive, Upgrade gecer", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		r.Header.Set("Connection", "keep-alive, Upgrade")
		rec := o.calistir(r)
		if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
			t.Fatalf("geçerli WS yükseltmesi 200 dönmeliydi: durum=%d", rec.Code)
		}
	})
}

func TestCihazDenetimi(t *testing.T) {
	// Bozuk adres kaynağa hiç sorulmamalı; sahte kaynak onu zaten tanımadığı için durum kodu
	// tek başına bunu göstermez.
	retDurumlari := []struct {
		ad       string
		duzenle  func(http.Header)
		sorulmus int64
	}{
		{"yok", func(h http.Header) { h.Del("X-Forwarded-For") }, 0},
		{"bos", func(h http.Header) { h.Set("X-Forwarded-For", "") }, 0},
		{"adres degil", func(h http.Header) { h.Set("X-Forwarded-For", testHost) }, 0},
		{"kapili", func(h http.Header) { h.Set("X-Forwarded-For", testAdres+":443") }, 0},
		{"bosluklu", func(h http.Header) { h.Set("X-Forwarded-For", " "+testAdres) }, 0},
		{"bolgeli", func(h http.Header) { h.Set("X-Forwarded-For", testAdres6+"%utun3") }, 0},
		{"adres listesi", func(h http.Header) { h.Set("X-Forwarded-For", testAdres+", 100.64.0.9") }, 0},
		{"cift baslik", func(h http.Header) { h.Add("X-Forwarded-For", testAdres) }, 0},
		{"taninmayan adres", func(h http.Header) { h.Set("X-Forwarded-For", "100.64.0.99") }, 1},
		{"bu Mac'in kendi donen adresi", func(h http.Header) { h.Set("X-Forwarded-For", "127.0.0.1") }, 1},
	}
	for _, d := range retDurumlari {
		t.Run(d.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi")
			d.duzenle(r.Header)
			redDogrula(t, o, o.calistir(r), http.StatusForbidden, RedCihaz)
			if n := o.kimlik.cihazCagri.Load(); n != d.sorulmus {
				t.Fatalf("Cihaz çağrı sayısı beklenen %d, alınan %d", d.sorulmus, n)
			}
		})
	}

	t.Run("izinli Originli rette ACAO var", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi")
		r.Header.Set("Origin", testDigerOrg)
		r.Header.Del("X-Forwarded-For")
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedCihaz)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testDigerOrg {
			t.Fatalf("izinli Origin'li rette ACAO beklenen %q, alınan %q", testDigerOrg, got)
		}
	})

	t.Run("cihazID bos donen kaynak", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		o.kimlik.cihazlar[netip.MustParseAddr(testAdres)] = ""
		redDogrula(t, o, o.calistir(gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi")), http.StatusForbidden, RedCihaz)
	})

	// Telefon iki adresten birini kullanabilir; ikisi de aynı cihazdır.
	for _, adres := range []string{testAdres, testAdres6, "::ffff:" + testAdres} {
		t.Run("gecer "+adres, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi")
			r.Header.Set("X-Forwarded-For", adres)
			rec := o.calistir(r)
			if rec.Code != http.StatusOK || !o.sonCihazVar || o.sonCihazID != testCihazID {
				t.Fatalf("beklenen 200 ve cihazID=%q, alınan durum=%d var=%v id=%q", testCihazID, rec.Code, o.sonCihazVar, o.sonCihazID)
			}
		})
	}

	t.Run("SinifKimlik cihazi taninmayan telefonda da acilir", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Header.Del("X-Forwarded-For")
		if rec := o.calistir(r); rec.Code != http.StatusOK || o.kimlik.cihazCagri.Load() != 0 {
			t.Fatalf("sayfa açılmalıydı: durum=%d", rec.Code)
		}
	})

	t.Run("SinifKimlik baglaminda CihazID yok", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		rec := o.calistir(r)
		if rec.Code != http.StatusOK || o.sonCihazVar || o.sonCihazID != "" {
			t.Fatalf("SinifKimlik'te CihazID olmamalıydı: durum=%d var=%v id=%q", rec.Code, o.sonCihazVar, o.sonCihazID)
		}
	})
}

func TestBiletDenetimi(t *testing.T) {
	t.Run("baska cihazin bileti gecmez ve harcanir", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		o.kimlik.cihazlar[netip.MustParseAddr("100.64.0.8")] = "cihaz-2"
		r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		r.Header.Set("X-Forwarded-For", "100.64.0.8")
		redDogrula(t, o, o.calistir(r), http.StatusForbidden, RedBilet)
		if o.biletDuruyor(testBilet) {
			t.Fatal("başka cihazdan denenen bilet silinmeliydi")
		}
	})

	t.Run("cihazi taninmayan istek bileti harcamaz", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		r.Header.Del("X-Forwarded-For")
		redDogrula(t, o, o.calistir(r), http.StatusForbidden, RedCihaz)
		if !o.biletDuruyor(testBilet) {
			t.Fatal("bilet denetimine ulaşmayan istek bileti harcamamalıydı")
		}
	})

	t.Run("gecerli bilet 200 ve ikinci kullanim 403", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r1 := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		rec1 := o.calistir(r1)
		if rec1.Code != http.StatusOK || !o.sonCihazVar || o.sonCihazID != testCihazID {
			t.Fatalf("ilk kullanım 200 ve cihazID=%q olmalıydı: durum=%d id=%q", testCihazID, rec1.Code, o.sonCihazID)
		}
		// Köprü, bilet ile bağlantı arasına giren kesmeyi ancak bu kuşakla fark eder.
		if !o.sonKusakVar || o.sonKusak != testKusak {
			t.Fatalf("biletin kesme kuşağı bağlama konmalıydı: %d %v", o.sonKusak, o.sonKusakVar)
		}

		o.sonrakiCagrildi.Store(0)
		r2 := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		rec2 := o.calistir(r2)
		redDogrula(t, o, rec2, http.StatusForbidden, RedBilet)
	})

	retDurumlari := []struct {
		ad    string
		yol   string
		cagri int64 // biçimi bozuk bilet denetçiye hiç gitmemeli
		hazir func(*testOrtam)
	}{
		{"gecersiz bilet", "/api/ws?bilet=yanlis", 1, nil},
		{"tur uyusmaz", "/api/ws?bilet=" + testBilet, 1, func(o *testOrtam) {
			o.bilet.biletler[testBilet] = biletKaydi{tur: "baska", cihazID: testCihazID}
		}},
		{"cihazID bos", "/api/ws?bilet=" + testBilet, 1, func(o *testOrtam) {
			o.bilet.biletler[testBilet] = biletKaydi{tur: testBiletTur, cihazID: ""}
		}},
		{"bilet yok", "/api/ws", 0, nil},
		{"bilet bos", "/api/ws?bilet=", 0, nil},
		{"cift parametre", "/api/ws?bilet=" + testBilet + "&bilet=" + testBilet, 0, nil},
		{"noktali virgul iceren sorgu", "/api/ws?bilet=" + testBilet + ";x=1", 0, nil},
		{"gecerli bilet yaninda bozuk parametre", "/api/ws?bilet=" + testBilet + "&x=%zz", 0, nil},
		{"513 bayt bilet", "/api/ws?bilet=" + strings.Repeat("a", 513), 0, nil},
		{"bosluklu bilet", "/api/ws?bilet=a%20b", 0, nil},
	}

	for _, d := range retDurumlari {
		t.Run(d.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			if d.hazir != nil {
				d.hazir(o)
			}
			rec := o.calistir(gecerliWSIstegi(d.yol))
			redDogrula(t, o, rec, http.StatusForbidden, RedBilet)
			if n := o.bilet.cagriSayisi.Load(); n != d.cagri {
				t.Fatalf("BiletKullan çağrı sayısı beklenen %d, alınan %d", d.cagri, n)
			}
		})
	}

	t.Run("onceki her denetim reddettigi zaman BiletKullan cagrilmaz", func(t *testing.T) {
		oncekiRetler := []struct {
			ad          string
			hazir       func(*testOrtam, *http.Request)
			beklenenRed RedNedeni
		}{
			{"funnel", func(o *testOrtam, r *http.Request) { r.Header.Set("Tailscale-Funnel-Request", "?1") }, RedFunnel},
			{"sahip bilinmiyor", func(o *testOrtam, r *http.Request) { o.kimlik.sahipTamam = false }, RedSahipBilinmiyor},
			{"kimlik", func(o *testOrtam, r *http.Request) { r.Header.Set("Tailscale-User-Login", "baska@example.com") }, RedKimlik},
			{"host", func(o *testOrtam, r *http.Request) { r.Host = "evil.example:7717" }, RedHost},
			{"kaynak", func(o *testOrtam, r *http.Request) { r.Header.Set("Origin", "https://evil.example:7443") }, RedKaynak},
			{"yukseltme", func(o *testOrtam, r *http.Request) { r.Header.Del("Upgrade") }, RedYukseltme},
		}
		for _, d := range oncekiRetler {
			t.Run(d.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
				d.hazir(o, r)
				rec := o.calistir(r)
				redDogrula(t, o, rec, http.StatusForbidden, d.beklenenRed)
				if n := o.bilet.cagriSayisi.Load(); n != 0 {
					t.Fatalf("%s reddinde BiletKullan çağrı sayısı 0 olmalıydı, alınan %d", d.ad, n)
				}
			})
		}
	})
}

// Gevşek yönergeler üçüncü taraf kitaplıklar için açıldı; betiğe sıçrarlarsa sayfaya sızan
// tek bir metin terminale ulaşabilir.
func TestCSPBetikYonergesiSikiKalir(t *testing.T) {
	for _, sonek := range []string{"", testSonek} {
		yonergeler := map[string][]string{}
		for parca := range strings.SplitSeq(cspOlustur(sonek, ":7443"), ";") {
			alanlar := strings.Fields(parca)
			if _, cift := yonergeler[alanlar[0]]; cift {
				t.Errorf("%s iki kez yazılmış; tarayıcı ikincisini yok sayar", alanlar[0])
			}
			yonergeler[alanlar[0]] = alanlar[1:]
		}
		for _, ad := range []string{"default-src", "script-src"} {
			if !slices.Equal(yonergeler[ad], []string{"'self'"}) {
				t.Errorf("%s yalnızca 'self' olmalıydı: %q", ad, yonergeler[ad])
			}
		}
		for ad, kaynaklar := range yonergeler {
			// Bunlar script-src'nin önüne geçer; yazılırlarsa yukarıdaki denetim bir şey söylemez.
			if ad == "script-src-elem" || ad == "script-src-attr" || ad == "worker-src" || ad == "child-src" {
				t.Errorf("betik için ayrı yönerge olmamalıydı: %s %q", ad, kaynaklar)
			}
			for _, k := range kaynaklar {
				izinli := k == "'self'" || k == "'none'" ||
					(ad == "style-src" && k == "'unsafe-inline'") ||
					(ad == "img-src" && k == "data:") ||
					(ad == "connect-src" && sonek != "" && strings.HasSuffix(k, "://*."+sonek+":7443"))
				if !izinli {
					t.Errorf("%s içinde beklenmeyen kaynak: %s", ad, k)
				}
			}
		}
	}
}

type hijackerKaydedici struct {
	*httptest.ResponseRecorder
}

func (h *hijackerKaydedici) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, nil
}

func TestYanitBasliklariGovdeVeHijack(t *testing.T) {
	t.Run("gecen yanit CSP ve Cache-Control", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)

		beklenenCSP := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' https://*.tail1234.ts.net:7443 wss://*.tail1234.ts.net:7443; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

		recAPI := o.calistir(gecerliKimlikIstegi(http.MethodGet, "/api/kimlik"))
		if recAPI.Code != http.StatusOK {
			t.Fatalf("beklenen 200, alınan %d", recAPI.Code)
		}
		temelGuvenlikBasliklariniDogrula(t, recAPI.Header())
		if csp := recAPI.Header().Get("Content-Security-Policy"); csp != beklenenCSP {
			t.Fatalf("API CSP beklenen %q, alınan %q", beklenenCSP, csp)
		}
		if cc := recAPI.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("/api/ Cache-Control no-store olmalıydı, alınan %q", cc)
		}

		recKok := o.calistir(gecerliKimlikIstegi(http.MethodGet, "/"))
		if recKok.Code != http.StatusOK {
			t.Fatalf("kök 200 bekleniyordu, alınan %d", recKok.Code)
		}
		temelGuvenlikBasliklariniDogrula(t, recKok.Header())
		if csp := recKok.Header().Get("Content-Security-Policy"); csp != beklenenCSP {
			t.Fatalf("kök CSP beklenen %q, alınan %q", beklenenCSP, csp)
		}
		if _, varMi := recKok.Header()["Cache-Control"]; varMi {
			t.Fatalf("/ ucunda Cache-Control kaldırılmalıydı: %v", recKok.Header()["Cache-Control"])
		}
	})

	t.Run("farkli nedenli 403 govdeleri bayt bayt ayni", func(t *testing.T) {
		istekler := []func(*testOrtam) *http.Request{
			func(o *testOrtam) *http.Request { return gecerliKimlikIstegi(http.MethodGet, "/api/yok") },
			func(o *testOrtam) *http.Request {
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				r.Header.Set("Tailscale-Funnel-Request", "?1")
				return r
			},
			func(o *testOrtam) *http.Request {
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				r.Header.Set("Tailscale-User-Login", "saldirgan@example.com")
				return r
			},
			func(o *testOrtam) *http.Request {
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				r.Host = "evil.example:7717"
				return r
			},
			func(o *testOrtam) *http.Request {
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				r.Header.Set("Origin", "https://evil.example:7443")
				return r
			},
		}

		var ilkGovde string
		for i, kur := range istekler {
			o := yeniTestOrtam(testKapi, nil)
			rec := o.calistir(kur(o))
			if rec.Code != http.StatusForbidden {
				t.Fatalf("istek %d beklenen 403, alınan %d", i, rec.Code)
			}
			if i == 0 {
				ilkGovde = rec.Body.String()
			} else if rec.Body.String() != ilkGovde {
				t.Fatalf("istek %d gövdesi farklı: %q != %q", i, rec.Body.String(), ilkGovde)
			}
		}
	})

	t.Run("ResponseWriter sarmalanmaz Hijacker korunur", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		hijackerGoruldu := false
		h := o.zincir.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, hijackerGoruldu = w.(http.Hijacker)
			w.WriteHeader(http.StatusOK)
		}))
		w := &hijackerKaydedici{ResponseRecorder: httptest.NewRecorder()}
		h.ServeHTTP(w, gecerliKimlikIstegi(http.MethodGet, "/api/kimlik"))
		if !hijackerGoruldu {
			t.Fatalf("ResponseWriter sarmalanmamalı, http.Hijacker korunmalıydı")
		}
	})
}

func TestRedBildirMahremiyetVeKirpma(t *testing.T) {
	t.Run("dosya adi adres bilet ve giris adi bildirime dusmez", func(t *testing.T) {
		gizliDosya := "cok-gizli-belge-999.pdf"
		gizliAdres := "100.64.0.99"
		gizliBilet := "gizli-bilet-degeri-999"
		gizliGiris := "gizli-kullanici@example.com"

		o := yeniTestOrtam(testKapi, nil)
		r1 := gecerliKimlikIstegi(http.MethodGet, "/api/dosyalar/"+gizliDosya)
		r1.Header.Set("X-Forwarded-For", gizliAdres)
		_ = o.calistir(r1)

		r2 := gecerliWSIstegi("/api/ws?bilet=" + gizliBilet)
		r2.Header.Set("Tailscale-User-Login", gizliGiris)
		_ = o.calistir(r2)

		if len(o.redler) != 2 {
			t.Fatalf("beklenen 2 bildirim, alınan %d", len(o.redler))
		}
		if o.redler[0].yol != "/api/dosyalar/{ad}" || o.redler[0].neden != RedCihaz {
			t.Fatalf("parametreli yol kalıbı bekleniyordu: %+v", o.redler[0])
		}
		if o.redler[1].yol != "/api/ws" || o.redler[1].neden != RedKimlik {
			t.Fatalf("WS bildirim beklenenden farklı: %+v", o.redler[1])
		}
		for _, k := range o.redler {
			birlesik := string(k.neden) + " " + k.yontem + " " + k.yol
			for _, sir := range []string{gizliDosya, gizliAdres, gizliBilet, gizliGiris} {
				if strings.Contains(birlesik, sir) {
					t.Fatalf("gizli değer %q bildirime sızdı: %+v", sir, k)
				}
			}
		}
	})

	t.Run("uzun yol 200 ve uzun yontem 16 baytta kesilir", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		uzunYol := "/" + strings.Repeat("x", 300)
		uzunYontem := strings.Repeat("M", 40)
		r := gecerliKimlikIstegi(uzunYontem, uzunYol)
		_ = o.calistir(r)

		if len(o.redler) != 1 {
			t.Fatalf("beklenen 1 bildirim, alınan %d", len(o.redler))
		}
		if len(o.redler[0].yontem) != 16 {
			t.Fatalf("yöntem 16 baytta kesilmeliydi, alınan %d", len(o.redler[0].yontem))
		}
		if len(o.redler[0].yol) != 200 {
			t.Fatalf("yol 200 baytta kesilmeliydi, alınan %d", len(o.redler[0].yol))
		}
	})
}

func TestEszamanliIstekler(t *testing.T) {
	const adet = 50
	adres := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{100, 64, 1, byte(i)}) }
	kimlik := yeniSahteKimlik()
	bilet := yeniSahteBilet()

	for i := 0; i < adet; i++ {
		kimlik.cihazlar[adres(i)] = fmt.Sprintf("cihaz-%d", i)
		bilet.biletler[fmt.Sprintf("bilet-%d", i)] = biletKaydi{
			tur:     testBiletTur,
			cihazID: fmt.Sprintf("cihaz-%d", i),
		}
	}

	z := Yeni(kimlik, bilet, testKapi, varsayilanUclar())
	h := z.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := CihazID(r.Context())
		if ok {
			w.Header().Set("X-Test-Cihaz", id)
		}
		w.WriteHeader(http.StatusOK)
	}))

	var wg sync.WaitGroup
	hatalar := make(chan string, adet*3)

	for i := 0; i < adet; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			switch i % 3 {
			case 0:
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				if rec.Code != http.StatusOK || rec.Header().Get("X-Test-Cihaz") != "" {
					hatalar <- fmt.Sprintf("kimlik %d: durum=%d cihaz=%q", i, rec.Code, rec.Header().Get("X-Test-Cihaz"))
				}
			case 1:
				r := gecerliKimlikIstegi(http.MethodGet, "/api/cihaz-isi")
				r.Header.Set("X-Forwarded-For", adres(i).String())
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				beklenen := fmt.Sprintf("cihaz-%d", i)
				if rec.Code != http.StatusOK || rec.Header().Get("X-Test-Cihaz") != beklenen {
					hatalar <- fmt.Sprintf("cihaz %d: durum=%d cihaz=%q beklenen=%q", i, rec.Code, rec.Header().Get("X-Test-Cihaz"), beklenen)
				}
			case 2:
				r := gecerliWSIstegi(fmt.Sprintf("/api/ws?bilet=bilet-%d", i))
				r.Header.Set("X-Forwarded-For", adres(i).String())
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				beklenen := fmt.Sprintf("cihaz-%d", i)
				if rec.Code != http.StatusOK || rec.Header().Get("X-Test-Cihaz") != beklenen {
					hatalar <- fmt.Sprintf("biletli %d: durum=%d cihaz=%q beklenen=%q", i, rec.Code, rec.Header().Get("X-Test-Cihaz"), beklenen)
				}
			}
		}()
	}

	wg.Wait()
	close(hatalar)
	for msg := range hatalar {
		t.Error(msg)
	}
}
