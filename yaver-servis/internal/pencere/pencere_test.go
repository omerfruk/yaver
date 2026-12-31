package pencere

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

const (
	itermSunucusu = "/Users/ornek/Library/Application Support/iTerm2/iTermServer-3.7.11"
	oturumKimligi = "w0t2p0:0A1B2C3D-0000-4000-8000-00000000ABCD"
)

// sahte, sistem komutlarının yerine geçen betiklerdir. Her satır: pid ppid uid pgid tpgid tty komut.
type sahte struct {
	t      *testing.T
	klasor string
	k      *Kaynak
}

func kur(t *testing.T, surecler ...string) *sahte {
	t.Helper()
	s := &sahte{t: t, klasor: t.TempDir()}
	aygitlar := filepath.Join(s.klasor, "dev")
	if err := os.Mkdir(aygitlar, 0o700); err != nil {
		t.Fatal(err)
	}
	uid := strconv.Itoa(os.Getuid())
	s.yaz("surecler", strings.ReplaceAll(strings.Join(surecler, "\n")+"\n", " ben ", " "+uid+" "))
	s.yaz("komutlar", "")
	s.yaz("ortam", "")
	s.yaz("klasorler", "")
	s.betik("ps", `case "$1" in -axo) cat surecler;; -E) echo "$6" >> ortami-sorulan; cat ortam;; *) cat komutlar;; esac`)
	s.betik("lsof", "cat klasorler; exit 1")
	s.betik("open", `for a in "$@"; do echo "$a"; done > acilan; [ ! -e acilmaz ]`)
	s.k = Yeni(Komutlar(s.yol("ps"), s.yol("lsof"), s.yol("open")), Claude(s.yol("yok"), s.yol("claude")), Aygitlar(aygitlar), Ev("/Users/ornek"))
	return s
}

func (s *sahte) yol(ad string) string { return filepath.Join(s.klasor, ad) }

func (s *sahte) yaz(ad, icerik string) {
	s.t.Helper()
	if err := os.WriteFile(s.yol(ad), []byte(icerik), 0o600); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sahte) betik(ad, govde string) {
	s.t.Helper()
	if err := os.WriteFile(s.yol(ad), []byte("#!/bin/sh\ncd '"+s.klasor+"'\n"+govde+"\n"), 0o700); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sahte) hareket(uc string, once time.Duration) {
	s.t.Helper()
	s.yaz("dev/"+uc, "")
	an := time.Now().Add(-once)
	if err := os.Chtimes(s.yol("dev/"+uc), an, an); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sahte) liste() []Pencere {
	s.t.Helper()
	liste, err := s.k.Listele(context.Background())
	if err != nil {
		s.t.Fatal(err)
	}
	return liste
}

func (s *sahte) oku(ad string) string {
	veri, _ := os.ReadFile(s.yol(ad))
	return string(veri)
}

// ornekMac: iTerm'de Claude, bir betik ve boş kabuk; Terminal'de vim.
func ornekMac(t *testing.T) *sahte {
	s := kur(t,
		"1 0 0 1 0 ?? /sbin/launchd",
		"50 1 ben 50 0 ?? "+itermSunucusu,
		"100 50 0 100 102 ttys001 /usr/bin/login", "101 100 ben 101 102 ttys001 -zsh", "102 101 ben 102 102 ttys001 claude",
		"103 102 ben 102 102 ttys001 npm exec @ornek/arac@latest",
		"200 50 0 200 202 ttys002 /usr/bin/login", "201 200 ben 201 202 ttys002 -zsh", "202 201 ben 202 202 ttys002 /opt/homebrew/bin/node",
		"300 50 0 300 301 ttys003 /usr/bin/login", "301 300 ben 301 301 ttys003 -zsh",
		"60 1 ben 60 0 ?? /System/Applications/Utilities/Terminal.app/Contents/MacOS/Terminal",
		"400 60 0 400 402 ttys004 /usr/bin/login", "401 400 ben 401 402 ttys004 -zsh", "402 401 ben 402 402 ttys004 /usr/bin/vim",
	)
	s.yaz("klasorler", "p102\nfcwd\nn/ornek/yaver\np202\nfcwd\nn/ornek/site\np301\nfcwd\nn/Users/ornek\n")
	s.yaz("komutlar", "202 /opt/homebrew/bin/node /ornek/site/sunucu.js --parola=cokgizli\n402 /usr/bin/vim gizli-not.txt\n")
	s.betik("claude", `[ "$*" = "agents --json" ] || exit 2; [ "$DISABLE_AUTOUPDATER" = 1 ] || exit 3; echo '[{"pid":102,"name":"Güncelleme  takılması","status":"waiting"},{"pid":9,"name":"başka"},{"name":"arka plan","state":"blocked"}]'`)
	for i, once := range []time.Duration{3 * time.Hour, time.Minute, 2 * time.Hour, time.Hour} {
		s.hareket("ttys00"+strconv.Itoa(i+1), once)
	}
	return s
}

func TestListele(t *testing.T) {
	t.Parallel()
	s := ornekMac(t)
	liste := s.liste()
	for i, b := range []Pencere{
		{ID: "pencere-ttys002-200", Program: "sunucu.js", Klasor: "site", Uygulama: "iTerm"},
		{ID: "pencere-ttys004-400", Program: "vim", Uygulama: "Terminal"},
		{ID: "pencere-ttys003-300", Program: "zsh", Kabuk: true, Klasor: "~", Uygulama: "iTerm"},
		{ID: "pencere-ttys001-100", Program: "claude", Ajan: "claude", Durum: ajan.DurumBekliyor, Baslik: "Güncelleme takılması", Klasor: "yaver", Uygulama: "iTerm"},
	} {
		if i >= len(liste) {
			t.Fatalf("eksik liste: %+v", liste)
		}
		a := liste[i]
		if a.ID != b.ID || a.Program != b.Program || a.Kabuk != b.Kabuk || a.Ajan != b.Ajan || a.Durum != b.Durum || a.Baslik != b.Baslik || a.Klasor != b.Klasor || a.Uygulama != b.Uygulama || a.Zaman.IsZero() {
			t.Errorf("%d. sırada beklenen %+v, alınan %+v", i, b, a)
		}
		// Argümanlarda parola ve dosya adı olabilir.
		if metin := strings.Join([]string{a.Program, a.Baslik, a.Klasor}, " "); strings.Contains(metin, "gizli") {
			t.Errorf("argüman listeye girdi: %s", metin)
		}
	}
	if len(liste) != 4 {
		t.Errorf("4 pencere bekleniyordu: %+v", liste)
	}
	if s.oku("ortami-sorulan") != "" {
		t.Error("listelemek için kimsenin ortamına bakılmamalıydı")
	}
}

func TestPencereOlmayanlarListelenmez(t *testing.T) {
	t.Parallel()
	const orcaci = "/Users/ornek/Library/Application Support/orca/x/Orca Agents.app/Contents/MacOS/Orca Agents"
	s := kur(t,
		"70 1 ben 70 0 ?? "+orcaci, "71 70 ben 70 0 ?? /Users/ornek/Library/Application Support/orca/x/Orca Agents.app/Contents/Resources/bin/orca-terminal-host",
		// Orca'nın kendi ajanı ondan gelir; boş kabuğu buradan.
		"110 71 0 110 111 ttys010 login", "111 110 ben 111 111 ttys010 claude",
		"120 71 0 120 121 ttys011 login", "121 120 ben 121 121 ttys011 -zsh",
		// tmux'un içi, tmux'u gösteren pencere, ssh ile gelen, Yaver'in telefona açtığı, Claude'un arka plan işi, başka hesap.
		"80 1 ben 80 0 ?? tmux", "130 80 ben 130 130 ttys012 -zsh",
		"50 1 ben 50 0 ?? "+itermSunucusu, "140 50 ben 140 141 ttys013 -zsh", "141 140 ben 141 141 ttys013 tmux",
		"85 1 0 85 0 ?? /usr/sbin/sshd-session", "150 85 ben 150 150 ttys014 -zsh",
		"86 1 ben 86 0 ?? /Applications/Yaver.app/Contents/MacOS/yaver-servis", "160 86 ben 160 160 ttys015 -zsh",
		"87 1 ben 87 0 ?? /Users/ornek/.local/share/claude/surum/claude.app/Contents/MacOS/claude", "170 87 ben 170 170 ttys016 claude",
		"180 50 4242 180 180 ttys017 -zsh",
		"bozuk satır", "",
	)
	if liste := s.liste(); len(liste) != 1 || liste[0].ID != "pencere-ttys011-120" || liste[0].Uygulama != "Orca" || !liste[0].Kabuk {
		t.Fatalf("yalnızca Orca'daki kabuk kalmalıydı: %+v", liste)
	}
	if err := s.k.Goster(context.Background(), "pencere-ttys011-120"); err != nil || s.oku("acilan") != "/Applications/Orca.app\n" {
		t.Fatalf("Orca öne gelmeliydi: %v %q", err, s.oku("acilan"))
	}
}

// Claude yoksa, eskiyse ya da bozuk yanıt verirse pencere yine görünür.
func TestClaudeBilgisizdeOlur(t *testing.T) {
	t.Parallel()
	for _, govde := range []string{"exit 1", "echo 'bozuk'", `echo '[{"pid":102,"status":"yeni-durum"}]'`, ""} {
		s := ornekMac(t)
		if govde == "" {
			if err := os.Remove(s.yol("claude")); err != nil {
				t.Fatal(err)
			}
		} else {
			s.betik("claude", govde)
		}
		i := slices.IndexFunc(s.liste(), func(p Pencere) bool { return p.Ajan == "claude" && p.Baslik == "" && p.Durum == "" })
		if i < 0 {
			t.Errorf("%q: pencere adsız ve durumsuz görünmeliydi", govde)
		}
	}
}

func TestGoster(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := ornekMac(t)
	goster := func(id, beklenen string) {
		t.Helper()
		if err := s.k.Goster(ctx, id); err != nil {
			t.Fatal(err)
		}
		if acilan := strings.ReplaceAll(strings.TrimSpace(s.oku("acilan")), "\n", " "); acilan != beklenen {
			t.Fatalf("%s: beklenen %q, alınan %q", id, beklenen, acilan)
		}
	}
	s.yaz("ortam", "claude GIZLI_ANAHTAR=abc ITERM_SESSION_ID="+oturumKimligi+" LANG=tr\n")
	goster("pencere-ttys001-100", "-b com.googlecode.iterm2 iterm2:reveal?sessionid="+oturumKimligi)
	if s.oku("ortami-sorulan") != "102\n" {
		t.Fatalf("yalnızca o pencerenin programına bakılmalıydı: %q", s.oku("ortami-sorulan"))
	}
	goster("pencere-ttys004-400", "/System/Applications/Utilities/Terminal.app")

	// macOS kabuğun ortamını göstermez; kurala uymayan kimlik de adrese konmaz.
	for _, ortam := range []string{"-zsh\n", "x ITERM_SESSION_ID=w0t0p0:x&command=rm\n", "x BASKA_ITERM_SESSION_ID=" + oturumKimligi + "\n"} {
		s.yaz("ortam", ortam)
		goster("pencere-ttys003-300", "-b com.googlecode.iterm2")
	}

	s.yaz("acilan", "")
	// Uç birim yeniden kullanılmış olabilir: sürecin numarası da tutmalıdır.
	for _, id := range []string{"pencere-ttys001-999", "pencere-ttys009-100", "pencere-", "orca-a"} {
		if err := s.k.Goster(ctx, id); !errors.Is(err, ErrPencereYok) {
			t.Errorf("%s: ErrPencereYok bekleniyordu: %v", id, err)
		}
	}
	if s.oku("acilan") != "" {
		t.Fatal("olmayan pencere için uygulama açılmamalıydı")
	}
	s.yaz("acilmaz", "")
	if err := s.k.Goster(ctx, "pencere-ttys004-400"); !errors.Is(err, ErrAcilamadi) {
		t.Fatalf("ErrAcilamadi bekleniyordu: %v", err)
	}
}

func TestSuz(t *testing.T) {
	t.Parallel()
	liste := Suz([]Pencere{
		{ID: "pencere-a", Program: "vi\nm", Baslik: strings.Repeat("x", 500), Durum: "uydurma"},
		{ID: "pencere-a"}, {ID: "orca-b"}, {ID: "pencere-../x"}, {ID: ""},
	})
	if len(liste) != 1 || liste[0].Program != "vi m" || len(liste[0].Baslik) > 210 || liste[0].Durum != "" {
		t.Fatalf("beklenmeyen liste: %+v", liste)
	}
	if len(Suz(nil)) != 0 || Suz(nil) == nil {
		t.Fatal("boş liste nil olmamalıydı")
	}
}
