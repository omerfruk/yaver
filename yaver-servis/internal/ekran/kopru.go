// Package ekran, telefonun WebSocket bağlantısını bu Mac'in Ekran Paylaşma sunucusuna bağlar.
//
// Mac'e girişi köprü yapar: telefon adı ve parolayı ilk iletide yollar ya da kayıtlı olanın
// kullanılmasını ister, köprü Ekran Paylaşma'ya kendisi girer ve telefona "giriş gerekmez"
// der. Parola telefona geri gitmez, burada yalnızca giriş süresince bellekte durur.
//
// Köprüden ekran görüntüsü, basılan tuşlar ve Mac'in giriş bilgileri geçer. Bu yüzden paket
// kayıt almaz ve geçen veriyi saymaz; dışarıya yalnızca bağlantının başlayıp bittiğini ve
// kayıtlı girişin sonucunu söyler.
package ekran

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	// hedefAdresi istekten alınmaz: alınsaydı köprü, telefonu bu Mac'teki ve ağındaki her
	// kapıya bağlayan bir vekile dönüşürdü.
	hedefAdresi = "127.0.0.1:5900"

	// Bir telefonda iki sekme olağandır; daha fazlası ya unutulmuş ya da ölmüş bağlantıdır.
	cihazBasinaAzami = 2
)

// sureler, köprünün beklemeleridir; testler kısaltır.
type sureler struct {
	kopru.Sureler
	baglanma    time.Duration
	durumBayati time.Duration
	// ilkIleti: telefonun giriş iletisi ve ardından RFB selamı için.
	ilkIleti time.Duration
	// uygulama: kayıtlı bilgiyi Anahtar Zinciri'nden okuyan uygulamanın yanıtı için.
	uygulama time.Duration
	// macGirisi: Ekran Paylaşma'nın girişe yanıtı için.
	macGirisi time.Duration
}

var varsayilanSureler = sureler{
	Sureler: kopru.VarsayilanSureler,
	// Hedef bu Mac'tir, yanıtı ya hemen gelir ya hiç. Telefon /api/kimlik'i 3 sn bekler.
	baglanma:    time.Second,
	durumBayati: 5 * time.Second,
	ilkIleti:    10 * time.Second,
	// Uygulama bu Mac'tedir. Yanıt gelmezse telefon giriş sayfasını gösterir; uzun beklemek
	// yalnızca o sayfayı geciktirir.
	uygulama: 3 * time.Second,
	// Yanlış denemelerden sonra Mac yanıtı bilerek geciktirir.
	macGirisi: 30 * time.Second,
}

// Baglantilar, açılan köprünün deftere ve kayda işlendiği yerdir; *servis.Servis karşılar.
type Baglantilar interface {
	BaglantiAc(cihazID string, kusak uint64, tur gecis.Tur, kapat func(gecis.KesmeNedeni)) (birak func(), err error)
}

// Girisler, kayıtlı giriş bilgisinin durduğu yerdir; *servis.Servis karşılar. Bilgi Mac'in
// Anahtar Zinciri'ndedir ve oraya yalnızca uygulama erişir.
type Girisler interface {
	EkranGirisiKayitli() bool
	// KayitliEkranGirisi'nin döndürdüğü parola çağıranındır; işi bitince siler. Kayıt yoksa
	// ya da ctx bitene dek alınamadıysa tamam yanlıştır.
	KayitliEkranGirisi(ctx context.Context) (kullanici string, parola []byte, tamam bool)
	// EkranGirisiSakla parolayı kopyalar; verilen dilim çağıranda kalır.
	EkranGirisiSakla(kullanici string, parola []byte)
	EkranGirisiSil(neden ileti.GirisSilmeNedeni)
	// KayitliGirisOldu, kayıtlı bilgiyle yapılan denemeyi kayda geçirir.
	KayitliGirisOldu(cihazID string, basarili bool, neden string)
}

// Servis, köprünün servisten beklediklerinin tamamıdır.
type Servis interface {
	Baglantilar
	Girisler
}

// Kopru, /ws/ekran ucudur. Yetki zincirinin arkasında çalışır; bileti zincir harcar.
type Kopru struct {
	baglantilar Baglantilar
	girisler    Girisler
	hedef       string
	sureler     sureler
	baglan      func() (net.Conn, error)

	aciklar *kopru.Aciklar
	// kayitliSira, kayıtlı bilgiyle süren tek denemenin yeridir.
	kayitliSira chan struct{}

	durumKilidi sync.Mutex
	acik        bool
	bakilan     time.Time
}

type Secenek func(*Kopru)

// HedefIle yalnızca testler içindir. Bu Mac'in dışını gösteren adres kurulumda durdurur;
// ad da kabul edilmez, çünkü neye çözüleceği bilinemez.
func HedefIle(adres string) Secenek {
	hedef, err := netip.ParseAddrPort(adres)
	if err != nil || !hedef.Addr().IsLoopback() || hedef.Port() == 0 {
		panic(fmt.Sprintf("ekran: hedef bu Mac'te olmalıdır: %q", adres))
	}
	return func(k *Kopru) { k.hedef = adres }
}

func Yeni(servis Servis, secenekler ...Secenek) *Kopru {
	k := &Kopru{
		baglantilar: servis,
		girisler:    servis,
		kayitliSira: make(chan struct{}, 1),
		hedef:       hedefAdresi,
		sureler:     varsayilanSureler,
		aciklar:     kopru.YeniAciklar(cihazBasinaAzami),
	}
	for _, s := range secenekler {
		s(k)
	}
	k.baglan = func() (net.Conn, error) {
		return net.DialTimeout("tcp", k.hedef, k.sureler.baglanma)
	}
	return k
}

// Acik, Ekran Paylaşma'nın bağlantı kabul edip etmediğini söyler. Yanıt birkaç saniye
// saklanır: her bakış karşı tarafta gerçek bir bağlantı açar ve bu soru sık sorulur.
func (k *Kopru) Acik() bool {
	k.durumKilidi.Lock()
	defer k.durumKilidi.Unlock()
	if k.bakilan.IsZero() || time.Since(k.bakilan) >= k.sureler.durumBayati {
		ekran, err := k.baglan()
		if err == nil {
			_ = ekran.Close()
		}
		k.acik, k.bakilan = err == nil, time.Now()
	}
	return k.acik
}

// durumuYaz, köprünün gördüğünü saklanan yanıta da işler; telefon 4503 alıp özelliğe yeniden
// baktığında hâlâ açık görmesin.
func (k *Kopru) durumuYaz(acik bool) {
	k.durumKilidi.Lock()
	defer k.durumKilidi.Unlock()
	k.acik, k.bakilan = acik, time.Now()
}

// ServeHTTP, köprü kapanana dek dönmez.
func (k *Kopru) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cihazID, tamam := yetki.CihazID(r.Context())
	if !tamam {
		// Yalnızca uç yanlış sınıfla yazılırsa olur; o yanlış köprüyü herkese açmasın.
		w.WriteHeader(http.StatusForbidden)
		return
	}

	// Giriş bilgisi yalnızca ilk iletide kabul edilir. Adreste başka bir şey taşıyan istek
	// yanlış yazılmış bir istemcidir; sessizce yok sayılsaydı parola adrese yazılabilirdi.
	if sorgu := r.URL.Query(); len(sorgu) != 1 || !sorgu.Has("bilet") {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	// Kuşak yoksa bağlantı en eski kuşaktan sayılır: herhangi bir kesmeden sonra reddedilir.
	kusak, _ := yetki.Kusak(r.Context())
	hat := kopru.Kabul(w, r, k.sureler.Sureler)
	if hat == nil {
		return
	}

	ekran, err := k.baglan()
	switch {
	case err == nil:
		k.durumuYaz(true)
	case dinlenmiyor(err):
		k.durumuYaz(false)
		hat.Reddet(ekranPaylasmaKapali)
		return
	default:
		hat.Reddet(kopru.IcHata)
		return
	}

	// Ekran Paylaşma'ya bağlandıktan sonra açılır ki kayda yalnızca kurulan köprüler geçsin.
	birak, err := k.baglantilar.BaglantiAc(cihazID, kusak, gecis.TurEkran, func(neden gecis.KesmeNedeni) {
		hat.Bitir(kopru.KesmeKapanisi(neden))
	})
	if err != nil {
		// Bilet harcandıktan sonra cihazın bağlantıları kesilmiş ya da erişim kapanmıştır.
		_ = ekran.Close()
		hat.Reddet(kopru.AcilisReddi(err))
		return
	}
	defer birak()
	defer k.aciklar.Ekle(cihazID, hat)()
	(&baglanti{kopru: k, cihazID: cihazID, hat: hat, ekran: ekran}).yurut()
}

func dinlenmiyor(err error) bool {
	var ag net.Error
	return errors.Is(err, syscall.ECONNREFUSED) || (errors.As(err, &ag) && ag.Timeout())
}
