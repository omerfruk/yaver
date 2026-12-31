package terminal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAjanlarTmuxYok(t *testing.T) {
	t.Parallel()
	y := Yeni(TmuxYolu("/yok/tmux"), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	if _, err := y.Ajanlar(context.Background()); !errors.Is(err, ErrTmuxYok) {
		t.Fatalf("Ajanlar = %v, beklenen ErrTmuxYok", err)
	}
}

func TestAjanlarGercekTmux(t *testing.T) {
	t.Parallel()
	yal, y, ev := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	if ajanlar, err := y.Ajanlar(ctx); err != nil || len(ajanlar) != 0 {
		t.Fatalf("sunucu yokken boş liste bekleniyordu: %v %v", ajanlar, err)
	}

	// Ajanın kendisi değil, adını taşıyan bir betik çalışır.
	klasor := filepath.Join(ev, "proje | bir")
	if err := os.Mkdir(klasor, 0o700); err != nil {
		t.Fatal(err)
	}
	betik := filepath.Join(ev, "claude")
	if err := os.WriteFile(betik, []byte("#!/bin/sh\nprintf '\\033]2;✳ Giriş | düzeltmesi\\007'\nsleep 60\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	yal.calistir(t, "new-session", "-d", "-s", "bos", "-x", "80", "-y", "24")
	yal.calistir(t, "new-session", "-d", "-s", "ajanli", "-c", klasor, "-x", "80", "-y", "24", betik)
	// Adı Yaver'in kurallarına uymayan oturum telefonda açılamaz, listeye de girmez.
	yal.calistir(t, "new-session", "-d", "-s", "iki|ajanli", "-x", "80", "-y", "24", betik)

	son := time.Now().Add(10 * time.Second)
	for {
		ajanlar, err := y.Ajanlar(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if len(ajanlar) == 1 && ajanlar[0].Baslik != "" {
			a := ajanlar[0]
			if a.Oturum != "ajanli" || a.Ajan != "claude" || a.Baslik != "Giriş | düzeltmesi" || filepath.Base(a.Klasor) != "proje | bir" {
				t.Fatalf("beklenmeyen ajan: %+v", a)
			}
			if fark := time.Since(a.Zaman); fark < -time.Minute || fark > time.Minute {
				t.Fatalf("son hareket şimdi olmalıydı: %v", a.Zaman)
			}
			return
		}
		if time.Now().After(son) {
			t.Fatalf("ajan görülmedi: %+v", ajanlar)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestOnPlandaOlmayanAjanSayilmaz(t *testing.T) {
	t.Parallel()
	ps := filepath.Join(t.TempDir(), "ps")
	betik := "#!/bin/sh\nprintf 'ttys001  Ss   -zsh\\nttys001  T    claude\\nttys002  S+   node /x/codex --istem gizli\\nttys002  S+   claude\\n'\nexit 1\n"
	if err := os.WriteFile(ps, []byte(betik), 0o700); err != nil {
		t.Fatal(err)
	}
	ajanlar, err := Yeni(PsYolu(ps)).onPlandakiAjanlar(context.Background(), []*bolme{{uc: "ttys001"}, {uc: "ttys002"}})
	if err != nil || len(ajanlar) != 1 || ajanlar["ttys002"] != "codex" {
		t.Fatalf("yalnızca ön plandaki ilk ajan bekleniyordu: %v %v", ajanlar, err)
	}
}

func TestBaslikDuzelt(t *testing.T) {
	t.Parallel()
	for baslik, beklenen := range map[string]string{
		"ornek-mac.local": "", "ornek-mac": "", "✳ Testler": "Testler", "⠐ Testler": "Testler", "✳ ": "", "2 iş kaldı": "2 iş kaldı",
	} {
		if d := baslikDuzelt(baslik, "ornek-mac.local"); d != beklenen {
			t.Errorf("%q: %q, beklenen %q", baslik, d, beklenen)
		}
	}
}
