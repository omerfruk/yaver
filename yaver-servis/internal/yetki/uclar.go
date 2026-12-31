package yetki

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	azamiParamBayt = 255
	azamiBelirtec  = 512
)

type yolKaydi struct {
	yol               string
	onEk              string // yalnızca parametreli yollarda dolu (ör. "/api/dosyalar/")
	yontemler         map[string]Uc
	onIstekYontemleri string
}

func uclariKur(uclar []Uc) (map[string]*yolKaydi, map[string]*yolKaydi) {
	sabitYollar := make(map[string]*yolKaydi)
	paramYollar := make(map[string]*yolKaydi)

	for _, u := range uclar {
		if !yontemGecerli(u.Yontem) {
			panic(fmt.Sprintf("yetki: geçersiz yöntem: %q", u.Yontem))
		}
		if !sinifGecerli(u.Sinif) {
			panic(fmt.Sprintf("yetki: geçersiz sınıf: %d", u.Sinif))
		}
		if u.Sinif == SinifBiletli || u.Sinif == SinifIndirme {
			// İndirme Origin'siz ve anahtarsız geçer; durum değiştiren bir yöntemle
			// yazılırsa o yöntem de aynı gevşeklikle açılırdı.
			if u.Yontem != http.MethodGet || u.BiletTuru == "" {
				panic(fmt.Sprintf("yetki: biletli uç yalnızca GET olabilir ve BiletTuru dolu olmalıdır: %s %s", u.Yontem, u.Yol))
			}
		} else if u.BiletTuru != "" {
			panic(fmt.Sprintf("yetki: BiletTuru yalnızca biletli uçlarda verilebilir: %s %s", u.Yontem, u.Yol))
		}

		onEk, parametreli, gecerli := yolCozumle(u.Yol)
		if !gecerli {
			panic(fmt.Sprintf("yetki: geçersiz yol: %q", u.Yol))
		}
		if u.Sinif == SinifIndirme && !parametreli {
			panic(fmt.Sprintf("yetki: indirme ucunun bileti yoldaki ada bağlanır, yol parametreli olmalıdır: %s", u.Yol))
		}

		var hedefHarita map[string]*yolKaydi
		var anahtar string
		if parametreli {
			hedefHarita = paramYollar
			anahtar = onEk
		} else {
			hedefHarita = sabitYollar
			anahtar = u.Yol
		}

		kayit, varMi := hedefHarita[anahtar]
		if !varMi {
			kayit = &yolKaydi{
				yol:       u.Yol,
				onEk:      onEk,
				yontemler: make(map[string]Uc),
			}
			hedefHarita[anahtar] = kayit
		} else if kayit.yol != u.Yol {
			panic(fmt.Sprintf("yetki: çakışan parametreli yol kalıbı: %q ve %q", kayit.yol, u.Yol))
		}

		if _, cift := kayit.yontemler[u.Yontem]; cift {
			panic(fmt.Sprintf("yetki: yinelenen uç: %s %s", u.Yontem, u.Yol))
		}
		kayit.yontemler[u.Yontem] = u
	}

	onIstekYontemleriniDoldur(sabitYollar)
	onIstekYontemleriniDoldur(paramYollar)

	return sabitYollar, paramYollar
}

func onIstekYontemleriniDoldur(harita map[string]*yolKaydi) {
	for _, kayit := range harita {
		var izinli []string
		for y, u := range kayit.yontemler {
			if u.Sinif == SinifKimlik || u.Sinif == SinifCihaz {
				izinli = append(izinli, y)
			}
		}
		sort.Strings(izinli)
		kayit.onIstekYontemleri = strings.Join(izinli, ", ")
	}
}

func yontemGecerli(y string) bool {
	switch y {
	case http.MethodGet, http.MethodHead, http.MethodPost,
		http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func sinifGecerli(s Sinif) bool {
	switch s {
	case SinifKapali, SinifKimlik, SinifCihaz, SinifBiletli, SinifIndirme:
		return true
	default:
		return false
	}
}

// yolCozumle, derleme zamanındaki yol kalıbını doğrular.
// Parametreli ise sabit öneki ("/api/dosyalar/") ve parametreli=true döner.
func yolCozumle(yol string) (onEk string, parametreli bool, gecerli bool) {
	if !strings.HasPrefix(yol, "/") || path.Clean(yol) != yol {
		return "", false, false
	}
	if yol == "/" {
		return "", false, true
	}

	parcalar := strings.Split(yol[1:], "/")
	son := len(parcalar) - 1
	for i := 0; i < son; i++ {
		if !sabitParcaGecerli(parcalar[i]) {
			return "", false, false
		}
	}

	sonParca := parcalar[son]
	if strings.HasPrefix(sonParca, "{") && strings.HasSuffix(sonParca, "}") {
		// Kök altında doğrudan /{ad} tanımı geniş eşleşmeye yol açmasın diye yasaktır.
		if len(parcalar) < 2 {
			return "", false, false
		}
		paramAdi := sonParca[1 : len(sonParca)-1]
		if !paramAdiGecerli(paramAdi) {
			return "", false, false
		}
		onEk = "/" + strings.Join(parcalar[:son], "/") + "/"
		return onEk, true, true
	}

	if !sabitParcaGecerli(sonParca) {
		return "", false, false
	}
	return "", false, true
}

func sabitParcaGecerli(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') ||
			(b >= '0' && b <= '9') || b == '.' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

func paramAdiGecerli(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') ||
			(b >= '0' && b <= '9') || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

// yolEsle'nin parametre değeri, parametreli yolda son parçanın çözülmüş hâlidir.
func (z *Zincir) yolEsle(u *url.URL, hamYol string) (kayit *yolKaydi, parametre string, tamam bool) {
	// Sabit yollar her zaman parametrelilerden önceliklidir; yöntem tutmasa bile parametreliye düşülmez.
	if kayit, varMi := z.sabitYollar[hamYol]; varMi {
		if u.Path != hamYol {
			return nil, "", false
		}
		return kayit, "", true
	}

	sonBolum := strings.LastIndexByte(hamYol, '/')
	if sonBolum <= 0 {
		return nil, "", false
	}
	onEk := hamYol[:sonBolum+1]
	kayit, varMi := z.paramYollar[onEk]
	if !varMi {
		return nil, "", false
	}

	hamParca := hamYol[sonBolum+1:]
	if len(hamParca) == 0 || len(hamParca) > azamiParamBayt*3 {
		return nil, "", false
	}
	cozulmus, err := url.PathUnescape(hamParca)
	if err != nil || !paramDegeriGecerli(cozulmus) {
		return nil, "", false
	}
	tamYol := onEk + cozulmus
	// Yüzde kodlamasıyla sabit bir yolun etrafından dolaşılamaz.
	if _, sabitVar := z.sabitYollar[tamYol]; sabitVar {
		return nil, "", false
	}
	if u.Path != tamYol {
		return nil, "", false
	}
	return kayit, cozulmus, true
}

func paramDegeriGecerli(s string) bool {
	if len(s) == 0 || len(s) > azamiParamBayt || !utf8.ValidString(s) {
		return false
	}
	if s == "." || s == ".." {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '/' || b == '\\' || b <= 0x1F || b == 0x7F {
			return false
		}
	}
	return true
}

func belirtecGecerli(s string) bool {
	if len(s) == 0 || len(s) > azamiBelirtec {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !((b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') ||
			(b >= '0' && b <= '9') || b == '.' || b == '_' ||
			b == '~' || b == '+' || b == '/' || b == '=' || b == '-') {
			return false
		}
	}
	return true
}

func biletAyikla(hamSorgu string) (string, bool) {
	sorgu, err := url.ParseQuery(hamSorgu)
	if err != nil {
		return "", false
	}
	degerler := sorgu["bilet"]
	if len(degerler) != 1 || !belirtecGecerli(degerler[0]) {
		return "", false
	}
	return degerler[0], true
}
