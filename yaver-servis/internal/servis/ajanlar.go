package servis

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

const (
	// ajanOmru: liste birkaç telefonda ve Mac'te birden açıkken her bakış ayrı komut çalıştırmasın.
	ajanOmru        = 2 * time.Second
	telefonEsliOmru = time.Minute
	// Öbür Mac uyuyorsa Orca'nın aracı bağlanmayı bekler; asıl yol onun ardından denenir.
	buradaGosterSuresi = 5 * time.Second
	terminalOnEki      = "terminal-"
	ajanListelemede    = "ajan-listele"
)

// ajanAlani, bu Mac'in ajan listesini kısa süre saklar.
type ajanAlani struct {
	orca Orca

	kilit    sync.Mutex
	liste    []ajan.Ajan
	alindi   time.Time
	hataliMi bool

	telefonKilidi sync.Mutex
	telefonEsli   bool
	telefonAni    time.Time
}

// AjanVar, bu Mac'te ajan aranacak bir yer olduğunu söyler. Hiç yoksa arayüz bölümü göstermez.
func (s *Servis) AjanVar() bool {
	return s.orcaVar() || s.pencereler.kaynak != nil || s.terminal.TmuxYolu() != ""
}

func (s *Servis) orcaVar() bool { return s.ajanlar.orca != nil && s.ajanlar.orca.Var() }

// OrcaTelefonda, bu Mac'in Orca'sına eşli bir telefon olduğunu söyler. Sorulamıyorsa (kapalı ya
// da eski Orca) yoktur: yalnızca telefondaki bir düğmeyi gösterir.
func (s *Servis) OrcaTelefonda(ctx context.Context) bool {
	if !s.orcaVar() {
		return false
	}
	a := &s.ajanlar
	a.telefonKilidi.Lock()
	defer a.telefonKilidi.Unlock()
	if a.telefonAni.IsZero() || time.Since(a.telefonAni) >= telefonEsliOmru {
		esli, err := a.orca.TelefonEsli(ctx)
		if ctx.Err() != nil {
			return false
		}
		a.telefonEsli, a.telefonAni = esli && err == nil, time.Now()
	}
	return a.telefonEsli
}

// Ajanlar, bu Mac'teki ajanlardır. Kaynaklardan biri okunamazsa öbürünün ajanları gelir; ajan
// listesi Yaver'in asıl işi değildir ve bozulması hiçbir ekranı kapatmaz.
func (s *Servis) Ajanlar(ctx context.Context) []ajan.Ajan {
	a := &s.ajanlar
	a.kilit.Lock()
	defer a.kilit.Unlock()
	if !a.alindi.IsZero() && time.Since(a.alindi) < ajanOmru {
		return slices.Clone(a.liste)
	}

	var hatalar []error
	liste, err := s.terminalAjanlari(ctx)
	hatalar = append(hatalar, err)
	// Penceresi okunamayan Mac'in hatasını Pencereler yazar.
	pencereler := s.butunPencereler(ctx)
	liste = append(liste, pencereAjanlari(pencereler)...)
	if s.orcaVar() {
		orcadakiler, err := a.orca.Listele(ctx)
		if errors.Is(err, ajan.ErrOrcaYok) {
			err = nil
		}
		for i := range orcadakiler {
			a := &orcadakiler[i]
			if n := slices.IndexFunc(pencereler, func(p pencere.Pencere) bool { return a.Tutamac != "" && p.OrcaTutamaci == a.Tutamac }); n >= 0 {
				a.Pencere = pencereler[n].ID
			}
		}
		liste, hatalar = append(liste, orcadakiler...), append(hatalar, err)
	}
	if ctx.Err() != nil {
		// Yarıda bırakılan isteğin eksik listesi sonraki isteğe verilmez.
		return []ajan.Ajan{}
	}
	ajan.Sirala(liste)
	a.liste, a.alindi = ajan.Suz(liste), time.Now()

	// Liste saniyeler arayla sorulur; süren bir arıza kaydı doldurmasın.
	hata := errors.Join(hatalar...)
	if hata != nil && !a.hataliMi {
		s.hataKaydet(ajanListelemede, hata)
	}
	a.hataliMi = hata != nil
	return slices.Clone(a.liste)
}

func (s *Servis) terminalAjanlari(ctx context.Context) ([]ajan.Ajan, error) {
	oturumlar, err := s.terminal.Ajanlar(ctx)
	if errors.Is(err, terminal.ErrTmuxYok) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	liste := make([]ajan.Ajan, 0, len(oturumlar))
	for _, o := range oturumlar {
		a := ajan.Ajan{
			ID: terminalOnEki + o.Oturum, Kaynak: ajan.KaynakTerminal, Ajan: o.Ajan, Durum: ajan.DurumAcik,
			Baslik: o.Baslik, Zaman: o.Zaman, Oturum: o.Oturum,
		}
		if a.Baslik == "" {
			a.Baslik = o.Oturum
		}
		if o.Klasor != "" && o.Klasor != "/" {
			a.Proje = filepath.Base(o.Klasor)
		}
		liste = append(liste, a)
	}
	return liste, nil
}

// AjanGoster, bu Mac'teki Orca'yı ajana geçirir ya da kimliği verilen pencereyi öne getirir. cihazID
// isteyendir; Mac'ten istendiyse boştur. tmux'taki ajan burada gösterilmez: onu isteyen, oturumu
// kendi terminalinde açar.
func (s *Servis) AjanGoster(ctx context.Context, cihazID, id string) error {
	if pencere.Bizim(id) {
		return s.pencereGoster(ctx, cihazID, id)
	}
	if !s.orcaVar() {
		return ajan.ErrOrcaYok
	}
	if err := s.ajanlar.orca.Goster(ctx, id); err != nil {
		if ctx.Err() == nil && !errors.Is(err, ajan.ErrAjanYok) && !errors.Is(err, ajan.ErrOrcaYok) {
			s.hataKaydet("ajan-goster", err)
		}
		return err
	}
	// Kayda ajanın başlığı değil, yalnızca gösterildiği yazılır.
	s.kayit.Yaz(kayit.OlayAjanGosterildi, s.cihazAlanlari(cihazID)...)
	return nil
}

// AjanlariIste, uygulamaya bu Mac'in ve yanıt veren öbür Mac'lerin ajanlarını yollar. Sürerken
// gelen istek yenisini başlatmaz, süren sorgunun sonucuyla yanıtlanır.
func (s *Servis) AjanlariIste() {
	s.kilit.Lock()
	suruyor := s.ajanSoruluyor
	s.ajanSoruluyor = true
	s.kilit.Unlock()
	if suruyor {
		return
	}
	s.arkaplan(func() {
		macler := s.butunAjanlar(s.yasam)
		s.kilit.Lock()
		s.ajanSoruluyor = false
		s.kilit.Unlock()
		if s.yasam.Err() == nil {
			s.giden.ekle(ileti.Ajanlar{Macler: macler})
		}
	})
}

func (s *Servis) butunAjanlar(ctx context.Context) []ileti.MacAjanlari {
	d, err := s.tailnet.Durum(ctx)
	if err != nil {
		// Tailscale kapalıyken de bu Mac'in ajanları görünür.
		return []ileti.MacAjanlari{{BuMac: true, Ajanlar: s.Ajanlar(ctx), Pencereler: s.Pencereler(ctx)}}
	}
	macler := s.oburMacler.sorulacaklar(d)
	yanitlar := make([]*ileti.MacAjanlari, len(macler)+1)
	var bekleyen sync.WaitGroup
	bekleyen.Go(func() {
		// Bu Mac'in tmux oturumlarını uygulama zaten bilir (ileti.Oturumlar).
		yanitlar[0] = &ileti.MacAjanlari{Cihaz: d.BuCihaz.ID, BuMac: true, Ajanlar: s.Ajanlar(ctx), Pencereler: s.Pencereler(ctx)}
	})
	for i, mac := range macler {
		bekleyen.Go(func() {
			var oturumlar []terminal.OturumBilgisi
			var pencereler []pencere.Pencere
			var acik sync.WaitGroup
			acik.Go(func() { oturumlar, pencereler = s.oburMacler.oturumlar(ctx, d, mac) })
			ajanlar, err := s.oburMacler.ajanlar(ctx, d, mac)
			acik.Wait()
			if err == nil {
				yanitlar[i+1] = &ileti.MacAjanlari{Cihaz: mac.ID, Ajanlar: ajanlar, Oturumlar: oturumlar, Pencereler: pencereler}
			}
		})
	}
	bekleyen.Wait()
	var bulunan []ileti.MacAjanlari
	for _, y := range yanitlar {
		if y != nil {
			bulunan = append(bulunan, *y)
		}
	}
	return bulunan
}

// AjanGosterIste, uygulamanın seçtiği ajanı gösterir: olabiliyorsa bu Mac'in Orca'sında, yoksa
// ajanın bulunduğu Mac'te.
func (s *Servis) AjanGosterIste(cihaz, id string) {
	s.arkaplan(func() {
		if burada, err := s.ajaniGoster(s.yasam, cihaz, id); err == nil {
			s.giden.ekle(ileti.AjanGosterildi{Cihaz: cihaz, ID: id, Burada: burada})
		} else if s.yasam.Err() == nil {
			s.giden.ekle(ileti.Hata{Mesaj: ajanHataMetni(err), Istek: ileti.IstekAjanGoster})
		}
	})
}

func (s *Servis) ajaniGoster(ctx context.Context, cihaz, id string) (burada bool, err error) {
	if cihaz == "" {
		return true, s.AjanGoster(ctx, "", id)
	}
	d, err := s.tailnet.Durum(ctx)
	if err != nil {
		return false, errMacYanitVermedi
	}
	if cihaz == d.BuCihaz.ID {
		return true, s.AjanGoster(ctx, "", id)
	}
	i := slices.IndexFunc(d.Cihazlar, func(c tailnetCihazi) bool { return c.ID == cihaz })
	if i < 0 {
		return false, errMacYanitVermedi
	}
	if s.oburAjaniBuradaGoster(ctx, d, d.Cihazlar[i], id) {
		return true, nil
	}
	return false, s.oburMacler.goster(ctx, d, d.Cihazlar[i], id)
}

// oburAjaniBuradaGoster, öbür Mac'in ekranını açmaya gerek bırakmaz. Olmaması hata değildir: aynı
// ajan öbür Mac'te gösterilir, kullanıcıya söylenecek bir neden varsa o yol söyler.
func (s *Servis) oburAjaniBuradaGoster(ctx context.Context, d tailnet.Durum, mac tailnetCihazi, id string) bool {
	if !s.orcaVar() || !ajan.KimlikGecerli(id) || pencere.Bizim(id) {
		return false
	}
	ctx, iptal := context.WithTimeout(ctx, buradaGosterSuresi)
	defer iptal()
	err := s.ajanlar.orca.BuradaGoster(ctx, id, func(anaMakine string) bool { return macinAdresiMi(d, mac, anaMakine) })
	switch {
	case err == nil:
		s.kayit.Yaz(kayit.OlayAjanGosterildi, s.cihazAlanlari("")...)
		return true
	case errors.Is(err, ajan.ErrBuradaAcilmaz), errors.Is(err, ajan.ErrOrcaYok), errors.Is(err, ajan.ErrAjanYok), ctx.Err() != nil:
	default:
		s.hataKaydet("ajan-burada-goster", err)
	}
	return false
}

func macinAdresiMi(d tailnet.Durum, mac tailnetCihazi, anaMakine string) bool {
	if adres, err := netip.ParseAddr(anaMakine); err == nil {
		c, varMi := d.AdresinCihazi(adres.Unmap())
		return varMi && c.ID == mac.ID
	}
	return mac.DNSAdi != "" && strings.EqualFold(strings.TrimSuffix(anaMakine, "."), mac.DNSAdi)
}
