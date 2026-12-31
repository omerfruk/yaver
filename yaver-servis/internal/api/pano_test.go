package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
)

func panoIstegi(tur, govde string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/pano", strings.NewReader(govde))
	taslak := yetkiliIstek(http.MethodPost, "/api/pano")
	r.Host, r.Header = taslak.Host, taslak.Header
	if tur != "" {
		r.Header.Set("Content-Type", tur)
	}
	return r
}

// Türkçe harfler, birleşik emoji, satır sonları ve baştaki sondaki boşluk iki yönde de
// bayt bayt korunur.
func TestPanoIkiYondeBozulmaz(t *testing.T) {
	metinler := []string{
		"Türkçe: ığüşöç İĞÜŞÖÇ",
		"emoji: 👩‍👩‍👧‍👦 🇹🇷 👍🏽 🎬",
		"  baştaki boşluk\n\tsekme\r\nWindows satırı\n\nson satır boş\n",
		`tırnak " ters \ yüzde %41 ve <b>etiket</b>`,
		"a",
	}
	for _, tur := range []string{"text/plain; charset=utf-8", "text/plain", "text/plain; charset=UTF-8"} {
		for _, metin := range metinler {
			a := yeniAktarim(t)
			h := a.isleyici()
			rec := sor(t, h, panoIstegi(tur, metin))
			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Fatalf("204 bekleniyordu: %d %s", rec.Code, rec.Body.String())
			}
			if a.arac.al() != metin {
				t.Fatalf("Mac'in panosuna bozuk yazıldı: %q → %q", metin, a.arac.al())
			}
			rec = sor(t, h, yetkiliIstek(http.MethodGet, "/api/pano"))
			if rec.Code != http.StatusOK || rec.Body.String() != metin {
				t.Fatalf("Mac'ten bozuk okundu: %d %q → %q", rec.Code, metin, rec.Body.String())
			}
			if tur := rec.Header().Get("Content-Type"); tur != "text/plain; charset=utf-8" {
				t.Fatalf("pano düz metin olarak dönmeliydi: %q", tur)
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("pano yanıtı nosniff taşımalıydı")
			}
		}
	}
}

func TestPanoYazmaReddi(t *testing.T) {
	tamSinir := strings.Repeat("a", pano.AzamiBoyut)
	ornekler := []struct {
		ad, tur, govde string
		parcali        bool
		durum          int
		kod            string
	}{
		{"tam sinir", "text/plain", tamSinir, false, http.StatusNoContent, ""},
		{"sinirin bir fazlasi", "text/plain", tamSinir + "a", false, http.StatusRequestEntityTooLarge, "cok-buyuk"},
		{"boyut bildirmeden sinirin bir fazlasi", "text/plain", tamSinir + "a", true, http.StatusRequestEntityTooLarge, "cok-buyuk"},
		{"cok baytli harfle sinir asimi", "text/plain", strings.Repeat("ş", pano.AzamiBoyut/2+1), false, http.StatusRequestEntityTooLarge, "cok-buyuk"},
		{"gecersiz UTF-8", "text/plain", "merhaba \xff\xfe", false, http.StatusBadRequest, "metin-degil"},
		{"yarim kalmis harf", "text/plain", "merhaba \xc5", false, http.StatusBadRequest, "metin-degil"},
		{"NUL", "text/plain", "a\x00b", false, http.StatusBadRequest, "metin-degil"},
		{"bos", "text/plain", "", false, http.StatusBadRequest, "metin-bos"},
		{"tur yok", "", "metin", false, http.StatusBadRequest, "istek-gecersiz"},
		{"JSON", "application/json", `{"metin":"x"}`, false, http.StatusBadRequest, "istek-gecersiz"},
		{"form", "application/x-www-form-urlencoded", "metin=x", false, http.StatusBadRequest, "istek-gecersiz"},
		{"baska kodlama", "text/plain; charset=iso-8859-9", "metin", false, http.StatusBadRequest, "istek-gecersiz"},
		{"HTML", "text/html", "<b>x</b>", false, http.StatusBadRequest, "istek-gecersiz"},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			a := yeniAktarim(t)
			a.arac.koy([]byte("onceki"))
			r := panoIstegi(o.tur, o.govde)
			if o.parcali {
				r.ContentLength = -1
			}
			rec := sor(t, a.isleyici(), r)
			if o.kod == "" {
				if rec.Code != o.durum || a.arac.al() != o.govde {
					t.Fatalf("metin yazılmalıydı: %d", rec.Code)
				}
				return
			}
			hataDogrula(t, rec, o.durum, o.kod, "")
			if a.arac.al() != "onceki" {
				t.Fatal("reddedilen istek Mac'in panosunu değiştirmemeliydi")
			}
		})
	}
}

func TestPanoOkumaReddi(t *testing.T) {
	ornekler := []struct {
		ad     string
		icerik []byte
		hata   error
		durum  int
		kod    string
	}{
		{"bos pano", nil, nil, http.StatusConflict, "pano-bos"},
		{"metin olmayan icerik", []byte("resim \xff\xd8\xff"), nil, http.StatusConflict, "metin-degil"},
		{"cok buyuk icerik", []byte(strings.Repeat("a", pano.AzamiBoyut+1)), nil, http.StatusRequestEntityTooLarge, "cok-buyuk"},
		{"arac yok", nil, pano.ErrAracYok, http.StatusServiceUnavailable, "pano-yok"},
		{"arac hata verdi", nil, errors.New("gizli-ic-ayrinti"), http.StatusInternalServerError, "pano-okunamadi"},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			a := yeniAktarim(t)
			a.arac.koy(o.icerik)
			a.arac.hata = o.hata
			rec := sor(t, a.isleyici(), yetkiliIstek(http.MethodGet, "/api/pano"))
			hataDogrula(t, rec, o.durum, o.kod, "")
			if strings.Contains(rec.Body.String(), "gizli-ic-ayrinti") || strings.Contains(rec.Body.String(), "resim") {
				t.Fatalf("hata yanıtı pano içeriği ya da iç ayrıntı taşımamalıydı: %s", rec.Body.String())
			}
		})
	}

	a := yeniAktarim(t)
	a.arac.hata = errors.New("yazılamadı")
	hataDogrula(t, sor(t, a.isleyici(), panoIstegi("text/plain", "metin")), http.StatusInternalServerError, "pano-yazilamadi", "")
	a.arac.hata = pano.ErrAracYok
	hataDogrula(t, sor(t, a.isleyici(), panoIstegi("text/plain", "metin")), http.StatusServiceUnavailable, "pano-yok", "")
}

// Pano yalnızca istenince okunur ve yazılır; başka hiçbir uç ona dokunmaz.
func TestPanoyaYalnizcaKendiUclariDokunur(t *testing.T) {
	a := yeniAktarim(t)
	calisti := 0
	a.pano = pano.Yeni(pano.PanoAdi("find"), pano.CalistiriciIle(func(_ context.Context, k pano.Komut) error {
		calisti++
		if k.Cikti != nil {
			_, _ = io.WriteString(k.Cikti, "metin")
		}
		return nil
	}))
	h := a.isleyici()
	a.koy(t, "a.txt", "x")
	sor(t, h, yetkiliIstek(http.MethodGet, "/api/kimlik"))
	sor(t, h, yetkiliIstek(http.MethodGet, "/api/dosyalar"))
	sor(t, h, yuklemeIstegi("?ad=b.txt", "x"))
	sor(t, h, indirmeIstegi("a.txt", a.biletAl(t, h, "a.txt")))
	if calisti != 0 {
		t.Fatalf("pano aracı çalışmamalıydı: %d", calisti)
	}
	sor(t, h, yetkiliIstek(http.MethodGet, "/api/pano"))
	if calisti != 1 {
		t.Fatalf("pano bir kez okunmalıydı: %d", calisti)
	}
}

// sonsuzGovde, kaç bayt okunduğunu sayar ve hiç bitmez.
type sonsuzGovde struct{ okunan int }

func (s *sonsuzGovde) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	s.okunan += len(p)
	return len(p), nil
}

// Boyutunu bildirmeyen gövde sınırda kesilir; tamamı belleğe alınıp sonra reddedilmez.
func TestPanoGovdesiSinirdaKesilir(t *testing.T) {
	a := yeniAktarim(t)
	govde := &sonsuzGovde{}
	r := panoIstegi("text/plain", "")
	r.Body, r.ContentLength = io.NopCloser(govde), -1
	hataDogrula(t, sor(t, a.isleyici(), r), http.StatusRequestEntityTooLarge, "cok-buyuk", "1 MB")
	if govde.okunan > 2*pano.AzamiBoyut {
		t.Fatalf("gövde sınırın çok ötesinde okundu: %d bayt", govde.okunan)
	}
}
