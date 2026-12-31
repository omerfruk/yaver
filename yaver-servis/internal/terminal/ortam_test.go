package terminal

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOrtamKurCekirdek(t *testing.T) {
	t.Parallel()

	harita := func(ortam []string) map[string]string {
		m := make(map[string]string, len(ortam))
		for _, s := range ortam {
			ad, v, _ := strings.Cut(s, "=")
			m[ad] = v
		}
		return m
	}

	t.Run("LANG boşsa varsayılan atanır ve gizli değişkenler sızmaz", func(t *testing.T) {
		t.Parallel()
		servis := []string{
			"TERM=dumb",
			"COLORTERM=no",
			"TMUX=/tmp/tmux-1/default,123,0",
			"TMUX_PANE=%1",
			"GIZLI_ANAHTAR=cokgizli",
			"LC_ALL=tr_TR.UTF-8",
			"LC_CTYPE=",
			"PATH=/usr/bin:/bin",
			"TMPDIR=/tmp/ozel",
		}
		sonuc := harita(ortamKurCekirdek(servis, "/bin/sh", kullaniciBilgisi{
			Ev:        "/tmp/ev",
			Kullanici: "deneme",
		}))

		if sonuc["TERM"] != "xterm-256color" {
			t.Errorf("TERM = %q, beklenen xterm-256color", sonuc["TERM"])
		}
		if sonuc["COLORTERM"] != "truecolor" {
			t.Errorf("COLORTERM = %q, beklenen truecolor", sonuc["COLORTERM"])
		}
		if sonuc["LANG"] != "en_US.UTF-8" {
			t.Errorf("LANG = %q, beklenen en_US.UTF-8", sonuc["LANG"])
		}
		if sonuc["LC_ALL"] != "tr_TR.UTF-8" {
			t.Errorf("LC_ALL = %q, beklenen tr_TR.UTF-8", sonuc["LC_ALL"])
		}
		if _, varMi := sonuc["LC_CTYPE"]; varMi {
			t.Errorf("boş LC_CTYPE aktarılmamalıydı")
		}
		if sonuc["HOME"] != "/tmp/ev" || sonuc["USER"] != "deneme" || sonuc["LOGNAME"] != "deneme" {
			t.Errorf("kullanıcı yedek alanları beklenenden farklı")
		}
		if sonuc["SHELL"] != "/bin/sh" {
			t.Errorf("SHELL = %q, beklenen /bin/sh", sonuc["SHELL"])
		}
		if sonuc["PATH"] != "/usr/bin:/bin:/opt/homebrew/bin:/usr/local/bin" {
			t.Errorf("PATH = %q", sonuc["PATH"])
		}
		if sonuc["TMPDIR"] != "/tmp/ozel" {
			t.Errorf("TMPDIR = %q", sonuc["TMPDIR"])
		}
		for _, yasak := range []string{"TMUX", "TMUX_PANE", "GIZLI_ANAHTAR"} {
			if _, varMi := sonuc[yasak]; varMi {
				t.Errorf("%s değişkeni ortama sızdı", yasak)
			}
		}
	})

	t.Run("LANG doluysa korunur, PATH yinelenmez", func(t *testing.T) {
		t.Parallel()
		servis := []string{
			"LANG=tr_TR.UTF-8",
			"HOME=/ozel/ev",
			"USER=ali",
			"LOGNAME=veli",
			"PATH=/opt/homebrew/bin:/usr/bin:/usr/local/bin",
		}
		sonuc := harita(ortamKurCekirdek(servis, "/bin/zsh", kullaniciBilgisi{Ev: "/yedek", Kullanici: "yedek"}))

		if sonuc["LANG"] != "tr_TR.UTF-8" {
			t.Errorf("LANG = %q, beklenen tr_TR.UTF-8", sonuc["LANG"])
		}
		if sonuc["PATH"] != "/opt/homebrew/bin:/usr/bin:/usr/local/bin" {
			t.Errorf("PATH yinelenmiş: %q", sonuc["PATH"])
		}
		if _, varMi := sonuc["TMPDIR"]; varMi {
			t.Errorf("olmayan TMPDIR eklenmemeliydi")
		}
	})

	t.Run("PATH boşsa varsayılan ve homebrew dizinleri kurulur", func(t *testing.T) {
		t.Parallel()
		sonuc := harita(ortamKurCekirdek(nil, "/bin/zsh", kullaniciBilgisi{}))
		beklenen := "/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin:/usr/local/bin"
		if sonuc["PATH"] != beklenen {
			t.Errorf("PATH = %q, beklenen %q", sonuc["PATH"], beklenen)
		}
	})
}

func TestOrtamTemizle(t *testing.T) {
	t.Parallel()

	girdi := []string{
		"HOME=/tmp",
		"TMUX=/tmp/soket,1,0",
		"TMUX_PANE=%0",
		"TERM=vt100",
		"COLORTERM=no",
	}
	cikti := ortamTemizle(girdi)
	var adlar []string
	beklenen := map[string]string{"TERM": "xterm-256color", "COLORTERM": "truecolor"}
	sayilar := map[string]int{}
	for _, s := range cikti {
		ad, deger, _ := strings.Cut(s, "=")
		adlar = append(adlar, ad)
		if ad == "TMUX" || ad == "TMUX_PANE" {
			t.Errorf("%s temizlenmedi", ad)
		}
		if b, varMi := beklenen[ad]; varMi {
			sayilar[ad]++
			if deger != b {
				t.Errorf("%s = %q, beklenen %q", ad, deger, b)
			}
		}
	}
	for ad := range beklenen {
		if sayilar[ad] != 1 {
			t.Errorf("%s tam 1 kez olmalı, gelen: %d (adlar: %v)", ad, sayilar[ad], adlar)
		}
	}
}

func TestKabukSec(t *testing.T) {
	t.Parallel()

	klasor := t.TempDir()
	dosya := func(ad string, kip os.FileMode) string {
		yol := filepath.Join(klasor, ad)
		if err := os.WriteFile(yol, []byte("#!/bin/sh\n"), kip); err != nil {
			t.Fatalf("dosya yazılamadı: %v", err)
		}
		return yol
	}
	gecerliKabuk := dosya("kabuk1", 0o755)
	idKabuk := dosya("kabuk2", 0o755)
	calismaz := dosya("calismaz", 0o644)

	tablo := []struct {
		ad         string
		secenek    string
		ortamKabuk string
		oturum     string
		beklenen   string
	}{
		{"seçenek öncelikli", "/ozel/kabuk", gecerliKabuk, idKabuk, "/ozel/kabuk"},
		{"ortam SHELL geçerli", "", gecerliKabuk, idKabuk, gecerliKabuk},
		{"ortam SHELL göreli ise sonraki aday", "", "bin/sh", idKabuk, idKabuk},
		{"ortam SHELL yoksa sonraki aday", "", filepath.Join(klasor, "yok"), idKabuk, idKabuk},
		{"ortam SHELL çalıştırılamazsa sonraki aday", "", calismaz, idKabuk, idKabuk},
		{"id -P geçersizse varsayılan /bin/zsh", "", "goreli", "goreli2", "/bin/zsh"},
		{"id -P boşsa varsayılan /bin/zsh", "", "", "", "/bin/zsh"},
	}

	for _, o := range tablo {
		t.Run(o.ad, func(t *testing.T) {
			t.Parallel()
			got := kabukSec(o.secenek, o.ortamKabuk, func() string { return o.oturum }, os.Stat)
			if got != o.beklenen {
				t.Errorf("kabukSec = %q, beklenen %q", got, o.beklenen)
			}
		})
	}

	if got := idPCiktisindanKabuk("kullanici:*:501:20::0:0:Ad Soyad:/ev:/bin/zsh\n"); got != "/bin/zsh" {
		t.Errorf("idPCiktisindanKabuk = %q, beklenen /bin/zsh", got)
	}
	if got := idPCiktisindanKabuk(""); got != "" {
		t.Errorf("boş çıktıda idPCiktisindanKabuk = %q", got)
	}
}

func TestServisOrtamiSizmazVeLangVarsayilani(t *testing.T) {
	ev := geciciEv(t)
	t.Setenv("HOME", ev)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("LANG", "")
	t.Setenv("YAVER_SIZMAMALI_RASTGELE", "gizli-deger")

	t.Run("tmuxsuz", func(t *testing.T) {
		y := Yeni(TmuxYolu("/yok/tmux"))
		b, err := y.Baglan(context.Background(), "ortam1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, nil)
		yaz(t, b, "printf 'SIZ=%s|LA=%s|TE=%s\\n' \"$YAVER_SIZMAMALI_RASTGELE\" \"$LANG\" \"$TERM\"\n")
		ok.bekle(t, "SIZ=|LA=en_US.UTF-8|TE=xterm-256color", 15*time.Second)
	})

	t.Run("tmuxlu", func(t *testing.T) {
		yal := yalitilmisSunucu(t)
		y := Yeni(
			TmuxYolu(yal.Yol),
			SoketAdi(yal.Soket),
			AyarDosyasi(yal.Ayar),
		)
		b, err := y.Baglan(context.Background(), "ortam2", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf 'SIZ=%s|LA=%s\\n' \"$YAVER_SIZMAMALI_RASTGELE\" \"$LANG\"\n")
		ok.bekle(t, "SIZ=|LA=en_US.UTF-8", 15*time.Second)
	})
}

func TestTmuxDegiskenleriAyiklanir(t *testing.T) {
	ev := geciciEv(t)
	t.Setenv("HOME", ev)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("TMUX", "/tmp/sahte-ic-ice,99999,0")
	t.Setenv("TMUX_PANE", "%42")

	t.Run("tmuxlu varsayılan kurucu", func(t *testing.T) {
		yal := yalitilmisSunucu(t)
		y := Yeni(TmuxYolu(yal.Yol), SoketAdi(yal.Soket), AyarDosyasi(yal.Ayar))
		b, err := y.Baglan(context.Background(), "icice1", 80, 24)
		if err != nil {
			t.Fatalf("TMUX doluyken Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf 'ICICE_%s\\n' TAMAM\n")
		ok.bekle(t, "ICICE_TAMAM", 15*time.Second)
	})

	t.Run("tmuxlu OrtamKurucu ile", func(t *testing.T) {
		yal := yalitilmisSunucu(t)
		y := Yeni(
			TmuxYolu(yal.Yol),
			SoketAdi(yal.Soket),
			AyarDosyasi(yal.Ayar),
			KabukYolu("/bin/sh"),
			OrtamKurucu(func() []string {
				return []string{
					"HOME=" + ev,
					"SHELL=/bin/sh",
					"PATH=/usr/bin:/bin",
					"LANG=en_US.UTF-8",
					"TMUX=/tmp/sahte-ic-ice,99999,0",
					"TMUX_PANE=%42",
				}
			}),
		)
		b, err := y.Baglan(context.Background(), "icice2", 80, 24)
		if err != nil {
			t.Fatalf("OrtamKurucu içinde TMUX varken Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf 'OZEL_%s\\n' TAMAM\n")
		ok.bekle(t, "OZEL_TAMAM", 15*time.Second)
	})

	t.Run("tmuxsuz kipte TMUX ve TMUX_PANE yok", func(t *testing.T) {
		y := Yeni(TmuxYolu("/yok/tmux"))
		b, err := y.Baglan(context.Background(), "temiz1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, nil)
		yaz(t, b, "printf 'TM=%s|TP=%s\\n' \"$TMUX\" \"$TMUX_PANE\"\n")
		ok.bekle(t, "TM=|TP=", 15*time.Second)
	})
}
