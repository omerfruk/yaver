package servis

import (
	"context"
	"errors"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayar"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

const (
	// Kullanıcı onayı tarayıcıda verir ve döner; 5 sn'de bir denemek beklediğini hissettirmez,
	// her deneme de kısa süren bir komuttan ibarettir.
	onayDenemeAraligi = 5 * time.Second
	// Mac açılırken Yaver, Tailscale'den önce başlayabilir. O gelene dek yalnızca durumuna bakılır.
	tailscaleBeklemeAraligi = 15 * time.Second
	ilkYenidenAcmaBeklemesi = 1 * time.Second
	azamiYenidenAcma        = 5
	// Bu kadar açık kalan oturumun ölümü yeni bir olaydır, eski denemeler sayılmaz.
	saglamOturumSuresi = time.Minute
)

// asamaKapaniyor yalnızca içeride kullanılır: istekler artık reddedilir ama Tailscale'in
// kapısı daha kapanmamıştır. Uygulamaya bu hâlde durum yollanmaz.
const asamaKapaniyor ileti.ErisimAsamasi = "kapaniyor"

// erisimIstegi, kullanıcının son istediğidir. Yeni istek öncekinin ctx'ini bitirir;
// yürütücü hızlı aç-kapa dizisinde aradakileri atlayıp yalnızca sonuncuyu uygular.
type erisimIstegi struct {
	acik  bool
	ctx   context.Context
	iptal context.CancelFunc
	// yanitsiz, kullanıcının bu isteğinin daha sonuçlanmadığını söyler. Sonuçlandıktan sonra
	// çıkan hata isteğin değil, sonradan olanın hatasıdır.
	yanitsiz bool
}

type erisimHali struct {
	asama      ileti.ErisimAsamasi
	adres      string // yalnızca açıkken dolu
	onayAdresi string // yalnızca onay beklenirken dolu
}

// ErisimAcik, HTTP isteklerinin geçebileceği tek hâli söyler: serve gerçekten açıkken.
func (s *Servis) ErisimAcik() bool {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.hal.asama == ileti.AsamaAcik
}

// ErisimIste, kullanıcının anahtarı oynatmasıdır. Kapatma isteğinde istekler hemen
// reddedilir ve bağlantılar kesilir; uzun sürebilen Tailscale işini yürütücü yapar.
func (s *Servis) ErisimIste(acik bool) {
	if err := ayar.Yaz(s.ayarDosyasi, ayar.Ayar{Erisim: acik}); err != nil {
		s.hataKaydet("ayar", err)
		s.giden.ekle(ileti.Hata{Mesaj: metinAyarYazilamadi, Istek: ileti.IstekErisim})
	}

	s.kilit.Lock()
	if s.kapaniyor {
		s.kilit.Unlock()
		return
	}
	if acik == s.istek.acik && s.hal.asama != ileti.AsamaHata {
		// Aynı istek süren açılışı baştan başlatmaz; uygulama yine de yanıt bekler.
		s.durumYollaKilitli(true)
		s.kilit.Unlock()
		return
	}
	s.istegiDegistirKilitli(acik)
	s.istek.yanitsiz = true
	if acik {
		s.durumYollaKilitli(true)
	} else {
		s.isler.Go(s.defter.HepsiniKes)
	}
	s.kilit.Unlock()
}

func (s *Servis) istegiDegistirKilitli(acik bool) {
	if s.istek.iptal != nil {
		s.istek.iptal()
	}
	ctx, iptal := context.WithCancel(context.Background())
	s.istek = erisimIstegi{acik: acik, ctx: ctx, iptal: iptal}
	s.oturumNo++

	switch {
	case acik:
		s.halKilitli(erisimHali{asama: ileti.AsamaHazirlaniyor}, "istek")
	case s.hal.asama != ileti.AsamaKapali:
		s.halKilitli(erisimHali{asama: asamaKapaniyor}, "istek")
	}
}

// halKilitli, erişimin hâlini değiştiren tek yerdir; açılıp kapandığı kayda buradan düşer.
func (s *Servis) halKilitli(yeni erisimHali, neden string) {
	onceAcik, simdiAcik := s.hal.asama == ileti.AsamaAcik, yeni.asama == ileti.AsamaAcik
	s.hal = yeni
	switch {
	case simdiAcik && !onceAcik:
		s.kayit.Yaz(kayit.OlayErisimAcildi, kayit.A("kapi", s.kapi))
	case onceAcik && !simdiAcik:
		s.kayit.Yaz(kayit.OlayErisimKapandi, kayit.A("neden", neden))
	}
}

// erisimYurut, serve oturumunu açıp kapatan tek goroutine'dir; böylece aynı anda iki açılış
// ya da açılışla kapanış yarışmaz.
func (s *Servis) erisimYurut() {
	if err := s.tailnet.ArtikTemizle(); err != nil {
		s.hataKaydet("artik-temizle", err)
	}
	for {
		s.kilit.Lock()
		istek, kapaniyor := s.istek, s.kapaniyor
		s.kilit.Unlock()

		// Aradaki kapatma isteği atlanmış olsa da eski oturum yeni isteğe taşınmaz.
		kapatmaHatasi := s.tailnet.ServeKapat()
		if kapatmaHatasi != nil {
			s.hataKaydet("serve-kapat", kapatmaHatasi)
		}
		if kapaniyor {
			return
		}
		if istek.acik {
			s.acikTut(istek.ctx)
		} else {
			s.kapandiBildir(istek.ctx, kapatmaHatasi)
		}
		<-istek.ctx.Done()
	}
}

func (s *Servis) kapandiBildir(ctx context.Context, kapatmaHatasi error) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if ctx.Err() != nil || s.hal.asama != asamaKapaniyor {
		return
	}
	s.halKilitli(erisimHali{asama: ileti.AsamaKapali}, "istek")
	s.durumYollaKilitli(true)
	if kapatmaHatasi != nil {
		s.erisimHatasiYollaKilitli(metinServeKapatilamadi)
	}
	s.istek.yanitsiz = false
}

func (s *Servis) erisimHatasiYollaKilitli(mesaj string) {
	h := ileti.Hata{Mesaj: mesaj}
	if s.istek.yanitsiz {
		h.Istek = ileti.IstekErisim
		s.istek.yanitsiz = false
	}
	s.giden.ekle(h)
}

// acikTut, istek geçerli kaldıkça erişimi açık tutmaya çalışır. Kendiliğinden düzelmesi
// beklenmeyen bir hatada, kullanıcı yeniden isteyene dek bırakır.
func (s *Servis) acikTut(ctx context.Context) {
	yenidenAcma := 0
	for {
		oldu := make(chan error, 1)
		err := s.serveAc(ctx, oldu)
		if ctx.Err() != nil {
			return
		}

		if err == nil {
			acilis := time.Now()
			select {
			case <-ctx.Done():
				return
			case err = <-oldu:
			}
			s.hataKaydet("serve", err)
			if time.Since(acilis) >= saglamOturumSuresi {
				yenidenAcma = 0
			}
			yenidenAcma++
			if yenidenAcma > azamiYenidenAcma {
				s.erisimHatasi(ctx, err, metinArtArdaKapandi)
				return
			}
			if !bekle(ctx, yenidenAcmaBeklemesi(yenidenAcma)) {
				return
			}
			continue
		}

		switch {
		case errors.Is(err, tailnet.ErrOnayGerekli):
			if !bekle(ctx, onayDenemeAraligi) {
				return
			}
		case errors.Is(err, tailnet.ErrCLIYok), errors.Is(err, tailnet.ErrCalismiyor):
			mesaj := s.erisimHataMetni(ctx, err)
			s.erisimHatasi(ctx, err, mesaj)
			if !s.tailscaleBekle(ctx, mesaj) {
				return
			}
			// Yeni açılan Tailscale ilk denemede hazır olmayabilir; tek hatayla vazgeçilmez.
			yenidenAcma = 1
		case yenidenAcma > 0 && yenidenAcma < azamiYenidenAcma && !kaliciHata(err):
			// Açık bir oturum az önce öldü; ilk yeniden açılışın tutmaması da aynı olayın parçasıdır.
			s.hataKaydet("serve", err)
			yenidenAcma++
			if !bekle(ctx, yenidenAcmaBeklemesi(yenidenAcma)) {
				return
			}
		default:
			s.erisimHatasi(ctx, err, s.erisimHataMetni(ctx, err))
			return
		}
	}
}

func kaliciHata(err error) bool {
	return errors.Is(err, tailnet.ErrEtiketli) || errors.Is(err, tailnet.ErrKapiDolu)
}

func yenidenAcmaBeklemesi(deneme int) time.Duration {
	return ilkYenidenAcmaBeklemesi << (deneme - 1)
}

// serveAc, tek bir açma denemesidir. Her deneme yeni numara alır ki önceki denemenin ya da
// önceki isteğin geç gelen olayı bugünkü durumu değiştirmesin.
func (s *Servis) serveAc(ctx context.Context, oldu chan<- error) error {
	s.kilit.Lock()
	if ctx.Err() != nil {
		s.kilit.Unlock()
		return ctx.Err()
	}
	s.oturumNo++
	no, port := s.oturumNo, s.yerelPort
	s.kilit.Unlock()

	return s.tailnet.ServeAc(ctx, port, func(olay tailnet.ServeOlayi) {
		s.serveOlayi(no, olay)
		if olay.Tur == tailnet.ServeKapandi {
			oldu <- olay.Hata
		}
	})
}

func (s *Servis) serveOlayi(no uint64, olay tailnet.ServeOlayi) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if no != s.oturumNo {
		return
	}
	switch olay.Tur {
	case tailnet.ServeAcik:
		s.halKilitli(erisimHali{asama: ileti.AsamaAcik, adres: olay.Adres}, "")
		s.istek.yanitsiz = false
	case tailnet.ServeOnayGerekli:
		s.halKilitli(erisimHali{asama: ileti.AsamaOnayGerekli, onayAdresi: olay.Adres}, "onay")
	case tailnet.ServeKapandi:
		// Yeniden açılana dek istekler geçmesin diye yürütücü beklenmez.
		s.halKilitli(erisimHali{asama: ileti.AsamaHazirlaniyor}, "beklenmedik")
	default:
		return
	}
	s.durumYollaKilitli(false)
}

// erisimHatasi, önce durumu sonra nedenini yollar: uygulama hatadan çıkan durumda eski
// nedeni siler, yeni nedenin ondan sonra gelmesi gerekir.
func (s *Servis) erisimHatasi(ctx context.Context, neden error, mesaj string) {
	s.hataKaydet("erisim", neden)

	s.kilit.Lock()
	if ctx.Err() != nil {
		s.kilit.Unlock()
		return
	}
	s.halKilitli(erisimHali{asama: ileti.AsamaHata}, "hata")
	s.durumYollaKilitli(false)
	s.erisimHatasiYollaKilitli(mesaj)
	s.kilit.Unlock()
}

// tailscaleBekle, Tailscale çalışana dek bekler. Neden değiştiyse (önce kapalıydı, şimdi
// oturum açılmamış) kullanıcı yeni nedeni görür.
func (s *Servis) tailscaleBekle(ctx context.Context, sonMesaj string) bool {
	for {
		if !bekle(ctx, tailscaleBeklemeAraligi) {
			return false
		}
		d, err := s.tailnet.Durum(ctx)
		if err != nil {
			continue
		}

		s.kilit.Lock()
		if ctx.Err() != nil {
			s.kilit.Unlock()
			return false
		}
		if d.Hal == tailnet.HalCalisiyor {
			s.halKilitli(erisimHali{asama: ileti.AsamaHazirlaniyor}, "")
			s.durumYollaKilitli(false)
			s.kilit.Unlock()
			return true
		}
		if mesaj := tailscaleHalMetni(d.Hal); mesaj != sonMesaj {
			sonMesaj = mesaj
			s.erisimHatasiYollaKilitli(mesaj)
		}
		s.kilit.Unlock()
	}
}

func bekle(ctx context.Context, sure time.Duration) bool {
	zamanlayici := time.NewTimer(sure)
	defer zamanlayici.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-zamanlayici.C:
		return true
	}
}
