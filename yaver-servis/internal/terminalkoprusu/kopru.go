// Package terminalkoprusu, telefonun WebSocket bağlantısını bu Mac'teki bir terminal
// oturumuna bağlar.
//
// Köprünün öbür ucu bu Mac'te tam yetkili bir kabuktur ve içinden parolalar da geçer. Bu
// yüzden paket kayıt almaz ve geçen baytları ne yazar ne sayar; dışarıya yalnızca bağlantının
// başlayıp bittiğini söyler.
package terminalkoprusu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/iterm"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	// Bir telefonda birkaç oturum arasında gezmek olağandır; daha fazlası unutulmuş ya da
	// ölmüş bağlantıdır.
	cihazBasinaAzami = 4

	varsayilanOturum = "yaver"
	varsayilanSutun  = 80
	varsayilanSatir  = 24
)

// sureler, köprünün beklemeleridir; testler kısaltır.
type sureler struct {
	kopru.Sureler
	acilis time.Duration
	sonSoz time.Duration
}

var varsayilanSureler = sureler{
	Sureler: kopru.VarsayilanSureler,
	// tmux olağan hâlde onda bir saniyede açar; telefon takılmış bir tmux'u bundan uzun beklemesin.
	acilis: 10 * time.Second,
	// Biten sürecin son çıktısı yarım saniye kadar okunmayı bekleyebilir. Arkada kalan bir
	// alt süreç terminali açık tutarsa çıktının sonu hiç gelmez.
	sonSoz: time.Second,
}

// Servis, köprünün deftere ve kayda işlendiği yerdir; *servis.Servis karşılar.
type Servis interface {
	BaglantiAc(cihazID string, kusak uint64, tur gecis.Tur, kapat func(gecis.KesmeNedeni)) (birak func(), err error)
	// OturumaBaglandi, oturumun telefonda da açık olduğunu Mac'teki listeye yansıtır. adDegisti,
	// oturuma yeni ad verilince çağrılır ve beklemeden dönmelidir.
	OturumaBaglandi(kimlik string, adDegisti func(ad string)) (ayrildi func())
	// PencereAc, başka bir uygulamada açık duran terminali yansıtmak üzere açar.
	PencereAc(ctx context.Context, cihazID, id string) (ayna.Kaynak, error)
}

// Yansıtılacak pencere açılamadığında telefona söylenen nedenler. 446x ekran köprüsünündür.
var (
	izinBekleniyor = kopru.Kapanis{Kod: 4470, Neden: "iterm-izni-bekleniyor"}
	izinYok        = kopru.Kapanis{Kod: 4471, Neden: "iterm-izni-yok"}
	itermKapali    = kopru.Kapanis{Kod: 4472, Neden: "iterm-api-kapali"}
	pencereYok     = kopru.Kapanis{Kod: 4473, Neden: "pencere-yok"}
)

func acilmamaNedeni(err error) kopru.Kapanis {
	switch {
	case errors.Is(err, iterm.ErrIzinBekleniyor):
		return izinBekleniyor
	case errors.Is(err, iterm.ErrIzinYok):
		return izinYok
	case errors.Is(err, iterm.ErrKapali):
		return itermKapali
	case errors.Is(err, pencere.ErrPencereYok), errors.Is(err, pencere.ErrYansitilamaz), errors.Is(err, ayna.ErrBitti), errors.Is(err, ajan.ErrTerminalBitti):
		return pencereYok
	default:
		return kopru.IcHata
	}
}

// kabuk, *terminal.Baglanti'nin köprüde kullanılan yüzüdür.
type kabuk interface {
	io.ReadWriteCloser
	Boyutla(sutun, satir int) error
	Bitti() <-chan struct{}
	Kimlik() string
}

// Kopru, /ws/terminal ucudur. Yetki zincirinin arkasında çalışır; bileti zincir harcar.
type Kopru struct {
	servis   Servis
	terminal *terminal.Yonetici
	sureler  sureler
	aciklar  *kopru.Aciklar
	baglan   func(ctx context.Context, oturum string, sutun, satir int) (kabuk, error)
}

func Yeni(servis Servis, yonetici *terminal.Yonetici) *Kopru {
	return &Kopru{
		servis:   servis,
		terminal: yonetici,
		sureler:  varsayilanSureler,
		aciklar:  kopru.YeniAciklar(cihazBasinaAzami),
		baglan: func(ctx context.Context, oturum string, sutun, satir int) (kabuk, error) {
			b, err := yonetici.Baglan(ctx, oturum, sutun, satir)
			if err != nil {
				return nil, err
			}
			return b, nil
		},
	}
}

// TmuxVar, bağlantı kopunca oturumun yaşayıp yaşamayacağını söyler.
func (k *Kopru) TmuxVar() bool { return k.terminal.TmuxVar() }

// ServeHTTP, köprü kapanana dek dönmez.
func (k *Kopru) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cihazID, tamam := yetki.CihazID(r.Context())
	if !tamam {
		// Yalnızca uç yanlış sınıfla yazılırsa olur; o yanlış, kabuğu herkese açmasın.
		w.WriteHeader(http.StatusForbidden)
		return
	}
	// Kuşak yoksa bağlantı en eski kuşaktan sayılır: herhangi bir kesmeden sonra reddedilir.
	kusak, _ := yetki.Kusak(r.Context())
	i, red := istekCoz(r.URL.Query())
	if red != nil {
		red.yaz(w)
		return
	}
	hat := kopru.Kabul(w, r, k.sureler.Sureler)
	if hat == nil {
		return
	}

	// Kabuktan önce açılır: bileti harcandıktan sonra kesilen telefon için
	// kabuk hiç başlatılmaz.
	birak, err := k.servis.BaglantiAc(cihazID, kusak, gecis.TurTerminal, func(neden gecis.KesmeNedeni) {
		hat.Bitir(kopru.KesmeKapanisi(neden))
	})
	if err != nil {
		hat.Reddet(kopru.AcilisReddi(err))
		return
	}
	defer birak()
	defer k.aciklar.Ekle(cihazID, hat)()

	kabuk, err := k.kabukAc(hat, cihazID, i)
	if err != nil {
		// Beklerken kesildiyse ilk neden geçerlidir.
		hat.Reddet(acilmamaNedeni(err))
		return
	}
	b := &baglanti{hat: hat, kabuk: kabuk, adlar: make(chan string, 1), sonSozSuresi: k.sureler.sonSoz, fareAc: func(ctx context.Context) {
		// tmux yoksa ya da oturum o anda bittiyse yapılacak bir şey yoktur.
		_ = k.terminal.FareAc(ctx, kabuk.Kimlik())
	}}
	if kabuk.Kimlik() != "" {
		b.adDegisti(i.oturum)
	}
	defer k.servis.OturumaBaglandi(kabuk.Kimlik(), b.adDegisti)()
	b.yurut()
}

func (k *Kopru) kabukAc(hat *kopru.Hat, cihazID string, i istek) (kabuk, error) {
	ctx, iptal := context.WithTimeout(hat.Yasam(), k.sureler.acilis)
	defer iptal()
	if i.pencere != "" {
		kaynak, err := k.servis.PencereAc(ctx, cihazID, i.pencere)
		if err != nil {
			return nil, err
		}
		b, err := ayna.Bagla(ctx, kaynak)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	return k.baglan(ctx, i.oturum, i.sutun, i.satir)
}

type istek struct {
	oturum       string
	pencere      string // doluysa oturum yerine bu pencere yansıtılır
	sutun, satir int
}

// ret, yükseltmeden önce verilen yanıttır. Tarayıcı gövdesini sayfaya okutmaz; arayüz bu
// değerleri kendisi de denetler.
type ret struct {
	Hata  string `json:"hata"`
	Mesaj string `json:"mesaj"`
}

func (y *ret) yaz(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(y)
}

func istekCoz(sorgu url.Values) (istek, *ret) {
	i := istek{oturum: varsayilanOturum, sutun: varsayilanSutun, satir: varsayilanSatir}
	if degerler, verildi := sorgu["oturum"]; verildi {
		if len(degerler) != 1 || !terminal.AdGecerli(degerler[0]) {
			return istek{}, &ret{"ad-gecersiz", "Bu oturum adı kullanılamaz. Başka bir oturum seç."}
		}
		i.oturum = degerler[0]
	}
	if degerler, verildi := sorgu["pencere"]; verildi {
		if len(degerler) != 1 || !pencere.Bizim(degerler[0]) || sorgu.Has("oturum") {
			return istek{}, &ret{"pencere-gecersiz", "Bu terminal açılamaz. Listeyi yenileyip yeniden dene."}
		}
		i.pencere = degerler[0]
	}
	if !boyutCoz(sorgu, "sutun", &i.sutun) || !boyutCoz(sorgu, "satir", &i.satir) || !terminal.BoyutGecerli(i.sutun, i.satir) {
		return istek{}, &ret{"boyut-gecersiz", "Terminal bu boyutta açılamaz. Sayfayı yenileyip yeniden dene."}
	}
	return i, nil
}

func boyutCoz(sorgu url.Values, ad string, hedef *int) bool {
	degerler, verildi := sorgu[ad]
	if !verildi {
		return true
	}
	if len(degerler) != 1 {
		return false
	}
	deger, err := strconv.ParseUint(degerler[0], 10, 16)
	*hedef = int(deger)
	return err == nil
}
