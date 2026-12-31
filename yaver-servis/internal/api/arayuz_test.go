package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

func arayuzSunucusu(dosyalar fs.FS) http.Handler {
	uclar := arayuzUclari(dosyalar)
	return isleyiciKur(http.NewServeMux(), uclar, testYetkisi())
}

func TestArayuzDosyalariKendiligindenSunulur(t *testing.T) {
	dosyalar := fstest.MapFS{
		"index.html":                      {Data: []byte("anasayfa")},
		"js/uygulama.js":                  {Data: []byte("betik")},
		"js/ucuncu-taraf/rfb.mjs":         {Data: []byte("modül")},
		"stil/temel.css":                  {Data: []byte("stil")},
		"ikon.svg":                        {Data: []byte("<svg/>")},
		"ikon-192.png":                    {Data: []byte("png")},
		"uygulama.webmanifest":            {Data: []byte("{}")},
		"eski/manifest.json":              {Data: []byte("{}")},
		"veri.json":                       {Data: []byte("{}")},
		"js/ucuncu-taraf/LICENSE":         {Data: []byte("lisans")},
		"js/ucuncu-taraf/alt/klasor/a.js": {Data: []byte("derin")},
	}
	isleyici := arayuzSunucusu(dosyalar)

	ornekler := []struct{ yol, dosya, tur string }{
		{"/", "index.html", "text/html; charset=utf-8"},
		{"/index.html", "index.html", "text/html; charset=utf-8"},
		{"/js/uygulama.js", "js/uygulama.js", "text/javascript; charset=utf-8"},
		{"/js/ucuncu-taraf/rfb.mjs", "js/ucuncu-taraf/rfb.mjs", "text/javascript; charset=utf-8"},
		{"/stil/temel.css", "stil/temel.css", "text/css; charset=utf-8"},
		{"/ikon.svg", "ikon.svg", "image/svg+xml"},
		{"/ikon-192.png", "ikon-192.png", "image/png"},
		{"/uygulama.webmanifest", "uygulama.webmanifest", "application/manifest+json"},
		{"/eski/manifest.json", "eski/manifest.json", "application/manifest+json"},
		{"/veri.json", "veri.json", "application/json; charset=utf-8"},
		{"/js/ucuncu-taraf/LICENSE", "js/ucuncu-taraf/LICENSE", "application/octet-stream"},
		{"/js/ucuncu-taraf/alt/klasor/a.js", "js/ucuncu-taraf/alt/klasor/a.js", "text/javascript; charset=utf-8"},
	}
	for _, o := range ornekler {
		t.Run(o.yol, func(t *testing.T) {
			rec := httptest.NewRecorder()
			isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodGet, o.yol))
			if rec.Code != http.StatusOK || rec.Body.String() != string(dosyalar[o.dosya].Data) {
				t.Fatalf("dosya sunulmalıydı: %d %q", rec.Code, rec.Body.String())
			}
			h := rec.Header()
			if h.Get("Content-Type") != o.tur || h.Get("Cache-Control") != "no-cache" || h.Get("ETag") == "" {
				t.Fatalf("beklenen tür %q ve no-cache, alınan %v", o.tur, h)
			}
			if csp := h.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
				t.Fatalf("zincirin CSP'si ezilmemeliydi: %q", csp)
			}
		})
	}

	for _, yol := range []string{"/js", "/js/", "/js/olmayan.js", "/web/index.html", "/.DS_Store", "/js/../index.html", "/JS/uygulama.js", "/js/uygulama.js/"} {
		rec := httptest.NewRecorder()
		isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodGet, yol))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s dosya değil, 403 almalıydı: %d", yol, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodPost, "/js/uygulama.js"))
	if rec.Code != http.StatusForbidden {
		t.Errorf("dosyaya yalnızca GET geçmeliydi: %d", rec.Code)
	}
}

func TestTelefonunYokladigiIkonYollari(t *testing.T) {
	const ikon = "ikonun kendisi"
	type ret struct {
		neden       yetki.RedNedeni
		yontem, yol string
	}
	var retler []ret
	erisim := testYetkisi()
	erisim.RedBildir = func(neden yetki.RedNedeni, yontem, yol string) {
		retler = append(retler, ret{neden, yontem, yol})
	}
	isleyici := isleyiciKur(http.NewServeMux(), arayuzUclari(fstest.MapFS{
		"index.html":   {Data: []byte("anasayfa")},
		"ikon-180.png": {Data: []byte(ikon)},
	}), erisim)
	iste := func(r *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		isleyici.ServeHTTP(rec, r)
		return rec
	}
	reddedilmeli := func(t *testing.T, r *http.Request, neden yetki.RedNedeni) {
		t.Helper()
		retler = nil
		rec := iste(r)
		if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), ikon) {
			t.Errorf("%s %s 403 almalıydı: %d %q", r.Method, r.URL.Path, rec.Code, rec.Body.String())
		}
		if len(retler) != 1 || retler[0] != (ret{neden, r.Method, r.URL.Path}) {
			t.Errorf("%s %s için %q reddi bekleniyordu: %v", r.Method, r.URL.Path, neden, retler)
		}
	}

	etiket := iste(yetkiliIstek(http.MethodGet, "/ikon-180.png")).Header().Get("ETag")
	// Adlar iOS'tan gelir; listeden değil buradan okunur ki birinin silinmesi fark edilsin.
	for _, yol := range []string{
		"/favicon.ico", "/apple-touch-icon.png", "/apple-touch-icon-precomposed.png",
		"/apple-touch-icon-120x120.png", "/apple-touch-icon-120x120-precomposed.png",
		"/apple-touch-icon-152x152.png", "/apple-touch-icon-152x152-precomposed.png",
		"/apple-touch-icon-240x240.png", "/apple-touch-icon-240x240-precomposed.png",
	} {
		t.Run(yol, func(t *testing.T) {
			retler = nil
			rec := iste(yetkiliIstek(http.MethodGet, yol))
			h := rec.Header()
			if rec.Code != http.StatusOK || rec.Body.String() != ikon || h.Get("Content-Type") != "image/png" || h.Get("ETag") != etiket {
				t.Errorf("aynı ikon PNG olarak dönmeliydi: %d %q %v", rec.Code, rec.Body.String(), h)
			}
			if len(retler) != 0 {
				t.Errorf("ret kaydına düşmemeliydi: %v", retler)
			}

			kimliksiz := yetkiliIstek(http.MethodGet, yol)
			kimliksiz.Header.Del("Tailscale-User-Login")
			reddedilmeli(t, kimliksiz, yetki.RedKimlik)
			baskasi := yetkiliIstek(http.MethodGet, yol)
			baskasi.Header.Set("Tailscale-User-Login", "baskasi@example.com")
			reddedilmeli(t, baskasi, yetki.RedKimlik)
			for _, yontem := range []string{http.MethodHead, http.MethodPost} {
				reddedilmeli(t, yetkiliIstek(yontem, yol), yetki.RedListedeYok)
			}
		})
	}
	for _, yol := range []string{"/favicon.png", "/FAVICON.ICO", "/js/favicon.ico", "/favicon.ico/", "/apple-touch-icon", "/apple-touch-icon-1x1.png", "/apple-touch-icon-120x120-precomposed.png.html"} {
		reddedilmeli(t, yetkiliIstek(http.MethodGet, yol), yetki.RedListedeYok)
	}
}

func TestArayuzDegismeyenDosyaYenidenInmez(t *testing.T) {
	isleyici := arayuzSunucusu(fstest.MapFS{"index.html": {Data: []byte("bir"), ModTime: time.Now()}})
	ilk := httptest.NewRecorder()
	isleyici.ServeHTTP(ilk, yetkiliIstek(http.MethodGet, "/"))

	istek := yetkiliIstek(http.MethodGet, "/")
	istek.Header.Set("If-None-Match", ilk.Header().Get("ETag"))
	ikinci := httptest.NewRecorder()
	isleyici.ServeHTTP(ikinci, istek)
	if ikinci.Code != http.StatusNotModified || ikinci.Body.Len() != 0 {
		t.Fatalf("304 bekleniyordu, alınan %d %q", ikinci.Code, ikinci.Body.String())
	}

	yeni := httptest.NewRecorder()
	arayuzSunucusu(fstest.MapFS{"index.html": {Data: []byte("iki")}}).ServeHTTP(yeni, istek)
	if yeni.Code != http.StatusOK || yeni.Body.String() != "iki" {
		t.Fatalf("güncellenen dosya yeniden inmeliydi: %d %q", yeni.Code, yeni.Body.String())
	}
}

func TestSunulamayanArayuzAcilistaDurdurur(t *testing.T) {
	ornekler := map[string]fstest.MapFS{
		"anasayfa yok":        {"js/a.js": {}},
		"yola yazilamayan ad": {"index.html": {}, "ikon büyük.svg": {}},
	}
	for ad, dosyalar := range ornekler {
		t.Run(ad, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("açılışta panic bekleniyordu")
				}
			}()
			arayuzSunucusu(dosyalar)
		})
	}
}
