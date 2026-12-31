// Package kopru, telefondan gelen WebSocket bağlantısının bütün köprülerde aynı olan
// yarısıdır: kabul, okuma ve yazma sınırları, canlılık yoklaması, kapanış, cihaz başına sınır.
//
// Buradan ekran görüntüsü, basılan tuşlar ve terminal metni geçer. Bu yüzden paket kayıt
// almaz ve geçen veriyi saymaz.
package kopru

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// AzamiIleti, telefondan gelen tek bir iletinin sınırıdır. Bir tuş ya da dokunuş birkaç
// bayttır; büyük olabilen tek şey yapıştırılan metindir.
const AzamiIleti = 1 << 20

// Sureler, köprünün telefonu beklediği sürelerdir; testler kısaltır.
type Sureler struct {
	Yazma     time.Duration
	Yoklama   time.Duration
	Sessizlik time.Duration
	Kapanis   time.Duration
}

var VarsayilanSureler = Sureler{
	// Tünele ya da asansöre giren telefon bu sürede geri gelebilir.
	Yazma: 30 * time.Second,
	// iOS arka plandaki sayfanın bağlantısını haber vermeden öldürür. En geç bir dakikada
	// anlaşılır; daha kısası, yavaş ağda büyük bir karenin arkasında bekleyen yanıtı ölüm sanardı.
	Yoklama:   15 * time.Second,
	Sessizlik: 45 * time.Second,
	// Servisin bütün kapanışı 2,5 sn'ye sığmalıdır.
	Kapanis: time.Second,
}

// Hat, köprünün telefon ucudur.
type Hat struct {
	ws      *websocket.Conn
	ag      net.Conn // ws'nin altındaki bağlantı
	sureler Sureler

	basi         time.Time
	sonDuyum     atomic.Int64 // telefondan son bir şey geldiğinde basi'ndan geçen süre
	bekletiliyor atomic.Bool

	birKez sync.Once
	yasam  context.Context // Bitir'e dek sürer
	sonlan context.CancelFunc
	neden  Kapanis // yasam bittikten sonra okunur
}

func yeniHat(s Sureler) *Hat {
	h := &Hat{sureler: s, basi: time.Now()}
	h.yasam, h.sonlan = context.WithCancel(context.Background())
	return h
}

// Kabul, isteği WebSocket'e yükseltir. Yükseltilemezse yanıtı yazmıştır ve nil döner.
func Kabul(w http.ResponseWriter, r *http.Request, s Sureler) *Hat {
	h := yeniHat(s)
	alt := &altBaglanti{ResponseWriter: w}
	ws, err := websocket.Accept(alt, r, kabulSecenekleri(r.Host, func(context.Context, []byte) { h.duyuldu() }))
	if err != nil {
		h.sonlan()
		return nil
	}
	ws.SetReadLimit(AzamiIleti)
	h.ws, h.ag = ws, alt.ag
	return h
}

// Bitir, köprünün kapanmasını ister ve beklemeden döner. İlk neden geçerlidir: bir uç
// kapanınca öbür yönün aldığı hata sonuçtur, neden değil.
func (h *Hat) Bitir(neden Kapanis) {
	h.birKez.Do(func() {
		h.neden = neden
		h.sonlan()
	})
}

// Yasam, köprünün kapanması istenince biten bağlamdır; köprü adına bekleyen her iş ona bağlanır.
func (h *Hat) Yasam() context.Context { return h.yasam }

// Reddet, daha yürütülmemiş köprüyü nedeniyle kapatır.
func (h *Hat) Reddet(neden Kapanis) {
	h.Bitir(neden)
	h.kapat()
}

// Yurut, verilen işleri başlatır ve biri Bitir'i çağırana dek bekler; hepsi durmadan dönmez,
// geride goroutine kalmaz. macUcunuKapat, işlerin Mac tarafında beklediği okuma ve yazmaları
// uyandırmalıdır. Telefonun yanıtı beklenmeden çağrılır: kesilen telefon yanıt vermese de
// Mac'teki oturumu o anda biter.
func (h *Hat) Yurut(macUcunuKapat func(), isler ...func()) {
	var bekle sync.WaitGroup
	for _, is := range isler {
		bekle.Go(is)
	}
	bekle.Go(h.canliligiIzle)
	<-h.yasam.Done()
	bekle.Go(macUcunuKapat)
	h.kapat()
	bekle.Wait()
}

// kapat'ta NetConn.Close yerine ws.Close kullanılır, çünkü telefon nedeni ancak kapanış
// çerçevesinden öğrenir.
func (h *Hat) kapat() {
	// Kitaplık, takılı bir yazmanın bitmesini ve telefonun yanıtını beşer saniye bekler.
	_ = h.ag.SetDeadline(time.Now().Add(h.sureler.Kapanis))
	if h.neden == TelefonGitti {
		_ = h.ws.CloseNow()
		return
	}
	_ = h.ws.Close(h.neden.Kod, h.neden.Neden)
}

// YazMetin, köprünün kendi iletisini telefona yollar; akan veriyle karışmasın diye metin çerçevesidir.
func (h *Hat) YazMetin(ileti []byte) bool { return h.yaz(websocket.MessageText, ileti) }

// Yaz, veriyi telefona yollar; yollanamazsa köprünün bitmesini ister. Telefon yavaşsa bekler
// ve çağıranın okumasını da durdurur; araya kuyruk konsaydı büyürdü. Süresi dolarsa kitaplık
// bağlantıyı koparır: veriyi okumayan telefona kapanış çerçevesi de ulaşmazdı.
func (h *Hat) Yaz(veri []byte) bool { return h.yaz(websocket.MessageBinary, veri) }

func (h *Hat) yaz(tur websocket.MessageType, veri []byte) bool {
	ctx, iptal := context.WithTimeout(context.Background(), h.sureler.Yazma)
	defer iptal()
	if h.ws.Write(ctx, tur, veri) != nil {
		h.Bitir(TelefonGitti)
		return false
	}
	return true
}

// Sonraki, telefonun sıradaki iletisini bekler. Yanlış dönerse köprünün bitmesini istemiştir.
func (h *Hat) Sonraki() (tur websocket.MessageType, ileti io.Reader, tamam bool) {
	tur, ileti, err := h.ws.Reader(context.Background())
	if err != nil {
		h.Bitir(okumaKapanisi(err))
		return 0, nil, false
	}
	return tur, ileti, true
}

// Akit, iletiyi sonuna dek parça parça yaz'a verir; sonuna gelmeden sıradaki ileti okunamaz.
// Yazma hatasında köprüyü bitirmeden yanlış döner: Mac'teki uç kapatmıştır ama son sözü daha
// okunmamış olabilir, köprüyü onu okuyan yön kapatır. io.Copy kullanılmaz, çünkü TCP'ye
// yazarken her ileti için kendi arabelleğini ayırırdı.
func (h *Hat) Akit(ileti io.Reader, arabellek []byte, yaz func([]byte) error) bool {
	for {
		n, err := ileti.Read(arabellek)
		if n > 0 {
			h.duyuldu()
			if yaz(arabellek[:n]) != nil {
				return false
			}
		}
		if errors.Is(err, io.EOF) {
			return true
		}
		if err != nil {
			h.Bitir(okumaKapanisi(err))
			return false
		}
	}
}

func okumaKapanisi(err error) Kapanis {
	if errors.Is(err, websocket.ErrMessageTooBig) {
		return IletiCokBuyuk
	}
	return TelefonGitti
}

// Beklet, Mac'teki ucun uzun süre almayabileceği bir yazmayı sarar. O sürede telefon
// okunmadığı için yanıtları da duyulmaz; sessizliği ona yazılsaydı yaşayan telefon kapatılırdı.
func (h *Hat) Beklet(yaz func()) {
	h.bekletiliyor.Store(true)
	yaz()
	h.duyuldu()
	h.bekletiliyor.Store(false)
}

// canliligiIzle, sessizce ölmüş telefonu bulur. Yalnızca telefon susunca yoklar: kullanılan
// köprüde zaten sürekli bir şey gelir, kitaplık da yoklamayı dolu bir hatta 5 sn'de yazamazsa
// bağlantıyı koparır.
func (h *Hat) canliligiIzle() {
	tik := time.NewTicker(h.sureler.Yoklama)
	defer tik.Stop()
	for {
		select {
		case <-h.yasam.Done():
			return
		case <-tik.C:
		}
		switch sessiz := time.Since(h.basi) - time.Duration(h.sonDuyum.Load()); {
		case h.bekletiliyor.Load():
		case sessiz >= h.sureler.Sessizlik:
			h.Bitir(TelefonGitti)
			return
		case sessiz >= h.sureler.Yoklama:
			// Sonucuna bakılmaz: geç gelen yanıt da duyulur ve sayılır.
			ctx, iptal := context.WithTimeout(context.Background(), h.sureler.Yoklama)
			_ = h.ws.Ping(ctx)
			iptal()
		}
	}
}

func (h *Hat) duyuldu() { h.sonDuyum.Store(int64(time.Since(h.basi))) }

// kabulSecenekleri, kitaplığın kendi Origin denetimine yetki zincirinin kuralını verir: aynı
// tailnet, aynı kapı. Zincir kaynağı zaten denetler; bu denetim yine de kapatılmaz ki
// zincirdeki bir yanlış tek başına yetmesin. Kalıp verilmeseydi yalnızca bu Mac'in sunduğu
// sayfa geçer, öbür Mac'lerden açılan sayfa bağlanamazdı.
func kabulSecenekleri(host string, yanitGeldi func(context.Context, []byte)) *websocket.AcceptOptions {
	s := &websocket.AcceptOptions{
		Subprotocols: []string{"binary"}, // noVNC ister
		// Görüntü zaten sıkıştırılmış gelir, terminal metni küçüktür; sıkıştırmak işlemci ve
		// bağlantı başına bellek harcar.
		CompressionMode: websocket.CompressionDisabled,
		OnPongReceived:  yanitGeldi,
	}
	if _, sonek, tamam := strings.Cut(host, "."); tamam {
		s.OriginPatterns = []string{"https://*." + sonek}
	}
	return s
}

// altBaglanti, yükseltilen bağlantının kendisini de saklar. Kitaplık onu dışarı vermez ama
// kapanışa süre koymanın tek yolu odur.
type altBaglanti struct {
	http.ResponseWriter
	ag net.Conn
}

func (a *altBaglanti) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	ag, tampon, err := http.NewResponseController(a.ResponseWriter).Hijack()
	a.ag = ag
	return ag, tampon, err
}
