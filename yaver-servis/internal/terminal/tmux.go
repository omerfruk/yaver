package terminal

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// Ad son alana konur ki elle açılmış oturum adlarındaki '|' karakteri ayrıştırmayı bozmasın.
	listeBicimi        = "#{session_id}|#{session_created}|#{session_attached}|#{session_windows}|#{session_activity}|#{@yaver}|#{session_name}"
	komutBeklemeSuresi = 300 * time.Millisecond
	enCokAcmaDenemesi  = 5
	acmaDenemeArasi    = 50 * time.Millisecond
)

// Listele, tmux sunucusundaki geçerli adlı oturumları döndürür.
// Sunucu henüz çalışmıyorsa boş (nil olmayan) dilim ve nil hata döner.
func (y *Yonetici) Listele(ctx context.Context) ([]OturumBilgisi, error) {
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return nil, ErrTmuxYok
	}
	return y.listele(ctx, tmuxYolu)
}

func (y *Yonetici) listele(ctx context.Context, tmuxYolu string) ([]OturumBilgisi, error) {
	cikti, stderr, err := y.tmuxKomut(ctx, tmuxYolu, "list-sessions", "-F", listeBicimi)
	if err != nil {
		if sunucuYokMu(stderr) {
			return []OturumBilgisi{}, nil
		}
		return nil, err
	}
	return listeleCiktiCoz(cikti), nil
}

// Olustur, verilen adla ayrık bir tmux oturumu açar ve tek çağrıda Yaver'e ait
// olarak işaretler. Aynı adla oturum zaten varsa ErrOturumVar döner.
func (y *Yonetici) Olustur(ctx context.Context, ad string) error {
	if !AdGecerli(ad) {
		return ErrAdGecersiz
	}
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return ErrTmuxYok
	}
	ortam, _ := y.ortamVeKabukHazirla(ctx)
	return y.oturumAc(ctx, tmuxYolu, ortam, ad)
}

// oturumAc, ayrık oturumu açar ve Yaver'e ait diye işaretler; ad kullanılıyorsa
// ErrOturumVar döner ve var olan oturuma dokunulmaz.
func (y *Yonetici) oturumAc(ctx context.Context, tmuxYolu string, ortam []string, ad string, boyut ...string) error {
	// İki komut aynı tmux çağrısında zincirlenir: new-session çakışmayla düşerse
	// set-option çalışmaz ve başkasının oturumu yanlışlıkla işaretlenmez.
	argumanlar := append([]string{"new-session", "-d", "-s", ad}, boyut...)
	argumanlar = append(argumanlar, ";", "set-option", "-t", "="+ad+":", "@yaver", "1")

	for deneme := 1; ; deneme++ {
		_, stderr, err := y.tmuxKomutOrtamla(ctx, tmuxYolu, ortam, argumanlar...)
		if err == nil {
			return nil
		}
		if oturumVarMi(stderr) {
			return ErrOturumVar
		}
		if !acilisHatasiGeciciMi(stderr) || deneme == enCokAcmaDenemesi {
			return err
		}
		select {
		case <-ctx.Done():
			return baglamHatasi(ctx.Err())
		case <-time.After(acmaDenemeArasi):
		}
	}
}

// Bitir, Yaver'in açtığı oturumu sonlandırır. Oturum yoksa ErrOturumYok,
// Yaver tarafından açılmamışsa ErrBizimDegil döner.
func (y *Yonetici) Bitir(ctx context.Context, ad string) error {
	if !AdGecerli(ad) {
		return ErrAdGecersiz
	}
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return ErrTmuxYok
	}

	if _, err := y.bizimki(ctx, tmuxYolu, ad); err != nil {
		return err
	}

	_, stderr, err := y.tmuxKomut(ctx, tmuxYolu, "kill-session", "-t", "="+ad)
	if err != nil {
		if oturumYokMu(stderr) || sunucuYokMu(stderr) {
			return ErrOturumYok
		}
		return err
	}
	return nil
}

// AdDegistir, Yaver'in açtığı oturumun adını değiştirir ve kimliğini döndürür. İçinde çalışanlar
// ve o an bağlı olanlar etkilenmez. Yeni ad kullanılıyorsa ErrOturumVar döner.
func (y *Yonetici) AdDegistir(ctx context.Context, ad, yeni string) (kimlik string, err error) {
	if !AdGecerli(ad) || !AdGecerli(yeni) {
		return "", ErrAdGecersiz
	}
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return "", ErrTmuxYok
	}
	o, err := y.bizimki(ctx, tmuxYolu, ad)
	if err != nil || ad == yeni {
		return o.Kimlik, err
	}

	_, stderr, err := y.tmuxKomut(ctx, tmuxYolu, "rename-session", "-t", "="+ad, yeni)
	switch {
	case err == nil:
		return o.Kimlik, nil
	case oturumVarMi(stderr):
		return "", ErrOturumVar
	case oturumYokMu(stderr) || sunucuYokMu(stderr):
		return "", ErrOturumYok
	default:
		return "", err
	}
}

// bizimki, adı verilen oturumu yalnızca Yaver açtıysa döndürür.
func (y *Yonetici) bizimki(ctx context.Context, tmuxYolu, ad string) (OturumBilgisi, error) {
	o, err := y.bul(ctx, tmuxYolu, ad)
	if err == nil && !o.Bizim {
		return OturumBilgisi{}, ErrBizimDegil
	}
	return o, err
}

func (y *Yonetici) bul(ctx context.Context, tmuxYolu, ad string) (OturumBilgisi, error) {
	oturumlar, err := y.listele(ctx, tmuxYolu)
	if err != nil {
		return OturumBilgisi{}, err
	}
	sira := slices.IndexFunc(oturumlar, func(o OturumBilgisi) bool { return o.Ad == ad })
	if sira < 0 {
		return OturumBilgisi{}, ErrOturumYok
	}
	return oturumlar[sira], nil
}

// FareAc, yalnızca kimliği verilen tmux oturumunda fare desteğini etkinleştirir. Oturum adıyla
// aranmaz: telefon bağlıyken adı değişmiş olabilir.
func (y *Yonetici) FareAc(ctx context.Context, kimlik string) error {
	tmuxYolu, ok := y.tmuxYolunuBul()
	if !ok {
		return ErrTmuxYok
	}
	no, _, _ := strings.Cut(kimlik, "-")
	if _, err := strconv.ParseUint(no, 10, 32); err != nil {
		return ErrOturumYok
	}
	// set-option oturum hedefinde sondaki iki noktayı gerektirir ($3:).
	_, stderr, err := y.tmuxKomut(ctx, tmuxYolu, "set-option", "-t", "$"+no+":", "mouse", "on")
	if err != nil {
		if oturumYokMu(stderr) || sunucuYokMu(stderr) {
			return ErrOturumYok
		}
		return err
	}
	return nil
}

func (y *Yonetici) tmuxArgumanlari(altKomut ...string) []string {
	argumanlar := make([]string, 0, 5+len(altKomut))
	if y.soketAdi != "" {
		argumanlar = append(argumanlar, "-L", y.soketAdi)
	}
	if y.ayarDosyasi != "" {
		argumanlar = append(argumanlar, "-f", y.ayarDosyasi)
	}
	argumanlar = append(argumanlar, "-u")
	argumanlar = append(argumanlar, altKomut...)
	return argumanlar
}

func (y *Yonetici) tmuxKomut(ctx context.Context, tmuxYolu string, altKomut ...string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", baglamHatasi(err)
	}

	ortam, _ := y.ortamVeKabukHazirla(ctx)
	return y.tmuxKomutOrtamla(ctx, tmuxYolu, ortam, altKomut...)
}

func (y *Yonetici) tmuxKomutOrtamla(ctx context.Context, tmuxYolu string, ortam []string, altKomut ...string) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", baglamHatasi(err)
	}

	komutCtx, iptal := context.WithTimeout(ctx, y.komutSuresi)
	defer iptal()

	cmd := exec.CommandContext(komutCtx, tmuxYolu, y.tmuxArgumanlari(altKomut...)...)
	cmd.Env = ortam
	cmd.Dir = calismaDizini(ortam)
	cmd.Stdin = nil
	// Komut kendi süreç grubunda başlatılır; iptal veya zaman aşımında
	// torun süreçlerle birlikte bütün grup sonlandırılabilir.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = komutBeklemeSuresi
	cmd.Cancel = func() error { return grubuOldur(cmd) }

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", "", baglamHatasi(ctxErr)
		}
		if komutErr := komutCtx.Err(); komutErr != nil {
			return "", "", baglamHatasi(komutErr)
		}
		var cikisHatasi *exec.ExitError
		if errors.As(err, &cikisHatasi) {
			return "", stderr.String(), fmt.Errorf("tmux komutu başarısız oldu (çıkış kodu %d)", cikisHatasi.ExitCode())
		}
		return "", "", errors.New("tmux komutu çalıştırılamadı")
	}
	return stdout.String(), stderr.String(), nil
}

// grubuOldur, yalnızca alt süreci değil bütün grubunu öldürür: komut bir
// sarmalayıcıysa asıl iş torunda sürer ve boruları açık tutar.
func grubuOldur(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return nil
}

func baglamHatasi(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("terminal işlemi zaman aşımına uğradı: %w", context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("terminal işlemi iptal edildi: %w", context.Canceled)
	}
	return fmt.Errorf("terminal işlemi tamamlanamadı: %w", err)
}

func listeleCiktiCoz(cikti string) []OturumBilgisi {
	oturumlar := make([]OturumBilgisi, 0)
	for _, ham := range strings.Split(cikti, "\n") {
		satir := strings.TrimSuffix(ham, "\r")
		if satir == "" {
			continue
		}
		no, satir, _ := strings.Cut(satir, "|")
		parcalar := strings.SplitN(satir, "|", 6)
		if len(parcalar) != 6 {
			continue
		}
		olusturmaSn, err := strconv.ParseInt(parcalar[0], 10, 64)
		if err != nil {
			continue
		}
		bagli, err := strconv.Atoi(parcalar[1])
		if err != nil {
			continue
		}
		pencere, err := strconv.Atoi(parcalar[2])
		if err != nil {
			continue
		}
		hareketSn, err := strconv.ParseInt(parcalar[3], 10, 64)
		if err != nil {
			continue
		}
		ad := parcalar[5]
		if !AdGecerli(ad) {
			continue
		}
		oturumlar = append(oturumlar, OturumBilgisi{
			Ad:        ad,
			Kimlik:    strings.TrimPrefix(no, "$") + "-" + parcalar[0],
			Olusturma: time.Unix(olusturmaSn, 0).UTC(),
			Bagli:     bagli,
			Bizim:     parcalar[4] == "1",
			Pencere:   pencere,
			Hareket:   time.Unix(hareketSn, 0).UTC(),
		})
	}
	return oturumlar
}

func sunucuYokMu(stderr string) bool {
	if strings.Contains(stderr, "no server running on ") {
		return true
	}
	if strings.Contains(stderr, "error connecting to ") &&
		(strings.Contains(stderr, "(No such file or directory)") ||
			strings.Contains(stderr, "(Connection refused)")) {
		return true
	}
	if strings.Contains(stderr, "server exited") ||
		strings.Contains(stderr, "lost server") {
		return true
	}
	return false
}

// acilisHatasiGeciciMi, oturum açılmadan düşen ve yeniden denenince geçen hataları
// tanır. Son oturumu biten sunucu kapanır; kullanıcı bir oturumu bitirip hemen
// yenisini açarsa istek kapanmakta olan sunucuya denk gelebilir. macOS da yoğun
// PTY trafiğinde yeni PTY vermeyi geçici olarak reddedebiliyor ("fork failed").
func acilisHatasiGeciciMi(stderr string) bool {
	return sunucuYokMu(stderr) || strings.Contains(stderr, "fork failed")
}

func oturumYokMu(stderr string) bool {
	return strings.Contains(stderr, "can't find session:") ||
		strings.Contains(stderr, "no such session:")
}

func oturumVarMi(stderr string) bool {
	return strings.Contains(stderr, "duplicate session:")
}
