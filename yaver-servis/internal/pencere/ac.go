package pencere

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
)

// ErrYansitilamaz: pencere açık ama uygulaması içini dışarıya vermiyor.
var ErrYansitilamaz = errors.New("bu pencere terminal olarak açılamıyor")

// ITerm, iTerm'in sekmelerini açar; *iterm.Acici karşılar.
type ITerm interface {
	Ac(ctx context.Context, uc string) (ayna.Kaynak, error)
}

// Orca, Orca'nın terminallerini okur ve yazar; *ajan.Orca karşılar.
type Orca interface {
	Terminaller(ctx context.Context) ([]ajan.OrcaTerminali, error)
	TerminalEkrani(ctx context.Context, tutamac string) ([]string, error)
	TerminaleYaz(ctx context.Context, tutamac, yazi string) error
}

// Yansitanlar, içi okunup yazılabilen uygulamalardır.
func Yansitanlar(i ITerm, o Orca) Secenek { return func(k *Kaynak) { k.iterm, k.orca = i, o } }

// Ac, pencereyi yansıtmak üzere açar. Goster gibi kimliği o anki listede arar.
func (k *Kaynak) Ac(ctx context.Context, id string) (ayna.Kaynak, error) {
	pencereler, err := k.bul(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(pencereler, func(p *Pencere) bool { return p.ID == id })
	if i < 0 {
		return nil, ErrPencereYok
	}
	p := pencereler[i]
	switch {
	case p.itermdeMi && k.iterm != nil:
		return k.iterm.Ac(ctx, p.uc)
	case p.orcadaMi && k.orca != nil:
		k.orcaylaEsle(ctx, pencereler)
		if p.tutamac != "" {
			return &orcaSekmesi{orca: k.orca, tutamac: p.tutamac, uc: filepath.Join(k.aygitlar, p.uc)}, nil
		}
	}
	return nil, ErrYansitilamaz
}

var tutamacOrtami = regexp.MustCompile(`(?:^|\s)ORCA_TERMINAL_HANDLE=(term_[A-Za-z0-9_-]{1,100})(?:\s|$)`)

// eslesmePayi: Orca'nın bildirdiği son çıktı ile uç birimin değişme zamanı ölçülen hâllerde en çok
// 0,16 saniye ayrıydı; başka bir terminalinki en az dakikalarca uzaktı.
const eslesmePayi = time.Second

// orcaylaEsle, Orca'daki pencerelere Orca'nın tutamacını koyar. Çalışan programın ortamında tutamaç
// yazar. Boş kabuğunkini macOS gizler; o, klasörü ve son çıktısı tutan tek terminalse eşlenir. Emin
// olunamayan pencere eşlenmez: yazılan başka bir terminale gitmesin.
func (k *Kaynak) orcaylaEsle(ctx context.Context, pencereler []*Pencere) {
	orcadakiler := map[int]*Pencere{}
	for _, p := range pencereler {
		if p.orcadaMi {
			orcadakiler[p.surec] = p
		}
	}
	if len(orcadakiler) == 0 || k.orca == nil {
		return
	}
	terminaller, err := k.orca.Terminaller(ctx)
	if err != nil {
		return
	}
	// Ortamda anahtarlar da bulunur: yalnızca tutamaç alınır, geri kalanı saklanmaz ve kayda geçmez.
	cikti, _ := k.calistir(ctx, k.psYolu, "-E", "-ww", "-o", "pid=,command=", "-p", numaralar(orcadakiler))
	for satir := range strings.Lines(cikti) {
		no, komut, _ := strings.Cut(strings.TrimSpace(satir), " ")
		n, _ := strconv.Atoi(no)
		m := tutamacOrtami.FindStringSubmatch(komut)
		if p := orcadakiler[n]; p != nil && m != nil {
			terminaller = slices.DeleteFunc(terminaller, func(t ajan.OrcaTerminali) bool {
				if t.Tutamac == m[1] {
					p.tutamac = m[1]
				}
				return t.Tutamac == m[1]
			})
		}
	}
	var kalan []*Pencere
	for _, p := range orcadakiler {
		if p.tutamac == "" {
			kalan = append(kalan, p)
		}
	}
	k.klasorleriEkle(ctx, kalan)
	adaylar := map[*Pencere][]string{}
	kac := map[string]int{}
	for _, p := range kalan {
		bilgi, err := os.Stat(filepath.Join(k.aygitlar, p.uc))
		if err != nil || !p.Kabuk || p.klasorYolu == "" {
			continue
		}
		for _, t := range terminaller {
			if !t.SonCikti.IsZero() && filepath.Clean(t.Klasor) == p.klasorYolu && t.SonCikti.Sub(bilgi.ModTime()).Abs() <= eslesmePayi {
				adaylar[p] = append(adaylar[p], t.Tutamac)
				kac[t.Tutamac]++
			}
		}
	}
	for p, a := range adaylar {
		if len(a) == 1 && kac[a[0]] == 1 {
			p.tutamac = a[0]
		}
	}
}

// orcaSekmesi, Orca'nın değişiklik haberi vermeyen terminalidir; değişip değişmediği uç birimin
// kendisinden anlaşılır, komut yalnızca o zaman çalışır.
type orcaSekmesi struct {
	orca    Orca
	tutamac string
	uc      string

	sonra time.Time // Oku ve Bekle aynı işte çalışır
	ikiz  bool

	yazma sync.Mutex
}

const (
	ucYoklama = 50 * time.Millisecond
	// Orca ekranı çıktının ardından çizer; ilk okuma erken kalırsa bu ikincisi yakalar.
	ikinciOkuma  = 150 * time.Millisecond
	orcaYenileme = 2 * time.Second
)

func (s *orcaSekmesi) Oku(ctx context.Context) (ayna.Kare, error) {
	s.sonra = s.degisme()
	satirlar, err := s.orca.TerminalEkrani(ctx, s.tutamac)
	if err != nil {
		return ayna.Kare{}, err
	}
	k := ayna.Kare{Satir: max(1, len(satirlar)), Satirlar: make([]string, len(satirlar))}
	for i, satir := range satirlar {
		k.Satirlar[i] = strings.TrimRight(ayna.Temizle(satir), " ")
		k.Sutun = max(k.Sutun, len([]rune(k.Satirlar[i])))
	}
	if sutun, satir := ucBoyutu(s.uc); sutun > 0 {
		k.Sutun, k.Satir = sutun, satir
	}
	k.Sutun = max(1, k.Sutun)
	return k, nil
}

func ucBoyutu(yol string) (sutun, satir int) {
	uc, err := os.OpenFile(yol, os.O_RDONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0, 0
	}
	defer uc.Close()
	satir, sutun, err = pty.Getsize(uc)
	if err != nil || satir <= 0 {
		return 0, 0
	}
	return sutun, satir
}

// Gecmis boştur: Orca biriken çıktıyı ekrandaki gibi değil, üst üste binmiş satırlarla verir.
func (s *orcaSekmesi) Gecmis(context.Context, int64, int64) ([]string, error) { return nil, nil }

func (s *orcaSekmesi) degisme() time.Time {
	bilgi, err := os.Stat(s.uc)
	if err != nil {
		return time.Time{}
	}
	return bilgi.ModTime()
}

func (s *orcaSekmesi) Bekle(ctx context.Context) error {
	son := time.NewTimer(orcaYenileme)
	if s.ikiz {
		son.Reset(ikinciOkuma)
	}
	defer son.Stop()
	yokla := time.NewTicker(ucYoklama)
	defer yokla.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-son.C:
			s.ikiz = false
			return nil
		case <-yokla.C:
			if !s.degisme().Equal(s.sonra) {
				s.ikiz = true
				return nil
			}
		}
	}
}

func (s *orcaSekmesi) Yaz(ctx context.Context, veri []byte) error {
	s.yazma.Lock()
	defer s.yazma.Unlock()
	return s.orca.TerminaleYaz(ctx, s.tutamac, string(veri))
}

func (s *orcaSekmesi) Close() error { return nil }
