package kayit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	klasorIzni = os.FileMode(0o700)
	dosyaIzni  = os.FileMode(0o600)
)

type kayitDosyasi struct {
	ad     string
	yol    string
	tarih  time.Time
	donmus bool
	boyut  int64
}

func gunlukDosyaAdi(tarih string) string {
	return "yaver-" + tarih + ".log"
}

func donmusDosyaAdi(tarih string) string {
	return "yaver-" + tarih + ".1.log"
}

func dosyaAdiniCoz(ad string) (tarih time.Time, donmus bool, ok bool) {
	if !strings.HasPrefix(ad, "yaver-") || !strings.HasSuffix(ad, ".log") {
		return time.Time{}, false, false
	}
	orta := ad[len("yaver-") : len(ad)-len(".log")]
	if strings.HasSuffix(orta, ".1") {
		donmus = true
		orta = orta[:len(orta)-len(".1")]
	}
	if len(orta) != 10 || orta[4] != '-' || orta[7] != '-' {
		return time.Time{}, false, false
	}
	for i := range 10 {
		if i == 4 || i == 7 {
			continue
		}
		if orta[i] < '0' || orta[i] > '9' {
			return time.Time{}, false, false
		}
	}
	t, err := time.Parse(time.DateOnly, orta)
	if err != nil || t.Format(time.DateOnly) != orta {
		return time.Time{}, false, false
	}
	return t, donmus, true
}

func klasorHazirla(klasor string) error {
	fi, err := os.Lstat(klasor)
	if err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return errors.New("kayıt klasörü sembolik bağ olamaz")
		}
		if !fi.IsDir() {
			return errors.New("kayıt yolu bir klasör değil")
		}
		// Yalnızca daha geniş izinler daraltılır; kasıtlı kaldırılmış sahip izinleri geri verilmez.
		if izin := fi.Mode().Perm(); izin&^klasorIzni != 0 {
			if err := os.Chmod(klasor, izin&klasorIzni); err != nil {
				return err
			}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(klasor, klasorIzni); err != nil {
		return err
	}
	fi, err = os.Lstat(klasor)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errors.New("kayıt klasörü oluşturulamadı")
	}
	// Süreç umask'ı izinleri daraltmış ya da etkilemiş olabileceğinden yeni klasöre kesin 0700 uygulanır.
	return os.Chmod(klasor, klasorIzni)
}

func gunlukDosyaAc(yol string) (*os.File, os.FileInfo, error) {
	yeni := false
	fi, err := os.Lstat(yol)
	if err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			// Sembolik bağın hedefine dokunmadan yalnızca bağ kaldırılır.
			if err := os.Remove(yol); err != nil {
				return nil, nil, err
			}
			yeni = true
		} else if !fi.Mode().IsRegular() {
			// Klasör ya da FIFO gibi özel dosyaları açmaya çalışmak takılmaya yol açabilir.
			return nil, nil, fmt.Errorf("kayıt dosyası normal dosya değil: %s", filepath.Base(yol))
		}
	} else if errors.Is(err, os.ErrNotExist) {
		yeni = true
	} else {
		return nil, nil, err
	}

	f, err := os.OpenFile(yol, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, dosyaIzni)
	if err != nil {
		return nil, nil, err
	}

	fBilgi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if !fBilgi.Mode().IsRegular() {
		_ = f.Close()
		return nil, nil, fmt.Errorf("kayıt dosyası normal dosya değil: %s", filepath.Base(yol))
	}

	izin := fBilgi.Mode().Perm()
	if yeni || izin&^dosyaIzni != 0 {
		hedefIzin := dosyaIzni
		if !yeni {
			hedefIzin = izin & dosyaIzni
		}
		if err := f.Chmod(hedefIzin); err != nil {
			_ = f.Close()
			return nil, nil, err
		}
		fBilgi, err = f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, nil, err
		}
	}
	return f, fBilgi, nil
}

func kayitDosyalariniListele(klasor string) ([]kayitDosyasi, int64, error) {
	girdiler, err := os.ReadDir(klasor)
	if err != nil {
		return nil, 0, err
	}
	var dosyalar []kayitDosyasi
	var toplam int64
	for _, g := range girdiler {
		ad := g.Name()
		tarih, donmus, ok := dosyaAdiniCoz(ad)
		if !ok {
			continue
		}
		yol := filepath.Join(klasor, ad)
		fi, err := os.Lstat(yol)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		boyut := fi.Size()
		dosyalar = append(dosyalar, kayitDosyasi{
			ad:     ad,
			yol:    yol,
			tarih:  tarih,
			donmus: donmus,
			boyut:  boyut,
		})
		toplam += boyut
	}

	sort.Slice(dosyalar, func(i, j int) bool {
		if !dosyalar[i].tarih.Equal(dosyalar[j].tarih) {
			return dosyalar[i].tarih.Before(dosyalar[j].tarih)
		}
		// Aynı günde .1 dosyası düz günlük dosyadan eskidir.
		if dosyalar[i].donmus != dosyalar[j].donmus {
			return dosyalar[i].donmus
		}
		return dosyalar[i].ad < dosyalar[j].ad
	})
	return dosyalar, toplam, nil
}

func (k *Kayit) eskiDosyalariTemizle(simdi time.Time) {
	dosyalar, _, err := kayitDosyalariniListele(k.klasor)
	if err != nil {
		return
	}
	// Yaz saati geçişlerinde gün kayması yaşanmaması için tarih farkı öğle saatinde kurulur.
	yil, ay, gun := simdi.Date()
	bugunOgle := time.Date(yil, ay, gun, 12, 0, 0, 0, time.UTC)
	enEskiKalan := bugunOgle.AddDate(0, 0, -(k.saklamaGunu - 1))

	for _, d := range dosyalar {
		fy, fa, fg := d.tarih.Date()
		dosyaOgle := time.Date(fy, fa, fg, 12, 0, 0, 0, time.UTC)
		if dosyaOgle.Before(enEskiKalan) {
			_ = os.Remove(d.yol)
		}
	}
}

func (k *Kayit) acilisBoyutunuDenetle() error {
	dosyalar, toplam, err := kayitDosyalariniListele(k.klasor)
	if err != nil {
		return err
	}
	for _, d := range dosyalar {
		if toplam <= k.azamiToplamBayt {
			return nil
		}
		if d.ad == k.acikAd {
			continue
		}
		if err := os.Remove(d.yol); err == nil {
			toplam -= d.boyut
		}
	}
	if toplam <= k.azamiToplamBayt {
		return nil
	}

	// Bugünün önceden birikmiş dosyası tek başına sınırı aşıyorsa döndürülüp silinir.
	if err := k.bugunuDondur(); err != nil {
		return err
	}
	_ = os.Remove(filepath.Join(k.klasor, donmusDosyaAdi(k.acikTarih)))
	return nil
}

func (k *Kayit) bugunuDondur() error {
	if k.dosya != nil {
		_ = k.dosya.Close()
		k.dosya = nil
		k.dosyaBilgi = nil
	}
	acikYol := filepath.Join(k.klasor, k.acikAd)
	donmusYol := filepath.Join(k.klasor, donmusDosyaAdi(k.acikTarih))
	if err := os.Rename(acikYol, donmusYol); err != nil {
		return err
	}
	f, fi, err := gunlukDosyaAc(acikYol)
	if err != nil {
		return err
	}
	k.dosya = f
	k.dosyaBilgi = fi
	return nil
}

func (k *Kayit) dosyaHazirla(simdi time.Time) (int64, error) {
	hedefTarih := simdi.Format(time.DateOnly)
	hedefAd := gunlukDosyaAdi(hedefTarih)
	gunDegisti := hedefTarih != k.acikTarih
	if gunDegisti && k.dosya != nil {
		_ = k.dosya.Close()
		k.dosya = nil
		k.dosyaBilgi = nil
	}

	yol := filepath.Join(k.klasor, hedefAd)
	if k.dosya != nil {
		// Klasör ya da dosya dışarıdan silinip taşındıysa eski tanımlayıcıya yazmaya devam edilmez.
		yoldaki, err := os.Lstat(yol)
		if err != nil || !yoldaki.Mode().IsRegular() || !os.SameFile(k.dosyaBilgi, yoldaki) {
			_ = k.dosya.Close()
			k.dosya = nil
			k.dosyaBilgi = nil
		} else {
			return yoldaki.Size(), nil
		}
	}

	if err := klasorHazirla(k.klasor); err != nil {
		return 0, err
	}
	if gunDegisti {
		k.eskiDosyalariTemizle(simdi)
	}
	f, fi, err := gunlukDosyaAc(yol)
	if err != nil {
		return 0, err
	}
	k.dosya = f
	k.dosyaBilgi = fi
	k.acikTarih = hedefTarih
	k.acikAd = hedefAd
	return fi.Size(), nil
}

func (k *Kayit) yazimOncesiYerAc(bugunBoyut, ekBayt int64) error {
	yariSinir := k.azamiToplamBayt / 2
	if bugunBoyut > 0 && bugunBoyut+ekBayt > yariSinir {
		if err := k.bugunuDondur(); err != nil {
			return err
		}
	}

	dosyalar, toplam, err := kayitDosyalariniListele(k.klasor)
	if err != nil {
		return err
	}
	for _, d := range dosyalar {
		if toplam+ekBayt <= k.azamiToplamBayt {
			break
		}
		if d.ad == k.acikAd {
			continue
		}
		if err := os.Remove(d.yol); err == nil {
			toplam -= d.boyut
		}
	}
	if toplam+ekBayt > k.azamiToplamBayt {
		return errors.New("satır kayıt boyut sınırına sığmıyor")
	}
	return nil
}
