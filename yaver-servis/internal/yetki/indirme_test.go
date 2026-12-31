package yetki

import (
	"net/http"
	"testing"
)

const (
	testIndirmeTur   = "dosya"
	testIndirmeAd    = "rapor.pdf"
	testIndirmeYol   = "/api/dosyalar/rapor.pdf"
	testIndirmeBilet = "indirme-bileti-123"
)

func indirmeOrtami() *testOrtam {
	o := yeniTestOrtam(testKapi, []Uc{
		{Yontem: http.MethodGet, Yol: "/api/dosyalar", Sinif: SinifCihaz},
		{Yontem: http.MethodPost, Yol: "/api/dosyalar", Sinif: SinifCihaz},
		{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur},
		{Yontem: http.MethodGet, Yol: "/api/ws", Sinif: SinifBiletli, BiletTuru: testBiletTur},
	})
	o.bilet.biletler[testIndirmeBilet] = biletKaydi{tur: testIndirmeTur, hedef: testIndirmeAd, cihazID: testCihazID}
	return o
}

// gezinmeIstegi, tarayıcının indirme bağlantısına gidişidir: Origin taşımaz.
func gezinmeIstegi(yontem, yol string) *http.Request {
	r := gecerliKimlikIstegi(yontem, yol)
	r.Header.Del("Origin")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	return r
}

func (o *testOrtam) biletDuruyor(bilet string) bool {
	o.bilet.kilit.Lock()
	defer o.bilet.kilit.Unlock()
	_, varMi := o.bilet.biletler[bilet]
	return varMi
}

func TestIndirmeGecer(t *testing.T) {
	ornekler := []struct {
		ad     string
		ayarla func(r *http.Request)
	}{
		{"kendi arayuzumuzden gezinme", func(*http.Request) {}},
		{"obur Mac'in arayuzunden gezinme", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") }},
		{"adres cubugundan", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "none") }},
		{"download oznitelikli baglanti", func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "empty") }},
		{"Sec-Fetch basliklari olmayan tarayici", func(r *http.Request) {
			r.Header.Del("Sec-Fetch-Site")
			r.Header.Del("Sec-Fetch-Mode")
			r.Header.Del("Sec-Fetch-Dest")
		}},
		{"izinli Origin ile fetch", func(r *http.Request) {
			r.Header.Set("Origin", testDigerOrg)
			r.Header.Set("Sec-Fetch-Site", "same-site")
			r.Header.Set("Sec-Fetch-Dest", "empty")
		}},
		{"baska sorgu degerleriyle", func(r *http.Request) { r.URL.RawQuery += "&x=1" }},
	}
	for _, ornek := range ornekler {
		t.Run(ornek.ad, func(t *testing.T) {
			o := indirmeOrtami()
			r := gezinmeIstegi(http.MethodGet, testIndirmeYol+"?bilet="+testIndirmeBilet)
			ornek.ayarla(r)
			rec := o.calistir(r)
			if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
				t.Fatalf("indirme geçmeliydi: %d", rec.Code)
			}
			if !o.sonCihazVar || o.sonCihazID != testCihazID {
				t.Fatalf("biletin cihazı bağlama konmalıydı: %q", o.sonCihazID)
			}
			if o.biletDuruyor(testIndirmeBilet) {
				t.Fatal("geçen istek bileti harcamalıydı")
			}
			temelGuvenlikBasliklariniDogrula(t, rec.Header())

			// Aynı bilet ikinci kez geçmez.
			o.sonrakiCagrildi.Store(0)
			ikinci := gezinmeIstegi(http.MethodGet, testIndirmeYol+"?bilet="+testIndirmeBilet)
			ornek.ayarla(ikinci)
			redDogrula(t, o, o.calistir(ikinci), http.StatusForbidden, RedBilet)
		})
	}
}

type indirmeRetOrnegi struct {
	ad            string
	yontem, yol   string
	ayarla        func(r *http.Request)
	neden         RedNedeni
	biletHarcanir bool
}

// Bilet denetimine ulaşmadan reddedilen istek bileti harcamaz: bileti bilmeyen biri, kullanıcının
// indirmesini boşa çıkaramaz. Bilet denetimine ulaşıp yanlış çıkan istek ise harcar.
func TestIndirmeReddi(t *testing.T) {
	const gecerliSorgu = "?bilet=" + testIndirmeBilet
	ornekler := []indirmeRetOrnegi{
		{"biletsiz", http.MethodGet, testIndirmeYol, nil, RedBilet, false},
		{"bos bilet", http.MethodGet, testIndirmeYol + "?bilet=", nil, RedBilet, false},
		{"bilinmeyen bilet", http.MethodGet, testIndirmeYol + "?bilet=uydurma", nil, RedBilet, false},
		{"iki bilet", http.MethodGet, testIndirmeYol + gecerliSorgu + "&bilet=x", nil, RedBilet, false},
		{"cihazi taninmayan", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("X-Forwarded-For", "100.64.0.99")
		}, RedCihaz, false},
		{"baska ada bagli bilet", http.MethodGet, "/api/dosyalar/gizli.pdf" + gecerliSorgu, nil, RedBilet, true},
		{"buyuk harfle yazilmis ad", http.MethodGet, "/api/dosyalar/Rapor.pdf" + gecerliSorgu, nil, RedBilet, true},
		{"baglanti turunden bilet", http.MethodGet, testIndirmeYol + "?bilet=" + testBilet, nil, RedBilet, false},

		{"POST", http.MethodPost, testIndirmeYol + gecerliSorgu, nil, RedListedeYok, false},
		{"HEAD", http.MethodHead, testIndirmeYol + gecerliSorgu, nil, RedListedeYok, false},
		{"PUT", http.MethodPut, testIndirmeYol + gecerliSorgu, nil, RedListedeYok, false},
		{"DELETE", http.MethodDelete, testIndirmeYol + gecerliSorgu, nil, RedListedeYok, false},
		{"on istek", http.MethodOptions, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Origin", testOrigin)
			r.Header.Set("Access-Control-Request-Method", http.MethodGet)
		}, RedListedeYok, false},

		{"yabanci Origin", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Origin", "https://kotu.example.com")
		}, RedKaynak, false},
		{"baska tailnet Origin'i", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Origin", "https://ornek-mac.tail9999.ts.net:7443")
		}, RedKaynak, false},
		{"null Origin", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Origin", "null")
		}, RedKaynak, false},
		{"yabanci siteden gezinme", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}, RedKaynak, false},
		{"yabanci Host", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Host = "kotu.example.com:7443"
		}, RedHost, false},
		{"yabanci X-Forwarded-Host", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("X-Forwarded-Host", "kotu.example.com:7443")
		}, RedHost, false},
		{"baska kullanici", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Tailscale-User-Login", "baskasi@example.com")
		}, RedKimlik, false},
		{"kimlik basligi yok", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Del("Tailscale-User-Login")
		}, RedKimlik, false},
		{"Funnel", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Tailscale-Funnel-Request", "?1")
		}, RedFunnel, false},
		{"WebSocket yukseltmesi", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
		}, RedYukseltme, false},

		{"ust klasor", http.MethodGet, "/api/dosyalar/../kimlik" + gecerliSorgu, nil, RedListedeYok, false},
		{"yuzde kodlu ust klasor", http.MethodGet, "/api/dosyalar/..%2frapor.pdf" + gecerliSorgu, nil, RedListedeYok, false},
		{"yuzde kodlu iki nokta", http.MethodGet, "/api/dosyalar/%2e%2e" + gecerliSorgu, nil, RedListedeYok, false},
		{"ters bolu", http.MethodGet, "/api/dosyalar/..%5crapor.pdf" + gecerliSorgu, nil, RedListedeYok, false},
		{"NUL", http.MethodGet, "/api/dosyalar/rapor.pdf%00" + gecerliSorgu, nil, RedListedeYok, false},
		{"satir sonu", http.MethodGet, "/api/dosyalar/rapor%0d%0a.pdf" + gecerliSorgu, nil, RedListedeYok, false},
		{"bos ad", http.MethodGet, "/api/dosyalar/" + gecerliSorgu, nil, RedListedeYok, false},
		{"alt yol", http.MethodGet, testIndirmeYol + "/ek" + gecerliSorgu, nil, RedListedeYok, false},
	}
	for _, hedef := range []string{
		"script", "image", "iframe", "frame", "style", "embed", "object", "audio", "video", "track",
		"font", "worker", "sharedworker", "serviceworker", "manifest", "fencedframe", "report",
		"xslt", "paintworklet", "audioworklet", "webidentity", "json", "DOCUMENT", "", "gelecekte-eklenecek",
	} {
		ornekler = append(ornekler, indirmeRetOrnegi{"Sec-Fetch-Dest " + hedef, http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
			r.Header.Set("Sec-Fetch-Dest", hedef)
		}, RedKaynak, false})
	}
	ornekler = append(ornekler, indirmeRetOrnegi{"iki Sec-Fetch-Dest", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
		r.Header["Sec-Fetch-Dest"] = []string{"document", "image"}
	}, RedKaynak, false}, indirmeRetOrnegi{"gomme hedefi izinli Origin'le de gecmez", http.MethodGet, testIndirmeYol + gecerliSorgu, func(r *http.Request) {
		r.Header.Set("Origin", testOrigin)
		r.Header.Set("Sec-Fetch-Dest", "image")
	}, RedKaynak, false})

	for _, ornek := range ornekler {
		t.Run(ornek.ad, func(t *testing.T) {
			o := indirmeOrtami()
			r := gezinmeIstegi(ornek.yontem, ornek.yol)
			if ornek.ayarla != nil {
				ornek.ayarla(r)
			}
			redDogrula(t, o, o.calistir(r), http.StatusForbidden, ornek.neden)
			if o.biletDuruyor(testIndirmeBilet) == ornek.biletHarcanir {
				t.Fatalf("bilet harcanmalı mı: %v, duruyor mu: %v", ornek.biletHarcanir, o.biletDuruyor(testIndirmeBilet))
			}
			if !o.biletDuruyor(testBilet) && ornek.ad != "baglanti turunden bilet" {
				t.Fatal("bağlantı bileti harcanmamalıydı")
			}
		})
	}
}

// Dosya bileti WebSocket ucunu açmaz.
func TestIndirmeBiletiBaglantiAcmaz(t *testing.T) {
	o := indirmeOrtami()
	redDogrula(t, o, o.calistir(gecerliWSIstegi("/api/ws?bilet="+testIndirmeBilet)), http.StatusForbidden, RedBilet)
}

// Zincirin ret bildiriminde dosya adı bulunmaz; kayda yol kalıbı geçer.
func TestIndirmeReddiDosyaAdiniBildirmez(t *testing.T) {
	o := indirmeOrtami()
	o.calistir(gezinmeIstegi(http.MethodGet, "/api/dosyalar/maas-bordrosu.pdf?bilet=uydurma"))
	o.kilit.Lock()
	defer o.kilit.Unlock()
	if len(o.redler) != 1 || o.redler[0].yol != "/api/dosyalar/{ad}" {
		t.Fatalf("ret bildirimi yol kalıbını taşımalıydı: %+v", o.redler)
	}
}

// İndirme sınıfı Origin'siz geçtiği için yalnızca GET ile, bilet türüyle ve
// parametreli yolda tanımlanabilir.
func TestIndirmeUcuYalnizcaGETveParametreli(t *testing.T) {
	gecersizler := []struct {
		ad string
		uc Uc
	}{
		{"POST", Uc{Yontem: http.MethodPost, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
		{"HEAD", Uc{Yontem: http.MethodHead, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
		{"PUT", Uc{Yontem: http.MethodPut, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
		{"PATCH", Uc{Yontem: http.MethodPatch, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
		{"DELETE", Uc{Yontem: http.MethodDelete, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
		{"bilet turu bos", Uc{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifIndirme}},
		{"sabit yol", Uc{Yontem: http.MethodGet, Yol: "/api/dosyalar", Sinif: SinifIndirme, BiletTuru: testIndirmeTur}},
	}
	for _, g := range gecersizler {
		t.Run(g.ad, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("zincir bu uçla kurulmamalıydı")
				}
			}()
			Yeni(yeniSahteKimlik(), yeniSahteBilet(), testKapi, []Uc{g.uc})
		})
	}
}
