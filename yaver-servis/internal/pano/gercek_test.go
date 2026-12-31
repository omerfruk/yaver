//go:build gercek

package pano

import (
	"context"
	"testing"
)

func TestGercekFontPanosuGidisDonus(t *testing.T) {
	p := Yeni(PanoAdi("font"))
	ctx := context.Background()

	ornekler := []string{
		"çğıİöşü 🙂\nikinci satır",
		"  baş boşluk\r\nsekme\tİğ g\u0306 👩‍💻 son \n",
	}

	for i, beklenen := range ornekler {
		if err := p.Yaz(ctx, beklenen); err != nil {
			t.Fatalf("örnek %d yazılamadı (uzunluk %d): %v", i, len(beklenen), err)
		}
		okunan, err := p.Oku(ctx)
		if err != nil {
			t.Fatalf("örnek %d okunamadı (beklenen uzunluk %d): %v", i, len(beklenen), err)
		}
		if okunan != beklenen {
			t.Fatalf("örnek %d uyuşmadı: beklenen uzunluk %d, okunan uzunluk %d", i, len(beklenen), len(okunan))
		}
	}
}
