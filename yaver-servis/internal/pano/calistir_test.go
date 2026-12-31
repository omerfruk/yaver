package pano

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestOkuTasmadaSurecGrubuOldurulur(t *testing.T) {
	t.Parallel()
	dizin := t.TempDir()
	pidDosyasi := filepath.Join(dizin, "pidler.txt")
	parcaDosyasi := filepath.Join(dizin, "parca.bin")
	if err := os.WriteFile(parcaDosyasi, []byte(strings.Repeat("a", 64*1024)), 0o600); err != nil {
		t.Fatalf("parça dosyası yazılamadı: %v", err)
	}

	kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
	// SIGPIPE yok sayılır ve bir torun süreç başlatılır; taşınca çalıştırıcı
	// SIGPIPE beklemeden bütün süreç grubunu öldürmelidir.
	yapistir := sahteBetikYaz(t, dizin, "yapistir-sonsuz", fmt.Sprintf(`
trap '' PIPE
/bin/sleep 60 &
torun=$!
printf '%%s\n%%s\n' "$$" "$torun" > %s
while :; do
  /bin/cat %s
done
`, shTekTirnak(pidDosyasi), shTekTirnak(parcaDosyasi)))

	surecleriTopla(t, pidDosyasi)

	p := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(10*time.Second))

	baslangic := time.Now()
	okunan, err := p.Oku(context.Background())
	gecen := time.Since(baslangic)

	if !errors.Is(err, ErrCokBuyuk) {
		t.Fatalf("ErrCokBuyuk bekleniyordu, gelen: %v", err)
	}
	if okunan != "" {
		t.Fatalf("taşmada boş dizgi dönmeliydi, gelen uzunluk: %d", len(okunan))
	}
	if gecen > 2*time.Second {
		t.Fatalf("taşma uzun zaman aşımını beklemeden hızla dönmeliydi, geçen süre: %v", gecen)
	}

	pidler := pidleriOku(t, pidDosyasi, 2, time.Second)
	for _, pid := range pidler {
		surecOlmesiniBekle(t, pid, time.Second)
	}
}

func TestZamanAsimiVeTorunOldurme(t *testing.T) {
	t.Parallel()
	t.Run("oku_zaman_asimi", func(t *testing.T) {
		t.Parallel()
		dizin := t.TempDir()
		pidDosyasi := filepath.Join(dizin, "pidler.txt")
		hazirDosyasi := filepath.Join(dizin, "asili.kal")

		kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
		yapistir := sahteBetikYaz(t, dizin, "yapistir-asili", fmt.Sprintf(`
if [ ! -f %s ]; then
  printf 'hazir'
  exit 0
fi
/bin/sleep 60 &
torun=$!
printf '%%s\n%%s\n' "$$" "$torun" > %s
wait
`, shTekTirnak(hazirDosyasi), shTekTirnak(pidDosyasi)))

		surecleriTopla(t, pidDosyasi)

		// Yeni yazılan betiğin ilk çalıştırma gecikmesini zaman aşımı ölçümünden ayır.
		pIsin := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(3*time.Second))
		if _, err := pIsin.Oku(context.Background()); err != nil {
			t.Fatalf("ısınma çağrısı başarısız: %v", err)
		}
		if err := os.WriteFile(hazirDosyasi, []byte("1"), 0o600); err != nil {
			t.Fatalf("işaret dosyası yazılamadı: %v", err)
		}

		p := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(500*time.Millisecond))

		baslangic := time.Now()
		_, err := p.Oku(context.Background())
		gecen := time.Since(baslangic)

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("context.DeadlineExceeded bekleniyordu, gelen: %v", err)
		}
		if gecen > 2*time.Second {
			t.Fatalf("zaman aşımı çok geç döndü: %v", gecen)
		}

		pidler := pidleriOku(t, pidDosyasi, 2, time.Second)
		for _, pid := range pidler {
			surecOlmesiniBekle(t, pid, time.Second)
		}
	})

	t.Run("yaz_zaman_asimi", func(t *testing.T) {
		t.Parallel()
		dizin := t.TempDir()
		pidDosyasi := filepath.Join(dizin, "pidler.txt")
		hazirDosyasi := filepath.Join(dizin, "asili.kal")

		kopyala := sahteBetikYaz(t, dizin, "kopyala-asili", fmt.Sprintf(`
if [ ! -f %s ]; then
  /bin/cat > /dev/null
  exit 0
fi
/bin/sleep 60 &
torun=$!
printf '%%s\n%%s\n' "$$" "$torun" > %s
wait
`, shTekTirnak(hazirDosyasi), shTekTirnak(pidDosyasi)))
		yapistir := sahteBetikYaz(t, dizin, "yapistir", "exit 0")

		surecleriTopla(t, pidDosyasi)

		pIsin := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(3*time.Second))
		if err := pIsin.Yaz(context.Background(), "hazir"); err != nil {
			t.Fatalf("ısınma çağrısı başarısız: %v", err)
		}
		if err := os.WriteFile(hazirDosyasi, []byte("1"), 0o600); err != nil {
			t.Fatalf("işaret dosyası yazılamadı: %v", err)
		}

		p := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(500*time.Millisecond))

		err := p.Yaz(context.Background(), "merhaba")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("context.DeadlineExceeded bekleniyordu, gelen: %v", err)
		}

		pidler := pidleriOku(t, pidDosyasi, 2, time.Second)
		for _, pid := range pidler {
			surecOlmesiniBekle(t, pid, time.Second)
		}
	})
}

func TestCagiranIptaliVeTorunOldurme(t *testing.T) {
	t.Parallel()
	dizin := t.TempDir()
	pidDosyasi := filepath.Join(dizin, "pidler.txt")

	kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
	yapistir := sahteBetikYaz(t, dizin, "yapistir-asili", fmt.Sprintf(`
/bin/sleep 60 &
torun=$!
printf '%%s\n%%s\n' "$$" "$torun" > %s
wait
`, shTekTirnak(pidDosyasi)))

	surecleriTopla(t, pidDosyasi)

	p := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(10*time.Second))
	ctx, iptal := context.WithCancel(context.Background())

	sonuc := make(chan error, 1)
	go func() {
		_, err := p.Oku(ctx)
		sonuc <- err
	}()

	pidler := pidleriOku(t, pidDosyasi, 2, 2*time.Second)

	iptalAni := time.Now()
	iptal()

	select {
	case err := <-sonuc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("context.Canceled bekleniyordu, gelen: %v", err)
		}
		if time.Since(iptalAni) > 2*time.Second {
			t.Fatalf("iptal sonrası dönüş çok gecikti: %v", time.Since(iptalAni))
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("iptal sonrası Oku dönmedi")
	}

	for _, pid := range pidler {
		surecOlmesiniBekle(t, pid, time.Second)
	}
}

func TestWaitDelayBoruAcikKalanTorun(t *testing.T) {
	t.Parallel()
	dizin := t.TempDir()
	pidDosyasi := filepath.Join(dizin, "torun.pid")

	kopyala := sahteBetikYaz(t, dizin, "kopyala", "exit 0")
	// Ana betik hemen 0 ile çıkar ama arka plandaki torun standart çıktı borusunu
	// açık tutar; WaitDelay olmazsa çağrı ZamanAsimi'na dek asılı kalır.
	yapistir := sahteBetikYaz(t, dizin, "yapistir-boru-acik", fmt.Sprintf(`
/bin/sleep 60 &
printf '%%s\n' "$!" > %s
exit 0
`, shTekTirnak(pidDosyasi)))

	surecleriTopla(t, pidDosyasi)

	p := sahteIkiliPano(t, kopyala, yapistir, ZamanAsimi(3*time.Second))

	baslangic := time.Now()
	_, err := p.Oku(context.Background())
	gecen := time.Since(baslangic)

	if err == nil {
		t.Fatalf("boru açık kaldığında WaitDelay hatası bekleniyordu")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("WaitDelay devreye girmeliydi, ZamanAsimi tetiklendi: %v", err)
	}
	if gecen > 1500*time.Millisecond {
		t.Fatalf("WaitDelay ile hızlı dönmeliydi, geçen süre: %v", gecen)
	}
}

func TestOncedenIptalEdilmisBaglamlaAracCalismaz(t *testing.T) {
	t.Parallel()
	araclar := yeniSahtePanoAraclari(t)
	p := sahteIkiliPano(t, araclar.kopyalaYolu, araclar.yapistirYolu)

	ctx, iptal := context.WithCancel(context.Background())
	iptal()

	if err := p.Yaz(ctx, "merhaba"); !errors.Is(err, context.Canceled) {
		t.Fatalf("önceden iptal Yaz için Canceled bekleniyordu, gelen: %v", err)
	}
	if _, err := p.Oku(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("önceden iptal Oku için Canceled bekleniyordu, gelen: %v", err)
	}
	if dosyaVarMi(araclar.kopyalaCalisti) || dosyaVarMi(araclar.yapistirCalisti) {
		t.Fatalf("önceden iptal edilmiş bağlamla araç çalışmamalıydı")
	}

	// Kilit boşken select iptali de kilidi de hazır görür ve rastgele seçer; tek
	// deneme kusuru kaçırabilir. Çalıştırıcı bağlama bakmadığı için çağrı sayılır.
	var cagriSayisi atomic.Int32
	pSahte := sahteCalistiriciPano(t, func(context.Context, Komut) error {
		cagriSayisi.Add(1)
		return nil
	})
	for range 50 {
		if err := pSahte.Yaz(ctx, "merhaba"); !errors.Is(err, context.Canceled) {
			t.Fatalf("Yaz için Canceled bekleniyordu, gelen: %v", err)
		}
		if _, err := pSahte.Oku(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Oku için Canceled bekleniyordu, gelen: %v", err)
		}
	}
	if n := cagriSayisi.Load(); n != 0 {
		t.Fatalf("çalıştırıcı hiç çağrılmamalıydı, sayı: %d", n)
	}
}

func TestAracYokVeCalistirmaIzniYok(t *testing.T) {
	t.Parallel()
	dizin := t.TempDir()
	olmayan := filepath.Join(dizin, "olmayan-arac")
	izinsiz := filepath.Join(dizin, "izinsiz-arac")
	if err := os.WriteFile(izinsiz, []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		t.Fatalf("izinsiz dosya yazılamadı: %v", err)
	}

	p := sahteIkiliPano(t, olmayan, izinsiz)
	if err := p.Yaz(context.Background(), "merhaba"); !errors.Is(err, ErrAracYok) {
		t.Fatalf("olmayan yol için ErrAracYok bekleniyordu, gelen: %v", err)
	}
	if _, err := p.Oku(context.Background()); !errors.Is(err, ErrAracYok) {
		t.Fatalf("çalıştırma izni olmayan dosya için ErrAracYok bekleniyordu, gelen: %v", err)
	}

	pTers := sahteIkiliPano(t, izinsiz, olmayan)
	if err := pTers.Yaz(context.Background(), "merhaba"); !errors.Is(err, ErrAracYok) {
		t.Fatalf("izinsiz Yaz için ErrAracYok bekleniyordu, gelen: %v", err)
	}
	if _, err := pTers.Oku(context.Background()); !errors.Is(err, ErrAracYok) {
		t.Fatalf("olmayan Oku için ErrAracYok bekleniyordu, gelen: %v", err)
	}

	// PATH'te bulunmayan yalın ad exec.ErrNotFound üretir ve ErrAracYok'a çevrilir.
	pBulunamayan := sahteIkiliPano(t, "yaver-olmayan-arac-deneme-1", "yaver-olmayan-arac-deneme-2")
	if err := pBulunamayan.Yaz(context.Background(), "merhaba"); !errors.Is(err, ErrAracYok) {
		t.Fatalf("exec.ErrNotFound için ErrAracYok bekleniyordu, gelen: %v", err)
	}
}

func TestCikisKodu(t *testing.T) {
	t.Parallel()
	dizin := t.TempDir()
	kopyala := sahteBetikYaz(t, dizin, "kopyala-hata", "exit 7")
	yapistir := sahteBetikYaz(t, dizin, "yapistir-hata", "exit 7")
	p := sahteIkiliPano(t, kopyala, yapistir)

	if err := p.Yaz(context.Background(), "merhaba"); err == nil || !strings.Contains(err.Error(), "7") {
		t.Fatalf("Yaz çıkış kodu 7'yi bildirmeliydi, gelen: %v", err)
	}
	if _, err := p.Oku(context.Background()); err == nil || !strings.Contains(err.Error(), "7") {
		t.Fatalf("Oku çıkış kodu 7'yi bildirmeliydi, gelen: %v", err)
	}
}
