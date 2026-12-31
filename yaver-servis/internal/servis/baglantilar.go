package servis

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

// bagliOgesi, uygulamanın bağlı cihazlar listesindeki bir satırdır.
type bagliOgesi struct {
	ID             string          `json:"id"`
	Ad             string          `json:"ad"`
	IsletimSistemi string          `json:"isletimSistemi"`
	Baglantilar    []baglantiOgesi `json:"baglantilar"`
}

type baglantiOgesi struct {
	Tur       gecis.Tur `json:"tur"`
	Baslangic time.Time `json:"baslangic"`
}

func (s *Servis) baglantilarDegisti() {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.baglilariYollaKilitli()
	s.durumYollaKilitli(false)
}

func (s *Servis) baglilariYollaKilitli() {
	sira := map[string]int{}
	var baglilar []bagliOgesi
	for _, b := range s.defter.Baglantilar() {
		i, varMi := sira[b.CihazID]
		if !varMi {
			i = len(baglilar)
			sira[b.CihazID] = i
			c := s.taninan(b.CihazID)
			baglilar = append(baglilar, bagliOgesi{ID: b.CihazID, Ad: c.Ad, IsletimSistemi: c.IsletimSistemi})
		}
		baglilar[i].Baglantilar = append(baglilar[i].Baglantilar, baglantiOgesi{Tur: b.Tur, Baslangic: b.Baslangic})
	}
	ogeler := make([]any, len(baglilar))
	for i, b := range baglilar {
		ogeler[i] = b
	}
	s.giden.ekle(ileti.BagliCihazlar{Cihazlar: ogeler})
}

// taninan, istek yollamış bir cihazın Tailscale'deki bilgisidir. Tailscale o an okunamasa da
// açık bağlantının kime ait olduğu söylenebilsin diye son bilinen hâl saklanır.
func (s *Servis) taninan(id string) tailnet.Cihaz {
	if c, varMi := s.taninanlar.Load(id); varMi {
		return c.(tailnet.Cihaz)
	}
	return tailnet.Cihaz{ID: id}
}

// BaglantilariKes, cihazın açık bağlantılarını keser; id boşsa bütün cihazlarınkini. Erişim
// açık kalır, cihaz yeniden bağlanabilir. Kesilecek bir şey olmasa da güncel liste ve durum
// yollanır; "kesiliyor" görünümü ancak öyle biter.
func (s *Servis) BaglantilariKes(id string) {
	kesilen := s.defter.Kes(id)
	if kesilen > 0 {
		// Liste ve durum, bağlantılar kapanırken zaten yollanmıştır.
		s.kayit.Yaz(kayit.OlayBaglantilarKesildi, append([]kayit.Alan{kayit.A("kesilen", kesilen)}, s.cihazAlanlari(id)...)...)
		return
	}
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.baglilariYollaKilitli()
	s.durumYollaKilitli(true)
}

// cihazAlanlari, işi yapan ya da işin yapıldığı cihazı kayda yazar; kimlik boşsa cihaz yoktur.
func (s *Servis) cihazAlanlari(id string) []kayit.Alan {
	if id == "" {
		return nil
	}
	return []kayit.Alan{kayit.A("cihaz", s.taninan(id).Ad), kayit.A("cihazId", id)}
}

// CihazlariIste, tailnet'teki cihazları okur. Komut saniyeler sürebildiği için beklenmez.
func (s *Servis) CihazlariIste() {
	s.arkaplan(func() {
		cihazlar, err := s.TailnetCihazlari(context.Background())
		if err != nil {
			s.giden.ekle(ileti.Hata{Mesaj: err.Error(), Istek: ileti.IstekCihazlariIste})
			return
		}
		ogeler := make([]any, len(cihazlar))
		for i, c := range cihazlar {
			ogeler[i] = c
		}
		s.giden.ekle(ileti.Cihazlar{Cihazlar: ogeler})
	})
}

// BiletVer, cihaza WebSocket için tek kullanımlık bilet verir.
func (s *Servis) BiletVer(cihazID string, tur gecis.Tur) (string, error) {
	return s.defter.BiletVer(cihazID, tur)
}

// ErrErisimKapali, bağlantı kurulurken uzaktan erişim kapandıysa döner.
var ErrErisimKapali = errors.New("uzaktan erişim kapalı")

// BaglantiAc, ekran ve terminal köprülerinin bağlantıyı deftere ve kayda işlediği yerdir.
// Dönen birak bağlantı bitince mutlaka çağrılır; servis kapanırken onu bekler. kapat için
// gecis.BaglantiEkle'nin koşulları geçerlidir. kusak, biletin harcandığı andaki kesme
// sırasıdır (yetki.Kusak): bilet harcandıktan sonra "Bağlantıları Kes" denildiyse bağlantı
// gecis.ErrKesildi ile reddedilir.
func (s *Servis) BaglantiAc(cihazID string, kusak uint64, tur gecis.Tur, kapat func(gecis.KesmeNedeni)) (birak func(), err error) {
	defterdenBirak, err := s.defter.BaglantiEkle(cihazID, gecis.Kusak(kusak), tur, kapat)
	if errors.Is(err, gecis.ErrErisimBitti) {
		return nil, ErrErisimKapali
	}
	if err != nil {
		return nil, err
	}
	// Erişim, bilet kullanıldıktan sonra ve bağlantı eklenmeden önce kapandıysa toplu kesme
	// bu bağlantıyı görmemiştir; açık kalmasın.
	if !s.baglantiyiSay() {
		defterdenBirak()
		return nil, ErrErisimKapali
	}
	bitti := s.kayit.BaglantiBasladi(cihazID, s.taninan(cihazID).Ad, string(tur))
	return sync.OnceFunc(func() {
		defterdenBirak()
		bitti()
		s.isler.Done()
	}), nil
}

// baglantiyiSay, erişim hâlâ açıksa kapanışa bu bağlantıyı bekletir. Beklenmeseydi süreç,
// telefona kapanış nedeni gitmeden ve bağlantının bittiği kayda düşmeden çıkardı.
func (s *Servis) baglantiyiSay() bool {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if s.hal.asama != ileti.AsamaAcik {
		return false
	}
	s.isler.Add(1)
	return true
}
