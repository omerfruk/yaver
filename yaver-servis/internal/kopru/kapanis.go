package kopru

import (
	"errors"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
)

// Kapanis, köprünün neden bittiğidir. Sıfır değeri "telefon gitti" demektir: söylenecek kimse
// olmadığı için bağlantı kapanış çerçevesi yollanmadan bırakılır.
type Kapanis struct {
	Kod   websocket.StatusCode
	Neden string
}

// Kapanış kodları ve nedenleri telefon arayüzüyle ortaktır; değişirse arayüz de değişmelidir.
// Yalnızca tek bir köprünün kullandığı kodlar o köprünün paketindedir.
//
// Tarayıcı, reddedilen bir WebSocket yükseltmesinin yanıtını sayfaya okutmaz. Nedenini
// telefonun bilmesi gereken her ret bu yüzden önce kabul edilir, sonra koduyla kapatılır.
var (
	TelefonGitti  = Kapanis{}
	OturumBitti   = Kapanis{websocket.StatusNormalClosure, "oturum-bitti"} // 1000: Mac'teki uç kapattı
	IletiCokBuyuk = Kapanis{websocket.StatusMessageTooBig, ""}             // 1009: çerçeveyi kitaplık yollar, neden metni onundur
	ErisimKapandi = Kapanis{4401, "erisim-kapandi"}                        // uzaktan erişim kapandı
	// BaglantiKesildi'yi alan telefon kendiliğinden yeniden bağlanmaz; bu yüzden
	// ErisimKapandi'dan ayrıdır.
	BaglantiKesildi = Kapanis{4403, "baglanti-kesildi"}
	CokBaglanti     = Kapanis{4429, "cok-baglanti"} // aynı telefon yeni bir bağlantı açtı
	IcHata          = Kapanis{4500, "ic-hata"}
)

// AcilisReddi, deftere işlenemeyen bağlantının telefona hangi kodla söyleneceğidir. Bilet
// harcandıktan sonra kullanıcı bağlantıları kestiyse telefon kendiliğinden geri dönmemelidir.
func AcilisReddi(err error) Kapanis {
	if errors.Is(err, gecis.ErrKesildi) {
		return BaglantiKesildi
	}
	return ErisimKapandi
}

// KesmeKapanisi, defterin kestiği bağlantının telefona hangi kodla söyleneceğidir.
func KesmeKapanisi(neden gecis.KesmeNedeni) Kapanis {
	if neden == gecis.KesmeKullanici {
		return BaglantiKesildi
	}
	return ErisimKapandi
}
