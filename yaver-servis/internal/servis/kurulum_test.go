package servis

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
)

// kurulumluBaslat, tmux sorusunu sayan ve tut kapanana dek yanıtlamayan bir servis başlatır.
func kurulumluBaslat(t *testing.T, tut <-chan struct{}) (d *duzenek, sorulan *atomic.Int32) {
	t.Helper()
	sorulan = &atomic.Int32{}
	d = kur(t, yeniTailnet(), t.TempDir(), nil, func(s *Secenekler) {
		s.Kurulum.TmuxVar = func() bool {
			sorulan.Add(1)
			<-tut
			return false
		}
	})
	d.srv.Baslat(testPort)
	return d, sorulan
}

func TestKurulumAcilistaBirKezYollanir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tut := make(chan struct{})
		close(tut)
		d, sorulan := kurulumluBaslat(t, tut)
		if ilk := d.al(); len(ilk) != 2 || ilk[0] != satirKapali {
			t.Fatalf("ilk ileti yine durum olmalıydı: %v", ilk)
		}
		time.Sleep(time.Hour)
		d.al()
		if len(d.kurulumlar) != 1 || sorulan.Load() != 1 {
			t.Fatalf("açılışta tek denetim bekleniyordu: %d ileti, %d soru", len(d.kurulumlar), sorulan.Load())
		}
		k := d.kurulumlar[0]
		if strings.Count(k, `"id":`) != 6 || !strings.Contains(k, `{"id":"tailscale","baslik":"Tailscale kurulu","durum":"tamam"`) || !strings.Contains(k, `{"id":"tmux","baslik":"tmux yok","durum":"istegeBagli"`) {
			t.Fatalf("altı madde ve gerçek sonuçları bekleniyordu: %s", k)
		}

		if err := d.srv.Isleyiciler().KurulumDenetle(); err != nil {
			t.Fatal(err)
		}
		d.al()
		if len(d.kurulumlar) != 2 || d.kurulumlar[1] != k {
			t.Fatalf("istek yanıtlanmalıydı: %v", d.kurulumlar)
		}
	})
}

func TestKurulumIstekleriTekeIner(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tut := make(chan struct{})
		d, sorulan := kurulumluBaslat(t, tut)
		basla := time.Now()
		for range 20 {
			d.srv.KurulumDenetle()
		}
		// Okuma döngüsü denetimi beklemez; öbür istekler o sürerken yanıtlanır.
		d.srv.CihazlariIste()
		if alinan := d.al(); len(alinan) != 3 || !strings.HasPrefix(alinan[2], `{"tip":"cihazlar"`) {
			t.Fatalf("denetim sürerken öbür istek yanıtlanmalıydı: %v", alinan)
		}
		if sure := time.Since(basla); sure != 0 || len(d.kurulumlar) != 0 {
			t.Fatalf("denetim daha bitmemeliydi: %v %v", sure, d.kurulumlar)
		}
		close(tut)
		d.al()
		if len(d.kurulumlar) != 1 || sorulan.Load() != 1 {
			t.Fatalf("üst üste istekler tek denetimle yanıtlanmalıydı: %d ileti, %d soru", len(d.kurulumlar), sorulan.Load())
		}
		d.srv.KurulumDenetle()
		d.al()
		if len(d.kurulumlar) != 2 {
			t.Fatalf("biten denetimden sonraki istek yeniden denetlemeliydi: %d", len(d.kurulumlar))
		}
	})
}

func TestTakilanKurulumDenetimiKapanisiBekletmez(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tut := make(chan struct{})
		defer close(tut)
		d, _ := kurulumluBaslat(t, tut)
		d.al()
		basla := time.Now()
		d.kapat()
		if sure := time.Since(basla); sure != 0 {
			t.Fatalf("kapanış denetimi beklememeliydi: %v", sure)
		}
		d.al()
		if len(d.kurulumlar) != 0 {
			t.Fatalf("yarıda kesilen denetim her şeyi bilinmiyor göstermemeliydi: %v", d.kurulumlar)
		}
	})
}

func TestKurulumTailscaleOkunamasaDaYollanir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.durumHatasi = errors.New("okunamadı")
		d := kur(t, tn, t.TempDir(), nil, func(s *Secenekler) {
			s.Kurulum.KapiAcik = func(context.Context, int) (bool, error) { return false, nil }
		})
		d.srv.Baslat(testPort)
		d.al()
		if len(d.kurulumlar) != 1 || strings.Count(d.kurulumlar[0], string(`"durum":"`+denetim.DurumBilinmiyor+`"`)) != 3 {
			t.Fatalf("yalnızca Tailscale maddeleri bilinmiyor olmalıydı: %v", d.kurulumlar)
		}
	})
}

func TestDurumSurumuSoyler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := kur(t, yeniTailnet(), t.TempDir(), nil, func(s *Secenekler) { s.Surum = "1.2.3" })
		d.srv.Baslat(testPort)
		d.srv.ErisimIste(false)
		alinan := d.al()
		if len(alinan) != 3 || !strings.HasSuffix(alinan[0], `,"surum":"1.2.3"}`) || alinan[2] != alinan[0] {
			t.Fatalf("her durum sürümü taşımalıydı: %v", alinan)
		}
	})
}
