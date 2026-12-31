package terminal

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

const varsayilanPsYolu = "/bin/ps"

// OturumAjani, bir tmux oturumunun ön planında çalışan kod ajanıdır.
type OturumAjani struct {
	Oturum string
	Ajan   string
	// Baslik, programın pencereye verdiği addır; vermediyse boştur.
	Baslik string
	Klasor string
	Zaman  time.Time // penceredeki son hareket
}

// PsYolu, süreçleri listeleyen komutu değiştirir.
func PsYolu(yol string) Secenek { return func(y *Yonetici) { y.psYolu = yol } }

type bolme struct {
	kimlik, uc, oturum, baslik, klasor string
	hareket                            time.Time
}

// Ajanlar, oturumların ön planındaki ajanları döndürür; oturum başına en çok bir tane.
// Programın kendisine bir şey sorulmaz ve yazılmaz: yalnızca hangi süreçlerin çalıştığına bakılır.
func (y *Yonetici) Ajanlar(ctx context.Context) ([]OturumAjani, error) {
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return nil, ErrTmuxYok
	}
	// Oturum adı, başlık ve klasör '|' içerebilir. Her biri kendi satırında en sona konur ki
	// biri öbürünün yerine okunmasın: yanlış ad, telefonu başka bir oturuma götürürdü.
	cikti, stderr, err := y.tmuxKomut(ctx, tmuxYolu,
		"list-panes", "-a", "-F", "o|#{pane_id}|#{pane_tty}|#{window_activity}|#{session_name}", ";",
		"list-panes", "-a", "-F", "b|#{pane_id}|#{pane_title}", ";",
		"list-panes", "-a", "-F", "k|#{pane_id}|#{pane_current_path}")
	if err != nil {
		if sunucuYokMu(stderr) {
			return nil, nil
		}
		return nil, err
	}
	bolmeler := bolmeleriCoz(cikti)
	if len(bolmeler) == 0 {
		return nil, nil
	}
	ajanlar, err := y.onPlandakiAjanlar(ctx, bolmeler)
	if err != nil {
		return nil, err
	}
	makine, _ := os.Hostname()
	var bulunan []OturumAjani
	for _, b := range bolmeler {
		ad := ajanlar[b.uc]
		if ad == "" || slices.ContainsFunc(bulunan, func(a OturumAjani) bool { return a.Oturum == b.oturum }) {
			continue
		}
		bulunan = append(bulunan, OturumAjani{Oturum: b.oturum, Ajan: ad, Baslik: baslikDuzelt(b.baslik, makine), Klasor: b.klasor, Zaman: b.hareket})
	}
	return bulunan, nil
}

func bolmeleriCoz(cikti string) []*bolme {
	var sirali []*bolme
	kimlikle := map[string]*bolme{}
	for satir := range strings.Lines(cikti) {
		satir = strings.TrimSuffix(satir, "\n")
		tur, kalan, _ := strings.Cut(satir, "|")
		kimlik, kalan, varMi := strings.Cut(kalan, "|")
		if !varMi {
			continue
		}
		if tur == "o" {
			p := strings.SplitN(kalan, "|", 3)
			if len(p) != 3 || !AdGecerli(p[2]) || !strings.HasPrefix(p[0], "/dev/") {
				continue
			}
			sn, err := strconv.ParseInt(p[1], 10, 64)
			if err != nil {
				continue
			}
			b := &bolme{kimlik: kimlik, uc: strings.TrimPrefix(p[0], "/dev/"), oturum: p[2], hareket: time.Unix(sn, 0).UTC()}
			sirali, kimlikle[kimlik] = append(sirali, b), b
			continue
		}
		b := kimlikle[kimlik]
		switch {
		case b == nil:
		case tur == "b":
			b.baslik = kalan
		case tur == "k":
			b.klasor = kalan
		}
	}
	return sirali
}

// onPlandakiAjanlar, uç birimine (ttys003) göre ön planda çalışan ajanın adını verir.
func (y *Yonetici) onPlandakiAjanlar(ctx context.Context, bolmeler []*bolme) (map[string]string, error) {
	uclar := make([]string, 0, len(bolmeler))
	for _, b := range bolmeler {
		uclar = append(uclar, b.uc)
	}
	komutCtx, iptal := context.WithTimeout(ctx, y.komutSuresi)
	defer iptal()
	komut := exec.CommandContext(komutCtx, y.psYolu, "-t", strings.Join(uclar, ","), "-o", "tty=,stat=,command=")
	komut.Env = []string{"PATH=/usr/bin:/bin", "LANG=en_US.UTF-8"}
	komut.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	komut.WaitDelay = komutBeklemeSuresi
	komut.Cancel = func() error { return grubuOldur(komut) }
	var cikti bytes.Buffer
	komut.Stdout = &cikti
	if err := komut.Run(); err != nil {
		if komutCtx.Err() != nil {
			return nil, baglamHatasi(komutCtx.Err())
		}
		// ps, listelediği uçların hiçbirinde süreç kalmadıysa da 1 ile çıkar.
		var cikis *exec.ExitError
		if !errors.As(err, &cikis) {
			return nil, errors.New("ps çalıştırılamadı")
		}
	}
	ajanlar := map[string]string{}
	for satir := range strings.Lines(cikti.String()) {
		alanlar := strings.Fields(satir)
		if len(alanlar) < 3 || !strings.Contains(alanlar[1], "+") || ajanlar[alanlar[0]] != "" {
			continue
		}
		if ad := ajan.Tani(ajan.KomutAdi(alanlar[2:])); ad != "" {
			ajanlar[alanlar[0]] = ad
		}
	}
	return ajanlar, nil
}

// baslikDuzelt, baştaki süs işaretlerini atar. tmux, programın ad vermediği bölmeye makinenin
// adını yazar; o bir başlık değildir.
func baslikDuzelt(baslik, makine string) string {
	kisa, _, _ := strings.Cut(makine, ".")
	if baslik == makine || baslik == kisa {
		return ""
	}
	return strings.TrimSpace(strings.TrimLeftFunc(baslik, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
}
