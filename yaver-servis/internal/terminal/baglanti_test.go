package terminal

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestKopuncaOturumKalirVeYenidenBaglanilir(t *testing.T) {
	t.Parallel()

	yal, y, ev := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	b1, err := y.Baglan(ctx, "kalici", 80, 24)
	if err != nil {
		t.Fatalf("ilk Baglan başarısız: %v", err)
	}
	ok1 := yeniOkuyucu(b1, yal)

	pidDosya := filepath.Join(ev, "arka.pid")
	yaz(t, b1, "printf 'EKRAN_KALICI_%s\\n' 42\n")
	yaz(t, b1, "sleep 60 & echo $! > \"$HOME/arka.pid\"\n")
	ok1.bekle(t, "EKRAN_KALICI_42", 15*time.Second)

	arkaPid := pidDosyasiniBekle(t, pidDosya, 15*time.Second)
	t.Cleanup(func() {
		_ = syscall.Kill(arkaPid, syscall.SIGKILL)
	})
	if !surecYasiyorMu(arkaPid) {
		t.Fatalf("arka plan süreci başlamadı")
	}

	if err := b1.Close(); err != nil {
		t.Fatalf("Close başarısız: %v", err)
	}

	// Oturum listede kalmalı, Bagli=0 olmalı ve içerideki süreç yaşamalı.
	bekleKosul(t, 15*time.Second, "Bagli==0 olması", func() bool {
		liste, err := y.Listele(ctx)
		if err != nil || len(liste) != 1 {
			return false
		}
		return liste[0].Ad == "kalici" && liste[0].Bagli == 0
	})
	if !surecYasiyorMu(arkaPid) {
		t.Fatalf("Close sonrası oturum içindeki süreç öldü")
	}

	// Yeniden bağlanınca önceki ekran içeriği geri gelmeli.
	b2, err := y.Baglan(ctx, "kalici", 80, 24)
	if err != nil {
		t.Fatalf("ikinci Baglan başarısız: %v", err)
	}
	defer func() { _ = b2.Close() }()
	ok2 := yeniOkuyucu(b2, yal)
	ok2.bekle(t, "EKRAN_KALICI_42", 15*time.Second)
}

func TestTmuxsuzCalisma(t *testing.T) {
	t.Parallel()

	ev := geciciEv(t)
	y := Yeni(
		TmuxYolu("/yok/tmux"),
		KabukYolu("/bin/sh"),
		OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
	)

	b, err := y.Baglan(context.Background(), "duz", 80, 24)
	if err != nil {
		t.Fatalf("Baglan başarısız: %v", err)
	}
	ok := yeniOkuyucu(b, nil)

	pidDosya := filepath.Join(ev, "kabuk.pid")
	yaz(t, b, "echo $$ > \"$HOME/kabuk.pid\"; printf 'DIZIN=%s|PROF=%s|MER%s\\n' \"$(pwd -P)\" \"$YAVER_PROFIL\" HABA\n")
	ok.bekle(t, "MERHABA", 15*time.Second)

	gercekEv, err := filepath.EvalSymlinks(ev)
	if err != nil {
		t.Fatalf("EvalSymlinks başarısız: %v", err)
	}
	ok.bekle(t, "DIZIN="+gercekEv+"|PROF=okundu|", 15*time.Second)

	kabukPid := pidDosyasiniBekle(t, pidDosya, 15*time.Second)
	if !surecYasiyorMu(kabukPid) {
		t.Fatalf("kabuk süreci yaşamıyor")
	}

	if err := b.Close(); err != nil {
		t.Fatalf("Close başarısız: %v", err)
	}
	surecOlmesiniBekle(t, kabukPid, 15*time.Second)
}

func TestUTF8(t *testing.T) {
	t.Parallel()

	const ornek = "ğüşıöçİ 🚀"

	t.Run("tmuxsuz", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))
		b, err := y.Baglan(context.Background(), "utf1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, nil)
		// -echo ile geri dönen baytların yankı değil cat çıktısı olduğunu güvenceye alırız.
		yaz(t, b, "stty -echo; printf 'CAT_%s\\n' HAZIR; cat\n")
		ok.bekle(t, "CAT_HAZIR", 15*time.Second)
		yaz(t, b, ornek+"\n")
		ok.bekle(t, ornek, 15*time.Second)
	})

	t.Run("tmuxlu UTF-8", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)
		b, err := y.Baglan(context.Background(), "utf2", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "stty -echo; printf 'CAT_%s\\n' HAZIR; cat\n")
		ok.bekle(t, "CAT_HAZIR", 15*time.Second)
		yaz(t, b, ornek+"\n")
		ok.bekle(t, ornek, 15*time.Second)
	})

	t.Run("tmuxlu LANG=C iken -u sayesinde bozulmaz", func(t *testing.T) {
		t.Parallel()
		yal := yalitilmisSunucu(t)
		ev := geciciEv(t)
		y := Yeni(
			TmuxYolu(yal.Yol),
			SoketAdi(yal.Soket),
			AyarDosyasi(yal.Ayar),
			KabukYolu("/bin/sh"),
			OrtamKurucu(kucukOrtam(ev, "C")),
		)
		b, err := y.Baglan(context.Background(), "utf3", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "stty -echo; printf 'CAT_%s\\n' HAZIR; cat\n")
		ok.bekle(t, "CAT_HAZIR", 15*time.Second)
		yaz(t, b, ornek+"\n")
		ok.bekle(t, ornek, 15*time.Second)
	})
}

func TestRenkVeTerm(t *testing.T) {
	t.Parallel()

	t.Run("tmuxlu 256 renk", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)
		b, err := y.Baglan(context.Background(), "renk1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf '\\033[38;5;208mTUR%s\\033[0m\\n' UNCU\n")
		ok.bekle(t, "TURUNCU", 15*time.Second)
		if !strings.Contains(ok.metin(), "38;5;208") {
			t.Errorf("akışta 38;5;208 renk dizisi yok (son 200 bayt: %q)", sonBaytlar(ok.metin(), 200))
		}
	})

	// COLORTERM olmadan tmux bu rengi en yakın 256 renge çevirir.
	t.Run("tmuxlu 24 bit renk", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)
		b, err := y.Baglan(context.Background(), "renk3", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf '\\033[38;2;12;34;56mCT=%s|DE%s\\033[0m\\n' \"$COLORTERM\" NIZ\n")
		ok.bekle(t, "CT=truecolor|DENIZ", 15*time.Second)
		if !strings.Contains(ok.metin(), "38;2;12;34;56") {
			t.Errorf("akışta 24 bit renk dizisi yok (son 200 bayt: %q)", sonBaytlar(ok.metin(), 200))
		}
	})

	t.Run("tmuxsuz 256 renk ve TERM", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))
		b, err := y.Baglan(context.Background(), "renk2", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()

		ok := yeniOkuyucu(b, nil)
		yaz(t, b, "printf 'TE=%s|\\033[38;5;208mTUR%s\\033[0m\\n' \"$TERM\" UNCU\n")
		ok.bekle(t, "TE=xterm-256color|", 15*time.Second)
		ok.bekle(t, "TURUNCU", 15*time.Second)
		if !strings.Contains(ok.metin(), "38;5;208") {
			t.Errorf("akışta 38;5;208 renk dizisi yok (son 200 bayt: %q)", sonBaytlar(ok.metin(), 200))
		}
	})
}

func TestBoyutlama(t *testing.T) {
	t.Parallel()

	t.Run("tmuxsuz", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))
		b, err := y.Baglan(context.Background(), "boyut1", 92, 31)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		ok := yeniOkuyucu(b, nil)

		// .profile istemi YAVER> olarak ayarlar; kabuğun hazır olmasını bekleriz.
		ok.bekle(t, "YAVER>", 15*time.Second)

		yaz(t, b, "printf 'ILK=%s\\n' \"$(stty size)\"\n")
		ok.bekle(t, "ILK=31 92", 15*time.Second)
		bekleKosul(t, 15*time.Second, "ikinci komut istemi", func() bool {
			return strings.Count(ok.metin(), "YAVER>") >= 2
		})

		if err := b.Boyutla(110, 40); err != nil {
			t.Fatalf("Boyutla başarısız: %v", err)
		}
		yaz(t, b, "printf 'SON=%s\\n' \"$(stty size)\"\n")
		ok.bekle(t, "SON=40 110", 15*time.Second)

		_ = b.Close()
		if err := b.Boyutla(80, 24); !errors.Is(err, os.ErrClosed) {
			t.Errorf("kapanmış bağlantıda Boyutla = %v, beklenen os.ErrClosed", err)
		}
	})

	t.Run("tmuxlu", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)
		// Sunucuyu yönetici ortamıyla başlatıp durum çubuğunu oturum açılmadan
		// önce kapatırız; böylece bölme ilk andan itibaren tam 92x31 olur.
		if err := y.Olustur(context.Background(), "hazirlik"); err != nil {
			t.Fatalf("hazirlik Olustur başarısız: %v", err)
		}
		yal.calistir(t, "set-option", "-g", "status", "off")

		b, err := y.Baglan(context.Background(), "boyut2", 92, 31)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()
		ok := yeniOkuyucu(b, yal)

		ok.bekle(t, "YAVER>", 15*time.Second)
		yaz(t, b, "printf 'ILK=%s\\n' \"$(stty size)\"\n")
		ok.bekle(t, "ILK=31 92", 15*time.Second)
		bekleKosul(t, 15*time.Second, "ikinci komut istemi", func() bool {
			return strings.Count(ok.metin(), "YAVER>") >= 2
		})

		if err := b.Boyutla(110, 40); err != nil {
			t.Fatalf("Boyutla başarısız: %v", err)
		}
		bekleKosul(t, 15*time.Second, "yeni bölme boyutunun 110x40 olması", func() bool {
			return yal.calistir(t, "display-message", "-p", "-t", "=boyut2:", "#{pane_width}x#{pane_height}") == "110x40"
		})
		yaz(t, b, "printf 'SON=%s\\n' \"$(stty size)\"\n")
		ok.bekle(t, "SON=40 110", 15*time.Second)
	})
}

func TestIkiBaglantiFarkliBoyut(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	b1, err := y.Baglan(ctx, "paylas", 80, 24)
	if err != nil {
		t.Fatalf("b1 Baglan başarısız: %v", err)
	}
	defer func() { _ = b1.Close() }()
	ok1 := yeniOkuyucu(b1, yal)

	yal.calistir(t, "set-option", "-g", "status", "off")
	yaz(t, b1, "printf 'B1_%s\\n' OK\n")
	ok1.bekle(t, "B1_OK", 15*time.Second)

	b2, err := y.Baglan(ctx, "paylas", 115, 34)
	if err != nil {
		t.Fatalf("b2 Baglan başarısız: %v", err)
	}
	defer func() { _ = b2.Close() }()
	ok2 := yeniOkuyucu(b2, yal)

	// İkinci istemciden tuş basınca pencere boyutu b2'ninkine geçmelidir.
	yaz(t, b2, "printf 'B2_%s\\n' OK\n")
	ok2.bekle(t, "B2_OK", 15*time.Second)
	bekleKosul(t, 15*time.Second, "pencerenin b2 boyutuna (115x34) geçmesi", func() bool {
		return yal.calistir(t, "display-message", "-p", "-t", "=paylas:", "#{window_width}x#{window_height}") == "115x34"
	})

	// İlk istemciden tuş basınca pencere boyutu b1'inkine dönmelidir.
	yaz(t, b1, "printf 'B1_%s\\n' TEKRAR\n")
	ok1.bekle(t, "B1_TEKRAR", 15*time.Second)
	bekleKosul(t, 15*time.Second, "pencerenin b1 boyutuna (80x24) dönmesi", func() bool {
		return yal.calistir(t, "display-message", "-p", "-t", "=paylas:", "#{window_width}x#{window_height}") == "80x24"
	})
}

func TestCikisBitirVeBaglamIptali(t *testing.T) {
	t.Parallel()

	t.Run("tmuxsuz exit ve ctx iptali", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))

		ctx, iptal := context.WithCancel(context.Background())
		b, err := y.Baglan(ctx, "cik1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()
		ok := yeniOkuyucu(b, nil)

		// Kuruluş sonrası ctx iptali bağlantıyı kapatmamalı.
		iptal()
		yaz(t, b, "printf 'CAN%s\\n' LI\n")
		ok.bekle(t, "CANLI", 15*time.Second)
		select {
		case <-b.Bitti():
			t.Fatalf("ctx iptali kurulu bağlantıyı kapattı")
		default:
		}

		yaz(t, b, "exit\n")
		select {
		case <-b.Bitti():
		case <-time.After(15 * time.Second):
			t.Fatalf("exit sonrası Bitti kapanmadı")
		}
		if err := ok.bitmesiniBekle(t, 15*time.Second); !errors.Is(err, io.EOF) {
			t.Errorf("exit sonrası Read = %v, beklenen io.EOF", err)
		}
	})

	t.Run("tmuxlu exit ve ctx iptali", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)

		ctx, iptal := context.WithCancel(context.Background())
		b, err := y.Baglan(ctx, "cik2", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()
		ok := yeniOkuyucu(b, yal)

		iptal()
		yaz(t, b, "printf 'CAN%s\\n' LI\n")
		ok.bekle(t, "CANLI", 15*time.Second)
		select {
		case <-b.Bitti():
			t.Fatalf("ctx iptali kurulu tmux bağlantısını kapattı")
		default:
		}

		yaz(t, b, "exit\n")
		select {
		case <-b.Bitti():
		case <-time.After(15 * time.Second):
			t.Fatalf("tmux içinde exit sonrası Bitti kapanmadı")
		}
		if err := ok.bitmesiniBekle(t, 15*time.Second); !errors.Is(err, io.EOF) {
			t.Errorf("tmux içinde exit sonrası Read = %v, beklenen io.EOF", err)
		}
	})

	t.Run("Bitir bağlı istemcinin Bitti kanalını kapatır", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t)
		ctx := context.Background()

		b, err := y.Baglan(ctx, "bitirilecek", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		defer func() { _ = b.Close() }()
		ok := yeniOkuyucu(b, yal)
		yaz(t, b, "printf 'AC%s\\n' IK\n")
		ok.bekle(t, "ACIK", 15*time.Second)

		if err := y.Bitir(ctx, "bitirilecek"); err != nil {
			t.Fatalf("Bitir başarısız: %v", err)
		}
		select {
		case <-b.Bitti():
		case <-time.After(15 * time.Second):
			t.Fatalf("Bitir sonrası bağlı istemcinin Bitti kanalı kapanmadı")
		}
		_ = ok.bitmesiniBekle(t, 15*time.Second)
	})
}

func TestCloseEszamanlilikVeBlokluIO(t *testing.T) {
	t.Parallel()

	t.Run("Close 10 eşzamanlı çağrı ve toplanmış pid", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(TmuxYolu("/yok/tmux"), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")))
		b, err := y.Baglan(context.Background(), "kapat10", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		pid := b.pid

		const n = 10
		var wg sync.WaitGroup
		hatalar := make([]error, n)
		basla := make(chan struct{})
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				<-basla
				hatalar[idx] = b.Close()
			}(i)
		}
		close(basla)
		wg.Wait()

		for i, err := range hatalar {
			if err != nil {
				t.Errorf("%d. Close hata döndü: %v", i, err)
			}
		}
		// İkinci kez sıralı çağrı da nil dönmeli.
		if err := b.Close(); err != nil {
			t.Errorf("tekrarlanan Close hata döndü: %v", err)
		}
		select {
		case <-b.Bitti():
		default:
			t.Fatalf("Close döndüğünde Bitti kapalı değildi")
		}
		if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Fatalf("Close döndüğünde alt süreç hâlâ toplanmamış (kill 0 = %v)", err)
		}
	})

	t.Run("bloklu Read ve Write varken Close 2 sn içinde döner", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(
			TmuxYolu("/yok/tmux"),
			KabukYolu("/bin/sh"),
			OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
			kapanisSureleri(150*time.Millisecond, 150*time.Millisecond),
		)
		b, err := y.Baglan(context.Background(), "bloklu", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		ok := yeniOkuyucu(b, nil)

		// Boyutla çağrısının bloklamayan kipi bozmadığını da aynı anda sınarız.
		if err := b.Boyutla(90, 30); err != nil {
			t.Fatalf("Boyutla başarısız: %v", err)
		}

		yaz(t, b, "stty raw -echo; printf 'HAM_%s\\n' OK; sleep 60\n")
		ok.bekle(t, "HAM_OK", 15*time.Second)

		// Okumayan ham kipteki PTY giriş tamponunu doldurup Write'ı blokla.
		var sonYazma atomic.Int64
		sonYazma.Store(time.Now().UnixNano())
		yazmaBitti := make(chan error, 1)
		go func() {
			blok := make([]byte, 4096)
			for i := range blok {
				blok[i] = 'a'
			}
			for {
				_, werr := b.Write(blok)
				sonYazma.Store(time.Now().UnixNano())
				if werr != nil {
					yazmaBitti <- werr
					return
				}
			}
		}()

		bekleKosul(t, 15*time.Second, "Write çağrısının bloklanması", func() bool {
			return time.Since(time.Unix(0, sonYazma.Load())) >= 100*time.Millisecond
		})

		baslangic := time.Now()
		if err := b.Close(); err != nil {
			t.Fatalf("Close başarısız: %v", err)
		}
		if gecen := time.Since(baslangic); gecen > 2*time.Second {
			t.Fatalf("Close 2 sn sınırını aştı: %v", gecen)
		}

		// Hem bloklu Read (okuyucu) hem bloklu Write hemen dönmeli.
		rerr := ok.bitmesiniBekle(t, 15*time.Second)
		if !errors.Is(rerr, os.ErrClosed) && !errors.Is(rerr, io.EOF) {
			t.Errorf("bloklu Read beklenmeyen hata döndü: %v", rerr)
		}
		select {
		case werr := <-yazmaBitti:
			if !errors.Is(werr, os.ErrClosed) && !errors.Is(werr, io.EOF) {
				t.Errorf("bloklu Write beklenmeyen hata döndü: %v", werr)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("bloklu Write Close sonrası dönmedi")
		}

		// Kapanış sonrası Read ve Write kapalı/EOF hatası vermeli.
		var buf [16]byte
		if _, err := b.Read(buf[:]); !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
			t.Errorf("kapanmış Read = %v", err)
		}
		if _, err := b.Write([]byte("x")); !errors.Is(err, os.ErrClosed) && !errors.Is(err, io.EOF) {
			t.Errorf("kapanmış Write = %v", err)
		}
	})

	t.Run("eşzamanlı Read Write Boyutla Close yarışsız", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		y := Yeni(
			TmuxYolu("/yok/tmux"),
			KabukYolu("/bin/sh"),
			OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
			kapanisSureleri(100*time.Millisecond, 100*time.Millisecond),
		)

		for tekrar := 0; tekrar < 5; tekrar++ {
			b, err := y.Baglan(context.Background(), "yaris", 80, 24)
			if err != nil {
				t.Fatalf("Baglan başarısız: %v", err)
			}

			var wg sync.WaitGroup
			basla := make(chan struct{})
			boyutBasladi := make(chan struct{})

			wg.Add(4)
			go func() {
				defer wg.Done()
				<-basla
				buf := make([]byte, 256)
				for {
					if _, err := b.Read(buf); err != nil {
						return
					}
				}
			}()
			go func() {
				defer wg.Done()
				<-basla
				for {
					if _, err := b.Write([]byte(" ")); err != nil {
						return
					}
					runtime.Gosched()
				}
			}()
			go func() {
				defer wg.Done()
				<-basla
				sinyal := false
				for i := 0; ; i++ {
					if err := b.Boyutla(80+i%10, 24+i%5); err != nil {
						if !sinyal {
							close(boyutBasladi)
						}
						return
					}
					if !sinyal {
						sinyal = true
						close(boyutBasladi)
					}
				}
			}()
			go func() {
				defer wg.Done()
				<-basla
				<-boyutBasladi
				_ = b.Close()
			}()

			close(basla)
			wg.Wait()
		}
	})
}

func TestHUPYokSayanSurecSIGKILLIleBiter(t *testing.T) {
	t.Parallel()

	ev := geciciEv(t)
	pidDosya := filepath.Join(ev, "hup.pid")
	betik := filepath.Join(ev, "hup-yoksay.sh")
	icerik := "#!/bin/sh\n" +
		"trap '' HUP\n" +
		"echo $$ > \"" + pidDosya + "\"\n" +
		"printf 'HUP_%s\\n' HAZIR\n" +
		"sleep 60\n"
	if err := os.WriteFile(betik, []byte(icerik), 0o700); err != nil {
		t.Fatalf("betik yazılamadı: %v", err)
	}

	y := Yeni(
		TmuxYolu("/yok/tmux"),
		KabukYolu(betik),
		OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
		kapanisSureleri(100*time.Millisecond, 100*time.Millisecond),
	)

	b, err := y.Baglan(context.Background(), "hupyoksay", 80, 24)
	if err != nil {
		t.Fatalf("Baglan başarısız: %v", err)
	}
	ok := yeniOkuyucu(b, nil)
	ok.bekle(t, "HUP_HAZIR", 15*time.Second)

	pid := pidDosyasiniBekle(t, pidDosya, 15*time.Second)
	baslangic := time.Now()
	if err := b.Close(); err != nil {
		t.Fatalf("Close başarısız: %v", err)
	}
	if gecen := time.Since(baslangic); gecen > 2*time.Second {
		t.Fatalf("HUP yok sayan süreçte Close asıldı: %v", gecen)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("HUP yok sayan süreç SIGKILL ile bitmedi (kill 0 = %v)", err)
	}
}

func TestEngelsizKipSinyalsizKapanir(t *testing.T) {
	t.Parallel()

	t.Run("tmuxsuz", func(t *testing.T) {
		t.Parallel()
		ev := geciciEv(t)
		// Uzun HUP/KILL süreleriyle kapanışın yedek sinyale kalmadan, doğrudan
		// bloklamayan ana ucun kapanmasıyla gerçekleştiğini doğrularız.
		y := Yeni(
			TmuxYolu("/yok/tmux"),
			KabukYolu("/bin/sh"),
			OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
			kapanisSureleri(10*time.Second, 10*time.Second),
		)

		b, err := y.Baglan(context.Background(), "engelsiz1", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		ok := yeniOkuyucu(b, nil)
		if err := b.Boyutla(90, 28); err != nil {
			t.Fatalf("Boyutla başarısız: %v", err)
		}
		ok.bekle(t, "YAVER>", 15*time.Second)

		baslangic := time.Now()
		if err := b.Close(); err != nil {
			t.Fatalf("Close başarısız: %v", err)
		}
		if gecen := time.Since(baslangic); gecen >= 5*time.Second {
			t.Fatalf("Close sinyale kalmadan 5 sn altında dönmedi: %v", gecen)
		}
		_ = ok.bitmesiniBekle(t, 15*time.Second)
	})

	t.Run("tmuxlu", func(t *testing.T) {
		t.Parallel()
		yal, y, _ := yeniYalitilmisYonetici(t, kapanisSureleri(10*time.Second, 10*time.Second))

		b, err := y.Baglan(context.Background(), "engelsiz2", 80, 24)
		if err != nil {
			t.Fatalf("Baglan başarısız: %v", err)
		}
		ok := yeniOkuyucu(b, yal)
		if err := b.Boyutla(90, 28); err != nil {
			t.Fatalf("Boyutla başarısız: %v", err)
		}
		ok.bekle(t, "YAVER>", 15*time.Second)

		baslangic := time.Now()
		if err := b.Close(); err != nil {
			t.Fatalf("Close başarısız: %v", err)
		}
		if gecen := time.Since(baslangic); gecen >= 5*time.Second {
			t.Fatalf("tmuxlu Close sinyale kalmadan 5 sn altında dönmedi: %v", gecen)
		}
		_ = ok.bitmesiniBekle(t, 15*time.Second)
	})
}

func TestCloseOnExecMirasAlinmaz(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t, kapanisSureleri(10*time.Second, 10*time.Second))
	ctx := context.Background()

	bA, err := y.Baglan(ctx, "mirasA", 80, 24)
	if err != nil {
		t.Fatalf("A Baglan başarısız: %v", err)
	}
	okA := yeniOkuyucu(bA, yal)
	okA.bekle(t, "YAVER>", 15*time.Second)

	// B, A açıkken başlatılır; CloseOnExec yoksa B, A'nın ana ucunu miras alır.
	bB, err := y.Baglan(ctx, "mirasB", 80, 24)
	if err != nil {
		_ = bA.Close()
		t.Fatalf("B Baglan başarısız: %v", err)
	}
	defer func() { _ = bB.Close() }()
	okB := yeniOkuyucu(bB, yal)
	okB.bekle(t, "YAVER>", 15*time.Second)

	baslangic := time.Now()
	if err := bA.Close(); err != nil {
		t.Fatalf("A Close başarısız: %v", err)
	}
	if gecen := time.Since(baslangic); gecen >= 5*time.Second {
		t.Fatalf("B açıkken A Close 5 sn altında dönmedi (ana uç miras alınmış olabilir): %v", gecen)
	}
	_ = okA.bitmesiniBekle(t, 15*time.Second)

	// B hâlâ çalışır durumda olmalı.
	yaz(t, bB, "printf 'B_%s\\n' CANLI\n")
	okB.bekle(t, "B_CANLI", 15*time.Second)
}

func fdSayisi(t *testing.T) int {
	t.Helper()
	girdiler, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatalf("/dev/fd okunamadı: %v", err)
	}
	return len(girdiler)
}

// TestSizintiYok paralel koşmaz; /dev/fd ve goroutine sayımının öbür testlerden
// etkilenmemesi için sıralı çalışır.
func TestSizintiYok(t *testing.T) {
	t.Run("tmuxsuz", func(t *testing.T) {
		ev := geciciEv(t)
		y := Yeni(
			TmuxYolu("/yok/tmux"),
			KabukYolu("/bin/sh"),
			OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
			kapanisSureleri(100*time.Millisecond, 100*time.Millisecond),
		)
		ctx := context.Background()

		// Isınma: runtime yoklayıcı goroutine'i ve önbellekleri otursun.
		for i := 0; i < 2; i++ {
			b, err := y.Baglan(ctx, "isinma", 80, 24)
			if err != nil {
				t.Fatalf("ısınma Baglan başarısız: %v", err)
			}
			_ = b.Close()
		}
		runtime.GC()

		baslangicFD := fdSayisi(t)
		baslangicGoroutine := runtime.NumGoroutine()

		for i := 0; i < 50; i++ {
			b, err := y.Baglan(ctx, "sizinti", 80, 24)
			if err != nil {
				t.Fatalf("%d. Baglan başarısız: %v", i, err)
			}
			if err := b.Close(); err != nil {
				t.Fatalf("%d. Close başarısız: %v", i, err)
			}
		}

		bekleKosul(t, 15*time.Second, "tmuxsuz açık tanıtıcı ve goroutine sayısının başa dönmesi", func() bool {
			runtime.GC()
			return fdSayisi(t) <= baslangicFD && runtime.NumGoroutine() <= baslangicGoroutine
		})
	})

	t.Run("tmuxlu", func(t *testing.T) {
		_, y, _ := yeniYalitilmisYonetici(t, kapanisSureleri(100*time.Millisecond, 100*time.Millisecond))
		ctx := context.Background()

		// Sunucu önceden açık olsun.
		if err := y.Olustur(ctx, "sizinti"); err != nil {
			t.Fatalf("Olustur başarısız: %v", err)
		}

		for i := 0; i < 2; i++ {
			b, err := y.Baglan(ctx, "sizinti", 80, 24)
			if err != nil {
				t.Fatalf("ısınma Baglan başarısız: %v", err)
			}
			_ = b.Close()
		}
		runtime.GC()

		baslangicFD := fdSayisi(t)
		baslangicGoroutine := runtime.NumGoroutine()

		for i := 0; i < 15; i++ {
			b, err := y.Baglan(ctx, "sizinti", 80, 24)
			if err != nil {
				t.Fatalf("%d. Baglan başarısız: %v", i, err)
			}
			if err := b.Close(); err != nil {
				t.Fatalf("%d. Close başarısız: %v", i, err)
			}
		}

		bekleKosul(t, 15*time.Second, "tmuxlu açık tanıtıcı ve goroutine sayısının başa dönmesi", func() bool {
			runtime.GC()
			return fdSayisi(t) <= baslangicFD && runtime.NumGoroutine() <= baslangicGoroutine
		})
	})
}
