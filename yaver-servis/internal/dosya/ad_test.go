package dosya

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAdGecerliTablo(t *testing.T) {
	t.Parallel()

	ornekler := []struct {
		tanim   string
		ad      string
		gecerli bool
	}{
		// Geçersiz temel ve yol ayırıcı durumları
		{"boş", "", false},
		{"tek nokta", ".", false},
		{"iki nokta", "..", false},
		{"üst klasör kaçışı", "../x", false},
		{"eğik çizgi ortada", "a/b", false},
		{"eğik çizgi başta", "/a", false},
		{"ters eğik çizgi", `a\b`, false},
		{"gizli dosya", ".gizli", false},

		// Tek karakter fark çiftleri (geçerli baz: "dosya_a.txt")
		{"tek karakter baz geçerli", "dosya_a.txt", true},
		{"tek karakter eğik çizgi", "dosya/a.txt", false},
		{"tek karakter ters eğik çizgi", `dosya\a.txt`, false},
		{"tek karakter NUL", "dosya\x00a.txt", false},
		{"tek karakter satır sonu LF", "dosya\na.txt", false},
		{"tek karakter CR", "dosya\ra.txt", false},
		{"tek karakter DEL 0x7f", "dosya\x7fa.txt", false},
		{"tek karakter NEL U+0085", "dosya\u0085a.txt", false},
		{"tek karakter RLO U+202E", "dosya\u202ea.txt", false},
		{"tek karakter LRI U+2066", "dosya\u2066a.txt", false},
		{"tek karakter ZWSP U+200B", "dosya\u200ba.txt", false},
		{"tek karakter BOM U+FEFF", "dosya\ufeffa.txt", false},
		{"tek karakter Zl U+2028", "dosya\u2028a.txt", false},
		{"tek karakter Zp U+2029", "dosya\u2029a.txt", false},
		{"tek karakter geçersiz UTF-8", "dosya\xffa.txt", false},
		{"tek karakter ortada U+202F geçerli", "dosya\u202fa.txt", true},

		// Baş / son karakter tek fark çiftleri
		{"başta harf geçerli", "ad", true},
		{"başta nokta geçersiz", ".d", false},
		{"başta boşluk geçerli", " ad", true},
		{"sonda nokta geçersiz", "a.", false},
		{"sonda boşluk geçersiz", "a ", false},
		{"sonda U+00A0 geçersiz", "a\u00a0", false},
		{"sonda U+202F geçersiz", "a\u202f", false},
		{"yalnız boşluk geçersiz", " ", false},

		// Bayt uzunluğu sınır çiftleri
		{"255 bayt ASCII geçerli", strings.Repeat("a", 255), true},
		{"256 bayt ASCII geçersiz", strings.Repeat("a", 256), false},
		{"127 ş = 254 bayt geçerli", strings.Repeat("ş", 127), true},
		{"128 ş = 256 bayt geçersiz", strings.Repeat("ş", 128), false},

		// Geçerli karmaşık adlar
		{"Türkçe karakterler", "çğıöşüÇĞİÖŞÜ.txt", true},
		{"emoji", "tatil 🎉.jpg", true},
		{"boşluklu", "toplantı notları 2026.pdf", true},
		{"parantezli", "rapor (2).pdf", true},
		{"iki nokta üst üste", "saat 14:30.txt", true},
		{"macOS ekran görüntüsü U+202F", "Ekran Resmi 2026-04-01 12.00.00\u202fÖS.png", true},
		{"ortada çift nokta", "a..b", true},
	}

	for _, o := range ornekler {
		if got := AdGecerli(o.ad); got != o.gecerli {
			t.Errorf("%s (%q): beklenen %v, gelen %v", o.tanim, o.ad, o.gecerli, got)
		}
	}
}

func TestCakismaAdi(t *testing.T) {
	t.Parallel()

	ornekler := []struct {
		ad       string
		sira     int
		beklenen string
	}{
		{"not.txt", 2, "not (2).txt"},
		{"not.txt", 3, "not (3).txt"},
		{"README", 2, "README (2)"},
		{"rapor.v1.pdf", 2, "rapor.v1 (2).pdf"},
		{"arsiv.tar.gz", 2, "arsiv (2).tar.gz"},
		{"arsiv.TAR.BZ2", 2, "arsiv (2).TAR.BZ2"},
		{"tar.gz", 2, "tar (2).gz"},
		{"Dr. Ahmet notları", 2, "Dr. Ahmet notları (2)"},
		{"uzun." + strings.Repeat("x", 32), 2, "uzun." + strings.Repeat("x", 32) + " (2)"},
		{"tam." + strings.Repeat("x", 31), 2, "tam (2)." + strings.Repeat("x", 31)},
		{strings.Repeat("a", 251) + ".txt", 2, strings.Repeat("a", 247) + " (2).txt"},
		// 125*'ş' (250) + "a.txt" (5) = 255 bayt; 247. bayt 'ş' rününün ortasına düşer -> 123*'ş' (246)
		{strings.Repeat("ş", 125) + "a.txt", 2, strings.Repeat("ş", 123) + " (2).txt"},
	}

	for _, o := range ornekler {
		got := cakismaAdi(o.ad, o.sira)
		if got != o.beklenen {
			t.Errorf("cakismaAdi(%q, %d) = %q, beklenen %q", o.ad, o.sira, got, o.beklenen)
		}
		if len(got) > 255 {
			t.Errorf("cakismaAdi(%q, %d) 255 baytı aştı: %d", o.ad, o.sira, len(got))
		}
		if !utf8.ValidString(got) {
			t.Errorf("cakismaAdi(%q, %d) geçersiz UTF-8 üretti", o.ad, o.sira)
		}
		if !AdGecerli(got) {
			t.Errorf("cakismaAdi(%q, %d) geçersiz ad üretti: %q", o.ad, o.sira, got)
		}
	}
}
