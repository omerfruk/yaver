package dosya

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	azamiAdBayti     = 255
	azamiUzantiBayti = 32
)

// AdGecerli, verilen dizenin paylaşım klasöründe güvenle kullanılabilecek tek
// bir dosya adı bileşeni olup olmadığını bildirir.
func AdGecerli(ad string) bool {
	if ad == "" || len(ad) > azamiAdBayti {
		return false
	}
	if ad[0] == '.' {
		return false
	}
	if !utf8.ValidString(ad) {
		return false
	}

	var sonRun rune
	for _, r := range ad {
		if r == '/' || r == '\\' {
			return false
		}
		if unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
		sonRun = r
	}

	if sonRun == '.' || unicode.IsSpace(sonRun) {
		return false
	}
	return true
}

// cakismaAdi, aynı adda bir dosya zaten varken sira >= 2 için "ad (sira).uzanti"
// biçiminde yeni bir geçerli dosya adı üretir.
func cakismaAdi(ad string, sira int) string {
	govde, uzanti := uzantiAyir(ad)
	ek := fmt.Sprintf(" (%d)", sira)
	azamiGovde := azamiAdBayti - len(ek) - len(uzanti)
	if len(govde) > azamiGovde {
		govde = runSinirindanKisalt(govde, azamiGovde)
	}
	return govde + ek + uzanti
}

func uzantiAyir(ad string) (govde, uzanti string) {
	uzanti = filepath.Ext(ad)
	if uzanti != "" && (len(uzanti) > azamiUzantiBayti || strings.IndexFunc(uzanti, unicode.IsSpace) >= 0) {
		uzanti = ""
	}
	govde = ad[:len(ad)-len(uzanti)]

	if uzanti != "" && len(govde) > len(".tar") && strings.EqualFold(govde[len(govde)-len(".tar"):], ".tar") {
		tarEki := govde[len(govde)-len(".tar"):]
		govde = govde[:len(govde)-len(".tar")]
		uzanti = tarEki + uzanti
	}
	return govde, uzanti
}

func runSinirindanKisalt(s string, azamiBayt int) string {
	if len(s) <= azamiBayt {
		return s
	}
	if azamiBayt <= 0 {
		return ""
	}
	son := 0
	for i := range s {
		if i > azamiBayt {
			break
		}
		son = i
	}
	return s[:son]
}

func geciciAdMi(ad string) bool {
	if len(ad) != len(geciciOnEk)+geciciHexUzunlugu {
		return false
	}
	if !strings.HasPrefix(ad, geciciOnEk) {
		return false
	}
	for i := len(geciciOnEk); i < len(ad); i++ {
		c := ad[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}
