package yetki

import (
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

type anlikKimlik struct {
	sahip      string
	sahipTamam bool
	dnsAdi     string
	sonek      string
}

func (z *Zincir) anlikKimlikOku() anlikKimlik {
	sahip, sahipTamam := z.kimlik.Sahip()
	dnsAdi := alanAdiDuzelt(z.kimlik.DNSAdi())
	sonek := alanAdiDuzelt(z.kimlik.Sonek())

	// Sonek, makinenin kendi DNS adının ilk etiketten sonraki kısmıyla birebir uyuşmalıdır;
	// yoksa fazla geniş bir sonek yabancı tailnet'lere kapı açabilir.
	if dnsAdi == "" || sonek == "" {
		sonek = ""
	} else if _, kalan, varMi := strings.Cut(dnsAdi, "."); !varMi || kalan != sonek {
		sonek = ""
	}

	return anlikKimlik{
		sahip:      sahip,
		sahipTamam: sahipTamam,
		dnsAdi:     dnsAdi,
		sonek:      sonek,
	}
}

// asciiKucuk yalnızca ASCII A-Z harflerini küçültür.
// Unicode EqualFold/ToLower kullanılmaz; İ (U+0130), K (U+212A) ve ſ gibi karakterler
// farklı bir hesabı sahibin kimliğiyle eşleştirebilir.
func asciiKucuk(s string) string {
	baytlar := []byte(s)
	for i, b := range baytlar {
		if b >= 'A' && b <= 'Z' {
			baytlar[i] = b + ('a' - 'A')
		}
	}
	return string(baytlar)
}

// kapiEki, kapının Host ve Origin'deki yazılışıdır; tarayıcılar 443'ü yazmaz.
func kapiEki(kapi int) string {
	if kapi == 443 {
		return ""
	}
	return ":" + strconv.Itoa(kapi)
}

// girisAdiCoz, ters vekilin yolladığı Tailscale-User-Login değerini doğrular.
// Yeniden kodlama eşleşmesi şarttır: düz metin olarak RFC 2047 biçiminde bir giriş adı,
// ham UTF-8, base64, farklı karakter kümesi ve bozuk kodlama böylece reddedilir.
func girisAdiCoz(ham string) (string, bool) {
	if ham == "" {
		return "", false
	}
	var cozucu mime.WordDecoder
	cozulmus, err := cozucu.DecodeHeader(ham)
	if err != nil || cozulmus == "" || !utf8.ValidString(cozulmus) {
		return "", false
	}
	if mime.QEncoding.Encode("utf-8", cozulmus) != ham {
		return "", false
	}
	return cozulmus, true
}

func alanAdiDuzelt(ham string) string {
	s := strings.TrimSuffix(ham, ".")
	s = asciiKucuk(s)
	if len(s) == 0 || len(s) > 253 {
		return ""
	}
	etiketler := strings.Split(s, ".")
	if len(etiketler) < 2 {
		return ""
	}
	for _, e := range etiketler {
		if !etiketGecerli(e) {
			return ""
		}
	}
	return s
}

func etiketGecerli(e string) bool {
	if len(e) == 0 || len(e) > 63 {
		return false
	}
	if e[0] == '-' || e[len(e)-1] == '-' {
		return false
	}
	for i := 0; i < len(e); i++ {
		b := e[i]
		if !((b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '-') {
			return false
		}
	}
	return true
}

func (z *Zincir) hostGecerli(r *http.Request, dnsAdi string) bool {
	if dnsAdi == "" {
		return false
	}
	beklenen := dnsAdi + z.kapiEki
	// Yeniden bağlanmış bir sayfa X-Forwarded-Host'u kendisi yazabilir ama Host'u değiştiremez;
	// bu yüzden asıl denetim r.Host'tur, X-Forwarded-Host onun yerine geçmez.
	if asciiKucuk(r.Host) != beklenen {
		return false
	}
	xfh, tek := tekBaslik(r.Header, "X-Forwarded-Host")
	return tek && asciiKucuk(xfh) == beklenen
}

// izinliKaynak, yalnızca sahibin kendi cihazlarının sunduğu arayüzü kabul eder. Aynı tailnet'teki
// başka bir kişinin makinesi de geçerli bir ts.net adresinden sayfa sunabilir; kullanıcı o sayfayı
// telefonunda açtığında istek telefonun kimliğiyle gelir, onu ayıran yalnızca Origin'dir.
func (z *Zincir) izinliKaynak(ham, sonek string) bool {
	if sonek == "" {
		return false
	}
	u, err := url.Parse(ham)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	etiket, kalan, varMi := strings.Cut(u.Hostname(), ".")
	if !varMi || !etiketGecerli(etiket) || kalan != sonek {
		return false
	}
	// Parçalardan yeniden kurulan adres birebir aynı olmalı: yanlış kapı, yol, sorgu, "#",
	// büyük harf ve ayrıştırıcının hoş gördüğü her başka yazım burada düşer.
	if ham != "https://"+etiket+"."+sonek+z.kapiEki {
		return false
	}
	return z.kimlik.SahibininAdi(etiket + "." + sonek)
}

func (z *Zincir) kaynakDenetle(r *http.Request, sonek string, sinif Sinif, onIstek bool) (izinliOrigin string, tamam bool) {
	origDegerler, origVar := r.Header["Origin"]
	if sinif == SinifIndirme && !indirmeHedefiGecerli(r.Header) {
		return "", false
	}
	if origVar {
		if len(origDegerler) != 1 || !z.izinliKaynak(origDegerler[0], sonek) {
			return "", false
		}
		return origDegerler[0], true
	}

	// Origin yoksa ön istek, GET/HEAD dışı yöntemler ve WebSocket yükseltmeleri geçemez.
	if onIstek || sinif == SinifBiletli || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return "", false
	}

	sfsDegerler, sfsVar := r.Header["Sec-Fetch-Site"]
	switch sinif {
	case SinifIndirme:
		// Gezinme Origin taşımaz. Kendi arayüzümüzden (same-origin), kullanıcının öbür
		// Mac'indeki arayüzden (same-site) ya da adres çubuğundan (none) gelebilir; yabancı
		// siteden başlatılan gezinme geçmez. Başlığı hiç yollamayan eski tarayıcıda koruma bilettir.
		if !sfsVar {
			return "", true
		}
		if len(sfsDegerler) == 1 && (sfsDegerler[0] == "same-origin" || sfsDegerler[0] == "same-site" || sfsDegerler[0] == "none") {
			return "", true
		}
		return "", false
	case SinifKimlik:
		if !sfsVar {
			return "", true
		}
		if len(sfsDegerler) == 1 && (sfsDegerler[0] == "same-origin" || sfsDegerler[0] == "none") {
			return "", true
		}
		return "", false
	case SinifCihaz:
		// Mac'te iş yapan uçlarda Origin yoksa isteğin kendi arayüzümüzden geldiğine olumlu kanıt aranır.
		if sfsVar && len(sfsDegerler) == 1 && sfsDegerler[0] == "same-origin" {
			return "", true
		}
		return "", false
	default:
		return "", false
	}
}

// indirmeHedefiGecerli, indirmenin bir sayfaya gömülmesini reddeder: yüklenen dosya betik,
// resim, çerçeve ya da stil olarak bizim kaynağımızdan çekilemez. İzinli liste tutulur, yasak
// liste değil: tarayıcıların ileride ekleyeceği yeni hedefler de kendiliğinden reddedilir.
// "document" üst düzey gezinme, "empty" ise fetch ve download öznitelikli bağlantıdır; başlığı
// yollamayan tarayıcı (eski Safari) geçer, çünkü onu ayırt edecek başka bir şey yoktur.
func indirmeHedefiGecerli(h http.Header) bool {
	degerler, varMi := h["Sec-Fetch-Dest"]
	if !varMi {
		return true
	}
	return len(degerler) == 1 && (degerler[0] == "document" || degerler[0] == "empty")
}

func yukseltmeDenetle(h http.Header, sinif Sinif, onIstek bool) bool {
	yukseltDegerler, yukseltVar := h["Upgrade"]
	baglantiYukselt := baglantiYukseltmeVar(h)
	yukseltmeIstegi := yukseltVar || baglantiYukselt

	if onIstek {
		return !yukseltmeIstegi
	}
	if sinif == SinifBiletli {
		return len(yukseltDegerler) == 1 &&
			asciiKucuk(strings.Trim(yukseltDegerler[0], " \t")) == "websocket" &&
			baglantiYukselt
	}
	return !yukseltmeIstegi
}

func baglantiYukseltmeVar(h http.Header) bool {
	for _, satir := range h["Connection"] {
		for _, belirtec := range strings.Split(satir, ",") {
			if asciiKucuk(strings.Trim(belirtec, " \t")) == "upgrade" {
				return true
			}
		}
	}
	return false
}

func tekBaslik(h http.Header, anahtar string) (string, bool) {
	degerler := h[anahtar]
	if len(degerler) != 1 {
		return "", false
	}
	return degerler[0], true
}
