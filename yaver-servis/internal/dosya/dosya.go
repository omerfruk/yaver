// Package dosya, telefon ile Mac arasında paylaşılan tek klasörün güvenli
// okuma, listeleme ve yazma işlemlerini yönetir.
package dosya

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Paket dışına döndürülen temel hata değerleri.
var (
	ErrAdGecersiz    = errors.New("dosya adı geçersiz")
	ErrYok           = errors.New("dosya bulunamadı")
	ErrCokBuyuk      = errors.New("dosya boyut sınırını aşıyor")
	ErrKokGecersiz   = errors.New("paylaşım klasörü geçersiz")
	ErrDuzDosyaDegil = errors.New("yol düz bir dosya değil")
	// ErrKaynak, Yaz'a verilen akışın kendisi hata verdiğinde döner (kopan bağlantı,
	// dolan süre); diskle ilgisi yoktur. Akışın kendi hatası da zincirde durur.
	ErrKaynak = errors.New("kaynak okunamadı")
)

// AzamiBoyut, tek bir dosyada izin verilen en büyük bayt boyutudur (2 GB).
const AzamiBoyut = 2 << 30

const (
	klasorIzni          = os.FileMode(0o700)
	geciciDosyaIzni     = os.FileMode(0o600)
	sonDosyaIzni        = os.FileMode(0o644)
	azamiListeOgesi     = 1000
	azamiCakismaAdayi   = 10000
	geciciOnEk          = ".yaver-yukleme-"
	geciciRastgeleBayt  = 16
	geciciHexUzunlugu   = geciciRastgeleBayt * 2
	geciciSaklamaSuresi = 24 * time.Hour
	kopyaTamponBoyutu   = 32 * 1024
)

// Bilgi, paylaşım klasöründeki bir dosyanın özet bilgisidir.
type Bilgi struct {
	Ad      string    `json:"ad"`
	Boyut   int64     `json:"boyut"`
	Degisim time.Time `json:"degisim"`
}

// Icerik, okunmak üzere açılan bir dosyanın akış arayüzüdür.
type Icerik = io.ReadSeekCloser

// Secenek, Ac çağrısında Klasor davranışını yapılandırır.
type Secenek func(*Klasor)

// Klasor, tek bir paylaşım klasörü üzerindeki dosya işlemlerini yönetir.
// Kurulduktan sonra değişmez ve eşzamanlı kullanıma uygundur.
type Klasor struct {
	kok        string
	azamiBoyut int64
	saat       func() time.Time

	// Test kancaları: üretimde nil kalır, yarış ve disk dolu durumlarını sınamak içindir.
	acmadanOnce    func()
	kokAcmadanOnce func()
	yaziciSar      func(io.Writer) io.Writer
}

// SinirIle, yüklenebilecek azami dosya boyutunu daraltır.
// 0 < bayt < AzamiBoyut değilse sınır AzamiBoyut olarak kalır; sınırı genişletmez.
func SinirIle(bayt int64) Secenek {
	return func(k *Klasor) {
		if bayt > 0 && bayt < k.azamiBoyut {
			k.azamiBoyut = bayt
		}
	}
}

// SaatIle, geçici dosya temizliğinde kullanılacak zaman kaynağını belirler.
// nil verilirse yok sayılır.
func SaatIle(saat func() time.Time) Secenek {
	return func(k *Klasor) {
		if saat != nil {
			k.saat = saat
		}
	}
}

// VarsayilanKok, kullanıcının ev dizini altındaki varsayılan paylaşım klasörü
// yolunu döndürür; klasörü oluşturmaz.
func VarsayilanKok() (string, error) {
	ev, err := os.UserHomeDir()
	if err != nil {
		return "", hataSar("ev dizini bulunamadı", err)
	}
	return filepath.Join(ev, "Downloads", "Yaver"), nil
}

// Ac, verilen mutlak paylaşım klasörünü doğrular, yoksa oluşturur ve süresi
// dolmuş geçici yükleme dosyalarını temizleyerek bir Klasor döndürür.
func Ac(kok string, secenekler ...Secenek) (*Klasor, error) {
	if kok == "" || !filepath.IsAbs(kok) {
		return nil, ErrKokGecersiz
	}

	// Sondaki ayırıcı (ör. "bag/") Lstat'ın sembolik bağı izlemesine yol açar;
	// bağ denetiminin atlatılmaması için yol önce temizlenir.
	temizKok := filepath.Clean(kok)

	k := &Klasor{
		kok:        temizKok,
		azamiBoyut: AzamiBoyut,
		saat:       time.Now,
	}
	for _, secenek := range secenekler {
		if secenek != nil {
			secenek(k)
		}
	}

	root, _, err := k.kokAc()
	if err != nil {
		return nil, err
	}
	defer root.Close()

	k.gecicileriTemizle(root)
	return k, nil
}

// kokAc, paylaşım klasörünü her çağrıda yeniden doğrular ve açar.
// os.Root klasöre tanıtıcıyla bağlı olduğundan saklanmaz: klasör Çöp Sepeti'ne
// taşınırsa saklanan bir Root sessizce çöpteki klasöre yazmayı sürdürürdü.
// Her çağrıda açmak silinen klasörün yeniden oluşmasını sağlar ve taşınan
// klasörün izlenmesini engeller.
func (k *Klasor) kokAc() (*os.Root, os.FileInfo, error) {
	bilgi, err := os.Lstat(k.kok)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, hataSar("paylaşım klasörü denetlenemedi", err)
		}
		if err := os.MkdirAll(k.kok, klasorIzni); err != nil {
			return nil, nil, hataSar("paylaşım klasörü oluşturulamadı", err)
		}
		bilgi, err = os.Lstat(k.kok)
		if err != nil {
			return nil, nil, hataSar("paylaşım klasörü denetlenemedi", err)
		}
	}

	if bilgi.Mode()&os.ModeSymlink != 0 || !bilgi.IsDir() {
		return nil, nil, ErrKokGecersiz
	}

	if k.kokAcmadanOnce != nil {
		k.kokAcmadanOnce()
	}

	root, err := os.OpenRoot(k.kok)
	if err != nil {
		return nil, nil, hataSar("paylaşım klasörü açılamadı", err)
	}

	// OpenRoot son bileşendeki bağı izler; Lstat ile arasında kök bağa çevrildiyse
	// açılan klasör az önce bakılan klasör değildir.
	acilanBilgi, err := root.Stat(".")
	if err != nil {
		_ = root.Close()
		return nil, nil, hataSar("paylaşım klasörü doğrulanamadı", err)
	}
	if !os.SameFile(bilgi, acilanBilgi) {
		_ = root.Close()
		return nil, nil, ErrKokGecersiz
	}

	return root, acilanBilgi, nil
}

func bilgiOlustur(ad string, fi os.FileInfo) Bilgi {
	return Bilgi{
		Ad:      ad,
		Boyut:   fi.Size(),
		Degisim: time.Unix(fi.ModTime().Unix(), 0).UTC(),
	}
}

// asilHata, ev yolu ya da dosya adı sızdırabilen *fs.PathError ve *os.LinkError
// sarmalayıcılarını soyarak alttaki temel hataya indirir; errors.Is denetimleri korunur.
func asilHata(err error) error {
	for err != nil {
		var yolHatasi *fs.PathError
		if errors.As(err, &yolHatasi) && yolHatasi.Err != nil {
			err = yolHatasi.Err
			continue
		}
		var bagHatasi *os.LinkError
		if errors.As(err, &bagHatasi) && bagHatasi.Err != nil {
			err = bagHatasi.Err
			continue
		}
		return err
	}
	return nil
}

func hataSar(mesaj string, err error) error {
	asil := asilHata(err)
	if asil == nil {
		return errors.New(mesaj)
	}
	return fmt.Errorf("%s: %w", mesaj, asil)
}
