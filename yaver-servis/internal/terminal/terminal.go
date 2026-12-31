// Package terminal, PTY ve tmux üzerinden yerel terminal oturumlarını yönetir.
// Makinede tmux varsa bağlantı koptuğunda yaşamayı sürdüren kalıcı tmux
// oturumlarına bağlanır; tmux yoksa doğrudan bir oturum kabuğu başlatır.
package terminal

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Paket düzeyinde errors.Is ile denetlenebilen hatalar.
var (
	// ErrAdGecersiz, oturum adı izin verilen biçime uymadığında döner.
	ErrAdGecersiz = errors.New("oturum adı geçersiz")
	// ErrOturumYok, hedeflenen tmux oturumu bulunamadığında döner.
	ErrOturumYok = errors.New("oturum bulunamadı")
	// ErrOturumVar, aynı adla bir tmux oturumu zaten varken oluşturma istendiğinde döner.
	ErrOturumVar = errors.New("oturum zaten var")
	// ErrTmuxYok, makinede çalıştırılabilir bir tmux ikilisi bulunamadığında döner.
	ErrTmuxYok = errors.New("tmux kurulu değil")
	// ErrBizimDegil, Yaver tarafından açılmamış bir oturumu bitirme istendiğinde döner.
	ErrBizimDegil = errors.New("oturum Yaver tarafından açılmadı")
	// ErrBoyutGecersiz, sütun veya satır değeri geçerli aralığın (1..1000) dışında olduğunda döner.
	ErrBoyutGecersiz = errors.New("terminal boyutu geçersiz")
)

const (
	varsayilanKomutSuresi = 5 * time.Second
	varsayilanHupBekleme  = 500 * time.Millisecond
	varsayilanKillBekleme = 500 * time.Millisecond

	enKucukBoyut = 1
	enBuyukBoyut = 1000
	enUzunAd     = 32
)

// varsayilanTmuxAdaylari, menü çubuğu uygulaması kabuğun PATH değişkenini
// miras almadığı için PATH'ten önce denetlenen sabit konumları belirtir.
var varsayilanTmuxAdaylari = []string{
	"/opt/homebrew/bin/tmux",
	"/usr/local/bin/tmux",
}

// AdGecerli, oturum adının ^[A-Za-z0-9_-]{1,32}$ kuralına uyduğunu ve "-" ile
// başlamadığını doğrular. Tireyle başlayan adlar tmux seçenekleriyle karışmaması
// için reddedilir.
func AdGecerli(ad string) bool {
	if len(ad) == 0 || len(ad) > enUzunAd {
		return false
	}
	if ad[0] == '-' {
		return false
	}
	for i := 0; i < len(ad); i++ {
		c := ad[i]
		gecerli := (c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-'
		if !gecerli {
			return false
		}
	}
	return true
}

// BoyutGecerli, sütun ve satır sayısının Baglan ile Boyutla'nın kabul ettiği aralıkta
// (1..1000) olduğunu doğrular.
func BoyutGecerli(sutun, satir int) bool {
	return sutun >= enKucukBoyut && sutun <= enBuyukBoyut &&
		satir >= enKucukBoyut && satir <= enBuyukBoyut
}

// OturumBilgisi, tek bir tmux oturumunun özet durumunu taşır.
type OturumBilgisi struct {
	Ad string `json:"ad"`
	// Kimlik, ad değişse de aynı kalır. tmux'un verdiği numara sunucu yeniden başlayınca baştan
	// sayılır; açılış anıyla birlikte, biten oturumun kimliği yenisine geçmez.
	Kimlik    string    `json:"kimlik,omitempty"`
	Olusturma time.Time `json:"olusturma"`
	Bagli     int       `json:"bagli"`
	Bizim     bool      `json:"bizim"`
	Pencere   int       `json:"pencere"`
	// Hareket, oturumda en son ne zaman bir şey olduğudur.
	Hareket time.Time `json:"hareket,omitzero"`
}

// Secenek, Yeni ile oluşturulan Yonetici'nin yapılandırmasını belirler.
type Secenek func(*Yonetici)

// TmuxYolu, kullanılacak tmux ikilisinin yolunu açıkça verir.
// Bu seçenek verildiğinde varsayılan konumlarda veya PATH'te arama yapılmaz;
// verilen dosya yoksa ya da çalıştırılamıyorsa yönetici tmux'suz kipte çalışır.
func TmuxYolu(yol string) Secenek {
	return func(y *Yonetici) {
		y.tmuxYolu = yol
		y.tmuxYoluVerildi = true
	}
}

// SoketAdi, tmux çağrılarında kullanılacak -L soket adını belirler.
// Boş bırakılırsa -L seçeneği verilmez ve varsayılan sunucu kullanılır.
func SoketAdi(ad string) Secenek {
	return func(y *Yonetici) {
		y.soketAdi = ad
	}
}

// AyarDosyasi, tmux çağrılarında kullanılacak -f yapılandırma dosyasını belirler.
// Boş bırakılırsa -f seçeneği verilmez.
func AyarDosyasi(yol string) Secenek {
	return func(y *Yonetici) {
		y.ayarDosyasi = yol
	}
}

// KabukYolu, tmux'suz kipte ve ortamın SHELL değerinde kullanılacak kabuğu belirler.
func KabukYolu(yol string) Secenek {
	return func(y *Yonetici) {
		y.kabukYolu = yol
	}
}

// OrtamKurucu, alt süreçlere verilecek ortamın tamamını kuran işlevi belirler.
// Verilmezse yalnızca gerekli değişkenleri içeren varsayılan kurucu kullanılır.
func OrtamKurucu(kur func() []string) Secenek {
	return func(y *Yonetici) {
		y.ortamKurucu = kur
	}
}

// KomutSuresi, tmux yönetim komutları için zaman aşımını belirler.
// Sıfır veya negatif değerler yok sayılır; varsayılan 5 saniyedir.
func KomutSuresi(sure time.Duration) Secenek {
	return func(y *Yonetici) {
		if sure > 0 {
			y.komutSuresi = sure
		}
	}
}

// kapanisSureleri, sınamalarda HUP ve KILL bekleme sürelerini kısaltmak için
// yalnızca paket içinde kullanılır.
func kapanisSureleri(hup, kill time.Duration) Secenek {
	return func(y *Yonetici) {
		if hup > 0 {
			y.hupBekleme = hup
		}
		if kill > 0 {
			y.killBekleme = kill
		}
	}
}

// Yonetici, terminal oturumlarını listeler, yönetir ve PTY bağlantısı açar.
// Kurulduktan sonra durumu değişmez; eşzamanlı çağrılarda güvenle kullanılabilir.
type Yonetici struct {
	tmuxYolu        string
	tmuxYoluVerildi bool
	soketAdi        string
	ayarDosyasi     string
	kabukYolu       string
	ortamKurucu     func() []string
	komutSuresi     time.Duration
	hupBekleme      time.Duration
	killBekleme     time.Duration
	psYolu          string
}

// Yeni, verilen seçeneklerle yeni bir Yonetici oluşturur.
func Yeni(secenekler ...Secenek) *Yonetici {
	y := &Yonetici{
		komutSuresi: varsayilanKomutSuresi,
		hupBekleme:  varsayilanHupBekleme,
		killBekleme: varsayilanKillBekleme,
		psYolu:      varsayilanPsYolu,
	}
	for _, secenek := range secenekler {
		if secenek != nil {
			secenek(y)
		}
	}
	return y
}

// TmuxVar, şu anda kullanılabilir bir tmux ikilisinin bulunup bulunmadığını bildirir.
// Sonuç önbelleğe alınmaz; servis çalışırken kurulan tmux bir sonraki çağrıda görülür.
func (y *Yonetici) TmuxVar() bool {
	_, ok := y.tmuxYolunuBul()
	return ok
}

// TmuxYolu, şu anda kullanılacak tmux ikilisinin mutlak yolunu döndürür; tmux yoksa boştur.
// Mac'teki terminalde oturumu açan uygulama aynı ikiliyi kullanmalıdır: başka sürüm bir
// tmux, çalışan sunucuya bağlanamayabilir.
func (y *Yonetici) TmuxYolu() string {
	yol, ok := y.tmuxYolunuBul()
	if !ok {
		return ""
	}
	mutlak, err := filepath.Abs(yol)
	if err != nil {
		return ""
	}
	return mutlak
}

func (y *Yonetici) tmuxYolunuBul() (string, bool) {
	if y.tmuxYoluVerildi {
		if y.tmuxYolu == "" || !calistirilabilirDosyaMi(y.tmuxYolu, os.Stat) {
			return "", false
		}
		return y.tmuxYolu, true
	}
	return tmuxBul(varsayilanTmuxAdaylari, os.Stat, exec.LookPath)
}

func tmuxBul(adaylar []string, stat func(string) (fs.FileInfo, error), lookPath func(string) (string, error)) (string, bool) {
	for _, aday := range adaylar {
		if calistirilabilirDosyaMi(aday, stat) {
			return aday, true
		}
	}
	if lookPath != nil {
		if bulunan, err := lookPath("tmux"); err == nil && calistirilabilirDosyaMi(bulunan, stat) {
			return bulunan, true
		}
	}
	return "", false
}

func calistirilabilirDosyaMi(yol string, stat func(string) (fs.FileInfo, error)) bool {
	if yol == "" {
		return false
	}
	bilgi, err := stat(yol)
	if err != nil {
		return false
	}
	// os.Stat simgesel bağları izler; hedef normal dosya ve çalıştırılabilir olmalıdır.
	return bilgi.Mode().IsRegular() && bilgi.Mode()&0o111 != 0
}
