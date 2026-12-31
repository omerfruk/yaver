// Package pencere, bu Mac'te bir terminal uygulamasında (iTerm, Terminal…) açık duran sekmeleri
// listeler ve istenirse öne getirir. tmux'un içindekiler burada yoktur: onlara terminalden bağlanılır,
// bunlara dışarıdan bağlanılamaz.
//
// İçlerine bakılmaz: ekrandaki yazı okunmaz, hiçbir şey yazılmaz. Yalnızca hangi süreçlerin hangi
// klasörde çalıştığı ve son hareketin zamanı bilinir; komutların argümanları listeye girmez.
package pencere

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

// OnEk, pencere kimliklerinin başıdır; ajan kimlikleriyle aynı uçtan gösterilirler.
const OnEk = "pencere-"

const (
	varsayilanKomutSuresi = 5 * time.Second
	// azamiPencere, bir Mac'in listesinin üst sınırıdır.
	azamiPencere = 100
	azamiAd      = 100
	azamiBaslik  = 200
	itermKimligi = "com.googlecode.iterm2"
	orcaPaketi   = "/Applications/Orca.app"
)

var (
	// ErrPencereYok, pencere artık açık değilse döner.
	ErrPencereYok = errors.New("pencere artık yok")
	// ErrAcilamadi, pencerenin uygulaması öne getirilemediyse döner.
	ErrAcilamadi = errors.New("pencere öne getirilemedi")
)

// Pencere, bir terminal uygulamasının tek bir sekmesidir.
type Pencere struct {
	ID string `json:"id"`
	// Program, ön planda çalışanın adıdır; yalnızca kabuk açıksa kabuğunki.
	Program string `json:"program"`
	Kabuk   bool   `json:"kabuk,omitempty"`
	// Ajan, program bir kod ajanıysa Orca'nın ona verdiği addır.
	Ajan  string     `json:"ajan,omitempty"`
	Durum ajan.Durum `json:"durum,omitempty"`
	// Baslik, ajanın konuşmaya verdiği addır; bilinmiyorsa boştur.
	Baslik string `json:"baslik,omitempty"`
	// Klasor, çalışma klasörünün adıdır; ev klasöründe "~".
	Klasor   string    `json:"klasor,omitempty"`
	Uygulama string    `json:"uygulama"`
	Zaman    time.Time `json:"zaman,omitzero"` // son yazı ya da tuş
	// Acilir, içinin başka bir cihazda terminal olarak açılabildiğini söyler (bkz. Ac).
	Acilir bool `json:"acilir,omitempty"`
	// OrcaTutamaci yalnızca Orca'daki ajanlarda doludur. Onları Orca daha iyi bilir ve listesi ayrıdır;
	// pencere olarak gösterilmezler, yalnızca terminalleri bununla bulunur.
	OrcaTutamaci string `json:"-"`

	surec               int
	uc                  string // ttys003
	klasorYolu          string
	tutamac             string   // Orca'nın bu terminale verdiği ad
	acilacak            []string // `open`'ın argümanları
	itermdeMi, orcadaMi bool
}

// Bizim, kimliğin bir pencerenin olduğunu söyler.
func Bizim(id string) bool { return strings.HasPrefix(id, OnEk) && ajan.KimlikGecerli(id) }

// Kaynak, süreçlere sistemin kendi komutlarıyla bakar.
type Kaynak struct {
	psYolu, lsofYolu, acYolu string
	claudeAdaylari           []string
	aygitlar                 string
	ev                       string
	kullanici                int
	komutSuresi              time.Duration
	iterm                    ITerm
	orca                     Orca
}

type Secenek func(*Kaynak)

// Komutlar, sistem komutlarını değiştirir.
func Komutlar(ps, lsof, ac string) Secenek {
	return func(k *Kaynak) { k.psYolu, k.lsofYolu, k.acYolu = ps, lsof, ac }
}

// Claude, Claude Code'un aranacağı yerleri değiştirir. PATH'teki aynı adlı başka bir program çalıştırılmaz.
func Claude(adaylar ...string) Secenek { return func(k *Kaynak) { k.claudeAdaylari = adaylar } }

// Aygitlar, uç birimlerin (ttys003) durduğu klasörü değiştirir.
func Aygitlar(klasor string) Secenek { return func(k *Kaynak) { k.aygitlar = klasor } }

// Ev, kullanıcının ev klasörünü değiştirir.
func Ev(klasor string) Secenek { return func(k *Kaynak) { k.ev = klasor } }

func Yeni(secenekler ...Secenek) *Kaynak {
	k := &Kaynak{
		psYolu: "/bin/ps", lsofYolu: "/usr/sbin/lsof", acYolu: "/usr/bin/open", aygitlar: "/dev",
		claudeAdaylari: []string{"/opt/homebrew/bin/claude", "/usr/local/bin/claude"},
		kullanici:      os.Getuid(), komutSuresi: varsayilanKomutSuresi,
	}
	if ev, err := os.UserHomeDir(); err == nil {
		k.ev = ev
		k.claudeAdaylari = append([]string{filepath.Join(ev, ".local/bin/claude"), filepath.Join(ev, ".claude/local/claude")}, k.claudeAdaylari...)
	}
	for _, secenek := range secenekler {
		secenek(k)
	}
	return k
}

// Listele, son hareketi en yeni olan başta olmak üzere açık pencereleri döndürür. Klasörü ya da
// ajanın durumu öğrenilemeyen pencere onlarsız listelenir.
func (k *Kaynak) Listele(ctx context.Context) ([]Pencere, error) {
	pencereler, err := k.bul(ctx)
	if err != nil {
		return nil, err
	}
	k.klasorleriEkle(ctx, pencereler)
	k.claudeEkle(ctx, pencereler)
	k.orcaylaEsle(ctx, pencereler)
	liste := make([]Pencere, 0, min(len(pencereler), azamiPencere))
	for _, p := range pencereler {
		p.Acilir = p.itermdeMi && k.iterm != nil || p.tutamac != ""
		if p.orcadaMi && p.Ajan != "" {
			if p.tutamac == "" {
				continue
			}
			p.OrcaTutamaci = p.tutamac
		}
		liste = append(liste, *p)
	}
	slices.SortStableFunc(liste, func(a, b Pencere) int { return cmp.Or(b.Zaman.Compare(a.Zaman), strings.Compare(a.ID, b.ID)) })
	return Suz(liste), nil
}

// Goster, pencereyi öne getirir. Kimlik komuta verilmez, o anki listede aranır. iTerm sekmesine de
// geçilir; öbür uygulamalar yalnızca öne gelir.
func (k *Kaynak) Goster(ctx context.Context, id string) error {
	pencereler, err := k.bul(ctx)
	if err != nil {
		return err
	}
	for _, p := range pencereler {
		if p.ID != id {
			continue
		}
		argumanlar := p.acilacak
		if p.itermdeMi {
			if oturum := k.itermOturumu(ctx, p.surec); oturum != "" {
				// iTerm'in belgelediği adres: iterm2.com/documentation (reveal URL).
				argumanlar = []string{"-b", itermKimligi, "iterm2:reveal?sessionid=" + oturum}
			}
		}
		if _, err := k.calistir(ctx, k.acYolu, argumanlar...); err != nil {
			return fmt.Errorf("%w: %w", ErrAcilamadi, err)
		}
		return nil
	}
	return ErrPencereYok
}

type surec struct {
	no, ust, kullanici, grup, onGrup int
	uc, komut                        string
}

// bul, uç birimleri dolaşır. Her birinin en üstteki süreci (login) onu açan uygulamanın çocuğudur.
func (k *Kaynak) bul(ctx context.Context) ([]*Pencere, error) {
	cikti, err := k.calistir(ctx, k.psYolu, "-axo", "pid=,ppid=,uid=,pgid=,tpgid=,tty=,comm=")
	if err != nil {
		return nil, err
	}
	surecler := map[int]*surec{}
	uclar := map[string][]*surec{}
	for satir := range strings.Lines(cikti) {
		s := surecCoz(satir)
		if s == nil {
			continue
		}
		surecler[s.no] = s
		if s.uc != "??" && s.uc != "-" {
			uclar[s.uc] = append(uclar[s.uc], s)
		}
	}
	var pencereler []*Pencere
	for uc, uctakiler := range uclar {
		if p := k.pencere(uc, uctakiler, surecler); p != nil {
			pencereler = append(pencereler, p)
		}
	}
	k.betikleriAdlandir(ctx, pencereler)
	return pencereler, nil
}

func surecCoz(satir string) *surec {
	satir = strings.TrimSpace(satir)
	var sayilar [5]int
	for i := range sayilar {
		alan, kalan, _ := strings.Cut(satir, " ")
		n, err := strconv.Atoi(alan)
		if err != nil {
			return nil
		}
		sayilar[i], satir = n, strings.TrimLeft(kalan, " ")
	}
	// Programın yolu boşluk içerebilir, en sondadır.
	uc, komut, varMi := strings.Cut(satir, " ")
	if !varMi {
		return nil
	}
	return &surec{sayilar[0], sayilar[1], sayilar[2], sayilar[3], sayilar[4], uc, strings.TrimSpace(komut)}
}

func (k *Kaynak) pencere(uc string, uctakiler []*surec, surecler map[int]*surec) *Pencere {
	bizim := slices.ContainsFunc(uctakiler, func(s *surec) bool { return s.kullanici == k.kullanici })
	kok := slices.IndexFunc(uctakiler, func(s *surec) bool { return surecler[s.ust] == nil || surecler[s.ust].uc != uc })
	on := slices.IndexFunc(uctakiler, func(s *surec) bool { return s.grup == s.onGrup && s.no == s.grup })
	if on < 0 {
		// Borunun ilk komutu bitmiş olabilir; gruptan kalan biri yeter.
		on = slices.IndexFunc(uctakiler, func(s *surec) bool { return s.grup == s.onGrup })
	}
	if !bizim || kok < 0 || on < 0 {
		return nil
	}
	ustteki := uctakiler[on]
	p := &Pencere{ID: fmt.Sprintf("%s%s-%d", OnEk, uc, uctakiler[kok].no), Program: programAdi(ustteki.komut), surec: ustteki.no, uc: uc}
	// tmux'u gösteren pencere, oturumlar listesindeki oturumun kendisidir.
	if p.Program == "tmux" || !p.uygulamayiBul(uctakiler[kok], surecler) {
		return nil
	}
	p.Ajan = ajan.Tani(p.Program)
	// Kabuğun kendisi "-zsh" diye ya da doğrudan login'in altında durur; betik çalıştıranı bir kabuğun altındadır.
	ust := surecler[ustteki.ust]
	p.Kabuk = kabuklar[p.Program] && (strings.HasPrefix(ustteki.komut, "-") || ust == nil || ust.uc != uc || programAdi(ust.komut) == "login")
	if bilgi, err := os.Stat(filepath.Join(k.aygitlar, uc)); err == nil {
		p.Zaman = bilgi.ModTime().UTC().Truncate(time.Second)
	}
	return p
}

var (
	kabuklar = map[string]bool{"zsh": true, "bash": true, "fish": true, "sh": true, "nu": true, "tcsh": true, "ksh": true}
	// paketDeseni en dıştaki uygulamayı bulur: yardımcı süreçler onun içindeki başka paketlerdedir.
	paketDeseni = regexp.MustCompile(`^(/.*?/([^/]+)\.app)/Contents/`)
	itermDeseni = regexp.MustCompile(`(?:^|\s)ITERM_SESSION_ID=(w\d{1,6}t\d{1,6}p\d{1,6}:[0-9A-Fa-f-]{36})(?:\s|$)`)
)

// uygulamayiBul, ucu açan uygulamaya kadar yukarı çıkar. Uygulaması olmayan (ssh ile gelen, arka
// planda duran) uç bir pencere değildir; Yaver'in telefona açtığı terminal de öyle.
func (p *Pencere) uygulamayiBul(s *surec, surecler map[int]*surec) bool {
	for range 20 {
		if s = surecler[s.ust]; s == nil || s.no <= 1 {
			return false
		}
		ad := programAdi(s.komut)
		switch {
		case ad == "tmux":
			return false
		// iTerm yeniden açılınca sunucusu sahipsiz kalır ama sekmeler onundur.
		case strings.HasPrefix(ad, "iTermServer"):
			p.Uygulama, p.itermdeMi, p.acilacak = "iTerm", true, []string{"-b", itermKimligi}
			return true
		}
		paket := paketDeseni.FindStringSubmatch(s.komut)
		// Gizli klasördeki paket bir uygulama değil, komut satırı aracıdır: Claude Code arka plandaki
		// işini böyle çalıştırır, onun penceresi yoktur.
		if paket == nil || strings.Contains(paket[1], "/.") {
			continue
		}
		p.Uygulama, p.acilacak = paket[2], []string{paket[1]}
		switch paket[2] {
		case "Yaver":
			return false
		case "iTerm":
			p.itermdeMi = true
		case "Orca", "Orca Agents":
			// Terminalleri Orca'nın kendisi değil, kapanınca da yaşayan yardımcısı tutar.
			p.Uygulama, p.orcadaMi, p.acilacak = "Orca", true, []string{orcaPaketi}
		}
		return true
	}
	return false
}

// programAdi: süreç adını değiştiren program ("npm run dev") yol değil başlık yazar.
func programAdi(komut string) string {
	if strings.HasPrefix(komut, "/") {
		return filepath.Base(komut)
	}
	ad, _, _ := strings.Cut(strings.TrimPrefix(komut, "-"), " ")
	return filepath.Base(ad)
}

// betikleriAdlandir, yorumlayıcının yerine çalıştırdığı betiğin adını koyar: "node" değil "gemini".
func (k *Kaynak) betikleriAdlandir(ctx context.Context, pencereler []*Pencere) {
	kimle := map[int]*Pencere{}
	for _, p := range pencereler {
		if !p.Kabuk && p.Ajan == "" {
			kimle[p.surec] = p
		}
	}
	if len(kimle) == 0 {
		return
	}
	cikti, _ := k.calistir(ctx, k.psYolu, "-ww", "-o", "pid=,command=", "-p", numaralar(kimle))
	for satir := range strings.Lines(cikti) {
		alanlar := strings.Fields(satir)
		if len(alanlar) < 2 {
			continue
		}
		no, _ := strconv.Atoi(alanlar[0])
		// Yolunda boşluk olan programın adı burada bölünür; yalnızca betikler için bakılır.
		if p := kimle[no]; p != nil && ajan.KomutAdi(alanlar[1:2]) == p.Program {
			p.Program = ajan.KomutAdi(alanlar[1:])
			p.Ajan = ajan.Tani(p.Program)
		}
	}
}

func (k *Kaynak) klasorleriEkle(ctx context.Context, pencereler []*Pencere) {
	kimle := map[int]*Pencere{}
	for _, p := range pencereler {
		kimle[p.surec] = p
	}
	if len(kimle) == 0 {
		return
	}
	// lsof, süreçlerden biri bu arada bittiyse öbürlerini yazıp 1 ile çıkar.
	cikti, _ := k.calistir(ctx, k.lsofYolu, "-a", "-d", "cwd", "-Fpn", "-p", numaralar(kimle))
	var p *Pencere
	for satir := range strings.Lines(cikti) {
		satir = strings.TrimSuffix(satir, "\n")
		if no, bizim := strings.CutPrefix(satir, "p"); bizim {
			n, _ := strconv.Atoi(no)
			p = kimle[n]
		} else if klasor, bizim := strings.CutPrefix(satir, "n/"); bizim && p != nil {
			p.klasorYolu = filepath.Clean("/" + klasor)
			p.Klasor = k.klasorAdi(p.klasorYolu)
		}
	}
}

func (k *Kaynak) klasorAdi(yol string) string {
	switch filepath.Clean(yol) {
	case "/":
		return "/"
	case filepath.Clean(k.ev):
		return "~"
	}
	return filepath.Base(yol)
}

// itermOturumu, sekmenin iTerm'deki kimliğidir. iTerm onu açtığı kabuğun ortamına koyar; macOS kendi
// programlarının (zsh, vim) ortamını göstermez, o zaman boştur. Ortamda anahtarlar da bulunur: yalnızca
// bu değişken alınır, geri kalanı saklanmaz ve kayda geçmez.
func (k *Kaynak) itermOturumu(ctx context.Context, no int) string {
	cikti, err := k.calistir(ctx, k.psYolu, "-E", "-ww", "-o", "command=", "-p", strconv.Itoa(no))
	if err != nil {
		return ""
	}
	if m := itermDeseni.FindStringSubmatch(cikti); m != nil {
		return m[1]
	}
	return ""
}

func numaralar(kimle map[int]*Pencere) string {
	var s []string
	for no := range kimle {
		s = append(s, strconv.Itoa(no))
	}
	slices.Sort(s)
	return strings.Join(s, ",")
}
