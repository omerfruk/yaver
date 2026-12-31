package servis

import (
	"context"
	"errors"
	"fmt"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// Uygulama bu cümleleri olduğu gibi gösterir: önce ne olduğunu, sonra ne yapılacağını söylerler.
// Erişim hatalarında yanlarında, erişimi yeniden isteyen "Yeniden Dene" düğmesi vardır.
const (
	metinAyarYazilamadi    = "Seçimin diske yazılamadı. Yaver yeniden açılınca eski hâline dönebilir; diskte yer olduğunu denetle."
	metinServeKapatilamadi = "Uzaktan erişim kapandı ama Tailscale’deki ayarı kaldırılamadı. Hiçbir istek kabul edilmiyor; Tailscale’i kapatıp aç."
	metinArtArdaKapandi    = "Uzaktan erişim art arda kesildi. Tailscale’in çalıştığını denetle, sonra Yeniden Dene’ye tıkla."
	metinCihazlarOkunamadi = "Tailscale’deki cihazlar okunamadı. Tailscale’in açık olduğundan emin ol."

	metinHTTPSKapali = "Tailscale ağında HTTPS kapalı. Tailscale yönetim sayfasındaki DNS bölümünden HTTPS sertifikalarını aç, sonra Yeniden Dene’ye tıkla."
	// Yönetim sayfası son etiketi kaldırmaya izin vermez; kullanıcı bu yüzden oraya yollanmaz.
	metinEtiketli       = "Bu Mac, Tailscale’de bir kişiye değil bir etikete bağlı. Tailscale’de oturumu kapatıp kendi hesabınla yeniden aç, sonra Yeniden Dene’ye tıkla."
	metinZamanAsimi     = "Tailscale zamanında yanıt vermedi. Tailscale’i kapatıp aç, sonra Yeniden Dene’ye tıkla."
	metinErisimAcilmadi = "Uzaktan erişim açılamadı. Yeniden Dene’ye tıkla; düzelmezse Tailscale’i kapatıp aç."
)

const (
	metinTmuxYok            = "tmux kurulu değil. Kurmak için Terminal’de “brew install tmux” yaz."
	metinOturumAdiGecersiz  = "Bu ad kullanılamaz. Türkçe harf ve boşluk olmadan en çok 32 harf, rakam, tire ya da alt çizgi yaz; tireyle başlama."
	metinOturumVar          = "Bu adda bir oturum zaten var. Başka bir ad yaz."
	metinOturumYok          = "Bu oturum artık yok. Başka bir yerden kapatılmış."
	metinOturumBizimDegil   = "Bu oturumu Yaver açmadı. Onu açtığın terminalden kapat."
	metinAdiDegistirilemez  = "Bu oturumu Yaver açmadı. Adını açtığın terminalden değiştir."
	metinOturumlarOkunamadi = "Oturumlar okunamadı. Yeniden dene."
	metinOturumAcilamadi    = "Oturum açılamadı. Yeniden dene."
	metinOturumBitirilemedi = "Oturum bitirilemedi. Yeniden dene."
	metinAdDegistirilemedi  = "Oturumun adı değiştirilemedi. Yeniden dene."
)

const (
	metinAjanYok          = "Bu ajan artık açık değil. Listeyi yenile."
	metinOrcaYok          = "Orca kapalı. O Mac’te Orca’yı aç, sonra yeniden dene."
	metinAjanGosterilmedi = "Orca bu ajana geçemedi. Yeniden dene."
	metinPencereYok       = "Bu pencere artık açık değil. Listeyi yenile."
	metinPencereAcilmadi  = "Pencere öne getirilemedi. Yeniden dene."
	metinMacYanitVermedi  = "O Mac yanıt vermedi. Açık ve uyanık olduğundan emin ol."
)

func ajanHataMetni(err error) string {
	switch {
	case errors.Is(err, ajan.ErrAjanYok):
		return metinAjanYok
	case errors.Is(err, ajan.ErrOrcaYok):
		return metinOrcaYok
	case errors.Is(err, pencere.ErrPencereYok):
		return metinPencereYok
	case errors.Is(err, pencere.ErrAcilamadi):
		return metinPencereAcilmadi
	case errors.Is(err, errMacYanitVermedi):
		return metinMacYanitVermedi
	default:
		return metinAjanGosterilmedi
	}
}

func oturumHataMetni(err error, istek ileti.Istek) string {
	switch {
	case errors.Is(err, terminal.ErrTmuxYok):
		return metinTmuxYok
	case errors.Is(err, terminal.ErrAdGecersiz):
		return metinOturumAdiGecersiz
	case errors.Is(err, terminal.ErrOturumVar):
		return metinOturumVar
	case errors.Is(err, terminal.ErrOturumYok):
		return metinOturumYok
	case errors.Is(err, terminal.ErrBizimDegil) && istek == ileti.IstekOturumAdlandir:
		return metinAdiDegistirilemez
	case errors.Is(err, terminal.ErrBizimDegil):
		return metinOturumBizimDegil
	case istek == ileti.IstekOturumAc:
		return metinOturumAcilamadi
	case istek == ileti.IstekOturumBitir:
		return metinOturumBitirilemedi
	case istek == ileti.IstekOturumAdlandir:
		return metinAdDegistirilemedi
	default:
		return metinOturumlarOkunamadi
	}
}

func tailscaleHalMetni(hal tailnet.Hal) string {
	switch hal {
	case tailnet.HalCLIYok:
		return "Tailscale bu Mac’te kurulu değil. Tailscale’i kurup oturum aç."
	case tailnet.HalKapali:
		return "Tailscale kapalı. Menü çubuğundan Tailscale’i aç."
	case tailnet.HalGirisYok:
		return "Tailscale’de oturum açık değil. Tailscale’i açıp oturum aç."
	default:
		return "Tailscale henüz hazır değil. Birkaç saniye bekle; düzelmezse Tailscale’i kapatıp aç."
	}
}

func (s *Servis) erisimHataMetni(ctx context.Context, err error) string {
	switch {
	case errors.Is(err, tailnet.ErrCLIYok):
		return tailscaleHalMetni(tailnet.HalCLIYok)
	case errors.Is(err, tailnet.ErrEtiketli):
		return metinEtiketli
	case errors.Is(err, tailnet.ErrKapiDolu):
		return fmt.Sprintf("%d numaralı kapıyı başka bir Tailscale ayarı kullanıyor. O ayara dokunulmadı; onu kapat, sonra Yeniden Dene’ye tıkla.", s.kapi)
	}

	// Kapalı, oturum açılmamış ve HTTPS'i kapalı Tailscale'in hatası aynı ya da belirsizdir; ayrımı durumu söyler.
	d, durumHatasi := s.tailnet.Durum(ctx)
	calismiyor := errors.Is(err, tailnet.ErrCalismiyor)
	switch {
	case durumHatasi == nil && calismiyor:
		return tailscaleHalMetni(d.Hal)
	case calismiyor:
		return tailscaleHalMetni(tailnet.HalBilinmiyor)
	case durumHatasi == nil && d.Hal == tailnet.HalCalisiyor && !d.HTTPSAcik:
		return metinHTTPSKapali
	case errors.Is(err, tailnet.ErrZamanAsimi):
		return metinZamanAsimi
	default:
		return metinErisimAcilmadi
	}
}
