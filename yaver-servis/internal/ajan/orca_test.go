package ajan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testAni = time.Date(2026, 12, 29, 9, 0, 0, 0, time.UTC)

// sahteOrca, komutları yazan ve yanıtlarını dosyadan veren bir uygulama paketidir. Testler
// geliştiricinin gerçek Orca'sını hiç çalıştırmaz.
type sahteOrca struct {
	t      *testing.T
	klasor string
	orca   *Orca
}

const sahteArac = `#!/bin/sh
echo "$*" >> "KLASOR/komutlar"
env > "KLASOR/ortam"
[ -f "KLASOR/bekle" ] && sleep 30
cat "KLASOR/$1-$2.json" 2>/dev/null
[ -f "KLASOR/$1-$2.json" ]
`

func yeniSahteOrca(t *testing.T) *sahteOrca {
	t.Helper()
	s := &sahteOrca{t: t, klasor: t.TempDir()}
	paket := filepath.Join(s.klasor, "Orca.app")
	if err := os.MkdirAll(filepath.Dir(paket+paketIci), 0o700); err != nil {
		t.Fatal(err)
	}
	s.yaz("Orca.app"+paketIci, strings.ReplaceAll(sahteArac, "KLASOR", s.klasor))
	s.yaz("ac", "#!/bin/sh\necho \"ac $*\" >> '"+s.klasor+"/komutlar'\n")
	s.orca = YeniOrca(Adaylar(filepath.Join(s.klasor, "Yok.app"), paket), AcYolu(filepath.Join(s.klasor, "ac")),
		KomutSuresi(10*time.Second), Saat(func() time.Time { return testAni }))
	return s
}

func (s *sahteOrca) yaz(ad, icerik string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.klasor, ad), []byte(icerik), 0o700); err != nil {
		s.t.Fatal(err)
	}
}

func (s *sahteOrca) komutlar() string {
	yol := filepath.Join(s.klasor, "komutlar")
	icerik, _ := os.ReadFile(yol)
	_ = os.Remove(yol)
	return strings.ReplaceAll(strings.TrimSpace(string(icerik)), s.klasor, "")
}

// Orca 1.4.321 ve 1.4.324'ün verdiği biçim; adlar uydurmadır.
const ajanListesi = `{"id":"x","ok":true,"result":{"agents":[
 {"orcaSessionId":"1","kind":"terminal","agent":"claude","state":"working","worktreeId":"d1::/ornek/yaver","workspace":"gelistirme","repo":"yaver","hostId":"local","paneKey":"s1:y1","title":"Ajan listesi","lastAssistantMessage":null,"updatedAt":1798534800000},
 {"orcaSessionId":"2","kind":"chat","agent":"codex","state":"waiting","worktreeId":"d2::/ornek/magaza","workspace":"main","repo":"magaza","paneKey":"sohbet-2:y2","title":"Giriş","lastAssistantMessage":"**Bitti.** ` + "`main`" + ` dalına alayım mı?","updatedAt":1798534700000},
 {"kind":"terminal","agent":"claude","state":"blocked","worktreeId":"d1::/ornek/yaver","workspace":"dal","repo":"yaver","paneKey":"s3:y3","terminalHandle":"term_3-c","title":"İzin","updatedAt":1798534600000},
 {"kind":"chat","agent":"claude","state":"done","worktreeId":"yuzen","workspace":"Floating workspace","repo":null,"paneKey":"sohbet-4:y4","title":"Soru","updatedAt":1798534500000},
 {"kind":"chat","agent":"claude","state":"done","workspace":"main","repo":"eski","paneKey":"sohbet-5:y5","title":"Dünden önce","updatedAt":1798440000000},
 {"kind":"chat","agent":"claude","state":"yeni-durum","workspace":"main","repo":"x","paneKey":"sohbet-6:y6","title":"?","updatedAt":1798534500000},
 {"kind":"terminal","agent":"claude","state":"working","workspace":"main","repo":"x","paneKey":null,"title":"?","updatedAt":1798534500000}
],"truncated":false}}`

func TestOrcaListele(t *testing.T) {
	t.Setenv("ORCA_ENVIRONMENT", "baska-mac")
	s := yeniSahteOrca(t)
	s.yaz("agent-list.json", ajanListesi)
	ajanlar, err := s.orca.Listele(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if k := kimlikler(ajanlar); k != "orca-sohbet-2:y2 orca-s3:y3 orca-s1:y1 orca-sohbet-4:y4" {
		t.Fatalf("beklenmeyen ajanlar: %s", k)
	}
	beklenen := Ajan{
		ID: "orca-sohbet-2:y2", Kaynak: KaynakOrca, Ajan: "codex", Durum: DurumBekliyor, Baslik: "Giriş", Proje: "magaza", Dal: "main",
		Mesaj: "Bitti. main dalına alayım mı?", Zaman: time.UnixMilli(1798534700000).UTC(),
	}
	if ajanlar[0] != beklenen {
		t.Fatalf("beklenen %+v\nalınan %+v", beklenen, ajanlar[0])
	}
	if a := ajanlar[3]; a.Proje != "" || a.Dal != "" {
		t.Fatalf("yüzen alan proje sayılmamalıydı: %+v", a)
	}
	if k := s.komutlar(); k != "agent list --json" {
		t.Fatalf("beklenmeyen komutlar: %s", k)
	}
	// Orca'nın içinden açılmış bir Yaver aracı başka bir Mac'e yönlendirmemeli.
	if ortam, _ := os.ReadFile(filepath.Join(s.klasor, "ortam")); strings.Contains(string(ortam), "ORCA_") {
		t.Fatal("ORCA_ değişkenleri araca geçmemeliydi")
	}
}

func TestOrcaYanitVermezse(t *testing.T) {
	bos := YeniOrca(Adaylar(filepath.Join(t.TempDir(), "Orca.app")))
	if _, err := bos.Listele(context.Background()); bos.Var() || !errors.Is(err, ErrOrcaYok) {
		t.Fatalf("kurulu olmayan Orca: %v", err)
	}

	s := yeniSahteOrca(t)
	if !s.orca.Var() {
		t.Fatal("ikinci aday bulunmalıydı")
	}
	s.yaz("agent-list.json", `{"ok":false,"error":{"code":"runtime_unavailable","message":"/gizli/yol"}}`)
	if _, err := s.orca.Listele(context.Background()); !errors.Is(err, ErrOrcaYok) {
		t.Fatalf("kapalı Orca: %v", err)
	}
	for ad, yanit := range map[string]string{
		"bozuk": `{"ok":tr`, "boş": ``, "başka biçim": `{"ok":true,"result":{"agents":{"a":1}}}`, "başka hata": `{"ok":false,"error":{"code":"x","message":"/gizli/yol"}}`,
	} {
		s.yaz("agent-list.json", yanit)
		if ajanlar, err := s.orca.Listele(context.Background()); err == nil || errors.Is(err, ErrOrcaYok) || ajanlar != nil || strings.Contains(err.Error(), "gizli") {
			t.Errorf("%s: %v %v", ad, ajanlar, err)
		}
	}
	s.yaz("agent-list.json", `{"ok":true,"result":{"agents":[]},"x":"`+strings.Repeat("a", azamiCiktiBayti)+`"}`)
	if _, err := s.orca.Listele(context.Background()); !errors.Is(err, errCiktiBuyuk) {
		t.Fatalf("büyük yanıt reddedilmeliydi: %v", err)
	}

	s.yaz("bekle", "")
	s.orca.komutSuresi = 200 * time.Millisecond
	basla := time.Now()
	if _, err := s.orca.Listele(context.Background()); !errors.Is(err, context.DeadlineExceeded) || time.Since(basla) > 5*time.Second {
		t.Fatalf("takılan araç kapatılmalıydı: %v (%v)", err, time.Since(basla))
	}
}

func TestOrcaGoster(t *testing.T) {
	s := yeniSahteOrca(t)
	s.yaz("agent-list.json", ajanListesi)
	s.yaz("terminal-list.json", `{"ok":true,"result":{"terminals":[
	 {"handle":"term_uyuyan","tabId":"s1","leafId":"y1","connected":false},
	 {"handle":"term_1-a","tabId":"s1","leafId":"y1","connected":true},
	 {"handle":"term_9","tabId":"s9","leafId":"y9","connected":true}]}}`)
	s.yaz("terminal-switch.json", `{"ok":true,"result":{}}`)
	s.yaz("worktree-activate.json", `{"ok":true,"result":{}}`)
	const liste, ac = "agent list --json\n", "\nac /Orca.app"

	for _, o := range []struct{ ad, id, komutlar string }{
		{"tutamacı aranan terminal", "orca-s1:y1", liste + "terminal list --json\nterminal switch --terminal term_1-a --json" + ac},
		{"tutamacı bilinen terminal", "orca-s3:y3", liste + "terminal switch --terminal term_3-c --json" + ac},
		{"sohbet", "orca-sohbet-2:y2", liste + "worktree activate --worktree id:d2::/ornek/magaza --json" + ac},
		{"depoya bağlı olmayan sohbet", "orca-sohbet-4:y4", liste + "ac /Orca.app"},
	} {
		if err := s.orca.Goster(context.Background(), o.id); err != nil {
			t.Errorf("%s: %v", o.ad, err)
		}
		if k := s.komutlar(); k != o.komutlar {
			t.Errorf("%s: beklenen\n%s\nalınan\n%s", o.ad, o.komutlar, k)
		}
	}

	// Listede olmayan kimlik hiçbir komuta geçmez.
	for _, id := range []string{"", "orca-", "s1:y1", "orca-yok:yok", "terminal-yaver", "orca---help"} {
		if err := s.orca.Goster(context.Background(), id); !errors.Is(err, ErrAjanYok) {
			t.Errorf("%q: %v", id, err)
		}
		if k := s.komutlar(); k != "" && k != "agent list --json" {
			t.Errorf("%q komut çalıştırmamalıydı: %s", id, k)
		}
	}

	// Terminali uyuyan ajanın çalışma alanı açılır.
	s.yaz("terminal-list.json", `{"ok":true,"result":{"terminals":[]}}`)
	if err := s.orca.Goster(context.Background(), "orca-s1:y1"); err != nil || !strings.Contains(s.komutlar(), "worktree activate --worktree id:d1::/ornek/yaver") {
		t.Errorf("uyuyan ajan: %v", err)
	}
	// Geçilemediyse Orca öne getirilmez: kullanıcı yanlış ajana bakardı.
	s.yaz("terminal-switch.json", `{"ok":false,"error":{"code":"x"}}`)
	if err := s.orca.Goster(context.Background(), "orca-s3:y3"); err == nil || strings.Contains(s.komutlar(), "ac ") {
		t.Errorf("geçilemeyen ajan hata vermeliydi: %v", err)
	}
}

// Orca 1.4.324'ün verdiği biçim; kimlikler ve adresler uydurmadır.
const (
	ortamListesi = `{"ok":true,"result":{"environments":[
	 {"id":"--help","name":"Ev","endpoints":[{"endpoint":"ws://100.64.0.1:6768"}]},
	 {"id":"o-baska","name":"Ev","endpoints":[{"endpoint":"::bozuk"},{"endpoint":"ws://100.64.0.7:6768"}]},
	 {"id":"o-ev","name":"adı önemsiz","endpoints":[{"endpoint":"wss://yedek.example.com"},{"endpoint":"ws://100.64.0.1:6768"}]}]}}`
	uzakTerminaller = `{"ok":true,"result":{"terminals":[
	 {"handle":"term_uyuyan","tabId":"s2","leafId":"y2","worktreeId":"d1::/ornek/yaver","connected":false},
	 {"handle":"--help","tabId":"s3","leafId":"y3","worktreeId":"d1::/ornek/yaver","connected":true},
	 {"handle":"term_1-a","tabId":"s1","leafId":"y1","worktreeId":"d1::/ornek/yaver","connected":true}]}}`
	buPencere = `{"ok":true,"result":{"windows":[{"windowKey":"main","view":{}},
	 {"windowKey":"iki","view":{"activeWorkspace":{"hostId":"runtime:o-ev","workspaceKey":"d1::/ornek/yaver"}}}]}}`
)

func evMi(anaMakine string) bool { return anaMakine == "100.64.0.1" }

func TestOrcaBuradaGoster(t *testing.T) {
	s := yeniSahteOrca(t)
	s.yaz("environment-list.json", ortamListesi)
	s.yaz("terminal-list.json", uzakTerminaller)
	s.yaz("terminal-switch.json", `{"ok":true,"result":{"focus":{"navigated":true}}}`)
	s.yaz("window-list.json", buPencere)
	const (
		ortam  = "environment list --json"
		liste  = ortam + "\nterminal list --environment o-ev --json"
		gecis  = liste + "\nterminal switch --environment o-ev --terminal term_1-a --json"
		pencer = "\nwindow list --json"
	)
	if err := s.orca.BuradaGoster(context.Background(), "orca-s1:y1", evMi); err != nil {
		t.Fatal(err)
	}
	if k := s.komutlar(); k != gecis+pencer+"\nac /Orca.app" {
		t.Fatalf("beklenmeyen komutlar:\n%s", k)
	}

	// Sohbet terminal listesinde yoktur; uyuyan ve tutamacı tuhaf terminale geçilmez.
	for _, id := range []string{"orca-sohbet-1:y", "orca-s2:y2", "orca-s3:y3"} {
		if err := s.orca.BuradaGoster(context.Background(), id, evMi); !errors.Is(err, ErrBuradaAcilmaz) {
			t.Errorf("%s: %v", id, err)
		}
		if k := s.komutlar(); k != liste {
			t.Errorf("%s hiçbir yeri değiştirmemeliydi:\n%s", id, k)
		}
	}
	for _, id := range []string{"", "orca-", "terminal-yaver"} {
		if err := s.orca.BuradaGoster(context.Background(), id, evMi); !errors.Is(err, ErrAjanYok) || s.komutlar() != "" {
			t.Errorf("%q: %v", id, err)
		}
	}
	if err := s.orca.BuradaGoster(context.Background(), "orca-s1:y1", func(string) bool { return false }); !errors.Is(err, ErrBuradaAcilmaz) || s.komutlar() != ortam {
		t.Errorf("eşli olmayan Mac: %v", err)
	}

	// Orca öbür Mac'in penceresini değiştirdiyse yanıtı aynıdır; bu Mac'te Orca öne getirilmez.
	for ad, pencere := range map[string]string{
		"başka bilgisayar": `{"ok":true,"result":{"windows":[{"view":{"activeWorkspace":{"hostId":"local","workspaceKey":"d1::/ornek/yaver"}}}]}}`,
		"başka proje":      `{"ok":true,"result":{"windows":[{"view":{"activeWorkspace":{"hostId":"runtime:o-ev","workspaceKey":"d2::/ornek/x"}}}]}}`,
		"pencere yok":      `{"ok":true,"result":{"windows":[]}}`,
	} {
		s.yaz("window-list.json", pencere)
		err := s.orca.BuradaGoster(context.Background(), "orca-s1:y1", evMi)
		if k := s.komutlar(); !errors.Is(err, ErrBuradaAcilmaz) || k != gecis+strings.Repeat(pencer, pencereDenemesi) {
			t.Errorf("%s: %v\n%s", ad, err, k)
		}
	}
	ctx, iptal := context.WithTimeout(context.Background(), 5*time.Second)
	iptal()
	if err := s.orca.BuradaGoster(ctx, "orca-s1:y1", evMi); err == nil {
		t.Error("vazgeçilen istek başarılı sayılmamalıydı")
	}
	s.komutlar()

	s.yaz("terminal-switch.json", `{"ok":false,"error":{"code":"x"}}`)
	if err := s.orca.BuradaGoster(context.Background(), "orca-s1:y1", evMi); err == nil || errors.Is(err, ErrBuradaAcilmaz) || s.komutlar() != gecis {
		t.Errorf("geçiş hatası: %v", err)
	}
	s.yaz("environment-list.json", `{"ok":false,"error":{"code":"runtime_unavailable"}}`)
	if err := s.orca.BuradaGoster(context.Background(), "orca-s1:y1", evMi); !errors.Is(err, ErrOrcaYok) {
		t.Errorf("kapalı Orca: %v", err)
	}
}

func TestOrcaTelefonEsli(t *testing.T) {
	s := yeniSahteOrca(t)
	for yanit, beklenen := range map[string]bool{
		`{"ok":true,"result":{"devices":[{"name":"Mac","scope":"runtime"},{"name":"Telefon","scope":"mobile"}]}}`: true,
		`{"ok":true,"result":{"devices":[{"name":"mobile","scope":"runtime"}]}}`:                                  false,
		`{"ok":true,"result":{}}`: false,
	} {
		s.yaz("pair-devices.json", yanit)
		if esli, err := s.orca.TelefonEsli(context.Background()); err != nil || esli != beklenen {
			t.Errorf("%s: %v %v", yanit, esli, err)
		}
	}
	s.yaz("pair-devices.json", `{"ok":false,"error":{"code":"unknown_command"}}`)
	if esli, err := s.orca.TelefonEsli(context.Background()); err == nil || esli {
		t.Error("eski Orca hata vermeliydi")
	}
}

func TestMesajDuzelt(t *testing.T) {
	uzun := strings.Repeat("a", 199)
	for mesaj, beklenen := range map[string]string{
		"": "", " **a** `b` ": "a b", uzun: uzun + "…", uzun + ".": uzun + ".", uzun + "aa": uzun + "aa",
	} {
		if m := mesajDuzelt(mesaj); m != beklenen {
			t.Errorf("%q: %q", mesaj, m)
		}
	}
}
