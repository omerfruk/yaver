package servis

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/synctest"
)

func ornekPNG(t *testing.T, en, boy int, renk color.Gray) []byte {
	t.Helper()
	resim := image.NewGray(image.Rect(0, 0, en, boy))
	resim.SetGray(0, 0, renk)
	var tampon bytes.Buffer
	if err := png.Encode(&tampon, resim); err != nil {
		t.Fatal(err)
	}
	return tampon.Bytes()
}

func TestCihazGorseliBellektedir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		if resim, imza := d.srv.CihazGorseli(); resim != nil || imza != "" {
			t.Fatal("uygulama yollamadan görsel yoktur")
		}
		isle := d.srv.Isleyiciler().CihazGorseli

		ilk := ornekPNG(t, 30, 20, color.Gray{Y: 10})
		if err := isle(ilk); err != nil {
			t.Fatal(err)
		}
		resim, imza := d.srv.CihazGorseli()
		if !bytes.Equal(resim, ilk) || len(imza) != 2*gorselImzaBayti {
			t.Fatalf("görsel saklanmalıydı: %d bayt, imza %q", len(resim), imza)
		}

		// Bozuk resim öncekini götürmez.
		buyuk := append(ornekPNG(t, 3, 2, color.Gray{}), make([]byte, azamiGorselBayti)...)
		for ad, bozuk := range map[string][]byte{
			"png değil": []byte("<svg onload=alert(1)>"), "çok büyük": buyuk, "çok geniş": ornekPNG(t, azamiGorselEni+1, 1, color.Gray{}),
		} {
			if err := isle(bozuk); err != nil {
				t.Fatalf("%s: %v", ad, err)
			}
			if _, simdiki := d.srv.CihazGorseli(); simdiki != imza {
				t.Errorf("%s: imza değişmemeliydi", ad)
			}
		}

		// Yeni resmin imzası da yenidir; telefon indirmesi gerektiğini ondan anlar.
		if err := isle(ornekPNG(t, 30, 20, color.Gray{Y: 200})); err != nil {
			t.Fatal(err)
		}
		if _, yeni := d.srv.CihazGorseli(); yeni == imza {
			t.Fatal("imza değişmeliydi")
		}
	})
}
