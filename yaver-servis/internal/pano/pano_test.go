package pano

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestVarsayilanDegerlerVeSecenekler(t *testing.T) {
	t.Parallel()
	t.Run("varsayilanlar", func(t *testing.T) {
		var sonKomut Komut
		var sonKalan time.Duration
		sahte := func(ctx context.Context, komut Komut) error {
			sonKomut = komut
			if bitis, ok := ctx.Deadline(); ok {
				sonKalan = time.Until(bitis)
			}
			if komut.Girdi != nil {
				_, _ = io.ReadAll(komut.Girdi)
			}
			if komut.Cikti != nil {
				_, _ = io.WriteString(komut.Cikti, "merhaba")
			}
			return nil
		}

		p := sahteCalistiriciPano(t, sahte, nil, CalistiriciIle(nil), ZamanAsimi(0), ZamanAsimi(-time.Second), IkiliYollari("", ""))

		if err := p.Yaz(context.Background(), "deneme"); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if sonKomut.Yol != "/usr/bin/pbcopy" {
			t.Fatalf("beklenen kopyala yolu /usr/bin/pbcopy, gelen: %q", sonKomut.Yol)
		}
		if !slices.Equal(sonKomut.Argumanlar, []string{"-pboard", "general"}) {
			t.Fatalf("beklenmeyen Yaz argümanları: %v", sonKomut.Argumanlar)
		}
		beklenenOrtam := []string{"LANG=en_US.UTF-8", "LC_CTYPE=UTF-8", "LC_ALL=en_US.UTF-8"}
		if !slices.Equal(sonKomut.Ortam, beklenenOrtam) {
			t.Fatalf("beklenmeyen Yaz ortamı: %v", sonKomut.Ortam)
		}
		if sonKalan <= time.Second || sonKalan > 3*time.Second+100*time.Millisecond {
			t.Fatalf("varsayılan zaman aşımı ~3sn olmalı, kalan: %v", sonKalan)
		}

		metin, err := p.Oku(context.Background())
		if err != nil {
			t.Fatalf("Oku başarısız: %v", err)
		}
		if metin != "merhaba" {
			t.Fatalf("beklenen metin merhaba, gelen: %q", metin)
		}
		if sonKomut.Yol != "/usr/bin/pbpaste" {
			t.Fatalf("beklenen yapıştır yolu /usr/bin/pbpaste, gelen: %q", sonKomut.Yol)
		}
		if !slices.Equal(sonKomut.Argumanlar, []string{"-pboard", "general", "-Prefer", "txt"}) {
			t.Fatalf("beklenmeyen Oku argümanları: %v", sonKomut.Argumanlar)
		}
		if !slices.Equal(sonKomut.Ortam, beklenenOrtam) {
			t.Fatalf("beklenmeyen Oku ortamı: %v", sonKomut.Ortam)
		}
	})

	t.Run("kismi_ikili_yollari_ve_zaman_asimi", func(t *testing.T) {
		var gorulenYol string
		var gorulenKalan time.Duration
		sahte := func(ctx context.Context, komut Komut) error {
			gorulenYol = komut.Yol
			if bitis, ok := ctx.Deadline(); ok {
				gorulenKalan = time.Until(bitis)
			}
			if komut.Cikti != nil {
				_, _ = io.WriteString(komut.Cikti, "ok")
			}
			return nil
		}

		p1 := sahteCalistiriciPano(t, sahte, IkiliYollari("/ozel/kopyala", ""), ZamanAsimi(250*time.Millisecond))
		if err := p1.Yaz(context.Background(), "x"); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if gorulenYol != "/ozel/kopyala" {
			t.Fatalf("beklenen /ozel/kopyala, gelen: %q", gorulenYol)
		}
		if gorulenKalan <= 0 || gorulenKalan > 300*time.Millisecond {
			t.Fatalf("özel zaman aşımı uygulanmadı: %v", gorulenKalan)
		}
		if _, err := p1.Oku(context.Background()); err != nil {
			t.Fatalf("Oku başarısız: %v", err)
		}
		if gorulenYol != "/usr/bin/pbpaste" {
			t.Fatalf("boş yapıştır yolu varsayılanı korumalı, gelen: %q", gorulenYol)
		}

		p2 := sahteCalistiriciPano(t, sahte, IkiliYollari("", "/ozel/yapistir"))
		if err := p2.Yaz(context.Background(), "x"); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if gorulenYol != "/usr/bin/pbcopy" {
			t.Fatalf("boş kopyala yolu varsayılanı korumalı, gelen: %q", gorulenYol)
		}
		if _, err := p2.Oku(context.Background()); err != nil {
			t.Fatalf("Oku başarısız: %v", err)
		}
		if gorulenYol != "/ozel/yapistir" {
			t.Fatalf("beklenen /ozel/yapistir, gelen: %q", gorulenYol)
		}
	})

	t.Run("gecerli_pano_adlari", func(t *testing.T) {
		for _, ad := range []string{"general", "ruler", "find", "font"} {
			var yazArg, okuArg []string
			sahte := func(_ context.Context, komut Komut) error {
				if komut.Cikti == nil {
					yazArg = slices.Clone(komut.Argumanlar)
				} else {
					okuArg = slices.Clone(komut.Argumanlar)
					_, _ = io.WriteString(komut.Cikti, "ok")
				}
				return nil
			}
			p := sahteCalistiriciPano(t, sahte, PanoAdi(ad))
			if err := p.Yaz(context.Background(), "a"); err != nil {
				t.Fatalf("pano %q Yaz hatası: %v", ad, err)
			}
			if _, err := p.Oku(context.Background()); err != nil {
				t.Fatalf("pano %q Oku hatası: %v", ad, err)
			}
			if !slices.Equal(yazArg, []string{"-pboard", ad}) {
				t.Fatalf("pano %q Yaz argümanları uyuşmadı: %v", ad, yazArg)
			}
			if !slices.Equal(okuArg, []string{"-pboard", ad, "-Prefer", "txt"}) {
				t.Fatalf("pano %q Oku argümanları uyuşmadı: %v", ad, okuArg)
			}
		}
	})
}

func TestBaytBaytAyniMetin(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)
	p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

	ornekler := []struct {
		ad    string
		metin string
	}{
		{
			ad:    "turkce_emoji_nfd_satir_sonlari",
			metin: "  çğıİöşü 🙂\r\nsekme\tİğ g\u0306 👩‍💻 son \n",
		},
		{
			ad:    "yalniz_bosluk_ve_satir_sonu",
			metin: " \t\r\n ",
		},
		{
			ad:    "bas_son_crlf",
			metin: "\r\n  ilk satır\n\tikinci\r\n",
		},
	}

	for _, ornek := range ornekler {
		t.Run(ornek.ad, func(t *testing.T) {
			if err := p.Yaz(context.Background(), ornek.metin); err != nil {
				t.Fatalf("Yaz başarısız: %v", err)
			}
			yazilan, err := os.ReadFile(araclar.veriDosyasi)
			if err != nil {
				t.Fatalf("yazılan dosya okunamadı: %v", err)
			}
			if string(yazilan) != ornek.metin {
				t.Fatalf("Yaz baytları değiştirdi: beklenen %q, yazılan %q", ornek.metin, string(yazilan))
			}

			okunan, err := p.Oku(context.Background())
			if err != nil {
				t.Fatalf("Oku başarısız: %v", err)
			}
			if okunan != ornek.metin {
				t.Fatalf("Oku baytları değiştirdi: beklenen %q, okunan %q", ornek.metin, okunan)
			}
		})
	}
}

func TestOrtamAktarilmazVeUTF8Kurulur(t *testing.T) {
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANG", "")
	t.Setenv("LC_CTYPE", "C")
	t.Setenv("YAVER_SIZMA", "1")

	araclar := yeniOrtamliSahtePanoAraclari(t)
	p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

	if err := p.Yaz(context.Background(), "Türkçe şğüöçİ"); err != nil {
		t.Fatalf("Yaz başarısız: %v", err)
	}
	if _, err := p.Oku(context.Background()); err != nil {
		t.Fatalf("Oku başarısız: %v", err)
	}

	denetle := func(ad, dosya string) {
		t.Helper()
		ortam := ortamHaritasiOku(t, dosya)
		beklenen := map[string]string{
			"LANG":     "en_US.UTF-8",
			"LC_CTYPE": "UTF-8",
			"LC_ALL":   "en_US.UTF-8",
		}
		for anahtar, deger := range beklenen {
			if ortam[anahtar] != deger {
				t.Fatalf("%s ortamında %s beklenen %q, gelen %q", ad, anahtar, deger, ortam[anahtar])
			}
		}
		if _, varMi := ortam["YAVER_SIZMA"]; varMi {
			t.Fatalf("%s ortamına servis değişkeni YAVER_SIZMA sızdı", ad)
		}
		izinli := map[string]bool{
			"LANG": true, "LC_CTYPE": true, "LC_ALL": true,
			"PWD": true, "SHLVL": true, "_": true,
		}
		for anahtar := range ortam {
			if !izinli[anahtar] {
				t.Fatalf("%s ortamında beklenmeyen değişken bulundu: %s", ad, anahtar)
			}
		}
	}

	denetle("kopyala", araclar.kopyalaOrtamDosyasi)
	denetle("yapistir", araclar.yapistirOrtamDosya)
}

func TestArgumanlarVePanoAdiIkiliIle(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)

	t.Run("varsayilan_general", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

		if err := p.Yaz(context.Background(), "merhaba"); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if _, err := p.Oku(context.Background()); err != nil {
			t.Fatalf("Oku başarısız: %v", err)
		}

		if arg := satirlariOku(t, araclar.kopyalaArgDosyasi); !slices.Equal(arg, []string{"-pboard", "general"}) {
			t.Fatalf("kopyala argümanları uyuşmadı: %v", arg)
		}
		if arg := satirlariOku(t, araclar.yapistirArgDosyasi); !slices.Equal(arg, []string{"-pboard", "general", "-Prefer", "txt"}) {
			t.Fatalf("yapıştır argümanları uyuşmadı: %v", arg)
		}
	})

	t.Run("font_panosu", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu, PanoAdi("font"))

		if err := p.Yaz(context.Background(), "merhaba"); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if _, err := p.Oku(context.Background()); err != nil {
			t.Fatalf("Oku başarısız: %v", err)
		}

		if arg := satirlariOku(t, araclar.kopyalaArgDosyasi); !slices.Equal(arg, []string{"-pboard", "font"}) {
			t.Fatalf("kopyala argümanları uyuşmadı: %v", arg)
		}
		if arg := satirlariOku(t, araclar.yapistirArgDosyasi); !slices.Equal(arg, []string{"-pboard", "font", "-Prefer", "txt"}) {
			t.Fatalf("yapıştır argümanları uyuşmadı: %v", arg)
		}
	})
}

func TestGecersizPanoAdi(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)
	gecersizler := []string{"genel", "", "font; ls", "-help", "GENERAL", "general "}
	for _, ad := range gecersizler {
		t.Run("ad_"+ad, func(t *testing.T) {
			araclar.sifirla(t)
			p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu, PanoAdi(ad))

			if err := p.Yaz(context.Background(), "deneme"); err == nil {
				t.Fatalf("geçersiz pano adı %q için Yaz hata vermeliydi", ad)
			}
			if _, err := p.Oku(context.Background()); err == nil {
				t.Fatalf("geçersiz pano adı %q için Oku hata vermeliydi", ad)
			}
			if dosyaVarMi(araclar.kopyalaCalisti) || dosyaVarMi(araclar.yapistirCalisti) {
				t.Fatalf("geçersiz pano adı %q ile araç çalışmamalıydı", ad)
			}

			var cagriSayisi atomic.Int32
			pSahte := sahteCalistiriciPano(t, func(_ context.Context, _ Komut) error {
				cagriSayisi.Add(1)
				return nil
			}, PanoAdi(ad))
			if err := pSahte.Yaz(context.Background(), "deneme"); err == nil {
				t.Fatalf("sahte çalıştırıcıyla geçersiz pano adı %q Yaz hatası bekleniyordu", ad)
			}
			if _, err := pSahte.Oku(context.Background()); err == nil {
				t.Fatalf("sahte çalıştırıcıyla geçersiz pano adı %q Oku hatası bekleniyordu", ad)
			}
			if cagriSayisi.Load() != 0 {
				t.Fatalf("geçersiz pano adında çalıştırıcı çağrılmamalıydı, sayı: %d", cagriSayisi.Load())
			}
		})
	}
}

func TestKabuksuzCalisma(t *testing.T) {
	t.Parallel()
	metin := "$(/bin/echo patladi) `/bin/echo patladi` ; ls -la 'tek' \"cift\" $HOME ${PATH}"

	araclar := yeniSahtePanoAraclari(t)
	p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

	if err := p.Yaz(context.Background(), metin); err != nil {
		t.Fatalf("Yaz başarısız: %v", err)
	}
	okunan, err := p.Oku(context.Background())
	if err != nil {
		t.Fatalf("Oku başarısız: %v", err)
	}
	if okunan != metin {
		t.Fatalf("kabuk karakterleri değişti: beklenen %q, gelen %q", metin, okunan)
	}

	var gorulen Komut
	pSahte := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
		gorulen = komut
		return nil
	}, IkiliYollari("/ozel/kopyala", "/ozel/yapistir"))
	if err := pSahte.Yaz(context.Background(), metin); err != nil {
		t.Fatalf("sahte Yaz hatası: %v", err)
	}
	if gorulen.Yol != "/ozel/kopyala" {
		t.Fatalf("çalıştırıcıya kabuk değil doğrudan araç yolu verilmeli, gelen: %q", gorulen.Yol)
	}
	if slices.Contains(gorulen.Argumanlar, "-c") {
		t.Fatalf("kabuk argümanı bulunmamalı: %v", gorulen.Argumanlar)
	}
}

func TestYazSinirlariVeGecersizGirdiler(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)

	t.Run("tam_azami_boyut_ascii", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)
		metin := strings.Repeat("a", AzamiBoyut)

		if err := p.Yaz(context.Background(), metin); err != nil {
			t.Fatalf("tam AzamiBoyut ASCII yazılabilmeliydi: %v", err)
		}
		yazilan, err := os.ReadFile(araclar.veriDosyasi)
		if err != nil {
			t.Fatalf("dosya okunamadı: %v", err)
		}
		if len(yazilan) != AzamiBoyut || string(yazilan) != metin {
			t.Fatalf("yazılan uzunluk uyuşmadı: %d", len(yazilan))
		}
	})

	t.Run("tam_azami_boyut_cok_baytli", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)
		// "ç" UTF-8'de 2 bayttır; AzamiBoyut/2 tekrarı tam AzamiBoyut bayt eder.
		metin := strings.Repeat("ç", AzamiBoyut/2)
		if len(metin) != AzamiBoyut {
			t.Fatalf("test verisi uzunluğu %d, beklenen %d", len(metin), AzamiBoyut)
		}

		if err := p.Yaz(context.Background(), metin); err != nil {
			t.Fatalf("tam AzamiBoyut çok baytlı metin yazılabilmeliydi: %v", err)
		}
		yazilan, err := os.ReadFile(araclar.veriDosyasi)
		if err != nil {
			t.Fatalf("dosya okunamadı: %v", err)
		}
		if string(yazilan) != metin {
			t.Fatalf("çok baytlı metin birebir yazılmadı")
		}
	})

	hataliDurumlar := []struct {
		ad       string
		metin    string
		beklenen error
	}{
		{ad: "bos", metin: "", beklenen: ErrBos},
		{ad: "bir_fazla_ascii", metin: strings.Repeat("a", AzamiBoyut+1), beklenen: ErrCokBuyuk},
		{ad: "iki_fazla_cok_baytli", metin: strings.Repeat("ç", AzamiBoyut/2+1), beklenen: ErrCokBuyuk},
		{ad: "nul_bayti", metin: "merhaba\x00dunya", beklenen: ErrMetinDegil},
		{ad: "yalniz_nul", metin: "\x00", beklenen: ErrMetinDegil},
		{ad: "gecersiz_utf8", metin: "merhaba\xffdunya", beklenen: ErrMetinDegil},
		{ad: "tasma_utf8den_once", metin: strings.Repeat("a", AzamiBoyut) + "\xff", beklenen: ErrCokBuyuk},
	}

	for _, durum := range hataliDurumlar {
		t.Run(durum.ad, func(t *testing.T) {
			araclar.sifirla(t)
			p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

			err := p.Yaz(context.Background(), durum.metin)
			if !errors.Is(err, durum.beklenen) {
				t.Fatalf("beklenen hata %v, gelen: %v", durum.beklenen, err)
			}
			if dosyaVarMi(araclar.kopyalaCalisti) {
				t.Fatalf("geçersiz Yaz girdisinde araç çalışmamalıydı")
			}
		})
	}
}

func TestOkuSinirlariVeOzelDurumlar(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)

	t.Run("tam_azami_boyut", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)
		beklenen := strings.Repeat("z", AzamiBoyut)
		if err := os.WriteFile(araclar.veriDosyasi, []byte(beklenen), 0o600); err != nil {
			t.Fatalf("veri dosyası yazılamadı: %v", err)
		}

		okunan, err := p.Oku(context.Background())
		if err != nil {
			t.Fatalf("tam AzamiBoyut okunabilmeliydi: %v", err)
		}
		if len(okunan) != AzamiBoyut || okunan != beklenen {
			t.Fatalf("okunan veri uyuşmadı: uzunluk %d", len(okunan))
		}
	})

	t.Run("bir_bayt_tasma", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)
		if err := os.WriteFile(araclar.veriDosyasi, []byte(strings.Repeat("z", AzamiBoyut+1)), 0o600); err != nil {
			t.Fatalf("veri dosyası yazılamadı: %v", err)
		}

		okunan, err := p.Oku(context.Background())
		if !errors.Is(err, ErrCokBuyuk) {
			t.Fatalf("ErrCokBuyuk bekleniyordu, gelen: %v", err)
		}
		if okunan != "" {
			t.Fatalf("taşmada boş dizgi dönmeli, gelen uzunluk: %d", len(okunan))
		}
	})

	t.Run("bos_cikti", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

		okunan, err := p.Oku(context.Background())
		if !errors.Is(err, ErrBos) {
			t.Fatalf("ErrBos bekleniyordu, gelen: %v", err)
		}
		if okunan != "" {
			t.Fatalf("boş çıktıda boş dizgi dönmeli, gelen: %q", okunan)
		}
	})

	t.Run("gecersiz_utf8", func(t *testing.T) {
		araclar.sifirla(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)
		if err := os.WriteFile(araclar.veriDosyasi, []byte("merhaba\xffdunya"), 0o600); err != nil {
			t.Fatalf("veri dosyası yazılamadı: %v", err)
		}

		okunan, err := p.Oku(context.Background())
		if !errors.Is(err, ErrMetinDegil) {
			t.Fatalf("ErrMetinDegil bekleniyordu, gelen: %v", err)
		}
		if okunan != "" {
			t.Fatalf("geçersiz UTF-8'de boş dizgi dönmeli, gelen: %q", okunan)
		}
	})

	t.Run("kismi_cikti_ve_hata_kodu", func(t *testing.T) {
		dizin := t.TempDir()
		kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
		yapistir := sahteBetikYaz(t, dizin, "yapistir", "printf 'kismi metin'\nexit 3")
		p := sahteIkiliPano(t, kopyala, yapistir)

		okunan, err := p.Oku(context.Background())
		if err == nil {
			t.Fatalf("çıkış kodu 3 için hata bekleniyordu")
		}
		if okunan != "" {
			t.Fatalf("hata varken kısmi çıktı dönmemeli, gelen: %q", okunan)
		}
		if !strings.Contains(err.Error(), "3") {
			t.Fatalf("hata metni çıkış kodunu (3) içermeli, gelen: %v", err)
		}
		hataSizintiDenetle(t, err, "kismi metin")
	})

	t.Run("tasma_calistirici_hatasindan_once_gelir", func(t *testing.T) {
		p := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
			parca := []byte(strings.Repeat("x", AzamiBoyut+1))
			_, _ = komut.Cikti.Write(parca)
			return errors.New("süreç sinyalle öldürüldü")
		})

		okunan, err := p.Oku(context.Background())
		if !errors.Is(err, ErrCokBuyuk) {
			t.Fatalf("taşma çalıştırıcı hatasından önce gelmeliydi, gelen: %v", err)
		}
		if okunan != "" {
			t.Fatalf("boş dizgi bekleniyordu, gelen uzunluk: %d", len(okunan))
		}
	})

	t.Run("sonsuz_ciktida_bellek_sinirli", func(t *testing.T) {
		var kabulEdilen int64
		var yazmaHatasiGordu bool

		p := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
			parca := []byte(strings.Repeat("b", 32*1024))
			for range 1000 {
				n, err := komut.Cikti.Write(parca)
				kabulEdilen += int64(n)
				if err != nil {
					yazmaHatasiGordu = true
					return err
				}
			}
			return nil
		})

		_, err := p.Oku(context.Background())
		if !errors.Is(err, ErrCokBuyuk) {
			t.Fatalf("ErrCokBuyuk bekleniyordu, gelen: %v", err)
		}
		if !yazmaHatasiGordu {
			t.Fatalf("sınırlı yazıcı taşmada hata döndürmeliydi")
		}
		if kabulEdilen > AzamiBoyut {
			t.Fatalf("kabul edilen bayt sınırı aştı: %d > %d", kabulEdilen, AzamiBoyut)
		}
	})
}

func TestEszamanlilik(t *testing.T) {
	t.Parallel()
	t.Run("sahte_calistirici_en_cok_bir_aktif", func(t *testing.T) {
		var aktif atomic.Int32
		var azami atomic.Int32

		p := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
			mevcut := aktif.Add(1)
			for {
				eski := azami.Load()
				if mevcut <= eski || azami.CompareAndSwap(eski, mevcut) {
					break
				}
			}
			for range 50 {
				runtime.Gosched()
			}
			if komut.Cikti != nil {
				_, _ = io.WriteString(komut.Cikti, "ok")
			}
			aktif.Add(-1)
			return nil
		})

		const adet = 20
		basla := make(chan struct{})
		var wg sync.WaitGroup
		hatalar := make(chan error, adet)

		for i := range adet {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-basla
				if idx%2 == 0 {
					hatalar <- p.Yaz(context.Background(), "metin")
				} else {
					_, err := p.Oku(context.Background())
					hatalar <- err
				}
			}(i)
		}
		close(basla)
		wg.Wait()
		close(hatalar)

		for err := range hatalar {
			if err != nil {
				t.Fatalf("eşzamanlı çağrı başarısız: %v", err)
			}
		}
		if enCok := azami.Load(); enCok != 1 {
			t.Fatalf("aynı anda en çok 1 araç çalışmalıydı, gözlenen: %d", enCok)
		}
	})

	t.Run("sahte_ikili_tam_metin_korunur", func(t *testing.T) {
		araclar := yeniSahtePanoAraclari(t)
		p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

		const adet = 8
		adaylar := make([]string, adet)
		for i := range adet {
			harf := string(rune('A' + i))
			adaylar[i] = strings.Repeat(harf, 64*1024)
		}

		basla := make(chan struct{})
		var wg sync.WaitGroup
		hatalar := make(chan error, adet)
		for _, metin := range adaylar {
			wg.Add(1)
			go func(m string) {
				defer wg.Done()
				<-basla
				hatalar <- p.Yaz(context.Background(), m)
			}(metin)
		}
		close(basla)
		wg.Wait()
		close(hatalar)

		for err := range hatalar {
			if err != nil {
				t.Fatalf("eşzamanlı Yaz başarısız: %v", err)
			}
		}

		sonVeri, err := os.ReadFile(araclar.veriDosyasi)
		if err != nil {
			t.Fatalf("veri dosyası okunamadı: %v", err)
		}
		if !slices.Contains(adaylar, string(sonVeri)) {
			t.Fatalf("eşzamanlı Yaz sonrası dosyada tek bir tam metin yok (uzunluk: %d)", len(sonVeri))
		}
	})
}

func TestKilitBeklerkenIptalVeZamanAsimi(t *testing.T) {
	t.Parallel()
	t.Run("cagiran_iptali", func(t *testing.T) {
		basladi := make(chan struct{})
		bitir := make(chan struct{})
		var cagriSayisi atomic.Int32

		p := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
			cagriSayisi.Add(1)
			close(basladi)
			<-bitir
			if komut.Cikti != nil {
				_, _ = io.WriteString(komut.Cikti, "ok")
			}
			return nil
		}, ZamanAsimi(5*time.Second))

		ilkSonuc := make(chan error, 1)
		go func() {
			_, err := p.Oku(context.Background())
			ilkSonuc <- err
		}()
		<-basladi

		ikinciCtx, ikinciIptal := context.WithCancel(context.Background())
		ikinciSonuc := make(chan error, 1)
		go func() {
			ikinciSonuc <- p.Yaz(ikinciCtx, "bekleyen")
		}()

		// İkinci goroutine kilide girdikten sonra bağlam iptal edilir;
		// sync.Mutex kullanılsaydı bitir kapanmadan dönemezdi.
		zamanlayici := time.AfterFunc(30*time.Millisecond, ikinciIptal)
		defer zamanlayici.Stop()

		select {
		case err := <-ikinciSonuc:
			if !errors.Is(err, context.Canceled) {
				close(bitir)
				t.Fatalf("context.Canceled bekleniyordu, gelen: %v", err)
			}
		case <-time.After(2 * time.Second):
			close(bitir)
			t.Fatalf("kilit beklerken iptal edilen çağrı zamanında dönmedi")
		}

		if cagriSayisi.Load() != 1 {
			close(bitir)
			t.Fatalf("araç yalnızca 1 kez çalışmalıydı, sayı: %d", cagriSayisi.Load())
		}

		close(bitir)
		if err := <-ilkSonuc; err != nil {
			t.Fatalf("ilk çağrı başarısız: %v", err)
		}
	})

	t.Run("kilit_beklemesi_zaman_asimina_dahil", func(t *testing.T) {
		basladi := make(chan struct{})
		bitir := make(chan struct{})
		var cagriSayisi atomic.Int32

		p := sahteCalistiriciPano(t, func(_ context.Context, komut Komut) error {
			cagriSayisi.Add(1)
			close(basladi)
			<-bitir
			if komut.Cikti != nil {
				_, _ = io.WriteString(komut.Cikti, "ok")
			}
			return nil
		}, ZamanAsimi(80*time.Millisecond))

		ilkSonuc := make(chan error, 1)
		go func() {
			_, err := p.Oku(context.Background())
			ilkSonuc <- err
		}()
		<-basladi

		ikinciSonuc := make(chan error, 1)
		go func() {
			ikinciSonuc <- p.Yaz(context.Background(), "bekleyen")
		}()

		select {
		case err := <-ikinciSonuc:
			if !errors.Is(err, context.DeadlineExceeded) {
				close(bitir)
				t.Fatalf("context.DeadlineExceeded bekleniyordu, gelen: %v", err)
			}
		case <-time.After(2 * time.Second):
			close(bitir)
			t.Fatalf("kilit beklemesi ZamanAsimi ile sonlanmadı")
		}

		if cagriSayisi.Load() != 1 {
			close(bitir)
			t.Fatalf("araç yalnızca 1 kez çalışmalıydı, sayı: %d", cagriSayisi.Load())
		}

		close(bitir)
		<-ilkSonuc
	})
}

func TestHataMetinlerindeIcerikVeYolYok(t *testing.T) {
	t.Parallel()
	const (
		icerikIsaret = "GIZLI_PANO_ICERIGI_9X7K2M"
		stderrIsaret = "GIZLI_STDERR_METNI_8Q4W1"
		yolIsaret    = "ozel_ikili_yolu_77"
		panoIsaret   = "GIZLI_PANO_ADI_55"
	)

	dizin := t.TempDir()

	// Yaz hatası: betik stdin'i ve özel stderr işaretini stderr'e basıp 1 ile çıkar.
	kopyala := sahteBetikYaz(t, dizin, "kopyala_"+yolIsaret, `
/bin/cat >&2
printf '%s\n' '`+stderrIsaret+`' >&2
exit 1
`)
	// Oku hatası: betik gizli işareti stdout ve stderr'e basıp 1 ile çıkar.
	yapistir := sahteBetikYaz(t, dizin, "yapistir_"+yolIsaret, `
printf '%s' '`+icerikIsaret+`'
printf '%s\n' '`+stderrIsaret+`' >&2
exit 1
`)

	p := sahteIkiliPano(t, kopyala, yapistir)

	err := p.Yaz(context.Background(), "parola: "+icerikIsaret)
	hataSizintiDenetle(t, err, icerikIsaret, stderrIsaret, yolIsaret, kopyala)

	okunan, err := p.Oku(context.Background())
	if okunan != "" {
		t.Fatalf("hatalı Oku boş dizgi dönmeliydi")
	}
	hataSizintiDenetle(t, err, icerikIsaret, stderrIsaret, yolIsaret, yapistir)

	// Geçersiz UTF-8 ve taşma durumlarında içerik sızmamalı.
	araclar := yeniSahtePanoAraclari(t)
	pVeri := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

	if err := os.WriteFile(araclar.veriDosyasi, []byte(icerikIsaret+"\xff"), 0o600); err != nil {
		t.Fatalf("veri yazılamadı: %v", err)
	}
	_, err = pVeri.Oku(context.Background())
	if !errors.Is(err, ErrMetinDegil) {
		t.Fatalf("ErrMetinDegil bekleniyordu, gelen: %v", err)
	}
	hataSizintiDenetle(t, err, icerikIsaret, araclar.yapistirYolu)

	tasanVeri := icerikIsaret + strings.Repeat("a", AzamiBoyut)
	if err := os.WriteFile(araclar.veriDosyasi, []byte(tasanVeri), 0o600); err != nil {
		t.Fatalf("veri yazılamadı: %v", err)
	}
	_, err = pVeri.Oku(context.Background())
	if !errors.Is(err, ErrCokBuyuk) {
		t.Fatalf("ErrCokBuyuk bekleniyordu, gelen: %v", err)
	}
	hataSizintiDenetle(t, err, icerikIsaret, araclar.yapistirYolu)

	// Yaz giriş denetimlerinde de içerik sızmamalı.
	hataSizintiDenetle(t, pVeri.Yaz(context.Background(), icerikIsaret+"\x00"), icerikIsaret)
	hataSizintiDenetle(t, pVeri.Yaz(context.Background(), icerikIsaret+"\xff"), icerikIsaret)
	hataSizintiDenetle(t, pVeri.Yaz(context.Background(), tasanVeri), icerikIsaret)

	// Olmayan ve izinsiz araç yollarında dosya yolu sızmamalı.
	olmayan := filepath.Join(dizin, "olmayan_"+yolIsaret)
	izinsiz := filepath.Join(dizin, "izinsiz_"+yolIsaret)
	if err := os.WriteFile(izinsiz, []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatalf("izinsiz dosya yazılamadı: %v", err)
	}
	pYok := sahteIkiliPano(t, olmayan, izinsiz)
	err = pYok.Yaz(context.Background(), "deneme")
	if !errors.Is(err, ErrAracYok) {
		t.Fatalf("ErrAracYok bekleniyordu, gelen: %v", err)
	}
	hataSizintiDenetle(t, err, olmayan, yolIsaret)

	_, err = pYok.Oku(context.Background())
	if !errors.Is(err, ErrAracYok) {
		t.Fatalf("ErrAracYok bekleniyordu, gelen: %v", err)
	}
	hataSizintiDenetle(t, err, izinsiz, yolIsaret)

	// Geçersiz pano adı hataya sızmamalı.
	pGecersiz := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu, PanoAdi(panoIsaret))
	hataSizintiDenetle(t, pGecersiz.Yaz(context.Background(), "deneme"), panoIsaret)
	_, err = pGecersiz.Oku(context.Background())
	hataSizintiDenetle(t, err, panoIsaret)
}

// Kullanilabilir araç çalıştırmadan yanıtlar; eksik ya da çalıştırılamayan araçta ve
// tanınmayan pano adında "hayır" der.
func TestKullanilabilir(t *testing.T) {
	dizin := t.TempDir()
	kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
	yapistir := sahteBetikYaz(t, dizin, "yapistir", "exit 0")
	calismaz := filepath.Join(dizin, "calismaz")
	if err := os.WriteFile(calismaz, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ornekler := []struct {
		ad                string
		kopyala, yapistir string
		pano              string
		beklenen          bool
	}{
		{"ikisi de yerinde", kopyala, yapistir, "find", true},
		{"yapistir yok", kopyala, filepath.Join(dizin, "yok"), "find", false},
		{"kopyala calistirilamaz", calismaz, yapistir, "find", false},
		{"arac yerine klasor", dizin, yapistir, "find", false},
		{"taninmayan pano", kopyala, yapistir, "baska", false},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			calisti := false
			p := sahteIkiliPano(t, o.kopyala, o.yapistir, PanoAdi(o.pano), CalistiriciIle(func(context.Context, Komut) error {
				calisti = true
				return nil
			}))
			if p.Kullanilabilir() != o.beklenen {
				t.Fatalf("beklenen %v", o.beklenen)
			}
			if calisti {
				t.Fatal("araç çalıştırılmamalıydı")
			}
		})
	}
	if !AdGecerli("general") || AdGecerli("") || AdGecerli("General") {
		t.Fatal("pano adı denetimi yalnızca bilinen adları geçirmeli")
	}
}
