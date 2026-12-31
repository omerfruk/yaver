package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Geliştiricinin makinesinde, içinde çalışan işler olan gerçek bir tmux sunucusu
// bulunabilir. Bu yüzden testler tmux ikilisini hiçbir zaman doğrudan pakete
// vermez: paket, yalnızca beklenen yalıtılmış soketle çağrıldığında tmux'a geçen
// bir sarmalayıcı görür. Soket seçeneğini unutan bir kod varsayılan sunucuya
// ulaşamaz, testi düşürür.

// tmuxOrtamindanAyikla, ölçüm komutlarının ortamından tmux'un başka bir sunucuya
// yönelmesine yol açacak değişkenleri çıkarır.
func tmuxOrtamindanAyikla(ortam []string) []string {
	var temiz []string
	for _, satir := range ortam {
		ad, _, _ := strings.Cut(satir, "=")
		if ad == "TMUX" || ad == "TMUX_PANE" || ad == "TMUX_TMPDIR" {
			continue
		}
		temiz = append(temiz, satir)
	}
	return temiz
}

// yalitim, tek bir teste ait tmux sunucusunu temsil eder.
type yalitim struct {
	// Soket, pakete SoketAdi ile verilecek addır.
	Soket string
	// Ayar, pakete AyarDosyasi ile verilecek yoldur; kullanıcının ~/.tmux.conf'u okunmaz.
	Ayar string
	// Yol, pakete TmuxYolu ile verilecek korumalı sarmalayıcıdır.
	Yol string

	gercek string
	ihlal  string
}

// yalitilmisSunucu, rastgele adlı bir soket hazırlar. Sunucuyu başlatmaz; ilk
// oturum açılınca kendiliğinden başlar. Test bitince yalnızca bu sunucu kapatılır.
// tmux kurulu değilse testi atlar.
func yalitilmisSunucu(t *testing.T) *yalitim {
	t.Helper()
	gercek := ""
	for _, aday := range []string{"/opt/homebrew/bin/tmux", "/usr/local/bin/tmux"} {
		if bilgi, err := os.Stat(aday); err == nil && !bilgi.IsDir() {
			gercek = aday
			break
		}
	}
	if gercek == "" {
		bulunan, err := exec.LookPath("tmux")
		if err != nil {
			t.Skip("tmux kurulu değil; tmux gerektiren sınama atlandı")
		}
		gercek = bulunan
	}

	var rastgele [6]byte
	if _, err := rand.Read(rastgele[:]); err != nil {
		t.Fatalf("rastgele soket adı üretilemedi: %v", err)
	}
	klasor := t.TempDir()
	y := &yalitim{
		Soket:  "yaver-test-" + hex.EncodeToString(rastgele[:]),
		Ayar:   "/dev/null",
		Yol:    filepath.Join(klasor, "tmux"),
		gercek: gercek,
		ihlal:  filepath.Join(klasor, "ihlal"),
	}
	betik := `#!/bin/sh
if [ "$1" != "-L" ] || [ "$2" != "` + y.Soket + `" ] || [ "$3" != "-f" ] || [ "$4" != "/dev/null" ]; then
	echo "$*" >> "` + y.ihlal + `"
	echo "koruma: tmux yalıtılmış soket olmadan çağrıldı" >&2
	exit 97
fi
exec "` + y.gercek + `" "$@"
`
	if err := os.WriteFile(y.Yol, []byte(betik), 0o700); err != nil {
		t.Fatalf("sarmalayıcı yazılamadı: %v", err)
	}

	// Test ikilisi zaman aşımı ya da panikle ölürse Cleanup çalışmaz ve sunucu
	// geliştiricinin makinesinde açık kalırdı. Gözcü ayrı bir süreçtir: standart
	// girdisi kapanınca, yani test nasıl biterse bitsin, sunucuyu kapatır. Test
	// ansızın öldüyse o anda açılmakta olan sunucu ilk denemeden sonra belirebilir;
	// bu yüzden birkaç kez dener.
	gozcuYolu := filepath.Join(klasor, "gozcu")
	gozcuBetigi := `#!/bin/sh
read -r son
"$1" -L "$2" kill-server 2>/dev/null
if [ "$son" != bitti ]; then
	for deneme in 1 2 3 4 5; do
		sleep 0.3
		"$1" -L "$2" kill-server 2>/dev/null
	done
fi
rm -f "$3"
`
	if err := os.WriteFile(gozcuYolu, []byte(gozcuBetigi), 0o700); err != nil {
		t.Fatalf("gözcü yazılamadı: %v", err)
	}
	// Sunucu kapanınca soket dosyası yerinde kalır; birikmesin diye gözcü siler.
	soketYolu := filepath.Join("/tmp", "tmux-"+strconv.Itoa(os.Getuid()), y.Soket)
	gozcu := exec.Command(gozcuYolu, gercek, y.Soket, soketYolu)
	gozcu.Env = tmuxOrtamindanAyikla(os.Environ())
	// Ayrı grup: uçbirimden gelen Ctrl-C gözcüyü testten önce öldürmesin.
	gozcu.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	gozcuGirdisi, err := gozcu.StdinPipe()
	if err != nil {
		t.Fatalf("gözcü hazırlanamadı: %v", err)
	}
	if err := gozcu.Start(); err != nil {
		t.Fatalf("gözcü başlatılamadı: %v", err)
	}

	t.Cleanup(func() {
		_, _ = io.WriteString(gozcuGirdisi, "bitti\n")
		_ = gozcuGirdisi.Close()
		_ = gozcu.Wait()
		if _, err := y.dene("list-sessions"); err == nil {
			t.Errorf("yalıtılmış tmux sunucusu kapanmadı: %s", y.Soket)
		}
		if icerik, err := os.ReadFile(y.ihlal); err == nil {
			t.Errorf("tmux yalıtılmış soket olmadan çağrıldı:\n%s", icerik)
		} else if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("koruma dosyası okunamadı: %v", err)
		}
	})
	return y
}

// dene, ölçüm komutunu paketin kodundan bağımsız olarak yalıtılmış sunucuda çalıştırır.
func (y *yalitim) dene(argumanlar ...string) (string, error) {
	komut := exec.Command(y.gercek, append([]string{"-L", y.Soket, "-f", y.Ayar, "-u"}, argumanlar...)...)
	komut.Env = append(tmuxOrtamindanAyikla(os.Environ()), "TERM=xterm-256color")
	cikti, err := komut.CombinedOutput()
	return strings.TrimRight(string(cikti), "\n"), err
}

// calistir, dene ile aynıdır; komut başarısız olursa testi düşürür.
func (y *yalitim) calistir(t *testing.T, argumanlar ...string) string {
	t.Helper()
	cikti, err := y.dene(argumanlar...)
	// macOS yoğun PTY trafiğinde yeni PTY vermeyi geçici olarak reddedebiliyor;
	// paralel testlerde ölçüm komutu buna takılıp testi düşürmesin.
	for deneme := 1; err != nil && deneme < 5 && strings.Contains(cikti, "fork failed"); deneme++ {
		time.Sleep(50 * time.Millisecond)
		cikti, err = y.dene(argumanlar...)
	}
	if err != nil {
		t.Fatalf("ölçüm komutu başarısız (tmux %s): %v: %s", strings.Join(argumanlar, " "), err, cikti)
	}
	return cikti
}
