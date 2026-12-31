package terminal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// okuyucu, bir Baglanti'yi ayrı bir goroutine içinde hata dönene dek sürekli
// okur ve çıktıyı kilitli tamponda biriktirir.
type okuyucu struct {
	b *Baglanti
	// yal, tmux'lu bağlantılarda ekranı baştan çizdirmek için tutulur; tmux'suz kipte nil'dir.
	yal *yalitim

	kilit sync.Mutex
	veri  bytes.Buffer
	err   error

	degisti chan struct{}
	bitti   chan struct{}
}

func yeniOkuyucu(b *Baglanti, yal *yalitim) *okuyucu {
	o := &okuyucu{
		b:       b,
		yal:     yal,
		degisti: make(chan struct{}, 1),
		bitti:   make(chan struct{}),
	}
	go func() {
		defer close(o.bitti)
		buf := make([]byte, 4096)
		for {
			n, err := b.Read(buf)
			if n > 0 {
				o.kilit.Lock()
				o.veri.Write(buf[:n])
				o.kilit.Unlock()
				select {
				case o.degisti <- struct{}{}:
				default:
				}
			}
			if err != nil {
				o.kilit.Lock()
				o.err = err
				o.kilit.Unlock()
				select {
				case o.degisti <- struct{}{}:
				default:
				}
				return
			}
		}
	}()
	return o
}

// bekle, tamponda aranan alt metin görünene dek en çok sure boyunca bekler.
func (o *okuyucu) bekle(t *testing.T, aranan string, sure time.Duration) {
	t.Helper()
	sonTarih := time.NewTimer(sure)
	defer sonTarih.Stop()
	// tmux, uygulamanın tek seferde yazdığı metni yüklü makinede iki parçada
	// çizebilir; araya imleç ve durum çubuğu dizileri girer ve metin akışta bitişik
	// görünmez. Ekranı baştan çizdirmek bitişik hâlini yeniden yollatır.
	tazele := time.NewTicker(time.Second)
	defer tazele.Stop()

	for {
		if strings.Contains(o.metin(), aranan) {
			return
		}
		select {
		case <-tazele.C:
			o.ekraniTazele()
		case <-o.degisti:
		case <-o.bitti:
			if strings.Contains(o.metin(), aranan) {
				return
			}
			t.Fatalf("okuyucu %q görünmeden sonlandı (son 200 bayt: %q, hata: %v)", aranan, sonBaytlar(o.metin(), 200), o.hata())
		case <-sonTarih.C:
			t.Fatalf("%q için süre doldu (%v) (son 200 bayt: %q)", aranan, sure, sonBaytlar(o.metin(), 200))
		}
	}
}

func (o *okuyucu) ekraniTazele() {
	if o.yal == nil {
		return
	}
	istemciler, err := o.yal.dene("list-clients", "-F", "#{client_name}")
	if err != nil {
		return
	}
	for _, istemci := range strings.Fields(istemciler) {
		_, _ = o.yal.dene("refresh-client", "-t", istemci)
	}
}

func (o *okuyucu) metin() string {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	return o.veri.String()
}

func (o *okuyucu) hata() error {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	return o.err
}

func (o *okuyucu) bitmesiniBekle(t *testing.T, sure time.Duration) error {
	t.Helper()
	select {
	case <-o.bitti:
		return o.hata()
	case <-time.After(sure):
		t.Fatalf("okuyucu %v içinde sonlanmadı (son 200 bayt: %q)", sure, sonBaytlar(o.metin(), 200))
		return nil
	}
}

// tmuxBasligi, tmux durum çubuğunun sağında makine adını taşıyan bölümdür;
// uzun adlar kırpıldığı için adın kendisini aramak yetmez.
var tmuxBasligi = regexp.MustCompile(`"[^"\r\n]*" (\d\d:\d\d)`)

// sonBaytlar, başarısızlık iletisi için akışın sonunu verir. Test çıktıları
// herkese açık CI kayıtlarına düştüğünden makine ve kullanıcı adı çıkarılır.
func sonBaytlar(s string, n int) string {
	s = tmuxBasligi.ReplaceAllString(s, `"…" $1`)
	gizliler := []string{os.Getenv("USER")}
	if makine, err := os.Hostname(); err == nil {
		kisa, _, _ := strings.Cut(makine, ".")
		gizliler = append(gizliler, makine, kisa)
	}
	for _, gizli := range gizliler {
		if gizli != "" {
			s = strings.ReplaceAll(s, gizli, "…")
		}
	}
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// bekleKosul, kosul doğru dönene dek kısa aralıklarla yoklar; sabit uyku yerine kullanılır.
func bekleKosul(t *testing.T, sure time.Duration, aciklama string, kosul func() bool) {
	t.Helper()
	bitis := time.Now().Add(sure)
	for {
		if kosul() {
			return
		}
		if time.Now().After(bitis) {
			t.Fatalf("koşul %v içinde sağlanmadı: %s", sure, aciklama)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func surecYasiyorMu(pid int) bool {
	if pid <= 1 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func surecOlmesiniBekle(t *testing.T, pid int, sure time.Duration) {
	t.Helper()
	bekleKosul(t, sure, "sürecin bitmesi", func() bool {
		err := syscall.Kill(pid, 0)
		return errors.Is(err, syscall.ESRCH)
	})
}

func pidDosyasiniBekle(t *testing.T, yol string, sure time.Duration) int {
	t.Helper()
	var pid int
	bekleKosul(t, sure, "pid dosyasının yazılması", func() bool {
		veri, err := os.ReadFile(yol)
		if err != nil {
			return false
		}
		s := strings.TrimSpace(string(veri))
		if s == "" {
			return false
		}
		v, err := strconv.Atoi(s)
		if err != nil || v <= 1 {
			return false
		}
		pid = v
		return true
	})
	return pid
}

func yaz(t *testing.T, w io.Writer, veri string) {
	t.Helper()
	if _, err := io.WriteString(w, veri); err != nil {
		t.Fatalf("yazma hatası: %v", err)
	}
}

// geciciEv, kabuğun /etc/bashrc'den gelen makine/kullanıcı adlı istemini
// ezip oturum kabuğu (-l) denetimine imkân veren .profile'lı bir ev klasörü kurar.
func geciciEv(t *testing.T) string {
	t.Helper()
	ev := t.TempDir()
	profil := "PS1='YAVER> '\nexport YAVER_PROFIL=okundu\n"
	if err := os.WriteFile(filepath.Join(ev, ".profile"), []byte(profil), 0o600); err != nil {
		t.Fatalf(".profile yazılamadı: %v", err)
	}
	return ev
}

// kucukOrtam, sınamalarda geliştiricinin kabuk dosyalarından etkilenmeyen küçük bir ortam kurar.
func kucukOrtam(ev, lang string) func() []string {
	return func() []string {
		ortam := []string{
			"HOME=" + ev,
			"SHELL=/bin/sh",
			"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		}
		if lang != "" {
			ortam = append(ortam, "LANG="+lang)
		}
		return ortam
	}
}

// yeniYalitilmisYonetici, yalıtılmış tmux sunucusuna bağlı ve /bin/sh kullanan
// bir Yonetici ile geçici ev klasörünü döndürür.
func yeniYalitilmisYonetici(t *testing.T, ek ...Secenek) (*yalitim, *Yonetici, string) {
	t.Helper()
	y := yalitilmisSunucu(t)
	ev := geciciEv(t)
	secenekler := []Secenek{
		TmuxYolu(y.Yol),
		SoketAdi(y.Soket),
		AyarDosyasi(y.Ayar),
		KabukYolu("/bin/sh"),
		OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
	}
	secenekler = append(secenekler, ek...)
	return y, Yeni(secenekler...), ev
}

// sahteTmux, her çağrısının argümanlarını tek tek satırlara kaydeden bir betik oluşturur.
// Her çağrı kayıt dosyasında "---" satırıyla ayrılır.
type sahteTmux struct {
	Yol   string
	Kayit string
}

func yeniSahteTmux(t *testing.T, govde string) *sahteTmux {
	t.Helper()
	klasor := t.TempDir()
	yol := filepath.Join(klasor, "sahte-tmux")
	kayit := filepath.Join(klasor, "cagrilar.log")
	betik := "#!/bin/sh\n" +
		"{\n" +
		"  printf '%s\\n' '---'\n" +
		"  for a in \"$@\"; do\n" +
		"    printf '%s\\n' \"$a\"\n" +
		"  done\n" +
		"} >> \"" + kayit + "\"\n" +
		govde + "\n"
	if err := os.WriteFile(yol, []byte(betik), 0o700); err != nil {
		t.Fatalf("sahte tmux yazılamadı: %v", err)
	}
	return &sahteTmux{Yol: yol, Kayit: kayit}
}

func (s *sahteTmux) cagrilar(t *testing.T) [][]string {
	t.Helper()
	veri, err := os.ReadFile(s.Kayit)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		t.Fatalf("sahte tmux kaydı okunamadı: %v", err)
	}
	var sonuc [][]string
	var mevcut []string
	var basladi bool
	for _, satir := range strings.Split(strings.TrimSuffix(string(veri), "\n"), "\n") {
		if satir == "---" {
			if basladi {
				sonuc = append(sonuc, mevcut)
			}
			mevcut = nil
			basladi = true
			continue
		}
		mevcut = append(mevcut, satir)
	}
	if basladi {
		sonuc = append(sonuc, mevcut)
	}
	return sonuc
}
