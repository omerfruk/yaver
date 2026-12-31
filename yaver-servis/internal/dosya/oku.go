package dosya

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"
)

type listeOgesi struct {
	bilgi      Bilgi
	tamDegisim time.Time
}

// Listele, paylaşım klasöründeki geçerli adlı en yeni en çok 1000 düz dosyayı
// değişiklik zamanına göre azalan, eşitlikte ada göre artan sırada döndürür.
func (k *Klasor) Listele() ([]Bilgi, error) {
	root, _, err := k.kokAc()
	if err != nil {
		return nil, err
	}
	defer root.Close()

	dizin, err := root.Open(".")
	if err != nil {
		return nil, hataSar("paylaşım klasörü okunamadı", err)
	}
	defer dizin.Close()

	// DirEntry.Info() yolu birleştirerek baktığı için yalnızca adlar alınır ve
	// her biri os.Root üzerinden Lstat ile denetlenir.
	adlar, err := dizin.Readdirnames(-1)
	if err != nil {
		return nil, hataSar("paylaşım klasörü okunamadı", err)
	}

	ogeler := make([]listeOgesi, 0, len(adlar))
	for _, ad := range adlar {
		if !AdGecerli(ad) {
			continue
		}
		fi, err := root.Lstat(ad)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, hataSar("dosya bilgisi alınamadı", err)
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		ogeler = append(ogeler, listeOgesi{
			bilgi:      bilgiOlustur(ad, fi),
			tamDegisim: fi.ModTime(),
		})
	}

	// Sıralama tam çözünürlüklü değişiklik zamanı ile ve 1000 sınırından önce
	// yapılır; dizin sırasına göre kesmek yeni eklenen dosyaları gizleyebilirdi.
	slices.SortFunc(ogeler, func(a, b listeOgesi) int {
		if c := b.tamDegisim.Compare(a.tamDegisim); c != 0 {
			return c
		}
		return strings.Compare(a.bilgi.Ad, b.bilgi.Ad)
	})

	if len(ogeler) > azamiListeOgesi {
		ogeler = ogeler[:azamiListeOgesi]
	}

	sonuc := make([]Bilgi, len(ogeler))
	for i := range ogeler {
		sonuc[i] = ogeler[i].bilgi
	}
	return sonuc, nil
}

// Oku, verilen addaki düz dosyayı salt okunur olarak açar ve akışla birlikte
// güncel dosya bilgisini döndürür.
func (k *Klasor) Oku(ad string) (Icerik, Bilgi, error) {
	if !AdGecerli(ad) {
		return nil, Bilgi{}, ErrAdGecersiz
	}

	root, _, err := k.kokAc()
	if err != nil {
		return nil, Bilgi{}, err
	}
	defer root.Close()

	lstatBilgi, err := root.Lstat(ad)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Bilgi{}, ErrYok
		}
		return nil, Bilgi{}, hataSar("dosya bilgisi alınamadı", err)
	}
	if !lstatBilgi.Mode().IsRegular() {
		return nil, Bilgi{}, ErrDuzDosyaDegil
	}

	if k.acmadanOnce != nil {
		k.acmadanOnce()
	}

	// os.Root, O_NOFOLLOW verilse bile kök içinde kalan sembolik bağı kendisi
	// izler; bu yüzden asıl koruma açma öncesi Lstat ve açma sonrası SameFile
	// denetimleridir. O_NONBLOCK ise araya adlandırılmış boru konursa açmanın
	// sonsuza dek beklemesini önler.
	f, err := root.OpenFile(ad, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Bilgi{}, ErrYok
		}
		if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.ENXIO) || errors.Is(err, syscall.EOPNOTSUPP) || errors.Is(err, syscall.EISDIR) {
			return nil, Bilgi{}, ErrDuzDosyaDegil
		}
		return nil, Bilgi{}, hataSar("dosya açılamadı", err)
	}

	acilanBilgi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, Bilgi{}, hataSar("açılan dosya bilgisi alınamadı", err)
	}
	// Sabit bağ (bağ sayısı > 1) bilerek okunur: kök içindeki düz dosyadır, onu
	// oraya kullanıcının kendi hesabından biri koymuştur ve servisin okuyabildiğini
	// o da okuyabilir; ayrıca Yaz'ın kendi Link adımı bir an için bağ sayısını 2 yapar.
	if !acilanBilgi.Mode().IsRegular() || !os.SameFile(lstatBilgi, acilanBilgi) {
		_ = f.Close()
		return nil, Bilgi{}, ErrDuzDosyaDegil
	}

	return f, bilgiOlustur(ad, acilanBilgi), nil
}
