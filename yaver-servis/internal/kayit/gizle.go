package kayit

import (
	"fmt"
	"io"
	"os/exec"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	gizliMetin          = "[gizli]"
	desteklenmiyorMetin = "[desteklenmiyor]"
	azamiDegerRunu      = 200
	azamiAlanSayisi     = 12
	azamiAlanAdiRunu    = 32
	enAzGizliDiziUzun   = 32
)

var duyarliAlanAltDizgileri = []string{
	"parola",
	"sifre",
	"password",
	"anahtar",
	"key",
	"bilet",
	"ticket",
	"token",
	"kod",
	"code",
	"authorization",
	"cookie",
	"pano",
	"clipboard",
	"icerik",
	"content",
	"veri",
	"data",
	"komut",
	"command",
	"tus",
	"girdi",
	"input",
	"govde",
	"body",
}

var (
	reBearer = regexp.MustCompile(`(?i)\bbearer(?:[ \t]+|%20|\+)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s"'&]+)`)

	reAdresKullanici = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)([^/\s?#"'<>]+)@`)

	// Ayraç adres sorgusundaki '=' ile sınırlı değildir: hata metinleri "parola = x" ve
	// JSON biçimindeki "parola":"x" çiftlerini de taşıyabilir.
	reAdAyrac = regexp.MustCompile(`([\p{L}\p{Mn}\p{N}_.-]+)(?:[ \t]*=+[ \t]*|(?i:%(?:25)*3D)|"[ \t]*:[ \t]*)`)

	// Kapanmamış tırnakta satır sonuna kadar gizlenir; fazlasını gizlemek sızdırmaktan iyidir.
	reDeger = regexp.MustCompile(`^(?:"(?:\\.|[^"\\\r\n])*"?|'(?:\\.|[^'\\\r\n])*'?|[^\s&"']+)`)

	reUzunDizi = regexp.MustCompile(`((?:[A-Za-z0-9+/_-]|(?i:%2B|%2F))+)((?:=|(?i:%3D))*)`)

	// Düz sözcüklerden oluşan dosya yolları hata iletilerinde okunaklı kalır;
	// rastgele bir anahtarın hem eğik çizgiyle bölünmüş hem de yalnızca harf ve baş harf büyük kalıbına uyması pratikte olanaksızdır.
	reDosyaYolu = regexp.MustCompile(`^(?:/[A-Z]?[a-z]+(?:[-_][A-Z]?[a-z]+)*){2,}/?$`)
)

func alanAdiniNormallestir(ad string) string {
	var b strings.Builder
	b.Grow(len(ad))
	for _, r := range ad {
		// NFD yazımdaki birleşen işaretler atılır ki örn. "s"+\u0327 ile "ş" aynı norma insin.
		if r >= 0x0300 && r <= 0x036F {
			continue
		}
		switch r {
		case 'İ', 'I', 'ı', 'i':
			b.WriteByte('i')
		case 'Ş', 'ş':
			b.WriteByte('s')
		case 'Ç', 'ç':
			b.WriteByte('c')
		case 'Ğ', 'ğ':
			b.WriteByte('g')
		case 'Ü', 'ü':
			b.WriteByte('u')
		case 'Ö', 'ö':
			b.WriteByte('o')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func duyarliAlanAdi(ad string) bool {
	norm := alanAdiniNormallestir(ad)
	for _, alt := range duyarliAlanAltDizgileri {
		if strings.Contains(norm, alt) {
			return true
		}
	}
	return false
}

func alanAdiniTemizle(ad string) string {
	if ad == "" {
		return "adsiz"
	}
	ad = metniGizle(ad)

	var b strings.Builder
	b.Grow(min(len(ad), azamiAlanAdiRunu))
	sayac := 0
	for i := 0; i < len(ad) && sayac < azamiAlanAdiRunu; {
		r, boyut := utf8.DecodeRuneInString(ad[i:])
		i += boyut
		sayac++
		if r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}

	temiz := b.String()
	if temiz == "" {
		return "adsiz"
	}
	switch temiz {
	case "zaman":
		return "alan_zaman"
	case "olay":
		return "alan_olay"
	default:
		return temiz
	}
}

func degeriGizle(deger any) string {
	if deger == nil {
		return desteklenmiyorMetin
	}

	// *bytes.Buffer, *strings.Builder ve *exec.Cmd aynı zamanda fmt.Stringer olduğundan
	// ham içerik ya da komut sızmasını önlemek için bu denetim Stringer'dan önce yapılır.
	if _, ok := deger.(io.Reader); ok {
		return gizliMetin
	}
	if _, ok := deger.(io.Writer); ok {
		return gizliMetin
	}
	if _, ok := deger.(*exec.Cmd); ok {
		return gizliMetin
	}
	rv := reflect.ValueOf(deger)
	if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
		return gizliMetin
	}

	switch v := deger.(type) {
	case string:
		return metniGizle(v)
	case bool:
		return strconv.FormatBool(v)
	case int:
		return strconv.FormatInt(int64(v), 10)
	case int8:
		return strconv.FormatInt(int64(v), 10)
	case int16:
		return strconv.FormatInt(int64(v), 10)
	case int32:
		return strconv.FormatInt(int64(v), 10)
	case int64:
		return strconv.FormatInt(v, 10)
	case uint:
		return strconv.FormatUint(uint64(v), 10)
	case uint8:
		return strconv.FormatUint(uint64(v), 10)
	case uint16:
		return strconv.FormatUint(uint64(v), 10)
	case uint32:
		return strconv.FormatUint(uint64(v), 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	case uintptr:
		return strconv.FormatUint(uint64(v), 10)
	case time.Duration:
		return v.String()
	case time.Time:
		return v.Format(time.RFC3339)
	case error:
		metin, ok := guvenliHataMetni(v)
		if !ok {
			return desteklenmiyorMetin
		}
		return metniGizle(metin)
	case fmt.Stringer:
		metin, ok := guvenliString(v)
		if !ok {
			return desteklenmiyorMetin
		}
		return metniGizle(metin)
	}

	switch rv.Kind() {
	case reflect.String:
		return metniGizle(rv.String())
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(rv.Uint(), 10)
	default:
		return desteklenmiyorMetin
	}
}

func guvenliHataMetni(err error) (metin string, ok bool) {
	defer func() {
		if recover() != nil {
			metin = ""
			ok = false
		}
	}()
	return err.Error(), true
}

func guvenliString(s fmt.Stringer) (metin string, ok bool) {
	defer func() {
		if recover() != nil {
			metin = ""
			ok = false
		}
	}()
	return s.String(), true
}

func metniGizle(s string) string {
	if s == "" {
		return s
	}
	// Bearer ilk sırada çalışır ki Authorization başlığı ve sorgu içi Bearer değerleri bütün olarak gizlensin.
	s = reBearer.ReplaceAllString(s, gizliMetin)
	s = reAdresKullanici.ReplaceAllString(s, "${1}"+gizliMetin+"@")
	// ad=değer uzun dizilerden önce çalışır ki 32+ karakterlik duyarlı bir ad gizlenmeden önce değeri yakalansın.
	s = adDegerGizle(s)
	s = uzunDizileriGizle(s)
	return s
}

// adDegerGizle değeri yalnızca ad duyarlıysa arar. Tek ifadede birlikte aransaydı "a=b-a=b-…" gibi
// uzun bir metin her adımda sonuna kadar taranır, uzaktan gelen tek bir değer servisi meşgul edebilirdi.
func adDegerGizle(s string) string {
	var b strings.Builder
	konum := 0
	for _, m := range reAdAyrac.FindAllStringSubmatchIndex(s, -1) {
		degerBas := m[1]
		// Önceki gizlenen değerin içinde kalan eşleşmeler zaten atıldı.
		if degerBas < konum || !duyarliAlanAdi(s[m[2]:m[3]]) {
			continue
		}
		deger := reDeger.FindString(s[degerBas:])
		if deger == "" {
			continue
		}
		b.WriteString(s[konum:degerBas])
		b.WriteString(gizliMetin)
		konum = degerBas + len(deger)
	}
	b.WriteString(s[konum:])
	return b.String()
}

func uzunDizileriGizle(s string) string {
	eslesmeler := reUzunDizi.FindAllStringSubmatchIndex(s, -1)
	if len(eslesmeler) == 0 {
		return s
	}

	var b strings.Builder
	degisti := false
	sonKonum := 0

	for _, m := range eslesmeler {
		govdeBas, govdeSon := m[2], m[3]
		dolguBas, dolguSon := m[4], m[5]

		adayBas := govdeBas
		adaySon := dolguSon
		// '=' ya da '%3D' hemen ardından alfabe karakteri geliyorsa bu dolgu değil ad=değer ayracıdır.
		if dolguSon > dolguBas && alfabeIleBaslar(s[dolguSon:]) {
			adaySon = govdeSon
		}

		aday := s[adayBas:adaySon]
		if diziBirimSayisi(aday) < enAzGizliDiziUzun {
			continue
		}
		if reDosyaYolu.MatchString(aday) {
			continue
		}

		if !degisti {
			b.Grow(len(s))
			degisti = true
		}
		b.WriteString(s[sonKonum:adayBas])
		b.WriteString(gizliMetin)
		sonKonum = adaySon
	}

	if !degisti {
		return s
	}
	b.WriteString(s[sonKonum:])
	return b.String()
}

func alfabeIleBaslar(s string) bool {
	if len(s) == 0 {
		return false
	}
	c := s[0]
	if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
		c == '+' || c == '/' || c == '_' || c == '-' {
		return true
	}
	if c == '%' && len(s) >= 3 && s[1] == '2' && (s[2] == 'B' || s[2] == 'b' || s[2] == 'F' || s[2] == 'f') {
		return true
	}
	return false
}

func diziBirimSayisi(s string) int {
	sayac := 0
	for i := 0; i < len(s); {
		if s[i] == '%' && i+2 < len(s) {
			i += 3
		} else {
			i++
		}
		sayac++
	}
	return sayac
}

func degeriKes(s string, azami int) string {
	runSayisi := 0
	kesimBayti := 0
	for i := 0; i < len(s); {
		_, boyut := utf8.DecodeRuneInString(s[i:])
		runSayisi++
		i += boyut
		if runSayisi == azami-1 {
			kesimBayti = i
		} else if runSayisi > azami {
			return s[:kesimBayti] + "…"
		}
	}
	return s
}

func kacisGerekli(r rune) bool {
	if unicode.IsControl(r) {
		return true
	}
	switch r {
	case 0x061C, 0x200E, 0x200F, 0x2028, 0x2029, 0xFEFF:
		return true
	}
	if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) {
		return true
	}
	return false
}

func tirnakGerekli(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); {
		r, boyut := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && boyut == 1 {
			return true
		}
		if r == ' ' || r == '"' || r == '=' || r == '\\' || unicode.IsSpace(r) || kacisGerekli(r) {
			return true
		}
		i += boyut
	}
	return false
}

func degeriBicimle(s string) string {
	if !tirnakGerekli(s) {
		return s
	}

	const onaltilik = "0123456789abcdef"
	var b strings.Builder
	b.Grow(len(s) + 8)
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, boyut := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && boyut == 1 {
			bayt := s[i]
			b.WriteString(`\x`)
			b.WriteByte(onaltilik[bayt>>4])
			b.WriteByte(onaltilik[bayt&0x0f])
			i++
			continue
		}
		i += boyut
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if kacisGerekli(r) {
				if r < 0x80 {
					b.WriteString(`\x`)
					b.WriteByte(onaltilik[r>>4])
					b.WriteByte(onaltilik[r&0x0f])
				} else {
					fmt.Fprintf(&b, `\u%04x`, r)
				}
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func alanlariBicimle(alanlar []Alan) string {
	sinir := min(len(alanlar), azamiAlanSayisi)
	if sinir == 0 {
		return ""
	}
	var b strings.Builder
	for i := range sinir {
		a := alanlar[i]
		duyarli := duyarliAlanAdi(a.Ad)
		ad := alanAdiniTemizle(a.Ad)

		var deger string
		if duyarli {
			deger = gizliMetin
		} else {
			// Kesme gizlemeden sonra yapılır; aksi halde sırrın 32 karakterden kısa başı süzgeçten kaçabilir.
			deger = degeriKes(degeriGizle(a.Deger), azamiDegerRunu)
		}

		b.WriteByte(' ')
		b.WriteString(ad)
		b.WriteByte('=')
		b.WriteString(degeriBicimle(deger))
	}
	return b.String()
}
