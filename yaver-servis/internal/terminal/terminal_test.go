package terminal

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAdGecerli(t *testing.T) {
	t.Parallel()

	ornekler := []struct {
		aciklama string
		ad       string
		beklenen bool
	}{
		{"tek harf", "a", true},
		{"tek rakam", "0", true},
		{"alt çizgi", "_", true},
		{"32 karakter", strings.Repeat("a", 32), true},
		{"karışık ve iç tire", "Az09_ortada-tire", true},
		{"boş", "", false},
		{"33 karakter", strings.Repeat("a", 33), false},
		{"boşluk içerir", "a b", false},
		{"tire ile başlar", "-x", false},
		{"yalnızca tire", "-", false},
		{"noktalı virgül", "a;b", false},
		{"komut ikamesi", "a$(b)", false},
		{"üst dizin", "../x", false},
		{"nokta", "a.b", false},
		{"iki nokta", "a:b", false},
		{"eşittir", "=a", false},
		{"Türkçe karakter", "türkçe", false},
		{"satır sonu", "a\n", false},
		{"NUL baytı", "a\x00b", false},
	}

	for _, o := range ornekler {
		t.Run(o.aciklama, func(t *testing.T) {
			t.Parallel()
			if got := AdGecerli(o.ad); got != o.beklenen {
				t.Errorf("AdGecerli(%q) = %v, beklenen %v", o.ad, got, o.beklenen)
			}
		})
	}
}

func TestGecersizAdSurecBaslatmaz(t *testing.T) {
	t.Parallel()

	sahte := yeniSahteTmux(t, "exit 0")
	y := Yeni(TmuxYolu(sahte.Yol), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	ctx := context.Background()

	gecersizler := []string{"", "-x", "a b", "a;b", "a$(b)", "../x", "a.b", "a:b", "=a", "ğ", "a\n", "a\x00b", strings.Repeat("z", 33)}
	for _, ad := range gecersizler {
		if err := y.Olustur(ctx, ad); !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("Olustur(%q) = %v, beklenen ErrAdGecersiz", ad, err)
		}
		if err := y.Bitir(ctx, ad); !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("Bitir(%q) = %v, beklenen ErrAdGecersiz", ad, err)
		}
		if _, err := y.AdDegistir(ctx, ad, "yeni"); !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("AdDegistir(%q, yeni) = %v, beklenen ErrAdGecersiz", ad, err)
		}
		if _, err := y.AdDegistir(ctx, "eski", ad); !errors.Is(err, ErrAdGecersiz) {
			t.Errorf("AdDegistir(eski, %q) = %v, beklenen ErrAdGecersiz", ad, err)
		}
		if err := y.FareAc(ctx, ad); !errors.Is(err, ErrOturumYok) {
			t.Errorf("FareAc(%q) = %v, beklenen ErrOturumYok", ad, err)
		}
		if b, err := y.Baglan(ctx, ad, 80, 24); !errors.Is(err, ErrAdGecersiz) {
			if b != nil {
				_ = b.Close()
			}
			t.Errorf("Baglan(%q) = %v, beklenen ErrAdGecersiz", ad, err)
		}
	}

	if cagrilar := sahte.cagrilar(t); len(cagrilar) != 0 {
		t.Fatalf("geçersiz adlarla sahte tmux %d kez çağrıldı, hiç çağrılmamalıydı", len(cagrilar))
	}
}

func TestDenetimSirasi(t *testing.T) {
	t.Parallel()

	// tmux yokken bile önce ad, sonra boyut, en son tmux varlığı denetlenir.
	y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	ctx := context.Background()

	if err := y.Olustur(ctx, "-kotu"); !errors.Is(err, ErrAdGecersiz) {
		t.Errorf("Olustur(-kotu) = %v, beklenen ErrAdGecersiz", err)
	}
	if err := y.Bitir(ctx, "-kotu"); !errors.Is(err, ErrAdGecersiz) {
		t.Errorf("Bitir(-kotu) = %v, beklenen ErrAdGecersiz", err)
	}
	if _, err := y.AdDegistir(ctx, "iyi", "-kotu"); !errors.Is(err, ErrAdGecersiz) {
		t.Errorf("AdDegistir(iyi, -kotu) = %v, beklenen ErrAdGecersiz", err)
	}
	// Hem ad hem boyut geçersizken önce ErrAdGecersiz dönmeli.
	if b, err := y.Baglan(ctx, "-kotu", 0, 0); !errors.Is(err, ErrAdGecersiz) {
		if b != nil {
			_ = b.Close()
		}
		t.Errorf("Baglan(-kotu, 0, 0) = %v, beklenen ErrAdGecersiz", err)
	}
	// Ad geçerli, boyut geçersizse ErrBoyutGecersiz dönmeli.
	if b, err := y.Baglan(ctx, "gecerli", 0, 24); !errors.Is(err, ErrBoyutGecersiz) {
		if b != nil {
			_ = b.Close()
		}
		t.Errorf("Baglan(gecerli, 0, 24) = %v, beklenen ErrBoyutGecersiz", err)
	}
}

func TestBoyutSinirlari(t *testing.T) {
	t.Parallel()

	ev := geciciEv(t)
	y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))
	ctx := context.Background()

	b, err := y.Baglan(ctx, "sinir", 80, 24)
	if err != nil {
		t.Fatalf("Baglan başarısız: %v", err)
	}
	defer func() { _ = b.Close() }()

	sinirlar := []struct {
		sutun, satir int
		gecerli      bool
	}{
		{0, 24, false},
		{-1, 24, false},
		{1, 24, true},
		{1000, 24, true},
		{1001, 24, false},
		{65537, 24, false}, // uint16 taşması 1 üretmemeli
		{80, 0, false},
		{80, -1, false},
		{80, 1, true},
		{80, 1000, true},
		{80, 1001, false},
		{80, 65537, false},
	}

	for _, s := range sinirlar {
		if BoyutGecerli(s.sutun, s.satir) != s.gecerli {
			t.Errorf("BoyutGecerli(%d, %d) = %v", s.sutun, s.satir, !s.gecerli)
		}
		errBoyutla := b.Boyutla(s.sutun, s.satir)
		if s.gecerli {
			if errBoyutla != nil {
				t.Errorf("Boyutla(%d, %d) beklenmeyen hata: %v", s.sutun, s.satir, errBoyutla)
			}
		} else {
			if !errors.Is(errBoyutla, ErrBoyutGecersiz) {
				t.Errorf("Boyutla(%d, %d) = %v, beklenen ErrBoyutGecersiz", s.sutun, s.satir, errBoyutla)
			}
			b2, errBaglan := y.Baglan(ctx, "sinir", s.sutun, s.satir)
			if b2 != nil {
				_ = b2.Close()
			}
			if !errors.Is(errBaglan, ErrBoyutGecersiz) {
				t.Errorf("Baglan(%d, %d) = %v, beklenen ErrBoyutGecersiz", s.sutun, s.satir, errBaglan)
			}
		}
	}

	// Geçerli uç değerlerle Baglan da başarılı olmalı (1x1 ve 1000x1000).
	for _, uc := range [][2]int{{1, 1}, {1000, 1000}} {
		bUc, err := y.Baglan(ctx, "uc", uc[0], uc[1])
		if err != nil {
			t.Errorf("Baglan(%d, %d) başarısız: %v", uc[0], uc[1], err)
			continue
		}
		_ = bUc.Close()
	}
}

func TestTmuxBul(t *testing.T) {
	t.Parallel()

	klasor := t.TempDir()
	dosyaYap := func(ad string, kip os.FileMode) string {
		yol := filepath.Join(klasor, ad)
		if err := os.WriteFile(yol, []byte("#!/bin/sh\n"), kip); err != nil {
			t.Fatalf("dosya oluşturulamadı: %v", err)
		}
		return yol
	}
	dizin := filepath.Join(klasor, "dizin-tmux")
	if err := os.Mkdir(dizin, 0o755); err != nil {
		t.Fatalf("dizin oluşturulamadı: %v", err)
	}

	ilk := dosyaYap("ilk", 0o755)
	ikinci := dosyaYap("ikinci", 0o755)
	pathdeki := dosyaYap("pathdeki", 0o755)
	calismaz := dosyaYap("calismaz", 0o644)
	yok := filepath.Join(klasor, "yok")

	bag := filepath.Join(klasor, "bag")
	if err := os.Symlink(ilk, bag); err != nil {
		t.Fatalf("simgesel bağ oluşturulamadı: %v", err)
	}

	lookPathVar := func(string) (string, error) { return pathdeki, nil }
	lookPathYok := func(string) (string, error) { return "", errors.New("yok") }

	tablo := []struct {
		ad       string
		adaylar  []string
		lookPath func(string) (string, error)
		beklenen string
		ok       bool
	}{
		{"ilk aday var", []string{ilk, ikinci}, lookPathVar, ilk, true},
		{"yalnız ikinci aday var", []string{yok, ikinci}, lookPathVar, ikinci, true},
		{"yalnız PATH var", []string{yok, yok}, lookPathVar, pathdeki, true},
		{"hiçbiri yok", []string{yok, yok}, lookPathYok, "", false},
		{"aday dizin", []string{dizin}, lookPathYok, "", false},
		{"aday çalıştırılamaz", []string{calismaz}, lookPathYok, "", false},
		{"simgesel bağ geçerli", []string{bag}, lookPathYok, bag, true},
	}

	for _, o := range tablo {
		t.Run(o.ad, func(t *testing.T) {
			t.Parallel()
			yol, ok := tmuxBul(o.adaylar, os.Stat, o.lookPath)
			if ok != o.ok || yol != o.beklenen {
				t.Errorf("tmuxBul = (%q, %v), beklenen (%q, %v)", yol, ok, o.beklenen, o.ok)
			}
		})
	}
}

func TestTmuxVarsayilanHomebrewAdaylari(t *testing.T) {
	if len(varsayilanTmuxAdaylari) < 2 ||
		varsayilanTmuxAdaylari[0] != "/opt/homebrew/bin/tmux" ||
		varsayilanTmuxAdaylari[1] != "/usr/local/bin/tmux" {
		t.Fatalf("varsayilanTmuxAdaylari beklenenden farklı: %v", varsayilanTmuxAdaylari)
	}

	// Makinede Homebrew konumunda tmux kuruluysa PATH boşken bile Yeni().TmuxVar() bulmalıdır.
	homebrewVar := calistirilabilirDosyaMi("/opt/homebrew/bin/tmux", os.Stat) ||
		calistirilabilirDosyaMi("/usr/local/bin/tmux", os.Stat)
	if homebrewVar {
		t.Setenv("PATH", t.TempDir())
		if !Yeni().TmuxVar() {
			t.Fatalf("PATH boşken Homebrew konumundaki tmux bulunamadı")
		}
	}
}

func TestTmuxVarOnbelleklenmez(t *testing.T) {
	t.Parallel()

	yol := filepath.Join(t.TempDir(), "dinamik-tmux")
	y := Yeni(TmuxYolu(yol))

	if y.TmuxVar() || y.TmuxYolu() != "" {
		t.Fatalf("dosya yokken TmuxVar true döndü")
	}

	if err := os.WriteFile(yol, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("dosya yazılamadı: %v", err)
	}
	if !y.TmuxVar() || y.TmuxYolu() != yol {
		t.Fatalf("dosya oluşturulduktan sonra TmuxVar false döndü")
	}

	if err := os.Remove(yol); err != nil {
		t.Fatalf("dosya silinemedi: %v", err)
	}
	if y.TmuxVar() {
		t.Fatalf("dosya silindikten sonra TmuxVar true döndü")
	}
}
