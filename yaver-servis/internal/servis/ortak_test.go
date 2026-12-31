package servis

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// Bu paketin testleri synctest balonunda çalışır: saat sanaldır, beklemeler gerçek süre
// harcamaz ve synctest.Wait bütün goroutine'ler durulana dek bekler.

const (
	testPort  = 7760
	testKapi  = 7443
	testDNS   = "ornek-mac.tail1234.ts.net"
	testAdres = "https://" + testDNS + ":7443"
	testSahip = "kullanici@example.com"
	testTmux  = "/sahte/bin/tmux"
	testOnay  = "https://login.tailscale.com/f/serve?node=ornek"
)

// telefon ve tablet, sahibin tailnet'indeki öbür cihazlardır.
var (
	telefon = tailnet.Cihaz{ID: "nTel", Ad: "ornek-telefon", IsletimSistemi: "iOS"}
	tablet  = tailnet.Cihaz{ID: "nTablet", Ad: "ornek-tablet", IsletimSistemi: "iOS"}

	telefonAdresi = netip.MustParseAddr("100.64.0.7")
	tabletAdresi  = netip.MustParseAddr("100.64.0.8")
)

func calisanTailscale() tailnet.Durum {
	d := tailnet.Durum{
		Hal:           tailnet.HalCalisiyor,
		SahipGirisAdi: testSahip,
		BuCihaz:       tailnet.Cihaz{ID: "nMac", Ad: "ornek-mac", DNSAdi: testDNS, IsletimSistemi: "macOS", Acik: true, BuCihaz: true},
		Cihazlar:      []tailnet.Cihaz{telefon, tablet},
		Sonek:         "tail1234.ts.net",
		HTTPSAcik:     true,
	}
	d.AdresVer(telefonAdresi, telefon.ID)
	d.AdresVer(tabletAdresi, tablet.ID)
	return d
}

// sahteTailnet, tailnet.Istemci'nin sözleşmesine uyar: tek oturum, açılışı ctx iptal eder,
// ServeKapandi yalnızca açılmış oturumdan sonra gelir.
type sahteTailnet struct {
	kilit     sync.Mutex
	cagrilar  []string
	denemeler []*acmaDenemesi
	acik      *acmaDenemesi

	durum       tailnet.Durum
	durumHatasi error
	ac          func(d *acmaDenemesi) error // nil: hemen açılır
	kapatOncesi func()
	kapatHatasi error
	artikHatasi error
	artikOncesi func()
	durumSayisi int
}

type acmaDenemesi struct {
	ctx    context.Context
	port   int
	bildir func(tailnet.ServeOlayi)
	ani    time.Time
}

func (t *sahteTailnet) kaydet(ad string) {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	t.cagrilar = append(t.cagrilar, ad)
}

func (t *sahteTailnet) Durum(context.Context) (tailnet.Durum, error) {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	t.durumSayisi++
	return t.durum, t.durumHatasi
}

func (t *sahteTailnet) ServeAc(ctx context.Context, port int, bildir func(tailnet.ServeOlayi)) error {
	d := &acmaDenemesi{ctx: ctx, port: port, bildir: bildir, ani: time.Now()}
	t.kilit.Lock()
	t.cagrilar = append(t.cagrilar, "ac")
	if t.acik != nil {
		t.kilit.Unlock()
		return tailnet.ErrServeZatenAcik
	}
	t.denemeler = append(t.denemeler, d)
	ac := t.ac
	t.kilit.Unlock()

	bildir(tailnet.ServeOlayi{Tur: tailnet.ServeHazirlaniyor})
	if ac != nil {
		if err := ac(d); err != nil {
			return err
		}
	}
	t.kilit.Lock()
	t.acik = d
	t.kilit.Unlock()
	bildir(tailnet.ServeOlayi{Tur: tailnet.ServeAcik, Adres: testAdres})
	return nil
}

func (t *sahteTailnet) ServeKapat() error {
	t.kilit.Lock()
	t.cagrilar = append(t.cagrilar, "kapat")
	once, hata := t.kapatOncesi, t.kapatHatasi
	t.kilit.Unlock()
	if once != nil {
		once()
	}
	t.oldur(nil)
	return hata
}

func (t *sahteTailnet) ArtikTemizle() error {
	t.kaydet("artik")
	if t.artikOncesi != nil {
		t.artikOncesi()
	}
	return t.artikHatasi
}

// oldur, açık serve sürecinin bitmesidir.
func (t *sahteTailnet) oldur(neden error) {
	t.kilit.Lock()
	d := t.acik
	t.acik = nil
	t.kilit.Unlock()
	if d != nil {
		d.bildir(tailnet.ServeOlayi{Tur: tailnet.ServeKapandi, Hata: neden})
	}
}

func (t *sahteTailnet) ayarla(degistir func()) {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	degistir()
}

func (t *sahteTailnet) denemeSayisi() int { return len(t.denemeListesi()) }

func (t *sahteTailnet) denemeListesi() []*acmaDenemesi {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	return slices.Clone(t.denemeler)
}

func (t *sahteTailnet) cagriListesi() []string {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	return slices.Clone(t.cagrilar)
}

func (t *sahteTailnet) serveAcik() bool {
	t.kilit.Lock()
	defer t.kilit.Unlock()
	return t.acik != nil
}

// sahteTerminal, terminal.Yonetici'nin sözleşmesine uyan bellekteki bir tmux'tur. Gerçek tmux
// ile denemeler terminalkoprusu paketindedir.
type sahteTerminal struct {
	kilit     sync.Mutex
	yol       string
	oturumlar []terminal.OturumBilgisi
	ajanlar   []terminal.OturumAjani
	hata      error         // her komut bununla düşer
	sure      time.Duration // her komut bu kadar sürer
	once      func()        // Olustur'dan hemen önce, kilit dışında çağrılır
}

func (s *sahteTerminal) komut(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(s.sure):
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if s.yol == "" {
		return terminal.ErrTmuxYok
	}
	return s.hata
}

func (s *sahteTerminal) sira(ad string) int {
	return slices.IndexFunc(s.oturumlar, func(o terminal.OturumBilgisi) bool { return o.Ad == ad })
}

func (s *sahteTerminal) TmuxYolu() string {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.yol
}

func (s *sahteTerminal) Listele(ctx context.Context) ([]terminal.OturumBilgisi, error) {
	if err := s.komut(ctx); err != nil {
		return nil, err
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return slices.Clone(s.oturumlar), nil
}

func (s *sahteTerminal) Ajanlar(ctx context.Context) ([]terminal.OturumAjani, error) {
	if err := s.komut(ctx); err != nil {
		return nil, err
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return slices.Clone(s.ajanlar), nil
}

func (s *sahteTerminal) Olustur(ctx context.Context, ad string) error {
	if !terminal.AdGecerli(ad) {
		return terminal.ErrAdGecersiz
	}
	if s.once != nil {
		s.once()
	}
	if err := s.komut(ctx); err != nil {
		return err
	}
	return s.ekle(ad, true)
}

func (s *sahteTerminal) ekle(ad string, bizim bool) error {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if s.sira(ad) >= 0 {
		return terminal.ErrOturumVar
	}
	s.oturumlar = append(s.oturumlar, terminal.OturumBilgisi{Ad: ad, Kimlik: "ilk-" + ad, Olusturma: time.Now().UTC(), Bizim: bizim, Pencere: 1})
	return nil
}

func (s *sahteTerminal) Bitir(ctx context.Context, ad string) error {
	if !terminal.AdGecerli(ad) {
		return terminal.ErrAdGecersiz
	}
	if err := s.komut(ctx); err != nil {
		return err
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	sira := s.sira(ad)
	if sira < 0 {
		return terminal.ErrOturumYok
	}
	if !s.oturumlar[sira].Bizim {
		return terminal.ErrBizimDegil
	}
	s.oturumlar = slices.Delete(s.oturumlar, sira, sira+1)
	return nil
}

func (s *sahteTerminal) AdDegistir(ctx context.Context, ad, yeni string) (string, error) {
	if !terminal.AdGecerli(ad) || !terminal.AdGecerli(yeni) {
		return "", terminal.ErrAdGecersiz
	}
	if err := s.komut(ctx); err != nil {
		return "", err
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	sira := s.sira(ad)
	switch {
	case sira < 0:
		return "", terminal.ErrOturumYok
	case !s.oturumlar[sira].Bizim:
		return "", terminal.ErrBizimDegil
	case ad != yeni && s.sira(yeni) >= 0:
		return "", terminal.ErrOturumVar
	}
	s.oturumlar[sira].Ad = yeni
	return s.oturumlar[sira].Kimlik, nil
}

type satirlar struct {
	kilit sync.Mutex
	veri  bytes.Buffer
}

func (s *satirlar) Write(p []byte) (int, error) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.veri.Write(p)
}

func (s *satirlar) al() string {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	metin := s.veri.String()
	s.veri.Reset()
	return metin
}

type duzenek struct {
	t        *testing.T
	srv      *Servis
	tailnet  *sahteTailnet
	terminal *sahteTerminal
	cikti    *satirlar
	klasor   string
	kapali   bool
	// kurulumlar, al'ın ayırdığı kurulum iletileridir: açılışta kendiliğinden gelir ve
	// öbür iletilerin arasında nerede duracağı belli değildir.
	kurulumlar []string
}

func yeniTailnet() *sahteTailnet { return &sahteTailnet{durum: calisanTailscale()} }

func kur(t *testing.T, tn *sahteTailnet, klasor string, hedef io.Writer, ayarla ...func(*Secenekler)) *duzenek {
	t.Helper()
	k, err := kayit.Ac(filepath.Join(klasor, "kayit"))
	if err != nil {
		t.Fatalf("kayıt açılamadı: %v", err)
	}
	d := &duzenek{t: t, tailnet: tn, terminal: &sahteTerminal{yol: testTmux}, cikti: &satirlar{}, klasor: klasor}
	if hedef == nil {
		hedef = d.cikti
	}
	s := Secenekler{
		VeriKlasoru: klasor,
		Kapi:        testKapi,
		Tailnet:     tn,
		Terminal:    d.terminal,
		Kurulum:     sahteKurulum(tn),
		Yazici:      ileti.YeniYazici(hedef),
		Kayit:       k,
	}
	for _, a := range ayarla {
		a(&s)
	}
	d.srv = Yeni(s)
	t.Cleanup(func() {
		d.kapat()
		_ = k.Kapat()
	})
	return d
}

// sahteKurulum, bu Mac'in kapılarına bakmaz.
func sahteKurulum(tailscale denetim.TailscaleDurumu) denetim.Bagimliliklar {
	return denetim.Bagimliliklar{
		Tailscale: tailscale,
		KapiAcik:  func(context.Context, int) (bool, error) { return true, nil },
		TmuxVar:   func() bool { return true },
	}
}

// baslat, boş bir klasörde açılmış ve ilk iletileri okunmuş servis verir.
func baslat(t *testing.T, tn *sahteTailnet) *duzenek {
	t.Helper()
	d := kur(t, tn, t.TempDir(), nil)
	d.srv.Baslat(testPort)
	d.bekle(
		`{"tip":"durum","erisim":false,"erisimDurumu":"kapali","adres":"","bagliSayisi":0}`,
		satirKimseYok,
	)
	return d
}

func (d *duzenek) kapat() {
	if !d.kapali {
		d.kapali = true
		d.srv.Kapat(context.Background())
	}
}

const (
	satirHazirlaniyor = `{"tip":"durum","erisim":true,"erisimDurumu":"hazirlaniyor","adres":"","bagliSayisi":0}`
	satirAcik         = `{"tip":"durum","erisim":true,"erisimDurumu":"acik","adres":"` + testAdres + `","bagliSayisi":0}`
	satirHata         = `{"tip":"durum","erisim":true,"erisimDurumu":"hata","adres":"","bagliSayisi":0}`
	satirKapali       = `{"tip":"durum","erisim":false,"erisimDurumu":"kapali","adres":"","bagliSayisi":0}`
	satirKimseYok     = `{"tip":"bagliCihazlar","cihazlar":[]}`
)

// satirHataMesaji, istek boşsa kendiliğinden doğan hatadır.
func satirHataMesaji(mesaj string, istek ileti.Istek) string {
	ham, _ := json.Marshal(mesaj)
	if istek != "" {
		return `{"tip":"hata","mesaj":` + string(ham) + `,"istek":"` + string(istek) + `"}`
	}
	return `{"tip":"hata","mesaj":` + string(ham) + `}`
}

func (d *duzenek) al() []string {
	d.t.Helper()
	synctest.Wait()
	var alinan []string
	for satir := range strings.Lines(d.cikti.al()) {
		satir = strings.TrimSuffix(satir, "\n")
		if strings.HasPrefix(satir, `{"tip":"kurulum"`) {
			d.kurulumlar = append(d.kurulumlar, satir)
			continue
		}
		alinan = append(alinan, satir)
	}
	return alinan
}

// bekle, son bakıştan beri yollanan iletilerin tam olarak bunlar olduğunu doğrular.
func (d *duzenek) bekle(beklenen ...string) {
	d.t.Helper()
	alinan := d.al()
	if !slices.Equal(alinan, beklenen) {
		d.t.Fatalf("beklenen iletiler:\n  %s\nalınan:\n  %s", strings.Join(beklenen, "\n  "), strings.Join(alinan, "\n  "))
	}
}

// bekleGecisle, art arda gelen isteklerin arasındaki "kapali" durumunu yok sayar: yürütücü
// aradaki kapatmayı uygulayacak zamanı bulabilir de bulmayabilir de, ikisi de doğrudur.
func (d *duzenek) bekleGecisle(beklenen ...string) {
	d.t.Helper()
	alinan := d.al()
	var suzulmus []string
	for i, satir := range alinan {
		if satir != satirKapali || i == len(alinan)-1 {
			suzulmus = append(suzulmus, satir)
		}
	}
	if !slices.Equal(suzulmus, beklenen) {
		d.t.Fatalf("beklenen iletiler:\n  %s\nalınan:\n  %s", strings.Join(beklenen, "\n  "), strings.Join(alinan, "\n  "))
	}
}

func (d *duzenek) erisimiAc() {
	d.t.Helper()
	d.srv.ErisimIste(true)
	d.bekle(satirHazirlaniyor, satirAcik)
}

// tani, cihazı ilk isteğini yollamış gibi servise tanıtır ve kimliğini döndürür.
func (d *duzenek) tani(adres netip.Addr) string {
	d.t.Helper()
	id, tamam := d.srv.KimlikKaynagi().Cihaz(adres)
	if !tamam {
		d.t.Fatalf("%v sahibin cihazı sayılmalıydı", adres)
	}
	return id
}

// kusak, bileti şimdi harcanmış bir köprünün kuşağıdır.
func (d *duzenek) kusak() uint64 {
	return uint64(d.srv.defter.SimdikiKusak())
}

// baglantiAc, kesilince hemen biten bir köprünün yerini tutar.
func (d *duzenek) baglantiAc(cihazID string, tur gecis.Tur, kesildi func()) {
	d.t.Helper()
	bitti := make(chan struct{})
	birak, err := d.srv.BaglantiAc(cihazID, d.kusak(), tur, func(gecis.KesmeNedeni) {
		kesildi()
		close(bitti)
	})
	if err != nil {
		d.t.Fatal(err)
	}
	go func() {
		<-bitti
		birak()
	}()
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
