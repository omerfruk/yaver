package servis

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// azamiAdDenemesi, kendiliğinden verilen adı aynı anda başkası aldığında kaç kez daha
// deneneceğidir.
const azamiAdDenemesi = 10

// Oturumlar, bu Mac'teki tmux oturumlarını döndürür. tmux'un olmaması hata değildir.
func (s *Servis) Oturumlar(ctx context.Context) (oturumlar []terminal.OturumBilgisi, tmux bool, err error) {
	oturumlar, err = s.terminal.Listele(ctx)
	if errors.Is(err, terminal.ErrTmuxYok) {
		return nil, false, nil
	}
	if err != nil {
		s.oturumHatasiKaydet(ctx, "oturum-listele", err)
		return nil, true, err
	}
	return oturumlar, true, nil
}

// OturumAc, ayrık bir oturum açar ve adını döndürür; ad boşsa sıradaki "oturum-N" verilir.
// cihazID, isteyen telefondur; Mac'ten istendiyse boştur.
func (s *Servis) OturumAc(ctx context.Context, cihazID, ad string) (string, error) {
	var err error
	if ad == "" {
		ad, err = s.adsizOturumAc(ctx)
	} else {
		err = s.terminal.Olustur(ctx, ad)
	}
	if err != nil {
		s.oturumHatasiKaydet(ctx, "oturum-ac", err)
		return "", err
	}
	s.oturumKaydet(kayit.OlayOturumAcildi, cihazID, ad)
	return ad, nil
}

func (s *Servis) adsizOturumAc(ctx context.Context) (ad string, err error) {
	for range azamiAdDenemesi {
		var oturumlar []terminal.OturumBilgisi
		if oturumlar, err = s.terminal.Listele(ctx); err != nil {
			return "", err
		}
		ad = siradakiOturumAdi(oturumlar)
		if err = s.terminal.Olustur(ctx, ad); !errors.Is(err, terminal.ErrOturumVar) {
			break
		}
	}
	return ad, err
}

func siradakiOturumAdi(oturumlar []terminal.OturumBilgisi) string {
	for no := 1; ; no++ {
		ad := "oturum-" + strconv.Itoa(no)
		if !slices.ContainsFunc(oturumlar, func(o terminal.OturumBilgisi) bool { return o.Ad == ad }) {
			return ad
		}
	}
}

// OturumBitir, yalnızca Yaver'in açtığı oturumu bitirir; içinde çalışanlar da biter.
func (s *Servis) OturumBitir(ctx context.Context, cihazID, ad string) error {
	if err := s.terminal.Bitir(ctx, ad); err != nil {
		s.oturumHatasiKaydet(ctx, "oturum-bitir", err)
		return err
	}
	s.oturumKaydet(kayit.OlayOturumBitirildi, cihazID, ad)
	return nil
}

// OturumAdlandir, yalnızca Yaver'in açtığı oturumun adını değiştirir. Onu o an gösteren
// telefonlara yeni ad söylenir.
func (s *Servis) OturumAdlandir(ctx context.Context, cihazID, ad, yeni string) error {
	kimlik, err := s.terminal.AdDegistir(ctx, ad, yeni)
	if err != nil {
		s.oturumHatasiKaydet(ctx, "oturum-adlandir", err)
		return err
	}
	if ad == yeni {
		return nil
	}
	s.oturumKaydet(kayit.OlayOturumAdlandirildi, cihazID, ad, kayit.A("yeni", yeni))
	s.kilit.Lock()
	defer s.kilit.Unlock()
	for t := range s.telefondakiler {
		if t.kimlik == kimlik {
			t.adDegisti(yeni)
		}
	}
	return nil
}

func (s *Servis) oturumKaydet(olay kayit.Olay, cihazID, ad string, ek ...kayit.Alan) {
	s.kayit.Yaz(olay, slices.Concat([]kayit.Alan{kayit.A("oturum", ad)}, ek, s.cihazAlanlari(cihazID))...)
}

// oturumHatasiKaydet, isteyenin yanıtta gördüğü olağan nedenleri ve yarıda bırakılan isteği yazmaz.
func (s *Servis) oturumHatasiKaydet(ctx context.Context, nerede string, err error) {
	olagan := []error{terminal.ErrTmuxYok, terminal.ErrAdGecersiz, terminal.ErrOturumVar, terminal.ErrOturumYok, terminal.ErrBizimDegil}
	if ctx.Err() != nil || slices.ContainsFunc(olagan, func(o error) bool { return errors.Is(err, o) }) {
		return
	}
	s.hataKaydet(nerede, err)
}

// telefondaki, bir oturumu o an gösteren tek telefon bağlantısıdır.
type telefondaki struct {
	kimlik    string
	adDegisti func(ad string)
}

// OturumaBaglandi, telefonun oturumu gösterdiği süreyi tutar. Uygulamaya kendiliğinden bir
// şey yollanmaz; o, liste ekrandayken zaten sorar. adDegisti kilit altında çağrılır, beklememelidir.
func (s *Servis) OturumaBaglandi(kimlik string, adDegisti func(ad string)) (ayrildi func()) {
	t := &telefondaki{kimlik: kimlik, adDegisti: adDegisti}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.telefondakiler[t] = struct{}{}
	return func() {
		s.kilit.Lock()
		defer s.kilit.Unlock()
		delete(s.telefondakiler, t)
	}
}

// OturumlariIste, uygulamanın listesini yeniler.
func (s *Servis) OturumlariIste() {
	s.oturumIsi(ileti.IstekOturumlariIste, s.oturumlariYolla)
}

// OturumAcIste önce yeni listeyi, sonra oturumun açıldığını bildirir: uygulama oturumu
// terminalde açarken onu listesinde bulmalıdır.
func (s *Servis) OturumAcIste(ad string) {
	s.oturumIsi(ileti.IstekOturumAc, func(ctx context.Context) error {
		ad, err := s.OturumAc(ctx, "", ad)
		if err != nil {
			return err
		}
		// Liste okunamasa da oturum açılmıştır.
		_ = s.oturumlariYolla(ctx)
		s.giden.ekle(ileti.OturumAcildi{Ad: ad})
		return nil
	})
}

func (s *Servis) OturumBitirIste(ad string) {
	s.oturumIsi(ileti.IstekOturumBitir, func(ctx context.Context) error {
		if err := s.OturumBitir(ctx, "", ad); err != nil {
			return err
		}
		// Liste okunamasa da oturum bitmiştir; uygulama onu bir sonraki listeden öğrenir.
		_ = s.oturumlariYolla(ctx)
		return nil
	})
}

func (s *Servis) OturumAdlandirIste(ad, yeni string) {
	s.oturumIsi(ileti.IstekOturumAdlandir, func(ctx context.Context) error {
		if err := s.OturumAdlandir(ctx, "", ad, yeni); err != nil {
			return err
		}
		// Liste okunamasa da ad değişmiştir; uygulama onu bir sonraki listeden öğrenir.
		_ = s.oturumlariYolla(ctx)
		return nil
	})
}

func (s *Servis) oturumlariYolla(ctx context.Context) error {
	oturumlar, _, err := s.Oturumlar(ctx)
	if err != nil {
		return err
	}
	telefonda := map[string]int{}
	s.kilit.Lock()
	for t := range s.telefondakiler {
		telefonda[t.kimlik]++
	}
	s.kilit.Unlock()
	ogeler := make([]ileti.Oturum, len(oturumlar))
	for i, o := range oturumlar {
		ogeler[i] = ileti.Oturum{OturumBilgisi: o, Telefonda: telefonda[o.Kimlik]}
		// Uygulama oturumu adıyla bilir; kimlik, kopup geri gelen telefon içindir. Son hareket öbür
		// Mac'lerin listesini sıralar, bu Mac'inkinde gösterilmez.
		ogeler[i].Kimlik, ogeler[i].Hareket = "", time.Time{}
	}
	s.giden.ekle(ileti.Oturumlar{TmuxYolu: s.terminal.TmuxYolu(), Oturumlar: ogeler})
	return nil
}

// oturumIsi, uygulamanın oturum isteklerini arka planda ama geliş sırasıyla yürütür; eski bir
// liste yenisinden sonra yollanmaz. Hatasını isteğe yanıt olarak yollar.
func (s *Servis) oturumIsi(istek ileti.Istek, is func(ctx context.Context) error) {
	s.kilit.Lock()
	once, bitti := s.sonOturumIsi, make(chan struct{})
	s.sonOturumIsi = bitti
	s.kilit.Unlock()

	s.arkaplan(func() {
		defer close(bitti)
		if once != nil {
			<-once
		}
		if err := is(s.yasam); err != nil && s.yasam.Err() == nil {
			s.giden.ekle(ileti.Hata{Mesaj: oturumHataMetni(err, istek), Istek: istek})
		}
	})
}
