package servis

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

type sahteOrca struct {
	kilit     sync.Mutex
	yok       bool
	ajanlar   []ajan.Ajan
	hata      error
	sorulan   int
	gosterdi  []string
	gosterHat error

	burada      []string
	buradaHat   error
	buradaSurer time.Duration
	eslisi      string // eşli Orca'nın adresi
	telefon     bool
	telefonHat  error
	telefonSoru int
}

func (o *sahteOrca) Var() bool { return !o.yok }

func (o *sahteOrca) Listele(context.Context) ([]ajan.Ajan, error) {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	o.sorulan++
	return slices.Clone(o.ajanlar), o.hata
}

func (o *sahteOrca) Goster(_ context.Context, id string) error {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	o.gosterdi = append(o.gosterdi, id)
	return o.gosterHat
}

func (o *sahteOrca) BuradaGoster(ctx context.Context, id string, oMac func(string) bool) error {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	if !oMac(o.eslisi) {
		return ajan.ErrBuradaAcilmaz
	}
	o.burada = append(o.burada, id)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(o.buradaSurer):
		return o.buradaHat
	}
}

func (o *sahteOrca) TelefonEsli(context.Context) (bool, error) {
	o.telefonSoru++
	return o.telefon, o.telefonHat
}

func orcaAjani(id string, durum ajan.Durum) ajan.Ajan {
	return ajan.Ajan{ID: id, Kaynak: ajan.KaynakOrca, Ajan: "claude", Durum: durum, Baslik: id, Proje: "proje"}
}

func ajanSatiri(id, durum string) string {
	return `{"id":"` + id + `","kaynak":"orca","ajan":"claude","durum":"` + durum + `","baslik":"` + id + `","proje":"proje"}`
}

func orcali(o *sahteOrca) func(*Secenekler) { return func(s *Secenekler) { s.Orca = o } }

func ajanDuzenegi(t *testing.T, tn *sahteTailnet, ayarla ...func(*Secenekler)) *duzenek {
	t.Helper()
	d := kur(t, tn, t.TempDir(), nil, ayarla...)
	d.srv.Baslat(testPort)
	d.al()
	return d
}

func TestAjanlarIkiKaynaktan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		orca := &sahteOrca{ajanlar: []ajan.Ajan{orcaAjani("orca-bitti", ajan.DurumBitti), orcaAjani("orca-bekliyor", ajan.DurumBekliyor)}}
		d := ajanDuzenegi(t, yeniTailnet(), orcali(orca))
		d.terminal.ajanlar = []terminal.OturumAjani{
			{Oturum: "adli", Ajan: "claude", Baslik: "Testler", Klasor: "/ornek/yaver", Zaman: time.Now()},
			{Oturum: "adsiz", Ajan: "codex", Klasor: "/"},
		}
		kimlikler := func() string {
			var s []string
			for _, a := range d.srv.Ajanlar(t.Context()) {
				s = append(s, a.ID)
			}
			return strings.Join(s, " ")
		}
		if k := kimlikler(); k != "orca-bekliyor terminal-adli terminal-adsiz orca-bitti" {
			t.Fatalf("beklenmeyen liste: %s", k)
		}
		liste := d.srv.Ajanlar(t.Context())
		if a := liste[1]; a.Baslik != "Testler" || a.Proje != "yaver" || a.Oturum != "adli" || a.Durum != ajan.DurumAcik || a.Kaynak != ajan.KaynakTerminal {
			t.Fatalf("beklenmeyen terminal ajanı: %+v", a)
		}
		if a := liste[2]; a.Baslik != "adsiz" || a.Proje != "" {
			t.Fatalf("başlıksız ajan oturumun adıyla anılmalıydı: %+v", a)
		}
		if orca.sorulan != 1 {
			t.Fatalf("art arda bakışlar tek komut çalıştırmalıydı: %d", orca.sorulan)
		}

		// Biri bozulunca öbürü görünmeyi sürdürür; süren arıza kayda bir kez yazılır.
		orca.hata, orca.ajanlar = errors.New("biçim değişmiş"), nil
		for range 3 {
			time.Sleep(ajanOmru)
			if k := kimlikler(); k != "terminal-adli terminal-adsiz" {
				t.Fatalf("tmux'taki ajanlar kalmalıydı: %s", k)
			}
		}
		if n := strings.Count(d.kayitMetni(), "nerede="+ajanListelemede); n != 1 {
			t.Fatalf("arıza bir kez yazılmalıydı: %d", n)
		}
		// Kapalı Orca arıza değildir.
		orca.hata = ajan.ErrOrcaYok
		time.Sleep(ajanOmru)
		kimlikler()
		orca.hata, d.terminal.yol = nil, ""
		orca.ajanlar = []ajan.Ajan{orcaAjani("orca-a", ajan.DurumCalisiyor)}
		time.Sleep(ajanOmru)
		if k := kimlikler(); k != "orca-a" || !d.srv.AjanVar() {
			t.Fatalf("tmux yokken Orca'dakiler gelmeliydi: %s", k)
		}
		orca.yok = true
		if d.srv.AjanVar() {
			t.Fatal("ne tmux ne Orca varken bölüm gizlenmeliydi")
		}
		if n := strings.Count(d.kayitMetni(), "nerede="+ajanListelemede); n != 1 {
			t.Fatalf("olağan durumlar kayda geçmemeliydi: %d", n)
		}
	})
}

func TestAjanGoster(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		orca := &sahteOrca{}
		d := ajanDuzenegi(t, yeniTailnet(), orcali(orca))
		d.erisimiAc()
		cihaz := d.tani(telefonAdresi)
		if err := d.srv.AjanGoster(t.Context(), cihaz, "orca-gizli"); err != nil {
			t.Fatal(err)
		}
		if metin := d.kayitMetni(); !strings.Contains(metin, "olay=ajan-gosterildi cihaz=ornek-telefon") || strings.Contains(metin, "gizli") {
			t.Fatalf("yalnızca kimin gösterttiği yazılmalıydı:\n%s", metin)
		}

		d.srv.AjanGosterIste("", "orca-a")
		d.bekle(`{"tip":"ajanGosterildi","cihaz":"","id":"orca-a","burada":true}`)
		d.srv.AjanGosterIste("nMac", "orca-a")
		d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-a","burada":true}`)
		for hata, metin := range map[error]string{ajan.ErrAjanYok: metinAjanYok, ajan.ErrOrcaYok: metinOrcaYok, errors.New("x"): metinAjanGosterilmedi} {
			orca.gosterHat = hata
			d.srv.AjanGosterIste("", "orca-a")
			d.bekle(satirHataMesaji(metin, ileti.IstekAjanGoster))
		}
		d.srv.AjanGosterIste("nYok", "orca-a")
		d.bekle(satirHataMesaji(metinMacYanitVermedi, ileti.IstekAjanGoster))
		orca.yok = true
		d.srv.AjanGosterIste("", "orca-a")
		d.bekle(satirHataMesaji(metinOrcaYok, ileti.IstekAjanGoster))
	})
}

// serveYolu, öbür Mac'in önündeki tailscale serve'ün yerini tutar: kimlik başlıklarını o yazar.
type serveYolu struct {
	hedef    http.Handler // nil: Mac yanıt vermiyor
	gonderen netip.Addr
	sahip    string
	kilit    sync.Mutex // ajanlar ve oturumlar aynı anda sorulur
	istekler []string
}

func (y *serveYolu) RoundTrip(r *http.Request) (*http.Response, error) {
	y.kilit.Lock()
	y.istekler = append(y.istekler, r.Method+" "+r.URL.String())
	slices.Sort(y.istekler)
	y.kilit.Unlock()
	if y.hedef == nil {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	gelen := httptest.NewRequest(r.Method, r.URL.RequestURI(), http.NoBody)
	gelen.Header = r.Header.Clone()
	gelen.Host = r.URL.Host
	gelen.Header.Set("X-Forwarded-Host", r.URL.Host)
	gelen.Header.Set("X-Forwarded-For", y.gonderen.String())
	gelen.Header.Set("Tailscale-User-Login", y.sahip)
	rec := httptest.NewRecorder()
	y.hedef.ServeHTTP(rec, gelen)
	return rec.Result(), nil
}

// ofisDurumu, ornek-mac'i öbür Mac olarak gören Mac'in Tailscale'idir.
func ofisDurumu() (tailnet.Cihaz, tailnet.Durum) {
	ofis := tailnet.Cihaz{ID: "nOfis", Ad: "ofis-mac", DNSAdi: "ofis-mac.tail1234.ts.net", IsletimSistemi: "macOS", Acik: true}
	d := calisanTailscale()
	ev := d.BuCihaz
	ev.BuCihaz = false
	d.BuCihaz = ofis
	d.BuCihaz.BuCihaz = true
	kapali := tailnet.Cihaz{ID: "nKapali", DNSAdi: "kapali-mac.tail1234.ts.net", IsletimSistemi: "macOS"}
	d.Cihazlar = append(d.Cihazlar, ev, kapali)
	return ofis, d
}

func TestOburMacinAjanlari(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ofis, ofisTailscale := ofisDurumu()
		ofisAdresi := netip.MustParseAddr("100.64.0.2")

		// Karşı Mac gerçek yetki zinciriyle durur.
		evTailscale := calisanTailscale()
		evTailscale.Cihazlar = append(evTailscale.Cihazlar, ofis)
		evTailscale.AdresVer(ofisAdresi, ofis.ID)
		evOrca := &sahteOrca{ajanlar: []ajan.Ajan{orcaAjani("orca-ev:1", ajan.DurumBekliyor)}}
		evPencereleri := &sahtePencereler{liste: []pencere.Pencere{{ID: "pencere-ttys001-5", Program: "vim", Uygulama: "iTerm"}}}
		ev := ajanDuzenegi(t, &sahteTailnet{durum: evTailscale}, orcali(evOrca), pencereli(evPencereleri))
		ev.erisimiAc()
		evSunucusu := api.YeniSunucu(api.Secenekler{
			Surum: "1.2.3", Arayuz: fstest.MapFS{"index.html": {Data: []byte("sayfa")}},
			Yetki:    api.Yetki{Kimlik: ev.srv.KimlikKaynagi(), Bilet: ev.srv.BiletDenetcisi(), Kapi: testKapi, RedBildir: ev.srv.RedKaydet},
			Islemler: ev.srv, Ekran: koprusuz{}, Terminal: koprusuz{}, Kayit: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})

		yol := &serveYolu{hedef: evSunucusu.Handler, gonderen: ofisAdresi, sahip: testSahip}
		d := ajanDuzenegi(t, &sahteTailnet{durum: ofisTailscale}, orcali(&sahteOrca{ajanlar: []ajan.Ajan{orcaAjani("orca-ofis", ajan.DurumCalisiyor)}}),
			func(s *Secenekler) { s.OburMacler = yol })
		const (
			ofisSatiri = `{"cihaz":"nOfis","buMac":true,"ajanlar":[`
			evAdresi   = "https://" + testDNS + ":7443"
		)
		ikisi := `{"tip":"ajanlar","macler":[` + ofisSatiri + ajanSatiri("orca-ofis", "calisiyor") + `]},{"cihaz":"nMac","buMac":false,"ajanlar":[` + ajanSatiri("orca-ev:1", "bekliyor") + `],"pencereler":[{"id":"pencere-ttys001-5","program":"vim","uygulama":"iTerm"}]}]}`
		tekBasina := `{"tip":"ajanlar","macler":[` + ofisSatiri + ajanSatiri("orca-ofis", "calisiyor") + `]}]}`

		d.srv.AjanlariIste()
		d.bekle(ikisi)
		// Telefona ve kapalı Mac'e sorulmaz.
		if !slices.Equal(yol.istekler, []string{"GET " + evAdresi + "/api/ajanlar", "GET " + evAdresi + "/api/oturumlar"}) {
			t.Fatalf("beklenmeyen istekler: %q", yol.istekler)
		}
		d.srv.AjanGosterIste("nMac", "orca-ev:1")
		d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-ev:1","burada":false}`)
		if !slices.Equal(evOrca.gosterdi, []string{"orca-ev:1"}) || !strings.Contains(ev.kayitMetni(), "olay=ajan-gosterildi cihaz=ofis-mac") {
			t.Fatalf("ajan öbür Mac'te gösterilmeliydi: %q", evOrca.gosterdi)
		}
		d.srv.AjanGosterIste("nMac", "pencere-ttys001-5")
		d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"pencere-ttys001-5","burada":false}`)
		for hata, metin := range map[error]string{pencere.ErrPencereYok: metinPencereYok, pencere.ErrAcilamadi: metinPencereAcilmadi} {
			evPencereleri.gosterHat = hata
			d.srv.AjanGosterIste("nMac", "pencere-ttys001-5")
			d.bekle(satirHataMesaji(metin, ileti.IstekAjanGoster))
		}
		evOrca.gosterHat = ajan.ErrAjanYok
		d.srv.AjanGosterIste("nMac", "orca-ev:1")
		d.bekle(satirHataMesaji(metinAjanYok, ileti.IstekAjanGoster))
		evOrca.yok = true
		d.srv.AjanGosterIste("nMac", "orca-ev:1")
		d.bekle(satirHataMesaji(metinOrcaYok, ileti.IstekAjanGoster))
		evOrca.yok, evOrca.gosterHat = false, nil
		yol.istekler = nil
		d.srv.AjanGosterIste("nMac", "../kimlik")
		d.bekle(satirHataMesaji(metinAjanYok, ileti.IstekAjanGoster))
		if len(yol.istekler) != 0 {
			t.Fatalf("bozuk kimlik karşı Mac'e gitmemeliydi: %q", yol.istekler)
		}

		// Yanıt vermeyen Mac listeyi yalnızca bir kez bekletir, bir dakika sonra yeniden denenir.
		yol.hedef = nil
		basla := time.Now()
		d.srv.AjanlariIste()
		time.Sleep(macYanitSuresi)
		d.bekle(tekBasina)
		d.srv.AjanlariIste()
		d.bekle(tekBasina)
		if gecen := time.Since(basla); gecen != macYanitSuresi || len(yol.istekler) != 2 {
			t.Fatalf("susan Mac'e yeniden sorulmamalıydı: %v %q", gecen, yol.istekler)
		}
		yol.hedef = evSunucusu.Handler
		time.Sleep(susanMacArasi)
		d.srv.AjanlariIste()
		d.bekle(ikisi)

		// Karşı Mac, sahibin olmayan bir cihaza ya da kişiye ajanlarını vermez.
		yol.gonderen = netip.MustParseAddr("100.64.0.99")
		d.srv.AjanlariIste()
		d.bekle(tekBasina)
		yol.gonderen, yol.sahip = ofisAdresi, "baska@example.com"
		time.Sleep(susanMacArasi)
		d.srv.AjanlariIste()
		d.bekle(tekBasina)
	})
}

// Orca'lar eşliyse ajan bu Mac'te açılır, öbür Mac'e hiç gidilmez; olmayan her durumda eski yol sürer.
func TestOburMacinAjaniBuradaAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, durum := ofisDurumu()
		durum.AdresVer(netip.MustParseAddr("100.64.0.1"), "nMac")
		durum.AdresVer(netip.MustParseAddr("fd7a:115c:a1e0::1"), "nMac")
		durum.AdresVer(netip.MustParseAddr("100.64.0.9"), "nKapali")
		orca := &sahteOrca{}
		gosterildi := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		yol := &serveYolu{hedef: gosterildi, gonderen: telefonAdresi, sahip: testSahip}
		d := ajanDuzenegi(t, &sahteTailnet{durum: durum}, orcali(orca), func(s *Secenekler) { s.OburMacler = yol })
		goster := func(burada bool) {
			t.Helper()
			orca.burada, yol.istekler = nil, nil
			d.srv.AjanGosterIste("nMac", "orca-ev:1")
			if burada {
				d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-ev:1","burada":true}`)
			} else {
				d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-ev:1","burada":false}`)
			}
			if (len(yol.istekler) == 0) != burada {
				t.Fatalf("burada=%v iken öbür Mac'e giden istekler: %q", burada, yol.istekler)
			}
		}

		for _, adres := range []string{"100.64.0.1", "::ffff:100.64.0.1", "fd7a:115c:a1e0::1", testDNS, strings.ToUpper(testDNS) + "."} {
			orca.eslisi = adres
			goster(true)
			if !slices.Equal(orca.burada, []string{"orca-ev:1"}) {
				t.Fatalf("%s: %q", adres, orca.burada)
			}
		}
		if n := strings.Count(d.kayitMetni(), "olay=ajan-gosterildi"); n != 5 {
			t.Fatalf("burada açılan ajan kayda geçmeliydi: %d", n)
		}
		// Başka bir bilgisayarla eşli Orca bu ajan için kullanılmaz.
		for _, adres := range []string{"", "100.64.0.9", "100.64.0.77", "192.168.1.5", "kapali-mac.tail1234.ts.net", "ornek-mac"} {
			orca.eslisi = adres
			goster(false)
			if len(orca.burada) != 0 {
				t.Fatalf("%q bu Mac sayılmamalıydı", adres)
			}
		}

		orca.eslisi = "100.64.0.1"
		d.srv.AjanGosterIste("nMac", "../kimlik")
		d.bekle(satirHataMesaji(metinAjanYok, ileti.IstekAjanGoster))
		if len(orca.burada) != 0 {
			t.Fatalf("bozuk kimlik Orca'ya gitmemeliydi: %q", orca.burada)
		}
		for _, hata := range []error{ajan.ErrBuradaAcilmaz, ajan.ErrOrcaYok} {
			orca.buradaHat = hata
			goster(false)
		}
		if strings.Contains(d.kayitMetni(), "nerede=ajan-burada-goster") {
			t.Fatal("olağan durumlar hata sayılmamalıydı")
		}
		orca.buradaHat = errors.New("biçim değişmiş")
		goster(false)
		if !strings.Contains(d.kayitMetni(), "nerede=ajan-burada-goster") {
			t.Fatal("beklenmeyen hata kayda geçmeliydi")
		}
		// Uyuyan Mac'e bağlanmaya çalışan Orca asıl yolu bekletmez.
		orca.buradaHat, orca.buradaSurer = nil, time.Hour
		yol.istekler = nil
		d.srv.AjanGosterIste("nMac", "orca-ev:1")
		time.Sleep(buradaGosterSuresi - time.Millisecond)
		d.bekle()
		time.Sleep(time.Millisecond)
		d.bekle(`{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-ev:1","burada":false}`)
		if len(yol.istekler) != 1 {
			t.Fatalf("süre dolunca öbür Mac'e gidilmeliydi: %q", yol.istekler)
		}
		orca.buradaSurer, orca.yok = 0, true
		goster(false)
	})
}

func TestOrcaTelefonda(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		orca := &sahteOrca{telefon: true}
		d := ajanDuzenegi(t, yeniTailnet(), orcali(orca))
		for range 3 {
			if !d.srv.OrcaTelefonda(t.Context()) {
				t.Fatal("eşli telefon görülmeliydi")
			}
		}
		if orca.telefonSoru != 1 {
			t.Fatalf("liste her yenilendiğinde sorulmamalıydı: %d", orca.telefonSoru)
		}
		orca.telefonHat = errors.New("eski Orca")
		time.Sleep(telefonEsliOmru)
		if d.srv.OrcaTelefonda(t.Context()) {
			t.Fatal("sorulamayan Orca'da telefon yok sayılmalıydı")
		}
		orca.telefonHat, orca.yok = nil, true
		time.Sleep(telefonEsliOmru)
		if d.srv.OrcaTelefonda(t.Context()) || orca.telefonSoru != 2 {
			t.Fatal("kurulu olmayan Orca'ya sorulmamalıydı")
		}
	})
}

func TestOburMacinBozukYaniti(t *testing.T) {
	_, durum := ofisDurumu()
	mac := durum.Cihazlar[slices.IndexFunc(durum.Cihazlar, func(c tailnet.Cihaz) bool { return c.ID == "nMac" })]
	yanitla := func(kod int, govde string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://baska.example.com/")
			w.WriteHeader(kod)
			_, _ = io.WriteString(w, govde)
		})
	}
	for ad, o := range map[string]struct {
		hedef    http.Handler
		beklenen int // -1: hata
	}{
		"eski Yaver":        {yanitla(403, `{"hata":"izin-yok"}`), -1},
		"yönlendirme":       {yanitla(302, `{"ajanlar":[]}`), -1},
		"JSON değil":        {yanitla(200, `<html>`), -1},
		"çok büyük":         {yanitla(200, `{"ajanlar":[]}`+strings.Repeat(" ", azamiYanitBayti)), -1},
		"tanınmayan satır":  {yanitla(200, `{"ajanlar":[{"id":"a/b","durum":"bitti"},{"id":"a","kaynak":"orca","durum":"bitti"}]}`), 1},
		"boş":               {yanitla(200, `{"ajanlar":[]}`), 0},
		"alanı eksik yanıt": {yanitla(200, `{}`), 0},
	} {
		t.Run(ad, func(t *testing.T) {
			yol := &serveYolu{hedef: o.hedef, gonderen: telefonAdresi}
			ajanlar, err := yeniOburMacler(yol, testKapi).ajanlar(t.Context(), durum, mac)
			if (err != nil) != (o.beklenen < 0) || (err == nil && len(ajanlar) != o.beklenen) || len(yol.istekler) != 1 {
				t.Fatalf("beklenen %d, alınan %v %v %q", o.beklenen, ajanlar, err, yol.istekler)
			}
		})
	}
}

func TestTailscaleKapaliykenBuMacinAjanlari(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.durumHatasi = errors.New("kapalı")
		d := ajanDuzenegi(t, tn, orcali(&sahteOrca{ajanlar: []ajan.Ajan{orcaAjani("orca-a", ajan.DurumBitti)}}))
		d.srv.AjanlariIste()
		d.bekle(`{"tip":"ajanlar","macler":[{"cihaz":"","buMac":true,"ajanlar":[` + ajanSatiri("orca-a", "bitti") + `]}]}`)
	})
}
