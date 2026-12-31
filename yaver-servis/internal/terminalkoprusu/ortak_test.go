package terminalkoprusu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/servis"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal/yalitim"
)

// Bu paketin testlerinde yalnızca Tailscale sahtedir. Bağlantılar gerçek soketlerden, yetki
// zincirinden ve biletten geçer, gerçek bir kabuğa ve yalıtılmış bir tmux sunucusuna varır.

const (
	testKapi   = 7443
	testDNS    = "ornek-mac.tail1234.ts.net"
	testHost   = testDNS + ":7443"
	testOrigin = "https://" + testHost
	testSahip  = "kullanici@example.com"

	// Yalnızca bir şey ters gittiğinde dolar.
	ustSure = 15 * time.Second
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

type ekransiz struct{ http.Handler }

func (ekransiz) Acik() bool { return false }

type duzenek struct {
	t        *testing.T
	srv      *servis.Servis
	kopru    *Kopru
	tmux     *yalitim.Sunucu // tmux'suz kipte nil
	adres    string
	ev       string // kabuğun ev klasörü
	klasor   string
	gunluk   *guvenliArabellek
	cikti    *guvenliArabellek
	kabuklar atomic.Int32 // başlatılan kabuk sayısı
	pencere  *sahtePencere
	bir, iki cihaz
}

// kur, yalıtılmış tmux sunucusuyla çalışan servisi başlatır; tmux yoksa testi atlar.
func kur(t *testing.T, ayarla ...func(*Kopru)) *duzenek {
	t.Helper()
	return kurulum(t, true, ayarla...)
}

// kurTmuxsuz, tmux'un kurulu olmadığı bir Mac'teki servisi başlatır.
func kurTmuxsuz(t *testing.T, ayarla ...func(*Kopru)) *duzenek {
	t.Helper()
	return kurulum(t, false, ayarla...)
}

func kurulum(t *testing.T, tmux bool, ayarla ...func(*Kopru)) *duzenek {
	t.Helper()
	d := &duzenek{t: t, bir: telefonlar[0], iki: telefonlar[1], klasor: t.TempDir(), gunluk: &guvenliArabellek{}, cikti: &guvenliArabellek{}}
	k, err := kayit.Ac(filepath.Join(d.klasor, "kayit"))
	if err != nil {
		t.Fatal(err)
	}

	ev, secenekler := yalitim.Kabuk(t)
	d.ev = ev
	if tmux {
		d.tmux = yalitim.Yeni(t, ev)
		secenekler = append(secenekler, d.tmux.Secenekler()...)
	} else {
		secenekler = append(secenekler, terminal.TmuxYolu("/yok/tmux"))
	}
	yonetici := terminal.Yeni(secenekler...)
	d.pencere = &sahtePencere{degisti: make(chan struct{}, 1)}
	d.srv = servis.Yeni(servis.Secenekler{
		Pencereler: d.pencere, VeriKlasoru: d.klasor, Kapi: testKapi, Tailnet: sahteTailnet{}, Terminal: yonetici,
		Kurulum: denetim.Bagimliliklar{Tailscale: sahteTailnet{}, TmuxVar: yonetici.TmuxVar,
			KapiAcik: func(context.Context, int) (bool, error) { return false, nil }},
		Yazici: ileti.YeniYazici(d.cikti), Kayit: k,
	})
	d.kopru = Yeni(d.srv, yonetici)
	asil := d.kopru.baglan
	d.kopru.baglan = func(ctx context.Context, oturum string, sutun, satir int) (kabuk, error) {
		d.kabuklar.Add(1)
		return asil(ctx, oturum, sutun, satir)
	}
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
		Ekran:    ekransiz{},
		Terminal: d.kopru,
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
		// Bitmeyen bir köprü kapanışı süresiz bekletirdi; test neyin takıldığını söyleyerek düşsün.
		ctx, iptal := context.WithTimeout(context.Background(), ustSure)
		defer iptal()
		d.srv.Kapat(ctx)
		if ctx.Err() != nil {
			t.Errorf("servis kapanırken açık köprüler bitmedi\n%s", yiginlar())
		}
		_ = sunucu.Close()
		_ = k.Kapat()
	})
	return d
}

func bekle(t *testing.T, neden string, kosul func() bool) {
	t.Helper()
	for son := time.Now().Add(ustSure); !kosul(); time.Sleep(5 * time.Millisecond) {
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

// iste, telefonun HTTP isteğini yollar; hedef boş değilse yanıtı ona çözer.
func (d *duzenek) iste(kim cihaz, yontem, yol, govde string, hedef any) int {
	d.t.Helper()
	r, err := http.NewRequest(yontem, "http://"+d.adres+yol, strings.NewReader(govde))
	if err != nil {
		d.t.Fatal(err)
	}
	r.Host, r.Header = testHost, istekBasliklari(kim)
	r.Header.Set("Content-Type", "application/json")
	yanit, err := http.DefaultClient.Do(r)
	if err != nil {
		d.t.Fatal(err)
	}
	defer yanit.Body.Close()
	if hedef != nil {
		if err := json.NewDecoder(yanit.Body).Decode(hedef); err != nil {
			d.t.Fatalf("%s %s: %d %v", yontem, yol, yanit.StatusCode, err)
		}
	}
	return yanit.StatusCode
}

func (d *duzenek) bilet(kim cihaz, tur gecis.Tur) string {
	d.t.Helper()
	var y struct{ Bilet string }
	if kod := d.iste(kim, http.MethodPost, "/api/bilet", `{"tur":"`+string(tur)+`"}`, &y); kod != http.StatusOK || y.Bilet == "" {
		d.t.Fatalf("bilet alınamadı: %d", kod)
	}
	return y.Bilet
}

func (d *duzenek) cevir(kim cihaz, sorgu string, degistir ...func(*websocket.DialOptions)) (*websocket.Conn, *http.Response, error) {
	secenekler := &websocket.DialOptions{Host: testHost, HTTPHeader: istekBasliklari(kim)}
	for _, f := range degistir {
		f(secenekler)
	}
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	return websocket.Dial(ctx, "ws://"+d.adres+"/ws/terminal"+sorgu, secenekler)
}

// okumadanBagla, geleni okumayan bir telefon bağlar.
func (d *duzenek) okumadanBagla(kim cihaz, sorgu string) *telefon {
	d.t.Helper()
	ws, _, err := d.cevir(kim, "?bilet="+d.bilet(kim, gecis.TurTerminal)+sorgu)
	if err != nil {
		d.t.Fatalf("köprü açılmalıydı: %v", err)
	}
	ws.SetReadLimit(-1)
	d.t.Cleanup(func() { _ = ws.CloseNow() })
	return &telefon{t: d.t, d: d, ws: ws, kapandi: make(chan struct{})}
}

// kopruBekle, o ana dek açılan köprülerin adet kadarının servise işlendiğini bekler. Telefon
// yükseltme yanıtını, sunucu bağlantıyı deftere yazmadan önce alır; o aralıkta gelen kesme
// henüz var olmayan bağlantıyı görmez ve köprü açık kalır.
func (d *duzenek) kopruBekle(adet int) {
	d.t.Helper()
	bekle(d.t, fmt.Sprintf("%d köprü servise işlenmeliydi", adet), func() bool {
		// Kabuk, bağlantı deftere yazıldıktan sonra istenir.
		return int(d.kabuklar.Load()) >= adet
	})
}

func (d *duzenek) bagla(kim cihaz, sorgu string) *telefon {
	d.t.Helper()
	c := d.okumadanBagla(kim, sorgu)
	go c.oku()
	return c
}

// telefon, köprünün öbür ucundaki gerçek WebSocket istemcisidir; geleni durmadan okur.
type telefon struct {
	t  *testing.T
	d  *duzenek
	ws *websocket.Conn

	gelen    guvenliArabellek
	metinler guvenliArabellek // sunucunun metin çerçeveleri, satır satır
	kapandi  chan struct{}
	kod      websocket.StatusCode // kapandi'dan sonra; -1 ise kapanış çerçevesi gelmemiştir
	neden    string
}

func (c *telefon) oku() {
	defer close(c.kapandi)
	for {
		tur, veri, err := c.ws.Read(context.Background())
		if err != nil {
			c.kod = -1
			var k websocket.CloseError
			if errors.As(err, &k) {
				c.kod, c.neden = k.Code, k.Reason
			}
			return
		}
		if tur == websocket.MessageText {
			_, _ = c.metinler.Write(append(veri, '\n'))
			continue
		}
		_, _ = c.gelen.Write(veri)
	}
}

func (c *telefon) cerceve(tur websocket.MessageType, veri string) {
	c.t.Helper()
	ctx, iptal := context.WithTimeout(context.Background(), ustSure)
	defer iptal()
	if err := c.ws.Write(ctx, tur, []byte(veri)); err != nil {
		c.t.Fatalf("yollanamadı: %v", err)
	}
}

func (c *telefon) yaz(veri string)   { c.t.Helper(); c.cerceve(websocket.MessageBinary, veri) }
func (c *telefon) metin(veri string) { c.t.Helper(); c.cerceve(websocket.MessageText, veri) }

var tmuxBasligi = regexp.MustCompile(`"[^"\r\n]*" (\d\d:\d\d)`)

// son, başarısızlık iletisi için çıktının sonudur; tmux'un durum satırındaki makine adı çıkarılır.
func (c *telefon) son() string {
	metin := tmuxBasligi.ReplaceAllString(c.gelen.metin(), `"…" $1`)
	return metin[max(0, len(metin)-300):]
}

// gelmeli, çıktıda metin görünene dek bekler.
func (c *telefon) gelmeli(metin string) {
	c.t.Helper()
	tazele := time.Now().Add(time.Second)
	for son := time.Now().Add(ustSure); !strings.Contains(c.gelen.metin(), metin); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(son) {
			c.t.Fatalf("%q gelmeliydi, son çıktı: %q", metin, c.son())
		}
		if c.d.tmux != nil && time.Now().After(tazele) {
			c.d.tmux.EkranlariTazele()
			tazele = time.Now().Add(time.Second)
		}
	}
}

// kapanmali, köprü kapanana dek bekler; kapanmazsa neyin beklendiğini ve herkesin nerede
// durduğunu yazar.
func (c *telefon) kapanmali(beklenen string) {
	c.t.Helper()
	select {
	case <-c.kapandi:
	case <-time.After(ustSure):
		c.t.Fatalf("köprü kapanmalıydı (%s), son çıktı: %q\n%s", beklenen, c.son(), yiginlar())
	}
}

func yiginlar() []byte {
	yigin := make([]byte, 256<<10)
	return yigin[:runtime.Stack(yigin, true)]
}

func (c *telefon) kapanisBekle(kod websocket.StatusCode, neden string) {
	c.t.Helper()
	c.kapanmali(fmt.Sprintf("%d %q", kod, neden))
	if c.kod != kod || c.neden != neden {
		c.t.Fatalf("beklenen kapanış %d %q, alınan %d %q", kod, neden, c.kod, c.neden)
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

// kayitDogrula, kurulan her köprünün bittiğini ve başka köprü kurulmadığını kayıttan okur.
func (d *duzenek) kayitDogrula(adet int) {
	d.t.Helper()
	bekle(d.t, "bağlantının bittiği kayda geçmeliydi", func() bool {
		return strings.Count(d.kayitMetni(), "olay=baglanti-bitti") == adet
	})
	if n := strings.Count(d.kayitMetni(), "olay=baglanti-basladi"); n != adet {
		d.t.Fatalf("kayıtta %d bağlantı olmalıydı: %d\n%s", adet, n, d.kayitMetni())
	}
}

// surec, kabuğun numarasını yazdığı dosyadan bir süreci bulur.
func (d *duzenek) surec(dosya string) int {
	d.t.Helper()
	pid := 0
	bekle(d.t, dosya+" yazılmalıydı", func() bool {
		veri, _ := os.ReadFile(filepath.Join(d.ev, dosya))
		return strings.HasSuffix(string(veri), "\n") && json.Unmarshal(veri, &pid) == nil && pid > 1
	})
	return pid
}

func yasiyor(pid int) bool { return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

// sahteKabuk, gerçek bir kabukla istendiği anda kurulamayan durumları taklit eder.
type sahteKabuk struct {
	oku    func(p []byte) (int, error)
	yaz    func(p []byte) (int, error)
	bitti  chan struct{}
	kapali chan struct{}
	birKez sync.Once
}

func yeniSahteKabuk() *sahteKabuk {
	return &sahteKabuk{bitti: make(chan struct{}), kapali: make(chan struct{})}
}

func (s *sahteKabuk) Read(p []byte) (int, error) {
	if s.oku != nil {
		return s.oku(p)
	}
	<-s.kapali
	return 0, os.ErrClosed
}

func (s *sahteKabuk) Write(p []byte) (int, error) {
	if s.yaz != nil {
		return s.yaz(p)
	}
	return len(p), nil
}

func (s *sahteKabuk) Close() error           { s.birKez.Do(func() { close(s.kapali) }); return nil }
func (s *sahteKabuk) Boyutla(int, int) error { return nil }
func (s *sahteKabuk) Bitti() <-chan struct{} { return s.bitti }
func (s *sahteKabuk) Kimlik() string         { return "" }

func (s *sahteKabuk) kapandi() bool {
	select {
	case <-s.kapali:
		return true
	default:
		return false
	}
}

// sahteyle, köprüyü verilen kabuğa bağlar.
func sahteyle(s kabuk) func(*Kopru) {
	return func(k *Kopru) {
		k.baglan = func(context.Context, string, int, int) (kabuk, error) { return s, nil }
	}
}

var _ io.ReadWriteCloser = (*sahteKabuk)(nil)

// sahtePencere, başka bir uygulamada açık duran tek terminaldir.
type sahtePencere struct {
	kilit   sync.Mutex
	kare    ayna.Kare
	hata    error
	yazilan string
	kapandi int
	degisti chan struct{}
}

func (p *sahtePencere) Listele(context.Context) ([]pencere.Pencere, error) { return nil, nil }
func (p *sahtePencere) Goster(context.Context, string) error               { return nil }
func (p *sahtePencere) Ac(_ context.Context, id string) (ayna.Kaynak, error) {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	if p.hata != nil {
		return nil, p.hata
	}
	if id != "pencere-ttys001-1" {
		return nil, pencere.ErrPencereYok
	}
	return p, nil
}

func (p *sahtePencere) Oku(context.Context) (ayna.Kare, error) {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	return p.kare, p.hata
}
func (p *sahtePencere) Gecmis(context.Context, int64, int64) ([]string, error) { return nil, nil }
func (p *sahtePencere) Bekle(ctx context.Context) error {
	select {
	case <-p.degisti:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (p *sahtePencere) Yaz(_ context.Context, veri []byte) error {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	p.yazilan += string(veri)
	return nil
}
func (p *sahtePencere) Close() error {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	p.kapandi++
	return nil
}

func (p *sahtePencere) olsun(satir string, hata error) {
	p.kilit.Lock()
	p.kare, p.hata = ayna.Kare{Sutun: 120, Satir: 2, Satirlar: []string{satir}}, hata
	p.kilit.Unlock()
	select {
	case p.degisti <- struct{}{}:
	default:
	}
}
