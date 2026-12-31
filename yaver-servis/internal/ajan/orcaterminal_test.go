package ajan

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOrcaTerminalleri(t *testing.T) {
	s := yeniSahteOrca(t)
	s.yaz("terminal-list.json", `{"ok":true,"result":{"terminals":[
	 {"handle":"term_a","worktreePath":"/ornek/yaver","lastOutputAt":1798534800500,"connected":true,"writable":true,"executionHostId":"local"},
	 {"handle":"term_b","worktreePath":"/ornek/yaver","lastOutputAt":null,"connected":true,"writable":true,"executionHostId":"local"},
	 {"handle":"term_kopuk","connected":false,"writable":true,"executionHostId":"local"},
	 {"handle":"term_salt","connected":true,"writable":false,"executionHostId":"local"},
	 {"handle":"term_uzak","connected":true,"writable":true,"executionHostId":"ssh:sunucu"},
	 {"handle":"--help","connected":true,"writable":true,"executionHostId":"local"}]}}`)
	liste, err := s.orca.Terminaller(context.Background())
	beklenen := []OrcaTerminali{{"term_a", "/ornek/yaver", time.UnixMilli(1798534800500)}, {"term_b", "/ornek/yaver", time.Time{}}}
	if err != nil || !slices.Equal(liste, beklenen) {
		t.Fatalf("%+v %v", liste, err)
	}
}

func TestOrcaTerminaliOkunurVeYazilir(t *testing.T) {
	s := yeniSahteOrca(t)
	ctx := context.Background()
	oku := func(yanit string) ([]string, error) {
		s.yaz("terminal-read.json", `{"ok":true,"result":{"terminal":`+yanit+`}}`)
		return s.orca.TerminalEkrani(ctx, "term_a")
	}
	if satirlar, err := oku(`{"status":"running","source":"screen","tail":["$ ls","a"]}`); err != nil || !slices.Equal(satirlar, []string{"$ ls", "a"}) {
		t.Fatalf("%q %v", satirlar, err)
	}
	if k := s.komutlar(); k != "terminal read --terminal term_a --screen --json" {
		t.Fatalf("komut: %q", k)
	}
	if _, err := oku(`{"status":"exited","source":"screen","tail":[]}`); !errors.Is(err, ErrTerminalBitti) {
		t.Errorf("biten terminal: %v", err)
	}
	if _, err := oku(`{"status":"running","source":"screen-unavailable","tail":["üst üste"]}`); err == nil {
		t.Error("ekran olmayan çıktı ekran sanıldı")
	}
	s.komutlar()

	s.yaz("terminal-send.json", `{"ok":true,"result":{}}`)
	// Yazılan, seçeneğe benzese de yazı kalır.
	if err := s.orca.TerminaleYaz(ctx, "term_a", "--enter\x00"); err != nil {
		t.Fatal(err)
	}
	if k := s.komutlar(); k != "terminal send --terminal term_a --text=--enter --json" {
		t.Fatalf("komut: %q", k)
	}
	if err := s.orca.TerminaleYaz(ctx, "term_a", "\x00"); err != nil || s.komutlar() != "" {
		t.Errorf("boş yazı için komut çalıştı: %v", err)
	}
	for _, tutamac := range []string{"", "--help", "term_a b"} {
		if err := s.orca.TerminaleYaz(ctx, tutamac, "x"); !errors.Is(err, ErrTerminalBitti) || s.komutlar() != "" {
			t.Errorf("%q: %v", tutamac, err)
		}
	}
	// Yazılan parola da olabilir; hata metni kayda geçer.
	s.yaz("terminal-send.json", `bozuk`)
	if err := s.orca.TerminaleYaz(ctx, "term_a", "gizli-yazi"); err == nil || strings.Contains(err.Error(), "gizli") {
		t.Errorf("hata: %v", err)
	}
}
