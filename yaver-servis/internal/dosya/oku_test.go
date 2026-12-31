package dosya

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestListeleSiraFiltreSinirVeJSON(t *testing.T) {
	t.Parallel()

	t.Run("boş klasörde boş dilim ve JSON []", func(t *testing.T) {
		k, _ := testKlasorAc(t)
		liste, err := k.Listele()
		if err != nil {
			t.Fatalf("Listele başarısız: %v", err)
		}
		if liste == nil || len(liste) != 0 {
			t.Fatalf("nil olmayan boş dilim beklenirdi, gelen: %#v", liste)
		}
		ham, err := json.Marshal(liste)
		if err != nil {
			t.Fatal(err)
		}
		if string(ham) != "[]" {
			t.Fatalf("JSON beklenen [], gelen %s", ham)
		}
	})

	t.Run("sıra, kesirli saniye, eşitlikte ad, UTC tam saniye ve JSON alan adları", func(t *testing.T) {
		k, kok := testKlasorAc(t)

		taban := time.Date(2026, 5, 10, 14, 30, 45, 0, time.FixedZone("TRT", 3*3600))
		// Aynı saniye içinde kesirli fark ve eşit zamanda ad sırası
		dosyalar := []struct {
			ad     string
			icerik string
			zaman  time.Time
		}{
			{"eski.txt", "1", taban.Add(-10 * time.Second)},
			{"kesir-100.txt", "12", taban.Add(100 * time.Millisecond)},
			{"kesir-900.txt", "123", taban.Add(900 * time.Millisecond)},
			{"kesir-500-b.txt", "1234", taban.Add(500 * time.Millisecond)},
			{"kesir-500-a.txt", "12345", taban.Add(500 * time.Millisecond)},
			{"en-yeni.txt", "123456", taban.Add(5 * time.Second)},
		}
		for _, d := range dosyalar {
			yol := filepath.Join(kok, d.ad)
			dosyaYazHam(t, yol, d.icerik)
			zamanAyarla(t, yol, d.zaman)
		}

		// Listede görünmemesi gereken girdiler
		dosyaYazHam(t, filepath.Join(kok, ".gizli"), "g")
		dosyaYazHam(t, filepath.Join(kok, ".yaver-yukleme-0123456789abcdef0123456789abcdef"), "t")
		dosyaYazHam(t, filepath.Join(kok, "sonu-nokta."), "n")
		if err := os.Mkdir(filepath.Join(kok, "alt-klasor"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(kok, "en-yeni.txt"), filepath.Join(kok, "bag.txt")); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(kok, "boru"), 0o600); err != nil {
			t.Fatal(err)
		}

		liste, err := k.Listele()
		if err != nil {
			t.Fatalf("Listele başarısız: %v", err)
		}

		beklenenAdlar := []string{
			"en-yeni.txt",
			"kesir-900.txt",
			"kesir-500-a.txt",
			"kesir-500-b.txt",
			"kesir-100.txt",
			"eski.txt",
		}
		if len(liste) != len(beklenenAdlar) {
			t.Fatalf("beklenen %d öğe, gelen %d: %+v", len(beklenenAdlar), len(liste), liste)
		}
		for i, beklenenAd := range beklenenAdlar {
			if liste[i].Ad != beklenenAd {
				t.Errorf("sıra %d: beklenen %q, gelen %q", i, beklenenAd, liste[i].Ad)
			}
			if liste[i].Degisim.Location() != time.UTC {
				t.Errorf("%q Degisim UTC değil: %v", liste[i].Ad, liste[i].Degisim.Location())
			}
			if liste[i].Degisim.Nanosecond() != 0 {
				t.Errorf("%q Degisim tam saniye değil: %v", liste[i].Ad, liste[i].Degisim)
			}
		}

		// JSON alan adlarını doğrula
		ham, err := json.Marshal(liste[0])
		if err != nil {
			t.Fatal(err)
		}
		var alanlar map[string]any
		if err := json.Unmarshal(ham, &alanlar); err != nil {
			t.Fatal(err)
		}
		if len(alanlar) != 3 {
			t.Fatalf("JSON tam 3 alan içermeliydi: %s", ham)
		}
		for _, anahtar := range []string{"ad", "boyut", "degisim"} {
			if _, ok := alanlar[anahtar]; !ok {
				t.Errorf("JSON alanı eksik: %q (%s)", anahtar, ham)
			}
		}
	})

	t.Run("1005 dosyada sıralamadan sonra en yeni 1000 döner", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		taban := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

		// En eski 5 dosya ada göre en başta (0000..0004), en yeniler sonda (1000..1004).
		for i := range 1005 {
			ad := fmt.Sprintf("%04d.txt", i)
			yol := filepath.Join(kok, ad)
			dosyaYazHam(t, yol, "x")
			zamanAyarla(t, yol, taban.Add(time.Duration(i)*time.Second))
		}

		liste, err := k.Listele()
		if err != nil {
			t.Fatalf("Listele başarısız: %v", err)
		}
		if len(liste) != 1000 {
			t.Fatalf("beklenen 1000 öğe, gelen %d", len(liste))
		}
		if liste[0].Ad != "1004.txt" {
			t.Fatalf("en yeni dosya 1004.txt olmalıydı, gelen %q", liste[0].Ad)
		}
		if liste[999].Ad != "0005.txt" {
			t.Fatalf("1000. dosya 0005.txt olmalıydı, gelen %q", liste[999].Ad)
		}
	})
}

func TestOkuGecersizAdVeKacis(t *testing.T) {
	t.Parallel()

	temel := t.TempDir()
	dosyaYazHam(t, filepath.Join(temel, "sir.txt"), "gizli-ust")
	kok := filepath.Join(temel, "Yaver")
	k, err := Ac(kok)
	if err != nil {
		t.Fatal(err)
	}

	gecersizler := []string{
		"", ".", "..", "../sir.txt", "a/b", "/a", `a\b`, ".gizli",
		"a\x00b", "a\nb", "a\rb", "a\x7fb", "a\u0085b", "a\u202eb",
		"a\u2066b", "a\u200bb", "a\ufeffb", "a\u2028b", "a\xffb",
		strings.Repeat("a", 256), strings.Repeat("ş", 128),
		"a.", "a ", "a\u00a0",
	}
	for _, ad := range gecersizler {
		ic, bilgi, err := k.Oku(ad)
		if !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("Oku(%q) beklenen ErrAdGecersiz, gelen: %v", ad, err)
		}
		if ic != nil {
			_ = ic.Close()
			t.Errorf("Oku(%q) hata durumunda nil Icerik dönmeliydi", ad)
		}
		if bilgi != (Bilgi{}) {
			t.Errorf("Oku(%q) hata durumunda boş Bilgi dönmeliydi: %+v", ad, bilgi)
		}
	}

	if ic, _, err := k.Oku("olmayan.txt"); !errors.Is(err, ErrYok) || ic != nil {
		t.Fatalf("olmayan dosya için (nil, ErrYok) beklenirdi, gelen (%v, %v)", ic, err)
	}
}

func TestSembolikBaglarHerBiri(t *testing.T) {
	t.Parallel()

	temel := t.TempDir()
	disDosya := filepath.Join(temel, "dis.txt")
	dosyaYazHam(t, disDosya, "dis-icerik")
	disKlasor := filepath.Join(temel, "dis-klasor")
	if err := os.Mkdir(disKlasor, 0o700); err != nil {
		t.Fatal(err)
	}

	kok := filepath.Join(temel, "Yaver")
	k, err := Ac(kok)
	if err != nil {
		t.Fatal(err)
	}
	icDosya := filepath.Join(kok, "ic.txt")
	dosyaYazHam(t, icDosya, "ic-icerik")

	baglar := []struct {
		ad         string
		hedef      string
		sonrakiAd  string
		hedefDosya string
		hedefVeri  string
	}{
		{"bag-ic.txt", icDosya, "bag-ic (2).txt", icDosya, "ic-icerik"},
		{"bag-dis.txt", disDosya, "bag-dis (2).txt", disDosya, "dis-icerik"},
		{"bag-klasor", disKlasor, "bag-klasor (2)", "", ""},
		{"bag-kopuk.txt", filepath.Join(temel, "hic-yok"), "bag-kopuk (2).txt", "", ""},
	}

	for _, b := range baglar {
		if err := os.Symlink(b.hedef, filepath.Join(kok, b.ad)); err != nil {
			t.Fatal(err)
		}
	}

	// Listele hiçbir bağı göstermemeli
	liste, err := k.Listele()
	if err != nil {
		t.Fatal(err)
	}
	if len(liste) != 1 || liste[0].Ad != "ic.txt" {
		t.Fatalf("Listele yalnızca ic.txt göstermeliydi: %+v", liste)
	}

	// Her bağ ayrı ayrı: Oku -> ErrDuzDosyaDegil, Yaz -> ad (2) ve bağ/hedef değişmez
	for _, b := range baglar {
		if ic, _, err := k.Oku(b.ad); !errors.Is(err, ErrDuzDosyaDegil) || ic != nil {
			t.Errorf("Oku(%q) beklenen (nil, ErrDuzDosyaDegil), gelen (%v, %v)", b.ad, ic, err)
		}

		bilgi, err := k.Yaz(b.ad, strings.NewReader("yeni-icerik-"+b.ad))
		if err != nil {
			t.Fatalf("Yaz(%q) başarısız: %v", b.ad, err)
		}
		if bilgi.Ad != b.sonrakiAd {
			t.Errorf("Yaz(%q) beklenen ad %q, gelen %q", b.ad, b.sonrakiAd, bilgi.Ad)
		}

		// Bağ hâlâ aynı hedefi gösteren sembolik bağ olmalı
		bagYolu := filepath.Join(kok, b.ad)
		fi, err := os.Lstat(bagYolu)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%q hâlâ sembolik bağ olmalıydı: err=%v mode=%v", b.ad, err, fi)
		}
		if okunanHedef, err := os.Readlink(bagYolu); err != nil || okunanHedef != b.hedef {
			t.Errorf("%q bağ hedefi değişti: %q != %q (err=%v)", b.ad, okunanHedef, b.hedef, err)
		}
		if b.hedefDosya != "" {
			if got := string(dosyaOkuHam(t, b.hedefDosya)); got != b.hedefVeri {
				t.Errorf("%q hedef dosyası değişti: %q", b.ad, got)
			}
		}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, bilgi.Ad))); got != "yeni-icerik-"+b.ad {
			t.Errorf("%q içeriği yanlış: %q", bilgi.Ad, got)
		}
	}
}

func TestOkuOzelDosyalarVeSoket(t *testing.T) {
	// t.Chdir kullanıldığı için paralel çalıştırılmaz.
	k, kok := testKlasorAc(t)

	if err := os.Mkdir(filepath.Join(kok, "alt"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(kok, "boru"), 0o600); err != nil {
		t.Fatal(err)
	}

	// macOS'ta Unix soket yolu 104 baytla sınırlı olduğundan kısa göreli adla oluşturulur.
	t.Chdir(kok)
	dinleyici, err := net.Listen("unix", "soket.sock")
	if err != nil {
		t.Fatalf("unix soket oluşturulamadı: %v", err)
	}
	t.Cleanup(func() { _ = dinleyici.Close() })

	for _, ad := range []string{"alt", "boru", "soket.sock"} {
		ic, _, err := k.Oku(ad)
		if !errors.Is(err, ErrDuzDosyaDegil) || ic != nil {
			t.Errorf("Oku(%q) beklenen (nil, ErrDuzDosyaDegil), gelen (%v, %v)", ad, ic, err)
		}
	}

	liste, err := k.Listele()
	if err != nil {
		t.Fatalf("Listele başarısız: %v", err)
	}
	if len(liste) != 0 {
		t.Fatalf("özel dosyalar listede görünmemeliydi: %+v", liste)
	}
}

func TestOkuYaris(t *testing.T) {
	t.Parallel()

	t.Run("kancada kök içi bağla değiştirme", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		dosyaYazHam(t, filepath.Join(kok, "hedef.txt"), "ilk")
		dosyaYazHam(t, filepath.Join(kok, "baska.txt"), "gizli-baska")

		k.acmadanOnce = func() {
			_ = os.Remove(filepath.Join(kok, "hedef.txt"))
			_ = os.Symlink("baska.txt", filepath.Join(kok, "hedef.txt"))
		}

		if ic, _, err := k.Oku("hedef.txt"); !errors.Is(err, ErrDuzDosyaDegil) || ic != nil {
			t.Fatalf("beklenen (nil, ErrDuzDosyaDegil), gelen (%v, %v)", ic, err)
		}
	})

	t.Run("kancada başka düz dosyayla değiştirme", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		dosyaYazHam(t, filepath.Join(kok, "hedef.txt"), "ilk")
		dosyaYazHam(t, filepath.Join(kok, "yeni.txt"), "ikinci")

		k.acmadanOnce = func() {
			_ = os.Rename(filepath.Join(kok, "yeni.txt"), filepath.Join(kok, "hedef.txt"))
		}

		if ic, _, err := k.Oku("hedef.txt"); !errors.Is(err, ErrDuzDosyaDegil) || ic != nil {
			t.Fatalf("beklenen (nil, ErrDuzDosyaDegil), gelen (%v, %v)", ic, err)
		}
	})

	t.Run("kancada boruyla değiştirme asılı kalmaz", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		dosyaYazHam(t, filepath.Join(kok, "hedef.txt"), "ilk")

		k.acmadanOnce = func() {
			_ = os.Remove(filepath.Join(kok, "hedef.txt"))
			_ = syscall.Mkfifo(filepath.Join(kok, "hedef.txt"), 0o600)
		}

		if ic, _, err := k.Oku("hedef.txt"); !errors.Is(err, ErrDuzDosyaDegil) || ic != nil {
			t.Fatalf("beklenen (nil, ErrDuzDosyaDegil), gelen (%v, %v)", ic, err)
		}
	})

	t.Run("kancada kök bağla değiştirilse de açık os.Root dışarı taşmaz", func(t *testing.T) {
		temel := t.TempDir()
		kok := filepath.Join(temel, "Yaver")
		tasindi := filepath.Join(temel, "Yaver-tasindi")
		dis := filepath.Join(temel, "dis")
		if err := os.Mkdir(dis, 0o700); err != nil {
			t.Fatal(err)
		}
		dosyaYazHam(t, filepath.Join(dis, "hedef.txt"), "dis-veri")

		k, err := Ac(kok)
		if err != nil {
			t.Fatal(err)
		}
		dosyaYazHam(t, filepath.Join(kok, "hedef.txt"), "ic-veri")

		k.acmadanOnce = func() {
			_ = os.Rename(kok, tasindi)
			_ = os.Symlink(dis, kok)
		}

		ic, _, err := k.Oku("hedef.txt")
		if err != nil {
			t.Fatalf("açık os.Root üzerinden orijinal dosya okunmalıydı: %v", err)
		}
		veri, err := io.ReadAll(ic)
		_ = ic.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(veri) != "ic-veri" {
			t.Fatalf("beklenen %q, gelen %q", "ic-veri", veri)
		}
	})
}

func TestOkuSabitBagSeekVeServeContent(t *testing.T) {
	t.Parallel()

	k, kok := testKlasorAc(t)
	icerikVerisi := "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	dosyaYazHam(t, filepath.Join(kok, "ornek.txt"), icerikVerisi)
	if err := os.Link(filepath.Join(kok, "ornek.txt"), filepath.Join(kok, "sabit-bag.txt")); err != nil {
		t.Fatal(err)
	}

	// Sabit bağ okunabilmeli
	icBag, bilgiBag, err := k.Oku("sabit-bag.txt")
	if err != nil {
		t.Fatalf("sabit bağ okunamadı: %v", err)
	}
	okunanBag, err := io.ReadAll(icBag)
	_ = icBag.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(okunanBag) != icerikVerisi || bilgiBag.Boyut != int64(len(icerikVerisi)) {
		t.Fatalf("sabit bağ içeriği/boyutu yanlış: %q, %+v", okunanBag, bilgiBag)
	}

	// Seek ile aralık okuma
	ic, bilgi, err := k.Oku("ornek.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer ic.Close()

	if _, err := ic.Seek(10, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	dilim := make([]byte, 10)
	if _, err := io.ReadFull(ic, dilim); err != nil {
		t.Fatal(err)
	}
	if string(dilim) != "abcdefghij" {
		t.Fatalf("Seek dilimi yanlış: %q", dilim)
	}

	// http.ServeContent ile Range: bytes=10-29 -> 206 ve doğru dilim
	if _, err := ic.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	istek := httptest.NewRequest(http.MethodGet, "/ornek.txt", nil)
	istek.Header.Set("Range", "bytes=10-29")
	kayitci := httptest.NewRecorder()
	http.ServeContent(kayitci, istek, bilgi.Ad, bilgi.Degisim, ic)

	yanit := kayitci.Result()
	defer yanit.Body.Close()
	if yanit.StatusCode != http.StatusPartialContent {
		t.Fatalf("beklenen 206, gelen %d", yanit.StatusCode)
	}
	govde, err := io.ReadAll(yanit.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(govde, []byte(icerikVerisi[10:30])) {
		t.Fatalf("Range gövdesi yanlış: beklenen %q, gelen %q", icerikVerisi[10:30], govde)
	}
}
