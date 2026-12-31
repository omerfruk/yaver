package ekran

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"testing"

	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
)

type ardVektoru struct {
	Ad, Uretec, Asal, SunucuOzel, SunucuAcik, Rastgele, Kullanici, Parola, Beklenen string
}

func hexten(t *testing.T, s string) []byte {
	t.Helper()
	veri, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return veri
}

// Beklenen baytları noVNC'nin istemci kodu üretti (web-testleri/ard.test.mjs aynı dosyayı
// onunla yeniden üretip karşılaştırır). noVNC bu girişi gerçek macOS'a karşı yapabiliyor;
// aynı girdiyle aynı baytları yollayan servis de yapar.
func TestArdYanitiBilinenBaytlariUretir(t *testing.T) {
	t.Parallel()
	ham, err := os.ReadFile("testdata/ard-vektor.json")
	if err != nil {
		t.Fatal(err)
	}
	var vektorler []ardVektoru
	if err := json.Unmarshal(ham, &vektorler); err != nil || len(vektorler) < 5 {
		t.Fatalf("vektörler okunamadı: %v", err)
	}
	for _, v := range vektorler {
		t.Run(v.Ad, func(t *testing.T) {
			rastgele := bytes.NewReader(hexten(t, v.Rastgele))
			yanit, err := ardYaniti(rastgele, hexten(t, v.Uretec), hexten(t, v.Asal), hexten(t, v.SunucuAcik),
				girisBilgisi{kullanici: v.Kullanici, parola: []byte(v.Parola)})
			if err != nil {
				t.Fatal(err)
			}
			if hex.EncodeToString(yanit) != v.Beklenen {
				t.Fatalf("yollanan baytlar bilinen yanıtla aynı olmalıydı, fark %d. baytta", ilkFark(yanit, hexten(t, v.Beklenen)))
			}
			if rastgele.Len() != 0 {
				t.Fatalf("rastgele baytların hepsi kullanılmalıydı, kalan %d", rastgele.Len())
			}
			// Sunucu kendi özel anahtarıyla açınca hesabı görür; alan 63 baytta kesilir.
			acilan := sahterfb.Coz(yanit[:2*ardAlan], yanit[2*ardAlan:], hexten(t, v.SunucuOzel))
			beklenen := sahterfb.Giris{Kullanici: ilk63(v.Kullanici), Parola: ilk63(v.Parola)}
			if acilan != beklenen {
				t.Fatalf("sunucu %q görmeliydi: %q", beklenen, acilan)
			}
		})
	}
}

func ilk63(s string) string { return s[:min(len(s), ardAlan-1)] }

// Ortak sırrı herkesin bildiği bir değere indiren ya da üs almayı pahalılaştıran sayılarla
// parola şifrelenip yola çıkmaz.
func TestArdKabulEdilmeyenSayilar(t *testing.T) {
	t.Parallel()
	p := new(big.Int).SetBytes(sahterfb.Asal)
	bayt := func(n *big.Int) []byte { return n.FillBytes(make([]byte, len(sahterfb.Asal))) }
	gecerli := bayt(big.NewInt(12345))
	cift := bayt(new(big.Int).Sub(p, big.NewInt(1)))
	ornekler := map[string][3][]byte{
		"açık anahtar 0":   {sahterfb.Uretec, sahterfb.Asal, bayt(big.NewInt(0))},
		"açık anahtar 1":   {sahterfb.Uretec, sahterfb.Asal, bayt(big.NewInt(1))},
		"açık anahtar p-1": {sahterfb.Uretec, sahterfb.Asal, cift},
		"açık anahtar p":   {sahterfb.Uretec, sahterfb.Asal, sahterfb.Asal},
		"üreteç 1":         {{0, 1}, sahterfb.Asal, gecerli},
		"üreteç 0":         {{0, 0}, sahterfb.Asal, gecerli},
		"çift modül":       {sahterfb.Uretec, cift, gecerli},
		"küçük modül":      {sahterfb.Uretec, {0, 0, 0, 23}, {0, 0, 0, 5}},
	}
	for ad, o := range ornekler {
		yanit, err := ardYaniti(bytes.NewReader(make([]byte, 1024)), o[0], o[1], o[2], girisBilgisi{kullanici: "a", parola: []byte("b")})
		if err == nil || yanit != nil {
			t.Errorf("%s kabul edilmemeliydi", ad)
		}
	}
}
