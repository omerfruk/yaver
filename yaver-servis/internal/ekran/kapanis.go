package ekran

import (
	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
)

// Yalnızca ekran köprüsünün kullandığı kapanışlar; ortak olanlar ve kuralları kopru paketindedir.
var (
	yalnizcaIkili       = kopru.Kapanis{Kod: websocket.StatusUnsupportedData, Neden: "yalnizca-ikili"} // 1003: RFB metin çerçevesi taşımaz
	ekranPaylasmaKapali = kopru.Kapanis{Kod: 4503, Neden: "ekran-paylasma-kapali"}

	// Giriş kapanışları. İlk üçünde telefon giriş sayfasını gösterir.
	girisGerekli         = kopru.Kapanis{Kod: 4460, Neden: "giris-gerekli"}          // kayıtlı giriş yok ya da uygulamadan alınamadı
	girisRet             = kopru.Kapanis{Kod: 4461, Neden: "giris-reddedildi"}       // Mac yazılan adı ya da parolayı kabul etmedi
	kayitliGirisGecersiz = kopru.Kapanis{Kod: 4462, Neden: "kayitli-giris-gecersiz"} // kayıtlı parola kabul edilmedi ve silindi
	girisDesteklenmiyor  = kopru.Kapanis{Kod: 4463, Neden: "giris-desteklenmiyor"}   // Mac ad ve parolayla girişi sunmuyor
	girisGecersiz        = kopru.Kapanis{Kod: 4400, Neden: "giris-gecersiz"}         // ilk ileti giriş iletisi değil ya da selamlaşma bozuk
)
