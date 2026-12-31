// Package sahterfb, testlerde macOS'un Ekran Paylaşma sunucusunun yerine geçer: aynı selamı ve
// güvenlik türlerini yollar, kullanıcı adı ve parolayla girişi (tür 30) onun gibi doğrular,
// sonrasını test belirler. Yalnızca testlerden kullanılır.
package sahterfb

import (
	"bytes"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math/big"
	"net"
	"sync"
	"testing"
)

const (
	Selam           = "RFB 003.889\n"
	IstemciSurumu   = "RFB 003.008\n"
	GuvenlikIletisi = "\x04\x1e\x21\x24\x23" // dört tür: 30 (kullanıcı adı ve parola), 33, 36, 35

	// Sunucunun kabul ettiği tek hesap.
	Kullanici = "mac-kullanicisi"
	Parola    = "çok-Gizli:Parola 7"

	// RetNedeni, yanlış girişte SecurityResult'ın ardından yollanan metindir.
	RetNedeni = "Authentication failed"

	turARD     = 30
	anahtarBoy = 128
	alanBoy    = 64
)

// Asal, 1024 bitlik bilinen bir Diffie-Hellman asalıdır (RFC 2409, ikinci Oakley grubu);
// üreteci 2'dir.
var Asal = hexten("" +
	"FFFFFFFFFFFFFFFFC90FDAA22168C234C4C6628B80DC1CD129024E088A67CC74" +
	"020BBEA63B139B22514A08798E3404DDEF9519B3CD3A431B302B0A6DF25F1437" +
	"4FE1356D6D51C245E485B576625E7EC6F44C42E9A637ED6B0BFF5CB6F406B7ED" +
	"EE386BFB5A899FA5AE9F24117C4B1FE649286651ECE65381FFFFFFFFFFFFFFFF")

var Uretec = []byte{0, 2}

func hexten(s string) []byte {
	veri, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return veri
}

// Giris, sunucuya ulaşan bir giriş denemesidir.
type Giris struct {
	Kullanici, Parola string
}

// Sunucu, loopback'te dinleyen sahte sunucudur.
type Sunucu struct {
	dinleyici  net.Listener
	isler      sync.WaitGroup
	guvenlik   string
	selamdaKes bool
	giristeKes bool
	girisIzni  <-chan struct{}
	kapaniyor  chan struct{}
	birKez     sync.Once

	kilit     sync.Mutex
	kabul     int
	acik      map[net.Conn]bool
	denemeler []Giris
}

type Secenek func(*Sunucu)

// GuvenlikIle, sunulan güvenlik türlerini değiştirir (ilk bayt adettir).
func GuvenlikIle(ileti string) Secenek { return func(s *Sunucu) { s.guvenlik = ileti } }

// SelamdaKes, selamını yollayıp giriş bilgisi gelmeden bağlantıyı kapattırır.
func SelamdaKes() Secenek { return func(s *Sunucu) { s.selamdaKes = true } }

// GiristeKes, giriş bilgisini aldıktan sonra yanıt vermeden bağlantıyı kapattırır.
func GiristeKes() Secenek { return func(s *Sunucu) { s.giristeKes = true } }

// GirisiBeklet, giriş bilgisini aldıktan sonra yanıtı izin kapanana dek geciktirir; Mac'in
// yanlış denemelerden sonra yaptığı gibi.
func GirisiBeklet(izin <-chan struct{}) Secenek { return func(s *Sunucu) { s.girisIzni = izin } }

// Baslat, girişi başarıyla bitiren her bağlantı için surdur'u çağırır; o dönünce bağlantı
// kapanır. Test bitince sunucu ve bütün bağlantıları kapanır.
func Baslat(t testing.TB, surdur func(net.Conn), secenekler ...Secenek) *Sunucu {
	t.Helper()
	s, err := Dinle(surdur, secenekler...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Kapat)
	return s
}

// Dinle, sunucuyu bir teste bağlamadan açar; kapatmak çağıranın işidir. Servisin test ikilisi,
// başka bir süreçten (uygulamanın uyum testleri) sürülürken bunu kullanır.
func Dinle(surdur func(net.Conn), secenekler ...Secenek) (*Sunucu, error) {
	dinleyici, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	s := &Sunucu{dinleyici: dinleyici, acik: map[net.Conn]bool{}, guvenlik: GuvenlikIletisi, kapaniyor: make(chan struct{})}
	for _, sec := range secenekler {
		sec(s)
	}
	s.isler.Go(func() { s.kabulEt(surdur) })
	return s, nil
}

func (s *Sunucu) kabulEt(surdur func(net.Conn)) {
	for {
		c, err := s.dinleyici.Accept()
		if err != nil {
			return
		}
		s.kilit.Lock()
		s.kabul++
		s.acik[c] = true
		s.kilit.Unlock()
		s.isler.Go(func() {
			if s.selamlas(c) == nil && s.girisAl(c) {
				surdur(c)
			}
			s.kilit.Lock()
			delete(s.acik, c)
			s.kilit.Unlock()
			_ = c.Close()
		})
	}
}

func (s *Sunucu) selamlas(c net.Conn) error {
	if _, err := io.WriteString(c, Selam); err != nil {
		return err
	}
	if s.selamdaKes {
		return io.EOF
	}
	if _, err := io.ReadFull(c, make([]byte, len(IstemciSurumu))); err != nil {
		return err
	}
	_, err := io.WriteString(c, s.guvenlik)
	return err
}

// girisAl, tür 30'u macOS gibi yürütür: üreteç, anahtar boyu, asal ve açık anahtarı yollar;
// gelen 128 baytı ortak sırrın MD5'iyle (AES-128-ECB) çözer ve hesabı karşılaştırır.
func (s *Sunucu) girisAl(c net.Conn) bool {
	var tur [1]byte
	if _, err := io.ReadFull(c, tur[:]); err != nil || tur[0] != turARD {
		return false
	}
	p := new(big.Int).SetBytes(Asal)
	ozelBayt := make([]byte, anahtarBoy)
	_, _ = rand.Read(ozelBayt)
	ozel := new(big.Int).SetBytes(ozelBayt)
	acik := new(big.Int).Exp(new(big.Int).SetBytes(Uretec), ozel, p)

	ileti := append([]byte{}, Uretec...)
	ileti = binary.BigEndian.AppendUint16(ileti, anahtarBoy)
	ileti = append(ileti, Asal...)
	ileti = append(ileti, acik.FillBytes(make([]byte, anahtarBoy))...)
	if _, err := c.Write(ileti); err != nil {
		return false
	}

	yanit := make([]byte, 2*alanBoy+anahtarBoy)
	if _, err := io.ReadFull(c, yanit); err != nil {
		return false
	}
	deneme := Coz(yanit[:2*alanBoy], yanit[2*alanBoy:], ozelBayt)
	s.kilit.Lock()
	s.denemeler = append(s.denemeler, deneme)
	s.kilit.Unlock()
	if s.giristeKes {
		return false
	}
	if s.girisIzni != nil {
		// İzni vermeden düşen test kapanışı sonsuza dek bekletmesin.
		select {
		case <-s.girisIzni:
		case <-s.kapaniyor:
			return false
		}
	}
	if deneme != (Giris{Kullanici, Parola}) {
		sonuc := binary.BigEndian.AppendUint32([]byte{0, 0, 0, 1}, uint32(len(RetNedeni)))
		_, _ = c.Write(append(sonuc, RetNedeni...))
		return false
	}
	_, err := c.Write([]byte{0, 0, 0, 0})
	return err == nil
}

// Coz, istemcinin yolladığı şifreli alanları sunucunun özel anahtarıyla açar.
func Coz(sifreli, istemciAcik, sunucuOzel []byte) Giris {
	p := new(big.Int).SetBytes(Asal)
	ortak := new(big.Int).Exp(new(big.Int).SetBytes(istemciAcik), new(big.Int).SetBytes(sunucuOzel), p)
	anahtar := md5.Sum(ortak.FillBytes(make([]byte, anahtarBoy)))
	sifre, err := aes.NewCipher(anahtar[:])
	if err != nil {
		panic(err)
	}
	acik := make([]byte, len(sifreli))
	for i := 0; i < len(sifreli); i += aes.BlockSize {
		sifre.Decrypt(acik[i:i+aes.BlockSize], sifreli[i:i+aes.BlockSize])
	}
	return Giris{Kullanici: sifirli(acik[:alanBoy]), Parola: sifirli(acik[alanBoy:])}
}

// sifirli, sıfır baytıyla biten alanı okur; sıfır yoksa alanın tamamını döndürür ki bozuk
// bir alan doğru hesapla karıştırılmasın.
func sifirli(alan []byte) string {
	if i := bytes.IndexByte(alan, 0); i >= 0 {
		return string(alan[:i])
	}
	return string(alan)
}

func (s *Sunucu) Adres() string { return s.dinleyici.Addr().String() }

// Kabul, bugüne dek gelen bağlantı sayısıdır; yalnızca yoklayıp gidenler de sayılır.
func (s *Sunucu) Kabul() int {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.kabul
}

// Acik, karşı tarafı daha kapanmamış bağlantı sayısıdır.
func (s *Sunucu) Acik() int {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return len(s.acik)
}

// Denemeler, sunucuya ulaşan giriş denemeleridir; yanlış olanlar da sayılır.
func (s *Sunucu) Denemeler() []Giris {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return append([]Giris(nil), s.denemeler...)
}

func (s *Sunucu) Kapat() {
	s.birKez.Do(func() { close(s.kapaniyor) })
	_ = s.dinleyici.Close()
	s.kilit.Lock()
	for c := range s.acik {
		_ = c.Close()
	}
	s.kilit.Unlock()
	s.isler.Wait()
}

// Yanki, gelen her baytı geri yollar.
func Yanki(c net.Conn) { _, _ = io.Copy(c, c) }

// Bekle, karşı taraf kapatana dek gelenleri okuyup atar.
func Bekle(c net.Conn) { _, _ = io.Copy(io.Discard, c) }
