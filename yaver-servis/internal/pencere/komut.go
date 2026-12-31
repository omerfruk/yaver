package pencere

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

const (
	komutBeklemeSuresi = 300 * time.Millisecond
	azamiCiktiBayti    = 4 << 20
)

var errCiktiBuyuk = errors.New("komutun çıktısı beklenenden büyük")

// calistir, komutun çıktısını hata dönse de verir: ps ve lsof bir süreç bittiyse 1 ile çıkar.
func (k *Kaynak) calistir(ctx context.Context, yol string, argumanlar ...string) (string, error) {
	ctx, iptal := context.WithTimeout(ctx, k.komutSuresi)
	defer iptal()
	komut := exec.CommandContext(ctx, yol, argumanlar...)
	// Claude Code yanıt verirken güncelleme aramasın, dışarıya istek atmasın.
	komut.Env = []string{
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8", "HOME=" + k.ev,
		"DISABLE_AUTOUPDATER=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	}
	komut.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	komut.WaitDelay = komutBeklemeSuresi
	komut.Cancel = func() error {
		if err := syscall.Kill(-komut.Process.Pid, syscall.SIGKILL); err != nil {
			return os.ErrProcessDone
		}
		return nil
	}
	cikti := &sinirli{}
	komut.Stdout = cikti
	err := komut.Run()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if cikti.tasti {
		return "", errCiktiBuyuk
	}
	return cikti.veri.String(), err
}

type sinirli struct {
	veri  bytes.Buffer
	tasti bool
}

func (s *sinirli) Write(p []byte) (int, error) {
	if s.veri.Len()+len(p) > azamiCiktiBayti {
		s.tasti = true
		return 0, errCiktiBuyuk
	}
	return s.veri.Write(p)
}

// Suz, başka bir Mac'ten gelen listeyi de gösterilebilir hâle getirir: tanınmayan satırları atar,
// metinleri kısaltır, sayıyı sınırlar. Dönen dilim nil değildir.
func Suz(pencereler []Pencere) []Pencere {
	suzulen := make([]Pencere, 0, min(len(pencereler), azamiPencere))
	gorulen := map[string]bool{}
	for _, p := range pencereler {
		if len(suzulen) == azamiPencere {
			break
		}
		if !Bizim(p.ID) || gorulen[p.ID] {
			continue
		}
		gorulen[p.ID] = true
		p.Program, p.Uygulama = ajan.TekSatir(p.Program, azamiAd), ajan.TekSatir(p.Uygulama, azamiAd)
		p.Ajan, p.Klasor = ajan.TekSatir(p.Ajan, azamiAd), ajan.TekSatir(p.Klasor, azamiAd)
		p.Baslik = ajan.TekSatir(p.Baslik, azamiBaslik)
		if !ajan.DurumTanindi(p.Durum) {
			p.Durum = ""
		}
		suzulen = append(suzulen, p)
	}
	return suzulen
}
