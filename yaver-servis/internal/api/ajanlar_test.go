package api

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
)

func TestAjanlarUcu(t *testing.T) {
	is := &sahteIslemler{orcaTelefonda: true, ajanlar: []ajan.Ajan{
		{ID: "orca-a:b", Kaynak: ajan.KaynakOrca, Ajan: "claude", Durum: ajan.DurumBekliyor, Baslik: "Giriş", Proje: "yaver", Dal: "main", Mesaj: "Alayım mı?", Zaman: time.Date(2026, 12, 29, 9, 30, 0, 0, time.UTC)},
		{ID: "terminal-x", Kaynak: ajan.KaynakTerminal, Ajan: "codex", Durum: ajan.DurumAcik, Baslik: "x", Oturum: "x"},
	}}
	h := uclarSunucusu(is)
	hataDogrula(t, sor(t, h, taninmayan(yetkiliIstek(http.MethodGet, "/api/ajanlar"))), http.StatusForbidden, "izin-yok", "")
	beklenen := `{"ajanlar":[{"id":"orca-a:b","kaynak":"orca","ajan":"claude","durum":"bekliyor","baslik":"Giriş","proje":"yaver","dal":"main","mesaj":"Alayım mı?","zaman":"2026-12-29T09:30:00Z"},` +
		`{"id":"terminal-x","kaynak":"terminal","ajan":"codex","durum":"acik","baslik":"x","oturum":"x"}],"orcaTelefonda":true}` + "\n"
	if rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/ajanlar")); rec.Code != http.StatusOK || rec.Body.String() != beklenen {
		t.Fatalf("beklenen %s, alınan %d %s", beklenen, rec.Code, rec.Body.String())
	}
	is.ajanlar, is.orcaTelefonda = nil, false
	if rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/ajanlar")); rec.Body.String() != `{"ajanlar":[],"orcaTelefonda":false}`+"\n" {
		t.Fatalf("boş liste bekleniyordu: %s", rec.Body.String())
	}
}

func TestAjanGosterUcu(t *testing.T) {
	is := &sahteIslemler{}
	h := uclarSunucusu(is)
	goster := func(yol string) *http.Request { return yetkiliIstek(http.MethodPost, yol) }

	// Kaynağı belli olmayan istek kullanıcının ekranını değiştiremez.
	kaynaksiz := goster("/api/ajanlar/orca-a")
	kaynaksiz.Header.Del("Origin")
	yabanci := goster("/api/ajanlar/orca-a")
	yabanci.Header.Set("Origin", "https://baskasi.tail1234.ts.net:7443")
	for _, r := range []*http.Request{taninmayan(goster("/api/ajanlar/orca-a")), kaynaksiz, yabanci, goster("/api/ajanlar/"), goster("/api/ajanlar/a%2Fb"), yetkiliIstek(http.MethodGet, "/api/ajanlar/orca-a")} {
		hataDogrula(t, sor(t, h, r), http.StatusForbidden, "izin-yok", "")
	}
	if is.ajanCagrisi != "" {
		t.Fatalf("reddedilen istek Orca'ya ulaşmamalıydı: %s", is.ajanCagrisi)
	}

	rec := sor(t, h, goster("/api/ajanlar/orca-s%3Ay"))
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || is.ajanCagrisi != testCihazID+" orca-s:y" {
		t.Fatalf("gövdesiz 204 bekleniyordu: %d %q %q", rec.Code, rec.Body.String(), is.ajanCagrisi)
	}
	for _, o := range []struct {
		hata  error
		durum int
		kod   string
	}{
		{ajan.ErrAjanYok, http.StatusNotFound, "ajan-yok"},
		{ajan.ErrOrcaYok, http.StatusConflict, "orca-yok"},
		{pencere.ErrPencereYok, http.StatusNotFound, "pencere-yok"},
		{fmt.Errorf("%w: /gizli/yol", pencere.ErrAcilamadi), http.StatusInternalServerError, "ic-hata"},
		{errors.New("/gizli/yol"), http.StatusInternalServerError, "ic-hata"},
	} {
		is.hata = o.hata
		hataDogrula(t, sor(t, h, goster("/api/ajanlar/orca-a")), o.durum, o.kod, "")
	}
}
