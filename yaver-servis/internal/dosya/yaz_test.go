package dosya

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestYazGecersizAdlarVeKacis(t *testing.T) {
	t.Parallel()

	temel := t.TempDir()
	dosyaYazHam(t, filepath.Join(temel, "sir.txt"), "dokunma")
	kok := filepath.Join(temel, "Yaver")
	k, err := Ac(kok)
	if err != nil {
		t.Fatal(err)
	}

	gecersizler := []string{
		"", ".", "..", "../yeni.txt", "a/b", "/a", `a\b`, ".gizli",
		"a\x00b", "a\nb", "a\rb", "a\x7fb", "a\u0085b", "a\u202eb",
		"a\u2066b", "a\u200bb", "a\ufeffb", "a\u2028b", "a\xffb",
		strings.Repeat("a", 256), strings.Repeat("ş", 128),
		"a.", "a ", "a\u00a0",
	}

	for _, ad := range gecersizler {
		sayac := &sayacliOkuyucu{kaynak: strings.NewReader("okunmamali")}
		if _, err := k.Yaz(ad, sayac); !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("Yaz(%q) beklenen ErrAdGecersiz, gelen: %v", ad, err)
		}
		if sayac.okunan != 0 {
			t.Errorf("Yaz(%q) geçersiz adda kaynaktan %d bayt okudu", ad, sayac.okunan)
		}
	}

	if got := dizinGirdileri(t, kok); len(got) != 0 {
		t.Fatalf("kök klasör değişmemeliydi: %v", got)
	}
	ustGirdiler := dizinGirdileri(t, temel)
	if len(ustGirdiler) != 2 {
		t.Fatalf("üst klasör değişmemeliydi: %v", ustGirdiler)
	}
	if got := string(dosyaOkuHam(t, filepath.Join(temel, "sir.txt"))); got != "dokunma" {
		t.Fatalf("üst klasördeki dosya değişti: %q", got)
	}
}

func TestYazAyniAdCakismalariVeBosDosya(t *testing.T) {
	t.Parallel()

	k, kok := testKlasorAc(t)

	// Boş dosya geçerlidir
	bosBilgi, err := k.Yaz("bos.txt", bytes.NewReader(nil))
	if err != nil {
		t.Fatalf("boş dosya Yaz başarısız: %v", err)
	}
	if bosBilgi.Ad != "bos.txt" || bosBilgi.Boyut != 0 {
		t.Fatalf("boş dosya bilgisi yanlış: %+v", bosBilgi)
	}
	if len(dosyaOkuHam(t, filepath.Join(kok, "bos.txt"))) != 0 {
		t.Fatal("boş dosya içeriği boş olmalıydı")
	}

	// Aynı ada 3 kez yazma: ilk dosya değişmez, (2) ve (3) oluşur
	b1, err := k.Yaz("rapor.pdf", strings.NewReader("v1"))
	if err != nil || b1.Ad != "rapor.pdf" {
		t.Fatalf("1. Yaz: (%+v, %v)", b1, err)
	}
	b2, err := k.Yaz("rapor.pdf", strings.NewReader("v2"))
	if err != nil || b2.Ad != "rapor (2).pdf" {
		t.Fatalf("2. Yaz: (%+v, %v)", b2, err)
	}
	b3, err := k.Yaz("rapor.pdf", strings.NewReader("v3"))
	if err != nil || b3.Ad != "rapor (3).pdf" {
		t.Fatalf("3. Yaz: (%+v, %v)", b3, err)
	}
	if string(dosyaOkuHam(t, filepath.Join(kok, "rapor.pdf"))) != "v1" ||
		string(dosyaOkuHam(t, filepath.Join(kok, "rapor (2).pdf"))) != "v2" ||
		string(dosyaOkuHam(t, filepath.Join(kok, "rapor (3).pdf"))) != "v3" {
		t.Fatal("çakışma sonrası içerikler bozuldu")
	}

	// Uzantısız, çift uzantılı, boşluklu uzantı, 255 bayt ASCII ve çok baytlı
	ornekler := []struct {
		ilk      string
		beklenen string
	}{
		{"README", "README (2)"},
		{"arsiv.tar.gz", "arsiv (2).tar.gz"},
		{"rapor.v1.pdf", "rapor.v1 (2).pdf"},
		{"Dr. Ahmet notları", "Dr. Ahmet notları (2)"},
		{strings.Repeat("a", 251) + ".txt", strings.Repeat("a", 247) + " (2).txt"},
		{strings.Repeat("ş", 125) + "a.txt", strings.Repeat("ş", 123) + " (2).txt"},
	}
	for _, o := range ornekler {
		if _, err := k.Yaz(o.ilk, strings.NewReader("ilk")); err != nil {
			t.Fatalf("Yaz(%q) ilk başarısız: %v", o.ilk, err)
		}
		ikinci, err := k.Yaz(o.ilk, strings.NewReader("ikinci"))
		if err != nil {
			t.Fatalf("Yaz(%q) ikinci başarısız: %v", o.ilk, err)
		}
		if ikinci.Ad != o.beklenen {
			t.Errorf("Yaz(%q) çakışma adı beklenen %q, gelen %q", o.ilk, o.beklenen, ikinci.Ad)
		}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, o.ilk))); got != "ilk" {
			t.Errorf("%q ilk içerik değişti: %q", o.ilk, got)
		}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, ikinci.Ad))); got != "ikinci" {
			t.Errorf("%q ikinci içerik yanlış: %q", ikinci.Ad, got)
		}
	}

	// Hedef ad bir klasörse üstüne yazmaz, (2) olur
	if err := os.Mkdir(filepath.Join(kok, "klasor-ad"), 0o700); err != nil {
		t.Fatal(err)
	}
	kBilgi, err := k.Yaz("klasor-ad", strings.NewReader("dosya"))
	if err != nil {
		t.Fatalf("klasör çakışması Yaz başarısız: %v", err)
	}
	if kBilgi.Ad != "klasor-ad (2)" {
		t.Fatalf("beklenen %q, gelen %q", "klasor-ad (2)", kBilgi.Ad)
	}

	// Başarılı yazımlardan sonra hiç geçici dosya kalmamış olmalı
	for _, ad := range dizinGirdileri(t, kok) {
		if strings.HasPrefix(ad, ".yaver-yukleme-") {
			t.Errorf("başarı sonrası geçici dosya kalmış: %q", ad)
		}
	}
}

func TestYazHarfVeUnicodeIkizleri(t *testing.T) {
	t.Parallel()

	k, kok := testKlasorAc(t)

	// Büyük-küçük harf ikizi: A.txt / a.txt
	b1, err := k.Yaz("A.txt", strings.NewReader("buyuk"))
	if err != nil {
		t.Fatal(err)
	}
	b2, err := k.Yaz("a.txt", strings.NewReader("kucuk"))
	if err != nil {
		t.Fatal(err)
	}
	if b2.Ad != "a.txt" && b2.Ad != "a (2).txt" {
		t.Fatalf("beklenmeyen ikinci ad: %q", b2.Ad)
	}
	if got := string(dosyaOkuHam(t, filepath.Join(kok, b1.Ad))); got != "buyuk" {
		t.Fatalf("A.txt içeriği kayboldu: %q", got)
	}
	if got := string(dosyaOkuHam(t, filepath.Join(kok, b2.Ad))); got != "kucuk" {
		t.Fatalf("%q içeriği yanlış: %q", b2.Ad, got)
	}

	// NFC / NFD ikizi: "ç.txt" (U+00E7) ve "c\u0327.txt"
	nfc := "\u00e7.txt"
	nfd := "c\u0327.txt"
	u1, err := k.Yaz(nfc, strings.NewReader("nfc-veri"))
	if err != nil {
		t.Fatal(err)
	}
	u2, err := k.Yaz(nfd, strings.NewReader("nfd-veri"))
	if err != nil {
		t.Fatal(err)
	}
	if u2.Ad != nfd && u2.Ad != "c\u0327 (2).txt" {
		t.Fatalf("beklenmeyen NFD ikinci ad: %q", u2.Ad)
	}
	if got := string(dosyaOkuHam(t, filepath.Join(kok, u1.Ad))); got != "nfc-veri" {
		t.Fatalf("NFC içeriği kayboldu: %q", got)
	}
	if got := string(dosyaOkuHam(t, filepath.Join(kok, u2.Ad))); got != "nfd-veri" {
		t.Fatalf("NFD içeriği yanlış: %q", got)
	}
}

func TestYazEszamanli20Yukleme(t *testing.T) {
	t.Parallel()

	k, kok := testKlasorAc(t)
	const adet = 20

	basla := make(chan struct{})
	var wg sync.WaitGroup
	sonuclar := make([]struct {
		ad     string
		icerik string
		err    error
	}, adet)

	for i := range adet {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			icerik := fmt.Sprintf("yukleme-%02d", idx)
			<-basla
			bilgi, err := k.Yaz("ortak.txt", strings.NewReader(icerik))
			sonuclar[idx].ad = bilgi.Ad
			sonuclar[idx].icerik = icerik
			sonuclar[idx].err = err
		}(i)
	}
	close(basla)
	wg.Wait()

	gorulen := make(map[string]struct{}, adet)
	for i, s := range sonuclar {
		if s.err != nil {
			t.Fatalf("goroutine %d hata: %v", i, s.err)
		}
		if _, varMi := gorulen[s.ad]; varMi {
			t.Fatalf("yinelenen ad: %q", s.ad)
		}
		gorulen[s.ad] = struct{}{}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, s.ad))); got != s.icerik {
			t.Errorf("%q içeriği beklenen %q, gelen %q", s.ad, s.icerik, got)
		}
	}
	if len(dizinGirdileri(t, kok)) != adet {
		t.Fatalf("klasörde tam %d dosya olmalıydı, gelen: %v", adet, dizinGirdileri(t, kok))
	}
}

func TestYazYaridaKesilenYuklemelerVeGeciciDurumu(t *testing.T) {
	t.Parallel()

	t.Run("kaynak okunurken geçici 0600 ve asıl ad henüz yok", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		okuyucu := &beklemeliOkuyucu{
			ilkParca:  []byte("ilk-parca-"),
			sonParca:  []byte("son-parca"),
			ilkOkundu: make(chan struct{}),
			devamEt:   make(chan struct{}),
		}

		bitti := make(chan error, 1)
		go func() {
			_, err := k.Yaz("son.txt", okuyucu)
			bitti <- err
		}()

		<-okuyucu.ilkOkundu
		girdiler := dizinGirdileri(t, kok)
		if len(girdiler) != 1 {
			close(okuyucu.devamEt)
			t.Fatalf("yükleme sürerken tam 1 geçici dosya olmalıydı: %v", girdiler)
		}
		gecici := girdiler[0]
		const onEk = ".yaver-yukleme-"
		gecerliGecici := len(gecici) == len(onEk)+32 && strings.HasPrefix(gecici, onEk)
		for i := len(onEk); gecerliGecici && i < len(gecici); i++ {
			c := gecici[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				gecerliGecici = false
			}
		}
		if !gecerliGecici {
			close(okuyucu.devamEt)
			t.Fatalf("geçici ad kalıba uymuyor: %q", gecici)
		}
		fi, err := os.Lstat(filepath.Join(kok, gecici))
		if err != nil {
			close(okuyucu.devamEt)
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			close(okuyucu.devamEt)
			t.Fatalf("geçici dosya izni 0600 olmalıydı, gelen %04o", fi.Mode().Perm())
		}
		if _, err := os.Lstat(filepath.Join(kok, "son.txt")); !errors.Is(err, os.ErrNotExist) {
			close(okuyucu.devamEt)
			t.Fatalf("asıl ad henüz görünmemeliydi: %v", err)
		}

		close(okuyucu.devamEt)
		if err := <-bitti; err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		sonGirdiler := dizinGirdileri(t, kok)
		if len(sonGirdiler) != 1 || sonGirdiler[0] != "son.txt" {
			t.Fatalf("bitişte yalnızca son.txt kalmalıydı: %v", sonGirdiler)
		}
	})

	t.Run("birkaç KB sonrası kaynak hatası ve ErrUnexpectedEOF", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		_, err1 := k.Yaz("yarim.bin", &hataVerenOkuyucu{
			veri: bytes.Repeat([]byte("a"), 4096),
			hata: io.ErrUnexpectedEOF,
		})
		if !errors.Is(err1, io.ErrUnexpectedEOF) {
			t.Fatalf("io.ErrUnexpectedEOF beklenirdi, gelen: %v", err1)
		}
		if got := dizinGirdileri(t, kok); len(got) != 0 {
			t.Fatalf("hata sonrası klasör tamamen boş olmalıydı: %v", got)
		}

		// Disk hatasından ayırt edilebilir metin denetimi
		k.yaziciSar = func(w io.Writer) io.Writer {
			return &hataVerenYazici{alt: w, kalanBayt: 1024, hata: syscall.ENOSPC}
		}
		_, err2 := k.Yaz("dolu.bin", bytes.NewReader(bytes.Repeat([]byte("b"), 4096)))
		if !errors.Is(err2, syscall.ENOSPC) {
			t.Fatalf("ENOSPC beklenirdi, gelen: %v", err2)
		}
		if got := dizinGirdileri(t, kok); len(got) != 0 {
			t.Fatalf("ENOSPC sonrası klasör tamamen boş olmalıydı: %v", got)
		}
		if err1.Error() == err2.Error() || !strings.Contains(err1.Error(), "kaynak") || !strings.Contains(err2.Error(), "yazılamadı") {
			t.Errorf("kaynak ve disk hata metinleri ayırt edilebilir olmalı: kaynak=%q disk=%q", err1, err2)
		}
	})

	t.Run("panic atan okuyucu geçiciyi bırakmaz", func(t *testing.T) {
		k, kok := testKlasorAc(t)
		panikGeldi := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					panikGeldi = true
				}
			}()
			_, _ = k.Yaz("panik.txt", &panikOkuyucu{})
		}()
		if !panikGeldi {
			t.Fatal("okuyucu paniği yayılmalıydı")
		}
		if got := dizinGirdileri(t, kok); len(got) != 0 {
			t.Fatalf("panic sonrası klasör tamamen boş olmalıydı: %v", got)
		}
	})
}

func TestYazBoyutSiniri(t *testing.T) {
	t.Parallel()

	k, kok := testKlasorAc(t, SinirIle(1000))

	// Tam 1000 bayt geçer
	bilgi, err := k.Yaz("tam.bin", bytes.NewReader(bytes.Repeat([]byte("z"), 1000)))
	if err != nil {
		t.Fatalf("tam sınırda Yaz başarısız: %v", err)
	}
	if bilgi.Boyut != 1000 {
		t.Fatalf("beklenen boyut 1000, gelen %d", bilgi.Boyut)
	}
	if err := os.Remove(filepath.Join(kok, bilgi.Ad)); err != nil {
		t.Fatal(err)
	}

	// 1001 bayt ErrCokBuyuk ve iz kalmaz
	if _, err := k.Yaz("fazla.bin", bytes.NewReader(bytes.Repeat([]byte("z"), 1001))); !errors.Is(err, ErrCokBuyuk) {
		t.Fatalf("1001 bayt için ErrCokBuyuk beklenirdi, gelen: %v", err)
	}
	if got := dizinGirdileri(t, kok); len(got) != 0 {
		t.Fatalf("ErrCokBuyuk sonrası iz kalmamalıydı: %v", got)
	}

	// Sonsuz kaynakta sınırdan en çok makul bir tampon kadar fazlası okunur
	sonsuz := &sonsuzOkuyucu{}
	if _, err := k.Yaz("sonsuz.bin", sonsuz); !errors.Is(err, ErrCokBuyuk) {
		t.Fatalf("sonsuz kaynak için ErrCokBuyuk beklenirdi, gelen: %v", err)
	}
	if sonsuz.okunan > 1000+64*1024 {
		t.Fatalf("sonsuz kaynaktan aşırı okundu: %d bayt", sonsuz.okunan)
	}
	if got := dizinGirdileri(t, kok); len(got) != 0 {
		t.Fatalf("sonsuz kaynak sonrası iz kalmamalıydı: %v", got)
	}

	// Boyutu hakkında yalan söyleyen kaynak
	yalanci := &yalanciOkuyucu{ic: bytes.NewReader(bytes.Repeat([]byte("y"), 1001))}
	if _, err := k.Yaz("yalanci.bin", yalanci); !errors.Is(err, ErrCokBuyuk) {
		t.Fatalf("yalancı kaynak için ErrCokBuyuk beklenirdi, gelen: %v", err)
	}
	if got := dizinGirdileri(t, kok); len(got) != 0 {
		t.Fatalf("yalancı kaynak sonrası iz kalmamalıydı: %v", got)
	}

	// SinirIle genişletemez
	kGenis, _ := testKlasorAc(t, SinirIle(AzamiBoyut+100))
	if kGenis.azamiBoyut != AzamiBoyut {
		t.Errorf("SinirIle(AzamiBoyut+100) sınırı genişletti: %d", kGenis.azamiBoyut)
	}
	kSifir, _ := testKlasorAc(t, SinirIle(0))
	if kSifir.azamiBoyut != AzamiBoyut {
		t.Errorf("SinirIle(0) AzamiBoyut kalmalıydı: %d", kSifir.azamiBoyut)
	}
	kEksi, _ := testKlasorAc(t, SinirIle(-5))
	if kEksi.azamiBoyut != AzamiBoyut {
		t.Errorf("SinirIle(-5) AzamiBoyut kalmalıydı: %d", kEksi.azamiBoyut)
	}
	kCift, _ := testKlasorAc(t, SinirIle(500), SinirIle(2000))
	if kCift.azamiBoyut != 500 {
		t.Errorf("ikinci SinirIle daraltılmış sınırı genişletti: %d", kCift.azamiBoyut)
	}
	if _, err := kCift.Yaz("sinir-501.bin", bytes.NewReader(bytes.Repeat([]byte("a"), 501))); !errors.Is(err, ErrCokBuyuk) {
		t.Errorf("500 sınırında 501 bayt ErrCokBuyuk dönmeliydi, gelen: %v", err)
	}
}

func TestYazYuklemeSurerkenKokTasiniyor(t *testing.T) {
	t.Parallel()

	// Taşınan klasöre bağ konması ayrı bir durumdur: kök yolu aynı klasöre çıkar,
	// ama kökün kendisi artık bağdır.
	for _, ad := range []string{"yeni-kok-yok", "yeni-kok-var", "tasinana-bag"} {
		yeniKokOlustur := ad == "yeni-kok-var"
		t.Run(ad, func(t *testing.T) {
			temel := t.TempDir()
			kok := filepath.Join(temel, "Yaver")
			tasindi := filepath.Join(temel, "Yaver-tasindi")

			k, err := Ac(kok)
			if err != nil {
				t.Fatal(err)
			}

			okuyucu := &beklemeliOkuyucu{
				ilkParca:  []byte("parca1"),
				sonParca:  []byte("parca2"),
				ilkOkundu: make(chan struct{}),
				devamEt:   make(chan struct{}),
			}

			bitti := make(chan error, 1)
			go func() {
				_, err := k.Yaz("kayip.txt", okuyucu)
				bitti <- err
			}()

			<-okuyucu.ilkOkundu
			if err := os.Rename(kok, tasindi); err != nil {
				close(okuyucu.devamEt)
				t.Fatal(err)
			}
			if ad == "tasinana-bag" {
				if err := os.Symlink(tasindi, kok); err != nil {
					close(okuyucu.devamEt)
					t.Fatal(err)
				}
			}
			if yeniKokOlustur {
				if err := os.Mkdir(kok, 0o700); err != nil {
					close(okuyucu.devamEt)
					t.Fatal(err)
				}
			}
			close(okuyucu.devamEt)

			if err := <-bitti; !errors.Is(err, ErrKokGecersiz) {
				t.Fatalf("beklenen ErrKokGecersiz, gelen: %v", err)
			}
			if got := dizinGirdileri(t, tasindi); len(got) != 0 {
				t.Fatalf("taşınan klasörde iz kalmamalıydı: %v", got)
			}
			if yeniKokOlustur {
				if got := dizinGirdileri(t, kok); len(got) != 0 {
					t.Fatalf("yeni klasörde iz kalmamalıydı: %v", got)
				}
			}
		})
	}
}

func TestYazIzinlerUmaskIle(t *testing.T) {
	// syscall.Umask süreç geneli olduğu için paralel çalıştırılmaz.
	eski := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(eski) })

	k, kok := testKlasorAc(t)
	bilgi, err := k.Yaz("izin.txt", strings.NewReader("merhaba"))
	if err != nil {
		t.Fatalf("Yaz başarısız: %v", err)
	}

	kokFi, err := os.Lstat(kok)
	if err != nil {
		t.Fatal(err)
	}
	if kokFi.Mode().Perm() != 0o700 {
		t.Errorf("klasör izni beklenen 0700, gelen %04o", kokFi.Mode().Perm())
	}

	dosyaFi, err := os.Lstat(filepath.Join(kok, bilgi.Ad))
	if err != nil {
		t.Fatal(err)
	}
	if dosyaFi.Mode().Perm() != 0o644 {
		t.Errorf("son dosya izni umask 0077 altında bile 0644 olmalıydı, gelen %04o", dosyaFi.Mode().Perm())
	}
}

// sifirAyirmaliOkuyucu, bellek ölçümünde hiç heap ayırmadan büyük akış üretir.
type sifirAyirmaliOkuyucu struct {
	kalan int64
}

func (s *sifirAyirmaliOkuyucu) Read(p []byte) (int, error) {
	if s.kalan <= 0 {
		return 0, io.EOF
	}
	n := len(p)
	if int64(n) > s.kalan {
		n = int(s.kalan)
	}
	clear(p[:n])
	s.kalan -= int64(n)
	return n, nil
}

func TestYaz64MBBellek(t *testing.T) {
	// Bellek ölçümü net olsun diye paralel çalıştırılmaz.
	k, _ := testKlasorAc(t)

	const boyut = 64 << 20
	kaynak := &sifirAyirmaliOkuyucu{kalan: boyut}

	runtime.GC()
	var bas, son runtime.MemStats
	runtime.ReadMemStats(&bas)

	bilgi, err := k.Yaz("buyuk-akis.bin", kaynak)
	if err != nil {
		t.Fatalf("64 MB Yaz başarısız: %v", err)
	}

	runtime.ReadMemStats(&son)
	if bilgi.Boyut != boyut {
		t.Fatalf("beklenen boyut %d, gelen %d", boyut, bilgi.Boyut)
	}

	fark := son.TotalAlloc - bas.TotalAlloc
	const sinir = 4 << 20
	if fark >= sinir {
		t.Fatalf("64 MB akışta bellek ayrımı çok yüksek: %d bayt (sınır %d)", fark, sinir)
	}
}

func TestEszamanliKarisikKullanim(t *testing.T) {
	t.Parallel()

	k, _ := testKlasorAc(t)
	if _, err := k.Yaz("baslangic.txt", strings.NewReader("ilk")); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	hataKanal := make(chan error, 60)

	// 10 yazıcı
	for i := range 10 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := range 5 {
				icerik := fmt.Sprintf("y-%d-%d", idx, j)
				if _, err := k.Yaz(fmt.Sprintf("dosya-%d.txt", idx%3), strings.NewReader(icerik)); err != nil {
					hataKanal <- err
					return
				}
			}
		}(i)
	}

	// 5 okuyucu
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				ic, _, err := k.Oku("baslangic.txt")
				if err != nil {
					hataKanal <- err
					return
				}
				veri, err := io.ReadAll(ic)
				_ = ic.Close()
				if err != nil || string(veri) != "ilk" {
					hataKanal <- fmt.Errorf("okuma hatası: %v %q", err, veri)
					return
				}
			}
		}()
	}

	// 5 listeleyici
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				if _, err := k.Listele(); err != nil {
					hataKanal <- err
					return
				}
			}
		}()
	}

	wg.Wait()
	close(hataKanal)
	for err := range hataKanal {
		t.Errorf("eşzamanlı hata: %v", err)
	}
}

// kopmaHatasi, çağıranın kendi türüyle tanıyacağı bir kaynak hatasıdır.
type kopmaHatasi struct{ ic error }

func (k *kopmaHatasi) Error() string { return "bağlantı koptu: " + k.ic.Error() }
func (k *kopmaHatasi) Unwrap() error { return k.ic }

func TestYazEOFuSaranKaynakHatasiBasariSayilmaz(t *testing.T) {
	t.Parallel()

	// Yalnızca hatanın türü değişir; her satırda akışın yarısı gelmiştir.
	for _, d := range []struct {
		ad   string
		hata error
	}{
		{"saran io.EOF", fmt.Errorf("parça okunamadı: %w", io.EOF)},
		{"tipli io.EOF", &kopmaHatasi{ic: io.EOF}},
		{"tipli yol hatası", &kopmaHatasi{ic: &os.PathError{Op: "read", Path: "x", Err: syscall.EIO}}},
	} {
		t.Run(d.ad, func(t *testing.T) {
			k, kok := testKlasorAc(t)
			_, err := k.Yaz("yarim.bin", &hataVerenOkuyucu{veri: []byte("yarım"), hata: d.hata})
			if !errors.Is(err, d.hata) {
				t.Fatalf("kaynak hatası zincirde olmalıydı, gelen: %v", err)
			}
			if got := dizinGirdileri(t, kok); len(got) != 0 {
				t.Fatalf("yarım dosya kaldı: %v", got)
			}
		})
	}
}

// ilkOkumadaOkuyucu, veri vermeden önce bir kez verilen işi yapar.
type ilkOkumadaOkuyucu struct {
	is     func()
	kaynak io.Reader
}

func (o *ilkOkumadaOkuyucu) Read(p []byte) (int, error) {
	if o.is != nil {
		o.is()
		o.is = nil
	}
	return o.kaynak.Read(p)
}

func TestYazSurerkenKlasorKurcalanirsa(t *testing.T) {
	t.Parallel()

	// Her durumda kök dışındaki dosya değişmez; başarı yalnızca veri gerçekten yerindeyse döner.
	for _, d := range []struct {
		ad       string
		kurcala  func(t *testing.T, kok, gecici, dis string)
		beklenen string // boşsa hata beklenir
	}{
		{"hedef ad dışarıyı gösteren bağ olur", func(t *testing.T, kok, _, dis string) {
			if err := os.Symlink(dis, filepath.Join(kok, "video.mov")); err != nil {
				t.Error(err)
			}
		}, "video (2).mov"},
		{"geçici dosya silinir", func(t *testing.T, _, gecici, _ string) {
			if err := os.Remove(gecici); err != nil {
				t.Error(err)
			}
		}, ""},
		{"geçici dosya dışarıyı gösteren bağ olur", func(t *testing.T, _, gecici, dis string) {
			if err := errors.Join(os.Remove(gecici), os.Symlink(dis, gecici)); err != nil {
				t.Error(err)
			}
		}, ""},
		{"geçici dosya başka dosya olur", func(t *testing.T, _, gecici, _ string) {
			if err := errors.Join(os.Remove(gecici), os.WriteFile(gecici, []byte("sahte"), 0o600)); err != nil {
				t.Error(err)
			}
		}, ""},
	} {
		t.Run(d.ad, func(t *testing.T) {
			temel := t.TempDir()
			kok := filepath.Join(temel, "Yaver")
			dis := filepath.Join(temel, "dis.txt")
			dosyaYazHam(t, dis, "dokunma")
			k, err := Ac(kok)
			if err != nil {
				t.Fatal(err)
			}

			bilgi, err := k.Yaz("video.mov", &ilkOkumadaOkuyucu{
				is: func() {
					girdiler := dizinGirdileri(t, kok)
					if len(girdiler) != 1 {
						t.Errorf("yalnızca geçici dosya beklenirdi: %v", girdiler)
						return
					}
					d.kurcala(t, kok, filepath.Join(kok, girdiler[0]), dis)
				},
				kaynak: strings.NewReader("yeni"),
			})
			if got := string(dosyaOkuHam(t, dis)); got != "dokunma" {
				t.Errorf("kök dışındaki dosya değişti: %q", got)
			}
			if d.beklenen == "" {
				if err == nil {
					t.Errorf("hata beklenirdi, gelen: %+v", bilgi)
				}
				if got := dizinGirdileri(t, kok); len(got) != 0 {
					t.Errorf("klasörde iz kaldı: %v", got)
				}
				return
			}
			if err != nil || bilgi.Ad != d.beklenen {
				t.Fatalf("beklenen %q, gelen (%+v, %v)", d.beklenen, bilgi, err)
			}
			if got := string(dosyaOkuHam(t, filepath.Join(kok, d.beklenen))); got != "yeni" {
				t.Errorf("içerik yanlış: %q", got)
			}
		})
	}
}
