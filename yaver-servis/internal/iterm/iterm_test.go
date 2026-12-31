package iterm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
)

const (
	testOturum = "00000000-0000-4000-8000-00000000000A"
	baskaOtrum = "00000000-0000-4000-8000-00000000000B"
	testCerez  = "0123456789abcdef0123456789abcdef"
)

// sahteITerm, iTerm'in API'sinin kullanılan kısmıdır: aynı soket türü, aynı başlıklar.
type sahteITerm struct {
	t     *testing.T
	kilit sync.Mutex
	soket *websocket.Conn

	satirlar  []string
	bas       int64
	acik      bool
	yazilan   []string
	basliklar http.Header
}

func (s *sahteITerm) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.basliklar = r.Header.Clone()
	if r.Header.Get("x-iterm2-cookie") != testCerez {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	soket, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"api.iterm2.com"}, InsecureSkipVerify: true})
	if err != nil {
		s.t.Error(err)
		return
	}
	s.kilit.Lock()
	s.soket = soket
	s.kilit.Unlock()
	for {
		_, veri, err := soket.Read(r.Context())
		if err != nil {
			return
		}
		var kimlik int64
		var tur int
		var istek []byte
		_ = alanlar(veri, func(a alan) error {
			if a.no == 1 {
				kimlik = int64(a.sayi)
			} else {
				tur, istek = a.no, a.veri
			}
			return nil
		})
		s.yolla(veriEkle(sayiEkle(nil, 1, kimlik), tur, s.yanit(tur, istek)))
	}
}

func (s *sahteITerm) yolla(ileti []byte) {
	_ = s.soket.Write(context.Background(), websocket.MessageBinary, ileti)
}

func konum(x, y int64) []byte { return sayiEkle(sayiEkle(nil, 1, x), 2, y) }

func (s *sahteITerm) yanit(tur int, istek []byte) []byte {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	switch tur {
	case istekListe:
		ozet := func(kimlik string) []byte {
			return veriEkle(nil, 1, veriEkle(veriEkle(nil, 1, kimlik), 3, konum(100, int64(len(s.satirlar)))))
		}
		dugum := veriEkle(nil, 2, ozet(baskaOtrum))
		if s.acik {
			// Bölünmüş sekme: oturum iç içe düğümdedir.
			dugum = veriEkle(dugum, 2, veriEkle(nil, 2, veriEkle(nil, 2, ozet(testOturum))))
		}
		return veriEkle(nil, 1, veriEkle(nil, 1, veriEkle(nil, 3, dugum)))
	case istekTampon:
		if !s.acik {
			return sayiEkle(nil, 1, durumOturumYo)
		}
		satirlar, bas := s.satirlar, s.bas
		_ = alanlar(istek, func(a alan) error {
			if a.no != 2 {
				return nil
			}
			return alanlar(a.veri, func(a alan) error {
				if a.no == 3 {
					satirlar, bas = []string{"eski-1", "eski-2", "eski-3"}, s.bas-2
				}
				return nil
			})
		})
		var y []byte
		for _, satir := range satirlar {
			y = veriEkle(y, 3, veriEkle(nil, 1, satir))
		}
		y = veriEkle(y, 4, konum(3, s.bas+1))
		return veriEkle(y, 6, veriEkle(nil, 1, veriEkle(veriEkle(nil, 1, konum(0, bas)), 2, konum(0, bas+int64(len(satirlar))))))
	case istekYaz:
		var metin string
		tek := false
		_ = alanlar(istek, func(a alan) error {
			switch a.no {
			case 2:
				metin = string(a.veri)
			case 3:
				tek = a.sayi == 1
			}
			return nil
		})
		if !tek {
			s.t.Error("yazı bütün sekmelere yayılabilir")
		}
		s.yazilan = append(s.yazilan, metin)
	}
	return []byte{}
}

func (s *sahteITerm) degistir(is_ func()) {
	s.kilit.Lock()
	is_()
	s.kilit.Unlock()
	s.yolla(veriEkle(nil, gelenHaber, veriEkle(nil, haberEkran, veriEkle(nil, 1, testOturum))))
}

func kur(t *testing.T) (*sahteITerm, *Acici) {
	t.Helper()
	// Dosya soketinin yolu 104 karakteri geçemez; testin kendi klasörü bundan uzundur.
	klasor, err := os.MkdirTemp("/tmp", "yi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(klasor) })
	yol := filepath.Join(klasor, "s")
	dinleyen, err := net.Listen("unix", yol)
	if err != nil {
		t.Fatal(err)
	}
	s := &sahteITerm{t: t, satirlar: []string{"bir", "iki"}, bas: 40, acik: true}
	sunucu := &http.Server{Handler: s}
	go func() { _ = sunucu.Serve(dinleyen) }()
	t.Cleanup(func() { _ = sunucu.Close() })
	return s, &Acici{Soket: yol, Betik: func(_ context.Context, betik string) (string, error) {
		if betik == cerezBetigi {
			return testCerez + " 11111111-2222-4333-8444-555555555555", nil
		}
		return "/dev/ttys002 " + baskaOtrum + "\n/dev/ttys003 " + testOturum, nil
	}}
}

func TestSekmeOkunurYazilirVeKapanir(t *testing.T) {
	s, a := kur(t)
	k, err := a.Ac(t.Context(), "ttys003")
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	kare, err := k.Oku(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if kare.Sutun != 100 || kare.Satir != 2 || kare.Ust != 40 || !slices.Equal(kare.Satirlar, []string{"bir", "iki"}) ||
		kare.ImlecX != 3 || kare.ImlecY != 1 || !kare.ImlecBiliniyorMu {
		t.Fatalf("kare: %+v", kare)
	}
	gecmis, err := k.Gecmis(t.Context(), 38, 40)
	if err != nil || !slices.Equal(gecmis, []string{"eski-1", "eski-2"}) {
		t.Fatalf("geçmiş: %q %v", gecmis, err)
	}
	if err := k.Yaz(t.Context(), []byte("ls\r\x03ğ")); err != nil || !slices.Equal(s.yazilan, []string{"ls\r\x03ğ"}) {
		t.Fatalf("yazılan: %q %v", s.yazilan, err)
	}
	s.degistir(func() { s.satirlar = []string{"bir", "üç"} })
	if err := k.Bekle(t.Context()); err != nil {
		t.Fatal(err)
	}
	if kare, err = k.Oku(t.Context()); err != nil || kare.Satirlar[1] != "üç" {
		t.Fatalf("değişen kare: %+v %v", kare, err)
	}
	s.degistir(func() { s.acik = false })
	if _, err := k.Oku(t.Context()); !errors.Is(err, ayna.ErrBitti) {
		t.Fatalf("kapanan sekme: %v", err)
	}
	if s.basliklar.Get("Origin") != "ws://localhost/" || s.basliklar.Get("x-iterm2-library-version") == "" {
		t.Errorf("başlıklar: %v", s.basliklar)
	}
}

func TestITermGidinceBekleyenDoner(t *testing.T) {
	s, a := kur(t)
	k, err := a.Ac(t.Context(), "ttys003")
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	_ = s.soket.CloseNow()
	ctx, iptal := context.WithTimeout(t.Context(), 5*time.Second)
	defer iptal()
	for err = nil; err == nil; {
		err = k.Bekle(ctx)
	}
	if !errors.Is(err, ayna.ErrBitti) {
		t.Fatalf("iTerm kapanınca: %v", err)
	}
}

func TestAcilamayanSekme(t *testing.T) {
	yok := func(hata error) Betik { return func(context.Context, string) (string, error) { return "", hata } }
	for ad, d := range map[string]struct {
		uc       string
		duzelt   func(*Acici)
		beklenen error
	}{
		"API kapalı":     {"ttys003", func(a *Acici) { a.Soket += "-yok" }, ErrKapali},
		"izin verilmedi": {"ttys003", func(a *Acici) { a.Betik = yok(ErrIzinYok) }, ErrIzinYok},
		"sekme kapanmış": {"ttys009", func(*Acici) {}, ayna.ErrBitti},
		"anahtar geçersiz": {"ttys003", func(a *Acici) {
			eski := a.Betik
			a.Betik = func(ctx context.Context, b string) (string, error) {
				c, err := eski(ctx, b)
				return strings.Replace(c, testCerez, strings.Repeat("f", 32), 1), err
			}
		}, ErrIzinYok},
	} {
		t.Run(ad, func(t *testing.T) {
			_, a := kur(t)
			d.duzelt(a)
			if _, err := a.Ac(t.Context(), d.uc); !errors.Is(err, d.beklenen) {
				t.Errorf("hata: %v", err)
			}
		})
	}
}

// Telefon beklemekten vazgeçse de macOS'un sorusu ekranda kalmalı: komut kesilirse soru da kapanır.
func TestIzinSorusuIstekleBirlikteKapanmaz(t *testing.T) {
	_, a := kur(t)
	onay, sonuc := make(chan struct{}), make(chan error, 1)
	a.Betik = func(ctx context.Context, _ string) (string, error) {
		select {
		case <-onay:
		case <-ctx.Done():
		}
		sonuc <- ctx.Err()
		return "", ctx.Err()
	}
	ctx, iptal := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer iptal()
	if _, err := a.Ac(ctx, "ttys003"); !errors.Is(err, ErrIzinBekleniyor) {
		t.Fatalf("beklerken: %v", err)
	}
	close(onay)
	if err := <-sonuc; err != nil {
		t.Fatalf("soru istekle birlikte kapandı: %v", err)
	}
}

func TestSatirRenkleri(t *testing.T) {
	bicim := func(alanlar ...[]byte) []byte { return slices.Concat(alanlar...) }
	hucreler := func(boy, kez int64) []byte { return sayiEkle(sayiEkle(nil, 1, boy), 2, kez) }
	for ad, d := range map[string]struct {
		satir    []byte
		beklenen string
	}{
		"düz": {veriEkle(nil, 1, "abc"), "abc"},
		"palet ve kalın": {veriEkle(veriEkle(veriEkle(nil, 1, "abcd"), 4, bicim(sayiEkle(nil, 1, 9), sayiEkle(nil, 9, 1), sayiEkle(nil, 22, 2))), 4, sayiEkle(nil, 22, 2)),
			"\x1b[0;38;5;9;1mab\x1b[0mcd"},
		"gerçek renk zeminde": {veriEkle(veriEkle(nil, 1, "a"), 4, veriEkle(nil, 7, bicim(sayiEkle(nil, 1, 10), sayiEkle(nil, 3, 300)))), "\x1b[0;48;2;10;0;255ma"},
		"ters":                {veriEkle(veriEkle(nil, 1, "a"), 4, bicim(sayiEkle(nil, 2, 3), sayiEkle(nil, 6, 3))), "\x1b[0;7ma"},
		// Geniş karakterin ikinci hücresinde yazı yoktur; bir harf birkaç koddan oluşabilir.
		"geniş ve bileşik": {veriEkle(veriEkle(veriEkle(veriEkle(veriEkle(veriEkle(nil, 1, "漢e\u0301x"), 2, hucreler(1, 1)), 2, hucreler(0, 1)), 2, hucreler(2, 1)), 2, hucreler(1, 1)),
			4, bicim(sayiEkle(nil, 9, 1), sayiEkle(nil, 22, 3))), "\x1b[0;1m漢e\u0301\x1b[0mx"},
		"komut taşımaz": {veriEkle(nil, 1, "a\x1b[2Jb"), "a [2Jb"},
	} {
		if s, err := satirCoz(d.satir); err != nil || s != d.beklenen {
			t.Errorf("%s: %q (%v), beklenen %q", ad, s, err, d.beklenen)
		}
	}
}

func FuzzTamponCoz(f *testing.F) {
	f.Add(veriEkle(veriEkle(nil, 3, veriEkle(veriEkle(nil, 1, "abc"), 4, sayiEkle(nil, 22, 9))), 4, konum(1, 2)))
	f.Add([]byte{0x1a, 0xff, 0xff, 0xff, 0xff, 0x0f})
	f.Fuzz(func(t *testing.T, b []byte) {
		if p, err := tamponCoz(b); err == nil {
			for _, s := range p.satirlar {
				if strings.ContainsAny(s, "\n\r\x07") {
					t.Fatalf("denetim karakteri geçti: %q", s)
				}
			}
		}
		_, _, _ = boyutBul(b, testOturum)
	})
}
