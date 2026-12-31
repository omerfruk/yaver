package ekran

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/gizli"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
)

const (
	// Bellekteki tek arabellekler bunlardır. Telefon yavaşsa yazma bekler, yazma bekleyince
	// okuma durur, okuma durunca Ekran Paylaşma yavaşlar; araya kuyruk konsaydı büyürdü.
	ekranArabellegi   = 64 << 10
	telefonArabellegi = 16 << 10

	// Giriş iletisi bir ad ve bir paroladır.
	azamiGirisIletisi = 4 << 10
	azamiKullaniciAdi = 255
)

// baglanti, tek bir telefonla Ekran Paylaşma arasındaki köprüdür.
type baglanti struct {
	kopru   *Kopru
	cihazID string
	hat     *kopru.Hat
	ekran   net.Conn
	// artan, telefonun selamlaşırken yolladığı iletinin daha okunmamış kalanıdır.
	artan io.Reader
	akis  *akis
}

func (b *baglanti) yurut() {
	b.hat.Yurut(func() { _ = b.ekran.Close() }, b.calis)
}

// calis, önce Mac'e girer, sonra iki yönü de taşır. Giriş köprünün işlerinden biri olarak
// yürür ki erişim kapanınca ya da bağlantı kesilince o da öbür işler gibi kesilsin.
func (b *baglanti) calis() {
	if !b.gir() {
		return
	}
	b.akis = yeniAkis(b.ekranaYaz)
	var bekle sync.WaitGroup
	bekle.Go(b.ekrandanTelefona)
	bekle.Go(func() { b.akis.bekle(b.hat.Yasam()) })
	b.telefondanEkrana()
	bekle.Wait()
}

// girisIstegi, telefonun bağlantıdaki ilk iletisidir.
type girisIstegi struct {
	kayitli bool
	hatirla bool
	bilgi   girisBilgisi
}

// gir, yanlış dönerse köprünün bitmesini istemiştir.
func (b *baglanti) gir() bool {
	s := b.kopru.sureler
	// Bağlanıp susan telefon Ekran Paylaşma'da açık bir bağlantı tutmasın.
	sayac := time.AfterFunc(s.ilkIleti, func() { b.hat.Bitir(kopru.TelefonGitti) })
	istek, tamam := b.istegiOku()
	sayac.Stop()
	if !tamam {
		b.hat.Bitir(girisGecersiz)
		return false
	}
	defer istek.bilgi.sil()

	var sonuc girisSonucu
	// Uygulama ve Mac beklenirken telefon okunmaz; sessizliği ona yazılmasın.
	b.hat.Beklet(func() { sonuc = b.dene(&istek) })
	if sonuc != girisTamam {
		return false
	}
	if !b.telefonuKarsila() {
		b.hat.Bitir(girisGecersiz)
		return false
	}
	return true
}

// dene, girisTamam dışındaki her sonuçta köprünün bitmesini istemiştir.
func (b *baglanti) dene(istek *girisIstegi) girisSonucu {
	g := b.kopru.girisler
	if istek.kayitli {
		// Kayıtlı parolayla aynı anda tek deneme yapılır: yanlışsa ikinci bağlantı onu bir
		// daha denemesin, Mac art arda yanlış girişte hesabı bekletir.
		select {
		case b.kopru.kayitliSira <- struct{}{}:
			defer func() { <-b.kopru.kayitliSira }()
		case <-b.hat.Yasam().Done():
			return girisKesildi
		}
		ctx, iptal := context.WithTimeout(b.hat.Yasam(), b.kopru.sureler.uygulama)
		kullanici, parola, varMi := g.KayitliEkranGirisi(ctx)
		iptal()
		if !varMi {
			b.hat.Bitir(girisGerekli)
			return girisKesildi
		}
		istek.bilgi = girisBilgisi{kullanici: kullanici, parola: parola}
	}

	_ = b.ekran.SetDeadline(time.Now().Add(b.kopru.sureler.macGirisi))
	sonuc, bilgiGitti := macaGir(b.ekran, rand.Reader, istek.bilgi)
	_ = b.ekran.SetDeadline(time.Time{})

	switch {
	case sonuc == girisTamam && istek.kayitli:
		g.KayitliGirisOldu(b.cihazID, true, "")
	case sonuc == girisTamam && istek.hatirla:
		g.EkranGirisiSakla(istek.bilgi.kullanici, istek.bilgi.parola)
	case sonuc == girisTamam:
		// Kullanıcı "hatırla"yı kapattı: eskiden kalan kayıt da durmasın.
		if g.EkranGirisiKayitli() {
			g.EkranGirisiSil(ileti.GirisUnutuldu)
		}
	case b.hat.Yasam().Err() != nil:
		// Köprü bu sırada Mac'ten kesildi (bağlantı kesildi, erişim kapandı); yarıda kalan
		// giriş kayıtlı bilgi hakkında bir şey söylemez.
	case istek.kayitli && (sonuc != girisKesildi || bilgiGitti):
		// Mac kayıtlı bilgiyi kabul etmedi ya da yanıt vermeden kapattı. İkisinde de kayıt
		// bir daha denenmez: yanıtsız kalan deneme de Mac'te yanlış sayılmış olabilir.
		g.EkranGirisiSil(ileti.GirisGecersiz)
		g.KayitliGirisOldu(b.cihazID, false, sonucAdi(sonuc))
		b.hat.Bitir(kayitliGirisGecersiz)
	case sonuc == girisReddedildi:
		b.hat.Bitir(girisRet)
	case sonuc == girisTuruYok:
		b.hat.Bitir(girisDesteklenmiyor)
	default:
		b.hat.Bitir(kopru.OturumBitti)
	}
	return sonuc
}

func sonucAdi(s girisSonucu) string {
	switch s {
	case girisReddedildi:
		return "reddedildi"
	case girisTuruYok:
		return "tur-yok"
	default:
		return "kesildi"
	}
}

// istegiOku, ilk iletiyi okur. Parola yalnızca bu iletide gelir; adres satırında gelseydi
// vekilin ve tarayıcının kayıtlarına düşerdi.
func (b *baglanti) istegiOku() (girisIstegi, bool) {
	tur, okuyucu, tamam := b.hat.Sonraki()
	if !tamam || tur != websocket.MessageText {
		return girisIstegi{}, false
	}
	ham, err := io.ReadAll(io.LimitReader(okuyucu, azamiGirisIletisi+1))
	defer gizli.Sil(ham)
	if err != nil || len(ham) > azamiGirisIletisi {
		return girisIstegi{}, false
	}
	return istegiCoz(ham)
}

func istegiCoz(ham []byte) (girisIstegi, bool) {
	var alanlar map[string]json.RawMessage
	if json.Unmarshal(ham, &alanlar) != nil {
		return girisIstegi{}, false
	}
	defer func() {
		for _, deger := range alanlar {
			gizli.Sil(deger)
		}
	}()
	var (
		tip, kullanici string
		istek          girisIstegi
	)
	if json.Unmarshal(alanlar["tip"], &tip) != nil || tip != "giris" {
		return girisIstegi{}, false
	}
	for ad, hedef := range map[string]*bool{"kayitli": &istek.kayitli, "hatirla": &istek.hatirla} {
		if deger, varMi := alanlar[ad]; varMi && json.Unmarshal(deger, hedef) != nil {
			return girisIstegi{}, false
		}
	}
	_, adVar := alanlar["kullanici"]
	_, parolaVar := alanlar["parola"]
	if istek.kayitli {
		// İkisini birden taşıyan ileti hangisinin deneneceğini belirsiz bırakırdı.
		return istek, !adVar && !parolaVar && !istek.hatirla
	}
	if json.Unmarshal(alanlar["kullanici"], &kullanici) != nil || kullanici == "" || len(kullanici) > azamiKullaniciAdi {
		return girisIstegi{}, false
	}
	parola, tamam := gizli.Coz(alanlar["parola"])
	if !tamam || bytes.IndexByte(parola, 0) >= 0 {
		gizli.Sil(parola)
		return girisIstegi{}, false
	}
	istek.bilgi = girisBilgisi{kullanici: kullanici, parola: parola}
	return istek, true
}

var errIkiliDegil = errors.New("ekran: ikili ileti bekleniyordu")

// telefonOkuyucu, telefonun iletilerini kesintisiz bayt akışı olarak okutur.
type telefonOkuyucu struct{ b *baglanti }

func (o telefonOkuyucu) Read(p []byte) (int, error) {
	for {
		if o.b.artan == nil {
			tur, ileti, tamam := o.b.hat.Sonraki()
			if !tamam {
				return 0, io.ErrClosedPipe
			}
			if tur != websocket.MessageBinary {
				return 0, errIkiliDegil
			}
			o.b.artan = ileti
		}
		n, err := o.b.artan.Read(p)
		if err != nil {
			o.b.artan = nil
			if !errors.Is(err, io.EOF) {
				return n, err
			}
		}
		if n > 0 {
			return n, nil
		}
	}
}

// telefonuKarsila, telefona karşı RFB sunucusu gibi selamlaşır ve "giriş gerekmez" der:
// telefonu yetki zinciri tanımıştır, Mac'e girişi de köprü yapmıştır. Buradan sonra gelen
// her bayt (ilk olarak ClientInit) Ekran Paylaşma'ya aynen geçer; köprü araya yalnızca kendi
// iletilerini koyar (bkz. akis).
func (b *baglanti) telefonuKarsila() bool {
	sayac := time.AfterFunc(b.kopru.sureler.ilkIleti, func() { b.hat.Bitir(kopru.TelefonGitti) })
	defer sayac.Stop()
	okuyucu := telefonOkuyucu{b}

	surum := make([]byte, surumBoyu)
	if !b.hat.Yaz([]byte(rfbSurumu)) {
		return false
	}
	if _, err := io.ReadFull(okuyucu, surum); err != nil || string(surum) != rfbSurumu {
		return false
	}
	if !b.hat.Yaz([]byte{1, turYok}) {
		return false
	}
	var secilen [1]byte
	if _, err := io.ReadFull(okuyucu, secilen[:]); err != nil || secilen[0] != turYok {
		return false
	}
	return b.hat.Yaz([]byte{0, 0, 0, 0}) // SecurityResult: tamam
}

func (b *baglanti) ekrandanTelefona() {
	arabellek := make([]byte, ekranArabellegi)
	for {
		n, err := b.ekran.Read(arabellek)
		b.akis.mactan(arabellek[:n])
		if n > 0 && !b.hat.Yaz(arabellek[:n]) {
			return
		}
		if err != nil {
			b.hat.Bitir(kopru.OturumBitti)
			return
		}
	}
}

func (b *baglanti) telefondanEkrana() {
	arabellek := make([]byte, telefonArabellegi)
	if b.artan != nil && !b.hat.Akit(b.artan, arabellek, b.akis.telefondan) {
		return
	}
	for {
		tur, ileti, tamam := b.hat.Sonraki()
		if !tamam {
			return
		}
		if tur != websocket.MessageBinary {
			b.hat.Bitir(yalnizcaIkili)
			return
		}
		if !b.hat.Akit(ileti, arabellek, b.akis.telefondan) {
			return
		}
	}
}

func (b *baglanti) ekranaYaz(veri []byte) error {
	_, err := b.ekran.Write(veri)
	if err != nil {
		// Ekran Paylaşma kapatmıştır ama son sözü daha okunmamış olabilir; onu okuyan yön
		// sonsuza dek beklemesin.
		_ = b.ekran.SetReadDeadline(time.Now().Add(b.kopru.sureler.Kapanis))
	}
	return err
}
