package yetki

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func fuzzASCIIKucuk(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// Yalnızca sahibin iki Mac'inin sunduğu arayüz geçer; adresin başka her yazımı yabancıdır.
func fuzzOriginIzinliMi(ham string) bool { return ham == testOrigin || ham == testDigerOrg }

func fuzzYolIzinliMi(r *http.Request) bool {
	if r.URL.Scheme != "" || r.URL.Host != "" || r.URL.Opaque != "" || r.URL.User != nil {
		return false
	}
	ep := r.URL.EscapedPath()
	switch ep {
	case "/", "/api/kimlik", "/api/cihaz-isi":
		return r.URL.Path == ep
	}
	if strings.HasPrefix(ep, "/api/dosyalar/") {
		parca := strings.TrimPrefix(ep, "/api/dosyalar/")
		if parca == "" || strings.Contains(parca, "/") {
			return false
		}
		cozulmusParca := strings.TrimPrefix(r.URL.Path, "/api/dosyalar/")
		if cozulmusParca == "" || cozulmusParca == "." || cozulmusParca == ".." || len(cozulmusParca) > 255 {
			return false
		}
		for i := 0; i < len(cozulmusParca); i++ {
			c := cozulmusParca[i]
			if c == '/' || c == '\\' || c <= 0x1F || c == 0x7F {
				return false
			}
		}
		return true
	}
	return false
}

func FuzzZincir(f *testing.F) {
	// Geçen tohumlar
	f.Add("GET", "/", testSahip, testHost, testHost, "", "same-origin", "", false)
	f.Add("GET", "/api/kimlik", testSahip, testHost, testHost, testOrigin, "", "", false)
	f.Add("GET", "/api/kimlik", "KULLANICI@EXAMPLE.COM", "ORNEK-MAC.TAIL1234.TS.NET:7443", testHost, testDigerOrg, "", "", false)
	f.Add("GET", "/api/cihaz-isi", testSahip, testHost, testHost, "", "same-origin", testAdres, false)
	f.Add("POST", "/api/cihaz-isi", testSahip, testHost, testHost, testOrigin, "", testAdres, false)
	f.Add("GET", "/api/dosyalar/not.txt", testSahip, testHost, testHost, testOrigin, "", testAdres, false)
	f.Add("GET", "/api/dosyalar/tatil%20foto%C4%9Fraf%C4%B1.jpg", testSahip, testHost, testHost, "", "same-origin", testAdres, false)
	// Reddedilen tohumlar
	f.Add("GET", "/api/kimlik", testSahip, testHost, testHost, "https://baskasi.tail1234.ts.net:7443", "", "", false)
	f.Add("GET", "/api/kimlik", testSahip, testHost, testHost, "", "same-origin", "", true)
	f.Add("GET", "/api/kimlik", "saldirgan@example.com", testHost, testHost, "", "same-origin", "", false)
	f.Add("GET", "/api/kimlik", testSahip, "evil.example:7717", testHost, "", "same-origin", "", false)
	f.Add("GET", "/api/kimlik", testSahip, testHost, testHost, "https://evil.example:7443", "", "", false)
	f.Add("GET", "/api/../api/kimlik", testSahip, testHost, testHost, "", "same-origin", "", false)
	f.Add("GET", "/api/dosyalar/%2e%2e", testSahip, testHost, testHost, "", "same-origin", testAdres, false)
	f.Add("GET", "/api/cihaz-isi", testSahip, testHost, testHost, "", "same-origin", "100.64.0.99", false)
	f.Add("GET", "/api/cihaz-isi", testSahip, testHost, testHost, "", "same-origin", "", false)
	f.Add("OPTIONS", "/api/cihaz-isi", testSahip, testHost, testHost, testOrigin, "", "", false)
	f.Add("GET", "https://ornek-mac.tail1234.ts.net:7443/api/kimlik", testSahip, testHost, testHost, "", "same-origin", "", false)

	uclar := []Uc{
		{Yontem: http.MethodGet, Yol: "/", Sinif: SinifKimlik},
		{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: SinifKimlik},
		{Yontem: http.MethodGet, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodPost, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
	}
	kimlik := yeniSahteKimlik()
	bilet := yeniSahteBilet()
	zincir := Yeni(kimlik, bilet, testKapi, uclar)

	f.Fuzz(func(t *testing.T, yontem, hedef, girisAdi, host, xfh, origin, sfs, xff string, funnel bool) {
		r, err := http.NewRequest(yontem, hedef, nil)
		if err != nil {
			t.Skip()
		}
		r.Host = host
		if xfh != "" {
			r.Header.Set("X-Forwarded-Host", xfh)
		}
		if girisAdi != "" {
			r.Header.Set("Tailscale-User-Login", girisAdi)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if sfs != "" {
			r.Header.Set("Sec-Fetch-Site", sfs)
		}
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		if funnel {
			r.Header.Set("Tailscale-Funnel-Request", "?1")
		}

		ulasti := false
		h := zincir.Sar(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			ulasti = true
			w.WriteHeader(http.StatusOK)
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)

		// Her yanıtta temel CORS/güvenlik değişmezleri korunur.
		if rec.Header().Get("Access-Control-Allow-Origin") == "*" {
			t.Fatalf("Access-Control-Allow-Origin * olamaz")
		}
		if _, varMi := rec.Header()["Access-Control-Allow-Credentials"]; varMi {
			t.Fatalf("Access-Control-Allow-Credentials yazılamaz")
		}

		if ulasti {
			if funnel {
				t.Fatalf("Funnel başlığı varken istek geçti")
			}
			girisler := r.Header["Tailscale-User-Login"]
			if len(girisler) != 1 || fuzzASCIIKucuk(girisler[0]) != testSahip {
				t.Fatalf("geçersiz giriş adı geçti: %q", girisler)
			}
			if fuzzASCIIKucuk(r.Host) != testHost {
				t.Fatalf("geçersiz Host geçti: %q", r.Host)
			}
			xfhler := r.Header["X-Forwarded-Host"]
			if len(xfhler) != 1 || fuzzASCIIKucuk(xfhler[0]) != testHost {
				t.Fatalf("geçersiz X-Forwarded-Host geçti: %q", xfhler)
			}
			if !fuzzYolIzinliMi(r) {
				t.Fatalf("izinli olmayan yol geçti: escaped=%q path=%q", r.URL.EscapedPath(), r.URL.Path)
			}
			cihazUcu := r.URL.Path == "/api/cihaz-isi" || strings.HasPrefix(r.URL.Path, "/api/dosyalar/")
			if r.Method != http.MethodGet && !(r.Method == http.MethodPost && r.URL.Path == "/api/cihaz-isi") {
				t.Fatalf("listede olmayan yöntem geçti: %q %q", r.Method, r.URL.Path)
			}
			if adres, err := netip.ParseAddr(xff); cihazUcu && (err != nil || kimlik.cihazlar[adres.Unmap()] == "") {
				t.Fatalf("iş yapan uç tanınan bir cihaz olmadan geçti: %q", xff)
			}
			if origler, varMi := r.Header["Origin"]; varMi {
				if len(origler) != 1 || !fuzzOriginIzinliMi(origler[0]) {
					t.Fatalf("geçersiz Origin geçti: %q", origler)
				}
			} else if r.Method != http.MethodGet || !(sfs == "same-origin" || !cihazUcu && (sfs == "" || sfs == "none")) {
				t.Fatalf("Origin'siz istek kaynak kanıtı olmadan geçti: yöntem=%q sfs=%q", r.Method, sfs)
			}
		} else {
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusNoContent {
				t.Fatalf("ulaşmayan istek 403/204 olmalıydı, alınan %d", rec.Code)
			}
		}
	})
}
