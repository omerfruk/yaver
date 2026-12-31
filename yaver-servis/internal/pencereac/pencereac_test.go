package pencereac

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

// uzakMac, öbür Mac'in Yaver'idir. Her bağlantıyı sıradaki işle karşılar.
type uzakMac struct {
	t       *testing.T
	kilit   sync.Mutex
	isler   []func(*websocket.Conn)
	bagli   int
	biletKd int
}

func (u *uzakMac) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Host != "ornek-mac.tail1234.ts.net:7443" || r.Header.Get("Origin") != "https://bu-mac.tail1234.ts.net:7443" {
		u.t.Errorf("host %q, origin %q", r.Host, r.Header.Get("Origin"))
	}
	if r.URL.Path == "/api/bilet" {
		govde, _ := io.ReadAll(r.Body)
		if string(govde) != `{"tur":"terminal"}` || r.Header.Get("Content-Type") != "application/json" {
			u.t.Errorf("bilet isteği: %s", govde)
		}
		if u.biletKd != 0 {
			w.WriteHeader(u.biletKd)
			return
		}
		_, _ = io.WriteString(w, `{"bilet":"b1"}`)
		return
	}
	if r.URL.Path != "/ws/terminal" || r.URL.Query().Get("bilet") != "b1" || r.URL.Query().Get("pencere") != "pencere-ttys001-1" {
		u.t.Errorf("adres: %s", r.URL)
	}
	u.kilit.Lock()
	is_ := u.isler[min(u.bagli, len(u.isler)-1)]
	u.bagli++
	u.kilit.Unlock()
	soket, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		u.t.Error(err)
		return
	}
	is_(soket)
}

func durum(context.Context) (tailnet.Durum, error) {
	return tailnet.Durum{BuCihaz: tailnet.Cihaz{DNSAdi: "Bu-Mac.tail1234.ts.net"}, Cihazlar: []tailnet.Cihaz{{DNSAdi: "Ornek-Mac.tail1234.ts.net"}}}, nil
}

func goster(t *testing.T, u *uzakMac, girdi io.Reader, degistir ...func(*Istek)) (cikti string, err error) {
	t.Helper()
	sunucu := httptest.NewServer(u)
	defer sunucu.Close()
	var y strings.Builder
	geriKondu := false
	i := Istek{
		Mac: "ornek-mac.tail1234.ts.net.", ID: "pencere-ttys001-1", Durum: durum, Kapi: 7443, Girdi: girdi, Cikti: &y, ara: time.Millisecond,
		Ham: func() (func(), error) { return func() { geriKondu = true }, nil },
		Yol: &http.Transport{DialTLSContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", sunucu.Listener.Addr().String())
		}},
	}
	for _, f := range degistir {
		f(&i)
	}
	ctx, iptal := context.WithTimeout(t.Context(), 10*time.Second)
	defer iptal()
	err = Goster(ctx, i)
	if ctx.Err() != nil {
		t.Fatal("bitmedi")
	}
	if u.bagli > 0 && !geriKondu {
		t.Error("terminalin kipi geri konmadı")
	}
	return y.String(), err
}

func kapat(kod websocket.StatusCode) func(*websocket.Conn) {
	return func(s *websocket.Conn) { _ = s.Close(kod, "") }
}

func TestGosterIkiYonuTasir(t *testing.T) {
	t.Parallel()
	girdi, yaz := io.Pipe()
	u := &uzakMac{t: t, isler: []func(*websocket.Conn){func(s *websocket.Conn) {
		ctx := t.Context()
		_ = s.Write(ctx, websocket.MessageText, []byte(`{"tip":"oturum"}`))
		_ = s.Write(ctx, websocket.MessageBinary, []byte("$ "))
		go func() { _, _ = yaz.Write([]byte("ls\r")) }()
		if _, veri, err := s.Read(ctx); err != nil || string(veri) != "ls\r" {
			t.Errorf("yazılan: %q %v", veri, err)
		}
		_ = s.Write(ctx, websocket.MessageBinary, []byte("a b"))
		_ = s.Close(websocket.StatusNormalClosure, "oturum-bitti")
	}}}
	cikti, err := goster(t, u, girdi)
	if err != nil || cikti != "$ a b"+toparla {
		t.Fatalf("%q %v", cikti, err)
	}
}

func TestIzinVerilinceKendiligindenAcilir(t *testing.T) {
	t.Parallel()
	u := &uzakMac{t: t, isler: []func(*websocket.Conn){kapat(4470), kapat(4470), func(s *websocket.Conn) {
		_ = s.Write(t.Context(), websocket.MessageBinary, []byte("açıldı"))
		_ = s.Close(websocket.StatusNormalClosure, "")
	}}}
	girdi, _ := io.Pipe()
	cikti, err := goster(t, u, girdi)
	if err != nil || strings.Count(cikti, "izin bekleniyor") != 1 || !strings.Contains(cikti, "açıldı") {
		t.Fatalf("%q %v", cikti, err)
	}
}

func TestAcilamayinca(t *testing.T) {
	t.Parallel()
	for ad, d := range map[string]struct {
		isle     func(*websocket.Conn)
		bilet    int
		degistir func(*Istek)
		beklenen error
	}{
		"izin yok":      {isle: kapat(4471), beklenen: nedenler[4471]},
		"API kapalı":    {isle: kapat(4472), beklenen: nedenler[4472]},
		"kapanmış":      {isle: kapat(4473), beklenen: nedenler[4473]},
		"ağ koptu":      {isle: func(s *websocket.Conn) { _ = s.CloseNow() }, beklenen: koptu},
		"eski Yaver":    {isle: kapat(1000), bilet: 404, beklenen: eski},
		"yabancı ad":    {isle: kapat(1000), degistir: func(i *Istek) { i.Mac = "yabanci.example" }, beklenen: macYok},
		"kural dışı ad": {isle: kapat(1000), degistir: func(i *Istek) { i.ID = "--help" }, beklenen: kimlikYok},
	} {
		t.Run(ad, func(t *testing.T) {
			t.Parallel()
			girdi, _ := io.Pipe()
			u := &uzakMac{t: t, isler: []func(*websocket.Conn){d.isle}, biletKd: d.bilet}
			degistir := []func(*Istek){}
			if d.degistir != nil {
				degistir = append(degistir, d.degistir)
			}
			if _, err := goster(t, u, girdi, degistir...); !errors.Is(err, d.beklenen) {
				t.Errorf("hata: %v", err)
			}
		})
	}
}
