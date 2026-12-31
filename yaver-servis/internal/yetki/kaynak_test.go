package yetki

import (
	"net/http"
	"testing"
)

func TestOriginDenetimi(t *testing.T) {
	t.Run("kendi ve diger Mac gecer", func(t *testing.T) {
		for _, orig := range []string{testOrigin, testDigerOrg} {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
			r.Header.Set("Origin", orig)
			rec := o.calistir(r)
			if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
				t.Fatalf("%q için 200 bekleniyordu: durum=%d", orig, rec.Code)
			}
			if acao := rec.Header().Get("Access-Control-Allow-Origin"); acao != orig {
				t.Fatalf("Access-Control-Allow-Origin beklenen %q, alınan %q", orig, acao)
			}
		}
	})

	t.Run("kapi 443 kapisiz origin gecer kapili ret", func(t *testing.T) {
		o := yeniTestOrtam(443, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Host = testDNSAdi
		r.Header.Set("X-Forwarded-Host", testDNSAdi)
		r.Header.Set("Origin", "https://diger-mac.tail1234.ts.net")
		rec := o.calistir(r)
		if rec.Code != http.StatusOK {
			t.Fatalf("443 kapısız origin geçmeliydi: %d", rec.Code)
		}

		o2 := yeniTestOrtam(443, nil)
		r2 := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r2.Host = testDNSAdi
		r2.Header.Set("X-Forwarded-Host", testDNSAdi)
		r2.Header.Set("Origin", "https://diger-mac.tail1234.ts.net:443")
		rec2 := o2.calistir(r2)
		redDogrula(t, o2, rec2, http.StatusForbidden, RedKaynak)
		corsBasligiYokDogrula(t, rec2.Header())
	})

	kotuOriginler := []struct {
		ad     string
		origin string
	}{
		{"null", "null"},
		{"bos", ""},
		{"http semasi", "http://ornek-mac.tail1234.ts.net:7443"},
		{"wss semasi", "wss://ornek-mac.tail1234.ts.net:7443"},
		{"kapisiz", "https://ornek-mac.tail1234.ts.net"},
		{"baska kapi", "https://ornek-mac.tail1234.ts.net:8443"},
		{"sonek sonrasinda evil", "https://ornek-mac.tail1234.ts.net.evil.example:7443"},
		{"parca isareti hilesi", "https://evil.example/#.tail1234.ts.net:7443"},
		{"sorgu hilesi", "https://evil.example?.tail1234.ts.net:7443"},
		{"kullanici bilgisi", "https://a@ornek-mac.tail1234.ts.net:7443"},
		{"cok etiketli alt alan", "https://a.b.tail1234.ts.net:7443"},
		{"etiketsiz sonek", "https://tail1234.ts.net:7443"},
		{"basta nokta", "https://.tail1234.ts.net:7443"},
		{"bitisik sonek", "https://eviltail1234.ts.net:7443"},
		// Adres biçimce kusursuz, ama makine tailnet'teki başka birinindir.
		{"ayni tailnet'te baskasinin makinesi", "https://baskasi.tail1234.ts.net:7443"},
		{"baska tailnet", "https://x.tail9999.ts.net:7443"},
		{"sondaki bolu", "https://ornek-mac.tail1234.ts.net:7443/"},
		{"sondaki diyez", "https://ornek-mac.tail1234.ts.net:7443#"},
		{"sondaki nokta", "https://ornek-mac.tail1234.ts.net.:7443"},
		{"buyuk harf alan", "https://ORNEK-MAC.tail1234.ts.net:7443"},
		{"buyuk harf sema", "HTTPS://ornek-mac.tail1234.ts.net:7443"},
		{"bastaki bosluk", " https://ornek-mac.tail1234.ts.net:7443"},
		{"yuzde kodlu nokta", "https://ornek-mac%2etail1234.ts.net:7443"},
		{"sifirli kapi", "https://ornek-mac.tail1234.ts.net:07443"},
		{"bos kapi", "https://ornek-mac.tail1234.ts.net:"},
		{"IDN harf", "https://örnek.tail1234.ts.net:7443"},
		{"tire ile baslayan etiket", "https://-ornek.tail1234.ts.net:7443"},
		{"tire ile biten etiket", "https://ornek-.tail1234.ts.net:7443"},
		{"iki kaynak tek satirda", "https://ornek-mac.tail1234.ts.net:7443, https://diger-mac.tail1234.ts.net:7443"},
	}

	for _, k := range kotuOriginler {
		t.Run("kotu_"+k.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
			r.Header.Set("Origin", k.origin)
			rec := o.calistir(r)
			redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
			corsBasligiYokDogrula(t, rec.Header())
		})
	}

	t.Run("cift origin ret", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Header.Add("Origin", testOrigin)
		r.Header.Add("Origin", testDigerOrg)
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
		corsBasligiYokDogrula(t, rec.Header())
	})

	t.Run("sonek bos iken origin ret", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		o.kimlik.sonek = ""
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Header.Set("Origin", testOrigin)
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
		corsBasligiYokDogrula(t, rec.Header())
	})

	t.Run("sonek DNSAdi ile uyusmuyor (ts.net)", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		o.kimlik.sonek = "ts.net"
		r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		r.Header.Set("Origin", testOrigin)
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
		corsBasligiYokDogrula(t, rec.Header())

		// Origin'siz aynı kaynaklı istek geçer ama CSP connect-src yalnızca 'self' olur.
		o2 := yeniTestOrtam(testKapi, nil)
		o2.kimlik.sonek = "ts.net"
		r2 := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
		rec2 := o2.calistir(r2)
		if rec2.Code != http.StatusOK {
			t.Fatalf("beklenen 200, alınan %d", rec2.Code)
		}
		beklenenCSP := "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
		if csp := rec2.Header().Get("Content-Security-Policy"); csp != beklenenCSP {
			t.Fatalf("uyuşmayan sonekte CSP beklenen %q, alınan %q", beklenenCSP, csp)
		}
	})
}

func TestOriginsizSecFetchSiteMatrisi(t *testing.T) {
	sfsDurumlari := []struct {
		ad          string
		ayarla      func(*http.Request)
		kimlikGecer bool
		cihazGecer  bool
	}{
		{
			ad:          "yok",
			ayarla:      func(r *http.Request) { r.Header.Del("Sec-Fetch-Site") },
			kimlikGecer: true,
			cihazGecer:  false,
		},
		{
			ad:          "same-origin",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") },
			kimlikGecer: true,
			cihazGecer:  true,
		},
		{
			ad:          "none",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "none") },
			kimlikGecer: true,
			cihazGecer:  false,
		},
		{
			ad:          "same-site",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-site") },
			kimlikGecer: false,
			cihazGecer:  false,
		},
		{
			ad:          "cross-site",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
			kimlikGecer: false,
			cihazGecer:  false,
		},
		{
			ad:          "bos",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "") },
			kimlikGecer: false,
			cihazGecer:  false,
		},
		{
			ad: "cift",
			ayarla: func(r *http.Request) {
				r.Header.Set("Sec-Fetch-Site", "same-origin")
				r.Header.Add("Sec-Fetch-Site", "same-origin")
			},
			kimlikGecer: false,
			cihazGecer:  false,
		},
		{
			ad:          "taninmayan",
			ayarla:      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "bilinmeyen") },
			kimlikGecer: false,
			cihazGecer:  false,
		},
	}

	for _, yontem := range []string{http.MethodGet, http.MethodHead} {
		for _, sfs := range sfsDurumlari {
			t.Run("SinifKimlik_"+yontem+"_"+sfs.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := gecerliKimlikIstegi(yontem, "/api/kimlik")
				r.Header.Del("Origin")
				sfs.ayarla(r)
				rec := o.calistir(r)
				if sfs.kimlikGecer {
					if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
						t.Fatalf("geçmesi bekleniyordu: durum=%d", rec.Code)
					}
					corsBasligiYokDogrula(t, rec.Header())
					return
				}
				redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
			})

			t.Run("SinifCihaz_"+yontem+"_"+sfs.ad, func(t *testing.T) {
				o := yeniTestOrtam(testKapi, nil)
				r := gecerliKimlikIstegi(yontem, "/api/cihaz-isi")
				r.Header.Del("Origin")
				sfs.ayarla(r)
				rec := o.calistir(r)
				if sfs.cihazGecer {
					if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
						t.Fatalf("geçmesi bekleniyordu: durum=%d", rec.Code)
					}
					corsBasligiYokDogrula(t, rec.Header())
					return
				}
				redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
			})
		}
	}

	t.Run("originsiz yazma yontemleri ret", func(t *testing.T) {
		for _, yontem := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(yontem, "/api/cihaz-isi")
			r.Header.Del("Origin")
			r.Header.Set("Sec-Fetch-Site", "same-origin")
			rec := o.calistir(r)
			redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
		}
	})

	t.Run("originsiz WebSocket ret", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliWSIstegi("/api/ws?bilet=" + testBilet)
		r.Header.Del("Origin")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := o.calistir(r)
		redDogrula(t, o, rec, http.StatusForbidden, RedKaynak)
		if o.bilet.cagriSayisi.Load() != 0 {
			t.Fatalf("Origin'siz WebSocket bilet harcamamalıydı")
		}
	})
}

func TestOnIstekCORS(t *testing.T) {
	t.Run("izinli on istek", func(t *testing.T) {
		o := yeniTestOrtam(testKapi, nil)
		r := gecerliOnIstek("/api/dosyalar/ornek.txt", http.MethodDelete)
		rec := o.calistir(r)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("beklenen 204, alınan %d", rec.Code)
		}
		if o.sonrakiCagrildi.Load() != 0 {
			t.Fatalf("ön istek sonraki işleyiciye ulaşmamalıydı")
		}
		temelGuvenlikBasliklariniDogrula(t, rec.Header())
		if csp := rec.Header().Get("Content-Security-Policy"); csp != beklenenSikiCSP {
			t.Fatalf("ön istek CSP sıkı kalmalıydı: %q", csp)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
			t.Fatalf("ACAO beklenen %q, alınan %q", testOrigin, got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "DELETE, GET" {
			t.Fatalf("ACAM beklenen %q, alınan %q", "DELETE, GET", got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type" {
			t.Fatalf("ACAH beklenen %q, alınan %q", "Content-Type", got)
		}
		if got := rec.Header().Get("Access-Control-Max-Age"); got != "600" {
			t.Fatalf("ACMA beklenen 600, alınan %q", got)
		}
	})

	retDurumlari := []struct {
		ad          string
		istek       func() *http.Request
		beklenenRed RedNedeni
	}{
		{
			ad: "origin yok",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Del("Origin")
				return r
			},
			beklenenRed: RedListedeYok,
		},
		{
			ad: "cift origin",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Add("Origin", testDigerOrg)
				return r
			},
			beklenenRed: RedListedeYok,
		},
		{
			ad: "izinsiz origin",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Set("Origin", "https://evil.example:7443")
				return r
			},
			beklenenRed: RedKaynak,
		},
		{
			ad:          "listede olmayan yol",
			istek:       func() *http.Request { return gecerliOnIstek("/api/yok", http.MethodGet) },
			beklenenRed: RedListedeYok,
		},
		{
			ad:          "listede olmayan yontem",
			istek:       func() *http.Request { return gecerliOnIstek("/api/kimlik", http.MethodDelete) },
			beklenenRed: RedListedeYok,
		},
		{
			ad:          "kapali uc",
			istek:       func() *http.Request { return gecerliOnIstek("/api/kapali", http.MethodGet) },
			beklenenRed: RedListedeYok,
		},
		{
			ad:          "biletli uc",
			istek:       func() *http.Request { return gecerliOnIstek("/api/ws", http.MethodGet) },
			beklenenRed: RedListedeYok,
		},
		{
			ad: "ACRM yok",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Del("Access-Control-Request-Method")
				return r
			},
			beklenenRed: RedListedeYok,
		},
		{
			ad: "ACRM cift",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Add("Access-Control-Request-Method", http.MethodPost)
				return r
			},
			beklenenRed: RedListedeYok,
		},
		{
			ad: "kimliksiz",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Del("Tailscale-User-Login")
				return r
			},
			beklenenRed: RedKimlik,
		},
		{
			ad: "funnelli",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Header.Set("Tailscale-Funnel-Request", "?1")
				return r
			},
			beklenenRed: RedFunnel,
		},
		{
			ad: "yanlis host",
			istek: func() *http.Request {
				r := gecerliOnIstek("/api/kimlik", http.MethodGet)
				r.Host = "evil.example:7717"
				return r
			},
			beklenenRed: RedHost,
		},
	}

	for _, d := range retDurumlari {
		t.Run("ret_"+d.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			rec := o.calistir(d.istek())
			redDogrula(t, o, rec, http.StatusForbidden, d.beklenenRed)
			corsBasligiYokDogrula(t, rec.Header())
		})
	}
}
