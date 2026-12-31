package pencere

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
)

type sahteSekmeler struct {
	acilan      string
	terminaller []ajan.OrcaTerminali
	ekran       []string
	yazilan     []string
}

func (s *sahteSekmeler) Ac(_ context.Context, uc string) (ayna.Kaynak, error) {
	s.acilan = uc
	return nil, nil
}
func (s *sahteSekmeler) Terminaller(context.Context) ([]ajan.OrcaTerminali, error) {
	return slices.Clone(s.terminaller), nil
}
func (s *sahteSekmeler) TerminalEkrani(context.Context, string) ([]string, error) {
	return s.ekran, nil
}
func (s *sahteSekmeler) TerminaleYaz(_ context.Context, tutamac, yazi string) error {
	s.yazilan = append(s.yazilan, tutamac+"<"+yazi)
	return nil
}

func TestAc(t *testing.T) {
	t.Parallel()
	s := kur(t,
		"100 1 ben 100 100 ?? "+itermSunucusu,
		"101 100 0 101 102 ttys001 /usr/bin/login",
		"102 101 ben 102 102 ttys001 -zsh",
		"200 1 ben 200 200 ?? /Applications/Orca.app/Contents/Frameworks/orca-terminal-host",
		"201 200 0 201 202 ttys002 /usr/bin/login",
		"202 201 ben 202 202 ttys002 /usr/local/bin/node",
		"301 200 0 301 302 ttys003 /usr/bin/login",
		"302 301 ben 302 302 ttys003 -zsh",
		"401 200 0 401 402 ttys004 /usr/bin/login",
		"402 401 ben 402 402 ttys004 -zsh",
		"500 1 ben 500 500 ?? /System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal",
		"501 500 0 501 502 ttys005 /usr/bin/login",
		"502 501 ben 502 502 ttys005 -zsh",
	)
	an := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, uc := range []string{"ttys001", "ttys002", "ttys003", "ttys004", "ttys005"} {
		s.yaz("dev/"+uc, "")
		if err := os.Chtimes(s.yol("dev/"+uc), an, an); err != nil {
			t.Fatal(err)
		}
	}
	s.yaz("ortam", "202 node a.js ORCA_TERMINAL_HANDLE=term_program ANAHTAR=x\n302 -zsh\n402 -zsh\n")
	s.yaz("klasorler", "p302\nn/ornek/yaver\np402\nn/ornek/magaza\n")
	sekmeler := &sahteSekmeler{terminaller: []ajan.OrcaTerminali{
		// Çalışan programınki ortamından bilinir; klasörü ve zamanı tutsa da başkasına verilmez.
		{Tutamac: "term_program", Klasor: "/ornek/yaver", SonCikti: an},
		{Tutamac: "term_kabuk", Klasor: "/ornek/yaver", SonCikti: an.Add(200 * time.Millisecond)},
		{Tutamac: "term_baska-zaman", Klasor: "/ornek/magaza", SonCikti: an.Add(5 * time.Minute)},
		{Tutamac: "term_baska-klasor", Klasor: "/ornek/diger", SonCikti: an},
	}}
	Yansitanlar(sekmeler, sekmeler)(s.k)
	ctx := context.Background()

	if _, err := s.k.Ac(ctx, "pencere-ttys001-101"); err != nil || sekmeler.acilan != "ttys001" {
		t.Fatalf("iTerm sekmesi: %q %v", sekmeler.acilan, err)
	}
	for id, tutamac := range map[string]string{"pencere-ttys002-201": "term_program", "pencere-ttys003-301": "term_kabuk"} {
		kaynak, err := s.k.Ac(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		sekmeler.yazilan = nil
		if err := kaynak.Yaz(ctx, []byte("a")); err != nil || !slices.Equal(sekmeler.yazilan, []string{tutamac + "<a"}) {
			t.Errorf("%s yanlış terminale yazdı: %q %v", id, sekmeler.yazilan, err)
		}
	}
	// Eşinden emin olunamayan kabuk ve içini vermeyen uygulama açılmaz.
	for _, id := range []string{"pencere-ttys004-401", "pencere-ttys005-501"} {
		if _, err := s.k.Ac(ctx, id); !errors.Is(err, ErrYansitilamaz) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if _, err := s.k.Ac(ctx, "pencere-ttys001-999"); !errors.Is(err, ErrPencereYok) {
		t.Errorf("olmayan pencere: %v", err)
	}
	liste, err := s.k.Listele(ctx)
	if err != nil {
		t.Fatal(err)
	}
	acilir := map[string]bool{}
	for _, p := range liste {
		acilir[p.ID] = p.Acilir
	}
	if !acilir["pencere-ttys001-101"] || !acilir["pencere-ttys002-201"] || !acilir["pencere-ttys003-301"] || acilir["pencere-ttys004-401"] || acilir["pencere-ttys005-501"] {
		t.Errorf("açılabilenler: %v", acilir)
	}
	// Orca'daki ajan pencere sayılmaz, yalnızca terminalinin tutamacı verilir.
	s.yaz("surecler", strings.ReplaceAll(s.oku("surecler"), "/usr/local/bin/node", "/usr/local/bin/claude"))
	liste, err = s.k.Listele(ctx)
	i := slices.IndexFunc(liste, func(p Pencere) bool { return p.ID == "pencere-ttys002-201" })
	if err != nil || i < 0 || liste[i].OrcaTutamaci != "term_program" || !liste[i].Acilir {
		t.Fatalf("Orca'daki ajanın terminali: %+v %v", liste, err)
	}
	// İki aday varsa hiçbiri seçilmez.
	sekmeler.terminaller = append(sekmeler.terminaller, ajan.OrcaTerminali{Tutamac: "term_ikinci", Klasor: "/ornek/yaver", SonCikti: an})
	if _, err := s.k.Ac(ctx, "pencere-ttys003-301"); !errors.Is(err, ErrYansitilamaz) {
		t.Errorf("belirsiz eşleşme açıldı: %v", err)
	}
}

func TestOrcaSekmesiDegisiniceOkunur(t *testing.T) {
	t.Parallel()
	yol := t.TempDir() + "/uc"
	if err := os.WriteFile(yol, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &orcaSekmesi{orca: &sahteSekmeler{ekran: []string{"$ ls   ", "a\x1b[2J"}}, tutamac: "term_a", uc: yol}
	k, err := s.Oku(t.Context())
	if err != nil || !slices.Equal(k.Satirlar, []string{"$ ls", "a [2J"}) || k.Satir != 2 || k.Sutun != 5 || k.ImlecBiliniyorMu {
		t.Fatalf("%+v %v", k, err)
	}
	bekle := func() time.Duration {
		t.Helper()
		bas := time.Now()
		if err := s.Bekle(t.Context()); err != nil {
			t.Fatal(err)
		}
		return time.Since(bas)
	}
	yeni := time.Now().Add(time.Minute)
	if err := os.Chtimes(yol, yeni, yeni); err != nil {
		t.Fatal(err)
	}
	if sure := bekle(); sure > orcaYenileme/2 {
		t.Errorf("değişiklik %v sonra görüldü", sure)
	}
	if _, err := s.Oku(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Orca ekranı geç çizmiş olabilir: bir kez daha, kısa süre sonra okunur.
	if sure := bekle(); sure > orcaYenileme/2 {
		t.Errorf("ikinci okuma %v sonra geldi", sure)
	}
	ctx, iptal := context.WithCancel(t.Context())
	iptal()
	if err := s.Bekle(ctx); err == nil {
		t.Error("kesilen bekleme sürdü")
	}
}
