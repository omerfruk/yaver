package ayar

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestAyarGidisDonusVeBicim(t *testing.T) {
	klasor := filepath.Join(t.TempDir(), "yeni")
	dosya := filepath.Join(klasor, "ayarlar.json")

	if a, err := Oku(dosya); err != nil || a.Erisim {
		t.Fatalf("dosya yokken sıfır ayar bekleniyordu: %+v %v", a, err)
	}

	for _, acik := range []bool{true, false} {
		if err := Yaz(dosya, Ayar{Erisim: acik}); err != nil {
			t.Fatalf("Yaz hata verdi: %v", err)
		}
		if a, err := Oku(dosya); err != nil || a.Erisim != acik {
			t.Fatalf("yazılan ayar okunmalıydı (%v): %+v %v", acik, a, err)
		}
	}

	veri, err := os.ReadFile(dosya)
	if err != nil {
		t.Fatal(err)
	}
	if string(veri) != `{"surum":1,"erisim":false}`+"\n" {
		t.Fatalf("beklenmeyen dosya içeriği: %q", veri)
	}
	izinDogrula(t, dosya, 0o600)
	izinDogrula(t, klasor, 0o700)

	girdiler, err := os.ReadDir(klasor)
	if err != nil || len(girdiler) != 1 {
		t.Fatalf("geçici dosya kalmamalıydı: %v %v", girdiler, err)
	}
}

func izinDogrula(t *testing.T, yol string, beklenen os.FileMode) {
	t.Helper()
	bilgi, err := os.Stat(yol)
	if err != nil {
		t.Fatal(err)
	}
	if izin := bilgi.Mode().Perm(); izin != beklenen {
		t.Fatalf("%s izni %o olmalıydı, alınan %o", filepath.Base(yol), beklenen, izin)
	}
}

func TestBozukAyarErisimiAcmaz(t *testing.T) {
	ornekler := map[string]string{
		"bos":           "",
		"yarim":         `{"surum":1,"erisim":tr`,
		"surumsuz":      `{"erisim":true}`,
		"yeni surum":    `{"surum":2,"erisim":true}`,
		"dizi":          `[true]`,
		"fazla veri":    `{"surum":1,"erisim":true}{}`,
		"siniri asan":   `{"surum":1,"erisim":true,"x":"` + strings.Repeat("a", azamiDosyaBayti) + `"}`,
		"yanlis turler": `{"surum":1,"erisim":"evet"}`,
	}
	for ad, icerik := range ornekler {
		t.Run(ad, func(t *testing.T) {
			dosya := filepath.Join(t.TempDir(), "ayarlar.json")
			if err := os.WriteFile(dosya, []byte(icerik), 0o600); err != nil {
				t.Fatal(err)
			}
			a, err := Oku(dosya)
			if err == nil || a.Erisim {
				t.Fatalf("hata ve kapalı erişim bekleniyordu: %+v %v", a, err)
			}
			if kalan, _ := os.ReadFile(dosya); string(kalan) != icerik {
				t.Fatalf("okuma dosyayı değiştirmemeliydi")
			}
		})
	}
}

func TestAyarOkumaBorudaTakilmaz(t *testing.T) {
	dosya := filepath.Join(t.TempDir(), "ayarlar.json")
	if err := syscall.Mkfifo(dosya, 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := Oku(dosya); err == nil || a.Erisim {
		t.Fatalf("boru okunurken hata bekleniyordu: %+v %v", a, err)
	}
}

func TestBasarisizYazimEskiAyariKorur(t *testing.T) {
	klasor := t.TempDir()
	dosya := filepath.Join(klasor, "ayarlar.json")
	if err := Yaz(dosya, Ayar{Erisim: true}); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(klasor, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(klasor, 0o700) })

	if err := Yaz(dosya, Ayar{}); err == nil {
		t.Fatal("yazılamayan klasörde hata bekleniyordu")
	}
	if a, err := Oku(dosya); err != nil || !a.Erisim {
		t.Fatalf("eski ayar korunmalıydı: %+v %v", a, err)
	}
}
