package servis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

func TestRedKaydiSinirli(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		for range 1000 {
			d.srv.RedKaydet(yetki.RedKimlik, "GET", "/")
		}
		d.srv.RedKaydet(yetki.RedHost, "GET", "/api/kimlik")
		metin := d.kayitMetni()
		if n := strings.Count(metin, "neden=kimlik"); n != pencereBasinaRed {
			t.Fatalf("neden başına %d satır bekleniyordu, alınan %d", pencereBasinaRed, n)
		}
		if !strings.Contains(metin, "olay=yetki-reddi neden=host yontem=GET yol=/api/kimlik") {
			t.Fatalf("başka nedenin satırı sınıra takılmamalıydı:\n%s", metin)
		}

		time.Sleep(redPenceresi)
		d.srv.RedKaydet(yetki.RedKimlik, "GET", "/")
		if metin := d.kayitMetni(); !strings.Contains(metin, "atlanan=997") {
			t.Fatalf("atlananların sayısı yeni pencerede yazılmalıydı:\n%s", metin)
		}
		for range 5 {
			d.srv.RedKaydet(yetki.RedKimlik, "GET", "/")
		}
		d.kapat()
		if metin := d.kayitMetni(); !strings.Contains(metin, "atlanan=3") {
			t.Fatalf("kapanışta kalan sayı da yazılmalıydı:\n%s", metin)
		}
	})
}

func TestKlasorSec(t *testing.T) {
	ev := t.TempDir()
	t.Setenv("HOME", ev)

	olagan, err := KlasorSec(false, "")
	if err != nil {
		t.Fatal(err)
	}
	if olagan.Veri != filepath.Join(ev, "Library/Application Support/Yaver") || olagan.Kayit != filepath.Join(ev, "Library/Logs/Yaver") {
		t.Fatalf("beklenmeyen klasörler: %+v", olagan)
	}
	gelistirme, err := KlasorSec(true, "")
	if err != nil {
		t.Fatal(err)
	}
	if gelistirme.Veri != filepath.Join(ev, "Library/Application Support/Yaver-gelistirme") || gelistirme.Kayit != filepath.Join(ev, "Library/Logs/Yaver/gelistirme") {
		t.Fatalf("geliştirme kipi ayrı klasör kullanmalı: %+v", gelistirme)
	}

	verilen := filepath.Join(ev, "deneme")
	for _, kip := range []bool{false, true} {
		k, err := KlasorSec(kip, verilen)
		if err != nil || k.Veri != verilen || k.Kayit != filepath.Join(verilen, "kayit") {
			t.Fatalf("--veri iki klasörü de belirlemeli: %+v %v", k, err)
		}
	}
}

func TestVeriHazirlaIzinleri(t *testing.T) {
	ev := t.TempDir()
	t.Setenv("HOME", ev)
	izin := func(yol string) os.FileMode {
		bilgi, err := os.Stat(yol)
		if err != nil {
			t.Fatal(err)
		}
		return bilgi.Mode().Perm()
	}

	bizim, err := KlasorSec(false, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bizim.Veri, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := bizim.VeriHazirla(); err != nil {
		t.Fatal(err)
	}
	if i := izin(bizim.Veri); i != 0o700 {
		t.Fatalf("kendi klasörümüz daraltılmalıydı: %o", i)
	}

	paylasilan := filepath.Join(ev, "paylasilan")
	if err := os.Mkdir(paylasilan, 0o755); err != nil {
		t.Fatal(err)
	}
	verilen, err := KlasorSec(true, paylasilan)
	if err != nil {
		t.Fatal(err)
	}
	if err := verilen.VeriHazirla(); err != nil {
		t.Fatal(err)
	}
	if i := izin(paylasilan); i != 0o755 {
		t.Fatalf("verilen klasörün iznine dokunulmamalıydı: %o", i)
	}
}
