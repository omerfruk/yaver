package ekran

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/servis"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// Bu paketin testlerinde yalnızca Tailscale ve Ekran Paylaşma sahtedir. Bağlantılar gerçek
// soketlerden, yetki zincirinden ve biletten geçer; kaydı ve kesmeyi gerçek servis yapar.

const (
	testKapi   = 7443
	testDNS    = "ornek-mac.tail1234.ts.net"
	testHost   = testDNS + ":7443"
	testOrigin = "https://" + testHost
	testSahip  = "kullanici@example.com"

	// Yalnızca bir şey ters gittiğinde dolar.
	ustSure = 10 * time.Second
)

type sahteTailnet struct{}

// cihaz, sahibin tailnet'indeki bir telefondur; servis onu adresinden tanır.
type cihaz struct{ ID, Ad, Adres string }

var telefonlar = [2]cihaz{{"nBir", "Bir", "100.64.0.11"}, {"nIki", "İki", "100.64.0.12"}}

func (sahteTailnet) Durum(context.Context) (tailnet.Durum, error) {
	d := tailnet.Durum{
		Hal:           tailnet.HalCalisiyor,
		SahipGirisAdi: testSahip,
		BuCihaz:       tailnet.Cihaz{ID: "nMac", Ad: "ornek-mac", DNSAdi: testDNS, BuCihaz: true},
		Sonek:         "tail1234.ts.net",
		HTTPSAcik:     true,
	}
	d.Cihazlar = []tailnet.Cihaz{{ID: "nObur", Ad: "obur-mac", DNSAdi: "obur-mac.tail1234.ts.net", IsletimSistemi: "macOS"}}
	for _, c := range telefonlar {
		d.Cihazlar = append(d.Cihazlar, tailnet.Cihaz{ID: c.ID, Ad: c.Ad, IsletimSistemi: "iOS", Acik: true})
		d.AdresVer(netip.MustParseAddr(c.Adres), c.ID)
	}
	return d, nil
}

func (sahteTailnet) ServeKapat() error   { return nil }
func (sahteTailnet) ArtikTemizle() error { return nil }
func (sahteTailnet) ServeAc(_ context.Context, _ int, bildir func(tailnet.ServeOlayi)) error {
	bildir(tailnet.ServeOlayi{Tur: tailnet.ServeAcik, Adres: testOrigin})
	return nil
}

type terminalsiz struct{ http.Handler }

func (terminalsiz) TmuxVar() bool { return false }

type guvenliArabellek struct {
	kilit sync.Mutex
	veri  bytes.Buffer
}

func (a *guvenliArabellek) Write(p []byte) (int, error) {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	return a.veri.Write(p)
}

func (a *guvenliArabellek) metin() string {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	return a.veri.String()
}

type duzenek struct {
	t        *testing.T
	srv      *servis.Servis
	kopru    *Kopru
	adres    string
	klasor   string
	gunluk   *guvenliArabellek
	cikti    *guvenliArabellek
	bir, iki cihaz
}

// kur, erişimi açık bir servisi ve hedefi verilen adres olan köprüyü başlatır.
func kur(t *testing.T, hedef string, ayarla ...func(*Kopru)) *duzenek {
	t.Helper()
	d := &duzenek{t: t, bir: telefonlar[0], iki: telefonlar[1], klasor: t.TempDir(), gunluk: &guvenliArabellek{}, cikti: &guvenliArabellek{}}

	k, err := kayit.Ac(filepath.Join(d.klasor, "kayit"))
	if err != nil {
		t.Fatal(err)
	}
	d.srv = servis.Yeni(servis.Secenekler{
		VeriKlasoru: d.klasor, Kapi: testKapi, Tailnet: sahteTailnet{},
		Terminal: terminal.Yeni(terminal.TmuxYolu("/yok/tmux")),
		Kurulum: denetim.Bagimliliklar{
			Tailscale: sahteTailnet{},
			KapiAcik:  func(context.Context, int) (bool, error) { return false, nil },
			TmuxVar:   func() bool { return false },
		},
		Yazici: ileti.YeniYazici(d.cikti), Kayit: k,
	})
	d.kopru = Yeni(d.srv, HedefIle(hedef))
	for _, a := range ayarla {
		a(d.kopru)
	}
	sunucu := api.YeniSunucu(api.Secenekler{
		Surum:  "1.2.3",
		Arayuz: fstest.MapFS{"index.html": {Data: []byte("sayfa")}},
		Yetki: api.Yetki{
			Kimlik: d.srv.KimlikKaynagi(), Bilet: d.srv.BiletDenetcisi(),
			Kapi: testKapi, RedBildir: d.srv.RedKaydet,
		},
		Islemler: d.srv,
		Ekran:    d.kopru,
		Terminal: terminalsiz{},
		Kayit:    slog.New(slog.NewTextHandler(d.gunluk, nil)),
	})
	dinleyici, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	d.adres = dinleyici.Addr().String()
	go func() { _ = sunucu.Serve(dinleyici) }()
	d.srv.Baslat(dinleyici.Addr().(*net.TCPAddr).Port)
	d.srv.ErisimIste(true)
	bekle(t, "erişim açılmalıydı", d.srv.ErisimAcik)

	t.Cleanup(func() {
		d.srv.Kapat(context.Background())
		_ = sunucu.Close()
		_ = k.Kapat()
	})
	return d
}

func bekle(t *testing.T, neden string, kosul func() bool) {
	t.Helper()
	for son := time.Now().Add(ustSure); !kosul(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal(neden)
		}
	}
}

func istekBasliklari(kim cihaz) http.Header {
	return http.Header{
		"Origin":               {testOrigin},
		"X-Forwarded-Host":     {testHost},
		"X-Forwarded-For":      {kim.Adres},
		"Tailscale-User-Login": {testSahip},
	}
}

func (d *duzenek) bilet(telefon cihaz) string {
	d.t.Helper()
	bilet, _ := d.biletAl(telefon)
	return bilet
}

// girisKipi, ekran biletiyle gelen "kayitli" ya da "sor" değeridir.
func (d *duzenek) girisKipi(telefon cihaz) string {
	d.t.Helper()
	_, giris := d.biletAl(telefon)
	return giris
}

func (d *duzenek) biletAl(telefon cihaz) (bilet, giris string) {
	d.t.Helper()
	r, err := http.NewRequest(http.MethodPost, "http://"+d.adres+"/api/bilet", strings.NewReader(`{"tur":"ekran"}`))
	if err != nil {
		d.t.Fatal(err)
	}
	r.Host, r.Header = testHost, istekBasliklari(telefon)
	r.Header.Set("Content-Type", "application/json")
	yanit, err := http.DefaultClient.Do(r)
	if err != nil {
		d.t.Fatal(err)
	}
	defer yanit.Body.Close()
	var y struct{ Bilet, Giris string }
	if err := json.NewDecoder(yanit.Body).Decode(&y); err != nil || y.Bilet == "" {
		d.t.Fatalf("bilet alınamadı: %d %v", yanit.StatusCode, err)
	}
	return y.Bilet, y.Giris
}

func (d *duzenek) ekranOzelligi() bool {
	d.t.Helper()
	r, err := http.NewRequest(http.MethodGet, "http://"+d.adres+"/api/kimlik", nil)
	if err != nil {
		d.t.Fatal(err)
	}
	r.Host, r.Header = testHost, istekBasliklari(d.bir)
	yanit, err := http.DefaultClient.Do(r)
	if err != nil {
		d.t.Fatal(err)
	}
	defer yanit.Body.Close()
	var y struct{ Ozellikler struct{ Ekran bool } }
	if err := json.NewDecoder(yanit.Body).Decode(&y); err != nil || yanit.StatusCode != http.StatusOK {
		d.t.Fatalf("kimlik okunamadı: %d %v", yanit.StatusCode, err)
	}
	return y.Ozellikler.Ekran
}

func (d *duzenek) cevir(kim cihaz, sorgu string, degistir ...func(*websocket.DialOptions)) (*websocket.Conn, *http.Response, error) {
	secenekler := &websocket.DialOptions{Host: testHost, HTTPHeader: istekBasliklari(kim)}
	for _, f := range degistir {
		f(secenekler)
	}
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	return websocket.Dial(ctx, "ws://"+d.adres+"/ws/ekran"+sorgu, secenekler)
}

// telefon, köprünün öbür ucundaki gerçek WebSocket istemcisidir.
type telefon struct {
	t     *testing.T
	ws    *websocket.Conn
	artan []byte
}

func (d *duzenek) bagla(kim cihaz) *telefon {
	d.t.Helper()
	return d.biletleBagla(kim, d.bilet(kim))
}

func (d *duzenek) biletleBagla(kim cihaz, bilet string) *telefon {
	d.t.Helper()
	ws, _, err := d.cevir(kim, "?bilet="+bilet)
	if err != nil {
		d.t.Fatalf("köprü açılmalıydı: %v", err)
	}
	ws.SetReadLimit(-1)
	d.t.Cleanup(func() { _ = ws.CloseNow() })
	return &telefon{t: d.t, ws: ws}
}

const kayitliIleti = `{"tip":"giris","kayitli":true}`

// girisIletisi, telefonun giriş sayfasından yolladığı ilk iletidir.
func girisIletisi(kullanici, parola string, hatirla bool) string {
	ileti, _ := json.Marshal(map[string]any{
		"tip": "giris", "kullanici": kullanici, "parola": base64.StdEncoding.EncodeToString([]byte(parola)), "hatirla": hatirla,
	})
	return string(ileti)
}

// selamlas, bağlanıp doğru hesapla ("hatırla" kapalı) girer ve RFB selamını geçer; bundan
// sonra yollanan her bayt sahte sunucuya aynen ulaşır.
func (d *duzenek) selamlas(kim cihaz) *telefon {
	d.t.Helper()
	return d.gir(kim, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
}

func (d *duzenek) gir(kim cihaz, ileti string) *telefon {
	d.t.Helper()
	c := d.bagla(kim)
	c.metinYolla(ileti)
	c.karsilan()
	return c
}

// karsilan, köprünün telefona karşı yürüttüğü selamı geçer: sürüm 3.8, tek tür "None", sonuç tamam.
func (c *telefon) karsilan() {
	c.t.Helper()
	c.bekle([]byte(sahterfb.IstemciSurumu))
	c.yolla([]byte(sahterfb.IstemciSurumu))
	c.bekle([]byte{1, 1})
	c.yolla([]byte{1})
	c.bekle([]byte{0, 0, 0, 0})
}

func (c *telefon) metinYolla(ileti string) {
	c.t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	if err := c.ws.Write(ctx, websocket.MessageText, []byte(ileti)); err != nil {
		c.t.Fatalf("yollanamadı: %v", err)
	}
}

func (c *telefon) yolla(veri []byte) {
	c.t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	if err := c.ws.Write(ctx, websocket.MessageBinary, veri); err != nil {
		c.t.Fatalf("yollanamadı: %v", err)
	}
}

func (c *telefon) oku(adet int) []byte {
	c.t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	for len(c.artan) < adet {
		tur, veri, err := c.ws.Read(ctx)
		if err != nil || tur != websocket.MessageBinary {
			c.t.Fatalf("ikili çerçeve bekleniyordu (%d/%d bayt): %v %v", len(c.artan), adet, tur, err)
		}
		c.artan = append(c.artan, veri...)
	}
	veri := c.artan[:adet]
	c.artan = c.artan[adet:]
	return veri
}

func (c *telefon) bekle(beklenen []byte) {
	c.t.Helper()
	if alinan := c.oku(len(beklenen)); !bytes.Equal(alinan, beklenen) {
		c.t.Fatalf("%d bayt aynen gelmeliydi, fark %d. baytta", len(beklenen), ilkFark(alinan, beklenen))
	}
}

func ilkFark(a, b []byte) int {
	for i := range min(len(a), len(b)) {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

// kapanis, bağlantı kapanana dek okur; kod -1 ise kapanış çerçevesi gelmemiştir.
func (c *telefon) kapanis() (kod websocket.StatusCode, neden string) {
	c.t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	for {
		_, veri, err := c.ws.Read(ctx)
		if err == nil {
			c.artan = append(c.artan, veri...)
			continue
		}
		if ctx.Err() != nil {
			c.t.Fatal("bağlantı kapanmalıydı")
		}
		var k websocket.CloseError
		if errors.As(err, &k) {
			return k.Code, k.Reason
		}
		return -1, ""
	}
}

func (c *telefon) kapanisBekle(kod websocket.StatusCode, neden string) {
	c.t.Helper()
	if k, n := c.kapanis(); k != kod || n != neden {
		c.t.Fatalf("beklenen kapanış %d %q, alınan %d %q", kod, neden, k, n)
	}
}

func (d *duzenek) kayitMetni() string {
	d.t.Helper()
	dosyalar, err := filepath.Glob(filepath.Join(d.klasor, "kayit", "*"))
	if err != nil {
		d.t.Fatal(err)
	}
	var metin strings.Builder
	for _, dosya := range dosyalar {
		veri, err := os.ReadFile(dosya)
		if err != nil {
			d.t.Fatal(err)
		}
		metin.Write(veri)
	}
	return metin.String()
}

func (d *duzenek) kayitDogrulaBiten(adet int) {
	d.t.Helper()
	bekle(d.t, "bağlantının bittiği kayda geçmeliydi", func() bool {
		return strings.Count(d.kayitMetni(), "olay=baglanti-bitti") == adet
	})
}

// kayitDogrula, kurulan her köprünün bittiğini ve başka köprü kurulmadığını kayıttan okur.
func (d *duzenek) kayitDogrula(adet int) {
	d.t.Helper()
	d.kayitDogrulaBiten(adet)
	if n := strings.Count(d.kayitMetni(), "olay=baglanti-basladi"); n != adet {
		d.t.Fatalf("kayıtta %d bağlantı olmalıydı: %d\n%s", adet, n, d.kayitMetni())
	}
}

func kapaliAdres(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}
