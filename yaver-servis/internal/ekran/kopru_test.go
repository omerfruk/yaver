package ekran

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
	"github.com/omerfruk/yaver/yaver-servis/internal/servis"
)

func rastgele(boyut int) []byte {
	veri := make([]byte, boyut)
	kaynak := rand.NewChaCha8([32]byte{byte(boyut), byte(boyut >> 8), byte(boyut >> 16)})
	_, _ = kaynak.Read(veri)
	return veri
}

func TestIkiYonluVeriAynenGecer(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, sahterfb.Yanki).Adres())
	c := d.selamlas(d.bir)

	// 125/126 ve 65535/65536 çerçeve başlığının biçim değiştirdiği yerlerdir; arabellek
	// boyutlarının bir altı ve üstü de sınanır. Son boyut izin verilen en büyük iletidir.
	for _, boyut := range []int{1, 125, 126, telefonArabellegi - 1, telefonArabellegi + 1, ekranArabellegi - 1, ekranArabellegi, ekranArabellegi + 1, 300_001, kopru.AzamiIleti} {
		veri := rastgele(boyut)
		c.yolla(veri)
		c.bekle(veri)
	}

	// Birden çok çerçeveye bölünmüş ileti.
	parcali := rastgele(200_000)
	yazici, err := c.ws.Writer(context.Background(), websocket.MessageBinary)
	if err != nil {
		t.Fatal(err)
	}
	for parca := range slices.Chunk(parcali, 7_001) {
		if _, err := yazici.Write(parca); err != nil {
			t.Fatal(err)
		}
	}
	if err := yazici.Close(); err != nil {
		t.Fatal(err)
	}
	c.bekle(parcali)

	// Boş ileti köprüyü bozmaz.
	c.yolla(nil)
	c.yolla([]byte("son"))
	c.bekle([]byte("son"))
}

func TestBuyukAkisAynenGelir(t *testing.T) {
	t.Parallel()
	kare := rastgele(12 << 20)
	d := kur(t, sahterfb.Baslat(t, func(c net.Conn) { _, _ = c.Write(kare) }).Adres())
	c := d.selamlas(d.bir)
	c.bekle(kare)
	c.kapanisBekle(1000, "oturum-bitti")
}

func TestTelefonKapatincaEkranKapanir(t *testing.T) {
	t.Parallel()
	kapatmalar := map[string]func(*websocket.Conn) error{
		"kapanis cercevesiyle": func(ws *websocket.Conn) error { return ws.Close(websocket.StatusNormalClosure, "") },
		"baglanti koparak":     func(ws *websocket.Conn) error { return ws.CloseNow() },
	}
	for ad, kapat := range kapatmalar {
		t.Run(ad, func(t *testing.T) {
			rfb := sahterfb.Baslat(t, sahterfb.Bekle)
			d := kur(t, rfb.Adres())
			c := d.selamlas(d.bir)
			if rfb.Acik() != 1 {
				t.Fatalf("tek bağlantı açık olmalıydı: %d", rfb.Acik())
			}
			if err := kapat(c.ws); err != nil {
				t.Fatalf("telefon düzgün kapatabilmeliydi: %v", err)
			}
			bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
			d.kayitDogrula(1)
		})
	}
}

func TestEkranPaylasmaKapatincaTelefonKapanir(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, func(c net.Conn) { _, _ = io.WriteString(c, "son söz") }).Adres())
	c := d.selamlas(d.bir)
	c.kapanisBekle(1000, "oturum-bitti")
	if string(c.artan) != "son söz" {
		t.Fatalf("kapanmadan önce yollanan veri kaybolmamalıydı: %q", c.artan)
	}
	d.kayitDogrula(1)
}

// yazilamaz, bozulduktan sonra karşı tarafın kapattığını önce yazmada fark eden bir
// bağlantıdır; okunmamış son sözü yazmadan sonra gelir. Giriş bitene dek olağan çalışır.
type yazilamaz struct {
	net.Conn
	sonSoz string
	bozuk  atomic.Bool
	okundu atomic.Bool
}

func (y *yazilamaz) Write(p []byte) (int, error) {
	if !y.bozuk.Load() {
		return y.Conn.Write(p)
	}
	return 0, errors.New("karşı taraf kapattı")
}

// Köprü, yazma hatasından sonra okumaya süre koyar; gerçek okuma o sürede hiçbir şey
// getirmez, son söz ondan sonra gelir.
func (y *yazilamaz) Read(p []byte) (int, error) {
	n, err := y.Conn.Read(p)
	if err == nil || !y.bozuk.Load() {
		return n, err
	}
	if y.sonSoz == "" || y.okundu.Swap(true) {
		return 0, io.EOF
	}
	return copy(p, y.sonSoz), nil
}

func yazilamazKur(sonSoz string, kapanis time.Duration) (*yazilamaz, func(*Kopru)) {
	y := &yazilamaz{sonSoz: sonSoz}
	return y, func(k *Kopru) {
		k.sureler.Kapanis = kapanis
		asil := k.baglan
		k.baglan = func() (net.Conn, error) {
			c, err := asil()
			y.Conn = c
			return y, err
		}
	}
}

// Ekran Paylaşma kapatırken son bir şey yazmış olabilir. O sırada telefondan bir dokunuş
// gelirse yazma hatası, o son söz telefona ulaşmadan köprüyü kapatmamalıdır.
func TestYazmaHatasiSonSozuYutmaz(t *testing.T) {
	t.Parallel()
	y, ayar := yazilamazKur("son söz", 100*time.Millisecond)
	d := kur(t, sahterfb.Baslat(t, sahterfb.Bekle).Adres(), ayar)
	c := d.selamlas(d.bir)
	y.bozuk.Store(true)
	c.yolla([]byte("dokunuş"))
	c.kapanisBekle(1000, "oturum-bitti")
	if string(c.artan) != "son söz" {
		t.Fatalf("son söz telefona ulaşmalıydı: %q", c.artan)
	}
}

func TestGelmeyenSonSozBeklenmez(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Bekle)
	y, ayar := yazilamazKur("", 200*time.Millisecond)
	d := kur(t, rfb.Adres(), ayar)
	c := d.selamlas(d.bir)
	y.bozuk.Store(true)
	c.yolla([]byte("dokunuş"))
	c.kapanisBekle(1000, "oturum-bitti")
	bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
}

func TestEkranPaylasmaKapaliyken(t *testing.T) {
	t.Parallel()
	d := kur(t, kapaliAdres(t))
	c := d.bagla(d.bir)
	c.kapanisBekle(4503, "ekran-paylasma-kapali")
	if metin := d.kayitMetni(); strings.Contains(metin, "olay=baglanti-") {
		t.Fatalf("kurulmamış köprü bağlantı sayılmamalıydı:\n%s", metin)
	}
}

func TestBaglanmaHatasiIcHatadir(t *testing.T) {
	t.Parallel()
	d := kur(t, kapaliAdres(t), func(k *Kopru) {
		k.baglan = func() (net.Conn, error) { return nil, errors.New("çok fazla açık dosya") }
	})
	d.bagla(d.bir).kapanisBekle(4500, "ic-hata")
}

func TestBaglanmaZamanAsimiKapaliSayilir(t *testing.T) {
	t.Parallel()
	d := kur(t, kapaliAdres(t), func(k *Kopru) {
		k.baglan = func() (net.Conn, error) { return nil, &net.OpError{Op: "dial", Err: zamanAsimi{}} }
	})
	d.bagla(d.bir).kapanisBekle(4503, "ekran-paylasma-kapali")
}

type zamanAsimi struct{}

func (zamanAsimi) Error() string   { return "zaman aşımı" }
func (zamanAsimi) Timeout() bool   { return true }
func (zamanAsimi) Temporary() bool { return true }

func TestReddedilenYukseltmeler(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	taze := func() string { return "?bilet=" + d.bilet(d.bir) }
	terminal, err := d.srv.BiletVer(d.bir.ID, gecis.TurTerminal)
	if err != nil {
		t.Fatal(err)
	}
	kullanilmis := taze()
	ws, _, err := d.cevir(d.bir, kullanilmis)
	if err != nil {
		t.Fatalf("ilk kullanım geçmeliydi: %v", err)
	}
	_ = ws.Close(websocket.StatusNormalClosure, "")
	bekle(t, "ilk köprü kapanmalıydı", func() bool { return rfb.Acik() == 0 })
	once := rfb.Kabul()

	baslik := func(ad string, degerler ...string) func(*websocket.DialOptions) {
		return func(o *websocket.DialOptions) {
			o.HTTPHeader[ad] = degerler
		}
	}
	ornekler := []struct {
		ad       string
		sorgu    string
		degistir func(*websocket.DialOptions)
	}{
		{"bilet yok", "", nil},
		{"bilet uydurma", "?bilet=" + base64.RawURLEncoding.EncodeToString(rastgele(32)), nil},
		{"bilet ikinci kez", kullanilmis, nil},
		{"bilet baska turden", "?bilet=" + terminal, nil},
		{"iki bilet", taze() + "&bilet=x", nil},
		{"baska telefonun bileti", taze(), baslik("X-Forwarded-For", d.iki.Adres)},
		{"taninmayan cihaz", taze(), baslik("X-Forwarded-For", "100.64.0.99")},
		{"origin yok", taze(), func(o *websocket.DialOptions) { o.HTTPHeader.Del("Origin") }},
		{"yabanci origin", taze(), baslik("Origin", "https://yabanci.example")},
		{"baska kapidaki origin", taze(), baslik("Origin", "https://"+testDNS+":8443")},
		{"baska kullanici", taze(), baslik("Tailscale-User-Login", "baska@example.com")},
		{"kimlik yok", taze(), func(o *websocket.DialOptions) { o.HTTPHeader.Del("Tailscale-User-Login") }},
		{"funnel", taze(), baslik("Tailscale-Funnel-Request", "?1")},
		{"yabanci host", taze(), func(o *websocket.DialOptions) { o.Host = "yabanci.example" }},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			var degistir []func(*websocket.DialOptions)
			if o.degistir != nil {
				degistir = append(degistir, o.degistir)
			}
			ws, yanit, err := d.cevir(d.bir, o.sorgu, degistir...)
			if err == nil {
				_ = ws.CloseNow()
				t.Fatal("yükseltme reddedilmeliydi")
			}
			if yanit == nil || yanit.StatusCode != http.StatusForbidden {
				t.Fatalf("403 bekleniyordu: %v", err)
			}
		})
	}
	if n := rfb.Kabul(); n != once {
		t.Fatalf("reddedilen istek Ekran Paylaşma'ya ulaşmamalıydı: %d", n-once)
	}
}

// Öbür Mac'ten açılan sayfa bu Mac'in ekranına bağlanabilir.
func TestOburMactenAcilanSayfa(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, sahterfb.Yanki).Adres())
	ws, _, err := d.cevir(d.bir, "?bilet="+d.bilet(d.bir), func(o *websocket.DialOptions) {
		o.HTTPHeader.Set("Origin", "https://obur-mac.tail1234.ts.net:7443")
	})
	if err != nil {
		t.Fatalf("aynı tailnet'teki kaynak geçmeliydi: %v", err)
	}
	_ = ws.CloseNow()
}

func TestZincirdenGecmemisIstek(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	sunucu := httptest.NewServer(Yeni(nil, HedefIle(rfb.Adres())))
	defer sunucu.Close()
	_, yanit, err := websocket.Dial(context.Background(), sunucu.URL, nil)
	if err == nil || yanit.StatusCode != http.StatusForbidden || rfb.Kabul() != 0 {
		t.Fatalf("zincirden geçmemiş istek köprüyü açmamalıydı: %v", err)
	}
}

func TestHedefIstektenAlinmaz(t *testing.T) {
	t.Parallel()
	tuzak := sahterfb.Baslat(t, sahterfb.Yanki)
	asil := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, asil.Adres())
	_, kapi, _ := net.SplitHostPort(tuzak.Adres())
	basliklar := map[string]string{"X-Real-IP": tuzak.Adres()}
	for _, ad := range []string{"hedef", "adres", "host", "sunucu", "target", "url", "path", "token"} {
		basliklar["X-"+ad] = tuzak.Adres()
	}
	for _, ad := range []string{"port", "kapi"} {
		basliklar["X-"+ad] = kapi
	}
	ws, _, err := d.cevir(d.bir, "?bilet="+d.bilet(d.bir), func(o *websocket.DialOptions) {
		for ad, deger := range basliklar {
			o.HTTPHeader.Set(ad, deger)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	c := &telefon{t: t, ws: ws}
	c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
	c.karsilan()
	if tuzak.Kabul() != 0 || len(asil.Denemeler()) != 1 {
		t.Fatal("hedef istekten alınmamalı")
	}
}

// Adres satırı vekilin ve tarayıcının kayıtlarına düşer. Bilet dışında bir şey taşıyan istek
// yükseltilmez: hedef de giriş bilgisi de oradan okunmaz.
func TestAdresteYalnizcaBiletKabulEdilir(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	for _, ek := range []string{
		"hedef=127.0.0.1:1", "port=22", "parola=" + url.QueryEscape(sahterfb.Parola), "kullanici=" + sahterfb.Kullanici,
		"password=x", "giris=kayitli", "kayitli=true", "bilgi=" + url.QueryEscape(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true)),
	} {
		_, yanit, err := d.cevir(d.bir, "?bilet="+d.bilet(d.bir)+"&"+ek)
		if err == nil || yanit == nil || yanit.StatusCode != http.StatusBadRequest {
			t.Fatalf("%q ile yükseltilmemeliydi: %v", ek, err)
		}
	}
	if rfb.Kabul() != 0 || len(rfb.Denemeler()) != 0 {
		t.Fatalf("adresten gelen bilgiyle Ekran Paylaşma'ya gidilmemeliydi: %d bağlantı", rfb.Kabul())
	}
	if strings.Contains(d.kayitMetni()+d.gunluk.metin()+d.cikti.metin(), "Gizli") {
		t.Fatal("adresteki parola kayda düşmemeliydi")
	}
}

func TestHedefYalnizcaBuMac(t *testing.T) {
	t.Parallel()
	if h := Yeni(nil).hedef; h != "127.0.0.1:5900" {
		t.Fatalf("varsayılan hedef 127.0.0.1:5900 olmalı: %q", h)
	}
	for _, adres := range []string{"127.0.0.1:5999", "[::1]:5999"} {
		if h := Yeni(nil, HedefIle(adres)).hedef; h != adres {
			t.Fatalf("loopback adresi kabul edilmeliydi: %q", h)
		}
	}
	for _, adres := range []string{"", "127.0.0.1", "127.0.0.1:0", "0.0.0.0:5900", "[::]:5900", "192.168.1.5:5900", "100.64.0.1:5900", "localhost:5900", "ornek-mac.tail1234.ts.net:5900"} {
		t.Run(adres, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("bu adres kurulumda durdurmalıydı")
				}
			}()
			HedefIle(adres)
		})
	}
}

// Kesilen telefon kendiliğinden dönmemesi gerektiğini öğrenir; kullanıcı isterse yeniden bağlanır.
func TestKullaniciKesince(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	kalan, c := d.selamlas(d.iki), d.selamlas(d.bir)
	basi := time.Now()
	d.srv.BaglantilariKes(d.bir.ID)
	c.kapanisBekle(4403, "baglanti-kesildi")
	bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 1 })
	if sure := time.Since(basi); sure > 500*time.Millisecond {
		t.Errorf("kesme hemen olmalıydı: %v", sure)
	}
	d.kayitDogrulaBiten(1)
	kalan.yolla([]byte("öbür telefon"))
	kalan.bekle([]byte("öbür telefon"))
	d.selamlas(d.bir)
}

func TestErisimKapanincaKesilir(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	bir, iki := d.selamlas(d.bir), d.selamlas(d.iki)
	d.srv.ErisimIste(false)
	bir.kapanisBekle(4401, "erisim-kapandi")
	iki.kapanisBekle(4401, "erisim-kapandi")
	bekle(t, "Ekran Paylaşma uçları kapanmalıydı", func() bool { return rfb.Acik() == 0 })
	d.kayitDogrula(2)
}

// Bilet harcandıktan sonra, köprü daha deftere yazılmadan kesme gelirse toplu kesme bu
// bağlantıyı görmez.
func TestAcilirkenKesilirse(t *testing.T) {
	t.Parallel()
	type kesme struct {
		kes   func(*duzenek)
		kod   websocket.StatusCode
		neden string
	}
	kesmeler := map[string]kesme{
		"erisim kapandi": {func(d *duzenek) { d.srv.ErisimIste(false) }, 4401, "erisim-kapandi"},
		// Kullanıcının kestiği telefon kendiliğinden geri dönmemelidir.
		"baglantilar kesildi": {func(d *duzenek) { d.srv.BaglantilariKes(d.bir.ID) }, 4403, "baglanti-kesildi"},
		"herkes kesildi":      {func(d *duzenek) { d.srv.BaglantilariKes("") }, 4403, "baglanti-kesildi"},
	}
	for ad, k := range kesmeler {
		kes := k.kes
		t.Run(ad, func(t *testing.T) {
			rfb := sahterfb.Baslat(t, sahterfb.Yanki)
			var d *duzenek
			d = kur(t, rfb.Adres(), func(k *Kopru) {
				asil := k.baglan
				k.baglan = func() (net.Conn, error) {
					kes(d)
					return asil()
				}
			})
			c := d.bagla(d.bir)
			c.kapanisBekle(k.kod, k.neden)
			bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
			if metin := d.kayitMetni(); strings.Contains(metin, "olay=baglanti-") {
				t.Fatalf("kurulmamış köprü bağlantı sayılmamalıydı:\n%s", metin)
			}
		})
	}
}

// Kesme, BaglantiAc daha dönmeden de gelebilir.
type hemenKesen struct{ birakildi atomic.Int32 }

func (h *hemenKesen) BaglantiAc(_ string, _ uint64, _ gecis.Tur, kapat func(gecis.KesmeNedeni)) (func(), error) {
	kapat(gecis.KesmeErisimBitti)
	return func() { h.birakildi.Add(1) }, nil
}

func TestKesmeBaglantiAcDonmedenGelirse(t *testing.T) {
	t.Parallel()
	h := &hemenKesen{}
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres(), func(k *Kopru) { k.baglantilar = h })
	d.bagla(d.bir).kapanisBekle(4401, "erisim-kapandi")
	bekle(t, "bağlantı bırakılmalıydı", func() bool { return h.birakildi.Load() == 1 && rfb.Acik() == 0 })
}

// Aynı telefonun üçüncü bağlantısı en eskisinin yerini alır; öbür telefonunkine dokunmaz.
func TestAyniTelefondanCokBaglanti(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	baskasi := d.selamlas(d.iki)
	ilk, ikinci := d.selamlas(d.bir), d.selamlas(d.bir)
	if rfb.Acik() != 3 {
		t.Fatalf("iki bağlantıya izin verilmeliydi: %d", rfb.Acik())
	}
	ucuncu := d.selamlas(d.bir)
	ilk.kapanisBekle(4429, "cok-baglanti")
	bekle(t, "en eski bağlantının ucu kapanmalıydı", func() bool { return rfb.Acik() == 3 })
	for _, c := range []*telefon{baskasi, ikinci, ucuncu} {
		c.yolla([]byte("yaşıyor"))
		c.bekle([]byte("yaşıyor"))
	}

	// Kapanan bağlantı yerini bırakır.
	_ = ikinci.ws.Close(websocket.StatusNormalClosure, "")
	bekle(t, "ikinci bağlantı kapanmalıydı", func() bool { return rfb.Acik() == 2 })
	d.kayitDogrulaBiten(2)
	bekle(t, "kapananlar listeden çıkmalıydı", func() bool {
		return d.kopru.aciklar.Sayi(d.bir.ID) == 1
	})
	dorduncu := d.selamlas(d.bir)
	for _, c := range []*telefon{ucuncu, dorduncu} {
		c.yolla([]byte("yaşıyor"))
		c.bekle([]byte("yaşıyor"))
	}
}

// pompa, okunmasa da durmadan yollar; azami'de durur ki geri basıncı bozan bir köprü testi
// çalıştıran Mac'in belleğini doldurmasın.
type pompa struct {
	azami int64
	giden atomic.Int64
}

func (p *pompa) akit(c net.Conn) {
	parca := rastgele(64 << 10)
	for p.giden.Load() < p.azami {
		n, err := c.Write(parca)
		p.giden.Add(int64(n))
		if err != nil {
			return
		}
	}
	sahterfb.Bekle(c)
}

// durulma, pompanın artık ilerleyemediği ana kadar yolladığı bayt sayısıdır.
func (p *pompa) durulma(t *testing.T) int64 {
	t.Helper()
	var son int64
	degisim := time.Now()
	bekle(t, "pompa durulmalıydı", func() bool {
		if simdi := p.giden.Load(); simdi != son || simdi == 0 {
			son, degisim = simdi, time.Now()
		}
		return time.Since(degisim) > 150*time.Millisecond
	})
	return son
}

func ayrilanBellek() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// Bu test ve goroutine sayan test tek başına koşar; ikisi de bütün sürecin sayısına bakar.
func TestYavasTelefondaBellekBuyumez(t *testing.T) {
	p := &pompa{azami: 96 << 20}
	d := kur(t, sahterfb.Baslat(t, p.akit).Adres())
	once := ayrilanBellek()
	c := d.selamlas(d.bir)

	// Telefon okumuyor: çekirdeğin soket arabellekleri dolunca pompa durmalıdır.
	yollanan := p.durulma(t)
	if yollanan > 32<<20 {
		t.Fatalf("okunmayan veri birikmemeliydi: %d MB yollandı", yollanan>>20)
	}
	if fark := int64(ayrilanBellek()) - int64(once); fark > 2<<20 {
		t.Fatalf("bellek büyümemeliydi: %d KB", fark>>10)
	}

	// Yeniden okumaya başlayınca akış kaldığı yerden, eksiksiz sürer.
	parca := rastgele(64 << 10)
	for alinan := int64(0); alinan < yollanan+(4<<20); alinan += int64(len(parca)) {
		c.bekle(parca)
	}
}

func TestOkumayanTelefondanVazgecilir(t *testing.T) {
	t.Parallel()
	p := &pompa{azami: 96 << 20}
	rfb := sahterfb.Baslat(t, p.akit)
	d := kur(t, rfb.Adres(), func(k *Kopru) { k.sureler.Yazma = 300 * time.Millisecond })
	d.selamlas(d.bir)
	p.durulma(t)
	bekle(t, "yazma süresi dolunca Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
	d.kayitDogrula(1)
}

// Takılı bir yazma sürerken de kesme beklemez: önce Mac'teki oturum biter.
func TestOkumayanTelefonKesilir(t *testing.T) {
	t.Parallel()
	p := &pompa{azami: 96 << 20}
	rfb := sahterfb.Baslat(t, p.akit)
	d := kur(t, rfb.Adres())
	d.selamlas(d.bir)
	p.durulma(t)
	basi := time.Now()
	d.srv.BaglantilariKes(d.bir.ID)
	bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
	if sure := time.Since(basi); sure > 500*time.Millisecond {
		t.Errorf("Mac'teki oturum hemen bitmeliydi: %v", sure)
	}
	d.kayitDogrula(1)
	if sure := time.Since(basi); sure > 2*time.Second {
		t.Errorf("köprü telefonu en çok bir saniye beklemeliydi: %v", sure)
	}
}

func TestYanitVermeyenTelefonKapatilir(t *testing.T) {
	t.Parallel()
	kisalt := func(k *Kopru) { k.sureler.Yoklama, k.sureler.Sessizlik = 50*time.Millisecond, 400*time.Millisecond }

	t.Run("okumayan telefon yoklamaya yanit vermez", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, sahterfb.Bekle)
		d := kur(t, rfb.Adres(), kisalt)
		d.selamlas(d.bir)
		bekle(t, "ölü bağlantı kapanmalıydı", func() bool { return rfb.Acik() == 0 })
		d.kayitDogrula(1)
	})

	t.Run("susan ama yasayan telefon kalir", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, sahterfb.Yanki)
		d := kur(t, rfb.Adres(), kisalt)
		c := d.selamlas(d.bir)
		okundu := make(chan error, 1)
		go func() {
			_, _, err := c.ws.Read(context.Background())
			okundu <- err
		}()
		time.Sleep(time.Second)
		c.yolla([]byte("buradayım"))
		if err := <-okundu; err != nil {
			t.Fatalf("yoklamaya yanıt veren telefon kapatılmamalıydı: %v", err)
		}
	})

	t.Run("yoklama yanitlayamasa da dokunan telefon kalir", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, sahterfb.Bekle)
		d := kur(t, rfb.Adres(), kisalt)
		c := d.selamlas(d.bir)
		for range 10 {
			time.Sleep(100 * time.Millisecond)
			c.yolla([]byte("dokunuş"))
		}
		if rfb.Acik() != 1 {
			t.Fatal("veri yollayan telefon ölü sayılmamalıydı")
		}
	})
}

func TestOkumaSiniri(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Bekle)
	d := kur(t, rfb.Adres())
	c := d.selamlas(d.bir)
	c.yolla(make([]byte, kopru.AzamiIleti))
	// Sınırı aşan ileti yollanırken köprü kapanabilir; yazmanın hatası değil kapanış kodu sınanır.
	_ = c.ws.Write(context.Background(), websocket.MessageBinary, make([]byte, kopru.AzamiIleti+1))
	if kod, _ := c.kapanis(); kod != 1009 {
		t.Fatalf("sınırı aşan ileti 1009 ile kapatılmalıydı: %d", kod)
	}
	bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
}

func TestMetinCercevesiReddedilir(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	c := d.selamlas(d.bir)
	if err := c.ws.Write(context.Background(), websocket.MessageText, []byte("metin")); err != nil {
		t.Fatal(err)
	}
	c.kapanisBekle(1003, "yalnizca-ikili")
	if len(c.artan) != 0 {
		t.Fatalf("metin Ekran Paylaşma'ya geçmemeliydi: %q", c.artan)
	}
}

func TestSikistirmaKapaliAltProtokolAcik(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, sahterfb.Yanki).Adres())
	ws, yanit, err := d.cevir(d.bir, "?bilet="+d.bilet(d.bir), func(o *websocket.DialOptions) {
		o.Subprotocols = []string{"binary"}
		o.CompressionMode = websocket.CompressionContextTakeover
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if ws.Subprotocol() != "binary" {
		t.Errorf("binary alt protokolü kabul edilmeliydi: %q", ws.Subprotocol())
	}
	if u := yanit.Header.Get("Sec-WebSocket-Extensions"); u != "" {
		t.Errorf("sıkıştırma kabul edilmemeliydi: %q", u)
	}
}

func TestGoroutineSizmaz(t *testing.T) {
	const tur = 50
	rfb := sahterfb.Baslat(t, func(c net.Conn) {
		ilk := make([]byte, 1)
		if _, err := io.ReadFull(c, ilk); err == nil && ilk[0] == 'k' {
			return
		}
		sahterfb.Bekle(c)
	})
	d := kur(t, rfb.Adres())
	d.selamlas(d.bir).ws.CloseNow()
	d.kayitDogrula(1)
	http.DefaultClient.CloseIdleConnections()
	once := runtime.NumGoroutine()

	for i := range tur {
		c := d.selamlas(d.bir)
		switch i % 4 {
		case 0:
			_ = c.ws.Close(websocket.StatusNormalClosure, "")
		case 1:
			_ = c.ws.CloseNow()
		case 2:
			c.yolla([]byte("k"))
			c.kapanisBekle(1000, "oturum-bitti")
		case 3:
			// Üst sınıra takılanlar da iz bırakmaz: bu bağlantıyı sonrakiler kapatır.
		}
	}
	bekle(t, "son bağlantı dışında hepsi kapanmalıydı", func() bool { return rfb.Acik() <= cihazBasinaAzami })
	d.srv.BaglantilariKes(d.bir.ID)
	d.kayitDogrula(tur + 1)
	http.DefaultClient.CloseIdleConnections()
	var sonra int
	for son := time.Now().Add(3 * time.Second); time.Now().Before(son); time.Sleep(5 * time.Millisecond) {
		if sonra = runtime.NumGoroutine(); sonra <= once {
			break
		}
	}
	if sonra > once {
		yigin := make([]byte, 64<<10)
		t.Fatalf("%d açma kapamadan sonra goroutine sayısı %d → %d\n%s", tur, once, sonra, yigin[:runtime.Stack(yigin, true)])
	}
	if n := d.kopru.aciklar.Sayi(d.bir.ID); n != 0 {
		t.Fatalf("kapanan bağlantılar listede kalmamalıydı: %d", n)
	}
}

// Telefonlardan biri okumasa da servisin kapanışı uygulamanın beklediği süreye sığar.
func TestSunucuKapanirkenKoprulerBiter(t *testing.T) {
	t.Parallel()
	p := &pompa{azami: 96 << 20}
	pompala := atomic.Bool{}
	rfb := sahterfb.Baslat(t, func(c net.Conn) {
		if pompala.Load() {
			p.akit(c)
			return
		}
		sahterfb.Yanki(c)
	})
	d := kur(t, rfb.Adres())
	yasayan := d.selamlas(d.bir)
	pompala.Store(true)
	d.selamlas(d.iki)
	p.durulma(t)

	okundu := make(chan websocket.StatusCode, 1)
	go func() {
		_, _, err := yasayan.ws.Read(context.Background())
		okundu <- websocket.CloseStatus(err)
	}()
	ctx, iptal := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer iptal()
	basi := time.Now()
	d.srv.Kapat(ctx)
	if sure := time.Since(basi); sure > 2*time.Second {
		t.Errorf("kapanış, uygulamanın 2,5 sn'lik sınırından rahatça önce bitmeliydi: %v", sure)
	}
	if n := strings.Count(d.kayitMetni(), "olay=baglanti-bitti"); n != 2 {
		t.Errorf("kapanış dönünce iki bağlantının bittiği de yazılmış olmalıydı: %d", n)
	}
	if kod := <-okundu; kod != 4401 {
		t.Errorf("telefon nedeni öğrenmeliydi: %d", kod)
	}
	bekle(t, "Ekran Paylaşma uçları kapanmalıydı", func() bool { return rfb.Acik() == 0 })
}

func TestAcikOnbellegi(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Bekle)
	d := kur(t, rfb.Adres(), func(k *Kopru) { k.sureler.durumBayati = 200 * time.Millisecond })

	var isler sync.WaitGroup
	for range 20 {
		isler.Go(func() {
			if !d.ekranOzelligi() {
				t.Error("Ekran Paylaşma dinlerken özellik açık olmalıydı")
			}
		})
	}
	isler.Wait()
	bekle(t, "yoklama bağlantısı görülmeliydi", func() bool { return rfb.Kabul() > 0 })
	if n := rfb.Kabul(); n > 2 {
		t.Fatalf("yakın istekler tek bakışı paylaşmalıydı: %d", n)
	}
	bekle(t, "yoklama bağlantısı açık kalmamalıydı", func() bool { return rfb.Acik() == 0 })

	rfb.Kapat()
	bekle(t, "kapanınca özellik de kapanmalıydı", func() bool { return !d.ekranOzelligi() })
}

func TestOzellikKoprununGordugunuBilir(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Bekle)
	d := kur(t, rfb.Adres(), func(k *Kopru) { k.sureler.durumBayati = time.Hour })
	if !d.ekranOzelligi() {
		t.Fatal("özellik açık olmalıydı")
	}
	rfb.Kapat()
	if !d.ekranOzelligi() {
		t.Fatal("saklanan yanıt kullanılmalıydı")
	}
	d.bagla(d.bir).kapanisBekle(4503, "ekran-paylasma-kapali")
	if d.ekranOzelligi() {
		t.Fatal("telefon 4503 aldıktan sonra özelliği açık görmemeliydi")
	}
}

func TestKayittaYalnizcaBaglantiVar(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, sahterfb.Yanki)
	d := kur(t, rfb.Adres())
	c := d.selamlas(d.bir)
	sir := []byte("gizli-parola-9f3a")
	c.yolla(sir)
	c.bekle(sir)
	c.yolla(rastgele(12_345))
	c.oku(12_345)
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
	d.kayitDogrula(1)

	metin := d.kayitMetni() + d.gunluk.metin() + d.cikti.metin()
	for _, iz := range []string{
		string(sir), hex.EncodeToString(sir), base64.StdEncoding.EncodeToString(sir), base64.RawURLEncoding.EncodeToString(sir),
		"RFB", "bayt", "12345", "12362",
	} {
		if strings.Contains(metin, iz) {
			t.Errorf("köprüden geçenin izi kayda düşmemeliydi: %q", iz)
		}
	}
	satirlar := regexp.MustCompile(`(?m)^.*olay=baglanti-.*$`).FindAllString(d.kayitMetni(), -1)
	kalip := regexp.MustCompile(`^zaman=\S+ olay=baglanti-(basladi cihaz=Bir cihazId=\w+ tur=ekran|bitti cihaz=Bir cihazId=\w+ tur=ekran sure=\ds)$`)
	if len(satirlar) != 2 || !kalip.MatchString(satirlar[0]) || !kalip.MatchString(satirlar[1]) {
		t.Fatalf("kayıtta yalnızca cihaz, tür ve süre olmalıydı:\n%s", strings.Join(satirlar, "\n"))
	}
	if g := d.gunluk.metin(); g != "" {
		t.Fatalf("köprü günlüğe yazmamalıydı: %s", g)
	}
}

func TestBagliBilgisiUygulamayaGider(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, sahterfb.Bekle).Adres())
	c := d.selamlas(d.bir)
	bekle(t, "bağlantı uygulamaya bildirilmeliydi", func() bool {
		return strings.Contains(d.cikti.metin(), `"bagliSayisi":1}`) && strings.Contains(d.cikti.metin(), `"tip":"bagliCihazlar","cihazlar":[{"id":"nBir"`)
	})
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
	bekle(t, "bağlantının bittiği bildirilmeliydi", func() bool {
		satirlar := strings.Split(strings.TrimSpace(d.cikti.metin()), "\n")
		return strings.Contains(satirlar[len(satirlar)-1], `"bagliSayisi":0}`)
	})
}

// Kodlar telefon arayüzüyle ortaktır; biri değişirse arayüz de değişmelidir. Ortak olanlar
// kopru paketinde sınanır.
func TestKapanisKodlari(t *testing.T) {
	t.Parallel()
	if yalnizcaIkili != (kopru.Kapanis{Kod: 1003, Neden: "yalnizca-ikili"}) || ekranPaylasmaKapali != (kopru.Kapanis{Kod: 4503, Neden: "ekran-paylasma-kapali"}) {
		t.Errorf("kapanış kodları değişmemeliydi: %+v %+v", yalnizcaIkili, ekranPaylasmaKapali)
	}
}

// Servis, köprünün ondan beklediğini karşılar; uyuşmazlık main'de değil burada görünsün.
var _ Servis = (*servis.Servis)(nil)
