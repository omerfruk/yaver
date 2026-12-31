// Package ajan, bu Mac'te çalışan kod ajanlarını (Claude Code, Codex…) listeler ve
// istenirse Orca'da gösterir. Yaver ajanı yönetmez: ne yaptığını gösterir, oraya götürür.
package ajan

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Kaynak, ajanın nerede açık olduğudur; dokununca nereye gidileceğini belirler.
type Kaynak string

const (
	KaynakOrca Kaynak = "orca"
	// KaynakTerminal: ajan bir tmux oturumunda çalışıyor, Yaver'in terminali onu açar.
	KaynakTerminal Kaynak = "terminal"
	// KaynakPencere: ajan bir terminal uygulamasının sekmesinde (iTerm) çalışıyor; sekme öne getirilir.
	KaynakPencere Kaynak = "pencere"
)

// Durum, ajanın ne yaptığıdır.
type Durum string

const (
	DurumBekliyor  Durum = "bekliyor"
	DurumCalisiyor Durum = "calisiyor"
	// DurumAcik: çalıştığı biliniyor ama ne yaptığı bilinmiyor. tmux'taki ajan durumunu bildirmez.
	DurumAcik  Durum = "acik"
	DurumBitti Durum = "bitti"
)

var durumSirasi = map[Durum]int{DurumBekliyor: 0, DurumCalisiyor: 1, DurumAcik: 2, DurumBitti: 3}

func DurumTanindi(d Durum) bool {
	_, varMi := durumSirasi[d]
	return varMi
}

const (
	azamiKimlik = 200
	azamiAd     = 100
	azamiBaslik = 200
	azamiMesaj  = 1000
	// AzamiAjan, bir Mac'in listesinin üst sınırıdır.
	AzamiAjan = 100
)

// Ajan, listedeki bir satırdır.
type Ajan struct {
	ID     string `json:"id"`
	Kaynak Kaynak `json:"kaynak"`
	// Ajan, programın adıdır: "claude", "codex"…
	Ajan   string `json:"ajan"`
	Durum  Durum  `json:"durum"`
	Baslik string `json:"baslik"`
	Proje  string `json:"proje,omitempty"`
	Dal    string `json:"dal,omitempty"`
	// Mesaj, ajanın son sözüdür; Orca uzun olanı keserek verir.
	Mesaj string    `json:"mesaj,omitempty"`
	Zaman time.Time `json:"zaman,omitzero"`
	// Oturum, KaynakTerminal'de tmux oturumunun adıdır.
	Oturum string `json:"oturum,omitempty"`
	// Pencere doluysa ajanın terminali bu kimlikle başka bir cihazda açılır (bkz. internal/pencere).
	Pencere string `json:"pencere,omitempty"`
	// Tutamac, Orca'nın ajanın terminaline verdiği addır; dışarıya verilmez.
	Tutamac string `json:"-"`
}

// Sirala, seni bekleyeni başa alır; bekleyenlerde ve bitenlerde en yeni öndedir. Çalışanın ve
// terminaldekinin zamanı durmadan değişir (terminaline bakmak bile yeniler): sıraları ona bağlı
// olsaydı satır tam basılırken yer değiştirir, başka bir ajan açılırdı.
func Sirala(ajanlar []Ajan) {
	slices.SortStableFunc(ajanlar, func(a, b Ajan) int {
		sira := cmp.Compare(durumSirasi[a.Durum], durumSirasi[b.Durum])
		if sira == 0 && (a.Durum == DurumBekliyor || a.Durum == DurumBitti) {
			sira = b.Zaman.Compare(a.Zaman)
		}
		return cmp.Or(sira, strings.Compare(a.ID, b.ID))
	})
}

// Suz, başka bir programdan ya da başka bir Mac'ten gelen listeyi gösterilebilir hâle getirir:
// tanınmayan satırları atar, metinleri kısaltır, sayıyı sınırlar. Dönen dilim nil değildir.
func Suz(ajanlar []Ajan) []Ajan {
	suzulen := make([]Ajan, 0, min(len(ajanlar), AzamiAjan))
	gorulen := map[string]bool{}
	for _, a := range ajanlar {
		if len(suzulen) == AzamiAjan {
			break
		}
		if !DurumTanindi(a.Durum) || !KimlikGecerli(a.ID) || gorulen[a.ID] {
			continue
		}
		if (a.Kaynak != KaynakOrca && a.Kaynak != KaynakTerminal && a.Kaynak != KaynakPencere) || (a.Kaynak == KaynakTerminal) != (a.Oturum != "") {
			continue
		}
		gorulen[a.ID] = true
		if !KimlikGecerli(a.Pencere) || !strings.HasPrefix(a.Pencere, "pencere-") {
			a.Pencere = ""
		}
		a.Ajan = TekSatir(a.Ajan, azamiAd)
		a.Baslik = TekSatir(a.Baslik, azamiBaslik)
		a.Proje = TekSatir(a.Proje, azamiAd)
		a.Dal = TekSatir(a.Dal, azamiAd)
		a.Mesaj = kisalt(strings.TrimSpace(denetimsiz(a.Mesaj)), azamiMesaj)
		if a.Baslik == "" {
			a.Baslik = cmp.Or(a.Proje, a.Ajan, "Ajan")
		}
		suzulen = append(suzulen, a)
	}
	return suzulen
}

// KimlikGecerli, kimliğin adres satırına ve kayda konabilecek bir metin olduğunu söyler.
func KimlikGecerli(id string) bool {
	if id == "" || len(id) > azamiKimlik {
		return false
	}
	return !strings.ContainsFunc(id, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-_:.", r)
	})
}

// TekSatir, metni denetim karakterlerinden arındırır, tek satıra indirir ve kısaltır.
func TekSatir(s string, azami int) string {
	return kisalt(strings.Join(strings.Fields(denetimsiz(s)), " "), azami)
}

// denetimsiz, satır sonu dışındaki denetim karakterlerini boşluğa çevirir.
func denetimsiz(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < 0x20 || (r >= 0x7F && r < 0xA0)) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

func kisalt(s string, azami int) string {
	if utf8.RuneCountInString(s) <= azami {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:azami-1])) + "…"
}
