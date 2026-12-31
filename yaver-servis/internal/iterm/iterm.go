// Package iterm, iTerm'de açık duran bir sekmeyi iTerm'in kendi API'siyle okur ve ona yazar
// (iterm2.com/python-api). Bağlantı bu Mac'in içindeki bir dosya soketidir, ağa çıkmaz.
package iterm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
)

// ErrKapali: iTerm'in API'si ayarlarından açılmamış.
var ErrKapali = errors.New("iTerm'in API'si kapalı")

const (
	// yoklama, değişiklik haberi gelmese de ekrana bakılan aralıktır: kapanan sekme haber vermez.
	yoklama    = 2 * time.Second
	azamiIleti = 16 << 20

	istekTampon   = 100
	istekHaber    = 103
	istekListe    = 106
	istekYaz      = 107
	gelenHaber    = 1000
	haberEkran    = 2 // NOTIFY_ON_SCREEN_UPDATE
	durumTamam    = 0
	durumOturumYo = 1
)

// Acici, sekmelere bağlanır.
type Acici struct {
	Soket string
	Betik Betik
}

func Yeni() *Acici {
	a := &Acici{Betik: osascript}
	if ev, err := os.UserHomeDir(); err == nil {
		a.Soket = filepath.Join(ev, "Library/Application Support/iTerm2/private/socket")
	}
	return a
}

// Ac, uç birimi (ttys003) gösteren sekmeyi açar.
func (a *Acici) Ac(ctx context.Context, uc string) (ayna.Kaynak, error) {
	// API kapalıyken izin sorulmasın: izin verilse de işe yaramaz.
	yokla, err := (&net.Dialer{}).DialContext(ctx, "unix", a.Soket)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKapali, err)
	}
	_ = yokla.Close()
	oturum, err := oturumBul(ctx, a.Betik, uc)
	if err != nil {
		return nil, err
	}
	if oturum == "" {
		return nil, ayna.ErrBitti
	}
	cerez, anahtar, err := cerezAl(ctx, a.Betik)
	if err != nil {
		return nil, err
	}
	istemci := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", a.Soket)
		},
	}}
	soket, yanit, err := websocket.Dial(ctx, "ws://localhost/", &websocket.DialOptions{
		HTTPClient:   istemci,
		Subprotocols: []string{"api.iterm2.com"},
		HTTPHeader: http.Header{
			"Origin": {"ws://localhost/"}, "x-iterm2-library-version": {"yaver 1.26"}, "x-iterm2-advisory-name": {"Yaver"},
			"x-iterm2-disable-auth-ui": {"true"}, "x-iterm2-cookie": {cerez}, "x-iterm2-key": {anahtar},
		},
	})
	if err != nil {
		if yanit != nil && yanit.StatusCode == http.StatusUnauthorized {
			return nil, ErrIzinYok
		}
		return nil, fmt.Errorf("iTerm'e bağlanılamadı: %w", err)
	}
	soket.SetReadLimit(azamiIleti)
	yasam, iptal := context.WithCancel(context.Background())
	s := &sekme{oturum: oturum, soket: soket, yasam: yasam, iptal: iptal, bekleyen: map[int64]chan []byte{}, degisti: make(chan struct{}, 1)}
	go s.dinle()
	haber := sayiEkle(sayiEkle(veriEkle(nil, 1, oturum), 2, 1), 3, haberEkran)
	if _, err := s.sor(ctx, istekHaber, haber); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

type sekme struct {
	oturum string
	soket  *websocket.Conn
	yasam  context.Context
	iptal  context.CancelFunc

	kilit    sync.Mutex
	sayac    int64
	bekleyen map[int64]chan []byte
	degisti  chan struct{}

	// Yalnızca Oku kullanır.
	boy     boyut
	boyAnda time.Time
}

func (s *sekme) dinle() {
	defer s.iptal()
	for {
		_, veri, err := s.soket.Read(s.yasam)
		if err != nil {
			return
		}
		var kimlik int64
		var yanit []byte
		haber := false
		if alanlar(veri, func(a alan) error {
			switch {
			case a.no == 1:
				kimlik = int64(a.sayi)
			case a.no == gelenHaber:
				haber = true
			case a.no >= istekTampon && a.no < gelenHaber:
				yanit = a.veri
			}
			return nil
		}) != nil {
			return
		}
		if haber {
			select {
			case s.degisti <- struct{}{}:
			default:
			}
			continue
		}
		s.kilit.Lock()
		kanal := s.bekleyen[kimlik]
		delete(s.bekleyen, kimlik)
		s.kilit.Unlock()
		if kanal != nil {
			kanal <- yanit
		}
	}
}

// sor, isteği yollayıp yanıtını bekler. Hata yanıtı boş gelir.
func (s *sekme) sor(ctx context.Context, tur int, istek []byte) ([]byte, error) {
	kanal := make(chan []byte, 1)
	s.kilit.Lock()
	s.sayac++
	kimlik := s.sayac
	s.bekleyen[kimlik] = kanal
	s.kilit.Unlock()
	defer func() {
		s.kilit.Lock()
		delete(s.bekleyen, kimlik)
		s.kilit.Unlock()
	}()
	if err := s.soket.Write(ctx, websocket.MessageBinary, veriEkle(sayiEkle(nil, 1, kimlik), tur, istek)); err != nil {
		return nil, err
	}
	select {
	case yanit := <-kanal:
		if yanit == nil {
			return nil, errBozuk
		}
		return yanit, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-s.yasam.Done():
		return nil, ayna.ErrBitti
	}
}

func (s *sekme) Oku(ctx context.Context) (ayna.Kare, error) {
	// Pencerenin boyu seyrek değişir; her karede sorulmaz.
	if time.Since(s.boyAnda) >= yoklama {
		yanit, err := s.sor(ctx, istekListe, []byte{})
		if err != nil {
			return ayna.Kare{}, err
		}
		boy, varMi, err := boyutBul(yanit, s.oturum)
		if err != nil {
			return ayna.Kare{}, err
		}
		if !varMi {
			return ayna.Kare{}, ayna.ErrBitti
		}
		s.boy, s.boyAnda = boy, time.Now()
	}
	t, err := s.tampon(ctx, sayiEkle(nil, 1, 1))
	if err != nil {
		return ayna.Kare{}, err
	}
	if len(t.satirlar) != s.boy.satir {
		// Boy bu arada değişti; genişlik sonraki karede sorulur.
		s.boyAnda = time.Time{}
	}
	k := ayna.Kare{
		Sutun: s.boy.sutun, Satir: max(1, len(t.satirlar)), Ust: t.bas, Satirlar: t.satirlar,
		ImlecX: t.imlecX, ImlecY: int(t.imlecY - t.bas), ImlecBiliniyorMu: t.imlecBiliniyorMu,
	}
	k.ImlecBiliniyorMu = k.ImlecBiliniyorMu && k.ImlecY >= 0 && k.ImlecY < k.Satir
	return k, nil
}

func (s *sekme) Gecmis(ctx context.Context, bas, son int64) ([]string, error) {
	aralik := veriEkle(veriEkle(nil, 1, sayiEkle(sayiEkle(nil, 1, 0), 2, bas)), 2, sayiEkle(sayiEkle(nil, 1, 0), 2, son))
	t, err := s.tampon(ctx, veriEkle(nil, 3, veriEkle(nil, 1, aralik)))
	if err != nil {
		return nil, err
	}
	// Bitiş satırının kendisi de gelebilir; o, ekranın ilk satırıdır.
	return t.satirlar[:min(int64(len(t.satirlar)), son-bas)], nil
}

func (s *sekme) tampon(ctx context.Context, aralik []byte) (tampon, error) {
	yanit, err := s.sor(ctx, istekTampon, sayiEkle(veriEkle(veriEkle(nil, 1, s.oturum), 2, aralik), 3, 1))
	if err != nil {
		return tampon{}, err
	}
	t, err := tamponCoz(yanit)
	switch {
	case err != nil:
		return tampon{}, err
	case t.durum == durumOturumYo:
		return tampon{}, ayna.ErrBitti
	case t.durum != durumTamam:
		return tampon{}, fmt.Errorf("iTerm ekranı vermedi (durum %d)", t.durum)
	}
	return t, nil
}

func (s *sekme) Bekle(ctx context.Context) error {
	select {
	case <-s.degisti:
		return nil
	case <-time.After(yoklama):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-s.yasam.Done():
		return ayna.ErrBitti
	}
}

// Yaz, yazılanı yalnızca bu sekmeye iletir: iTerm'de "her sekmeye yaz" açık olsa bile.
func (s *sekme) Yaz(ctx context.Context, veri []byte) error {
	_, err := s.sor(ctx, istekYaz, sayiEkle(veriEkle(veriEkle(nil, 1, s.oturum), 2, veri), 3, 1))
	return err
}

func (s *sekme) Close() error {
	s.iptal()
	return s.soket.CloseNow()
}
