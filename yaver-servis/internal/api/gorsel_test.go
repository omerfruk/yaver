package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestGorselTaninanCihazaVerilir(t *testing.T) {
	resim := []byte("\x89PNG\r\n\x1a\nornek")
	is := &sahteIslemler{gorsel: resim, gorselImzasi: "0123456789abcdef"}
	h := uclarSunucusu(is)

	hataDogrula(t, sor(t, h, taninmayan(yetkiliIstek(http.MethodGet, "/api/gorsel"))), http.StatusForbidden, "izin-yok", "")
	rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/gorsel"))
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), resim) {
		t.Fatalf("resim olduğu gibi gelmeliydi: %d %q", rec.Code, rec.Body.String())
	}
	b := rec.Header()
	if b.Get("Content-Type") != "image/png" || b.Get("X-Content-Type-Options") != "nosniff" || b.Get("Cache-Control") != "no-store" {
		t.Fatalf("başlıklar: %v", b)
	}

	var yanit map[string]any
	if err := json.Unmarshal(sor(t, h, yetkiliIstek(http.MethodGet, "/api/kimlik")).Body.Bytes(), &yanit); err != nil || yanit["gorsel"] != "0123456789abcdef" {
		t.Fatalf("kimlik görselin imzasını taşımalıydı: %v %v", yanit["gorsel"], err)
	}
}

func TestGorselYoksaSoylenir(t *testing.T) {
	h := uclarSunucusu(&sahteIslemler{})
	hataDogrula(t, sor(t, h, yetkiliIstek(http.MethodGet, "/api/gorsel")), http.StatusNotFound, "gorsel-yok", "Bu Mac’in görseli yok.")
	rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/kimlik"))
	if bytes.Contains(rec.Body.Bytes(), []byte("gorsel")) {
		t.Fatalf("olmayan görselin alanı da olmamalıydı: %s", rec.Body)
	}
}
