package yetki

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestYolVeYontemDenetimi(t *testing.T) {
	kotuYollar := []struct {
		ad  string
		yol string
	}{
		{"cift bolu bas", "//api/kimlik"},
		{"cift bolu orta", "/api//kimlik"},
		{"nokta parcasi", "/api/./kimlik"},
		{"ust dizin", "/x/../api/kimlik"},
		{"yuzde kodlu sabit harf", "/api/%6bimlik"},
		{"sondaki bolu", "/api/kimlik/"},
		{"buyuk harf", "/API/kimlik"},
		{"null bayt", "/api/kimlik%00"},
		{"noktali virgul", "/api/kimlik;x"},
		{"parametreli kodlu ust dizin", "/api/dosyalar/%2e%2e"},
		{"parametreli ust dizin", "/api/dosyalar/.."},
		{"parametreli tek nokta", "/api/dosyalar/."},
		{"parametreli bos", "/api/dosyalar/"},
		{"parametreli ham bolu", "/api/dosyalar/a/b"},
		{"parametreli kodlu bolu", "/api/dosyalar/a%2fb"},
		{"parametreli kodlu ters bolu", "/api/dosyalar/a%5cb"},
		{"parametreli null", "/api/dosyalar/%00"},
		{"parametreli gecersiz UTF-8", "/api/dosyalar/%ff"},
		{"parametreli 256 bayt", "/api/dosyalar/" + strings.Repeat("a", 256)},
		{"parametreli denetim karakteri", "/api/dosyalar/a%1fb"},
		{"parametreli DEL karakteri", "/api/dosyalar/a%7fb"},
		{"sabit oncelik GET yukle", "/api/dosyalar/yukle"},
		{"sabit oncelik kodlu yukle", "/api/dosyalar/%79ukle"},
	}

	for _, k := range kotuYollar {
		t.Run(k.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, k.yol)
			rec := o.calistir(r)
			redDogrula(t, o, rec, http.StatusForbidden, RedListedeYok)
		})
	}

	t.Run("parametreli UTF-8 ve bosluklu dosya adi gecer", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/dosyalar/tatil%20foto%C4%9Fraf%C4%B1.jpg")
		rec := o.calistir(r)
		if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
			t.Fatalf("geçerli dosya adı geçmeliydi: durum=%d", rec.Code)
		}
	})

	t.Run("parametreli tam 255 bayt gecer", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/dosyalar/"+strings.Repeat("a", 255))
		rec := o.calistir(r)
		if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
			t.Fatalf("255 bayt dosya adı geçmeliydi: durum=%d", rec.Code)
		}
	})

	t.Run("mutlak adresli istek ret", func(t *testing.T) {
		mutlaklar := []struct {
			ad  string
			url *url.URL
		}{
			{"scheme ve host", &url.URL{Scheme: "https", Host: testHost, Path: "/api/kimlik"}},
			{"yalnizca scheme", &url.URL{Scheme: "http", Path: "/api/kimlik"}},
			{"yalnizca host", &url.URL{Host: testHost, Path: "/api/kimlik"}},
			{"opaque", &url.URL{Opaque: "ornek", Path: "/api/kimlik"}},
			{"user", &url.URL{User: url.User("a"), Path: "/api/kimlik"}},
		}
		for _, m := range mutlaklar {
			t.Run(m.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
				r.URL = m.url
				rec := o.calistir(r)
				redDogrula(t, o, rec, http.StatusForbidden, RedListedeYok)
			})
		}
	})

	t.Run("listelenmeyen yontemler ve HEAD turetmeme", func(t *testing.T) {
		for _, y := range []string{http.MethodTrace, http.MethodConnect, "PROPFIND", "get"} {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(y, "/api/kimlik")
			rec := o.calistir(r)
			redDogrula(t, o, rec, http.StatusForbidden, RedListedeYok)
		}

		// HEAD ayrıca yazılmadıysa GET'ten türetilmez.
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodHead, "/api/sadece-get")
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedListedeYok)
	})

	// Origin ve cihaz geçerli: isteği durduran tek şey sınıfın yazılmamış olması.
	t.Run("sinifi kapali uc her seye ragmen ret", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kapali")
		r.Header.Set("Origin", testOrigin)
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedListedeYok)
		corsBasligiYokDogrula(t, rec.Header())
	})

	t.Run("X-HTTP-Method-Override etkisiz", func(t *testing.T) {
		var gorulenYontem string
		o := yeniTestOrtam(testKapi, nil)
		o.isleyici = o.zincir.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			o.sonrakiCagrildi.Add(1)
			gorulenYontem = r.Method
			w.WriteHeader(http.StatusOK)
		}))

		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Header.Set("X-HTTP-Method-Override", http.MethodDelete)
		rec := o.calistir(r)
		if rec.Code != http.StatusOK || gorulenYontem != http.MethodGet {
			t.Fatalf("GET isteği geçmeli ve yöntem GET kalmalıydı: durum=%d yöntem=%q", rec.Code, gorulenYontem)
		}
	})
}

func TestYeniPanicVeNilBagimliliklar(t *testing.T) {
	panicDurumlari := []struct {
		ad    string
		kapi  int
		uclar []Uc
	}{
		{"kapi 0", 0, []Uc{{Yontem: http.MethodGet, Yol: "/", Sinif: SinifKimlik}}},
		{"kapi negatif", -1, []Uc{{Yontem: http.MethodGet, Yol: "/", Sinif: SinifKimlik}}},
		{"kapi 65536", 65536, []Uc{{Yontem: http.MethodGet, Yol: "/", Sinif: SinifKimlik}}},
		{"yontem OPTIONS", 7443, []Uc{{Yontem: http.MethodOptions, Yol: "/", Sinif: SinifKimlik}}},
		{"yontem TRACE", 7443, []Uc{{Yontem: http.MethodTrace, Yol: "/", Sinif: SinifKimlik}}},
		{"yontem bos", 7443, []Uc{{Yontem: "", Yol: "/", Sinif: SinifKimlik}}},
		{"yontem kucuk harf", 7443, []Uc{{Yontem: "get", Yol: "/", Sinif: SinifKimlik}}},
		{"taninmayan sinif negatif", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/", Sinif: Sinif(-1)}}},
		{"taninmayan sinif buyuk", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/", Sinif: Sinif(99)}}},
		{"yinelenen sabit uc", 7443, []Uc{
			{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: SinifKimlik},
			{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: SinifCihaz},
		}},
		{"yinelenen parametreli uc", 7443, []Uc{
			{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
			{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
		}},
		{"cakisan parametreli ad", 7443, []Uc{
			{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
			{Yontem: http.MethodDelete, Yol: "/api/dosyalar/{kimlik}", Sinif: SinifCihaz},
		}},
		{"biletli ama POST", 7443, []Uc{{Yontem: http.MethodPost, Yol: "/api/ws", Sinif: SinifBiletli, BiletTuru: "terminal"}}},
		{"biletli ama BiletTuru bos", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/ws", Sinif: SinifBiletli}}},
		{"kimlikli ama BiletTuru dolu", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: SinifKimlik, BiletTuru: "terminal"}}},
		{"yol bos", 7443, []Uc{{Yontem: http.MethodGet, Yol: "", Sinif: SinifKimlik}}},
		{"yol bolusuz", 7443, []Uc{{Yontem: http.MethodGet, Yol: "api/kimlik", Sinif: SinifKimlik}}},
		{"yol sondaki bolu", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/", Sinif: SinifKimlik}}},
		{"yol cift bolu", 7443, []Uc{{Yontem: http.MethodGet, Yol: "//api", Sinif: SinifKimlik}}},
		{"yol ust dizin", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/../x", Sinif: SinifKimlik}}},
		{"yol nokta", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/./x", Sinif: SinifKimlik}}},
		{"kok altinda param yasak", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/{ad}", Sinif: SinifKimlik}}},
		{"ortada param yasak", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/{ad}/alt", Sinif: SinifKimlik}}},
		{"bos param adi", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/{}", Sinif: SinifKimlik}}},
		{"parcada bosluk", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/bo sluk", Sinif: SinifKimlik}}},
		{"kismi suslu parantez", 7443, []Uc{{Yontem: http.MethodGet, Yol: "/api/a{b}", Sinif: SinifKimlik}}},
	}

	for _, d := range panicDurumlari {
		t.Run("panic_"+d.ad, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatalf("Yeni(%d, %+v) panic atmalıydı", d.kapi, d.uclar)
				}
			}()
			_ = Yeni(yeniSahteKimlik(), yeniSahteBilet(), d.kapi, d.uclar)
		})
	}

	t.Run("nil bagimliliklar cokmez ve her seyi reddeder", func(t *testing.T) {
		z := Yeni(nil, nil, testKapi, varsayilanUclar())
		cagrildi := false
		h := z.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cagrildi = true
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, gecerliKimlikIstegi(http.MethodGet, "/api/kimlik"))
		if rec.Code != http.StatusForbidden || cagrildi {
			t.Fatalf("nil bağımlılıklarla 403 bekleniyordu, durum=%d çağrıldı=%v", rec.Code, cagrildi)
		}

		// Kimlik verilip bilet nil bırakılırsa biletli uçlar yine reddedilir.
		z2 := Yeni(yeniSahteKimlik(), nil, testKapi, varsayilanUclar())
		h2 := z2.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cagrildi = true
		}))
		rec2 := httptest.NewRecorder()
		h2.ServeHTTP(rec2, gecerliWSIstegi("/api/ws?bilet="+testBilet))
		if rec2.Code != http.StatusForbidden || cagrildi {
			t.Fatalf("nil bilet denetçisiyle 403 bekleniyordu, durum=%d", rec2.Code)
		}
	})
}
