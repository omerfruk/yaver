package dosya

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
)

// Yaz, kaynak akışını paylaşım klasörüne güvenli biçimde yazar. Aynı adda bir
// girdi zaten varsa üstüne yazmaz; "ad (2).uzanti" biçiminde yeni ad seçer ve
// yerleştirilen son dosya bilgisini döndürür.
func (k *Klasor) Yaz(ad string, kaynak io.Reader) (Bilgi, error) {
	if !AdGecerli(ad) {
		return Bilgi{}, ErrAdGecersiz
	}
	if kaynak == nil {
		return Bilgi{}, errors.New("kaynak akışı boş olamaz")
	}

	root, kokBilgi, err := k.kokAc()
	if err != nil {
		return Bilgi{}, err
	}
	defer root.Close()

	geciciAd, err := geciciAdUret()
	if err != nil {
		return Bilgi{}, hataSar("geçici dosya adı üretilemedi", err)
	}

	gecici, err := root.OpenFile(geciciAd, os.O_WRONLY|os.O_CREATE|os.O_EXCL, geciciDosyaIzni)
	if err != nil {
		return Bilgi{}, hataSar("geçici dosya oluşturulamadı", err)
	}

	geciciKapali := false
	yerlestirildi := false
	defer func() {
		if !geciciKapali {
			_ = gecici.Close()
		}
		if !yerlestirildi {
			_ = root.Remove(geciciAd)
		}
	}()

	var hedef io.Writer = gecici
	if k.yaziciSar != nil {
		hedef = k.yaziciSar(gecici)
	}
	if err := sinirliKopyala(hedef, kaynak, k.azamiBoyut); err != nil {
		return Bilgi{}, err
	}

	if err := gecici.Sync(); err != nil {
		return Bilgi{}, hataSar("geçici dosya diske işlenemedi", err)
	}
	// İzin tanıtıcı üzerinden verilir; süreç umask'ı son dosya iznini daraltamaz.
	if err := gecici.Chmod(sonDosyaIzni); err != nil {
		return Bilgi{}, hataSar("dosya izni ayarlanamadı", err)
	}
	dosyaBilgi, err := gecici.Stat()
	if err != nil {
		return Bilgi{}, hataSar("dosya bilgisi alınamadı", err)
	}
	geciciKapali = true
	if err := gecici.Close(); err != nil {
		return Bilgi{}, hataSar("geçici dosya kapatılamadı", err)
	}

	// Yükleme sürerken paylaşım klasörü taşındıysa ya da değiştirildiyse dosya
	// eski klasörde "başarıyla" kaybolmasın diye yerleştirmeden önce yeniden doğrulanır.
	guncelKok, err := os.Lstat(k.kok)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Bilgi{}, ErrKokGecersiz
		}
		return Bilgi{}, hataSar("paylaşım klasörü denetlenemedi", err)
	}
	if guncelKok.Mode()&os.ModeSymlink != 0 || !guncelKok.IsDir() {
		return Bilgi{}, ErrKokGecersiz
	}
	if !os.SameFile(guncelKok, kokBilgi) {
		return Bilgi{}, ErrKokGecersiz
	}
	// Geçici ad yükleme sürerken başka bir girdiyle değiştirildiyse Link onu
	// yerleştirir ve kaybolan yükleme başarılı görünürdü.
	geciciBilgi, err := root.Lstat(geciciAd)
	if err != nil {
		return Bilgi{}, hataSar("geçici dosya denetlenemedi", err)
	}
	if !os.SameFile(geciciBilgi, dosyaBilgi) {
		return Bilgi{}, errors.New("geçici dosya yükleme sürerken değişti")
	}

	// Link hedef ad zaten varsa EEXIST ile başarısız olan atomik işlemdir;
	// Rename gibi üstüne yazmaz ve "var mı bak, sonra taşı" yarışı oluşturmaz.
	var sonAd string
	for deneme := 1; deneme <= azamiCakismaAdayi; deneme++ {
		aday := ad
		if deneme > 1 {
			aday = cakismaAdi(ad, deneme)
		}
		err := root.Link(geciciAd, aday)
		if err == nil {
			sonAd = aday
			yerlestirildi = true
			break
		}
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return Bilgi{}, hataSar("dosya yerleştirilemedi", err)
	}
	if !yerlestirildi {
		return Bilgi{}, errors.New("uygun dosya adı bulunamadı")
	}

	// Asıl ad artık yerinde; geçici adın silinmesi başarısız olursa yükleme
	// yine de tamamlanmıştır, kalan izi sonraki açılışta geçici temizliği kaldırır.
	_ = root.Remove(geciciAd)

	return bilgiOlustur(sonAd, dosyaBilgi), nil
}

func geciciAdUret() (string, error) {
	var rastgele [geciciRastgeleBayt]byte
	if _, err := rand.Read(rastgele[:]); err != nil {
		return "", err
	}
	return geciciOnEk + hex.EncodeToString(rastgele[:]), nil
}

// sinirliKopyala, kaynağın bildirdiği boyuta güvenmeden yalnızca gerçekten okunan
// baytları sayar ve kaynak ile disk hatalarını birbirinden ayırır.
func sinirliKopyala(hedef io.Writer, kaynak io.Reader, azamiBayt int64) error {
	tampon := make([]byte, kopyaTamponBoyutu)
	var okunan int64

	for {
		kalan := azamiBayt - okunan + 1
		istek := int(min(int64(len(tampon)), kalan))

		n, rerr := kaynak.Read(tampon[:istek])
		if n > 0 {
			okunan += int64(n)
			if okunan > azamiBayt {
				return ErrCokBuyuk
			}
			wn, werr := hedef.Write(tampon[:n])
			if werr != nil {
				return hataSar("geçici dosya yazılamadı", werr)
			}
			if wn != n {
				return hataSar("geçici dosya yazılamadı", io.ErrShortWrite)
			}
		}
		if rerr != nil {
			// Yalnızca çıplak io.EOF akışın sonudur; onu saran hata kopmuş bir
			// bağlantı olabilir ve yarım dosya tamamlanmış sayılırdı.
			if rerr == io.EOF {
				return nil
			}
			// Kaynağın hatası soyulmaz: ne olduğunu çağıran kendi türüyle tanır.
			return fmt.Errorf("%w: %w", ErrKaynak, rerr)
		}
	}
}

func (k *Klasor) gecicileriTemizle(root *os.Root) {
	dizin, err := root.Open(".")
	if err != nil {
		return
	}
	defer dizin.Close()

	adlar, err := dizin.Readdirnames(-1)
	if err != nil {
		return
	}

	esik := k.saat().Add(-geciciSaklamaSuresi)
	for _, ad := range adlar {
		if !geciciAdMi(ad) {
			continue
		}
		fi, err := root.Lstat(ad)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if fi.ModTime().Before(esik) {
			_ = root.Remove(ad)
		}
	}
}
