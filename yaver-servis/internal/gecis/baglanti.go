package gecis

import (
	"cmp"
	"errors"
	"slices"
	"sync"
	"time"
)

// KesmeNedeni, kesilen bağlantının köprüsüne nedenini söyler; telefon kendiliğinden yeniden
// bağlanıp bağlanmayacağına buna göre karar verir.
type KesmeNedeni int

const (
	// KesmeErisimBitti, uzaktan erişimin kapandığını belirtir.
	KesmeErisimBitti KesmeNedeni = iota + 1

	// KesmeKullanici, kullanıcının bu bağlantıyı kestiğini belirtir; cihaz yeniden bağlanabilir.
	KesmeKullanici
)

// BaglantiEkle, yeni bir açık bağlantıyı deftere işler ve bağlantı kapandığında kaydı
// temizleyecek birak işlevini döndürür. Bilet harcandıktan sonra cihazın bağlantıları
// kesildiyse (Kes, HepsiniKes) reddeder: kesme, bileti harcanmış ama daha buraya varmamış
// köprüyü göremez; bu denetim olmasa o köprü kesmeden sağ çıkardı.
//
// kapat başka bir goroutine'den, en çok bir kez çağrılır ve hızlı dönmelidir. Cihaz o anda
// kesiliyorsa kapat, bu yöntem daha dönmeden ya da birak döndükten hemen sonra da
// çağrılabilir; bu yüzden kapatılmış bağlantıyı yeniden kapatmaya dayanıklı olmalı ve
// birak değişkeninin atanmış olduğuna güvenmemelidir (kaydı zaten silinmiştir, birak gerekmez).
func (d *Defter) BaglantiEkle(cihazID string, kusak Kusak, tur Tur, kapat func(KesmeNedeni)) (birak func(), err error) {
	if cihazID == "" {
		return nil, ErrCihazBos
	}
	if !turGecerli(tur) {
		return nil, ErrTurGecersiz
	}
	if kapat == nil {
		// Kesilemeyen bağlantı kabul edilirse "Bağlantıyı Kes" o telefonu dışarı atamaz.
		return nil, errors.New("bağlantı kapatma işlevi boş olamaz")
	}

	d.kilit.Lock()
	if err := d.kesmeHatasiKilitsiz(cihazID, kusak); err != nil {
		d.kilit.Unlock()
		return nil, err
	}

	d.sonrakiBaglantiSira++
	sira := d.sonrakiBaglantiSira
	d.baglantilar[sira] = &acikBaglanti{
		sira: sira,
		bilgi: Baglanti{
			CihazID:   cihazID,
			Tur:       tur,
			Baslangic: d.saat().UTC().Truncate(time.Second),
		},
		kapat: kapat,
	}
	d.kilit.Unlock()

	d.bildirGonder()

	birak = func() {
		d.kilit.Lock()
		_, varMi := d.baglantilar[sira]
		if varMi {
			delete(d.baglantilar, sira)
		}
		d.kilit.Unlock()

		if varMi {
			d.bildirGonder()
		}
	}
	return birak, nil
}

// Kusak, bir biletin harcandığı ya da bir işin başladığı andaki kesme sırasıdır.
type Kusak uint64

// SimdikiKusak, biletsiz başlayan uzun işler (yükleme) içindir: iş başlarken alınır,
// sürerken KusakGecerli ile sorulur.
func (d *Defter) SimdikiKusak() Kusak {
	d.kilit.Lock()
	defer d.kilit.Unlock()
	return Kusak(d.kesmeSirasi)
}

// KusakGecerli, verilen kuşaktan bu yana cihazın bağlantılarının kesilmediğini söyler. Deftere
// bağlantı olarak işlenmeyen uzun işler (dosya aktarımı) kesilen telefon için sürmesin diye
// parça parça bunu sorar.
func (d *Defter) KusakGecerli(cihazID string, kusak Kusak) bool {
	d.kilit.Lock()
	defer d.kilit.Unlock()
	return d.kesmeHatasiKilitsiz(cihazID, kusak) == nil
}

// kesmeHatasiKilitsiz, verilen kuşaktan sonra cihazı kapsayan bir kesme olduysa nedenini döner.
func (d *Defter) kesmeHatasiKilitsiz(cihazID string, kusak Kusak) error {
	switch {
	case d.erisimKesme > uint64(kusak):
		return ErrErisimBitti
	case max(d.genelKesme, d.cihazKesme[cihazID]) > uint64(kusak):
		return ErrKesildi
	default:
		return nil
	}
}

// Baglantilar, şu anda açık olan bağlantıların ekleniş sırasıyla bağımsız bir kopyasını döndürür.
func (d *Defter) Baglantilar() []Baglanti {
	d.kilit.Lock()
	sirali := make([]*acikBaglanti, 0, len(d.baglantilar))
	for _, bag := range d.baglantilar {
		sirali = append(sirali, bag)
	}
	d.kilit.Unlock()

	slices.SortFunc(sirali, func(a, b *acikBaglanti) int {
		return cmp.Compare(a.sira, b.sira)
	})

	sonuc := make([]Baglanti, len(sirali))
	for i, bag := range sirali {
		sonuc[i] = bag.bilgi
	}
	return sonuc
}

// BagliSayisi, şu anda açık olan bağlantı sayısını döndürür.
func (d *Defter) BagliSayisi() int {
	d.kilit.Lock()
	defer d.kilit.Unlock()

	return len(d.baglantilar)
}

// HepsiniKes, uzaktan erişim kapanırken bütün açık bağlantıları keser ve bekleyen bütün
// biletleri siler.
func (d *Defter) HepsiniKes() {
	d.kilit.Lock()
	kapatilacaklar := d.baglantilariAyirKilitsiz("")
	// Ayırma bunu kullanıcının toplu kesmesi saymıştır; neden erişimin kapanmasıdır.
	d.erisimKesme = d.kesmeSirasi
	d.kilit.Unlock()
	d.ayrilanlariKapat(kapatilacaklar, KesmeErisimBitti)
}

// Kes, cihazın açık bağlantılarını keser ve kaçının kesildiğini döndürür; cihazID boşsa bütün
// cihazlarınkini keser. Bekleyen biletler de silinir, yoksa telefon az önce aldığı biletle
// kesildiği anda geri dönerdi.
func (d *Defter) Kes(cihazID string) (kesilen int) {
	d.kilit.Lock()
	kapatilacaklar := d.baglantilariAyirKilitsiz(cihazID)
	d.kilit.Unlock()
	d.ayrilanlariKapat(kapatilacaklar, KesmeKullanici)
	return len(kapatilacaklar)
}

// baglantilariAyirKilitsiz, cihazın bağlantılarını ve biletlerini defterden çıkarır; cihazID
// boşsa bütün cihazlarınkini. Dönen işlevler kilit bırakıldıktan sonra çağrılmalıdır.
func (d *Defter) baglantilariAyirKilitsiz(cihazID string) []func(KesmeNedeni) {
	d.kesmeSirasi++
	if cihazID == "" {
		d.genelKesme = d.kesmeSirasi
	} else {
		d.cihazKesme[cihazID] = d.kesmeSirasi
	}
	for ozet, kayit := range d.biletler {
		if cihazID == "" || kayit.cihazID == cihazID {
			delete(d.biletler, ozet)
		}
	}
	var kapatilacaklar []func(KesmeNedeni)
	for sira, bag := range d.baglantilar {
		if cihazID == "" || bag.bilgi.CihazID == cihazID {
			kapatilacaklar = append(kapatilacaklar, bag.kapat)
			delete(d.baglantilar, sira)
		}
	}
	return kapatilacaklar
}

func (d *Defter) ayrilanlariKapat(kapatlar []func(KesmeNedeni), neden KesmeNedeni) {
	if len(kapatlar) == 0 {
		return
	}
	hepsiniKapat(kapatlar, neden)
	d.bildirGonder()
}

// hepsiniKapat, her kapat işlevini ayrı goroutine'de çalıştırıp hepsini bekler;
// yanıt vermeyen bir bağlantının kapanışı diğer bağlantıların kesilmesini geciktirmez.
func hepsiniKapat(kapatlar []func(KesmeNedeni), neden KesmeNedeni) {
	var bekle sync.WaitGroup
	for _, kapat := range kapatlar {
		bekle.Go(func() { kapat(neden) })
	}
	bekle.Wait()
}
