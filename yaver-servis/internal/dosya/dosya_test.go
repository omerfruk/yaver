package dosya

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestVarsayilanKok(t *testing.T) {
	sahteEv := t.TempDir()
	t.Setenv("HOME", sahteEv)

	yol, err := VarsayilanKok()
	if err != nil {
		t.Fatalf("VarsayilanKok hatası: %v", err)
	}
	beklenen := filepath.Join(sahteEv, "Downloads", "Yaver")
	if yol != beklenen {
		t.Fatalf("beklenen %q, gelen %q", beklenen, yol)
	}
	if _, err := os.Lstat(yol); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("VarsayilanKok klasör oluşturmamalıydı, Lstat: %v", err)
	}
}

func TestAcKokDenetimleriVeIzinler(t *testing.T) {
	t.Parallel()

	t.Run("boş ve göreli yol reddedilir", func(t *testing.T) {
		for _, kotu := range []string{"", ".", "goreli/yol", "./yerel"} {
			if _, err := Ac(kotu); !errors.Is(err, ErrKokGecersiz) {
				t.Errorf("Ac(%q) beklenen ErrKokGecersiz, gelen: %v", kotu, err)
			}
		}
	})

	t.Run("yeni klasör ve üstleri 0700 ile oluşur", func(t *testing.T) {
		temel := t.TempDir()
		ust := filepath.Join(temel, "alt1")
		kok := filepath.Join(ust, "Yaver")

		if _, err := Ac(kok); err != nil {
			t.Fatalf("Ac başarısız: %v", err)
		}
		for _, yol := range []string{ust, kok} {
			fi, err := os.Lstat(yol)
			if err != nil {
				t.Fatalf("Lstat(%q) başarısız: %v", yol, err)
			}
			if !fi.IsDir() {
				t.Fatalf("%q klasör değil", yol)
			}
			if fi.Mode().Perm() != 0o700 {
				t.Fatalf("%q izni beklenen 0700, gelen %04o", yol, fi.Mode().Perm())
			}
		}
	})

	t.Run("var olan klasörün izni değişmez", func(t *testing.T) {
		kok := filepath.Join(t.TempDir(), "mevcut")
		if err := os.Mkdir(kok, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(kok, 0o750); err != nil {
			t.Fatal(err)
		}

		k, err := Ac(kok)
		if err != nil {
			t.Fatalf("Ac başarısız: %v", err)
		}
		if _, err := k.Listele(); err != nil {
			t.Fatalf("Listele başarısız: %v", err)
		}

		fi, err := os.Lstat(kok)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o750 {
			t.Fatalf("var olan klasör izni değişti: beklenen 0750, gelen %04o", fi.Mode().Perm())
		}
	})

	t.Run("kök düz dosya olamaz", func(t *testing.T) {
		dosyaYolu := filepath.Join(t.TempDir(), "dosya.txt")
		dosyaYazHam(t, dosyaYolu, "merhaba")

		if _, err := Ac(dosyaYolu); !errors.Is(err, ErrKokGecersiz) {
			t.Fatalf("düz dosya kök kabul edildi: %v", err)
		}
	})

	t.Run("kök sembolik bağ olamaz (sonda eğik çizgi dahil)", func(t *testing.T) {
		temel := t.TempDir()
		hedef := filepath.Join(temel, "hedef")
		if err := os.Mkdir(hedef, 0o700); err != nil {
			t.Fatal(err)
		}
		bag := filepath.Join(temel, "bag")
		if err := os.Symlink(hedef, bag); err != nil {
			t.Fatal(err)
		}

		if _, err := Ac(bag); !errors.Is(err, ErrKokGecersiz) {
			t.Fatalf("Ac(bag) beklenen ErrKokGecersiz, gelen: %v", err)
		}
		if _, err := Ac(bag + "/"); !errors.Is(err, ErrKokGecersiz) {
			t.Fatalf("Ac(bag/) beklenen ErrKokGecersiz, gelen: %v", err)
		}
	})

	t.Run("üst klasördeki sembolik bağ kabul edilir", func(t *testing.T) {
		temel := t.TempDir()
		gercekUst := filepath.Join(temel, "gercek")
		if err := os.Mkdir(gercekUst, 0o700); err != nil {
			t.Fatal(err)
		}
		ustBag := filepath.Join(temel, "ust-bag")
		if err := os.Symlink(gercekUst, ustBag); err != nil {
			t.Fatal(err)
		}
		kok := filepath.Join(ustBag, "Yaver")

		k, err := Ac(kok)
		if err != nil {
			t.Fatalf("üst bağ altındaki kök açılmalıydı: %v", err)
		}
		if _, err := k.Yaz("selam.txt", strings.NewReader("merhaba")); err != nil {
			t.Fatalf("Yaz başarısız: %v", err)
		}
		if got := string(dosyaOkuHam(t, filepath.Join(gercekUst, "Yaver", "selam.txt"))); got != "merhaba" {
			t.Fatalf("beklenen içerik %q, gelen %q", "merhaba", got)
		}
	})
}

func TestKokSonradanDegisirseVeSilinirse(t *testing.T) {
	t.Parallel()

	t.Run("Ac sonrası kök bağa çevrilirse tüm işlemler reddedilir", func(t *testing.T) {
		temel := t.TempDir()
		kok := filepath.Join(temel, "Yaver")
		hedef := filepath.Join(temel, "baska-klasor")
		if err := os.Mkdir(hedef, 0o700); err != nil {
			t.Fatal(err)
		}
		dosyaYazHam(t, filepath.Join(hedef, "korunan.txt"), "dokunma")

		k, err := Ac(kok)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(kok); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(hedef, kok); err != nil {
			t.Fatal(err)
		}

		if _, err := k.Listele(); !errors.Is(err, ErrKokGecersiz) {
			t.Errorf("Listele beklenen ErrKokGecersiz, gelen: %v", err)
		}
		if icerik, _, err := k.Oku("korunan.txt"); !errors.Is(err, ErrKokGecersiz) || icerik != nil {
			t.Errorf("Oku beklenen (nil, ErrKokGecersiz), gelen: (%v, %v)", icerik, err)
		}
		if _, err := k.Yaz("yeni.txt", strings.NewReader("veri")); !errors.Is(err, ErrKokGecersiz) {
			t.Errorf("Yaz beklenen ErrKokGecersiz, gelen: %v", err)
		}

		girdiler := dizinGirdileri(t, hedef)
		if len(girdiler) != 1 || girdiler[0] != "korunan.txt" {
			t.Fatalf("hedef klasör değişmemeliydi: %v", girdiler)
		}
	})

	t.Run("kök silinince sonraki çağrılar 0700 ile yeniden oluşturur", func(t *testing.T) {
		k, kok := testKlasorAc(t)

		if err := os.RemoveAll(kok); err != nil {
			t.Fatal(err)
		}
		liste, err := k.Listele()
		if err != nil {
			t.Fatalf("silinme sonrası Listele başarısız: %v", err)
		}
		if len(liste) != 0 {
			t.Fatalf("boş liste beklenirdi, gelen: %v", liste)
		}
		fi, err := os.Lstat(kok)
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("yeniden oluşan klasör 0700 olmalıydı: err=%v perm=%v", err, fi)
		}

		if err := os.RemoveAll(kok); err != nil {
			t.Fatal(err)
		}
		if _, err := k.Yaz("yeni.txt", strings.NewReader("icerik")); err != nil {
			t.Fatalf("silinme sonrası Yaz başarısız: %v", err)
		}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, "yeni.txt"))); got != "icerik" {
			t.Fatalf("beklenen %q, gelen %q", "icerik", got)
		}
	})

	t.Run("kök taşınınca taşınan klasöre yazılmaz", func(t *testing.T) {
		temel := t.TempDir()
		kok := filepath.Join(temel, "Yaver")
		cop := filepath.Join(temel, "Cop")

		k, err := Ac(kok)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(kok, cop); err != nil {
			t.Fatal(err)
		}

		if _, err := k.Yaz("taze.txt", strings.NewReader("yeni")); err != nil {
			t.Fatalf("taşınma sonrası Yaz başarısız: %v", err)
		}
		if len(dizinGirdileri(t, cop)) != 0 {
			t.Fatalf("taşınan klasöre yazılmamalıydı: %v", dizinGirdileri(t, cop))
		}
		if got := string(dosyaOkuHam(t, filepath.Join(kok, "taze.txt"))); got != "yeni" {
			t.Fatalf("yeni klasörde dosya beklenirdi, gelen: %q", got)
		}
	})
}

func TestKokBakisIleAcisArasindaBagaCevrilirse(t *testing.T) {
	t.Parallel()

	temel := t.TempDir()
	kok := filepath.Join(temel, "Yaver")
	hedef := filepath.Join(temel, "baska-klasor")
	if err := os.Mkdir(hedef, 0o700); err != nil {
		t.Fatal(err)
	}
	dosyaYazHam(t, filepath.Join(hedef, "korunan.txt"), "dokunma")
	k, err := Ac(kok)
	if err != nil {
		t.Fatal(err)
	}

	cevir := func() {
		if err := errors.Join(os.Remove(kok), os.Symlink(hedef, kok)); err != nil {
			t.Error(err)
		}
	}
	geriAl := func() {
		if err := errors.Join(os.Remove(kok), os.Mkdir(kok, 0o700)); err != nil {
			t.Error(err)
		}
	}
	k.kokAcmadanOnce = cevir

	if _, err := k.Listele(); !errors.Is(err, ErrKokGecersiz) {
		t.Errorf("Listele beklenen ErrKokGecersiz, gelen: %v", err)
	}
	geriAl()
	if icerik, _, err := k.Oku("korunan.txt"); !errors.Is(err, ErrKokGecersiz) || icerik != nil {
		t.Errorf("Oku beklenen (nil, ErrKokGecersiz), gelen: (%v, %v)", icerik, err)
	}
	geriAl()
	if _, err := k.Yaz("yeni.txt", strings.NewReader("veri")); !errors.Is(err, ErrKokGecersiz) {
		t.Errorf("Yaz beklenen ErrKokGecersiz, gelen: %v", err)
	}
	if got := dizinGirdileri(t, hedef); len(got) != 1 || got[0] != "korunan.txt" {
		t.Fatalf("bağın gösterdiği klasör değişmemeliydi: %v", got)
	}
}

func TestGeciciTemizligi(t *testing.T) {
	t.Parallel()

	simdi := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	kok := yeniKok(t)
	if err := os.MkdirAll(kok, 0o700); err != nil {
		t.Fatal(err)
	}

	eskiSilinecek := ".yaver-yukleme-0123456789abcdef0123456789abcdef"
	tam24Saat := ".yaver-yukleme-11111111111111111111111111111111"
	yeniGecici := ".yaver-yukleme-22222222222222222222222222222222"

	kalibaUymayanlar := []string{
		".yaver-yukleme-notlar",
		"x.yaver-yukleme-0123456789abcdef0123456789abcdef",
		".yaver-yukleme-0123456789abcdef0123456789abcdef0", // 33 karakter
		".yaver-yukleme-0123456789abcdef0123456789abcde",   // 31 karakter
		".yaver-yukleme-5555555555555555ABCDEF0123456789",  // büyük harf (eskiSilinecek ile çakışmaz)
		".gizli-eski",
		"normal.txt",
	}

	eskiKlasor := ".yaver-yukleme-33333333333333333333333333333333"
	eskiBag := ".yaver-yukleme-44444444444444444444444444444444"

	dosyaYazHam(t, filepath.Join(kok, eskiSilinecek), "sil")
	zamanAyarla(t, filepath.Join(kok, eskiSilinecek), simdi.Add(-24*time.Hour-time.Second))

	dosyaYazHam(t, filepath.Join(kok, tam24Saat), "kal-24")
	zamanAyarla(t, filepath.Join(kok, tam24Saat), simdi.Add(-24*time.Hour))

	dosyaYazHam(t, filepath.Join(kok, yeniGecici), "kal-yeni")
	zamanAyarla(t, filepath.Join(kok, yeniGecici), simdi.Add(-23*time.Hour))

	for _, ad := range kalibaUymayanlar {
		yol := filepath.Join(kok, ad)
		dosyaYazHam(t, yol, "dokunma")
		zamanAyarla(t, yol, simdi.Add(-48*time.Hour))
	}

	if err := os.Mkdir(filepath.Join(kok, eskiKlasor), 0o700); err != nil {
		t.Fatal(err)
	}
	zamanAyarla(t, filepath.Join(kok, eskiKlasor), simdi.Add(-48*time.Hour))

	if err := os.Symlink(filepath.Join(kok, "normal.txt"), filepath.Join(kok, eskiBag)); err != nil {
		t.Fatal(err)
	}

	if _, err := Ac(kok, SaatIle(func() time.Time { return simdi })); err != nil {
		t.Fatalf("Ac başarısız: %v", err)
	}

	if _, err := os.Lstat(filepath.Join(kok, eskiSilinecek)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("24 saatten eski geçici silinmeliydi: %v", err)
	}

	kalmasiGerekenler := append([]string{tam24Saat, yeniGecici, eskiKlasor, eskiBag}, kalibaUymayanlar...)
	for _, ad := range kalmasiGerekenler {
		if _, err := os.Lstat(filepath.Join(kok, ad)); err != nil {
			t.Errorf("%q korunmalıydı ama Lstat hata verdi: %v", ad, err)
		}
	}
}

func TestHataMetinleriYolVeAdSizdirmaz(t *testing.T) {
	t.Parallel()

	temel := t.TempDir()
	ust := filepath.Join(temel, "gizli-ust-klasor")
	if err := os.Mkdir(ust, 0o700); err != nil {
		t.Fatal(err)
	}
	kok := filepath.Join(ust, "ozel-yaver-koku")
	k, err := Ac(kok)
	if err != nil {
		t.Fatal(err)
	}

	// Yazma iznini kaldır: Yaz fs.ErrPermission dönmeli, yol/ad sızdırmamalı.
	if err := os.Chmod(kok, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(kok, 0o700)
		_ = os.Chmod(ust, 0o700)
	})

	gizliDosyaAdi := "mahrem-belge-12345.pdf"
	_, yazErr := k.Yaz(gizliDosyaAdi, strings.NewReader("gizli icerik"))
	if yazErr == nil {
		t.Fatal("0500 klasörde Yaz hata vermeliydi")
	}
	if !errors.Is(yazErr, fs.ErrPermission) {
		t.Errorf("Yaz hatası fs.ErrPermission sarmalıydı: %v", yazErr)
	}
	metin := yazErr.Error()
	for _, yasak := range []string{temel, ust, kok, "gizli-ust-klasor", "ozel-yaver-koku", gizliDosyaAdi, ".yaver-yukleme-"} {
		if strings.Contains(metin, yasak) {
			t.Errorf("Yaz hata metni yasak parça %q içeriyor: %q", yasak, metin)
		}
	}

	// Üst klasör izinsizken yeni kök açma: fs.ErrPermission ve yol sızıntısı yok.
	if err := os.Chmod(ust, 0o500); err != nil {
		t.Fatal(err)
	}
	yeniAlt := filepath.Join(ust, "olusamayacak-alt")
	_, acErr := Ac(yeniAlt)
	if acErr == nil {
		t.Fatal("0500 üst klasörde Ac hata vermeliydi")
	}
	if !errors.Is(acErr, fs.ErrPermission) {
		t.Errorf("Ac hatası fs.ErrPermission sarmalıydı: %v", acErr)
	}
	acMetin := acErr.Error()
	for _, yasak := range []string{temel, ust, yeniAlt, "gizli-ust-klasor", "olusamayacak-alt"} {
		if strings.Contains(acMetin, yasak) {
			t.Errorf("Ac hata metni yasak parça %q içeriyor: %q", yasak, acMetin)
		}
	}

	// Kök izni 0000 iken Listele: fs.ErrPermission ve yol sızıntısı yok.
	if err := os.Chmod(ust, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(kok, 0o000); err != nil {
		t.Fatal(err)
	}
	_, listErr := k.Listele()
	if listErr == nil {
		t.Fatal("0000 klasörde Listele hata vermeliydi")
	}
	if !errors.Is(listErr, fs.ErrPermission) {
		t.Errorf("Listele hatası fs.ErrPermission sarmalıydı: %v", listErr)
	}
	listMetin := listErr.Error()
	for _, yasak := range []string{temel, ust, kok, "gizli-ust-klasor", "ozel-yaver-koku"} {
		if strings.Contains(listMetin, yasak) {
			t.Errorf("Listele hata metni yasak parça %q içeriyor: %q", yasak, listMetin)
		}
	}
}

func TestFdSizintisiYok(t *testing.T) {
	eskiGC := debug.SetGCPercent(-1)
	t.Cleanup(func() { debug.SetGCPercent(eskiGC) })

	k, kok := testKlasorAc(t, SinirIle(64))
	dosyaYazHam(t, filepath.Join(kok, "mevcut.txt"), "icerik")
	if err := os.Mkdir(filepath.Join(kok, "altklasor"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(kok, "mevcut.txt"), filepath.Join(kok, "bag.txt")); err != nil {
		t.Fatal(err)
	}

	kotuKok := filepath.Join(t.TempDir(), "kotu-bag")
	if err := os.Symlink(kok, kotuKok); err != nil {
		t.Fatal(err)
	}

	kDiskDolu := &Klasor{
		kok:        kok,
		azamiBoyut: 64,
		saat:       time.Now,
		yaziciSar: func(w io.Writer) io.Writer {
			return &hataVerenYazici{alt: w, kalanBayt: 4, hata: syscall.ENOSPC}
		},
	}

	// Yarış yolları da tanıtıcı bırakmamalı: dosya ya da kök, bakış ile açış arasında değişir.
	degisen := filepath.Join(kok, "degisen.txt")
	kDosyaYarisi := &Klasor{kok: kok, azamiBoyut: 64, saat: time.Now, acmadanOnce: func() {
		if err := errors.Join(os.WriteFile(degisen+"-yeni", []byte("yeni"), 0o600), os.Rename(degisen+"-yeni", degisen)); err != nil {
			t.Error(err)
		}
	}}
	dosyaYazHam(t, degisen, "ilk")
	yarisKok := filepath.Join(t.TempDir(), "yaris")
	kKokYarisi := &Klasor{kok: yarisKok, azamiBoyut: 64, saat: time.Now, kokAcmadanOnce: func() {
		if err := errors.Join(os.Remove(yarisKok), os.Symlink(kok, yarisKok)); err != nil {
			t.Error(err)
		}
	}}

	baslangic := acikFdSayisi(t)
	const tekrar = 50

	for range tekrar {
		if _, err := Ac(kok); err != nil {
			t.Fatalf("Ac hatası: %v", err)
		}
		if _, err := Ac(kotuKok); !errors.Is(err, ErrKokGecersiz) {
			t.Fatalf("Ac(kotuKok) beklenmeyen: %v", err)
		}
		if _, err := k.Listele(); err != nil {
			t.Fatalf("Listele hatası: %v", err)
		}

		// Oku başarı ve hata yolları
		ic, _, err := k.Oku("mevcut.txt")
		if err != nil {
			t.Fatalf("Oku hatası: %v", err)
		}
		if err := ic.Close(); err != nil {
			t.Fatalf("Icerik.Close hatası: %v", err)
		}
		if _, _, err := k.Oku("../kacis"); !errors.Is(err, ErrAdGecersiz) {
			t.Fatalf("Oku geçersiz ad beklenmeyen: %v", err)
		}
		if _, _, err := k.Oku("yok.txt"); !errors.Is(err, ErrYok) {
			t.Fatalf("Oku yok beklenmeyen: %v", err)
		}
		if _, _, err := k.Oku("altklasor"); !errors.Is(err, ErrDuzDosyaDegil) {
			t.Fatalf("Oku klasör beklenmeyen: %v", err)
		}
		if _, _, err := k.Oku("bag.txt"); !errors.Is(err, ErrDuzDosyaDegil) {
			t.Fatalf("Oku bağ beklenmeyen: %v", err)
		}

		if _, _, err := kDosyaYarisi.Oku("degisen.txt"); !errors.Is(err, ErrDuzDosyaDegil) {
			t.Fatalf("Oku dosya yarışı beklenmeyen: %v", err)
		}
		if _, err := kKokYarisi.Listele(); !errors.Is(err, ErrKokGecersiz) {
			t.Fatalf("Listele kök yarışı beklenmeyen: %v", err)
		}
		if err := os.Remove(yarisKok); err != nil {
			t.Fatal(err)
		}

		// Yaz başarı ve hata yolları
		bilgi, err := k.Yaz("yazilan.txt", bytes.NewReader([]byte("merhaba")))
		if err != nil {
			t.Fatalf("Yaz hatası: %v", err)
		}
		if err := os.Remove(filepath.Join(kok, bilgi.Ad)); err != nil {
			t.Fatalf("temizlik Remove hatası: %v", err)
		}
		if _, err := k.Yaz(".gizli", strings.NewReader("x")); !errors.Is(err, ErrAdGecersiz) {
			t.Fatalf("Yaz geçersiz ad beklenmeyen: %v", err)
		}
		if _, err := k.Yaz("buyuk.txt", bytes.NewReader(bytes.Repeat([]byte("a"), 65))); !errors.Is(err, ErrCokBuyuk) {
			t.Fatalf("Yaz büyük beklenmeyen: %v", err)
		}
		if _, err := k.Yaz("yarim.txt", &hataVerenOkuyucu{veri: []byte("abc"), hata: errors.New("kesildi")}); err == nil {
			t.Fatal("Yaz kaynak hatası beklenirdi")
		}
		if _, err := kDiskDolu.Yaz("dolu.txt", strings.NewReader("1234567890")); !errors.Is(err, syscall.ENOSPC) {
			t.Fatalf("Yaz ENOSPC beklenmeyen: %v", err)
		}
	}

	bitis := acikFdSayisi(t)
	if bitis != baslangic {
		t.Fatalf("fd sızıntısı: başlangıç %d, bitiş %d", baslangic, bitis)
	}
}
