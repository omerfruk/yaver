// Package ayar, servisin yeniden açılınca hatırlaması gereken seçimleri saklar.
package ayar

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const (
	dosyaSurumu     = 1
	klasorIzni      = 0o700
	dosyaIzni       = 0o600
	azamiDosyaBayti = 64 << 10
)

// Ayar, saklanan seçimlerdir. Sıfır değeri ilk açılıştaki hâldir.
type Ayar struct {
	// Erisim, kullanıcının uzaktan erişim anahtarını bıraktığı konumdur.
	Erisim bool
}

type dosyaYapisi struct {
	Surum  int  `json:"surum"`
	Erisim bool `json:"erisim"`
}

// Oku, dosyadaki ayarı döndürür; dosya yoksa sıfır değeri ve nil döner. Okunamayan ya da
// tanınmayan dosyada da sıfır değeri döner: emin olunamayan ayar erişimi açık bırakmamalıdır.
func Oku(dosya string) (Ayar, error) {
	// O_NONBLOCK, dosyanın yerinde adlandırılmış boru varken açılışın takılmasını önler.
	f, err := os.OpenFile(dosya, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Ayar{}, nil
		}
		return Ayar{}, fmt.Errorf("ayar dosyası açılamadı: %w", err)
	}
	defer f.Close()

	veri, err := io.ReadAll(io.LimitReader(f, azamiDosyaBayti))
	if err != nil {
		return Ayar{}, fmt.Errorf("ayar dosyası okunamadı: %w", err)
	}
	var icerik dosyaYapisi
	if err := json.Unmarshal(veri, &icerik); err != nil {
		return Ayar{}, errors.New("ayar dosyası bozuk: geçersiz JSON")
	}
	if icerik.Surum != dosyaSurumu {
		return Ayar{}, fmt.Errorf("ayar dosyası bozuk: desteklenmeyen sürüm %d", icerik.Surum)
	}
	return Ayar{Erisim: icerik.Erisim}, nil
}

// Yaz, ayarı atomik olarak saklar: yarıda kesilen yazım eski dosyayı bozmaz.
func Yaz(dosya string, a Ayar) error {
	veri, err := json.Marshal(dosyaYapisi{Surum: dosyaSurumu, Erisim: a.Erisim})
	if err != nil {
		return fmt.Errorf("ayar kodlanamadı: %w", err)
	}

	klasor := filepath.Dir(dosya)
	if err := os.MkdirAll(klasor, klasorIzni); err != nil {
		return fmt.Errorf("ayar klasörü hazırlanamadı: %w", err)
	}
	gecici, err := os.CreateTemp(klasor, ".ayarlar-*.tmp")
	if err != nil {
		return fmt.Errorf("geçici ayar dosyası oluşturulamadı: %w", err)
	}
	// Ad değiştirme başarılıysa bu yolda dosya kalmaz ve silme etkisizdir.
	defer os.Remove(gecici.Name())

	yazimHatasi := func() error {
		if err := gecici.Chmod(dosyaIzni); err != nil {
			return err
		}
		if _, err := gecici.Write(append(veri, '\n')); err != nil {
			return err
		}
		return gecici.Sync()
	}()
	if err := errors.Join(yazimHatasi, gecici.Close()); err != nil {
		return fmt.Errorf("geçici ayar dosyası yazılamadı: %w", err)
	}
	if err := os.Rename(gecici.Name(), dosya); err != nil {
		return fmt.Errorf("ayar dosyası değiştirilemedi: %w", err)
	}
	return nil
}
