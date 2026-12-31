package kayit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestKlasorVeDosyaIzinleri(t *testing.T) {
	t.Run("yeni klasor ve dosya izinleri", func(t *testing.T) {
		klasor := filepath.Join(t.TempDir(), "Yaver")
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()
		k.Yaz(OlayServisBasladi)

		klasorBilgi, err := os.Stat(klasor)
		if err != nil {
			t.Fatalf("klasör stat hatası: %v", err)
		}
		if izin := klasorBilgi.Mode().Perm(); izin != 0o700 {
			t.Fatalf("yeni klasör izni %04o, beklenen 0700", izin)
		}

		dosyaBilgi, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-28.log"))
		if err != nil {
			t.Fatalf("dosya stat hatası: %v", err)
		}
		if izin := dosyaBilgi.Mode().Perm(); izin != 0o600 {
			t.Fatalf("yeni dosya izni %04o, beklenen 0600", izin)
		}
	})

	t.Run("onceden genis izinli klasor ve dosya daraltilir", func(t *testing.T) {
		klasor := filepath.Join(t.TempDir(), "Yaver")
		if err := os.MkdirAll(klasor, 0o755); err != nil {
			t.Fatalf("klasör oluşturulamadı: %v", err)
		}
		if err := os.Chmod(klasor, 0o755); err != nil {
			t.Fatalf("klasör izni ayarlanamadı: %v", err)
		}
		dosyaYolu := filepath.Join(klasor, "yaver-2026-12-28.log")
		if err := os.WriteFile(dosyaYolu, []byte("zaman=2026-12-28T09:00:00+03:00 olay=servis-basladi\n"), 0o644); err != nil {
			t.Fatalf("dosya yazılamadı: %v", err)
		}
		if err := os.Chmod(dosyaYolu, 0o644); err != nil {
			t.Fatalf("dosya izni ayarlanamadı: %v", err)
		}

		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		klasorBilgi, err := os.Stat(klasor)
		if err != nil {
			t.Fatalf("klasör stat hatası: %v", err)
		}
		if izin := klasorBilgi.Mode().Perm(); izin != 0o700 {
			t.Fatalf("daraltılmış klasör izni %04o, beklenen 0700", izin)
		}

		dosyaBilgi, err := os.Stat(dosyaYolu)
		if err != nil {
			t.Fatalf("dosya stat hatası: %v", err)
		}
		if izin := dosyaBilgi.Mode().Perm(); izin != 0o600 {
			t.Fatalf("daraltılmış dosya izni %04o, beklenen 0600", izin)
		}
	})

	t.Run("dondurme sonrasi yeni dosya izni 0600", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 400))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		for i := range 10 {
			k.Yaz(OlayErisimAcildi, A("durum", fmt.Sprintf("satir-%02d", i)))
		}

		donmusYol := filepath.Join(klasor, "yaver-2026-12-28.1.log")
		if _, err := os.Stat(donmusYol); err != nil {
			t.Fatalf("döndürülmüş dosya oluşmadı: %v", err)
		}
		yeniBilgi, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-28.log"))
		if err != nil {
			t.Fatalf("yeni dosya stat hatası: %v", err)
		}
		if izin := yeniBilgi.Mode().Perm(); izin != 0o600 {
			t.Fatalf("döndürme sonrası yeni dosya izni %04o, beklenen 0600", izin)
		}
	})
}

func TestGunDegisimiSaklamaVeYabanciDosyalar(t *testing.T) {
	t.Run("acilista saklama ve yabanci dosyalara dokunmama", func(t *testing.T) {
		ana := t.TempDir()
		klasor := filepath.Join(ana, "Yaver")
		if err := os.MkdirAll(klasor, 0o700); err != nil {
			t.Fatalf("klasör oluşturulamadı: %v", err)
		}

		// Bugün 2026-12-28 -> bugün-6 = 2026-12-22 kalmalı, bugün-7 = 2026-12-21 silinmeli.
		kalacaklar := []string{
			"yaver-2026-12-22.log",
			"yaver-2026-12-22.1.log",
			"yaver-2026-12-27.log",
			"yaver-2026-12-30.log", // gelecek tarihli silinmez
			"yaver-2026-13-45.log",
			"yaver-2020-01-01.log.bak",
			"yaver-2020-01-01.2.log",
			"baska.log",
		}
		silinecekler := []string{
			"yaver-2026-12-21.log",
			"yaver-2026-12-21.1.log",
			"yaver-2026-12-01.log",
		}
		for _, ad := range append(append([]string(nil), kalacaklar...), silinecekler...) {
			if err := os.WriteFile(filepath.Join(klasor, ad), []byte("ornek\n"), 0o600); err != nil {
				t.Fatalf("dosya yazılamadı (%s): %v", ad, err)
			}
		}

		// Eski tarihli alt klasör ve sembolik bağ + hedefi korunmalı.
		eskiAltKlasor := filepath.Join(klasor, "yaver-2020-01-01.log")
		if err := os.Mkdir(eskiAltKlasor, 0o700); err != nil {
			t.Fatalf("alt klasör oluşturulamadı: %v", err)
		}
		disHedef := filepath.Join(ana, "hedef.txt")
		if err := os.WriteFile(disHedef, []byte("dokunulmaz"), 0o600); err != nil {
			t.Fatalf("hedef yazılamadı: %v", err)
		}
		eskiBag := filepath.Join(klasor, "yaver-2020-01-02.log")
		if err := os.Symlink(disHedef, eskiBag); err != nil {
			t.Fatalf("sembolik bağ oluşturulamadı: %v", err)
		}

		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		for _, ad := range kalacaklar {
			if _, err := os.Lstat(filepath.Join(klasor, ad)); err != nil {
				t.Errorf("kalması gereken dosya yok (%s): %v", ad, err)
			}
		}
		for _, ad := range silinecekler {
			if _, err := os.Lstat(filepath.Join(klasor, ad)); !os.IsNotExist(err) {
				t.Errorf("silinmesi gereken dosya hâlâ duruyor (%s)", ad)
			}
		}
		if fi, err := os.Lstat(eskiAltKlasor); err != nil || !fi.IsDir() {
			t.Errorf("eski tarihli alt klasör zarar gördü: %v", err)
		}
		if fi, err := os.Lstat(eskiBag); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("eski tarihli sembolik bağ silindi veya değişti: %v", err)
		}
		if veri, err := os.ReadFile(disHedef); err != nil || string(veri) != "dokunulmaz" {
			t.Errorf("sembolik bağın hedefi değişti: %q, %v", veri, err)
		}
	})

	t.Run("gun degisiminde yeni dosya saklama ve saat geri alma", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 22, 10, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		k.Yaz(OlayServisBasladi, A("durum", "gun1"))

		// 6 gün ileri (2026-12-28): 2026-12-22 bugün-6 olduğu için durmalı.
		saat.Ayarla(trtZamani(2026, 12, 28, 10, 0, 0))
		k.Yaz(OlayErisimAcildi, A("durum", "gun7"))
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-22.log")); err != nil {
			t.Fatalf("bugün-6 dosyası erken silindi: %v", err)
		}

		// 1 gün daha ileri (2026-12-29): 2026-12-22 bugün-7 olduğu için silinmeli.
		saat.Ayarla(trtZamani(2026, 12, 29, 10, 0, 0))
		k.Yaz(OlayErisimKapandi, A("durum", "gun8"))
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-22.log")); !os.IsNotExist(err) {
			t.Fatalf("bugün-7 dosyası gün değişiminde silinmedi")
		}
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-28.log")); err != nil {
			t.Fatalf("önceki gün dosyası durmalıydı: %v", err)
		}

		// Saat bir gün geri alınınca o tarihin dosyasına geçilmeli.
		saat.Ayarla(trtZamani(2026, 12, 28, 18, 0, 0))
		k.Yaz(OlayServisKapandi, A("durum", "geri"))
		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		if len(satirlar) != 2 || satirlar[1] != "zaman=2026-12-28T18:00:00+03:00 olay=servis-kapandi durum=geri" {
			t.Fatalf("saat geri alındığında hedef gün dosyasına yazılmadı: %v", satirlar)
		}
	})

	t.Run("yaz saati gecisinde saklama gunu kaymaz", func(t *testing.T) {
		ny, err := time.LoadLocation("America/New_York")
		if err != nil {
			t.Skipf("America/New_York zaman dilimi yüklenemedi: %v", err)
		}
		klasor := t.TempDir()
		// 2026-03-08 ABD yaz saati geçiş günü; 2026-03-10 için 6 gün öncesi 2026-03-04, 7 gün öncesi 2026-03-03.
		if err := os.WriteFile(filepath.Join(klasor, "yaver-2026-03-03.log"), []byte("eski\n"), 0o600); err != nil {
			t.Fatalf("dosya yazılamadı: %v", err)
		}
		if err := os.WriteFile(filepath.Join(klasor, "yaver-2026-03-04.log"), []byte("kalmali\n"), 0o600); err != nil {
			t.Fatalf("dosya yazılamadı: %v", err)
		}

		saat := yeniSahteSaat(time.Date(2026, 3, 10, 0, 30, 0, 0, ny))
		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-03-03.log")); !os.IsNotExist(err) {
			t.Fatalf("bugün-7 dosyası silinmedi")
		}
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-03-04.log")); err != nil {
			t.Fatalf("bugün-6 dosyası DST geçişinde yanlışlıkla silindi: %v", err)
		}
	})
}

func TestBoyutSiniriDondurmeVeVarsayilanlar(t *testing.T) {
	t.Run("kucuk sinirla binlerce satir her adimda sinir icinde", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		const sinir int64 = 2048

		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, sinir))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		const toplamSatir = 1200
		var sonIsaret string
		for i := range toplamSatir {
			sonIsaret = fmt.Sprintf("satir-%04d", i)
			k.Yaz(OlayBaglantiBasladi, A("cihaz", "Örnek iPhone"), A("cihazId", sonIsaret), A("tur", "ekran"))

			if toplam := klasorToplamBayti(t, klasor); toplam > sinir {
				t.Fatalf("yazım %d sonrası klasör toplamı sınırı aştı: %d > %d", i, toplam, sinir)
			}
		}

		// Döndürme gerçekleşmiş ve en son satır bugünün dosyasında olmalı.
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-28.1.log")); err != nil {
			t.Fatalf("döndürülmüş .1.log dosyası oluşmadı: %v", err)
		}
		sonSatirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		if len(sonSatirlar) == 0 || !strings.Contains(sonSatirlar[len(sonSatirlar)-1], "cihazId="+sonIsaret) {
			t.Fatalf("en son yazılan satır (%s) bugünün dosyasında değil: %v", sonIsaret, sonSatirlar)
		}
	})

	t.Run("en eski gun ve ayni gunde .1 once silinir", func(t *testing.T) {
		klasor := t.TempDir()
		// 26, 27.1, 27 dosyaları 400'er bayt = 1200 bayt. Sınır 1000 bayt.
		if err := os.WriteFile(filepath.Join(klasor, "yaver-2026-12-26.log"), []byte(strings.Repeat("a", 400)), 0o600); err != nil {
			t.Fatalf("yazılamadı: %v", err)
		}
		if err := os.WriteFile(filepath.Join(klasor, "yaver-2026-12-27.1.log"), []byte(strings.Repeat("b", 400)), 0o600); err != nil {
			t.Fatalf("yazılamadı: %v", err)
		}
		if err := os.WriteFile(filepath.Join(klasor, "yaver-2026-12-27.log"), []byte(strings.Repeat("c", 400)), 0o600); err != nil {
			t.Fatalf("yazılamadı: %v", err)
		}

		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 1000))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		// Açılışta yalnızca en eski (26) silinmeli; toplam 800 <= 1000.
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-26.log")); !os.IsNotExist(err) {
			t.Fatalf("en eski gün açılışta silinmedi")
		}
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-27.1.log")); err != nil {
			t.Fatalf("27.1 henüz silinmemeliydi: %v", err)
		}

		// 300 baytı aşan yazımlar yapınca 27.1, 27'den önce silinmeli.
		for range 5 {
			k.Yaz(OlayErisimAcildi, A("adres", "https://ornek-mac.tail1234.ts.net:7443/api/ekran"))
		}
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-27.1.log")); !os.IsNotExist(err) {
			t.Fatalf("aynı günde .1.log dosyası düz dosyadan önce silinmedi")
		}
		if _, err := os.Stat(filepath.Join(klasor, "yaver-2026-12-27.log")); err != nil {
			t.Fatalf("27.log hâlâ sığıyordu, silinmemeliydi: %v", err)
		}
		if toplam := klasorToplamBayti(t, klasor); toplam > 1000 {
			t.Fatalf("toplam sınırı aştı: %d > 1000", toplam)
		}
	})

	t.Run("yer acarken bugunun acik dosyasi silinmez", func(t *testing.T) {
		klasor := t.TempDir()
		// Saat geri alınınca ileri tarihli dosya kalır ve bugünün dosyası sıralamada en eski görünür.
		ileriYol := filepath.Join(klasor, "yaver-2026-12-30.log")
		if err := os.WriteFile(ileriYol, []byte(strings.Repeat("i", 900)), 0o600); err != nil {
			t.Fatalf("yazılamadı: %v", err)
		}
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 1000))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		for range 4 {
			k.Yaz(OlayServisBasladi)
		}
		if satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log")); len(satirlar) != 4 {
			t.Fatalf("bugünün satırları kayboldu: %v", satirlar)
		}
		if _, err := os.Stat(ileriYol); !os.IsNotExist(err) {
			t.Fatalf("yer açmak için ileri tarihli dosya silinmeliydi")
		}
	})

	t.Run("acilista bugunun birikmis buyuk dosyasi temizlenir", func(t *testing.T) {
		klasor := t.TempDir()
		bugunYol := filepath.Join(klasor, "yaver-2026-12-28.log")
		if err := os.WriteFile(bugunYol, []byte(strings.Repeat("x", 5000)), 0o600); err != nil {
			t.Fatalf("yazılamadı: %v", err)
		}

		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 1024))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		if toplam := klasorToplamBayti(t, klasor); toplam > 1024 {
			t.Fatalf("açılışta büyük dosya temizlenmedi: %d > 1024", toplam)
		}
	})

	t.Run("cok kucuk sinirda sonsuz dongu yok", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 10))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		var hataNotu strings.Builder
		k.hataHedefi = &hataNotu
		k.Yaz(OlayServisBasladi)
		k.Yaz(OlayServisKapandi)
		if toplam := klasorToplamBayti(t, klasor); toplam > 10 {
			t.Fatalf("küçük sınır aşıldı: %d > 10", toplam)
		}
		// Düşen satır sessizce kaybolmamalı.
		if beklenen := "kayıt yazılamadı: satır kayıt boyut sınırına sığmıyor\n"; hataNotu.String() != beklenen {
			t.Fatalf("stderr notu %q, beklenen %q", hataNotu.String(), beklenen)
		}
	})

	t.Run("varsayilan sinirlar ve SinirlarIle buyutemez", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		k1, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		if k1.saklamaGunu != 7 || k1.azamiToplamBayt != 10<<20 {
			t.Fatalf("varsayılan sınırlar yanlış: gun=%d bayt=%d", k1.saklamaGunu, k1.azamiToplamBayt)
		}
		_ = k1.Kapat()

		ornekler := []struct {
			gun, beklenenGun   int
			bayt, beklenenBayt int64
		}{
			{0, 7, 0, 10 << 20},
			{-3, 7, -500, 10 << 20},
			{30, 7, 50 << 20, 10 << 20},
			{3, 3, 4096, 4096},
		}
		for _, o := range ornekler {
			k, err := Ac(t.TempDir(), SaatIle(saat.Simdi), SinirlarIle(o.gun, o.bayt))
			if err != nil {
				t.Fatalf("Ac hata verdi: %v", err)
			}
			if k.saklamaGunu != o.beklenenGun || k.azamiToplamBayt != o.beklenenBayt {
				t.Errorf("SinirlarIle(%d, %d): beklenen (%d, %d), alınan (%d, %d)",
					o.gun, o.bayt, o.beklenenGun, o.beklenenBayt, k.saklamaGunu, k.azamiToplamBayt)
			}
			_ = k.Kapat()
		}
	})
}

func TestSembolikBagVeGecersizYollar(t *testing.T) {
	t.Run("bugunun dosyasi sembolik bagsa hedef degismez", func(t *testing.T) {
		ana := t.TempDir()
		klasor := filepath.Join(ana, "Yaver")
		if err := os.MkdirAll(klasor, 0o700); err != nil {
			t.Fatalf("klasör oluşturulamadı: %v", err)
		}
		hedef := filepath.Join(ana, "hedef.txt")
		if err := os.WriteFile(hedef, []byte("ozgun-icerik"), 0o600); err != nil {
			t.Fatalf("hedef yazılamadı: %v", err)
		}
		bugunYol := filepath.Join(klasor, "yaver-2026-12-28.log")
		if err := os.Symlink(hedef, bugunYol); err != nil {
			t.Fatalf("sembolik bağ oluşturulamadı: %v", err)
		}

		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()
		k.Yaz(OlayServisBasladi)

		hedefVeri, err := os.ReadFile(hedef)
		if err != nil || string(hedefVeri) != "ozgun-icerik" {
			t.Fatalf("sembolik bağın hedefi değişti: %q, %v", hedefVeri, err)
		}
		fi, err := os.Lstat(bugunYol)
		if err != nil {
			t.Fatalf("bugünün dosyası Lstat hatası: %v", err)
		}
		if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
			t.Fatalf("bugünün dosyası 0600 normal dosya olmalıydı: %v", fi.Mode())
		}
	})

	t.Run("klasor sembolik bagsa Ac hata doner", func(t *testing.T) {
		ana := t.TempDir()
		gercekKlasor := filepath.Join(ana, "gercek")
		if err := os.Mkdir(gercekKlasor, 0o700); err != nil {
			t.Fatalf("klasör oluşturulamadı: %v", err)
		}
		bagKlasor := filepath.Join(ana, "bag")
		if err := os.Symlink(gercekKlasor, bagKlasor); err != nil {
			t.Fatalf("sembolik bağ oluşturulamadı: %v", err)
		}

		if _, err := Ac(bagKlasor); err == nil {
			t.Fatalf("sembolik bağ klasörde Ac hata vermedi")
		}
		// Sonda eğik çizgi olsa da sembolik bağ yakalanmalı.
		if _, err := Ac(bagKlasor + "/"); err == nil {
			t.Fatalf("sonunda '/' olan sembolik bağ klasörde Ac hata vermedi")
		}
	})

	t.Run("bos ad ve dosya yolu Ac hatasi", func(t *testing.T) {
		if _, err := Ac(""); err == nil {
			t.Fatalf("boş klasör adında Ac hata vermedi")
		}
		dosyaYolu := filepath.Join(t.TempDir(), "dosya")
		if err := os.WriteFile(dosyaYolu, []byte("x"), 0o600); err != nil {
			t.Fatalf("dosya yazılamadı: %v", err)
		}
		if _, err := Ac(dosyaYolu); err == nil {
			t.Fatalf("dosya yolunda Ac hata vermedi")
		}
	})

	t.Run("bugunun adi klasor veya FIFO ise takilmadan hata doner", func(t *testing.T) {
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		klasor1 := t.TempDir()
		if err := os.Mkdir(filepath.Join(klasor1, "yaver-2026-12-28.log"), 0o700); err != nil {
			t.Fatalf("alt klasör oluşturulamadı: %v", err)
		}
		if _, err := Ac(klasor1, SaatIle(saat.Simdi)); err == nil {
			t.Fatalf("bugünün adı klasörken Ac hata vermedi")
		}

		klasor2 := t.TempDir()
		fifoYol := filepath.Join(klasor2, "yaver-2026-12-28.log")
		if err := syscall.Mkfifo(fifoYol, 0o600); err != nil {
			t.Fatalf("FIFO oluşturulamadı: %v", err)
		}
		if _, err := Ac(klasor2, SaatIle(saat.Simdi)); err == nil {
			t.Fatalf("bugünün adı FIFO iken Ac hata vermedi")
		}
	})
}

func TestYenidenAcmaSonunaEkler(t *testing.T) {
	klasor := t.TempDir()
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

	k1, err := Ac(klasor, SaatIle(saat.Simdi))
	if err != nil {
		t.Fatalf("ilk Ac hata verdi: %v", err)
	}
	k1.Yaz(OlayServisBasladi, A("durum", "birinci"))
	if err := k1.Kapat(); err != nil {
		t.Fatalf("ilk Kapat hata verdi: %v", err)
	}

	saat.Ilerlet(time.Minute)
	k2, err := Ac(klasor, SaatIle(saat.Simdi))
	if err != nil {
		t.Fatalf("ikinci Ac hata verdi: %v", err)
	}
	k2.Yaz(OlayServisKapandi, A("durum", "ikinci"))
	if err := k2.Kapat(); err != nil {
		t.Fatalf("ikinci Kapat hata verdi: %v", err)
	}

	satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
	beklenen := []string{
		"zaman=2026-12-28T10:00:00+03:00 olay=servis-basladi durum=birinci",
		"zaman=2026-12-28T10:01:00+03:00 olay=servis-kapandi durum=ikinci",
	}
	if len(satirlar) != len(beklenen) {
		t.Fatalf("satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
	}
	for i := range beklenen {
		if satirlar[i] != beklenen[i] {
			t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
		}
	}
}
