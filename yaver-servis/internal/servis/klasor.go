package servis

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
)

const klasorIzni = 0o700

// Klasorler, servisin yazdığı iki yerdir.
type Klasorler struct {
	Veri  string
	Kayit string

	// bizim, klasörün Yaver'in kendi klasörü olduğunu söyler; --veri ile verilen klasör
	// kullanıcının başka işlerde de kullandığı bir yer olabilir.
	bizim bool
}

// KlasorSec, verilen klasör yoksa varsayılanları seçer. Geliştirme kipi ayrı klasör kullanır:
// aynı ayarı iki servis yazarsa birinin erişim seçimi öbürününkini ezer.
func KlasorSec(gelistirme bool, veri string) (Klasorler, error) {
	if veri != "" {
		tamYol, err := filepath.Abs(veri)
		if err != nil {
			return Klasorler{}, fmt.Errorf("veri klasörü çözülemedi: %w", err)
		}
		return Klasorler{Veri: tamYol, Kayit: filepath.Join(tamYol, "kayit")}, nil
	}

	ev, err := os.UserHomeDir()
	if err != nil {
		return Klasorler{}, fmt.Errorf("ev klasörü bulunamadı: %w", err)
	}
	kayitKlasoru, err := kayit.VarsayilanKlasor()
	if err != nil {
		return Klasorler{}, fmt.Errorf("kayıt klasörü bulunamadı: %w", err)
	}
	k := Klasorler{
		Veri:  filepath.Join(ev, "Library", "Application Support", "Yaver"),
		Kayit: kayitKlasoru,
		bizim: true,
	}
	if gelistirme {
		k.Veri += "-gelistirme"
		k.Kayit = filepath.Join(k.Kayit, "gelistirme")
	}
	return k, nil
}

// VeriHazirla, veri klasörünü yalnızca sahibine açık oluşturur. Kendi klasörümüzün geniş
// kalmış izni daraltılır, verilen klasörünkine dokunulmaz.
func (k Klasorler) VeriHazirla() error {
	if err := os.MkdirAll(k.Veri, klasorIzni); err != nil {
		return err
	}
	if !k.bizim {
		return nil
	}
	return os.Chmod(k.Veri, klasorIzni)
}
