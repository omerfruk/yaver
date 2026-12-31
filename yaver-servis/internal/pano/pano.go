// Package pano, macOS metin panosuna yazma ve panodan okuma işlemlerini sağlar.
// Paket yalnızca çağrıldığında çalışır; arka planda eşitleme ya da izleme yapmaz.
package pano

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// AzamiBoyut, panoya yazılabilecek ve panodan okunabilecek en büyük metin uzunluğudur (bayt).
const AzamiBoyut = 1 << 20

const (
	varsayilanKopyalaYolu  = "/usr/bin/pbcopy"
	varsayilanYapistirYolu = "/usr/bin/pbpaste"
	varsayilanPanoAdi      = "general"
	varsayilanZamanAsimi   = 3 * time.Second
)

// Paket düzeyinde errors.Is ile denetlenebilen hatalar.
var (
	// ErrCokBuyuk, metin ya da pano çıktısı AzamiBoyut sınırını aştığında döner.
	ErrCokBuyuk = errors.New("pano metni izin verilen boyut sınırını aşıyor")
	// ErrMetinDegil, girdi geçersiz UTF-8 ya da NUL baytı içerdiğinde veya pano çıktısı geçersiz UTF-8 olduğunda döner.
	ErrMetinDegil = errors.New("pano içeriği geçerli metin değil")
	// ErrBos, boş metin yazılmak istendiğinde ya da panoda metin bulunmadığında döner.
	ErrBos = errors.New("pano metni boş")
	// ErrAracYok, pano aracı bulunamadığında ya da çalıştırılamadığında döner.
	ErrAracYok = errors.New("pano aracı bulunamadı veya çalıştırılamıyor")

	// errGecersizPanoAdi, dışa açık olmayan sabit bir hatadır; araç tanımadığı
	// pano adıyla sessizce genel panoya düşebileceğinden çağrı önceden kesilir.
	errGecersizPanoAdi = errors.New("geçersiz pano adı")
)

// Komut, çalıştırıcıya verilen tek bir araç çağrısıdır.
type Komut struct {
	Yol        string
	Argumanlar []string  // Yol hariç
	Ortam      []string  // sürecin ortamının TAMAMI
	Girdi      io.Reader // nil olabilir
	Cikti      io.Writer // nil olabilir; Write hata dönerse çalıştırıcı süreci bitirir
}

// Calistirici, bir pano aracını verilen bağlam ve komut ayarlarıyla yürütür.
type Calistirici func(ctx context.Context, komut Komut) error

// Secenek, Yeni ile oluşturulan bir Pano örneğini yapılandırır.
type Secenek func(*Pano)

// CalistiriciIle, dış süreç başlatma işlevini değiştirir; nil verilirse yok sayılır.
func CalistiriciIle(c Calistirici) Secenek {
	return func(p *Pano) {
		if c != nil {
			p.calistir = c
		}
	}
}

// PanoAdi, kullanılacak macOS pano adını belirler (general, ruler, find, font).
// Varsayılan değer general'dır; liste dışı bir ad genel panoya düşürülmez,
// her Oku ve Yaz çağrısında araç çalıştırmadan hata döndürür.
func PanoAdi(ad string) Secenek {
	return func(p *Pano) {
		p.panoAdi = ad
	}
}

// ZamanAsimi, kilit beklemesi ve araç çalışması toplamının üst süresini belirler.
// Varsayılan değer 3 saniyedir; sıfır veya negatif değer yok sayılır.
func ZamanAsimi(sure time.Duration) Secenek {
	return func(p *Pano) {
		if sure > 0 {
			p.zamanAsimi = sure
		}
	}
}

// IkiliYollari, kopyalama ve yapıştırma araçlarının yollarını belirler.
// Varsayılan değerler /usr/bin/pbcopy ve /usr/bin/pbpaste'tir; boş bırakılan yol yok sayılır.
func IkiliYollari(kopyala, yapistir string) Secenek {
	return func(p *Pano) {
		if kopyala != "" {
			p.kopyalaYolu = kopyala
		}
		if yapistir != "" {
			p.yapistirYolu = yapistir
		}
	}
}

// Pano, macOS metin panosuyla sıralı ve güvenli biçimde okuma/yazma yapar.
type Pano struct {
	kopyalaYolu  string
	yapistirYolu string
	panoAdi      string
	zamanAsimi   time.Duration
	calistir     Calistirici
	// Kapasitesi 1 olan kanal kullanılır; sync.Mutex beklerken bağlam iptaline
	// veya zaman aşımına yanıt veremez.
	kilit chan struct{}
}

// Yeni, verilen seçeneklerle yeni bir Pano örneği oluşturur.
func Yeni(secenekler ...Secenek) *Pano {
	p := &Pano{
		kopyalaYolu:  varsayilanKopyalaYolu,
		yapistirYolu: varsayilanYapistirYolu,
		panoAdi:      varsayilanPanoAdi,
		zamanAsimi:   varsayilanZamanAsimi,
		calistir:     gercekCalistir,
		kilit:        make(chan struct{}, 1),
	}
	for _, secenek := range secenekler {
		if secenek != nil {
			secenek(p)
		}
	}
	return p
}

// Oku, seçili macOS panosundaki düz metni olduğu gibi döndürür.
//
// Çıktı AzamiBoyut'u aşarsa okuma kesilip süreç sonlandırılır ve ErrCokBuyuk döner.
// Panoda metin yoksa ErrBos, çıktı geçersiz UTF-8 ise ErrMetinDegil döner.
// Satır sonları ve baştaki/sondaki boşluklar değiştirilmez.
func (p *Pano) Oku(ctx context.Context) (string, error) {
	if !gecerliPanoAdi(p.panoAdi) {
		return "", errGecersizPanoAdi
	}
	if ctx == nil {
		ctx = context.Background()
	}

	islemCtx, iptal := context.WithTimeout(ctx, p.zamanAsimi)
	defer iptal()

	if err := p.kilitle(islemCtx); err != nil {
		return "", baglamHatasi(err)
	}
	defer p.kilidiBirak()

	yazici := &sinirliYazici{azami: AzamiBoyut}
	komut := Komut{
		Yol:        p.yapistirYolu,
		Argumanlar: []string{"-pboard", p.panoAdi, "-Prefer", "txt"},
		Ortam:      panoOrtami(),
		Cikti:      yazici,
	}

	err := p.calistir(islemCtx, komut)
	// Taşma sırasında öldürülen süreç sinyal veya çıkış hatası üretebileceğinden
	// taşma denetimi çalıştırıcı hatasından önce gelir.
	if yazici.tastiMi() {
		return "", ErrCokBuyuk
	}
	if err != nil {
		return "", err
	}

	metin := yazici.metin()
	if len(metin) == 0 {
		return "", ErrBos
	}
	if !utf8.ValidString(metin) {
		return "", ErrMetinDegil
	}
	return metin, nil
}

// Yaz, verilen metni seçili macOS panosuna olduğu gibi yazar.
//
// Metin boşsa ErrBos, AzamiBoyut'u aşıyorsa ErrCokBuyuk, geçersiz UTF-8 ya da
// NUL baytı içeriyorsa ErrMetinDegil döner; bu durumlarda araç çalıştırılmaz.
// Satır sonları, sekmeler ve baştaki/sondaki boşluklar değiştirilmez.
//
// Bilinen sınır: araç, "{\rtf" ya da EPS başlığıyla başlayan girdiyi düz metin
// değil ilgili türde panoya koyar.
func (p *Pano) Yaz(ctx context.Context, metin string) error {
	if !gecerliPanoAdi(p.panoAdi) {
		return errGecersizPanoAdi
	}
	// Boş girdiyle panoyu yanlışlıkla silmemek için araç çağrılmadan kesilir.
	if len(metin) == 0 {
		return ErrBos
	}
	if len(metin) > AzamiBoyut {
		return ErrCokBuyuk
	}
	if !utf8.ValidString(metin) || strings.IndexByte(metin, 0) >= 0 {
		return ErrMetinDegil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	islemCtx, iptal := context.WithTimeout(ctx, p.zamanAsimi)
	defer iptal()

	if err := p.kilitle(islemCtx); err != nil {
		return baglamHatasi(err)
	}
	defer p.kilidiBirak()

	komut := Komut{
		Yol:        p.kopyalaYolu,
		Argumanlar: []string{"-pboard", p.panoAdi},
		Ortam:      panoOrtami(),
		Girdi:      strings.NewReader(metin),
	}
	return p.calistir(islemCtx, komut)
}

// AdGecerli, verilen adın macOS'un tanıdığı panolardan biri olup olmadığını bildirir.
func AdGecerli(ad string) bool {
	return gecerliPanoAdi(ad)
}

// Kullanilabilir, pano araçlarının yerinde ve çalıştırılabilir olduğunu bildirir. Panoya
// dokunmaz ve araç çalıştırmaz; okuma ile yazma yine de başarısız olabilir.
func (p *Pano) Kullanilabilir() bool {
	if !gecerliPanoAdi(p.panoAdi) {
		return false
	}
	for _, yol := range []string{p.kopyalaYolu, p.yapistirYolu} {
		bilgi, err := os.Stat(yol)
		if err != nil || !bilgi.Mode().IsRegular() || bilgi.Mode().Perm()&0o111 == 0 {
			return false
		}
	}
	return true
}

func (p *Pano) kilitle(ctx context.Context) error {
	// select her iki dal da hazırken rastgele seçer; önceden iptal edilmiş
	// bağlamla kilidi alıp aracı başlatmamak için önce bağlam denetlenir.
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case p.kilit <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pano) kilidiBirak() {
	<-p.kilit
}

func gecerliPanoAdi(ad string) bool {
	switch ad {
	case "general", "ruler", "find", "font":
		return true
	default:
		return false
	}
}

// panoOrtami, pano araçlarının kullanacağı ortamın tamamını kurar; servis ortamı
// aktarılmaz. Menü çubuğu uygulamasının altında LANG boş olduğundan bu ayarlar
// olmadan araçlar ASCII dışı karakterleri bozar.
func panoOrtami() []string {
	return []string{
		"LANG=en_US.UTF-8",
		"LC_CTYPE=UTF-8",
		"LC_ALL=en_US.UTF-8",
	}
}
