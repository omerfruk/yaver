package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

func TestOturumlarUcu(t *testing.T) {
	is := &sahteIslemler{oturumlar: []terminal.OturumBilgisi{
		{Ad: "proje", Kimlik: "3-1798450200", Olusturma: time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC), Bagli: 1, Bizim: true, Pencere: 2},
	}, pencereler: []pencere.Pencere{{ID: "pencere-ttys001-5", Program: "vim", Klasor: "yaver", Uygulama: "iTerm"}}}
	h := uclarSunucusu(is)
	liste := func() *httptest.ResponseRecorder {
		return sor(t, h, yetkiliIstek(http.MethodGet, "/api/oturumlar"))
	}

	hataDogrula(t, sor(t, h, taninmayan(yetkiliIstek(http.MethodGet, "/api/oturumlar"))), http.StatusForbidden, "izin-yok", "")
	beklenen := `{"tmux":true,"oturumlar":[{"ad":"proje","kimlik":"3-1798450200","olusturma":"2026-12-28T09:30:00Z","bagli":1,"bizim":true,"pencere":2}],"pencereler":[{"id":"pencere-ttys001-5","program":"vim","klasor":"yaver","uygulama":"iTerm"}]}` + "\n"
	if rec := liste(); rec.Code != http.StatusOK || rec.Body.String() != beklenen {
		t.Fatalf("beklenen %s, alınan %d %s", beklenen, rec.Code, rec.Body.String())
	}
	// tmux'un olmaması hata değildir; arayüz listeyi gizler.
	is.oturumlar, is.pencereler, is.tmuxYok = nil, nil, true
	if rec := liste(); rec.Code != http.StatusOK || rec.Body.String() != `{"tmux":false,"oturumlar":[],"pencereler":[]}`+"\n" {
		t.Fatalf("tmux yokken boş liste bekleniyordu: %d %s", rec.Code, rec.Body.String())
	}
	is.hata = errors.New("/gizli/yol: tmux takıldı")
	hataDogrula(t, liste(), http.StatusInternalServerError, "ic-hata", "Oturumlar okunamadı")
}

func TestOturumAcUcu(t *testing.T) {
	ornekler := []struct {
		ad, govde string
		durum     int
		yanit     string
		cagri     string
	}{
		{"adli", `{"ad":"proje"}`, 201, `{"ad":"proje"}`, "ac " + testCihazID + " proje"},
		{"adsiz", `{}`, 201, `{"ad":"oturum-1"}`, "ac " + testCihazID + " "},
		{"ad null", `{"ad":null}`, 201, `{"ad":"oturum-1"}`, "ac " + testCihazID + " "},
		{"ad bos", `{"ad":""}`, 400, `"ad-gecersiz"`, ""},
		{"ad sayi", `{"ad":7}`, 400, `"istek-gecersiz"`, ""},
		{"govde bos", ``, 400, `"istek-gecersiz"`, ""},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			is := &sahteIslemler{}
			rec := sor(t, uclarSunucusu(is), jsonIstek("/api/oturumlar", o.govde))
			if rec.Code != o.durum || !strings.Contains(rec.Body.String(), o.yanit) || is.oturumCagrisi != o.cagri {
				t.Fatalf("beklenen %d %s %q, alınan %d %s %q", o.durum, o.yanit, o.cagri, rec.Code, rec.Body.String(), is.oturumCagrisi)
			}
		})
	}
	is := &sahteIslemler{}
	hataDogrula(t, sor(t, uclarSunucusu(is), taninmayan(jsonIstek("/api/oturumlar", `{}`))), http.StatusForbidden, "izin-yok", "")
	if is.oturumCagrisi != "" {
		t.Fatal("tanınmayan cihaz oturum açamamalıydı")
	}
}

func TestOturumBitirUcu(t *testing.T) {
	is := &sahteIslemler{}
	h := uclarSunucusu(is)
	bitir := func(yol string) *http.Request { return yetkiliIstek(http.MethodDelete, yol) }

	hataDogrula(t, sor(t, h, taninmayan(bitir("/api/oturumlar/proje"))), http.StatusForbidden, "izin-yok", "")
	if is.oturumCagrisi != "" {
		t.Fatal("tanınmayan cihaz oturum bitirememeliydi")
	}
	rec := sor(t, h, bitir("/api/oturumlar/proje_1-a"))
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || is.oturumCagrisi != "bitir "+testCihazID+" proje_1-a" {
		t.Fatalf("gövdesiz 204 bekleniyordu: %d %q %q", rec.Code, rec.Body.String(), is.oturumCagrisi)
	}

	// Yolu eğip büken istek işleyiciye hiç ulaşmaz; adı bozuk olan ise 400 alsın diye ulaşır.
	is.oturumCagrisi = ""
	for _, yol := range []string{
		"/api/oturumlar/", "/api/oturumlar/a/b", "/api/oturumlar/a%2Fb", "/api/oturumlar/../bilet", "/api/oturumlar/%2e%2e",
		"/api/oturumlar/..%2Fbilet", "/api/oturumlar//a", "/api/oturumlar/a%00", "/api/oturumlar/a%5Cb",
	} {
		hataDogrula(t, sor(t, h, bitir(yol)), http.StatusForbidden, "izin-yok", "")
	}
	for _, yontem := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		hataDogrula(t, sor(t, h, yetkiliIstek(yontem, "/api/oturumlar/proje")), http.StatusForbidden, "izin-yok", "")
	}
	hataDogrula(t, sor(t, h, bitir("/api/oturumlar")), http.StatusForbidden, "izin-yok", "")
	if is.oturumCagrisi != "" {
		t.Fatalf("işleyiciye ulaşılmamalıydı: %q", is.oturumCagrisi)
	}
	if sor(t, h, bitir("/api/oturumlar/a%3Bb")); is.oturumCagrisi != "bitir "+testCihazID+" a;b" {
		t.Fatalf("ad çözülmüş gelmeliydi: %q", is.oturumCagrisi)
	}
}

func TestOturumAdlandirUcu(t *testing.T) {
	is := &sahteIslemler{}
	h := uclarSunucusu(is)
	adlandir := func(govde string) *http.Request {
		return jsonIstekle(http.MethodPatch, "/api/oturumlar/proje", govde)
	}

	hataDogrula(t, sor(t, h, taninmayan(adlandir(`{"ad":"yeni"}`))), http.StatusForbidden, "izin-yok", "")
	for _, govde := range []string{``, `{"ad":7}`, `[]`} {
		hataDogrula(t, sor(t, h, adlandir(govde)), http.StatusBadRequest, "istek-gecersiz", "")
	}
	if is.oturumCagrisi != "" {
		t.Fatalf("işleyiciye ulaşılmamalıydı: %q", is.oturumCagrisi)
	}
	rec := sor(t, h, adlandir(`{"ad":"yeni"}`))
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || is.oturumCagrisi != "adlandir "+testCihazID+" proje yeni" {
		t.Fatalf("gövdesiz 204 bekleniyordu: %d %q %q", rec.Code, rec.Body.String(), is.oturumCagrisi)
	}
	// Bitirmenin cümlesi "kapat" der; burada ad değiştirilmek istenmiştir.
	is.hata = terminal.ErrBizimDegil
	hataDogrula(t, sor(t, h, adlandir(`{"ad":"yeni"}`)), http.StatusForbidden, "oturum-bizim-degil", "Adını")
}

// Öbür Mac'ten açılan sayfa da oturumu bitirip adını değiştirebilir; tarayıcı önce izin sorar.
func TestOturumOnIstegi(t *testing.T) {
	for _, yontem := range []string{http.MethodDelete, http.MethodPatch} {
		r := yetkiliIstek(http.MethodOptions, "/api/oturumlar/proje")
		r.Header.Set("Origin", "https://obur-mac.tail1234.ts.net:7443")
		r.Header.Set("Access-Control-Request-Method", yontem)
		rec := httptest.NewRecorder()
		uclarSunucusu(&sahteIslemler{}).ServeHTTP(rec, r)
		if rec.Code >= 300 || !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), yontem) {
			t.Fatalf("%s izni verilmeliydi: %d %v", yontem, rec.Code, rec.Header())
		}
	}
}

// Kodlar telefon arayüzüyle ortaktır; biri değişirse arayüz de değişmelidir.
func TestOturumHataEslemesi(t *testing.T) {
	ornekler := []struct {
		hata  error
		durum int
		kod   string
	}{
		{terminal.ErrAdGecersiz, 400, "ad-gecersiz"},
		{terminal.ErrOturumVar, 409, "oturum-var"},
		{terminal.ErrTmuxYok, 409, "tmux-yok"},
		{terminal.ErrOturumYok, 404, "oturum-yok"},
		{terminal.ErrBizimDegil, 403, "oturum-bizim-degil"},
		{fmt.Errorf("sarılmış: %w", terminal.ErrOturumYok), 404, "oturum-yok"},
		{errors.New("/gizli/yol: tmux takıldı"), 500, "ic-hata"},
	}
	for _, o := range ornekler {
		t.Run(o.kod, func(t *testing.T) {
			h := uclarSunucusu(&sahteIslemler{hata: o.hata})
			for _, r := range []*http.Request{
				jsonIstek("/api/oturumlar", `{"ad":"x"}`), yetkiliIstek(http.MethodDelete, "/api/oturumlar/x"),
				jsonIstekle(http.MethodPatch, "/api/oturumlar/x", `{"ad":"y"}`),
			} {
				rec := sor(t, h, r)
				hataDogrula(t, rec, o.durum, o.kod, "")
				if strings.Contains(rec.Body.String(), "gizli") {
					t.Fatalf("iç hata ayrıntısı telefona gitmemeli: %s", rec.Body.String())
				}
			}
		})
	}
}
