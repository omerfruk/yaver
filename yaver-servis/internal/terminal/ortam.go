package terminal

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	varsayilanTerm = "xterm-256color"
	// Telefondaki terminal 24 bit rengi çizer; değişken olmadan tmux renkleri 256'ya indirir.
	varsayilanColorterm = "truecolor"
	varsayilanLang      = "en_US.UTF-8"
	varsayilanKabuk     = "/bin/zsh"
	varsayilanPath      = "/usr/bin:/bin:/usr/sbin:/sbin"
	oturumKabukSures    = 2 * time.Second
)

var ekPathDizinleri = []string{
	"/opt/homebrew/bin",
	"/usr/local/bin",
}

type kullaniciBilgisi struct {
	Ev        string
	Kullanici string
}

// ortamVeKabukHazirla, alt sürece verilecek temizlenmiş ortamı ve kabuk yolunu üretir.
func (y *Yonetici) ortamVeKabukHazirla(ctx context.Context) ([]string, string) {
	servisOrtami := os.Environ()
	kabuk := kabukSec(
		y.kabukYolu,
		ortamDegeri(servisOrtami, "SHELL"),
		func() string { return oturumKabugunuOku(ctx) },
		os.Stat,
	)

	if y.ortamKurucu != nil {
		return ortamTemizle(y.ortamKurucu()), kabuk
	}

	var kullanici kullaniciBilgisi
	if ortamDegeri(servisOrtami, "HOME") == "" ||
		ortamDegeri(servisOrtami, "USER") == "" ||
		ortamDegeri(servisOrtami, "LOGNAME") == "" {
		if mevcut, err := user.Current(); err == nil && mevcut != nil {
			kullanici.Ev = mevcut.HomeDir
			kullanici.Kullanici = mevcut.Username
		}
	}

	return ortamKurCekirdek(servisOrtami, kabuk, kullanici), kabuk
}

// ortamKurCekirdek, servis ortamından yalnızca izinli değişkenleri seçip
// alt süreçler için eksiksiz ortamı kurar.
func ortamKurCekirdek(servisOrtami []string, kabuk string, kullanici kullaniciBilgisi) []string {
	degerler := make(map[string]string, len(servisOrtami))
	for _, satir := range servisOrtami {
		ad, deger, ok := strings.Cut(satir, "=")
		if !ok || ad == "" {
			continue
		}
		degerler[ad] = deger
	}

	ortam := make([]string, 0, 13)
	ortam = append(ortam, "TERM="+varsayilanTerm, "COLORTERM="+varsayilanColorterm)

	lang := degerler["LANG"]
	if lang == "" {
		lang = varsayilanLang
	}
	ortam = append(ortam, "LANG="+lang)

	var lcAnahtarlar []string
	for ad, deger := range degerler {
		if strings.HasPrefix(ad, "LC_") && deger != "" {
			lcAnahtarlar = append(lcAnahtarlar, ad)
		}
	}
	sort.Strings(lcAnahtarlar)
	for _, ad := range lcAnahtarlar {
		ortam = append(ortam, ad+"="+degerler[ad])
	}

	ev := degerler["HOME"]
	if ev == "" {
		ev = kullanici.Ev
	}
	if ev != "" {
		ortam = append(ortam, "HOME="+ev)
	}

	kullaniciAdi := degerler["USER"]
	if kullaniciAdi == "" {
		kullaniciAdi = kullanici.Kullanici
	}
	if kullaniciAdi != "" {
		ortam = append(ortam, "USER="+kullaniciAdi)
	}

	logname := degerler["LOGNAME"]
	if logname == "" {
		logname = kullanici.Kullanici
	}
	if logname != "" {
		ortam = append(ortam, "LOGNAME="+logname)
	}

	if kabuk != "" {
		ortam = append(ortam, "SHELL="+kabuk)
	}

	ortam = append(ortam, "PATH="+pathTamamla(degerler["PATH"]))

	if tmpdir := degerler["TMPDIR"]; tmpdir != "" {
		ortam = append(ortam, "TMPDIR="+tmpdir)
	}

	return ortam
}

// ortamTemizle, dışarıdan verilen ortamdan TMUX ve TMUX_PANE değişkenlerini
// ayıklar ve TERM ile COLORTERM'i her durumda telefondaki terminale göre yazar. TMUX doluyken
// ve -L verilmemişken tmux varsayılan soket yerine TMUX'taki sokete bağlanıp
// başka bir sunucuya yönelir (ayrıca iç içe oturum hatası verebilir).
func ortamTemizle(ortam []string) []string {
	temiz := make([]string, 0, len(ortam)+2)
	for _, satir := range ortam {
		ad, _, _ := strings.Cut(satir, "=")
		if ad == "TMUX" || ad == "TMUX_PANE" || ad == "TERM" || ad == "COLORTERM" {
			continue
		}
		temiz = append(temiz, satir)
	}
	temiz = append(temiz, "TERM="+varsayilanTerm, "COLORTERM="+varsayilanColorterm)
	return temiz
}

func pathTamamla(mevcut string) string {
	if mevcut == "" {
		mevcut = varsayilanPath
	}
	parcalar := strings.Split(mevcut, string(filepath.ListSeparator))
	var olanlar = make(map[string]struct{}, len(parcalar))
	for _, parca := range parcalar {
		olanlar[parca] = struct{}{}
	}
	for _, ek := range ekPathDizinleri {
		if _, varMi := olanlar[ek]; !varMi {
			parcalar = append(parcalar, ek)
			olanlar[ek] = struct{}{}
		}
	}
	return strings.Join(parcalar, string(filepath.ListSeparator))
}

func kabukSec(secenek, ortamKabuk string, oturumKabugu func() string, stat func(string) (fs.FileInfo, error)) string {
	if secenek != "" {
		return secenek
	}
	if kabukGecerli(ortamKabuk, stat) {
		return ortamKabuk
	}
	if oturumKabugu != nil {
		if aday := oturumKabugu(); kabukGecerli(aday, stat) {
			return aday
		}
	}
	return varsayilanKabuk
}

func kabukGecerli(yol string, stat func(string) (fs.FileInfo, error)) bool {
	if yol == "" || !filepath.IsAbs(yol) {
		return false
	}
	return calistirilabilirDosyaMi(yol, stat)
}

func oturumKabugunuOku(ctx context.Context) string {
	komutCtx, iptal := context.WithTimeout(ctx, oturumKabukSures)
	defer iptal()

	cmd := exec.CommandContext(komutCtx, "/usr/bin/id", "-P")
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 200 * time.Millisecond
	cmd.Cancel = func() error { return grubuOldur(cmd) }

	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return ""
	}
	return idPCiktisindanKabuk(stdout.String())
}

func idPCiktisindanKabuk(cikti string) string {
	satir := strings.TrimSpace(cikti)
	if satir == "" {
		return ""
	}
	// id -P çıktısı ':' ile ayrılmış alanlar verir; son alan oturum kabuğudur.
	sonIkiNokta := strings.LastIndexByte(satir, ':')
	if sonIkiNokta < 0 || sonIkiNokta == len(satir)-1 {
		return ""
	}
	return strings.TrimSpace(satir[sonIkiNokta+1:])
}

func calismaDizini(ortam []string) string {
	ev := ortamDegeri(ortam, "HOME")
	if ev != "" {
		if bilgi, err := os.Stat(ev); err == nil && bilgi.IsDir() {
			return ev
		}
	}
	return "/"
}

func ortamDegeri(ortam []string, aranan string) string {
	deger := ""
	for _, satir := range ortam {
		ad, v, ok := strings.Cut(satir, "=")
		if ok && ad == aranan {
			deger = v
		}
	}
	return deger
}
