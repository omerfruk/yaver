// Package servis, uzaktan erişimi, bağlantıları ve kaydı birbirine bağlar: uygulamadan
// gelen istekleri işler, olanları iletiyle bildirir, HTTP katmanına kimin geçebileceğini söyler.
//
// Kilit sırası kilit → defterin kendi kilididir. Defterin durum değiştiren
// yöntemleri bildirimi aynı goroutine'de geri çağırdığı için kilit tutulurken çağrılmaz.
package servis

import (
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayar"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

const ayarDosyaAdi = "ayarlar.json"

// Tailnet, servisin Tailscale'den beklediğidir; *tailnet.Istemci karşılar.
type Tailnet interface {
	Durum(ctx context.Context) (tailnet.Durum, error)
	ServeAc(ctx context.Context, yerelPort int, bildir func(tailnet.ServeOlayi)) error
	ServeKapat() error
	ArtikTemizle() error
}

// Terminal, oturumların yönetildiği yerdir; *terminal.Yonetici karşılar.
type Terminal interface {
	TmuxYolu() string
	Listele(ctx context.Context) ([]terminal.OturumBilgisi, error)
	Olustur(ctx context.Context, ad string) error
	Bitir(ctx context.Context, ad string) error
	AdDegistir(ctx context.Context, ad, yeni string) (kimlik string, err error)
	Ajanlar(ctx context.Context) ([]terminal.OturumAjani, error)
}

// Orca, Orca'daki ajanların kaynağıdır; *ajan.Orca karşılar.
type Orca interface {
	Var() bool
	Listele(ctx context.Context) ([]ajan.Ajan, error)
	Goster(ctx context.Context, id string) error
	BuradaGoster(ctx context.Context, id string, oMac func(anaMakine string) bool) error
	TelefonEsli(ctx context.Context) (bool, error)
}

// Pencereler, terminal uygulamalarının açık sekmeleridir; *pencere.Kaynak karşılar.
type Pencereler interface {
	Listele(ctx context.Context) ([]pencere.Pencere, error)
	Goster(ctx context.Context, id string) error
	Ac(ctx context.Context, id string) (ayna.Kaynak, error)
}

// Secenekler, servisin dışarıdan aldıklarıdır. Kayit nil olabilir; servis kayıtsız çalışır.
type Secenekler struct {
	Surum       string
	VeriKlasoru string
	Kapi        int
	Tailnet     Tailnet
	Terminal    Terminal
	Kurulum     denetim.Bagimliliklar
	Yazici      *ileti.Yazici
	Kayit       *kayit.Kayit
	// DosyaKok, ortak klasörün mutlak yoludur; boşsa dosya uçları "klasör açılamadı" der.
	DosyaKok         string
	DosyaSecenekleri []dosya.Secenek
	// Pano nil ise pano uçları kapalıdır.
	Pano Pano
	// Orca nil ise Orca'daki ajanlar listelenmez.
	Orca Orca
	// Pencereler nil ise yalnızca tmux oturumları listelenir.
	Pencereler Pencereler
	// OburMacler, öbür Mac'lerin Yaver'ine giden isteklerin yoludur; nil ise varsayılan ağ yolu.
	OburMacler http.RoundTripper
}

// Servis, tek bir çalışmanın bütün durumunu tutar. Bütün yöntemleri eşzamanlı çağrılabilir.
type Servis struct {
	surum       string
	tailnet     Tailnet
	terminal    Terminal
	kurulum     denetim.Bagimliliklar
	kayit       *kayit.Kayit
	kapi        int
	ayarDosyasi string
	giden       *gidenKuyrugu
	redler      redSinirlayici
	dosyalar    dosyaAlani
	pano        Pano
	ajanlar     ajanAlani
	pencereler  pencereAlani
	oburMacler  *oburMacler
	girisler    ekranGirisleri
	gorsel      atomic.Pointer[cihazGorseli]

	defter     *gecis.Defter
	taninanlar sync.Map // cihaz kimliğine göre tailnet.Cihaz (bkz. taninan)
	acilisAyar ayar.Ayar

	kilit          sync.Mutex
	yerelPort      int
	kapaniyor      bool
	istek          erisimIstegi
	hal            erisimHali
	oturumNo       uint64
	sonDurum       ileti.Durum
	kurulumSuruyor bool
	telefondakiler map[*telefondaki]struct{}
	sonOturumIsi   chan struct{} // uygulamanın son oturum isteği bitince kapanır
	ajanSoruluyor  bool

	isler sync.WaitGroup
	// yasam, kapanış başlayınca biter; arka plandaki komutlar kapanışı bekletmesin.
	yasam  context.Context
	sonlan context.CancelFunc
}

// Yeni, ayarı okur. Okunamaması servisi durdurmaz, erişim kapalı sayılır.
func Yeni(s Secenekler) *Servis {
	srv := &Servis{
		surum:       s.Surum,
		tailnet:     s.Tailnet,
		terminal:    s.Terminal,
		kurulum:     s.Kurulum,
		kayit:       s.Kayit,
		kapi:        s.Kapi,
		ayarDosyasi: filepath.Join(s.VeriKlasoru, ayarDosyaAdi),
		giden:       yeniGidenKuyrugu(s.Yazici),
		dosyalar:    dosyaAlani{kok: s.DosyaKok, secenekler: s.DosyaSecenekleri},
		pano:        s.Pano,
		ajanlar:     ajanAlani{orca: s.Orca},
		pencereler:  pencereAlani{kaynak: s.Pencereler},
		oburMacler:  yeniOburMacler(s.OburMacler, s.Kapi),
		hal:         erisimHali{asama: ileti.AsamaKapali},

		telefondakiler: map[*telefondaki]struct{}{},
	}
	srv.yasam, srv.sonlan = context.WithCancel(context.Background())

	a, err := ayar.Oku(srv.ayarDosyasi)
	if err != nil {
		srv.hataKaydet("ayar", err)
	}
	srv.acilisAyar = a
	srv.defter = gecis.Yeni(gecis.BildirimIle(srv.baglantilarDegisti))
	return srv
}

// Baslat, dinleyici açıldıktan sonra bir kez çağrılır. Uygulama servisin hazır olduğunu ilk
// iletiden anladığı için ilk durum her şeyden önce yollanır.
func (s *Servis) Baslat(yerelPort int) {
	s.kilit.Lock()
	s.yerelPort = yerelPort
	s.istegiDegistirKilitli(s.acilisAyar.Erisim)
	s.durumYollaKilitli(true)
	s.baglilariYollaKilitli()
	s.kilit.Unlock()

	s.isler.Go(s.erisimYurut)
	s.KurulumDenetle()
}

// Kapat, erişimi kapatır, açık bağlantıları keser ve ctx bitene dek toparlanmayı bekler.
// Kullanıcının erişim seçimi saklı kalır; servis yeniden açılınca kaldığı yerden sürer.
func (s *Servis) Kapat(ctx context.Context) {
	s.kilit.Lock()
	s.kapaniyor = true
	s.halKilitli(erisimHali{asama: ileti.AsamaKapali}, "kapanis")
	s.oturumNo++
	if s.istek.iptal != nil {
		s.istek.iptal()
	}
	s.kilit.Unlock()
	s.sonlan()

	s.isler.Go(s.defter.HepsiniKes)

	bitti := make(chan struct{})
	go func() {
		s.isler.Wait()
		s.redleriBosalt()
		s.giden.kapat()
		close(bitti)
	}()
	select {
	case <-bitti:
	case <-ctx.Done():
	}
}

// Isleyiciler, uygulamadan gelen iletileri servise bağlar. Hatalar kuyruğa konduğu için
// işleyiciler hata döndürmez; doğrudan yazılsaydı kuyrukta bekleyen iletilerin önüne geçerdi.
func (s *Servis) Isleyiciler() ileti.Isleyiciler {
	sarmala := func(is func()) func() error {
		return func() error {
			is()
			return nil
		}
	}
	metinle := func(is func(string)) func(string) error {
		return func(deger string) error {
			is(deger)
			return nil
		}
	}
	return ileti.Isleyiciler{
		Erisim: func(acik bool) error {
			s.ErisimIste(acik)
			return nil
		},
		CihazlariIste:   sarmala(s.CihazlariIste),
		BaglantilariKes: metinle(s.BaglantilariKes),
		KurulumDenetle:  sarmala(s.KurulumDenetle),
		OturumlariIste:  sarmala(s.OturumlariIste),
		OturumAc:        metinle(s.OturumAcIste),
		OturumBitir:     metinle(s.OturumBitirIste),
		OturumAdlandir:  func(ad, yeni string) error { s.OturumAdlandirIste(ad, yeni); return nil },
		AjanlariIste:    sarmala(s.AjanlariIste),
		AjanGoster: func(cihaz, id string) error {
			s.AjanGosterIste(cihaz, id)
			return nil
		},
		EkranGirisi: func(kayitli bool) error {
			s.EkranGirisiBildirildi(kayitli)
			return nil
		},
		EkranGirisiYaniti: func(istek, kullanici string, parola []byte) error {
			s.EkranGirisiYanitlandi(istek, kullanici, parola)
			return nil
		},
		CihazGorseli: func(png []byte) error {
			s.CihazGorseliBildirildi(png)
			return nil
		},
	}
}

// KurulumDenetle, denetimin sonucunu uygulamaya yollar. Sürerken gelen istek yenisini
// başlatmaz, süren denetimin sonucuyla yanıtlanır.
func (s *Servis) KurulumDenetle() {
	s.kilit.Lock()
	suruyor := s.kurulumSuruyor
	s.kurulumSuruyor = true
	s.kilit.Unlock()
	if suruyor {
		return
	}
	s.arkaplan(func() {
		maddeler := denetim.Denetle(s.yasam, s.kurulum)
		s.kilit.Lock()
		defer s.kilit.Unlock()
		s.kurulumSuruyor = false
		if !s.kapaniyor {
			// Kapanırken yarıda kesilen denetim her şeyi "bilinmiyor" gösterirdi.
			s.giden.ekle(ileti.Kurulum{Maddeler: maddeler})
		}
	})
}

// arkaplan, okuma döngüsünü bekletmemesi gereken işi kendi goroutine'inde yürütür. Kapanış
// başladıktan sonra yeni iş açılmaz; kapanış yalnızca başlamış olanları bekler.
func (s *Servis) arkaplan(is func()) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	if !s.kapaniyor {
		s.isler.Go(is)
	}
}

func (s *Servis) hataKaydet(nerede string, err error) {
	s.kayit.Hata(kayit.OlayHata, err, kayit.A("nerede", nerede))
}

// durumYollaKilitli, zorla verilmedikçe yalnızca bir şey değiştiyse yollar. Uygulama her
// erişim isteğine yanıt beklediği için o yanıtlar zorla yollanır.
func (s *Servis) durumYollaKilitli(zorla bool) {
	// Kapanma sürerken uygulama "kapatılıyor" gösterir; ara durum onu erken bitirirdi.
	if s.kapaniyor || s.hal.asama == asamaKapaniyor {
		return
	}
	d := ileti.Durum{
		Erisim:          s.istek.acik,
		ErisimDurumu:    s.hal.asama,
		Adres:           s.hal.adres,
		ServeOnayAdresi: s.hal.onayAdresi,
		Surum:           s.surum,
		BagliSayisi:     s.defter.BagliSayisi(),
	}
	if !zorla && d == s.sonDurum {
		return
	}
	s.sonDurum = d
	s.giden.ekle(d)
}

// gidenKuyrugu, iletileri eklendikleri sırayla yazar. Uygulama okumayı bırakırsa boru dolar
// ve yazma bloklanır; kuyruk olmasa o sırada tutulan kilit HTTP isteklerini ve kapanışı da durdururdu.
type gidenKuyrugu struct {
	yazici *ileti.Yazici

	kilit    sync.Mutex
	uyandir  *sync.Cond
	bekleyen []ileti.Giden
	kapali   bool
	bitti    chan struct{}
}

func yeniGidenKuyrugu(yazici *ileti.Yazici) *gidenKuyrugu {
	k := &gidenKuyrugu{yazici: yazici, bitti: make(chan struct{})}
	k.uyandir = sync.NewCond(&k.kilit)
	go k.yaz()
	return k
}

func (k *gidenKuyrugu) ekle(i ileti.Giden) {
	k.kilit.Lock()
	defer k.kilit.Unlock()
	if k.kapali {
		return
	}
	k.bekleyen = append(k.bekleyen, i)
	k.uyandir.Signal()
}

func (k *gidenKuyrugu) yaz() {
	defer close(k.bitti)
	for {
		k.kilit.Lock()
		for len(k.bekleyen) == 0 && !k.kapali {
			k.uyandir.Wait()
		}
		siradakiler := k.bekleyen
		k.bekleyen = nil
		k.kilit.Unlock()

		if len(siradakiler) == 0 {
			return
		}
		for _, i := range siradakiler {
			// Yazılamaması uygulamanın gittiğini gösterir; servisi stdin'in kapanması durdurur.
			_ = k.yazici.Yaz(i)
		}
	}
}

// kapat, bekleyenler yazılana dek döner.
func (k *gidenKuyrugu) kapat() {
	k.kilit.Lock()
	k.kapali = true
	k.uyandir.Signal()
	k.kilit.Unlock()
	<-k.bitti
}
