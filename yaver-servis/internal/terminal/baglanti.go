package terminal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

var _ io.ReadWriteCloser = (*Baglanti)(nil)

// Baglanti, bir PTY üzerinden çalışan terminal sürecine okuma, yazma ve
// boyutlandırma erişimi sağlar.
type Baglanti struct {
	ana    *os.File
	cmd    *exec.Cmd
	pid    int
	kimlik string

	hupBekleme  time.Duration
	killBekleme time.Duration

	// kilit, Boyutla ile Close arasındaki yarışı önler.
	kilit  sync.Mutex
	kapali bool

	// surecKilit, sürecin toplanmasıyla gruba sinyal yollanmasını eşgüdümler;
	// toplandığı bilinen numaraya sinyali önler. cmd.Wait ile işaretlenme
	// arasındaki mikrosaniyelik aralık numaranın yeniden kullanılmasına
	// yetmeyecek kadar kısadır.
	surecKilit sync.Mutex
	toplandi   bool

	bitti chan struct{}

	kapatOnce sync.Once
	kapatErr  error
}

// Baglan, verilen ad ve başlangıç boyutuyla bir terminal bağlantısı açar.
// Makinede tmux varsa ilgili oturuma bağlanır (yoksa oluşturup işaretler);
// tmux yoksa doğrudan oturum kabuğu başlatır.
// Verilen ctx yalnızca kuruluş aşamasını sınırlar; bağlantı kurulduktan sonra
// ctx iptal edilse bile bağlantı kapanmaz.
func (y *Yonetici) Baglan(ctx context.Context, ad string, sutun, satir int) (*Baglanti, error) {
	if !AdGecerli(ad) {
		return nil, ErrAdGecersiz
	}
	if !BoyutGecerli(sutun, satir) {
		return nil, ErrBoyutGecersiz
	}
	if err := ctx.Err(); err != nil {
		return nil, baglamHatasi(err)
	}

	tmuxYolu, tmuxVar := y.tmuxYolunuBul()
	ortam, kabuk := y.ortamVeKabukHazirla(ctx)
	if err := ctx.Err(); err != nil {
		return nil, baglamHatasi(err)
	}

	if tmuxVar {
		err := y.oturumAc(ctx, tmuxYolu, ortam, ad, "-x", strconv.Itoa(sutun), "-y", strconv.Itoa(satir))
		if err != nil && !errors.Is(err, ErrOturumVar) {
			return nil, err
		}
		// Oturum açılır açılmaz bittiyse kimliksiz bağlanılır; bittiğini istemcinin çıkışı söyler.
		oturum, err := y.bul(ctx, tmuxYolu, ad)
		if err != nil && !errors.Is(err, ErrOturumYok) {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, baglamHatasi(err)
		}

		// İstemci ctx'e bağlanmaz; bağlantı ömrü Close veya sürecin çıkışıyla yönetilir.
		cmd := exec.Command(tmuxYolu, y.tmuxArgumanlari("new-session", "-A", "-s", ad)...)
		cmd.Env = ortam
		cmd.Dir = calismaDizini(ortam)
		b, err := y.ptyBaslat(cmd, sutun, satir)
		if err != nil {
			return nil, err
		}
		b.kimlik = oturum.Kimlik
		return b, nil
	}

	cmd := exec.Command(kabuk, "-l")
	cmd.Env = ortam
	cmd.Dir = calismaDizini(ortam)
	return y.ptyBaslat(cmd, sutun, satir)
}

func (y *Yonetici) ptyBaslat(cmd *exec.Cmd, sutun, satir int) (*Baglanti, error) {
	eskiAna, err := pty.StartWithSize(cmd, &pty.Winsize{
		Rows: uint16(satir),
		Cols: uint16(sutun),
	})
	if err != nil {
		return nil, errors.New("terminal süreci başlatılamadı")
	}

	ana, err := engelsizPTY(eskiAna)
	if err != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
		return nil, errors.New("terminal bağlantısı hazırlanamadı")
	}

	b := &Baglanti{
		ana:         ana,
		cmd:         cmd,
		pid:         cmd.Process.Pid,
		hupBekleme:  y.hupBekleme,
		killBekleme: y.killBekleme,
		bitti:       make(chan struct{}),
	}

	go func() {
		_ = b.cmd.Wait()
		b.surecKilit.Lock()
		b.toplandi = true
		b.surecKilit.Unlock()
		close(b.bitti)
	}()

	return b, nil
}

// engelsizPTY, creack/pty'nin bloklayan ana ucunu kqueue yoklayıcısına giren
// bloklamayan bir os.File ile değiştirir; böylece Close çağrısı bekleyen Read
// ve Write çağrılarını anında uyandırır.
func engelsizPTY(eski *os.File) (*os.File, error) {
	// ForkLock altında Dup + CloseOnExec yapılır; eşzamanlı başlayan başka bir
	// alt süreç bu ucu miras alırsa Close karşı uca kopma iletemez.
	syscall.ForkLock.RLock()
	yeniFD, err := syscall.Dup(int(eski.Fd()))
	if err == nil {
		syscall.CloseOnExec(yeniFD)
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		_ = eski.Close()
		return nil, err
	}
	_ = eski.Close()

	if err := syscall.SetNonblock(yeniFD, true); err != nil {
		_ = syscall.Close(yeniFD)
		return nil, err
	}

	yeni := os.NewFile(uintptr(yeniFD), "ptmx")
	if yeni == nil {
		_ = syscall.Close(yeniFD)
		return nil, errors.New("pty açılamadı")
	}
	// Yoklayıcıya gerçekten girdiğini doğrular; girmediyse ErrNoDeadline döner.
	if err := yeni.SetDeadline(time.Time{}); err != nil {
		_ = yeni.Close()
		return nil, err
	}
	return yeni, nil
}

// Kimlik, bağlanılan tmux oturumunun kimliğidir (OturumBilgisi.Kimlik); tmux'suz kipte boştur.
func (b *Baglanti) Kimlik() string { return b.kimlik }

// Read, terminalden gelen baytları okur. Karşı uç kapandığında io.EOF,
// bağlantı kapatıldığında os.ErrClosed sarılı hata döner.
func (b *Baglanti) Read(p []byte) (int, error) {
	n, err := b.ana.Read(p)
	if err != nil {
		// Linux'ta karşı uç kapanınca okuma EIO verir; akış sonu olarak io.EOF döndürülür.
		if errors.Is(err, syscall.EIO) || errors.Is(err, io.EOF) {
			return n, io.EOF
		}
		if errors.Is(err, os.ErrClosed) {
			return n, fmt.Errorf("terminal bağlantısı kapalı: %w", os.ErrClosed)
		}
		return n, errors.New("terminalden okunamadı")
	}
	return n, nil
}

// Write, verilen baytları terminale yazar.
func (b *Baglanti) Write(p []byte) (int, error) {
	n, err := b.ana.Write(p)
	if err != nil {
		if errors.Is(err, os.ErrClosed) {
			return n, fmt.Errorf("terminal bağlantısı kapalı: %w", os.ErrClosed)
		}
		if errors.Is(err, syscall.EIO) || errors.Is(err, syscall.EPIPE) {
			return n, io.EOF
		}
		return n, errors.New("terminale yazılamadı")
	}
	return n, nil
}

// Boyutla, PTY pencere boyutunu sütun ve satır olarak günceller.
// Sınır dışı değerlerde ErrBoyutGecersiz, kapanmış bağlantıda os.ErrClosed (sarılı) döner.
func (b *Baglanti) Boyutla(sutun, satir int) error {
	if !BoyutGecerli(sutun, satir) {
		return ErrBoyutGecersiz
	}
	b.kilit.Lock()
	defer b.kilit.Unlock()
	if b.kapali {
		return fmt.Errorf("terminal bağlantısı kapalı: %w", os.ErrClosed)
	}

	// pty.Setsize içeride f.Fd() ile tanıtıcı numarasını sayaç artırmadan alır;
	// Close aynı anda kapatırsa numara başka bir dosyaya geçmiş olabilir, bu yüzden
	// ikisi aynı kilidi kullanır.
	if err := pty.Setsize(b.ana, &pty.Winsize{
		Rows: uint16(satir),
		Cols: uint16(sutun),
	}); err != nil {
		if errors.Is(err, os.ErrClosed) {
			return fmt.Errorf("terminal bağlantısı kapalı: %w", os.ErrClosed)
		}
		return errors.New("terminal boyutu değiştirilemedi")
	}
	return nil
}

// Close, PTY ana ucunu kapatır ve alt sürecin toplanmasını bekler.
// tmux kipinde yalnızca istemci kapanır; tmux oturumu ve içindeki süreçler yaşamayı sürdürür.
// Birden çok kez ve eşzamanlı çağrılabilir; hepsi kapanış tamamlanınca aynı sonucu döner.
func (b *Baglanti) Close() error {
	b.kapatOnce.Do(func() {
		b.kapatErr = b.kapat()
	})
	return b.kapatErr
}

func (b *Baglanti) kapat() error {
	b.kilit.Lock()
	b.kapali = true
	kapatErr := b.ana.Close()
	b.kilit.Unlock()

	if !b.bitmesiniBekle(b.hupBekleme) {
		b.grubaSinyal(syscall.SIGHUP)
		if !b.bitmesiniBekle(b.killBekleme) {
			b.grubaSinyal(syscall.SIGKILL)
			<-b.bitti
		}
	}

	if kapatErr != nil && !errors.Is(kapatErr, os.ErrClosed) {
		return errors.New("terminal bağlantısı kapatılamadı")
	}
	return nil
}

func (b *Baglanti) bitmesiniBekle(sure time.Duration) bool {
	select {
	case <-b.bitti:
		return true
	default:
	}
	zamanlayici := time.NewTimer(sure)
	defer zamanlayici.Stop()
	select {
	case <-b.bitti:
		return true
	case <-zamanlayici.C:
		return false
	}
}

func (b *Baglanti) grubaSinyal(sinyal syscall.Signal) {
	b.surecKilit.Lock()
	defer b.surecKilit.Unlock()
	if b.toplandi {
		return
	}
	_ = syscall.Kill(-b.pid, sinyal)
}

// Bitti, alt süreç sonlanıp toplandığında kapanan kanalı döndürür.
// Çıkan bir sürecin son çıktısı ~600 ms boyunca okunmayı bekleyebileceğinden
// çağıran Read çağrısını hata dönene dek sürdürmeli, Bitti kapandı diye
// okumayı yarıda kesmemelidir.
func (b *Baglanti) Bitti() <-chan struct{} {
	return b.bitti
}
