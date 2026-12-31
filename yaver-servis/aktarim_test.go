package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
)

// telefonIstegi, telefonun isteğini tailscale serve'ün ilettiği biçimde yollar. GET istekleri
// tarayıcının gezinmesi gibi Origin taşımaz.
func telefonIstegi(t *testing.T, yontem, adres, yol, tur, govde string) (*http.Response, string) {
	t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), beklemeUstSuresi)
	defer iptal()
	istek, err := http.NewRequestWithContext(ctx, yontem, "http://"+adres+yol, strings.NewReader(govde))
	if err != nil {
		t.Fatal(err)
	}
	istek.Host, istek.Header = serveBasliklari(disKapi)
	if yontem != http.MethodGet {
		istek.Header.Set("Origin", "https://"+istek.Host)
	} else {
		istek.Header.Set("Sec-Fetch-Site", "same-origin")
		istek.Header.Set("Sec-Fetch-Dest", "document")
	}
	if tur != "" {
		istek.Header.Set("Content-Type", tur)
	}
	yanit, err := http.DefaultClient.Do(istek)
	if err != nil {
		t.Fatalf("%s %s isteği başarısız: %v", yontem, yol, err)
	}
	defer yanit.Body.Close()
	alinan, err := io.ReadAll(yanit.Body)
	if err != nil {
		t.Fatal(err)
	}
	return yanit, string(alinan)
}

// Gerçek ikili --dosya-kok ve --pano-adi ile: dosya gidip geliyor, pano iki yönde çalışıyor,
// kullanıcının İndirilenler klasörüne dokunulmuyor ve kayda ad ile metin girmiyor.
func TestIkiliDosyaVePano(t *testing.T) {
	t.Parallel()
	const (
		dosyaAdi = "Gizli Sözleşme 🎬.mov"
		metin    = "Türkçe ığüşöç 👩‍👩‍👧 parola-gibi-metin"
	)
	icerik := strings.Repeat("video-icerigi-", 4096)
	o := yeniAltOrtam(t)
	kok := filepath.Join(t.TempDir(), "ortak")
	s := altSurecBaslat(t, o, "--port", "0", "--gelistirme", "--dosya-kok", kok, "--pano-adi", "find")
	s.satirlar(t, satirKapali, satirKimseYok)
	s.yolla(t, `{"tip":"erisim","acik":true}`)
	s.satirlar(t, satirHazirlaniyor, satirAcik(disKapi))
	adres := adresBekle(t, s.adresKanali)

	var kimlik struct{ Ozellikler struct{ Dosya, Pano bool } }
	if _, govde := telefonIstegi(t, "GET", adres, "/api/kimlik", "", ""); json.Unmarshal([]byte(govde), &kimlik) != nil || !kimlik.Ozellikler.Dosya || !kimlik.Ozellikler.Pano {
		t.Fatalf("dosya ve pano açık görünmeliydi: %s", govde)
	}
	if _, err := os.Lstat(kok); !os.IsNotExist(err) {
		t.Fatal("ortak klasör ilk kullanımdan önce açılmamalıydı")
	}

	yanit, govde := telefonIstegi(t, "POST", adres, "/api/dosyalar?ad="+url.QueryEscape(dosyaAdi), "application/octet-stream", icerik)
	if yanit.StatusCode != http.StatusCreated || !strings.Contains(govde, `"ad":"`+dosyaAdi+`"`) {
		t.Fatalf("yükleme 201 dönmeliydi: %d %s", yanit.StatusCode, govde)
	}
	if yazilan, err := os.ReadFile(filepath.Join(kok, dosyaAdi)); err != nil || string(yazilan) != icerik {
		t.Fatalf("dosya verilen klasöre yazılmalıydı: %v", err)
	}
	if yanit, govde = telefonIstegi(t, "GET", adres, "/api/dosyalar", "", ""); yanit.StatusCode != http.StatusOK || !strings.Contains(govde, dosyaAdi) {
		t.Fatalf("dosya listede olmalıydı: %d %s", yanit.StatusCode, govde)
	}

	var bilet struct{ Bilet string }
	istek, _ := json.Marshal(map[string]string{"tur": "dosya", "ad": dosyaAdi})
	jsonYolla(t, adres, "/api/bilet", string(istek), &bilet)
	indirmeYolu := "/api/dosyalar/" + url.PathEscape(dosyaAdi) + "?bilet=" + bilet.Bilet
	yanit, govde = telefonIstegi(t, "GET", adres, indirmeYolu, "", "")
	if yanit.StatusCode != http.StatusOK || govde != icerik {
		t.Fatalf("dosya biletle inmeliydi: %d (%d bayt)", yanit.StatusCode, len(govde))
	}
	if h := yanit.Header; h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") {
		t.Fatalf("indirme başlıkları eksik: %v", h)
	}
	if yanit, _ = telefonIstegi(t, "GET", adres, indirmeYolu, "", ""); yanit.StatusCode != http.StatusForbidden {
		t.Fatalf("bilet ikinci kez geçmemeliydi: %d", yanit.StatusCode)
	}

	if yanit, govde = telefonIstegi(t, "POST", adres, "/api/pano", "text/plain; charset=utf-8", metin); yanit.StatusCode != http.StatusNoContent {
		t.Fatalf("metin panoya konmalıydı: %d %s", yanit.StatusCode, govde)
	}
	if yanit, govde = telefonIstegi(t, "GET", adres, "/api/pano", "", ""); yanit.StatusCode != http.StatusOK || govde != metin {
		t.Fatalf("metin panodan bozulmadan okunmalıydı: %d %q", yanit.StatusCode, govde)
	}

	if err := s.komut.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Fatalf("servis temiz kapanmalıydı: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(o.ev, "Downloads")); !os.IsNotExist(err) {
		t.Fatal("kullanıcının İndirilenler klasörüne dokunulmamalıydı")
	}

	s.stderrKilit.Lock()
	gunluk := strings.Join(s.stderrSatir, "\n")
	s.stderrKilit.Unlock()
	kayit := kayitMetni(t, filepath.Join(o.veri, "kayit")) + gunluk
	for _, olay := range []string{"dosya-yuklendi", "dosya-indirildi", "pano-yazildi", "pano-okundu"} {
		if !strings.Contains(kayit, "olay="+olay+" bayt=") {
			t.Errorf("kayıtta %s olayı yok:\n%s", olay, kayit)
		}
	}
	for _, yasak := range []string{dosyaAdi, "Sözleşme", "S%C3%B6zle", "video-icerigi", "ığüşöç", "parola-gibi", bilet.Bilet} {
		if strings.Contains(kayit, yasak) {
			t.Errorf("kayıtta %q geçmemeliydi:\n%s", yasak, kayit)
		}
	}
}

// Geliştirme kipi bayrak verilmese de kullanıcının İndirilenler klasörünü ve panosunu kullanmaz.
func TestOrtakKlasorVePanoSecimi(t *testing.T) {
	const veri = "/veri/klasoru"
	varsayilan := filepath.Join(os.Getenv("HOME"), "Downloads", "Yaver")
	klasorler := []struct {
		ad       string
		b        bayraklar
		beklenen string
	}{
		{"uygulama", bayraklar{}, varsayilan},
		{"gelistirme, bayraksiz", bayraklar{gelistirme: true}, filepath.Join(veri, "dosyalar")},
		{"gelistirme, bayrakli", bayraklar{gelistirme: true, dosyaKok: "/baska/yer"}, "/baska/yer"},
	}
	for _, k := range klasorler {
		if kok, err := dosyaKokuSec(k.b, veri); err != nil || kok != k.beklenen {
			t.Errorf("%s: beklenen %q, alınan %q (%v)", k.ad, k.beklenen, kok, err)
		}
	}

	calisti := false
	izle := []pano.Secenek{pano.CalistiriciIle(func(context.Context, pano.Komut) error {
		calisti = true
		return nil
	})}
	if panoSec(bayraklar{gelistirme: true}, izle) != nil {
		t.Error("geliştirme kipinde pano adı verilmeden pano kapalı kalmalıydı")
	}
	if panoSec(bayraklar{gelistirme: true, panoAdi: "find"}, izle) == nil || panoSec(bayraklar{}, izle) == nil {
		t.Error("pano adı verilince ve uygulama kipinde pano açık olmalıydı")
	}
	if calisti {
		t.Error("pano seçilirken araç çalıştırılmamalıydı")
	}
}
