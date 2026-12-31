package pano

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

const komutBeklemeGecikmesi = 200 * time.Millisecond

var (
	errAracBaslatilamadi   = errors.New("pano aracı başlatılamadı")
	errAracCalistirilamadi = errors.New("pano aracı çalıştırılamadı")
	errAracSonlandi        = errors.New("pano aracı beklenmedik biçimde sonlandı")
	errCiktiTasti          = errors.New("pano çıktısı boyut sınırını aştı")
)

// gercekCalistir, verilen komutu kabuksuz olarak kendi süreç grubunda çalıştırır.
// Hata metinlerine dosya yolu, stderr ya da pano içeriği eklenmez.
func gercekCalistir(ctx context.Context, komut Komut) error {
	calismaCtx, calismaIptal := context.WithCancel(ctx)
	defer calismaIptal()

	cmd := exec.CommandContext(calismaCtx, komut.Yol, komut.Argumanlar...)
	// nil bırakılırsa exec servisin ortamını aktarır; boş dilimle sızıntı engellenir.
	if komut.Ortam != nil {
		cmd.Env = komut.Ortam
	} else {
		cmd.Env = []string{}
	}
	cmd.Stdin = komut.Girdi
	// stderr okunmaz; aracın hata çıktısı pano içeriği veya ortam bilgisi sızdırabilir.
	cmd.Stderr = nil
	// Kendi süreç grubunda başlatılır; zaman aşımı, iptal ya da çıktı taşmasında
	// torun süreçlerle birlikte bütün grup öldürülebilir.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Torun süreç standart çıktı borusunu açık tutsa bile Wait süresiz asılı kalmasın.
	cmd.WaitDelay = komutBeklemeGecikmesi
	cmd.Cancel = func() error {
		return surecGrubunuOldur(cmd)
	}

	var kesici *kesenYazici
	if komut.Cikti != nil {
		kesici = &kesenYazici{
			hedef: komut.Cikti,
			iptal: calismaIptal,
		}
		cmd.Stdout = kesici
	}

	if err := cmd.Start(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return baglamHatasi(ctxErr)
		}
		if errors.Is(err, fs.ErrNotExist) ||
			errors.Is(err, fs.ErrPermission) ||
			errors.Is(err, exec.ErrNotFound) {
			return ErrAracYok
		}
		return errAracBaslatilamadi
	}

	err := cmd.Wait()
	if kesici != nil {
		if yazmaHatasi := kesici.hataAl(); yazmaHatasi != nil {
			return yazmaHatasi
		}
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return baglamHatasi(ctxErr)
		}
		var cikisHatasi *exec.ExitError
		if errors.As(err, &cikisHatasi) {
			if kod := cikisHatasi.ExitCode(); kod > 0 {
				return fmt.Errorf("pano aracı başarısız oldu (çıkış kodu %d)", kod)
			}
			return errAracSonlandi
		}
		return errAracCalistirilamadi
	}
	return nil
}

// surecGrubunuOldur, yalnızca ana süreci değil bütün süreç grubunu SIGKILL ile sonlandırır.
func surecGrubunuOldur(cmd *exec.Cmd) error {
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
		return fmt.Errorf("pano işlemi zaman aşımına uğradı: %w", context.DeadlineExceeded)
	}
	if errors.Is(err, context.Canceled) {
		return fmt.Errorf("pano işlemi iptal edildi: %w", context.Canceled)
	}
	return err
}

// kesenYazici, hedef yazıcı hata döndüğünde süreci SIGPIPE beklemeksizin hemen
// iptal eder; SIGPIPE'ı yok sayan bir araç aksi hâlde zaman aşımına dek asılı kalır.
type kesenYazici struct {
	hedef io.Writer
	iptal context.CancelFunc

	kilit sync.Mutex
	hata  error
}

func (y *kesenYazici) Write(p []byte) (int, error) {
	n, err := y.hedef.Write(p)
	if err != nil {
		y.kilit.Lock()
		if y.hata == nil {
			y.hata = err
		}
		y.kilit.Unlock()
		y.iptal()
	}
	return n, err
}

func (y *kesenYazici) hataAl() error {
	y.kilit.Lock()
	defer y.kilit.Unlock()
	return y.hata
}

// sinirliYazici, çıktıyı azami bayt sınırına kadar bellekte toplar; sınır
// aşıldığında ek bellek ayırmadan hata döner.
type sinirliYazici struct {
	azami  int
	kilit  sync.Mutex
	tampon bytes.Buffer
	tasti  bool
}

func (y *sinirliYazici) Write(p []byte) (int, error) {
	y.kilit.Lock()
	defer y.kilit.Unlock()

	if y.tasti {
		return 0, errCiktiTasti
	}
	kalan := y.azami - y.tampon.Len()
	if len(p) > kalan {
		y.tasti = true
		return 0, errCiktiTasti
	}
	return y.tampon.Write(p)
}

func (y *sinirliYazici) tastiMi() bool {
	y.kilit.Lock()
	defer y.kilit.Unlock()
	return y.tasti
}

func (y *sinirliYazici) metin() string {
	y.kilit.Lock()
	defer y.kilit.Unlock()
	return y.tampon.String()
}
