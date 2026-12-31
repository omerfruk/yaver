package ekran

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
)

const testEn, testBoy = 2560, 1440

func sunucuTanitimi(en, boy uint16) []byte {
	b := binary.BigEndian.AppendUint16(nil, en)
	b = binary.BigEndian.AppendUint16(b, boy)
	b = append(b, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0, 0, 0, 0, 4)
	return append(b, "ofis"...)
}

func dikdortgen(x, y, en, boy uint16, kod int32, govde []byte) []byte {
	var b []byte
	for _, s := range []uint16{x, y, en, boy} {
		b = binary.BigEndian.AppendUint16(b, s)
	}
	b = binary.BigEndian.AppendUint32(b, uint32(kod))
	if kod == 16 {
		b = binary.BigEndian.AppendUint32(b, uint32(len(govde)))
	}
	return append(b, govde...)
}

func guncelleme(dikdortgenler ...[]byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0, 0}, uint16(len(dikdortgenler)))
	return append(b, bytes.Join(dikdortgenler, nil)...)
}

func kare(boyut int) []byte { return guncelleme(dikdortgen(0, 0, 64, 64, 16, make([]byte, boyut))) }

var (
	kareIste    = append([]byte{3, 1}, make([]byte, 8)...)
	fareIletisi = []byte{5, 1, 0, 10, 0, 20}
	renkDuzeni  = append([]byte{0, 0, 0, 0, 32, 24}, make([]byte, 14)...)
	kodlamalar  = []byte{2, 0, 0, 2, 0, 0, 0, 16, 0xff, 0xff, 0xff, 0x21}
	otoAc       = otoIletisi(kareAraligi, testEn, testBoy)
	otoKapat    = otoIletisi(otoKapali, testEn, testBoy)
)

// akisDuzenegi, ağsız bir akış izleyicisidir: Mac'e gidenler yazilan'da toplanır.
type akisDuzenegi struct {
	*akis
	t       *testing.T
	yazilan [][]byte
	an      time.Time
}

func akisKur(t *testing.T) *akisDuzenegi {
	d := &akisDuzenegi{t: t, an: time.Unix(1000, 0)}
	d.akis = yeniAkis(func(b []byte) error { d.yazilan = append(d.yazilan, slices.Clone(b)); return nil })
	d.simdi = func() time.Time { return d.an }
	return d
}

// hazir, tanışmayı bitirir ve ilk kareyi telefona işletir.
func (d *akisDuzenegi) hazir() *akisDuzenegi {
	d.gelen(sunucuTanitimi(testEn, testBoy))
	d.giden([]byte{1}, renkDuzeni, kodlamalar, kareIste)
	d.gelen(kare(1000))
	d.giden(kareIste)
	d.yazilan = nil
	return d
}

func (d *akisDuzenegi) giden(iletiler ...[]byte) {
	d.t.Helper()
	for _, m := range iletiler {
		if err := d.telefondan(m); err != nil {
			d.t.Fatal(err)
		}
	}
}

// gelen, köprüde bekle'nin yaptığını hemen yapar.
func (d *akisDuzenegi) gelen(veri []byte) {
	d.t.Helper()
	d.mactan(veri)
	select {
	case <-d.uyari:
		if err := d.ayarla(); err != nil {
			d.t.Fatal(err)
		}
	default:
	}
}

func (d *akisDuzenegi) bekle(neden string, beklenen ...[]byte) {
	d.t.Helper()
	if !slices.EqualFunc(d.yazilan, beklenen, bytes.Equal) {
		d.t.Fatalf("%s:\nMac'e giden %v\nbeklenen     %v", neden, d.yazilan, beklenen)
	}
	d.yazilan = nil
}

func TestOtoIletisininBicimi(t *testing.T) {
	if b := otoIletisi(1, 0x0a00, 0x05a0); !bytes.Equal(b, []byte{9, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0x0a, 0, 5, 0xa0}) {
		t.Fatalf("%v", b)
	}
}

func TestDokununcaKendiligindenYollar(t *testing.T) {
	d := akisKur(t).hazir()
	d.giden(kareIste)
	d.bekle("dokunulmadan araya girilmez", kareIste)
	for _, girdi := range [][]byte{fareIletisi, append([]byte{4, 1}, make([]byte, 6)...), append([]byte{255, 0}, make([]byte, 10)...)} {
		d.giden(girdi, fareIletisi)
		d.bekle("girdinin ardından bir kez açılır", girdi, otoAc, fareIletisi)
		d.an = d.an.Add(etkilesim - time.Millisecond)
		d.gelen(kare(10))
		d.bekle("süre dolmadı")
		d.an = d.an.Add(time.Millisecond)
		d.gelen(kare(10))
		d.bekle("etkileşim bitince kapanır", otoKapat)
	}
}

func TestIlkKareIslenmedenAcilmaz(t *testing.T) {
	d := akisKur(t)
	d.gelen(sunucuTanitimi(5120, 2880))
	d.giden([]byte{1}, renkDuzeni, kodlamalar, append([]byte{8}, make([]byte, 9)...), kareIste, fareIletisi)
	d.yazilan = nil
	// Mac görüntüyü küçülttü: bölge yeni boydadır.
	d.gelen(guncelleme(dikdortgen(0, 0, testEn, testBoy, -223, nil)))
	d.bekle("telefon daha bir şey işlemedi")
	d.giden(kareIste)
	d.bekle("ilk güncelleme işlendi", kareIste, otoAc)
	d.gelen(guncelleme(dikdortgen(0, 0, 1920, 1080, -223, nil)))
	d.bekle("boy değişince bölge yenilenir", otoIletisi(kareAraligi, 1920, 1080))
}

func TestYavasTelefondaKareBirikmez(t *testing.T) {
	d := akisKur(t).hazir()
	d.giden(fareIletisi)
	d.bekle("açılır", fareIletisi, otoAc)
	d.gelen(kare(azamiYolda / 2))
	d.gelen(kare(azamiYolda / 4))
	d.bekle("sınırın altında")
	d.gelen(kare(azamiYolda/2 - 100))
	d.bekle("sınır aşılınca durur", otoKapat)
	d.giden(fareIletisi)
	d.bekle("dokunmak sınırı aşmaz", fareIletisi)
	d.giden(kareIste)
	d.bekle("yolda hâlâ çok veri var", kareIste)
	d.giden(kareIste)
	d.bekle("yarısının altına inince sürer", kareIste, otoAc)
}

// Tek bir büyük kare bitmeden de yoldadır.
func TestYaridaKalanKareYoldadir(t *testing.T) {
	d := akisKur(t).hazir()
	d.giden(fareIletisi)
	d.yazilan = nil
	buyuk := kare(azamiYolda * 2)
	d.gelen(buyuk[:azamiYolda+100])
	d.bekle("yarıdaki kare sayılır", otoKapat)
	d.gelen(buyuk[azamiYolda+100:])
	d.giden(kareIste)
	d.bekle("işlenince açılır", kareIste, otoAc)
}

func TestTelefonunIletisiBolunmez(t *testing.T) {
	d := akisKur(t).hazir()
	d.giden(fareIletisi)
	pano := append([]byte{6, 0, 0, 0, 0, 0, 0, 5}, "merha"...)
	d.giden(pano[:10])
	d.yazilan = nil
	d.gelen(kare(azamiYolda * 2))
	d.bekle("ileti yarıda, araya girilmez")
	d.giden(pano[10:])
	d.bekle("ileti bitince", pano[10:], otoKapat)
}

func TestTaninmayanAkistaKarisilmaz(t *testing.T) {
	for ad, boz := range map[string]func(*akisDuzenegi){
		"sunucu iletisi":    func(d *akisDuzenegi) { d.gelen([]byte{99, 1, 2, 3}) },
		"kodlama":           func(d *akisDuzenegi) { d.gelen(guncelleme(dikdortgen(0, 0, 8, 8, 7, []byte{1}))) },
		"telefonun iletisi": func(d *akisDuzenegi) { d.giden([]byte{77, 0, 0}) },
		"eksi boylu pano":   func(d *akisDuzenegi) { d.giden([]byte{6, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 1}) },
		"16 bit renk":       func(d *akisDuzenegi) { d.giden(append([]byte{0, 0, 0, 0, 16}, make([]byte, 15)...)) },
	} {
		d := akisKur(t).hazir()
		boz(d)
		d.yazilan = nil
		d.giden(fareIletisi, kareIste)
		d.bekle(ad, fareIletisi, kareIste)
	}
	d := akisKur(t).hazir()
	d.giden(fareIletisi)
	d.yazilan = nil
	d.gelen([]byte{99})
	d.bekle("açıkken tanınmaz olursa kapatılır", otoKapat)
}

// Ağ iletileri istediği yerden böler; sınırlar bölünmeye bağlı olamaz.
func TestSinirlarBolunmeyeBagliDegil(t *testing.T) {
	imlec := guncelleme(dikdortgen(1, 1, 14, 20, -239, make([]byte, 14*20*4+2*20)))
	gelen := bytes.Join([][]byte{
		sunucuTanitimi(testEn, testBoy), kare(300), {2}, {3, 0, 0, 0, 0, 0, 0, 3, 'a', 'b', 'c'}, imlec,
		guncelleme(dikdortgen(0, 0, 3, 5, 0, make([]byte, 60)), dikdortgen(0, 0, 9, 9, 1, make([]byte, 4)), dikdortgen(0, 0, 1, 1, 16, nil)),
		guncelleme(), kare(1),
	}, nil)
	giden := bytes.Join([][]byte{{1}, renkDuzeni, kodlamalar, kareIste, fareIletisi, {6, 0, 0, 0, 0, 0, 0, 2, 'x', 'y'}}, nil)
	for _, adim := range []int{1, 2, 3, 7, 64, 1 << 20} {
		a := yeniAkis(func([]byte) error { return nil })
		for p := range slices.Chunk(gelen, adim) {
			a.mactan(p)
		}
		for p := range slices.Chunk(giden, adim) {
			_ = a.telefondan(p)
		}
		if a.mac.kayip || a.telefon.kayip || len(a.bitenler) != 4 || a.mac.konum != uint64(len(gelen)) || !a.sinirda() {
			t.Fatalf("%d baytlık parçalar: kayıp %v %v, güncelleme %d, konum %d/%d, sınırda %v",
				adim, a.mac.kayip, a.telefon.kayip, len(a.bitenler), a.mac.konum, len(gelen), a.sinirda())
		}
	}
}

// siraliMac, macOS gibi davranır: her isteğe tek dikdörtgen yollar ve değişen yerleri sırayla
// dolaşır; tür 9 gelince istek beklemez. Dokunulan yer sıranın sonundadır.
func siraliMac(otoGeldi *atomic.Int32) func(net.Conn) {
	const yer = 12
	return func(c net.Conn) {
		bas := make([]byte, 1)
		if _, err := io.ReadFull(c, bas); err != nil {
			return
		}
		_, _ = c.Write(sunucuTanitimi(testEn, testBoy))
		sira := 0
		yolla := func() {
			_, _ = c.Write(guncelleme(dikdortgen(uint16(sira%yer), 0, 8, 8, 16, make([]byte, 50))))
			sira++
		}
		boylar := map[byte]int{0: 20, 3: 10, 5: 6, 9: 16}
		for {
			if _, err := io.ReadFull(c, bas); err != nil {
				return
			}
			tur, boy := bas[0], boylar[bas[0]]
			if boy == 0 {
				return
			}
			govde := make([]byte, boy-1)
			if _, err := io.ReadFull(c, govde); err != nil {
				return
			}
			switch tur {
			case 3:
				yolla()
			case 9:
				otoGeldi.Add(1)
				if binary.BigEndian.Uint32(govde[3:]) != otoKapali {
					for range yer {
						yolla()
					}
				}
			}
		}
	}
}

func TestDokunulanYerSiradaBeklemez(t *testing.T) {
	var oto atomic.Int32
	mac := sahterfb.Baslat(t, siraliMac(&oto))
	d := kur(t, mac.Adres())
	c := d.selamlas(d.bir)
	c.yolla([]byte{1})
	c.bekle(sunucuTanitimi(testEn, testBoy))
	c.yolla(renkDuzeni)
	parca := len(guncelleme(dikdortgen(0, 0, 8, 8, 16, make([]byte, 50))))
	c.yolla(kareIste)
	c.oku(parca)
	c.yolla(kareIste)
	c.oku(parca)
	if oto.Load() != 0 {
		t.Fatal("dokunulmadan istenmez")
	}
	// Telefon başka istek yollamadan bütün yerler gelir.
	c.yolla(fareIletisi)
	for sira := 2; sira < 14; sira++ {
		if x := c.oku(parca)[5]; int(x) != sira%12 {
			t.Fatalf("%d. yer bekleniyordu, %d geldi", sira%12, x)
		}
	}
	_ = c.ws.CloseNow()
	d.kayitDogrula(1)
}
