package ajan

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrTerminalBitti, Orca'daki terminalin kapandığını söyler.
var ErrTerminalBitti = errors.New("Orca'daki terminal kapandı")

// OrcaTerminali, Orca'nın sekmelerinden biridir.
type OrcaTerminali struct {
	Tutamac  string
	Klasor   string    // çalışma alanının tam yolu
	SonCikti time.Time // bilinmiyorsa sıfır
}

// Terminaller, Orca'nın bu Mac'te açık ve yazılabilen terminalleridir.
func (o *Orca) Terminaller(ctx context.Context) ([]OrcaTerminali, error) {
	var yanit struct {
		Terminaller []struct {
			Tutamac    string `json:"handle"`
			Klasor     string `json:"worktreePath"`
			SonCikti   int64  `json:"lastOutputAt"`
			Bagli      bool   `json:"connected"`
			Yazilabili bool   `json:"writable"`
			Nerede     string `json:"executionHostId"`
		} `json:"terminals"`
	}
	if err := o.sor(ctx, &yanit, "terminal", "list", "--limit", "200"); err != nil {
		return nil, err
	}
	var liste []OrcaTerminali
	for _, t := range yanit.Terminaller {
		if !t.Bagli || !t.Yazilabili || t.Nerede != "local" || !tutamacDeseni.MatchString(t.Tutamac) {
			continue
		}
		yeni := OrcaTerminali{Tutamac: t.Tutamac, Klasor: t.Klasor}
		if t.SonCikti > 0 {
			yeni.SonCikti = time.UnixMilli(t.SonCikti)
		}
		liste = append(liste, yeni)
	}
	return liste, nil
}

// TerminalEkrani, terminalde o an görünen satırlardır. Orca renkleri ve imleci vermez.
func (o *Orca) TerminalEkrani(ctx context.Context, tutamac string) ([]string, error) {
	if !tutamacDeseni.MatchString(tutamac) {
		return nil, ErrTerminalBitti
	}
	var yanit struct {
		Terminal struct {
			Durum    string   `json:"status"`
			Satirlar []string `json:"tail"`
			Kaynak   string   `json:"source"`
		} `json:"terminal"`
	}
	if err := o.sor(ctx, &yanit, "terminal", "read", "--terminal", tutamac, "--screen"); err != nil {
		return nil, err
	}
	if yanit.Terminal.Durum == "exited" {
		return nil, ErrTerminalBitti
	}
	if yanit.Terminal.Kaynak != "screen" {
		// Orca ekranı çizemeyince biriken çıktıyı verir; üst üste binmiş satırlar ekran sanılmasın.
		return nil, errors.New("Orca terminalin ekranını vermedi")
	}
	return yanit.Terminal.Satirlar, nil
}

// TerminaleYaz, yazıyı olduğu gibi iletir; Enter eklenmez.
func (o *Orca) TerminaleYaz(ctx context.Context, tutamac, yazi string) error {
	// Komut argümanı sıfır baytı taşıyamaz.
	yazi = strings.ReplaceAll(yazi, "\x00", "")
	if yazi == "" {
		return nil
	}
	if !tutamacDeseni.MatchString(tutamac) {
		return ErrTerminalBitti
	}
	// "=" ile bitişik: "--" ile başlayan bir yazı seçenek sanılmasın.
	return o.sor(ctx, nil, "terminal", "send", "--terminal", tutamac, "--text="+yazi)
}
