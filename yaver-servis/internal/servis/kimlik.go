package servis

import (
	"context"
	"errors"
	"net/netip"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

// Aşağıdaki uyarlayıcılar yetki zincirinin sorularını yanıtlar. Emin olunamayan her durumda
// yanıt "hayır"dır: erişim kapalıysa, Tailscale okunamadıysa, adres sahibin cihazı değilse.

type kimlikKaynagi struct{ s *Servis }

func (s *Servis) KimlikKaynagi() yetki.KimlikKaynagi { return kimlikKaynagi{s} }

// tailnetDurumu, erişim kapalıyken Tailscale'e hiç sormaz; serve kapalıyken 127.0.0.1'e
// istek yağdıran yerel bir süreç komut da çalıştıramaz.
func (s *Servis) tailnetDurumu() (tailnet.Durum, bool) {
	if !s.ErisimAcik() {
		return tailnet.Durum{}, false
	}
	d, err := s.tailnet.Durum(context.Background())
	if err != nil || d.Hal != tailnet.HalCalisiyor || d.Etiketli {
		return tailnet.Durum{}, false
	}
	return d, true
}

func (k kimlikKaynagi) Sahip() (string, bool) {
	d, tamam := k.s.tailnetDurumu()
	return d.SahipGirisAdi, tamam && d.SahipGirisAdi != ""
}

func (k kimlikKaynagi) DNSAdi() string {
	d, _ := k.s.tailnetDurumu()
	return d.BuCihaz.DNSAdi
}

func (k kimlikKaynagi) Sonek() string {
	d, _ := k.s.tailnetDurumu()
	return d.Sonek
}

func (k kimlikKaynagi) Cihaz(adres netip.Addr) (string, bool) {
	d, _ := k.s.tailnetDurumu()
	c, varMi := d.AdresinCihazi(adres)
	if !varMi {
		return "", false
	}
	k.s.taninanlar.Store(c.ID, c)
	return c.ID, true
}

func (k kimlikKaynagi) SahibininAdi(dnsAdi string) bool {
	d, tamam := k.s.tailnetDurumu()
	return tamam && d.SahibininAdi(dnsAdi)
}

type biletDenetcisi struct{ s *Servis }

func (s *Servis) BiletDenetcisi() yetki.BiletDenetcisi { return biletDenetcisi{s} }

func (b biletDenetcisi) BiletKullan(bilet, tur, hedef string) (string, uint64, bool) {
	if gecis.Tur(tur) == gecis.TurDosya {
		cihazID, kusak, tamam := b.s.defter.DosyaBiletiKullan(bilet, hedef)
		return cihazID, uint64(kusak), tamam
	}
	if hedef != "" {
		return "", 0, false
	}
	cihazID, kusak, tamam := b.s.defter.BiletKullan(bilet, gecis.Tur(tur))
	return cihazID, uint64(kusak), tamam
}

// MacAdi, bu Mac'in Tailscale'deki adıdır; okunamadıysa boştur.
func (s *Servis) MacAdi() string {
	d, _ := s.tailnetDurumu()
	return d.BuCihaz.Ad
}

// TailnetCihazlari, bu Mac'i ve sahibinin öbür cihazlarını döndürür. Hatanın metni
// kullanıcıya gösterilecek cümledir.
func (s *Servis) TailnetCihazlari(ctx context.Context) ([]tailnet.Cihaz, error) {
	d, err := s.tailnet.Durum(ctx)
	if err != nil {
		s.hataKaydet("cihazlar", err)
		return nil, errors.New(metinCihazlarOkunamadi)
	}
	if d.Hal != tailnet.HalCalisiyor {
		return nil, errors.New(tailscaleHalMetni(d.Hal))
	}
	cihazlar := make([]tailnet.Cihaz, 0, len(d.Cihazlar)+1)
	if d.BuCihaz.ID != "" {
		cihazlar = append(cihazlar, d.BuCihaz)
	}
	return append(cihazlar, d.Cihazlar...), nil
}
