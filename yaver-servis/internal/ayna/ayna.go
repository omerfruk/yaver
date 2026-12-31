// Package ayna, başka bir uygulamada açık duran terminali yansıtır: ekranını okuyup terminal
// diziliminde yeniden çizer, yazılanı ona iletir. O terminalin ucu uygulamanın elindedir ve
// dışarıdan ikinci bir bağlantı kabul etmez; tmux'taki gibi bağlanılamaz.
package ayna

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

const (
	// enSik, art arda iki okumanın arasıdır. Akan bir çıktıda her değişikliği okumak uygulamayı yorar.
	enSik = 40 * time.Millisecond
	// GecmisSatiri, açılışta yukarı kaydırılabilen satırların sayısıdır.
	GecmisSatiri = 500
)

// ErrBitti, yansıtılan terminalin kapandığını söyler.
var ErrBitti = errors.New("yansıtılan terminal kapandı")

// Kare, ekranın bir andaki hâlidir.
type Kare struct {
	Sutun, Satir int
	// Ust, ekranın ilk satırının terminalin başından beri kaçıncı olduğudur; bilmeyen kaynakta hep sıfırdır.
	Ust int64
	// Satirlar yalnızca Temizle'den geçmiş yazı ve renk dizileri taşır.
	Satirlar         []string
	ImlecX, ImlecY   int
	ImlecBiliniyorMu bool
}

// Kaynak, terminalin açık olduğu uygulamadır. Yaz öbürleriyle aynı anda çağrılabilir.
type Kaynak interface {
	Oku(ctx context.Context) (Kare, error)
	// Gecmis, [bas, son) satırlarını döndürür. Uygulama onları attıysa boş dönebilir.
	Gecmis(ctx context.Context, bas, son int64) ([]string, error)
	// Bekle, ekran değişene ya da yeniden bakma zamanı gelene dek bekler.
	Bekle(ctx context.Context) error
	Yaz(ctx context.Context, veri []byte) error
	Close() error
}

// Baglanti, yansıtılan terminalin köprüdeki yüzüdür.
type Baglanti struct {
	kaynak Kaynak
	yasam  context.Context
	iptal  context.CancelFunc
	oku    *io.PipeReader
	bitti  chan struct{}
	kapat  sync.Once
}

// Bagla, ilk kareyi okuyamazsa açılmaz: izin verilmediyse kullanıcı boş bir ekrana bakmasın.
func Bagla(ctx context.Context, kaynak Kaynak) (*Baglanti, error) {
	ilk, err := kaynak.Oku(ctx)
	if err != nil {
		_ = kaynak.Close()
		return nil, err
	}
	var gecmis []string
	if ilk.Ust > 0 {
		// Geçmiş olmadan da kullanılır.
		gecmis, _ = kaynak.Gecmis(ctx, max(0, ilk.Ust-GecmisSatiri), ilk.Ust)
	}
	yasam, iptal := context.WithCancel(context.Background())
	oku, yaz := io.Pipe()
	b := &Baglanti{kaynak: kaynak, yasam: yasam, iptal: iptal, oku: oku, bitti: make(chan struct{})}
	go b.yurut(yaz, ilk, gecmis)
	return b, nil
}

func (b *Baglanti) yurut(yaz *io.PipeWriter, kare Kare, gecmis []string) {
	defer close(b.bitti)
	var c cizer
	cikti := c.ilk(kare, gecmis)
	for {
		if cikti != "" {
			// Okuyan yetişemezse burada beklenir; aradaki kareler atlanır, sırada birikmez.
			if _, err := io.WriteString(yaz, cikti); err != nil {
				return
			}
		}
		if err := b.sonraki(); err != nil {
			_ = yaz.CloseWithError(io.EOF)
			return
		}
		yeni, err := b.kaynak.Oku(b.yasam)
		if err != nil {
			_ = yaz.CloseWithError(io.EOF)
			return
		}
		var aradakiler []string
		if kayan := yeni.Ust - c.kare.Ust; kayan > 0 {
			aradakiler, _ = b.kaynak.Gecmis(b.yasam, max(c.kare.Ust, yeni.Ust-GecmisSatiri), yeni.Ust)
		}
		cikti = c.sonraki(yeni, aradakiler)
	}
}

func (b *Baglanti) sonraki() error {
	select {
	case <-time.After(enSik):
	case <-b.yasam.Done():
		return b.yasam.Err()
	}
	return b.kaynak.Bekle(b.yasam)
}

func (b *Baglanti) Read(p []byte) (int, error) { return b.oku.Read(p) }

func (b *Baglanti) Write(p []byte) (int, error) {
	if err := b.kaynak.Yaz(b.yasam, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Boyutla bir şey yapmaz: boyut, terminalin açık olduğu pencerenindir ve onun başındaki de ona bakıyordur.
func (b *Baglanti) Boyutla(int, int) error { return nil }

func (b *Baglanti) Bitti() <-chan struct{} { return b.bitti }

// Kimlik boştur: bu bir tmux oturumu değildir.
func (b *Baglanti) Kimlik() string { return "" }

func (b *Baglanti) Close() error {
	var err error
	b.kapat.Do(func() {
		b.iptal()
		_ = b.oku.Close()
		<-b.bitti
		err = b.kaynak.Close()
	})
	return err
}

// cizer, karşıdaki terminalde ne göründüğünü hatırlar ve yalnızca değişeni çizer.
type cizer struct{ kare Kare }

const (
	// Kare yarım görünmesin diye tek seferde gösterilir; bilmeyen terminal bu ikisini yok sayar.
	kareBasi = "\x1b[?2026h\x1b[?25l"
	kareSonu = "\x1b[?2026l"
	satirSon = "\x1b[0m\x1b[K"
)

func (c *cizer) ilk(kare Kare, gecmis []string) string {
	var y strings.Builder
	y.WriteString(kareBasi)
	// Karşıdaki terminal yansıtılanın boyuna geçer: "CSI 8 ; satır ; sütun t".
	fmt.Fprintf(&y, "\x1b[8;%d;%dt\x1b[?7l\x1b[0m\x1b[2J\x1b[3J\x1b[H", kare.Satir, kare.Sutun)
	c.kaydir(&y, kare.Satir, gecmis)
	for i := range kare.Satir {
		c.satir(&y, i, satirAl(kare, i))
	}
	c.bitir(&y, kare)
	return y.String()
}

func (c *cizer) sonraki(kare Kare, aradakiler []string) string {
	eski := c.kare
	if kare.Sutun != eski.Sutun || kare.Satir != eski.Satir || kare.Ust < eski.Ust {
		// Boyut değişti ya da geçmiş silindi: eldeki çizim artık bir şeye karşılık gelmiyor.
		return c.ilk(kare, aradakiler)
	}
	var y strings.Builder
	if kayan := kare.Ust - eski.Ust; kayan > 0 {
		c.kaydir(&y, kare.Satir, aradakiler)
		eski.Satirlar = nil
	}
	for i := range kare.Satir {
		if yeni := satirAl(kare, i); eski.Satirlar == nil || yeni != satirAl(eski, i) {
			c.satir(&y, i, yeni)
		}
	}
	imlecAyni := kare.ImlecX == eski.ImlecX && kare.ImlecY == eski.ImlecY && kare.ImlecBiliniyorMu == eski.ImlecBiliniyorMu
	if y.Len() == 0 && imlecAyni {
		return ""
	}
	govde := y.String()
	y.Reset()
	y.WriteString(kareBasi)
	y.WriteString(govde)
	c.bitir(&y, kare)
	return y.String()
}

// kaydir, satırları ekranın en üstünden geçmişe iter; kullanıcı yukarı kaydırınca onları bulur.
func (c *cizer) kaydir(y *strings.Builder, satirSayisi int, satirlar []string) {
	for len(satirlar) > 0 {
		n := min(satirSayisi, len(satirlar))
		for i, s := range satirlar[:n] {
			c.satir(y, i, s)
		}
		fmt.Fprintf(y, "\x1b[%d;1H%s", satirSayisi, strings.Repeat("\n", n))
		satirlar = satirlar[n:]
	}
}

func (c *cizer) satir(y *strings.Builder, i int, metin string) {
	fmt.Fprintf(y, "\x1b[%d;1H\x1b[0m%s%s", i+1, metin, satirSon)
}

func (c *cizer) bitir(y *strings.Builder, kare Kare) {
	if kare.ImlecBiliniyorMu {
		fmt.Fprintf(y, "\x1b[%d;%dH\x1b[?25h", kare.ImlecY+1, kare.ImlecX+1)
	} else {
		// Gizli imleç en son çizilen satırda kalırdı. Telefon imlecin olduğu yere kayar: yazının bittiği satırda dursun.
		son := kare.Satir - 1
		for son > 0 && satirAl(kare, son) == "" {
			son--
		}
		fmt.Fprintf(y, "\x1b[%d;1H", son+1)
	}
	y.WriteString(kareSonu)
	c.kare = kare
}

func satirAl(k Kare, i int) string {
	if i < len(k.Satirlar) {
		return k.Satirlar[i]
	}
	return ""
}

// Temizle, denetim karakterlerini boşluğa çevirir: ekrandan okunan yazı karşıdaki terminale komut olamaz.
func Temizle(metin string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return ' '
		}
		return r
	}, metin)
}
