package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func logoSunucusu(logolar fs.FS) http.Handler {
	arayuz := fstest.MapFS{"index.html": {Data: []byte("sayfa")}, "logolar.json": {Data: []byte("[]\n")}}
	uclar := append(arayuzUclari(arayuz), logoUclari(logolar, slog.New(slog.DiscardHandler))...)
	return isleyiciKur(http.NewServeMux(), uclar, testYetkisi())
}

func TestLogolarKullanicininKlasorundenSunulur(t *testing.T) {
	klasor := t.TempDir()
	yaz := func(ad, icerik string) {
		if err := os.WriteFile(filepath.Join(klasor, ad), []byte(icerik), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	yaz("claude.svg", "<svg/>")
	yaz("codex.tek.svg", "<svg id='tek'/>")
	yaz("antigravity.png", "png")
	yaz("Büyük.svg", "x")
	yaz("notlar.txt", "x")
	yaz("dev.svg", string(make([]byte, azamiLogoB+1)))
	gizli := filepath.Join(t.TempDir(), "gizli.svg")
	if err := os.WriteFile(gizli, []byte("gizli"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gizli, filepath.Join(klasor, "bag.svg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(klasor, "klasor.svg"), 0o700); err != nil {
		t.Fatal(err)
	}

	isleyici := logoSunucusu(os.DirFS(klasor))
	iste := func(yol string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		isleyici.ServeHTTP(rec, yetkiliIstek(http.MethodGet, yol))
		return rec
	}
	for yol, beklenen := range map[string][2]string{
		"/logolar.json":            {`["antigravity.png","claude.svg","codex.tek.svg"]`, "application/json; charset=utf-8"},
		"/logolar/claude.svg":      {"<svg/>", "image/svg+xml"},
		"/logolar/codex.tek.svg":   {"<svg id='tek'/>", "image/svg+xml"},
		"/logolar/antigravity.png": {"png", "image/png"},
	} {
		if r := iste(yol); r.Code != http.StatusOK || r.Body.String() != beklenen[0] || r.Header().Get("Content-Type") != beklenen[1] {
			t.Errorf("%s: %d %q %q", yol, r.Code, r.Header().Get("Content-Type"), r.Body.String())
		}
	}
	for _, yol := range []string{"/logolar/bag.svg", "/logolar/dev.svg", "/logolar/notlar.txt", "/logolar/klasor.svg", "/logolar/", "/logolar/yok.svg"} {
		if r := iste(yol); r.Code != http.StatusForbidden {
			t.Errorf("%s sunulmamalıydı: %d", yol, r.Code)
		}
	}
	yabanci := yetkiliIstek(http.MethodGet, "/logolar/claude.svg")
	yabanci.Header.Del("Tailscale-User-Login")
	rec := httptest.NewRecorder()
	isleyici.ServeHTTP(rec, yabanci)
	if rec.Code != http.StatusForbidden {
		t.Errorf("kimliksiz isteğe logo verildi: %d", rec.Code)
	}
}

func TestLogoYokkenListeBostur(t *testing.T) {
	for ad, klasor := range map[string]fs.FS{"verilmedi": nil, "klasor yok": os.DirFS(filepath.Join(t.TempDir(), "yok"))} {
		rec := httptest.NewRecorder()
		logoSunucusu(klasor).ServeHTTP(rec, yetkiliIstek(http.MethodGet, "/logolar.json"))
		if rec.Code != http.StatusOK || rec.Body.String() != "[]" {
			t.Errorf("%s: %d %q", ad, rec.Code, rec.Body.String())
		}
	}
}
