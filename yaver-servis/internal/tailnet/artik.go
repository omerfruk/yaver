package tailnet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	pidDosyaAdi        = "serve.pid"
	azamiPidDosyaBayti = 64
	artikBaslangicPayi = 2 * time.Second
	psKomutYolu        = "/bin/ps"
)

func pidDosyasiYolu(klasor string) string {
	return filepath.Join(klasor, pidDosyaAdi)
}

func pidDosyasiYaz(klasor string, pid int) error {
	if err := os.MkdirAll(klasor, 0o700); err != nil {
		return err
	}

	// Atomik yazım için geçici dosya aynı klasörde açılıp yeniden adlandırılır.
	gecici, err := os.CreateTemp(klasor, "serve.pid.*")
	if err != nil {
		return err
	}
	geciciYol := gecici.Name()
	temizle := true
	defer func() {
		if temizle {
			_ = os.Remove(geciciYol)
		}
	}()

	if err := gecici.Chmod(0o600); err != nil {
		_ = gecici.Close()
		return err
	}
	if _, err := fmt.Fprintf(gecici, "%d\n", pid); err != nil {
		_ = gecici.Close()
		return err
	}
	if err := gecici.Close(); err != nil {
		return err
	}
	if err := os.Rename(geciciYol, pidDosyasiYolu(klasor)); err != nil {
		return err
	}
	temizle = false
	return nil
}

// pidDosyasiSil, yalnızca dosyadaki numara beklenenPid ile eşleşiyorsa dosyayı siler;
// başka bir servis örneğinin yazdığı kaydı silmemek için bu denetim zorunludur.
func pidDosyasiSil(klasor string, beklenenPid int) error {
	yol := pidDosyasiYolu(klasor)
	f, err := os.Open(yol)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	veri, okumaErr := io.ReadAll(io.LimitReader(f, azamiPidDosyaBayti))
	_ = f.Close()
	if okumaErr != nil {
		return okumaErr
	}

	okunan, err := strconv.Atoi(strings.TrimSpace(string(veri)))
	if err != nil || okunan != beklenenPid {
		return nil
	}
	if err := os.Remove(yol); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type psSatiri struct {
	pid       int
	ppid      int
	pgid      int
	uid       int
	baslangic time.Time
	komut     string
}

func psCiktisiniAyristir(cikti []byte) []psSatiri {
	hamSatirlar := strings.Split(string(cikti), "\n")
	sonuc := make([]psSatiri, 0, len(hamSatirlar))
	for _, ham := range hamSatirlar {
		s, ok := psSatiriAyristir(ham)
		if ok {
			sonuc = append(sonuc, s)
		}
	}
	return sonuc
}

func psSatiriAyristir(satir string) (psSatiri, bool) {
	satir = strings.TrimRight(satir, "\r")
	if strings.TrimSpace(satir) == "" {
		return psSatiri{}, false
	}

	var alanlar [9]string
	kalan := satir
	for idx := range alanlar {
		var ok bool
		alanlar[idx], kalan, ok = sonrakiSozcuk(kalan)
		if !ok {
			return psSatiri{}, false
		}
	}

	komut := strings.TrimLeft(kalan, " \t")
	if komut == "" {
		return psSatiri{}, false
	}

	pid, err := strconv.Atoi(alanlar[0])
	if err != nil || pid <= 0 {
		return psSatiri{}, false
	}
	ppid, err := strconv.Atoi(alanlar[1])
	if err != nil || ppid < 0 {
		return psSatiri{}, false
	}
	pgid, err := strconv.Atoi(alanlar[2])
	if err != nil || pgid < 0 {
		return psSatiri{}, false
	}
	uid, err := strconv.Atoi(alanlar[3])
	if err != nil || uid < 0 {
		return psSatiri{}, false
	}

	tarihMetni := alanlar[4] + " " + alanlar[5] + " " + alanlar[6] + " " + alanlar[7] + " " + alanlar[8]
	baslangic, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", tarihMetni, time.UTC)
	if err != nil {
		return psSatiri{}, false
	}

	return psSatiri{
		pid:       pid,
		ppid:      ppid,
		pgid:      pgid,
		uid:       uid,
		baslangic: baslangic,
		komut:     komut,
	}, true
}

func sonrakiSozcuk(s string) (string, string, bool) {
	s = strings.TrimLeft(s, " \t")
	if s == "" {
		return "", "", false
	}
	idx := strings.IndexAny(s, " \t")
	if idx < 0 {
		return s, "", true
	}
	return s[:idx], s[idx:], true
}

var izinliYorumlayicilar = []string{
	"/bin/sh",
	"/bin/bash",
	"/bin/zsh",
}

func bizimServeKomutuMu(komut string, cliYollari []string, kapi int) bool {
	if bizimServeKuyruguMu(komut, cliYollari, kapi) {
		return true
	}

	// Yalnızca bilinen kabuk yorumlayıcıları tek boşlukla kabul edilir;
	// başka araçların (ör. caffeinate) argümanları yanlışlıkla eşleşmez.
	for _, yorumlayici := range izinliYorumlayicilar {
		onEk := yorumlayici + " "
		if strings.HasPrefix(komut, onEk) && bizimServeKuyruguMu(komut[len(onEk):], cliYollari, kapi) {
			return true
		}
	}
	return false
}

func bizimServeKuyruguMu(komut string, cliYollari []string, kapi int) bool {
	sonekOnEk := fmt.Sprintf(" serve --https=%d http://127.0.0.1:", kapi)
	for _, yol := range cliYollari {
		if yol == "" {
			continue
		}
		onEk := yol + sonekOnEk
		if !strings.HasPrefix(komut, onEk) {
			continue
		}
		portMetni := komut[len(onEk):]
		if len(portMetni) < 1 || len(portMetni) > 5 {
			continue
		}
		hepsiRakam := true
		for idx := range len(portMetni) {
			if portMetni[idx] < '0' || portMetni[idx] > '9' {
				hepsiRakam = false
				break
			}
		}
		if hepsiRakam {
			return true
		}
	}
	return false
}

func (i *Istemci) bilinenCLIYollari() []string {
	yollar := make([]string, 0, len(i.cliAdaylari)+1)
	if i.cliYoluAyarli != "" {
		yollar = append(yollar, i.cliYoluAyarli)
	}
	yollar = append(yollar, i.cliAdaylari...)
	return yollar
}

func (i *Istemci) artiklariOku(dosyaPidi int, dosyaZamani time.Time) ([]psSatiri, error) {
	psCtx, iptal := context.WithTimeout(context.Background(), i.sureler.psKomutu)
	defer iptal()

	// -ww olmadan ps uzun komut satırlarını keser ve doğrulama yapılamaz.
	stdout, err := i.calistirici.Calistir(psCtx, psKomutYolu, "-axww", "-o", "pid=,ppid=,pgid=,uid=,lstart=,command=")
	if err != nil {
		return nil, fmt.Errorf("süreç listesi alınamadı: %w", err)
	}
	satirlar := psCiktisiniAyristir(stdout)
	if len(satirlar) == 0 {
		return nil, errors.New("süreç listesi ayrıştırılamadı")
	}

	beklenenUID := i.uidGetir()
	cliYollari := i.bilinenCLIYollari()
	var eslesenler []psSatiri
	for _, s := range satirlar {
		if s.pgid != dosyaPidi {
			continue
		}
		if s.uid != beklenenUID {
			continue
		}
		if !bizimServeKomutuMu(s.komut, cliYollari, i.kapi) {
			continue
		}
		// Süreç numarası yeniden kullanıldıysa yeni süreç dosyadan sonra başlamıştır.
		if s.baslangic.Sub(dosyaZamani) > artikBaslangicPayi {
			continue
		}
		eslesenler = append(eslesenler, s)
	}
	return eslesenler, nil
}

// ArtikTemizle, önceki bir çalışmadan sahipsiz kalmış tailscale serve süreçlerini
// doğrulayarak sonlandırır ve serve.pid dosyasını temizler.
func (i *Istemci) ArtikTemizle() error {
	i.kilit.Lock()
	if i.oturum != nil {
		i.kilit.Unlock()
		return errors.New("serve açıkken artık temizliği yapılamaz")
	}
	i.kilit.Unlock()

	if i.klasor == "" {
		return errKlasorYok
	}

	dosyaYolu := pidDosyasiYolu(i.klasor)
	f, err := os.Open(dosyaYolu)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("serve süreç dosyası okunamadı: %w", err)
	}
	bilgi, statErr := f.Stat()
	veri, okumaErr := io.ReadAll(io.LimitReader(f, azamiPidDosyaBayti))
	_ = f.Close()
	if statErr != nil {
		return fmt.Errorf("serve süreç dosyası bilgisi alınamadı: %w", statErr)
	}
	if okumaErr != nil {
		return fmt.Errorf("serve süreç dosyası okunamadı: %w", okumaErr)
	}

	dosyaPidi, err := strconv.Atoi(strings.TrimSpace(string(veri)))
	if err != nil || dosyaPidi <= 1 {
		// Geçersiz veya <= 1 numarada asla sinyal yollanmaz; yalnızca bozuk dosya silinir.
		if rmErr := os.Remove(dosyaYolu); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			return rmErr
		}
		return nil
	}

	dosyaZamani := bilgi.ModTime().UTC()
	eslesenler, err := i.artiklariOku(dosyaPidi, dosyaZamani)
	if err != nil {
		return err
	}

	if len(eslesenler) == 0 {
		return pidDosyasiSil(i.klasor, dosyaPidi)
	}

	oksuzVar := false
	for _, s := range eslesenler {
		if s.ppid == 1 {
			oksuzVar = true
			break
		}
	}
	if !oksuzVar {
		return ErrBaskaServis
	}

	// Yalnızca doğrulanmış tekil süreç numaralarına sinyal yollanır; gruptaki olası
	// yabancı süreçlere dokunulmaz.
	for _, s := range eslesenler {
		if err := i.sinyalYollaYoksayBitti(s.pid, syscall.SIGTERM); err != nil {
			return fmt.Errorf("artık serve sürecine SIGTERM gönderilemedi: %w", err)
		}
	}

	kalanlar, err := i.artikBitmesiniBekle(dosyaPidi, dosyaZamani, i.sureler.artikSigtermBekleme)
	if err != nil {
		return err
	}

	if len(kalanlar) > 0 {
		for _, s := range kalanlar {
			if err := i.sinyalYollaYoksayBitti(s.pid, syscall.SIGKILL); err != nil {
				return fmt.Errorf("artık serve sürecine SIGKILL gönderilemedi: %w", err)
			}
		}
		kalanlar, err = i.artikBitmesiniBekle(dosyaPidi, dosyaZamani, i.sureler.artikSigkillBekleme)
		if err != nil {
			return err
		}
		if len(kalanlar) > 0 {
			return errors.New("artık serve süreci sonlandırılamadı")
		}
	}

	if err := pidDosyasiSil(i.klasor, dosyaPidi); err != nil {
		return err
	}

	// Hemen ardından gelecek ServeAc'nin kapıyı dolu sanmaması için en iyi çaba beklenir.
	if cliYolu, err := i.cliYolu(); err == nil {
		_ = i.kapiKapanmasiniBekle(cliYolu, func(d hamServeDurumu) bool {
			return kapiDoluMu(d, i.kapi)
		})
	}
	return nil
}

func (i *Istemci) sinyalYollaYoksayBitti(pid int, sinyal syscall.Signal) error {
	err := i.calistirici.SinyalYolla(pid, sinyal)
	if err == nil || errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

func (i *Istemci) artikBitmesiniBekle(dosyaPidi int, dosyaZamani time.Time, sure time.Duration) ([]psSatiri, error) {
	sonZaman := time.Now().Add(sure)
	for {
		time.Sleep(i.sureler.artikYoklamaAraligi)
		kalanlar, err := i.artiklariOku(dosyaPidi, dosyaZamani)
		if err != nil {
			return nil, err
		}
		if len(kalanlar) == 0 {
			return nil, nil
		}
		if !time.Now().Before(sonZaman) {
			return kalanlar, nil
		}
	}
}
