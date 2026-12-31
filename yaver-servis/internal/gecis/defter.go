// Package gecis, telefonların bu Mac'teki geçişini yönetir: tek kullanımlık bağlantı
// biletlerini, açık bağlantıların listesini ve kesilmelerini. Kimin girebileceğine karar
// vermez, onu yetki zinciri söyler. Hepsi bellektedir; servis kapanınca biter.
package gecis

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"sync"
	"time"
)

// Tur, bir bağlantının ya da tek kullanımlık biletin erişim türünü belirtir.
type Tur string

const (
	// TurEkran, ekran akışı bağlantısını belirtir.
	TurEkran Tur = "ekran"

	// TurTerminal, uzak kabuk bağlantısını belirtir.
	TurTerminal Tur = "terminal"

	// TurDosya, tek bir dosyanın indirilmesini belirtir. Bağlantı türü değildir: yalnızca
	// bileti vardır ve o bilet bir dosya adına bağlıdır.
	TurDosya Tur = "dosya"
)

// Baglanti, şu anda açık olan tek bir istemci bağlantısının bilgisini tutar.
type Baglanti struct {
	CihazID   string
	Tur       Tur
	Baslangic time.Time
}

// Secenek, Yeni çağrısında Defter davranışını yapılandırır.
type Secenek func(*Defter)

// SaatIle, defterin zaman okumak için kullanacağı saat işlevini belirler.
// Nil verilirse varsayılan time.Now korunur.
func SaatIle(saat func() time.Time) Secenek {
	return func(d *Defter) {
		if saat != nil {
			d.saat = saat
		}
	}
}

// RastgeleIle, bilet üretimi için kullanılacak rastgelelik kaynağını belirler.
// Nil verilirse varsayılan crypto/rand.Reader korunur.
func RastgeleIle(kaynak io.Reader) Secenek {
	return func(d *Defter) {
		if kaynak != nil {
			d.rastgele = kaynak
		}
	}
}

// BildirimIle, bağlantı listesi değiştiğinde çağrılacak işlevi belirler.
// Bildirim kilit bırakıldıktan sonra ve eşzamanlı gelebilir; alıcı güncel durumu
// doğrudan defter yöntemlerinden okumalıdır.
func BildirimIle(bildir func()) Secenek {
	return func(d *Defter) { d.bildir = bildir }
}

var (
	// ErrCihazBos, kimliği bilinmeyen bir cihaz için iş istendiğinde döner. Boş kimlik
	// kesmede "herkes" demektir; bağlantıya verilseydi o cihaz tek başına kesilemezdi.
	ErrCihazBos = errors.New("cihaz kimliği boş")

	// ErrKesildi, bilet harcandıktan sonra kullanıcı cihazın bağlantılarını kestiğinde döner.
	ErrKesildi = errors.New("bağlantı kurulurken kesildi")

	// ErrErisimBitti, bilet harcandıktan sonra bütün bağlantılar erişim kapandığı için
	// kesildiğinde döner.
	ErrErisimBitti = errors.New("bağlantı kurulurken erişim kapandı")

	// ErrTurGecersiz, tanınmayan bir bağlantı türü verildiğinde döner.
	ErrTurGecersiz = errors.New("geçersiz bağlantı türü")
)

const (
	gizliBaytUzunlugu  = 32
	gizliMetinUzunlugu = 43 // base64.RawURLEncoding.EncodedLen(32)
)

type biletKaydi struct {
	cihazID string
	tur     Tur
	// hedef, biletin açtığı tek şeydir (dosya adı); bağlantı biletlerinde boştur.
	hedef     string
	baslangic time.Time
	sira      uint64
}

type acikBaglanti struct {
	sira  uint64
	bilgi Baglanti
	kapat func(KesmeNedeni)
}

// Defter, tek kullanımlık biletleri ve açık bağlantıları eşzamanlı kullanıma güvenli biçimde
// yönetir. Adı "Kilitsiz" ile biten iç yöntemler kilidi kendileri almaz; çağıran kilidi
// tutuyor olmalıdır.
type Defter struct {
	kilit sync.Mutex

	saat     func() time.Time
	rastgele io.Reader
	bildir   func()

	biletler            map[[sha256.Size]byte]biletKaydi
	sonrakiBiletSira    uint64
	baglantilar         map[uint64]*acikBaglanti
	sonrakiBaglantiSira uint64

	// Kesme kuşakları: bileti harcanmış ama bağlantısı daha deftere işlenmemiş bir köprüyü
	// araya giren kesme göremez. Bilet harcanırken o anki kuşak verilir; sonradan kesilen
	// cihazın eski kuşaklı bağlantısı eklenirken reddedilir.
	kesmeSirasi uint64
	erisimKesme uint64 // HepsiniKes: erişim kapandı
	genelKesme  uint64 // Kes(""): kullanıcı herkesi kesti
	cihazKesme  map[string]uint64
}

// Yeni, boş bir defter kurar.
func Yeni(secenekler ...Secenek) *Defter {
	d := &Defter{
		saat:        time.Now,
		rastgele:    rand.Reader,
		biletler:    make(map[[sha256.Size]byte]biletKaydi),
		baglantilar: make(map[uint64]*acikBaglanti),
		cihazKesme:  make(map[string]uint64),
	}
	for _, secenek := range secenekler {
		if secenek != nil {
			secenek(d)
		}
	}
	return d
}

// suresiDoldu, hem tekdüze saat hem duvar saati farkını birlikte denetler.
// Tekdüze saat bilgisayar uyurken durduğundan yalnızca ona bakılsa uykudan sonra
// eski biletler geçerli kalırdı; duvar saati geri alınabildiğinden yalnızca
// ona bakılsa geçerlilik süresi uzatılabilirdi. Saat geri gittiğinde güvenli taraf reddetmektir.
func suresiDoldu(baslangic, simdi time.Time, sure time.Duration) bool {
	tekduze := simdi.Sub(baslangic)
	duvar := simdi.Round(0).Sub(baslangic.Round(0))
	return tekduze < 0 || tekduze >= sure || duvar < 0 || duvar >= sure
}

func gizliCoz(metin string) ([gizliBaytUzunlugu]byte, bool) {
	var ham [gizliBaytUzunlugu]byte
	// Uzunluk baştan denetlenir ki dev girdiler için bellek ayrılmasın. base64 çözücü
	// satır sonlarını görmezden gelir; tam 43 karakterlik metnin içinde satır sonu varsa
	// geriye 32 bayttan azı kalır ve aşağıdaki uzunluk denetimine takılır.
	if len(metin) != gizliMetinUzunlugu {
		return ham, false
	}
	var kaynak [gizliMetinUzunlugu]byte
	copy(kaynak[:], metin)
	n, err := base64.RawURLEncoding.Strict().Decode(ham[:], kaynak[:])
	clear(kaynak[:])
	if err != nil || n != gizliBaytUzunlugu {
		clear(ham[:])
		return [gizliBaytUzunlugu]byte{}, false
	}
	return ham, true
}

func turGecerli(tur Tur) bool {
	return tur == TurEkran || tur == TurTerminal
}

func (d *Defter) bildirGonder() {
	if d.bildir != nil {
		d.bildir()
	}
}
