// Package tailnet, yerel Tailscale durumunu okur ve tailscale serve alt
// sürecini ön planda güvenli biçimde yönetir.
package tailnet

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Paket düzeyinde errors.Is ile denetlenebilen hatalar.
var (
	// ErrCLIYok, makinede çalıştırılabilir bir Tailscale komut satırı ikilisi bulunamadığında döner.
	ErrCLIYok = errors.New("Tailscale komut satırı aracı bulunamadı")
	// ErrCalismiyor, Tailscale kapalıysa ya da oturum açılmamışsa döner.
	ErrCalismiyor = errors.New("Tailscale çalışmıyor veya oturum açılmamış")
	// ErrEtiketli, bu cihaz bir kişiye değil etiketlere (tag) bağlı olduğunda döner.
	ErrEtiketli = errors.New("Etiketli Tailscale cihazlarında erişim açılamaz")
	// ErrKapiDolu, seçili HTTPS kapısı başka bir serve yapılandırmasınca kullanıldığında döner.
	ErrKapiDolu = errors.New("HTTPS kapısını başka bir Tailscale serve ayarı kullanıyor")
	// ErrServeZatenAcik, etkin veya açılmakta olan bir serve oturumu varken tekrar açılmak istendiğinde döner.
	ErrServeZatenAcik = errors.New("Tailscale serve zaten açık veya açılıyor")
	// ErrServeKapatildi, açılış sürerken ServeKapat çağrıldığında döner.
	ErrServeKapatildi = errors.New("Tailscale serve açılışı kapatma isteğiyle iptal edildi")
	// ErrOnayGerekli, tailnet üzerinde serve yetkisi için onay bağlantısı verilip süreç sonlandığında döner.
	ErrOnayGerekli = errors.New("Tailscale serve için tailnet onayı gerekiyor")
	// ErrErkenCikti, serve etkinleşmeden alt süreç sonlandığında döner.
	ErrErkenCikti = errors.New("Tailscale serve açılmadan sonlandı")
	// ErrZamanAsimi, bir Tailscale işlemi belirlenen sürede tamamlanamadığında döner.
	ErrZamanAsimi = errors.New("Tailscale işlemi zaman aşımına uğradı")
	// ErrBaskaServis, artık süreç dosyasındaki sürecin sahibi hâlâ yaşadığında döner.
	ErrBaskaServis = errors.New("serve süreci çalışan başka bir servis örneğine ait")

	errKlasorYok          = errors.New("serve süreç dosyası için klasör verilmemiş")
	errBeklenmedikKapanis = errors.New("Tailscale serve beklenmedik biçimde kapandı")
)

// varsayilanCLIAdaylari, macOS'ta Tailscale ikilisini arama sırasıdır.
// /usr/local/bin/tailscale pek çok kurulumda exec kullanmayan bir sh sarmalayıcısıdır;
// sarmalayıcı öldürülünce asıl süreç yaşayıp kapıyı açık bırakabildiği için
// doğrudan uygulama paketi ikilisi önce tercih edilir.
var varsayilanCLIAdaylari = []string{
	"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
	"/opt/homebrew/bin/tailscale",
	"/usr/local/bin/tailscale",
}

// Calistirici, dış komut çalıştırma ve süreç yönetimi işlemlerini soyutlar.
type Calistirici interface {
	// Calistir kısa süren bir komutu çalıştırır; çıkış kodu sıfır değilse *KomutHatasi döner.
	Calistir(ctx context.Context, yol string, argumanlar ...string) (stdout []byte, err error)
	// Baslat uzun süren bir komutu ön planda başlatır.
	Baslat(yol string, argumanlar ...string) (Surec, error)
	// SinyalYolla başka bir çalışmadan kalmış tek bir süreç numarasına sinyal yollar.
	SinyalYolla(pid int, sinyal syscall.Signal) error
}

// Surec, ön planda çalışan bir alt süreci temsil eder.
type Surec interface {
	// Pid sürecin numarasını döndürür.
	Pid() int
	// Stdout sürecin standart çıktı akışını döndürür.
	Stdout() io.Reader
	// Stderr sürecin standart hata akışını döndürür.
	Stderr() io.Reader
	// Bekle, her iki akış da EOF olduktan sonra tam bir kez çağrılır ve süreci toplar.
	Bekle() error
	// Sinyal, sürecin bütün süreç grubuna belirtilen sinyali yollar.
	Sinyal(sinyal syscall.Signal) error
}

// KomutHatasi, sıfırdan farklı çıkış koduyla sonlanan bir dış komutu bildirir.
type KomutHatasi struct {
	Kod    int
	Stderr string
	Err    error
}

// Error, komut hatasını okunaklı biçimde metne çevirir.
func (k *KomutHatasi) Error() string {
	if k.Stderr != "" {
		return fmt.Sprintf("komut %d çıkış koduyla başarısız oldu: %s", k.Kod, k.Stderr)
	}
	return fmt.Sprintf("komut %d çıkış koduyla başarısız oldu", k.Kod)
}

// Unwrap, alttaki sistem veya yürütme hatasını döndürür.
func (k *KomutHatasi) Unwrap() error {
	return k.Err
}

// CLIBul, makinede çalıştırılabilir ilk Tailscale komut satırı ikilisinin yolunu döndürür.
// Bulunamazsa ErrCLIYok döner.
func CLIBul() (yol string, err error) {
	return cliBul(varsayilanCLIAdaylari, os.Stat)
}

func cliBul(adaylar []string, bilgi func(string) (fs.FileInfo, error)) (string, error) {
	for _, aday := range adaylar {
		fi, err := bilgi(aday)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			continue
		}
		if fi.Mode()&0o111 == 0 {
			continue
		}
		return aday, nil
	}
	return "", ErrCLIYok
}

const komutBeklemeGecikmesi = 500 * time.Millisecond

type gercekCalistirici struct{}

// komutOrtami, dış komutlara gereken ortam değişkenlerini ekler.
// TAILSCALE_BE_CLI=true: Uygulama paketindeki ikili hem GUI hem CLI'dır; menü çubuğu
// uygulamasının altında TERM/SHLVL olmadığı için bu değişken olmadan kendini GUI sanıp çalışmaz.
// LC_ALL=C ve TZ=UTC: ps çıktısındaki tarih biçimini yerel ayarlardan bağımsız ve ayrıştırılabilir tutar.
func komutOrtami() []string {
	return append(os.Environ(),
		"TAILSCALE_BE_CLI=true",
		"LC_ALL=C",
		"TZ=UTC",
	)
}

func (gercekCalistirici) Calistir(ctx context.Context, yol string, argumanlar ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, yol, argumanlar...)
	cmd.Env = komutOrtami()
	cmd.Stdin = nil
	// Her komut kendi süreç grubunda başlar; böylece CLI bir sarmalayıcıysa
	// ya da torun süreç açtıysa iptal/zaman aşımında bütün grup öldürülebilir.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = komutBeklemeGecikmesi
	cmd.Cancel = func() error {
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

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		var cikisHatasi *exec.ExitError
		if errors.As(err, &cikisHatasi) {
			return nil, &KomutHatasi{
				Kod:    cikisHatasi.ExitCode(),
				Stderr: strings.TrimSpace(stderr.String()),
				Err:    cikisHatasi,
			}
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

func (gercekCalistirici) Baslat(yol string, argumanlar ...string) (Surec, error) {
	cmd := exec.Command(yol, argumanlar...)
	cmd.Env = komutOrtami()
	cmd.Stdin = nil
	// Kendi süreç grubunda başlatılır; kapatma sinyali sarmalayıcıyla birlikte asıl sürece de ulaşır.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &gercekSurec{
		cmd:    cmd,
		pid:    cmd.Process.Pid,
		stdout: stdout,
		stderr: stderr,
	}, nil
}

func (gercekCalistirici) SinyalYolla(pid int, sinyal syscall.Signal) error {
	// pid <= 1 için kill çağrısı süreç grubuna veya bütün sistem süreçlerine gidebileceğinden engellenir.
	if pid <= 1 {
		return fmt.Errorf("geçersiz süreç numarası: %d", pid)
	}
	if err := syscall.Kill(pid, sinyal); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return nil
}

type gercekSurec struct {
	cmd    *exec.Cmd
	pid    int
	stdout io.ReadCloser
	stderr io.ReadCloser

	kilit              sync.Mutex
	toplanmayaBaslandi bool
}

func (s *gercekSurec) Pid() int {
	return s.pid
}

func (s *gercekSurec) Stdout() io.Reader {
	return s.stdout
}

func (s *gercekSurec) Stderr() io.Reader {
	return s.stderr
}

func (s *gercekSurec) Bekle() error {
	// Süreç toplanmaya başladığı andan itibaren gruba sinyal gönderilmez;
	// aksi hâlde işletim sistemi aynı numarayı yeni bir sürece atamış olabilir.
	s.kilit.Lock()
	s.toplanmayaBaslandi = true
	s.kilit.Unlock()

	err := s.cmd.Wait()
	if err != nil {
		var cikisHatasi *exec.ExitError
		if errors.As(err, &cikisHatasi) {
			return &KomutHatasi{
				Kod: cikisHatasi.ExitCode(),
				Err: cikisHatasi,
			}
		}
		return err
	}
	return nil
}

func (s *gercekSurec) Sinyal(sinyal syscall.Signal) error {
	s.kilit.Lock()
	if !s.toplanmayaBaslandi {
		// Kilit syscall.Kill boyunca tutulur; böylece Bekle aynı anda süreci
		// toplayıp grup numarasının başka bir sürece geçmesine yol açamaz.
		err := syscall.Kill(-s.pid, sinyal)
		s.kilit.Unlock()
		if err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
		return nil
	}
	s.kilit.Unlock()

	// Bekle başladıktan sonra grup numarasına sinyal yollanmaz; ancak süreç
	// akışlarını kapatıp yaşamayı sürdürüyorsa os.Process.Signal ile yalnızca
	// kendi sürecine yollanır (os paketi toplanmış süreci ayırt edip os.ErrProcessDone döner).
	if err := s.cmd.Process.Signal(sinyal); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	return nil
}
