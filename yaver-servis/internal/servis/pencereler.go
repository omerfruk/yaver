package servis

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
)

// pencereAlani, açık pencerelerin listesini kısa süre saklar: ajanlar da oturumlar da ona bakar.
type pencereAlani struct {
	kaynak Pencereler

	kilit    sync.Mutex
	liste    []pencere.Pencere
	alindi   time.Time
	hataliMi bool
}

// Pencereler, terminal uygulamalarında açık duran sekmelerdir. Okunamaması hata sayılmaz; tmux
// oturumları ve ajanlar yine görünür.
func (s *Servis) Pencereler(ctx context.Context) []pencere.Pencere {
	return slices.DeleteFunc(s.butunPencereler(ctx), func(p pencere.Pencere) bool { return p.OrcaTutamaci != "" })
}

// butunPencereler, Orca'nın kendi listesindeki ajanların terminallerini de verir.
func (s *Servis) butunPencereler(ctx context.Context) []pencere.Pencere {
	p := &s.pencereler
	if p.kaynak == nil {
		return nil
	}
	p.kilit.Lock()
	defer p.kilit.Unlock()
	if !p.alindi.IsZero() && time.Since(p.alindi) < ajanOmru {
		return slices.Clone(p.liste)
	}
	liste, err := p.kaynak.Listele(ctx)
	if ctx.Err() != nil {
		// Yarıda bırakılan isteğin eksik listesi sonraki isteğe verilmez.
		return nil
	}
	p.liste, p.alindi = liste, time.Now()
	// Liste saniyeler arayla sorulur; süren bir arıza kaydı doldurmasın.
	if err != nil && !p.hataliMi {
		s.hataKaydet("pencere-listele", err)
	}
	p.hataliMi = err != nil
	return slices.Clone(liste)
}

// pencereAjanlari, pencerelerde çalışan ajanları ajan listesinin satırlarına çevirir.
func pencereAjanlari(pencereler []pencere.Pencere) []ajan.Ajan {
	var ajanlar []ajan.Ajan
	for _, p := range pencereler {
		if p.Ajan == "" || p.OrcaTutamaci != "" {
			continue
		}
		a := ajan.Ajan{ID: p.ID, Kaynak: ajan.KaynakPencere, Ajan: p.Ajan, Durum: p.Durum, Baslik: p.Baslik, Zaman: p.Zaman}
		if p.Acilir {
			a.Pencere = p.ID
		}
		if a.Durum == "" {
			a.Durum = ajan.DurumAcik
		}
		if p.Klasor != "~" && p.Klasor != "/" {
			a.Proje = p.Klasor
		}
		// Biten ajan açık pencerede haftalarca durabilir; listede Orca'dakiler kadar kalır.
		if a.Durum == ajan.DurumBitti && time.Since(p.Zaman) > ajan.BitenOmru {
			continue
		}
		ajanlar = append(ajanlar, a)
	}
	return ajanlar
}

func (s *Servis) pencereGoster(ctx context.Context, cihazID, id string) error {
	if s.pencereler.kaynak == nil {
		return pencere.ErrPencereYok
	}
	if err := s.pencereler.kaynak.Goster(ctx, id); err != nil {
		if ctx.Err() == nil && !errors.Is(err, pencere.ErrPencereYok) {
			s.hataKaydet("pencere-goster", err)
		}
		return err
	}
	// Kayda ne çalıştığı değil, yalnızca gösterildiği yazılır.
	s.kayit.Yaz(kayit.OlayPencereGosterildi, s.cihazAlanlari(cihazID)...)
	return nil
}

// PencereAc, pencerenin içini telefondaki terminalde göstermek üzere açar. Ne yazdığı ve ne yazıldığı
// kayda geçmez.
func (s *Servis) PencereAc(ctx context.Context, cihazID, id string) (ayna.Kaynak, error) {
	if s.pencereler.kaynak == nil {
		return nil, pencere.ErrPencereYok
	}
	kaynak, err := s.pencereler.kaynak.Ac(ctx, id)
	if err != nil {
		if !errors.Is(err, pencere.ErrPencereYok) && !errors.Is(err, ayna.ErrBitti) {
			s.hataKaydet("pencere-ac", err)
		}
		return nil, err
	}
	s.kayit.Yaz(kayit.OlayPencereAcildi, s.cihazAlanlari(cihazID)...)
	return kaynak, nil
}
