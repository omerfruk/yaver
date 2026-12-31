package denetim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

func dinle(t *testing.T, adres string) net.Listener {
	t.Helper()
	d, err := net.Listen("tcp", adres)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func kapisi(d net.Listener) int { return d.Addr().(*net.TCPAddr).Port }

func TestVarsayilanKapiYoklamasi(t *testing.T) {
	kapiAcik := Varsayilan(nil).KapiAcik
	dinleyici := dinle(t, "127.0.0.1:0")

	if acik, err := kapiAcik(t.Context(), kapisi(dinleyici)); err != nil || !acik {
		t.Fatalf("dinlenen kapı açık görünmeliydi: %v %v", acik, err)
	}

	baglanti, err := dinleyici.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer baglanti.Close()
	_ = baglanti.SetReadDeadline(time.Now().Add(5 * time.Second))
	if veri, err := io.ReadAll(baglanti); err != nil || len(veri) != 0 {
		t.Fatalf("yoklama bir şey göndermeden kapatmalıydı: %q %v", veri, err)
	}

	_ = dinleyici.Close()
	if acik, err := kapiAcik(t.Context(), kapisi(dinleyici)); err != nil || acik {
		t.Fatalf("dinlenmeyen kapı kapalı görünmeliydi: %v %v", acik, err)
	}
}

func TestKapiYoklamasiYalnizca127001eBaglanir(t *testing.T) {
	var adresler []string
	hata := errors.New("bağlanma")
	acik, err := kapiyaBak(t.Context(), 5900, func(_ context.Context, ag, adres string) (net.Conn, error) {
		adresler = append(adresler, ag+" "+adres)
		return nil, hata
	})
	if !slices.Equal(adresler, []string{"tcp 127.0.0.1:5900"}) {
		t.Errorf("yalnızca bu Mac'e bağlanmalıydı: %v", adresler)
	}
	// Reddedilme dışındaki hata "kapalı" demek değildir.
	if acik || !errors.Is(err, hata) {
		t.Errorf("anlaşılmayan hata bildirilmeliydi: %v %v", acik, err)
	}
}

func TestKapiYoklamasiUzunBeklemez(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		basla := time.Now()
		acik, err := kapiyaBak(t.Context(), 5900, func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		if gecen := time.Since(basla); gecen != 300*time.Millisecond {
			t.Errorf("yoklama 300 ms'de bırakılmalıydı: %v", gecen)
		}
		if acik || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("süre dolması bildirilmeliydi: %v %v", acik, err)
		}
	})
}

func dosyaYaz(t *testing.T, izin os.FileMode) string {
	t.Helper()
	yol := filepath.Join(t.TempDir(), "tmux")
	if err := os.WriteFile(yol, []byte("#!/bin/sh\n"), izin); err != nil {
		t.Fatal(err)
	}
	return yol
}

func TestTmuxAramasi(t *testing.T) {
	calisir, calismaz := dosyaYaz(t, 0o755), dosyaYaz(t, 0o644)
	klasor := filepath.Join(t.TempDir(), "tmux")
	if err := os.Mkdir(klasor, 0o755); err != nil {
		t.Fatal(err)
	}
	// Homebrew'un tmux'u Cellar'a giden bir bağdır.
	bag := filepath.Join(t.TempDir(), "tmux")
	if err := os.Symlink(calisir, bag); err != nil {
		t.Fatal(err)
	}
	yok := filepath.Join(t.TempDir(), "tmux")

	for _, s := range []struct {
		ad       string
		adaylar  []string
		path     string
		beklenen bool
	}{
		{"hiçbir yerde yok", []string{yok}, filepath.Dir(yok), false},
		{"ikinci adayda", []string{yok, calisir}, "", true},
		{"bağ üzerinden", []string{bag}, "", true},
		{"yalnızca PATH'te", []string{yok}, filepath.Dir(calisir), true},
		{"çalıştırılamayan dosya", []string{calismaz}, filepath.Dir(calismaz), false},
		{"aynı adlı klasör", []string{klasor}, filepath.Dir(klasor), false},
	} {
		t.Run(s.ad, func(t *testing.T) {
			t.Setenv("PATH", s.path)
			if var_ := tmuxVar(s.adaylar); var_ != s.beklenen {
				t.Errorf("%v olmalıydı: %v", s.beklenen, var_)
			}
		})
	}
}

// Yaver.app'in PATH'inde Homebrew olmadığı için iki yer de listede kalmalı.
func TestTmuxHomebrewYerleri(t *testing.T) {
	if !slices.Equal(tmuxAdaylari, []string{"/opt/homebrew/bin/tmux", "/usr/local/bin/tmux"}) {
		t.Errorf("Homebrew'un iki yerine de bakılmalı: %v", tmuxAdaylari)
	}
}

func TestVarsayilanTailscaleVeTmuxuBaglar(t *testing.T) {
	calisir := dosyaYaz(t, 0o755)
	eski := tmuxAdaylari
	t.Cleanup(func() { tmuxAdaylari = eski })
	tmuxAdaylari = []string{calisir}
	t.Setenv("PATH", "")

	b := Varsayilan(durumla(tailnet.Durum{Hal: tailnet.HalKapali}, nil).Tailscale)
	if d, err := b.Tailscale.Durum(t.Context()); err != nil || d.Hal != tailnet.HalKapali {
		t.Errorf("verilen Tailscale kullanılmalıydı: %v %v", d.Hal, err)
	}
	if !b.TmuxVar() {
		t.Error("adaydaki tmux bulunmalıydı")
	}
	tmuxAdaylari = nil
	if b.TmuxVar() {
		t.Error("tmux yokken var denmemeli")
	}
}

func TestIPv6DinleyicisiAcikSayilmaz(t *testing.T) {
	dorduncu := dinle(t, "127.0.0.1:0")
	altinci, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", kapisi(dorduncu)))
	if err != nil {
		t.Skipf("::1 dinlenemiyor: %v", err)
	}
	defer altinci.Close()
	_ = dorduncu.Close()
	if acik, err := Varsayilan(nil).KapiAcik(t.Context(), kapisi(altinci)); err != nil || acik {
		t.Errorf("127.0.0.1'i dinlemeyen süreç açık sayılmamalı: %v %v", acik, err)
	}
}
