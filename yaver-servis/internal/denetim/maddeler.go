package denetim

import "github.com/omerfruk/yaver/yaver-servis/internal/tailnet"

const (
	adresTailscaleIndir = "https://tailscale.com/download"
	adresTailscaleDNS   = "https://console.tailscale.com/admin/dns"
	// adresPaylasma, Sistem Ayarları > Genel > Paylaşma'yı açar. Kimlik, sistemdeki
	// Sharing.appex uzantısının paket kimliğidir.
	adresPaylasma = "x-apple.systempreferences:com.apple.Sharing-Settings.extension"
)

const (
	metinTailscaleOkunamadi = "Tailscale’in durumu okunamadı. Düzelmezse Tailscale’i kapatıp aç."
	metinOnceKur            = "Önce Tailscale’i kur."
)

func tailscaleMaddesi(y yanit[tailnet.Durum]) Madde {
	m := Madde{ID: "tailscale", Zorunlu: true}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Tailscale denetlenemedi"
		m.Aciklama = metinTailscaleOkunamadi
	case y.deger.Hal == tailnet.HalCLIYok:
		m.Durum = DurumEksik
		m.Baslik = "Tailscale kurulu değil"
		m.Aciklama = "Telefonun bu Mac’e Tailscale ağından ulaşır. İndirip kur, sonra oturum aç."
		m.Eylem = &Eylem{Tur: EylemAdres, Baslik: "Tailscale’i İndir", Adres: adresTailscaleIndir}
	default:
		m.Durum = DurumTamam
		m.Baslik = "Tailscale kurulu"
		m.Aciklama = "Telefonun bu Mac’e Tailscale ağından ulaşır."
	}
	return m
}

func girisMaddesi(y yanit[tailnet.Durum]) Madde {
	m := Madde{ID: "tailscale-giris", Zorunlu: true}
	tailscaleAc := &Eylem{Tur: EylemTailscaleAc, Baslik: "Tailscale’i Aç"}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Tailscale oturumu denetlenemedi"
		m.Aciklama = metinTailscaleOkunamadi
	case y.deger.Hal == tailnet.HalCLIYok:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Tailscale oturumu denetlenemedi"
		m.Aciklama = metinOnceKur
	case y.deger.Hal == tailnet.HalKapali:
		m.Durum = DurumEksik
		m.Baslik = "Tailscale kapalı"
		m.Aciklama = "Kapalıyken telefonun bu Mac’e ulaşamaz. Tailscale’i açıp bağlan."
		m.Eylem = tailscaleAc
	case y.deger.Hal == tailnet.HalGirisYok:
		m.Durum = DurumEksik
		m.Baslik = "Tailscale’de oturum açık değil"
		m.Aciklama = "Yaver yalnızca senin Tailscale hesabındaki cihazları kabul eder. Telefonundakiyle aynı hesapla oturum aç."
		m.Eylem = tailscaleAc
	case y.deger.Hal != tailnet.HalCalisiyor:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Tailscale henüz hazır değil"
		m.Aciklama = "Birkaç saniye bekle; düzelmezse Tailscale’i kapatıp aç."
	case y.deger.Etiketli:
		// Yönetim sayfası son etiketi kaldırmaya izin vermez; etiket ancak kişisel hesapla
		// yeniden oturum açınca kalkar. Kullanıcı bu yüzden oraya değil uygulamaya yollanır.
		m.Durum = DurumEksik
		m.Baslik = "Bu Mac Tailscale’de bir etikete bağlı"
		m.Aciklama = "Etiketli Mac’in sahibi belli olmadığı için uzaktan erişim açılamaz. Tailscale’de oturumu kapatıp kendi hesabınla yeniden aç; etiket kalkar."
		m.Eylem = tailscaleAc
	default:
		m.Durum = DurumTamam
		m.Baslik = "Tailscale açık"
		m.Aciklama = "Bu Mac, Tailscale ağına senin hesabınla bağlı."
	}
	return m
}

func httpsMaddesi(y yanit[tailnet.Durum]) Madde {
	m := Madde{ID: "https", Zorunlu: true}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "HTTPS denetlenemedi"
		m.Aciklama = metinTailscaleOkunamadi
	case y.deger.Hal == tailnet.HalCLIYok:
		m.Durum = DurumBilinmiyor
		m.Baslik = "HTTPS denetlenemedi"
		m.Aciklama = metinOnceKur
	case y.deger.Hal != tailnet.HalCalisiyor:
		m.Durum = DurumBilinmiyor
		m.Baslik = "HTTPS denetlenemedi"
		m.Aciklama = "Önce Tailscale’i açıp bağlan."
	case !y.deger.HTTPSAcik:
		m.Durum = DurumEksik
		m.Baslik = "HTTPS kapalı"
		m.Aciklama = "Telefonun bu Mac’e yalnızca HTTPS ile bağlanır. Tailscale’in DNS sayfasında “HTTPS Certificates” altındaki “Enable HTTPS”e tıkla. Sertifika alınınca Mac’inin Tailscale’deki adı herkese açık bir kayda geçer."
		m.Eylem = &Eylem{Tur: EylemAdres, Baslik: "DNS Sayfasını Aç", Adres: adresTailscaleDNS}
	default:
		m.Durum = DurumTamam
		m.Baslik = "HTTPS açık"
		m.Aciklama = "Telefonun bu Mac’e yalnızca HTTPS ile bağlanır."
	}
	return m
}

func ekranMaddesi(y yanit[bool]) Madde {
	m := Madde{ID: "ekran-paylasma"}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Ekran Paylaşma denetlenemedi"
		m.Aciklama = "Açık olup olmadığına Sistem Ayarları > Genel > Paylaşma’dan bak."
	case !y.deger:
		m.Durum = DurumIstegeBagli
		m.Baslik = "Ekran Paylaşma kapalı"
		m.Aciklama = "Mac’inin ekranını telefonundan görmek için gerekir. Sistem Ayarları > Genel > Paylaşma’dan aç."
		m.Eylem = paylasmaEylemi()
	default:
		m.Durum = DurumTamam
		m.Baslik = "Ekran Paylaşma açık"
		m.Aciklama = "Mac’inin ekranını telefonundan görebilirsin."
	}
	return m
}

func oturumMaddesi(y yanit[bool]) Madde {
	m := Madde{ID: "uzaktan-oturum"}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "Uzaktan Oturum Açma denetlenemedi"
		m.Aciklama = "Açık olup olmadığına Sistem Ayarları > Genel > Paylaşma’dan bak."
	case !y.deger:
		m.Durum = DurumIstegeBagli
		m.Baslik = "Uzaktan Oturum Açma kapalı"
		m.Aciklama = "Yalnızca başka bir Mac’ten bu Mac’in terminalini açmak için gerekir, telefondaki terminal için gerekmez. Sistem Ayarları > Genel > Paylaşma’dan aç."
		m.Eylem = paylasmaEylemi()
	default:
		m.Durum = DurumTamam
		m.Baslik = "Uzaktan Oturum Açma açık"
		m.Aciklama = "Bu Mac’in terminalini başka bir Mac’ten açabilirsin."
	}
	return m
}

func tmuxMaddesi(y yanit[bool]) Madde {
	m := Madde{ID: "tmux"}
	switch {
	case y.hata != nil:
		m.Durum = DurumBilinmiyor
		m.Baslik = "tmux denetlenemedi"
		m.Aciklama = "Terminal yine açılır. tmux yoksa kaldığın yerden devam edemezsin."
	case !y.deger:
		m.Durum = DurumIstegeBagli
		m.Baslik = "tmux yok"
		m.Aciklama = "Terminal yine açılır ama kaldığın yerden devam edemezsin. Kurmak için Terminal’de “brew install tmux” yaz."
	default:
		m.Durum = DurumTamam
		m.Baslik = "tmux kurulu"
		m.Aciklama = "Terminalde kaldığın yerden devam edebilirsin."
	}
	return m
}

// paylasmaEylemi'nin düğmesi "Ekran Paylaşma'yı Aç" demez: ayarı açan Yaver değil kullanıcıdır,
// düğme yalnızca ayarın yerini gösterir.
func paylasmaEylemi() *Eylem {
	return &Eylem{Tur: EylemAdres, Baslik: "Ayarı Aç", Adres: adresPaylasma}
}
