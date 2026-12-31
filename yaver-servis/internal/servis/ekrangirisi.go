package servis

import (
	"context"
	"strconv"
	"sync"

	"github.com/omerfruk/yaver/yaver-servis/internal/gizli"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
)

// Uzak ekranın kayıtlı giriş bilgisi Mac'in Anahtar Zinciri'ndedir ve oraya yalnızca uygulama
// erişir. Servis bilginin var olup olmadığını bilir; kendisini ancak bir telefon ekrana
// bağlanırken uygulamadan ister, köprüye verir ve tutmaz. Diske, ayara ve kayda yazmaz.

type ekranGirisleri struct {
	kilit sync.Mutex
	// kayitli, uygulamanın son bildirdiğidir. Uygulama yokken (geliştirme kipi) hep yanlıştır.
	kayitli  bool
	sira     uint64
	bekleyen map[string]chan ekranGirisi
}

type ekranGirisi struct {
	kullanici string
	parola    []byte
}

// EkranGirisiKayitli, telefona giriş sayfasını gösterip göstermeyeceğini söyletir.
func (s *Servis) EkranGirisiKayitli() bool {
	s.girisler.kilit.Lock()
	defer s.girisler.kilit.Unlock()
	return s.girisler.kayitli
}

// EkranGirisiBildirildi, uygulamanın "kayıt var" ya da "yok" demesidir.
func (s *Servis) EkranGirisiBildirildi(kayitli bool) {
	s.girisler.kilit.Lock()
	defer s.girisler.kilit.Unlock()
	s.girisler.kayitli = kayitli
}

// KayitliEkranGirisi, bilgiyi uygulamadan ister ve yanıtını ctx bitene dek bekler. Dönen
// parola çağıranındır.
func (s *Servis) KayitliEkranGirisi(ctx context.Context) (kullanici string, parola []byte, tamam bool) {
	g := &s.girisler
	g.kilit.Lock()
	if !g.kayitli {
		g.kilit.Unlock()
		return "", nil, false
	}
	g.sira++
	istek := strconv.FormatUint(g.sira, 10)
	yanit := make(chan ekranGirisi, 1)
	if g.bekleyen == nil {
		g.bekleyen = map[string]chan ekranGirisi{}
	}
	g.bekleyen[istek] = yanit
	g.kilit.Unlock()

	s.giden.ekle(ileti.EkranGirisiIste{Istek: istek})
	select {
	case y := <-yanit:
		return y.kullanici, y.parola, y.parola != nil
	case <-ctx.Done():
	}
	g.kilit.Lock()
	delete(g.bekleyen, istek)
	g.kilit.Unlock()
	// Yanıt, süre dolarken gelmiş olabilir; kimse almayacağı için silinir.
	select {
	case y := <-yanit:
		gizli.Sil(y.parola)
	default:
	}
	return "", nil, false
}

// EkranGirisiYanitlandi, uygulamanın yanıtını bekleyen bağlantıya verir. Bekleyeni kalmamış
// yanıt silinir.
func (s *Servis) EkranGirisiYanitlandi(istek, kullanici string, parola []byte) {
	g := &s.girisler
	g.kilit.Lock()
	yanit, bekliyor := g.bekleyen[istek]
	delete(g.bekleyen, istek)
	if parola == nil {
		// Uygulama kaydı bulamadı; sıradaki telefon boşuna beklemesin.
		g.kayitli = false
	}
	g.kilit.Unlock()
	if !bekliyor {
		gizli.Sil(parola)
		return
	}
	yanit <- ekranGirisi{kullanici: kullanici, parola: parola}
}

// EkranGirisiSakla, Mac'in kabul ettiği bilgiyi uygulamaya yollar. "Kayıtlı" sayılması
// uygulamanın bildirmesini bekler: Anahtar Zinciri'ne yazılamamış olabilir.
func (s *Servis) EkranGirisiSakla(kullanici string, parola []byte) {
	s.giden.ekle(ileti.EkranGirisiSakla{Kullanici: kullanici, Parola: append([]byte(nil), parola...)})
}

// EkranGirisiSil, kaydı o anda kullanılmaz kılar ve uygulamaya sildirir. Uygulamanın yanıtı
// beklenmez: yanlış çıkan parola, silinmesi gecikse de bir daha denenmemelidir.
func (s *Servis) EkranGirisiSil(neden ileti.GirisSilmeNedeni) {
	s.girisler.kilit.Lock()
	s.girisler.kayitli = false
	s.girisler.kilit.Unlock()
	s.giden.ekle(ileti.EkranGirisiSil{Neden: neden})
}

// EkranGirisiUnut, telefondan gelen "Parolayı Unut" isteğidir.
func (s *Servis) EkranGirisiUnut(cihazID string) {
	s.EkranGirisiSil(ileti.GirisUnutuldu)
	s.kayit.Yaz(kayit.OlayKayitliGirisUnutuldu, s.cihazAlanlari(cihazID)...)
}

// KayitliGirisOldu, kayıtlı bilgiyle yapılan denemeyi kayda geçirir. Ad ve parola yazılmaz.
func (s *Servis) KayitliGirisOldu(cihazID string, basarili bool, neden string) {
	if basarili {
		s.kayit.Yaz(kayit.OlayKayitliGirisBasarili, s.cihazAlanlari(cihazID)...)
		return
	}
	s.kayit.Yaz(kayit.OlayKayitliGirisBasarisiz, append(s.cihazAlanlari(cihazID), kayit.A("neden", neden))...)
}
