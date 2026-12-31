package ayna

import (
	"context"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// sahteUc, çizilenleri uygulayan küçük bir terminaldir: yalnızca cizer'in kullandığı dizilimleri bilir
// ve bilmediğini görünce testi düşürür.
type sahteUc struct {
	t              *testing.T
	sutun, satir   int
	ekran, gecmis  []string
	x, y           int
	imlecGorunuyor bool
}

var dizilim = regexp.MustCompile(`^\x1b\[([?0-9;]*)([A-Za-z])`)

func (u *sahteUc) uygula(cikti string) {
	for len(cikti) > 0 {
		if m := dizilim.FindStringSubmatch(cikti); m != nil {
			cikti = cikti[len(m[0]):]
			u.dizi(m[1], m[2])
			continue
		}
		r := []rune(cikti)[0]
		cikti = cikti[len(string(r)):]
		if r == '\n' {
			if u.y < u.satir-1 {
				u.y++
				continue
			}
			u.gecmis = append(u.gecmis, u.ekran[0])
			u.ekran = append(u.ekran[1:], "")
			continue
		}
		if r < 0x20 {
			u.t.Fatalf("beklenmeyen denetim karakteri: %q", r)
		}
		s := []rune(u.ekran[u.y])
		for len(s) <= u.x {
			s = append(s, ' ')
		}
		s[u.x] = r
		u.ekran[u.y] = string(s)
		u.x++
	}
}

func (u *sahteUc) dizi(sayilar, son string) {
	var n []int
	for s := range strings.SplitSeq(strings.TrimPrefix(sayilar, "?"), ";") {
		i, _ := strconv.Atoi(s)
		n = append(n, i)
	}
	switch son + strings.Repeat("?", strings.Count(sayilar, "?")) {
	case "t":
		u.satir, u.sutun = n[1], n[2]
		u.ekran = make([]string, u.satir)
	case "J":
		if n[0] == 3 {
			u.gecmis = nil
		} else {
			u.ekran = make([]string, u.satir)
		}
	case "H":
		u.y, u.x = 0, 0
		if len(n) == 2 {
			u.y, u.x = n[0]-1, n[1]-1
		}
	case "K":
		s := []rune(u.ekran[u.y])
		u.ekran[u.y] = string(s[:min(len(s), u.x)])
	case "h?", "l?":
		if n[0] == 25 {
			u.imlecGorunuyor = son == "h"
		}
	case "m":
	default:
		u.t.Fatalf("beklenmeyen dizilim: %q %q", sayilar, son)
	}
}

func kare(ust int64, satirlar ...string) Kare {
	return Kare{Sutun: 20, Satir: 3, Ust: ust, Satirlar: satirlar, ImlecX: 2, ImlecY: 1, ImlecBiliniyorMu: true}
}

func TestCizerEkraniAynenKurar(t *testing.T) {
	u := &sahteUc{t: t}
	var c cizer
	bak := func(ad string, ekran, gecmis []string) {
		t.Helper()
		if !slices.Equal(u.ekran, ekran) || !slices.Equal(u.gecmis, gecmis) {
			t.Fatalf("%s:\nekran  %q, beklenen %q\ngeçmiş %q, beklenen %q", ad, u.ekran, ekran, u.gecmis, gecmis)
		}
		if u.y != 1 || u.x != 2 || !u.imlecGorunuyor {
			t.Fatalf("%s: imleç %d,%d görünüyor=%v", ad, u.x, u.y, u.imlecGorunuyor)
		}
	}
	u.uygula(c.ilk(kare(5, "f", "g", "h"), []string{"a", "b", "c", "d", "e"}))
	bak("açılış", []string{"f", "g", "h"}, []string{"a", "b", "c", "d", "e"})

	u.uygula(c.sonraki(kare(5, "f", "gg", "h"), nil))
	bak("tek satır", []string{"f", "gg", "h"}, []string{"a", "b", "c", "d", "e"})

	u.uygula(c.sonraki(kare(7, "h", "i", "j"), []string{"f", "gg"}))
	bak("kayma", []string{"h", "i", "j"}, []string{"a", "b", "c", "d", "e", "f", "gg"})

	u.uygula(c.sonraki(kare(12, "o", "p"), []string{"h", "i", "j", "k", "l"}))
	bak("ekrandan uzun kayma", []string{"o", "p", ""}, []string{"a", "b", "c", "d", "e", "f", "gg", "h", "i", "j", "k", "l"})

	u.uygula(c.sonraki(kare(0, "yeni"), nil))
	bak("geçmiş silindi", []string{"yeni", "", ""}, nil)
}

func TestCizerYalnizcaDegiseniCizer(t *testing.T) {
	var c cizer
	c.ilk(kare(0, "a", "b", "c"), nil)
	if cikti := c.sonraki(kare(0, "a", "b", "c"), nil); cikti != "" {
		t.Errorf("değişmeyen ekran yeniden çizildi: %q", cikti)
	}
	cikti := c.sonraki(kare(0, "a", "X", "c"), nil)
	if !strings.Contains(cikti, "X") || strings.Contains(cikti, "a") || strings.Contains(cikti, "c\x1b") {
		t.Errorf("değişmeyen satır da çizildi: %q", cikti)
	}
	imlec := kare(0, "a", "X", "c")
	imlec.ImlecX = 7
	if cikti := c.sonraki(imlec, nil); !strings.Contains(cikti, "\x1b[2;8H\x1b[?25h") {
		t.Errorf("imleç taşınmadı: %q", cikti)
	}
	imlec.ImlecBiliniyorMu = false
	if cikti := c.sonraki(imlec, nil); !strings.Contains(cikti, "\x1b[?25l") || strings.Contains(cikti, "\x1b[?25h") {
		t.Errorf("bilinmeyen imleç gösterildi: %q", cikti)
	}
	if cikti := c.ilk(Kare{Sutun: 20, Satir: 9, Satirlar: []string{"a", "$ ls", "", ""}}, nil); !strings.HasSuffix(cikti, "\x1b[2;1H"+kareSonu) {
		t.Errorf("gizli imleç yazının bittiği satırda durmalı: %q", cikti)
	}
	if cikti := c.ilk(Kare{Sutun: 20, Satir: 9}, nil); !strings.HasSuffix(cikti, "\x1b[1;1H"+kareSonu) {
		t.Errorf("boş ekranda gizli imleç: %q", cikti)
	}
}

func TestCizerBoyutDegisinceBastanCizer(t *testing.T) {
	var c cizer
	c.ilk(kare(0, "a", "b", "c"), nil)
	buyuk := kare(0, "a", "b", "c")
	buyuk.Sutun = 132
	if cikti := c.sonraki(buyuk, nil); !strings.Contains(cikti, "\x1b[8;3;132t") {
		t.Errorf("yeni boyut söylenmedi: %q", cikti)
	}
}

func TestTemizleKomutBirakmaz(t *testing.T) {
	if s := Temizle("a\x1b]52;c;eA==\x07b\u009b2Jğ│"); s != "a ]52;c;eA== b 2Jğ│" {
		t.Errorf("Temizle: %q", s)
	}
}

type sahteKaynak struct {
	kilit   sync.Mutex
	kare    Kare
	hata    error
	yazilan string
	degisti chan struct{}
	kapandi int
}

func (k *sahteKaynak) Oku(context.Context) (Kare, error) {
	k.kilit.Lock()
	defer k.kilit.Unlock()
	return k.kare, k.hata
}
func (k *sahteKaynak) Gecmis(_ context.Context, bas, son int64) ([]string, error) {
	return []string{"gecmis-" + strconv.FormatInt(bas, 10) + "-" + strconv.FormatInt(son, 10)}, nil
}
func (k *sahteKaynak) Bekle(ctx context.Context) error {
	select {
	case <-k.degisti:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (k *sahteKaynak) Yaz(_ context.Context, veri []byte) error {
	k.kilit.Lock()
	defer k.kilit.Unlock()
	k.yazilan += string(veri)
	return nil
}
func (k *sahteKaynak) Close() error {
	k.kilit.Lock()
	defer k.kilit.Unlock()
	k.kapandi++
	return nil
}
func (k *sahteKaynak) degistir(kare Kare, hata error) {
	k.kilit.Lock()
	k.kare, k.hata = kare, hata
	k.kilit.Unlock()
	k.degisti <- struct{}{}
}

func okuBul(t *testing.T, b *Baglanti, aranan string) {
	t.Helper()
	var biriken strings.Builder
	bitti := make(chan error, 1)
	go func() {
		p := make([]byte, 4096)
		for !strings.Contains(biriken.String(), aranan) {
			n, err := b.Read(p)
			biriken.Write(p[:n])
			if err != nil {
				bitti <- err
				return
			}
		}
		bitti <- nil
	}()
	select {
	case err := <-bitti:
		if err != nil {
			t.Fatalf("%q gelmeden bitti (%v): %q", aranan, err, biriken.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%q gelmedi", aranan)
	}
}

func TestBaglantiYansitirYazarVeBiter(t *testing.T) {
	k := &sahteKaynak{kare: kare(900, "bir"), degisti: make(chan struct{}, 1)}
	b, err := Bagla(t.Context(), k)
	if err != nil {
		t.Fatal(err)
	}
	okuBul(t, b, "gecmis-400-900")
	k.degistir(kare(900, "iki"), nil)
	okuBul(t, b, "iki")
	if n, err := b.Write([]byte("ls\r")); n != 3 || err != nil || k.yazilan != "ls\r" {
		t.Fatalf("yazma: %d %v %q", n, err, k.yazilan)
	}
	if b.Kimlik() != "" || b.Boyutla(10, 10) != nil {
		t.Fatal("yansıtılan terminal tmux oturumu gibi davrandı")
	}
	k.degistir(Kare{}, ErrBitti)
	if _, err := io.ReadAll(b); err != nil {
		t.Fatalf("kapanan terminal hata verdi: %v", err)
	}
	select {
	case <-b.Bitti():
	case <-time.After(5 * time.Second):
		t.Fatal("bitiş haber verilmedi")
	}
	_, _ = b.Close(), b.Close()
	if k.kapandi != 1 {
		t.Fatalf("kaynak %d kez kapandı", k.kapandi)
	}
}

func TestBaglantiOkunmazkenKapanir(t *testing.T) {
	k := &sahteKaynak{kare: kare(0, "bir"), degisti: make(chan struct{}, 1)}
	b, err := Bagla(t.Context(), k)
	if err != nil {
		t.Fatal(err)
	}
	bitti := make(chan struct{})
	go func() { _ = b.Close(); close(bitti) }()
	select {
	case <-bitti:
	case <-time.After(5 * time.Second):
		t.Fatal("okuyan yokken kapanmadı")
	}
}

func TestIlkKareOkunamazsaAcilmaz(t *testing.T) {
	izin := errors.New("izin yok")
	k := &sahteKaynak{hata: izin}
	if _, err := Bagla(t.Context(), k); !errors.Is(err, izin) || k.kapandi != 1 {
		t.Fatalf("hata %v, kapanma %d", err, k.kapandi)
	}
}
