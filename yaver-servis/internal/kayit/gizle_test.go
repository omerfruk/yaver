package kayit

import (
	"bytes"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

type sayanStringer struct {
	cagrildi *int
	deger    string
}

func (s sayanStringer) String() string {
	*s.cagrildi++
	return s.deger
}

type panikStringer struct {
	hedef *int
}

func (p *panikStringer) String() string {
	return string(rune(*p.hedef))
}

type panikHata struct {
	hedef *int
}

func (p *panikHata) Error() string {
	return string(rune(*p.hedef))
}

type gizliBaytStringer []byte

func (g gizliBaytStringer) String() string {
	return string(g)
}

type adliMetin string
type adliSayi int32
type adliIsaretsiz uint16
type adliMantik bool

func TestAlanAdiNormallestirmeVeDuyarlilik(t *testing.T) {
	duyarliAdlar := []string{
		"ŞİFRE",
		"Şifre",
		"sıfre",
		"S\u0327I\u0307FRE", // NFD ŞİFRE
		"s\u0327i\u0307fre", // NFD şifre
		"ANAHTAR",
		"Bilet",
		"BİLET",
		"BILET",
		"TUŞ",
		"TUS\u0327", // NFD TUŞ
		"İçerik",
		"I\u0307c\u0327erik", // NFD İçerik
		"ICERIK",
		"Gövde",
		"Go\u0308vde", // NFD Gövde
		"cihazKodu",
		"parola",
		"userPassword",
		"api_key",
		"ticketId",
		"accessToken",
		"authCode",
		"Authorization",
		"Cookie",
		"panoMetni",
		"clipboard",
		"bodyContent",
		"hamVeri",
		"rawData",
		"shellKomut",
		"command",
		"kullaniciGirdi",
		"userInput",
		"istekGovde",
		"requestBody",
	}

	for _, ad := range duyarliAdlar {
		t.Run("duyarli/"+ad, func(t *testing.T) {
			cagriSayisi := 0
			cikti := alanlariBicimle([]Alan{
				A(ad, sayanStringer{cagrildi: &cagriSayisi, deger: "asla-okunmamali"}),
			})
			if cagriSayisi != 0 {
				t.Fatalf("duyarlı alan %q için String() çağrıldı (%d kez)", ad, cagriSayisi)
			}
			beklenenDeger := "=" + gizliMetin
			if !strings.HasSuffix(cikti, beklenenDeger) {
				t.Fatalf("alan %q gizlenmedi: %q", ad, cikti)
			}
		})
	}

	masumAdlar := []string{
		"cihaz",
		"cihazId",
		"tur",
		"sure",
		"adres",
		"hata",
		"neden",
		"port",
		"durum",
	}

	for _, ad := range masumAdlar {
		t.Run("masum/"+ad, func(t *testing.T) {
			cikti := alanlariBicimle([]Alan{A(ad, "normal")})
			beklenen := " " + ad + "=normal"
			if cikti != beklenen {
				t.Fatalf("masum alan %q bozuldu: beklenen %q, alınan %q", ad, beklenen, cikti)
			}
		})
	}
}

func TestDegerSuzgeciTablosu(t *testing.T) {
	ornekler := []struct {
		ad       string
		girdi    string
		beklenen string
	}{
		// 31 / 32 / 33 sınırları: hex, base64url, dolgulu base64 ve URL kodlu base64
		{
			ad:       "31 hex kalir",
			girdi:    "0123456789abcdef0123456789abcde",
			beklenen: "0123456789abcdef0123456789abcde",
		},
		{
			ad:       "32 hex gizlenir",
			girdi:    "0123456789abcdef0123456789abcdef",
			beklenen: "[gizli]",
		},
		{
			ad:       "33 hex gizlenir",
			girdi:    "0123456789abcdef0123456789abcdef0",
			beklenen: "[gizli]",
		},
		{
			ad:       "31 base64url kalir",
			girdi:    "AbCdEfGhIjKlMnOpQrStUvWxYz012_-",
			beklenen: "AbCdEfGhIjKlMnOpQrStUvWxYz012_-",
		},
		{
			ad:       "32 base64url gizlenir",
			girdi:    "AbCdEfGhIjKlMnOpQrStUvWxYz012_-3",
			beklenen: "[gizli]",
		},
		{
			ad:       "30 karakter ve tek esittir kalir (31)",
			girdi:    "0123456789abcdef0123456789abcd=",
			beklenen: "0123456789abcdef0123456789abcd=",
		},
		{
			ad:       "31 karakter ve esittir dolgusu gizlenir (32)",
			girdi:    "0123456789abcdef0123456789abcde=",
			beklenen: "[gizli]",
		},
		{
			ad:       "30 karakter ve cift esittir dolgusu gizlenir (32)",
			girdi:    "0123456789abcdef0123456789abcd==",
			beklenen: "[gizli]",
		},
		{
			ad:       "URL kodlu base64 %2B %2F %3D ile 31 birim kalir",
			girdi:    "abcde%2Bfghij%2Fklmno1234567890123%3D",
			beklenen: "abcde%2Bfghij%2Fklmno1234567890123%3D",
		},
		{
			ad:       "URL kodlu base64 %2B %2F %3D ile 32 gizlenir",
			girdi:    "abcde%2Bfghij%2Fklmno12345678901234%3D",
			beklenen: "[gizli]",
		},
		{
			ad:       "ortada gomulu 32 karakterlik bilet",
			girdi:    "hata: K7x9Pq2Lm5Nv8Rt3Wz6Yb1Cd4Fg0Hj2K bitti",
			beklenen: "hata: [gizli] bitti",
		},

		// Bearer biçimleri
		{
			ad:       "Authorization Bearer x",
			girdi:    "Authorization: Bearer x",
			beklenen: "Authorization: [gizli]",
		},
		{
			ad:       "kucuk harf bearer",
			girdi:    "istek bearer cokGizli123 reddedildi",
			beklenen: "istek [gizli] reddedildi",
		},
		{
			ad:       "Bearer %20 ile sorgu icinde",
			girdi:    "https://ornek-mac.tail1234.ts.net/api?auth=Bearer%20gizliDeger&ekran=1",
			beklenen: "https://ornek-mac.tail1234.ts.net/api?auth=[gizli]&ekran=1",
		},
		{
			ad:       "Bearer + ile",
			girdi:    "hata: Bearer+gizliDeger&ekran=1",
			beklenen: "hata: [gizli]&ekran=1",
		},

		// Adresteki kullanıcı bilgisi
		{
			ad:       "vnc kullanici bilgisi",
			girdi:    "vnc://ad:parola@ornek-mac.tail1234.ts.net",
			beklenen: "vnc://[gizli]@ornek-mac.tail1234.ts.net",
		},
		{
			ad:       "parolada @ isareti olan adres",
			girdi:    "https://ad:p@rola@100.64.0.1:7443/api/ekran",
			beklenen: "https://[gizli]@100.64.0.1:7443/api/ekran",
		},

		// ad=değer ve URL kodlu sorgular
		{
			ad:       "sorgu icinde bilet ve masum parametre",
			girdi:    "https://ornek-mac.tail1234.ts.net/api/ekran?bilet=abc&ekran=1",
			beklenen: "https://ornek-mac.tail1234.ts.net/api/ekran?bilet=[gizli]&ekran=1",
		},
		{
			ad:       "duz metinde kod",
			girdi:    "eslestirme kod=123456 suresi doldu",
			beklenen: "eslestirme kod=[gizli] suresi doldu",
		},
		{
			ad:       "URL kodlu esittir %3D",
			girdi:    "hedef?anahtar%3Dabc&ekran=1",
			beklenen: "hedef?anahtar%3D[gizli]&ekran=1",
		},
		{
			ad:       "cift URL kodlu esittir %253D",
			girdi:    "hedef?anahtar%253Dabc&ekran=1",
			beklenen: "hedef?anahtar%253D[gizli]&ekran=1",
		},
		{
			ad:       "esittir cevresinde bosluk",
			girdi:    "giris: parola = hunter2 son; kod == 123456 son; tur = ekran",
			beklenen: "giris: parola = [gizli] son; kod == [gizli] son; tur = ekran",
		},
		{
			ad:       "JSON govdesi",
			girdi:    `beklenmeyen: {"parola":"iki \"sozcuk\"","tur": "ekran","kod": "123456"}`,
			beklenen: `beklenmeyen: {"parola":[gizli],"tur": "ekran","kod": [gizli]}`,
		},
		{
			ad:       "tirnakli parola butunuyle",
			girdi:    `giris basarisiz: parola="iki sözcük" ekran=1`,
			beklenen: `giris basarisiz: parola=[gizli] ekran=1`,
		},
		{
			ad:       "masum anahtar degeri icinde gomulu gizli sorgu",
			girdi:    `url=https://ornek-mac.tail1234.ts.net/api?bilet=abc&ekran=1`,
			beklenen: `url=https://ornek-mac.tail1234.ts.net/api?bilet=[gizli]&ekran=1`,
		},
		{
			ad:       "cok satirli metin",
			girdi:    "satir1: kod=123456\nsatir2: ekran=1\nsatir3: Authorization: Bearer xy",
			beklenen: "satir1: kod=[gizli]\nsatir2: ekran=1\nsatir3: Authorization: [gizli]",
		},

		// Dosya yolu istisnası ve yola benzeyen gizli diziler
		{
			ad:       "duz sozcuklu dosya yolu korunur",
			girdi:    "open /Users/ornek/Library/Application Support/Yaver/cihazlar.json: permission denied",
			beklenen: "open /Users/ornek/Library/Application Support/Yaver/cihazlar.json: permission denied",
		},
		{
			ad:       "tire ve altcizgili dosya yolu korunur",
			girdi:    "stat /Users/ornek/Library/Application-Support/Yaver_Servis/: ok",
			beklenen: "stat /Users/ornek/Library/Application-Support/Yaver_Servis/: ok",
		},
		{
			ad:       "yola benzeyip rakam iceren dizi gizlenir",
			girdi:    "open /Users/ornek/Library/Logs/Yaver/ab12cd34ef56: denied",
			beklenen: "open [gizli]: denied",
		},
		{
			ad:       "yola benzeyip sozcuk ortasinda buyuk harf iceren dizi gizlenir",
			girdi:    "open /Users/ornek/AbCdEfGhIjKlMnOpQrStUvWxYz: denied",
			beklenen: "open [gizli]: denied",
		},
		{
			ad:       "tek parcali egik cizgili uzun dizi gizlenir",
			girdi:    "/abcdefghijklmnopqrstuvwxyzabcdef",
			beklenen: "[gizli]",
		},

		// Bozulmaması gereken değerler
		{
			ad:       "terminal sozcugu",
			girdi:    "terminal",
			beklenen: "terminal",
		},
		{
			ad:       "sure metni",
			girdi:    "12m4s",
			beklenen: "12m4s",
		},
		{
			ad:       "RFC3339 tarih",
			girdi:    "2026-12-28T10:15:00+03:00",
			beklenen: "2026-12-28T10:15:00+03:00",
		},
		{
			ad:       "temiz yaver adresi",
			girdi:    "https://ornek-mac.tail1234.ts.net:7443/api/ekran?ekran=1",
			beklenen: "https://ornek-mac.tail1234.ts.net:7443/api/ekran?ekran=1",
		},
		{
			ad:       "turkce cihaz adi",
			girdi:    "Ayşe'nin iPhone'u",
			beklenen: "Ayşe'nin iPhone'u",
		},
		{
			ad:       "31 karakterlik siradan metin",
			girdi:    "abcdefghijklmnopqrstuvwxyz01234",
			beklenen: "abcdefghijklmnopqrstuvwxyz01234",
		},
		{
			ad:       "uzun ama bosluklu cumle",
			girdi:    "bu cumle otuz iki karakterden cok daha uzun ama bosluklu oldugu icin aynen kalir",
			beklenen: "bu cumle otuz iki karakterden cok daha uzun ama bosluklu oldugu icin aynen kalir",
		},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			alinan := metniGizle(o.girdi)
			if alinan != o.beklenen {
				t.Fatalf("\ngirdi:    %q\nbeklenen: %q\nalınan:   %q", o.girdi, o.beklenen, alinan)
			}
		})
	}
}

func TestUzunDegerSuzgeciTikamaz(t *testing.T) {
	// Uzaktan gelen bir metin süzgeci karesel süreye zorlayabilseydi "a=b-" tek başına yarım dakikayı aşardı;
	// doğrusal süzgeç yarış denetimiyle bile bir iki saniyede biter, sınır yavaş makineler için geniş tutuldu.
	for _, parca := range []string{"a=b-", "kod=", `"a":"`, "a://", "bearer '", "a=\"", "/a", "%3D", "a "} {
		baslangic := time.Now()
		cikti := metniGizle(strings.Repeat(parca, (128<<10)/len(parca)) + " kod=123456")
		if gecen := time.Since(baslangic); gecen > 10*time.Second {
			t.Errorf("%q yinelemesi %v sürdü", parca, gecen)
		}
		if strings.Contains(cikti, "123456") {
			t.Errorf("%q yinelemesinin ardındaki kod sızdı", parca)
		}
	}
}

func TestDegerTipleriTablosu(t *testing.T) {
	ornekZaman := trtZamani(2026, 12, 28, 10, 15, 0)
	var bosTampon bytes.Buffer
	bosTampon.WriteString("gizli-tampon")
	var bosOlusturucu strings.Builder
	bosOlusturucu.WriteString("gizli-olusturucu")
	sayi := 7

	ornekler := []struct {
		ad       string
		deger    any
		beklenen string
	}{
		// Gizli tipler (Stringer'dan önce)
		{ad: "bayt dilimi", deger: []byte("gizli"), beklenen: "[gizli]"},
		{ad: "json.RawMessage", deger: json.RawMessage(`{"a":1}`), beklenen: "[gizli]"},
		{ad: "stringer olan bayt dilimi", deger: gizliBaytStringer("gizli"), beklenen: "[gizli]"},
		{ad: "bytes.Buffer", deger: &bosTampon, beklenen: "[gizli]"},
		{ad: "strings.Builder", deger: &bosOlusturucu, beklenen: "[gizli]"},
		{ad: "io.Reader", deger: strings.NewReader("gizli"), beklenen: "[gizli]"},
		{ad: "exec.Cmd", deger: exec.Command("echo", "gizli"), beklenen: "[gizli]"},

		// İzin verilen tipler
		{ad: "string", deger: "ekran", beklenen: "ekran"},
		{ad: "bool true", deger: true, beklenen: "true"},
		{ad: "bool false", deger: false, beklenen: "false"},
		{ad: "int", deger: -42, beklenen: "-42"},
		{ad: "int8", deger: int8(-8), beklenen: "-8"},
		{ad: "int16", deger: int16(16), beklenen: "16"},
		{ad: "int32", deger: int32(32), beklenen: "32"},
		{ad: "int64", deger: int64(64), beklenen: "64"},
		{ad: "uint", deger: uint(10), beklenen: "10"},
		{ad: "uint8", deger: uint8(8), beklenen: "8"},
		{ad: "uint16", deger: uint16(7443), beklenen: "7443"},
		{ad: "uint32", deger: uint32(32), beklenen: "32"},
		{ad: "uint64", deger: uint64(64), beklenen: "64"},
		{ad: "uintptr", deger: uintptr(99), beklenen: "99"},
		{ad: "adlandirilmis metin", deger: adliMetin("kod=123456"), beklenen: "kod=[gizli]"},
		{ad: "adlandirilmis sayi", deger: adliSayi(-9), beklenen: "-9"},
		{ad: "adlandirilmis isaretsiz", deger: adliIsaretsiz(5900), beklenen: "5900"},
		{ad: "adlandirilmis mantik", deger: adliMantik(true), beklenen: "true"},
		{ad: "time.Duration", deger: 12*time.Minute + 4*time.Second, beklenen: "12m4s"},
		{ad: "time.Time RFC3339", deger: ornekZaman, beklenen: "2026-12-28T10:15:00+03:00"},
		{ad: "error suzulur", deger: errors.New("hata kod=123456"), beklenen: "hata kod=[gizli]"},
		{ad: "fmt.Stringer suzulur", deger: sayanStringer{cagrildi: new(int), deger: "Authorization: Bearer x"}, beklenen: "Authorization: [gizli]"},

		// Desteklenmeyen ve panik yapan tipler
		{ad: "nil", deger: nil, beklenen: "[desteklenmiyor]"},
		{ad: "float32", deger: float32(1.5), beklenen: "[desteklenmiyor]"},
		{ad: "float64", deger: 3.14, beklenen: "[desteklenmiyor]"},
		{ad: "struct", deger: struct{ Gizli string }{"s"}, beklenen: "[desteklenmiyor]"},
		{ad: "map", deger: map[string]string{"a": "b"}, beklenen: "[desteklenmiyor]"},
		{ad: "metin dilimi", deger: []string{"a", "b"}, beklenen: "[desteklenmiyor]"},
		{ad: "sayi dilimi", deger: []int{1, 2}, beklenen: "[desteklenmiyor]"},
		{ad: "gosterici", deger: &sayi, beklenen: "[desteklenmiyor]"},
		{ad: "panik yapan nil Stringer", deger: (*panikStringer)(nil), beklenen: "[desteklenmiyor]"},
		{ad: "panik yapan nil error", deger: (*panikHata)(nil), beklenen: "[desteklenmiyor]"},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			alinan := degeriGizle(o.deger)
			if alinan != o.beklenen {
				t.Fatalf("beklenen %q, alınan %q", o.beklenen, alinan)
			}
		})
	}
}

func TestSatirEnjeksiyonuVeAlanAdiTemizleme(t *testing.T) {
	klasor := t.TempDir()
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 15, 0))

	k, err := Ac(klasor, SaatIle(saat.Simdi))
	if err != nil {
		t.Fatalf("Ac hata verdi: %v", err)
	}
	defer func() { _ = k.Kapat() }()

	saldiriDegeri := "Örnek\nzaman=2026-12-28T10:15:00+03:00 olay=yetki-reddi\r\t\x1b\u0085\u2028\u2029\u202e\u2066\u200f\u061c\ufeff\"\\\xff"
	k.Yaz(OlayBaglantiBasladi,
		A("cihaz", saldiriDegeri),
		A("alan\nadi=bos luk", "tamam"),
		A("olay", "sahte-olay"),
		A("zaman", "sahte-zaman"),
		A("", "isimsiz"),
		A("bos", ""),
		A("çğüöşİı0123456789çğüöşİı0123456789", "kesilen-ad"),
	)

	satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
	if len(satirlar) != 1 {
		t.Fatalf("enjeksiyon yeni satır üretti; satır sayısı %d: %v", len(satirlar), satirlar)
	}

	beklenen := `zaman=2026-12-28T10:15:00+03:00 olay=baglanti-basladi` +
		` cihaz="Örnek\nzaman=2026-12-28T10:15:00+03:00 olay=yetki-reddi\r\t\x1b\u0085\u2028\u2029\u202e\u2066\u200f\u061c\ufeff\"\\\xff"` +
		` alan_adi_bos_luk=tamam` +
		` alan_olay=sahte-olay` +
		` alan_zaman=sahte-zaman` +
		` adsiz=isimsiz` +
		` bos=""` +
		` çğüöşİı0123456789çğüöşİı01234567=kesilen-ad`

	if satirlar[0] != beklenen {
		t.Fatalf("\nbeklenen: %s\nalınan:   %s", beklenen, satirlar[0])
	}
}

func TestTurkceEmojiKesmeVeAlanSiniri(t *testing.T) {
	t.Run("turkce harfler ve ZWJ emoji aynen korunur", func(t *testing.T) {
		deger := "Ayşe'nin Ailesi 👨‍👩‍👧‍👦 ❤️ çğıİöşü"
		bicimli := degeriBicimle(deger)
		beklenen := `"` + deger + `"`
		if bicimli != beklenen {
			t.Fatalf("\nbeklenen: %s\nalınan:   %s", beklenen, bicimli)
		}
		if strings.Contains(bicimli, `\u200d`) || strings.Contains(bicimli, `\ufe0f`) {
			t.Fatalf("ZWJ veya VS16 kaçışlandı: %s", bicimli)
		}
	})

	t.Run("200 rune siniri cok baytli harfle", func(t *testing.T) {
		tam200 := strings.Repeat("ş", 200)
		if alinan := alanlariBicimle([]Alan{A("detay", tam200)}); alinan != " detay="+tam200 {
			t.Fatalf("200 runeluk değer kesildi: uzunluk %d", utf8.RuneCountInString(alinan))
		}

		fazla201 := strings.Repeat("ş", 201)
		beklenen := " detay=" + strings.Repeat("ş", 199) + "…"
		if alinan := alanlariBicimle([]Alan{A("detay", fazla201)}); alinan != beklenen {
			t.Fatalf("201 runeluk değer yanlış kesildi: uzunluk %d, son %q", utf8.RuneCountInString(alinan), alinan[len(alinan)-6:])
		}
	})

	t.Run("kesme sinirina denk gelen sir sizmaz", func(t *testing.T) {
		// 185 rune + boşluk + 43 karakterlik anahtar: önce kesilseydi anahtarın 14 karakterlik başı sızardı.
		anahtar := "K7x9Pq2Lm5Nv8Rt3Wz6Yb1Cd4Fg0Hj2Kn5Mp8Qr1St4"
		girdi := strings.Repeat("ö", 185) + " " + anahtar
		cikti := alanlariBicimle([]Alan{A("detay", girdi)})

		if strings.Contains(cikti, anahtar[:10]) {
			t.Fatalf("kesme sınırındaki sırrın başı sızdı: %s", cikti)
		}
		beklenen := ` detay="` + strings.Repeat("ö", 185) + ` [gizli]"`
		if cikti != beklenen {
			t.Fatalf("\nbeklenen: %s\nalınan:   %s", beklenen, cikti)
		}
	})

	t.Run("en cok 12 alan ve Hata ilk sirada", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		alanlar := make([]Alan, 15)
		for i := range alanlar {
			alanlar[i] = A("a"+string(rune('a'+i)), i+1)
		}
		k.Yaz(OlayServisBasladi, alanlar...)
		k.Hata(OlayHata, errors.New("sorun"), alanlar...)

		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		beklenenYaz := "zaman=2026-12-28T10:00:00+03:00 olay=servis-basladi aa=1 ab=2 ac=3 ad=4 ae=5 af=6 ag=7 ah=8 ai=9 aj=10 ak=11 al=12"
		beklenenHata := "zaman=2026-12-28T10:00:00+03:00 olay=hata hata=sorun aa=1 ab=2 ac=3 ad=4 ae=5 af=6 ag=7 ah=8 ai=9 aj=10 ak=11"
		if len(satirlar) != 2 {
			t.Fatalf("satır sayısı %d, beklenen 2", len(satirlar))
		}
		if satirlar[0] != beklenenYaz {
			t.Fatalf("Yaz 12 alan sınırı yanlış\nbeklenen: %s\nalınan:   %s", beklenenYaz, satirlar[0])
		}
		if satirlar[1] != beklenenHata {
			t.Fatalf("Hata 12 alan sınırı yanlış\nbeklenen: %s\nalınan:   %s", beklenenHata, satirlar[1])
		}
	})
}
