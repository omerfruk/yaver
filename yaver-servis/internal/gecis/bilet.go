package gecis

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"time"
)

const (
	biletSuresi         = 30 * time.Second
	cihazBasiAzamiBilet = 16
)

// BiletVer, cihaz ve belirtilen bağlantı türü için 30 saniye geçerli tek kullanımlık bir
// bilet üretir.
func (d *Defter) BiletVer(cihazID string, tur Tur) (string, error) {
	// Dosya bileti buradan verilmez: hedefsiz bir dosya bileti her dosyayı açardı.
	if !turGecerli(tur) {
		return "", ErrTurGecersiz
	}
	return d.biletVer(cihazID, tur, "")
}

// DosyaBiletiVer, cihaza yalnızca verilen addaki dosyayı indirebileceği 30 saniye geçerli
// tek kullanımlık bir bilet üretir. Adın geçerliliğine çağıran bakar;
// boş ad bileti hedefsiz bırakacağı için reddedilir.
func (d *Defter) DosyaBiletiVer(cihazID, ad string) (string, error) {
	if ad == "" {
		return "", ErrTurGecersiz
	}
	return d.biletVer(cihazID, TurDosya, ad)
}

func (d *Defter) biletVer(cihazID string, tur Tur, hedef string) (string, error) {
	if cihazID == "" {
		return "", ErrCihazBos
	}

	d.kilit.Lock()
	defer d.kilit.Unlock()

	simdi := d.saat()
	d.suresiGecenBiletleriSupurKilitsiz(simdi)

	var ham [gizliBaytUzunlugu]byte
	if _, err := io.ReadFull(d.rastgele, ham[:]); err != nil {
		return "", fmt.Errorf("bağlantı bileti üretilemedi: %w", err)
	}
	ozet := sha256.Sum256(ham[:])
	metin := base64.RawURLEncoding.EncodeToString(ham[:])
	clear(ham[:])

	d.cihazBiletSiniriniUygulaKilitsiz(cihazID)

	d.sonrakiBiletSira++
	d.biletler[ozet] = biletKaydi{
		cihazID:   cihazID,
		tur:       tur,
		hedef:     hedef,
		baslangic: simdi,
		sira:      d.sonrakiBiletSira,
	}
	return metin, nil
}

// BiletKullan, bileti tüketerek doğrulamaya çalışır. Bilet bulunduğu anda silinir; tür yanlış
// ya da süresi geçmiş olsa bile yeniden kullanılamaz. kusak, biletin harcandığı andaki kesme
// kuşağıdır: köprü bağlantıyı onunla ekler ki arada kesilen telefon içeri giremesin.
func (d *Defter) BiletKullan(bilet string, tur Tur) (cihazID string, kusak Kusak, tamam bool) {
	return d.biletKullan(bilet, tur, "")
}

// DosyaBiletiKullan, dosya biletini tüketir; bilet yalnızca verildiği adla geçer.
// Başka adla denenen bilet de silinir: ele geçen bir bilet ad ad yoklanamaz.
func (d *Defter) DosyaBiletiKullan(bilet, ad string) (cihazID string, kusak Kusak, tamam bool) {
	if ad == "" {
		return "", 0, false
	}
	return d.biletKullan(bilet, TurDosya, ad)
}

func (d *Defter) biletKullan(bilet string, tur Tur, hedef string) (string, Kusak, bool) {
	ham, ok := gizliCoz(bilet)
	if !ok {
		return "", 0, false
	}
	ozet := sha256.Sum256(ham[:])
	clear(ham[:])

	d.kilit.Lock()
	defer d.kilit.Unlock()

	kayit, varMi := d.biletler[ozet]
	if !varMi {
		return "", 0, false
	}
	// Başarısız denemelerin aynı bileti farklı türle yoklayamaması için bulunduğu anda silinir.
	delete(d.biletler, ozet)

	if kayit.tur != tur || kayit.hedef != hedef || suresiDoldu(kayit.baslangic, d.saat(), biletSuresi) {
		return "", 0, false
	}
	return kayit.cihazID, Kusak(d.kesmeSirasi), true
}

func (d *Defter) suresiGecenBiletleriSupurKilitsiz(simdi time.Time) {
	for ozet, kayit := range d.biletler {
		if suresiDoldu(kayit.baslangic, simdi, biletSuresi) {
			delete(d.biletler, ozet)
		}
	}
}

func (d *Defter) cihazBiletSiniriniUygulaKilitsiz(cihazID string) {
	for {
		sayi := 0
		var enEskiOzet [sha256.Size]byte
		var enEskiKayit biletKaydi
		bulundu := false

		for ozet, kayit := range d.biletler {
			if kayit.cihazID != cihazID {
				continue
			}
			sayi++
			if !bulundu || biletDahaEski(kayit, enEskiKayit) {
				enEskiOzet = ozet
				enEskiKayit = kayit
				bulundu = true
			}
		}

		if sayi < cihazBasiAzamiBilet || !bulundu {
			return
		}
		delete(d.biletler, enEskiOzet)
	}
}

func biletDahaEski(a, b biletKaydi) bool {
	if a.baslangic.Before(b.baslangic) {
		return true
	}
	if b.baslangic.Before(a.baslangic) {
		return false
	}
	return a.sira < b.sira
}
