package ajan

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSirala(t *testing.T) {
	an := time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)
	sirala := func(calisan1, calisan2, acik1, acik2 time.Duration) string {
		ajanlar := []Ajan{
			{ID: "bitti-eski", Durum: DurumBitti, Zaman: an},
			{ID: "bitti-yeni", Durum: DurumBitti, Zaman: an.Add(time.Hour)},
			{ID: "acik-2", Durum: DurumAcik, Zaman: an.Add(acik2)},
			{ID: "acik-1", Durum: DurumAcik, Zaman: an.Add(acik1)},
			{ID: "calisan-1", Durum: DurumCalisiyor, Zaman: an.Add(calisan1)},
			{ID: "calisan-2", Durum: DurumCalisiyor, Zaman: an.Add(calisan2)},
			{ID: "bekliyor-eski", Durum: DurumBekliyor},
			{ID: "bekliyor-yeni", Durum: DurumBekliyor, Zaman: an},
		}
		Sirala(ajanlar)
		return kimlikler(ajanlar)
	}
	beklenen := "bekliyor-yeni bekliyor-eski calisan-1 calisan-2 acik-1 acik-2 bitti-yeni bitti-eski"
	if s := sirala(0, time.Minute, 0, time.Minute); s != beklenen {
		t.Fatalf("beklenmeyen sıra: %s", s)
	}
	if s := sirala(time.Minute, 0, time.Minute, 0); s != beklenen {
		t.Fatalf("çalışan ve terminaldeki ajan, son hareketi değişince yer değiştirmemeliydi: %s", s)
	}
}

func TestSuz(t *testing.T) {
	saglam := Ajan{ID: "orca-a:b", Kaynak: KaynakOrca, Durum: DurumBitti, Baslik: "Başlık"}
	degistir := func(is func(*Ajan)) Ajan {
		a := saglam
		is(&a)
		return a
	}
	suzulen := Suz([]Ajan{
		saglam,
		saglam, // aynı kimlik
		degistir(func(a *Ajan) { a.ID = "" }),
		degistir(func(a *Ajan) { a.ID = "a/b" }),
		degistir(func(a *Ajan) { a.ID = strings.Repeat("a", 201) }),
		degistir(func(a *Ajan) { a.ID, a.Durum = "d", "bilinmiyor" }),
		degistir(func(a *Ajan) { a.ID, a.Kaynak = "k", "baska" }),
		degistir(func(a *Ajan) { a.ID, a.Kaynak = "oturumsuz", KaynakTerminal }),
		degistir(func(a *Ajan) { a.ID, a.Oturum = "oturumlu", "x" }),
		degistir(func(a *Ajan) {
			a.ID, a.Baslik, a.Mesaj = "metin", " iki\nsatır\x1b[31m\t ", "bir\niki"+strings.Repeat("ş", 2000)
		}),
		degistir(func(a *Ajan) { a.ID, a.Baslik, a.Proje = "adsiz", " ", "yaver" }),
	})
	if s := kimlikler(suzulen); s != "orca-a:b metin adsiz" {
		t.Fatalf("beklenmeyen satırlar: %s", s)
	}
	if m := suzulen[1]; m.Baslik != "iki satır [31m" || !strings.HasPrefix(m.Mesaj, "bir\niki") || utf8.RuneCountInString(m.Mesaj) != azamiMesaj || !strings.HasSuffix(m.Mesaj, "…") {
		t.Fatalf("metin temizlenip kısalmalıydı: %q %d", m.Baslik, utf8.RuneCountInString(m.Mesaj))
	}
	if suzulen[2].Baslik != "yaver" {
		t.Fatalf("başlıksız ajan projesiyle anılmalıydı: %q", suzulen[2].Baslik)
	}
	if bos := Suz(nil); bos == nil || len(bos) != 0 {
		t.Fatal("boş liste nil olmamalıydı")
	}

	kalabalik := make([]Ajan, 0, 300)
	for i := range 300 {
		kalabalik = append(kalabalik, degistir(func(a *Ajan) { a.ID = strings.Repeat("a", i/26+1) + string(rune('a'+i%26)) }))
	}
	if n := len(Suz(kalabalik)); n != AzamiAjan {
		t.Fatalf("liste %d satırda kesilmeliydi, alınan %d", AzamiAjan, n)
	}
}

func kimlikler(ajanlar []Ajan) string {
	var s []string
	for _, a := range ajanlar {
		s = append(s, a.ID)
	}
	return strings.Join(s, " ")
}
