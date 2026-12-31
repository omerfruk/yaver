package terminalkoprusu

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/iterm"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
)

func TestPencereYansitilir(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	d.pencere.olsun("$ npm test", nil)
	c := d.bagla(d.bir, "&pencere=pencere-ttys001-1&sutun=40&satir=20")
	// Boyut, telefonun değil yansıtılan pencerenindir.
	c.gelmeli("\x1b[8;2;120t")
	c.gelmeli("$ npm test")
	d.pencere.olsun("geçti", nil)
	c.gelmeli("geçti")
	c.yaz("ls\r")
	bekle(t, "yazılan pencereye gitmeliydi", func() bool {
		d.pencere.kilit.Lock()
		defer d.pencere.kilit.Unlock()
		return d.pencere.yazilan == "ls\r"
	})
	if d.kabuklar.Load() != 0 {
		t.Fatal("pencere istenirken kabuk açıldı")
	}
	d.pencere.olsun("", ayna.ErrBitti)
	c.kapanisBekle(1000, "oturum-bitti")
	bekle(t, "pencereyle bağ kesilmeliydi", func() bool {
		d.pencere.kilit.Lock()
		defer d.pencere.kilit.Unlock()
		return d.pencere.kapandi == 1
	})
}

func TestAcilamayanPencereNedeniniSoyler(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	for _, o := range []struct {
		hata  error
		kod   websocket.StatusCode
		neden string
	}{
		{iterm.ErrIzinBekleniyor, 4470, "iterm-izni-bekleniyor"},
		{iterm.ErrIzinYok, 4471, "iterm-izni-yok"},
		{fmt.Errorf("%w: soket yok", iterm.ErrKapali), 4472, "iterm-api-kapali"},
		{pencere.ErrYansitilamaz, 4473, "pencere-yok"},
		{pencere.ErrPencereYok, 4473, "pencere-yok"},
		{ayna.ErrBitti, 4473, "pencere-yok"},
		{errors.New("beklenmeyen"), 4500, "ic-hata"},
	} {
		d.pencere.olsun("", o.hata)
		d.bagla(d.bir, "&pencere=pencere-ttys001-1").kapanisBekle(o.kod, o.neden)
	}
}

func TestGecersizPencereYukseltilmez(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	for _, sorgu := range []string{"pencere=", "pencere=orca-a", "pencere=pencere-..%2Fx", "pencere=pencere-a&pencere=pencere-b", "pencere=pencere-a&oturum=yaver"} {
		ws, yanit, err := d.cevir(d.bir, "?bilet="+d.bilet(d.bir, gecis.TurTerminal)+"&"+sorgu)
		if err == nil {
			_ = ws.CloseNow()
			t.Errorf("%s: yükseltme reddedilmeliydi", sorgu)
		} else if yanit == nil || yanit.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %v", sorgu, err)
		}
	}
}
