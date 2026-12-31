// Package yalitim, terminal paketini kullanan testlere kendi tmux sunucularını verir; ürüne girmez.
//
// Geliştiricinin makinesinde, içinde çalışan işler olan gerçek bir tmux sunucusu bulunabilir.
// Bu yüzden testler tmux ikilisini hiçbir zaman doğrudan vermez: yalnızca beklenen soket ve
// boş ayar dosyasıyla çağrılınca tmux'a geçen bir sarmalayıcı görürler. Soket seçeneğini
// unutan kod varsayılan sunucuya ulaşamaz, testi düşürür.
package yalitim

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

const sarmalayici = `#!/bin/sh
if [ "$1" != "-L" ] || [ "$2" != "SOKET" ] || [ "$3" != "-f" ] || [ "$4" != "/dev/null" ]; then
	echo "$*" >> "IHLAL"
	echo "koruma: tmux yalıtılmış soket olmadan çağrıldı" >&2
	exit 97
fi
exec "TMUX" "$@"
`

// gozcu, standart girdisi kapanınca, yani test nasıl biterse bitsin, sunucuyu kapatır. Test
// ansızın öldüyse o anda açılmakta olan sunucu ilk denemeden sonra belirebilir; bu yüzden
// birkaç kez dener. Kapanan sunucunun soket dosyası yerinde kaldığı için onu da siler.
const gozcu = `#!/bin/sh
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

// Sunucu, tek bir teste ait tmux sunucusudur. İlk oturum açılınca kendiliğinden başlar.
type Sunucu struct {
	Soket string
	Yol   string // sarmalayıcı

	gercek string
	ortam  []string
}

// Yeni, sunucuyu hazırlar ve test bitince kapatır. ev, Kabuk'un kurduğu ev klasörüdür. tmux
// kurulu değilse testi atlar.
func Yeni(t testing.TB, ev string) *Sunucu {
	t.Helper()
	gercek := terminal.Yeni().TmuxYolu()
	if gercek == "" {
		t.Skip("tmux kurulu değil; tmux gerektiren sınama atlandı")
	}
	var rastgele [6]byte
	_, _ = rand.Read(rastgele[:])
	klasor := t.TempDir()
	s := &Sunucu{Soket: "yaver-test-" + hex.EncodeToString(rastgele[:]), Yol: filepath.Join(klasor, "tmux"), gercek: gercek, ortam: kucukOrtam(ev)}
	ihlal, gozcuYolu := filepath.Join(klasor, "ihlal"), filepath.Join(klasor, "gozcu")
	betikYaz(t, s.Yol, strings.NewReplacer("SOKET", s.Soket, "IHLAL", ihlal, "TMUX", gercek).Replace(sarmalayici))
	betikYaz(t, gozcuYolu, gozcu)

	soketYolu := filepath.Join("/tmp", "tmux-"+strconv.Itoa(os.Getuid()), s.Soket)
	komut := exec.Command(gozcuYolu, gercek, s.Soket, soketYolu)
	komut.Env = s.ortam
	// Ayrı grup: uçbirimden gelen Ctrl-C gözcüyü testten önce öldürmesin.
	komut.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	girdi, err := komut.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := komut.Start(); err != nil {
		t.Fatalf("gözcü başlatılamadı: %v", err)
	}
	t.Cleanup(func() {
		_, _ = io.WriteString(girdi, "bitti\n")
		_ = girdi.Close()
		_ = komut.Wait()
		if _, err := s.Dene("list-sessions"); err == nil {
			t.Errorf("yalıtılmış tmux sunucusu kapanmadı: %s", s.Soket)
		}
		if icerik, err := os.ReadFile(ihlal); err == nil {
			t.Errorf("tmux yalıtılmış soket olmadan çağrıldı:\n%s", icerik)
		}
	})
	return s
}

func betikYaz(t testing.TB, yol, icerik string) {
	t.Helper()
	if err := os.WriteFile(yol, []byte(icerik), 0o700); err != nil {
		t.Fatal(err)
	}
}

// Secenekler, terminal.Yeni'yi bu sunucuya bağlar.
func (s *Sunucu) Secenekler() []terminal.Secenek {
	return []terminal.Secenek{terminal.TmuxYolu(s.Yol), terminal.SoketAdi(s.Soket), terminal.AyarDosyasi(os.DevNull)}
}

// Dene, tmux'u sınanan koddan bağımsız olarak bu sunucuda çalıştırır. Sunucuyu başlatan
// komut ortamını da belirler; bu yüzden geliştiricinin ortamı kullanılmaz.
func (s *Sunucu) Dene(argumanlar ...string) (string, error) {
	komut := exec.Command(s.gercek, append([]string{"-L", s.Soket, "-f", os.DevNull, "-u"}, argumanlar...)...)
	komut.Env = s.ortam
	cikti, err := komut.CombinedOutput()
	return strings.TrimRight(string(cikti), "\n"), err
}

// EkranlariTazele, tmux'a bağlı istemcilerin ekranını baştan çizdirir. Yüklü makinede tmux,
// tek seferde yazılan metni araya imleç dizileri koyarak çizebilir; tazelenen ekranda metin
// bitişiktir.
func (s *Sunucu) EkranlariTazele() {
	istemciler, err := s.Dene("list-clients", "-F", "#{client_name}")
	if err != nil {
		return
	}
	for _, istemci := range strings.Fields(istemciler) {
		_, _ = s.Dene("refresh-client", "-t", istemci)
	}
}

func kucukOrtam(ev string) []string {
	return []string{"HOME=" + ev, "SHELL=/bin/sh", "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8", "TERM=xterm-256color"}
}

// Kabuk, geliştiricinin kabuk dosyalarından etkilenmeyen küçük bir ortam ve ev klasörü kurar.
// İstemde makine ve kullanıcı adı geçmez; test çıktıları herkese açık kayıtlara düşer.
func Kabuk(t testing.TB) (ev string, secenekler []terminal.Secenek) {
	t.Helper()
	ev = t.TempDir()
	if err := os.WriteFile(filepath.Join(ev, ".profile"), []byte("PS1='YAVER> '\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return ev, []terminal.Secenek{
		terminal.KabukYolu("/bin/sh"),
		terminal.OrtamKurucu(func() []string { return kucukOrtam(ev) }),
	}
}
