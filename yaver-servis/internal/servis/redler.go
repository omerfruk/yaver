package servis

import (
	"sync"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	redPenceresi     = time.Minute
	pencereBasinaRed = 3
)

// redSinirlayici, reddedilen istekleri neden başına dakikada birkaç satıra indirir. Sınırsız
// yazılsaydı bir istek yağmuru kayıt sınırını doldurup eski bağlantı kayıtlarını sildirirdi.
type redSinirlayici struct {
	kilit      sync.Mutex
	pencereler map[yetki.RedNedeni]*redSayaci
}

type redSayaci struct {
	basi    time.Time
	yazilan int
	atlanan int
}

// say, bu reddin yazılıp yazılmayacağını ve kapanan pencerede atlanan satır sayısını döndürür.
func (r *redSinirlayici) say(neden yetki.RedNedeni, simdi time.Time) (yaz bool, atlanan int) {
	r.kilit.Lock()
	defer r.kilit.Unlock()
	if r.pencereler == nil {
		r.pencereler = map[yetki.RedNedeni]*redSayaci{}
	}
	p := r.pencereler[neden]
	if p == nil || simdi.Sub(p.basi) >= redPenceresi {
		if p != nil {
			atlanan = p.atlanan
		}
		r.pencereler[neden] = &redSayaci{basi: simdi, yazilan: 1}
		return true, atlanan
	}
	if p.yazilan < pencereBasinaRed {
		p.yazilan++
		return true, 0
	}
	p.atlanan++
	return false, 0
}

func (r *redSinirlayici) bosalt() map[yetki.RedNedeni]int {
	r.kilit.Lock()
	defer r.kilit.Unlock()
	kalanlar := map[yetki.RedNedeni]int{}
	for neden, p := range r.pencereler {
		if p.atlanan > 0 {
			kalanlar[neden] = p.atlanan
		}
	}
	r.pencereler = nil
	return kalanlar
}

// RedKaydet, yetki zincirinin reddettiği isteği kayda yazar.
func (s *Servis) RedKaydet(neden yetki.RedNedeni, yontem, yol string) {
	yaz, atlanan := s.redler.say(neden, time.Now())
	if !yaz {
		return
	}
	alanlar := []kayit.Alan{kayit.A("neden", string(neden)), kayit.A("yontem", yontem), kayit.A("yol", yol)}
	if atlanan > 0 {
		alanlar = append(alanlar, kayit.A("atlanan", atlanan))
	}
	s.kayit.Yaz(kayit.OlayYetkiReddi, alanlar...)
}

func (s *Servis) redleriBosalt() {
	for neden, atlanan := range s.redler.bosalt() {
		s.kayit.Yaz(kayit.OlayYetkiReddi, kayit.A("neden", string(neden)), kayit.A("atlanan", atlanan))
	}
}
