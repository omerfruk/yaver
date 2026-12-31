package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	// logoListesi arayüzde boş durur; kullanıcının klasöründe logo varsa onların adlarıyla sunulur.
	logoListesi = "logolar.json"
	azamiLogo   = 100
	azamiLogoB  = 1 << 20
)

// logoAdi: Mac uygulaması ve telefon da yalnızca bu adları tanır (ProgramSimgesi.swift, program-simgesi.js).
var logoAdi = regexp.MustCompile(`^[a-z0-9-]+(\.tek)?\.(svg|png)$`)

// logolariOku, kullanıcının ajan programları için koyduğu logoları okur. Logolar şirketlerin markası
// olduğu için ikilide yoktur (belgeler/logolar.md). Klasör kullanıcınındır: okunamayan ya da tanınmayan
// dosya atlanır, servisin açılmasını engellemez.
func logolariOku(klasor fs.FS, gunluk *slog.Logger) (adlar []string, icerikler map[string][]byte) {
	adlar, icerikler = []string{}, map[string][]byte{}
	if klasor == nil {
		return adlar, icerikler
	}
	girdiler, err := fs.ReadDir(klasor, ".")
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			gunluk.Warn("program logoları okunamadı", "hata", err)
		}
		return adlar, icerikler
	}
	for _, girdi := range girdiler {
		// Bağ izlenmez: klasörün dışındaki bir dosya telefona sunulmasın.
		if !girdi.Type().IsRegular() || !logoAdi.MatchString(girdi.Name()) || len(adlar) == azamiLogo {
			continue
		}
		bilgi, err := girdi.Info()
		if err != nil || bilgi.Size() > azamiLogoB {
			gunluk.Warn("program logosu atlandı", "ad", girdi.Name())
			continue
		}
		icerik, err := fs.ReadFile(klasor, girdi.Name())
		if err != nil {
			gunluk.Warn("program logosu atlandı", "ad", girdi.Name())
			continue
		}
		adlar = append(adlar, girdi.Name())
		icerikler[girdi.Name()] = icerik
	}
	return adlar, icerikler
}

func logoUclari(klasor fs.FS, gunluk *slog.Logger) []uc {
	adlar, icerikler := logolariOku(klasor, gunluk)
	liste, _ := json.Marshal(adlar) // metin dizisi, hata veremez
	uclar := []uc{dosyaUcu("/"+logoListesi, logoListesi, liste)}
	for _, ad := range adlar {
		uclar = append(uclar, dosyaUcu("/logolar/"+ad, ad, icerikler[ad]))
	}
	return uclar
}

func dosyaUcu(yol, dosya string, icerik []byte) uc {
	return uc{Uc: yetki.Uc{Yontem: http.MethodGet, Yol: yol, Sinif: yetki.SinifKimlik}, isleyici: dosyaSun(dosya, icerik)}
}
