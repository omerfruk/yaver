package ekran

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"encoding/binary"
	"errors"
	"io"
	"math/big"

	"github.com/omerfruk/yaver/yaver-servis/internal/gizli"
)

// macOS Ekran Paylaşma'ya kullanıcı adı ve parolayla giriş (RFB güvenlik türü 30). Sunucu bir
// Diffie-Hellman üreteci, asalı ve açık anahtarı yollar; istemci ortak sırrın MD5'ini AES-128
// anahtarı yapar ve 64'er baytlık iki alanı (ad, parola) ECB ile şifreleyip kendi açık
// anahtarıyla birlikte geri yollar.

const (
	// Köprünün iki yanında da konuşulan sürüm. macOS kendini 003.889 diye tanıtır; RFB 3.8
	// gibi davranır.
	rfbSurumu        = "RFB 003.008\n"
	macosSurumu      = "RFB 003.889\n"
	surumBoyu        = len(rfbSurumu)
	turYok      byte = 1  // "None": telefon köprüye karşı kimlik doğrulamaz, onu yetki zinciri yapmıştır
	turARD      byte = 30 // kullanıcı adı ve parola
	ardAlan          = 64
	// macOS 128 baytlık (1024 bit) anahtar yollar. Sınır, 5900'de dinleyen başka bir programın
	// servise dev sayılarla üs aldırmasını önler.
	azamiAnahtarBayti = 512
	azamiNedenBayti   = 4 << 10
)

// girisBilgisi, Mac'e girişte kullanılan ad ve paroladır; işi bitince sil çağrılır.
type girisBilgisi struct {
	kullanici string
	parola    []byte
}

func (g *girisBilgisi) sil() {
	gizli.Sil(g.parola)
	g.kullanici, g.parola = "", nil
}

// girisSonucu, Mac'in girişe ne dediğidir.
type girisSonucu int

const (
	girisTamam girisSonucu = iota
	// girisReddedildi: Mac adı ya da parolayı kabul etmedi.
	girisReddedildi
	// girisTuruYok: Mac bu giriş yöntemini sunmadı.
	girisTuruYok
	// girisKesildi: bağlantı yarıda koptu ya da Mac anlaşılmaz bir şey yolladı.
	girisKesildi
)

var errAnahtar = errors.New("ekran: giriş anahtarı kabul edilemez")

// macaGir, yeni açılmış bağlantıda selamlaşır ve giriş yapar. bilgiGitti, şifreli giriş
// bilgisinin Mac'e yazılıp yazılmadığını söyler: yazıldıysa Mac denemeyi saymış olabilir.
func macaGir(ekran io.ReadWriter, rastgele io.Reader, g girisBilgisi) (sonuc girisSonucu, bilgiGitti bool) {
	surum := make([]byte, surumBoyu)
	if _, err := io.ReadFull(ekran, surum); err != nil {
		return girisKesildi, false
	}
	if s := string(surum); s != rfbSurumu && s != macosSurumu {
		return girisTuruYok, false
	}
	if _, err := io.WriteString(ekran, rfbSurumu); err != nil {
		return girisKesildi, false
	}

	var adet [1]byte
	if _, err := io.ReadFull(ekran, adet[:]); err != nil {
		return girisKesildi, false
	}
	if adet[0] == 0 {
		// Mac bağlantıyı kabul etmiyor (ör. çok fazla yanlış deneme) ve nedenini yazıyor.
		_ = nedeniAtla(ekran)
		return girisTuruYok, false
	}
	turler := make([]byte, adet[0])
	if _, err := io.ReadFull(ekran, turler); err != nil {
		return girisKesildi, false
	}
	if !bytes.Contains(turler, []byte{turARD}) {
		return girisTuruYok, false
	}
	if _, err := ekran.Write([]byte{turARD}); err != nil {
		return girisKesildi, false
	}

	var bas [4]byte // üreteç (2), anahtar boyu (2)
	if _, err := io.ReadFull(ekran, bas[:]); err != nil {
		return girisKesildi, false
	}
	boy := int(binary.BigEndian.Uint16(bas[2:]))
	if boy == 0 || boy > azamiAnahtarBayti {
		return girisKesildi, false
	}
	sayilar := make([]byte, 2*boy) // asal, sunucunun açık anahtarı
	if _, err := io.ReadFull(ekran, sayilar); err != nil {
		return girisKesildi, false
	}
	yanit, err := ardYaniti(rastgele, bas[:2], sayilar[:boy], sayilar[boy:], g)
	if err != nil {
		return girisKesildi, false
	}
	// Tek yazma: yarım giden giriş bilgisi Mac'te yarım bir deneme bırakmasın.
	_, err = ekran.Write(yanit)
	gizli.Sil(yanit)
	if err != nil {
		return girisKesildi, true
	}

	var durum [4]byte
	if _, err := io.ReadFull(ekran, durum[:]); err != nil {
		return girisKesildi, true
	}
	if binary.BigEndian.Uint32(durum[:]) != 0 {
		return girisReddedildi, true
	}
	return girisTamam, true
}

func nedeniAtla(ekran io.Reader) error {
	var boy [4]byte
	if _, err := io.ReadFull(ekran, boy[:]); err != nil {
		return err
	}
	_, err := io.CopyN(io.Discard, ekran, int64(min(binary.BigEndian.Uint32(boy[:]), azamiNedenBayti)))
	return err
}

// ardYaniti, Mac'e yollanacak baytları kurar: 128 bayt şifreli giriş bilgisi, ardından
// istemcinin açık anahtarı. rastgele, özel anahtarın ve alanlardaki dolgunun kaynağıdır.
func ardYaniti(rastgele io.Reader, uretec, asal, sunucuAcik []byte, g girisBilgisi) ([]byte, error) {
	boy := len(asal)
	p := new(big.Int).SetBytes(asal)
	ur := new(big.Int).SetBytes(uretec)
	karsi := new(big.Int).SetBytes(sunucuAcik)
	bir := big.NewInt(1)
	// Üs alma tek sayı ister. 0, 1 ya da p-1 olan açık anahtar ortak sırrı herkesin bildiği
	// bir değere indirir ve parola o değerle şifrelenip yola çıkardı.
	if p.Bit(0) == 0 || p.BitLen() < 512 || ur.Cmp(bir) <= 0 || ur.Cmp(p) >= 0 ||
		karsi.Cmp(bir) <= 0 || karsi.Cmp(new(big.Int).Sub(p, bir)) >= 0 {
		return nil, errAnahtar
	}

	ozelBayt := make([]byte, boy)
	defer gizli.Sil(ozelBayt)
	if _, err := io.ReadFull(rastgele, ozelBayt); err != nil {
		return nil, err
	}
	ozel := new(big.Int).SetBytes(ozelBayt)
	acik := new(big.Int).Exp(ur, ozel, p)
	ortak := new(big.Int).Exp(karsi, ozel, p).FillBytes(make([]byte, boy))
	defer gizli.Sil(ortak)
	anahtar := md5.Sum(ortak)
	defer gizli.Sil(anahtar[:])
	sifre, err := aes.NewCipher(anahtar[:])
	if err != nil {
		return nil, err
	}

	// Alanların boş yeri rastgele doldurulur: sabit dolgu, ECB'de aynı parolanın her
	// bağlantıda aynı bloklara dönüşmesi demek olurdu.
	yanit := make([]byte, 2*ardAlan+boy)
	alanlar := yanit[:2*ardAlan]
	if _, err := io.ReadFull(rastgele, alanlar); err != nil {
		return nil, err
	}
	alanDoldur(alanlar[:ardAlan], []byte(g.kullanici))
	alanDoldur(alanlar[ardAlan:], g.parola)
	for i := 0; i < len(alanlar); i += aes.BlockSize {
		sifre.Encrypt(alanlar[i:i+aes.BlockSize], alanlar[i:i+aes.BlockSize])
	}
	acik.FillBytes(yanit[2*ardAlan:])
	return yanit, nil
}

// alanDoldur, değeri sonunda sıfır baytıyla alana yazar. Alan 64 bayttır; sığmayan kısım
// kesilir, çünkü sonlandırıcı sıfır olmadan Mac alanın nerede bittiğini bilemez.
func alanDoldur(alan, deger []byte) {
	n := copy(alan[:len(alan)-1], deger)
	alan[n] = 0
}
