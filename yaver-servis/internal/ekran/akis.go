package ekran

import (
	"context"
	"encoding/binary"
	"sync"
	"time"
)

// Ekran Paylaşma her kare isteğine, ekranın değişen yerlerinden yalnızca birini yollar ve
// yerleri sırayla dolaşır. Ekranda on küçük şey kıpırdıyorsa dokunulan yer on istek sonra gelir;
// istekleri telefon yolladığından her biri bir gidiş dönüş sürer ve tık yarım saniye geç görünür.
//
// Apple'ın kendi istemcisi bunu, sunucudan değişeni kendiliğinden yollamasını isteyerek aşar
// (tür 9). Köprü aynı iletiyi telefon dokununca araya koyar. Sınırsız bırakılsaydı yavaş ağda
// eski kareler birikirdi: telefon her kareyi işleyince yenisini ister, köprü bu istekleri onay
// sayar ve yoldaki veri sınırı aşınca kendiliğinden yollamayı durdurur. Telefonun istekleri hep
// iletilir; sunucu tür 9'u bilmese görüntü eskisi gibi gelir.

const (
	// etkilesim: son dokunuştan sonra bu kadar. Ekran hep kıpırdıyorsa kendiliğinden yollama
	// birkaç kat veri harcar; bakarken değil, kullanırken değer.
	etkilesim = 3 * time.Second
	// azamiYolda, telefonun daha işlemediği veridir: hızlı ağı doldurur, 10 Mbit/sn'lik ağda
	// 0,15 saniyeden çok biriktirmez.
	azamiYolda = 192 << 10
	// kareAraligi, iki parça arasındaki milisaniyedir.
	kareAraligi = 1
	otoKapali   = 0xffffffff

	azamiAdBoyu = 4 << 10
)

// akis, köprüden geçen iki yönü izler ve kendiliğinden yollamayı açıp kapatır. İçeriğe bakmaz:
// yalnızca iletilerin nerede bittiğini bilir. Tanımadığı bir şey görürse izlemeyi bırakır,
// köprü eskisi gibi aynen taşır.
type akis struct {
	yaz   func([]byte) error
	simdi func() time.Time

	// yazma, Ekran Paylaşma'ya yazanın elindedir: araya giren ileti telefonunkini bölmesin.
	yazma sync.Mutex
	uyari chan struct{}

	// durum'u tutan hiçbir yerde ağ beklenmez.
	durum       sync.Mutex
	mac         cozucu
	telefon     cozucu
	iletiBasi   bool
	en, boy     uint16
	dikdortgen  int
	bitenler    []uint64 // telefonun daha işlemediği güncellemelerin bittiği yer
	islenen     uint64
	kareIslendi bool
	sonGirdi    time.Time
	dolu        bool
	acik        bool
	acikEn      uint16
	acikBoy     uint16
}

func yeniAkis(yaz func([]byte) error) *akis {
	a := &akis{yaz: yaz, simdi: time.Now, uyari: make(chan struct{}, 1)}
	a.mac = cozucu{adim: a.sunucuTanitimi, gerek: 24}
	a.telefon = cozucu{adim: a.istemciTanitimi, gerek: 1}
	return a
}

// telefondan, telefonun baytlarını Ekran Paylaşma'ya yazar.
func (a *akis) telefondan(veri []byte) error {
	a.yazma.Lock()
	defer a.yazma.Unlock()
	if err := a.yaz(veri); err != nil {
		return err
	}
	a.durum.Lock()
	a.telefon.isle(veri)
	a.durum.Unlock()
	return a.ayarla()
}

// mactan, telefona gidecek baytları izler. Burada yazılmaz: Ekran Paylaşma da yazmayı bekliyor
// olabilirdi, iki uç birbirini beklerdi.
func (a *akis) mactan(veri []byte) {
	a.durum.Lock()
	a.mac.isle(veri)
	_, degisecek := a.fark()
	a.durum.Unlock()
	if degisecek {
		select {
		case a.uyari <- struct{}{}:
		default:
		}
	}
}

// bekle, mactan'ın gördüğü değişikliği uygular; ctx bitince döner.
func (a *akis) bekle(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.uyari:
			a.yazma.Lock()
			err := a.ayarla()
			a.yazma.Unlock()
			if err != nil {
				// Kopan bağlantıyı okuyan yön görür ve köprüyü o bitirir.
				return
			}
		}
	}
}

// istenen, kendiliğinden yollamanın şu an açık olması gerekip gerekmediğidir.
func (a *akis) istenen() bool {
	switch yolda := a.mac.konum - a.islenen; {
	case yolda > azamiYolda:
		a.dolu = true
	case yolda <= azamiYolda/2:
		a.dolu = false
	}
	return !a.mac.kayip && a.kareIslendi && !a.dolu && a.simdi().Sub(a.sonGirdi) < etkilesim
}

// fark, istenenin Ekran Paylaşma'ya son söylenenden ayrılıp ayrılmadığını da verir.
func (a *akis) fark() (acik, degisecek bool) {
	acik = a.istenen()
	return acik, acik != a.acik || (acik && (a.en != a.acikEn || a.boy != a.acikBoy))
}

// ayarla, yazma kilidi eldeyken çağrılır.
func (a *akis) ayarla() error {
	a.durum.Lock()
	acik, degisecek := a.fark()
	// Telefonun iletisi yarıdaysa araya girilmez; kalanı gelince yeniden bakılır.
	if !degisecek || !a.sinirda() {
		a.durum.Unlock()
		return nil
	}
	a.acik, a.acikEn, a.acikBoy = acik, a.en, a.boy
	a.durum.Unlock()

	aralik := uint32(otoKapali)
	if acik {
		aralik = kareAraligi
	}
	return a.yaz(otoIletisi(aralik, a.acikEn, a.acikBoy))
}

// otoIletisi: tür 9, dolgu, açık (2 bayt), aralık, bölge. Apple belgelemez.
func otoIletisi(aralik uint32, en, boy uint16) []byte {
	m := []byte{9, 0, 0, 1}
	m = binary.BigEndian.AppendUint32(m, aralik)
	m = append(m, 0, 0, 0, 0)
	m = binary.BigEndian.AppendUint16(m, en)
	return binary.BigEndian.AppendUint16(m, boy)
}

func (a *akis) sinirda() bool {
	return a.iletiBasi && !a.telefon.kayip && a.telefon.atla == 0 && len(a.telefon.bas) == 0
}

// cozucu, parça parça gelen akışta iletilerin sınırlarını bulur; gövdeleri saklamaz.
type cozucu struct {
	adim  adim
	gerek int
	atla  uint64
	bas   []byte
	konum uint64
	kayip bool
}

// adim, istediği baytlar toplanınca çağrılır; sonraki adımı, ondan önce atlanacak ve onun için
// toplanacak bayt sayısını döndürür. Boş adım, akışın tanınmadığıdır.
type adim func(bas []byte) (sonraki adim, atla uint64, gerek int)

func (c *cozucu) isle(p []byte) {
	son := c.konum + uint64(len(p))
	for !c.kayip {
		if n := min(c.atla, uint64(len(p))); n > 0 {
			p = p[n:]
			c.atla -= n
			c.konum += n
		}
		if n := min(c.gerek-len(c.bas), len(p)); c.atla == 0 && n > 0 {
			c.bas = append(c.bas, p[:n]...)
			p = p[n:]
			c.konum += uint64(n)
		}
		if c.atla > 0 || len(c.bas) < c.gerek {
			return
		}
		c.adim, c.atla, c.gerek = c.adim(c.bas)
		c.bas = c.bas[:0]
		c.kayip = c.adim == nil
	}
	c.konum = son
}

// Mac'ten telefona.

func (a *akis) sunucuTanitimi(b []byte) (adim, uint64, int) {
	a.en, a.boy = binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:])
	ad := binary.BigEndian.Uint32(b[20:])
	if b[4] != 32 || ad > azamiAdBoyu {
		return nil, 0, 0
	}
	return a.tanitimBitti, uint64(ad), 0
}

func (a *akis) tanitimBitti([]byte) (adim, uint64, int) {
	a.islenen = a.mac.konum
	return a.sunucuIletisi, 0, 1
}

func (a *akis) sunucuIletisi(b []byte) (adim, uint64, int) {
	switch b[0] {
	case 0:
		return a.guncelleme, 0, 3
	case 2: // zil
		return a.sunucuIletisi, 0, 1
	case 3:
		return a.sunucuPanosu, 0, 7
	}
	return nil, 0, 0
}

func (a *akis) sunucuPanosu(b []byte) (adim, uint64, int) {
	return a.sunucuIletisi, uint64(binary.BigEndian.Uint32(b[3:])), 1
}

func (a *akis) guncelleme(b []byte) (adim, uint64, int) {
	a.dikdortgen = int(binary.BigEndian.Uint16(b[1:]))
	return a.siradaki()
}

func (a *akis) siradaki() (adim, uint64, int) {
	if a.dikdortgen > 0 {
		a.dikdortgen--
		return a.dikdortgenBasi, 0, 12
	}
	a.bitenler = append(a.bitenler, a.mac.konum)
	return a.sunucuIletisi, 0, 1
}

func (a *akis) dikdortgenBitti([]byte) (adim, uint64, int) { return a.siradaki() }

func (a *akis) boyluDikdortgen(b []byte) (adim, uint64, int) {
	return a.dikdortgenBitti, uint64(binary.BigEndian.Uint32(b)), 0
}

func (a *akis) dikdortgenBasi(b []byte) (adim, uint64, int) {
	en, boy := binary.BigEndian.Uint16(b[4:]), binary.BigEndian.Uint16(b[6:])
	alan := uint64(en) * uint64(boy)
	switch int32(binary.BigEndian.Uint32(b[8:])) {
	case 6, 16, -307: // zlib, ZRLE, ekranın adı
		return a.boyluDikdortgen, 0, 4
	case 0: // ham
		return a.dikdortgenBitti, alan * 4, 0
	case 1: // kopyala
		return a.dikdortgenBitti, 4, 0
	case -223: // yeni boy
		a.en, a.boy = en, boy
		return a.dikdortgenBitti, 0, 0
	case -239: // imleç: pikseller ve maske
		return a.dikdortgenBitti, alan*4 + (uint64(en)+7)/8*uint64(boy), 0
	}
	return nil, 0, 0
}

// Telefondan Mac'e.

func (a *akis) istemciTanitimi(b []byte) (adim, uint64, int) {
	if b[0] > 1 {
		return nil, 0, 0
	}
	return a.sonrakiIleti(0)
}

func (a *akis) sonrakiIleti(atla uint64) (adim, uint64, int) {
	a.iletiBasi = true
	return a.telefonIletisi, atla, 1
}

func (a *akis) telefonIletisi(b []byte) (adim, uint64, int) {
	a.iletiBasi = false
	switch b[0] {
	case 0:
		return a.renkDuzeni, 0, 19
	case 2:
		return a.kodlamalar, 0, 3
	case 3:
		return a.kareIstegi, 0, 9
	case 4: // tuş
		return a.girdi, 0, 7
	case 5: // fare
		return a.girdi, 0, 5
	case 6:
		return a.telefonPanosu, 0, 7
	case 8: // Mac'in görüntüyü küçültmesi (web/js/cekirdek/ekran-olcegi.js)
		return a.gecilen, 0, 9
	case 255: // QEMU tuşu
		return a.girdi, 0, 11
	}
	return nil, 0, 0
}

func (a *akis) gecilen([]byte) (adim, uint64, int) { return a.sonrakiIleti(0) }

func (a *akis) renkDuzeni(b []byte) (adim, uint64, int) {
	// Ham dikdörtgenin ve imlecin boyu renk düzenine bağlıdır; noVNC hep 32 bit ister.
	if b[3] != 32 {
		return nil, 0, 0
	}
	return a.sonrakiIleti(0)
}

func (a *akis) kodlamalar(b []byte) (adim, uint64, int) {
	return a.sonrakiIleti(4 * uint64(binary.BigEndian.Uint16(b[1:])))
}

func (a *akis) telefonPanosu(b []byte) (adim, uint64, int) {
	boy := binary.BigEndian.Uint32(b[3:])
	// Eksi boy, sunucu istemeden yollanmayan genişletilmiş panodur.
	if int32(boy) < 0 {
		return nil, 0, 0
	}
	return a.sonrakiIleti(uint64(boy))
}

func (a *akis) girdi([]byte) (adim, uint64, int) {
	a.sonGirdi = a.simdi()
	return a.sonrakiIleti(0)
}

// kareIstegi: telefon bir güncellemeyi çözüp çizdi, yenisini istiyor.
func (a *akis) kareIstegi([]byte) (adim, uint64, int) {
	if len(a.bitenler) > 0 {
		a.islenen = a.bitenler[0]
		a.bitenler = a.bitenler[1:]
		a.kareIslendi = true
	}
	return a.sonrakiIleti(0)
}
