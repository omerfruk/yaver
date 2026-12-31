package servis

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
)

// Bu Mac'in telefondaki kartında duran resmi. macOS onu modeliyle ve rengiyle bilir ama yalnızca
// uygulama isteyebilir; servis uygulamadan alır, telefona verir. Resim Apple'ındır:
// diske yazılmaz, yalnızca bellekte durur.

const (
	azamiGorselBayti = 512 << 10
	azamiGorselEni   = 2048
	gorselImzaBayti  = 8
)

type cihazGorseli struct {
	png  []byte
	imza string
}

// CihazGorseliBildirildi, resmi denetleyip saklar. Bozuk resim öncekini silmez ve kullanıcıya
// söylenmez: telefon o Mac'i kendi çizimiyle gösterir.
func (s *Servis) CihazGorseliBildirildi(resim []byte) {
	if err := gorselDenetle(resim); err != nil {
		s.hataKaydet("gorsel", err)
		return
	}
	ozet := sha256.Sum256(resim)
	s.gorsel.Store(&cihazGorseli{png: resim, imza: hex.EncodeToString(ozet[:gorselImzaBayti])})
}

func gorselDenetle(resim []byte) error {
	if len(resim) > azamiGorselBayti {
		return fmt.Errorf("görsel çok büyük: %d bayt", len(resim))
	}
	boyut, err := png.DecodeConfig(bytes.NewReader(resim))
	if err != nil {
		return fmt.Errorf("görsel PNG değil: %w", err)
	}
	if boyut.Width > azamiGorselEni || boyut.Height > azamiGorselEni {
		return fmt.Errorf("görsel çok geniş: %dx%d", boyut.Width, boyut.Height)
	}
	return nil
}

// CihazGorseli, uygulama henüz resim yollamadıysa (geliştirme kipi) boş döner.
func (s *Servis) CihazGorseli() (resim []byte, imza string) {
	if g := s.gorsel.Load(); g != nil {
		return g.png, g.imza
	}
	return nil, ""
}
