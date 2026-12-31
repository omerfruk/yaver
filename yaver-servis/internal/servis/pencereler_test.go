package servis

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
)

type sahtePencereler struct {
	kilit     sync.Mutex
	liste     []pencere.Pencere
	hata      error
	sorulan   int
	gosterdi  []string
	gosterHat error
	kaynak    ayna.Kaynak
	acHat     error
}

func (p *sahtePencereler) Ac(context.Context, string) (ayna.Kaynak, error) { return p.kaynak, p.acHat }

func (p *sahtePencereler) Listele(context.Context) ([]pencere.Pencere, error) {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	p.sorulan++
	return slices.Clone(p.liste), p.hata
}

func (p *sahtePencereler) Goster(_ context.Context, id string) error {
	p.kilit.Lock()
	defer p.kilit.Unlock()
	p.gosterdi = append(p.gosterdi, id)
	return p.gosterHat
}

func pencereli(p *sahtePencereler) func(*Secenekler) {
	return func(s *Secenekler) { s.Pencereler = p }
}

func TestPenceredekiAjanlar(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		simdi := time.Now()
		p := &sahtePencereler{liste: []pencere.Pencere{
			{ID: "pencere-1", Program: "zsh", Kabuk: true, Uygulama: "iTerm", Zaman: simdi},
			{ID: "pencere-2", Program: "claude", Ajan: "claude", Durum: ajan.DurumBekliyor, Baslik: "Giriş", Klasor: "yaver", Uygulama: "iTerm", Zaman: simdi},
			{ID: "pencere-3", Program: "codex", Ajan: "codex", Klasor: "~", Uygulama: "Terminal", Zaman: simdi},
			{ID: "pencere-4", Program: "claude", Ajan: "claude", Durum: ajan.DurumBitti, Uygulama: "iTerm", Zaman: simdi.Add(-25 * time.Hour)},
		}}
		d := ajanDuzenegi(t, yeniTailnet(), pencereli(p))
		d.terminal.yol = ""
		if !d.srv.AjanVar() {
			t.Fatal("tmux ve Orca yokken de pencerelerdeki ajanlar görünmeliydi")
		}
		liste := d.srv.Ajanlar(t.Context())
		if len(liste) != 2 {
			t.Fatalf("yalnızca süren iki ajan bekleniyordu: %+v", liste)
		}
		if a := liste[0]; a.ID != "pencere-2" || a.Kaynak != ajan.KaynakPencere || a.Durum != ajan.DurumBekliyor || a.Baslik != "Giriş" || a.Proje != "yaver" {
			t.Errorf("beklenmeyen ajan: %+v", a)
		}
		// Ev klasörü bir proje değildir; durumunu bildirmeyen ajanın yalnızca açık olduğu bilinir.
		if a := liste[1]; a.Durum != ajan.DurumAcik || a.Proje != "" || a.Baslik != "codex" {
			t.Errorf("beklenmeyen ajan: %+v", a)
		}
		// Oturum listesi hepsini gösterir; iki liste de aynı bakışı paylaşır.
		if n := len(d.srv.Pencereler(t.Context())); n != 4 || p.sorulan != 1 {
			t.Fatalf("4 pencere ve tek sorgu bekleniyordu: %d %d", n, p.sorulan)
		}

		p.hata, p.liste = errors.New("ps yok"), nil
		for range 3 {
			time.Sleep(ajanOmru)
			d.srv.Ajanlar(t.Context())
		}
		if n := strings.Count(d.kayitMetni(), "nerede=pencere-listele"); n != 1 {
			t.Fatalf("süren arıza bir kez yazılmalıydı: %d", n)
		}
	})
}

func TestPencereGoster(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &sahtePencereler{}
		orca := &sahteOrca{}
		d := ajanDuzenegi(t, yeniTailnet(), pencereli(p), orcali(orca))
		d.erisimiAc()
		if err := d.srv.AjanGoster(t.Context(), d.tani(telefonAdresi), "pencere-ttys001-5"); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(p.gosterdi, []string{"pencere-ttys001-5"}) || len(orca.gosterdi) != 0 {
			t.Fatalf("Orca'ya değil pencereye gidilmeliydi: %q %q", p.gosterdi, orca.gosterdi)
		}
		if metin := d.kayitMetni(); !strings.Contains(metin, "olay=pencere-gosterildi cihaz=ornek-telefon") {
			t.Fatalf("kimin gösterttiği yazılmalıydı:\n%s", metin)
		}
		for hata, metin := range map[error]string{pencere.ErrPencereYok: metinPencereYok, pencere.ErrAcilamadi: metinPencereAcilmadi} {
			p.gosterHat = hata
			d.srv.AjanGosterIste("", "pencere-a")
			d.bekle(satirHataMesaji(metin, ileti.IstekAjanGoster))
		}
	})
}

func TestPencereAc(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &sahtePencereler{acHat: errors.New("iTerm'e bağlanılamadı")}
		d := ajanDuzenegi(t, yeniTailnet(), pencereli(p))
		if _, err := d.srv.PencereAc(t.Context(), "tel", "pencere-1"); !errors.Is(err, p.acHat) {
			t.Fatalf("hata iletilmeliydi: %v", err)
		}
		p.acHat = nil
		if _, err := d.srv.PencereAc(t.Context(), "tel", "pencere-1"); err != nil {
			t.Fatal(err)
		}
		d = ajanDuzenegi(t, yeniTailnet())
		if _, err := d.srv.PencereAc(t.Context(), "tel", "pencere-1"); !errors.Is(err, pencere.ErrPencereYok) {
			t.Fatalf("pencerelere bakılmazken: %v", err)
		}
	})
}

func TestOrcadakiAjanTerminaliyleEslesir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &sahtePencereler{liste: []pencere.Pencere{
			{ID: "pencere-1", Program: "claude", Ajan: "claude", Uygulama: "Orca", Acilir: true, OrcaTutamaci: "term_a"},
			{ID: "pencere-2", Program: "claude", Ajan: "claude", Uygulama: "iTerm", Acilir: true},
			{ID: "pencere-3", Program: "claude", Ajan: "claude", Uygulama: "Terminal"},
		}}
		orca := &sahteOrca{ajanlar: []ajan.Ajan{
			{ID: "orca-a", Kaynak: ajan.KaynakOrca, Durum: ajan.DurumCalisiyor, Tutamac: "term_a"},
			{ID: "orca-b", Kaynak: ajan.KaynakOrca, Durum: ajan.DurumCalisiyor, Tutamac: "term_b"},
			{ID: "orca-sohbet", Kaynak: ajan.KaynakOrca, Durum: ajan.DurumCalisiyor},
		}}
		d := ajanDuzenegi(t, yeniTailnet(), pencereli(p), orcali(orca))
		eslesen := map[string]string{}
		for _, a := range d.srv.Ajanlar(t.Context()) {
			eslesen[a.ID] = a.Pencere
		}
		beklenen := map[string]string{"orca-a": "pencere-1", "orca-b": "", "orca-sohbet": "", "pencere-2": "pencere-2", "pencere-3": ""}
		for id, pencereID := range beklenen {
			if olan, varMi := eslesen[id]; !varMi || olan != pencereID {
				t.Errorf("%s: %q, beklenen %q (%v)", id, olan, pencereID, eslesen)
			}
		}
		if _, varMi := eslesen["pencere-1"]; varMi {
			t.Error("Orca'daki ajan iki kez listelendi")
		}
		if liste := d.srv.Pencereler(t.Context()); len(liste) != 2 {
			t.Errorf("Orca'daki ajan pencereler arasında: %+v", liste)
		}
	})
}
