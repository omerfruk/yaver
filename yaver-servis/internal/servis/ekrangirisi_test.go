package servis

import (
	"bytes"
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
)

const (
	testMacKullanicisi = "mac-kullanicisi"
	testParola         = "çok-Gizli:Parola 7"
)

func parolaIzleri() []string {
	p := []byte(testParola)
	return []string{testParola, "Gizli", base64.StdEncoding.EncodeToString(p), base64.RawURLEncoding.EncodeToString(p)}
}

type girisYaniti struct {
	kullanici string
	parola    []byte
	tamam     bool
}

func (d *duzenek) girisIste(sure time.Duration) chan girisYaniti {
	sonuc := make(chan girisYaniti, 1)
	go func() {
		ctx, iptal := context.WithTimeout(context.Background(), sure)
		defer iptal()
		kullanici, parola, tamam := d.srv.KayitliEkranGirisi(ctx)
		sonuc <- girisYaniti{kullanici, parola, tamam}
	}()
	return sonuc
}

func TestKayitliGirisUygulamadanIstenir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())

		// Uygulama bildirmeden kayıt yok sayılır ve uygulamaya hiçbir şey sorulmaz.
		if d.srv.EkranGirisiKayitli() {
			t.Fatal("açılışta kayıt var sayılmamalıydı")
		}
		if y := <-d.girisIste(time.Second); y.tamam {
			t.Fatal("kayıt yokken bilgi dönmemeliydi")
		}
		d.bekle()

		d.srv.EkranGirisiBildirildi(true)
		sonuc := d.girisIste(time.Second)
		d.bekle(`{"tip":"ekranGirisiIste","istek":"1"}`)
		parola := []byte(testParola)
		d.srv.EkranGirisiYanitlandi("1", testMacKullanicisi, parola)
		y := <-sonuc
		if !y.tamam || y.kullanici != testMacKullanicisi || string(y.parola) != testParola {
			t.Fatalf("uygulamanın verdiği bilgi dönmeliydi: %+v", y)
		}
		// İstek numarası yinelenmez; eski yanıt yeni isteği doyurmaz.
		sonuc = d.girisIste(time.Second)
		d.bekle(`{"tip":"ekranGirisiIste","istek":"2"}`)
		eski := []byte(testParola)
		d.srv.EkranGirisiYanitlandi("1", testMacKullanicisi, eski)
		if !bytes.Equal(eski, make([]byte, len(eski))) {
			t.Fatal("bekleyeni olmayan yanıtın parolası silinmeliydi")
		}
		d.srv.EkranGirisiYanitlandi("2", testMacKullanicisi, []byte(testParola))
		if y := <-sonuc; !y.tamam {
			t.Fatal("kendi yanıtını alan istek dönmeliydi")
		}
	})
}

func TestUygulamaYanitVermezseBeklenmez(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.srv.EkranGirisiBildirildi(true)
		sonuc := d.girisIste(3 * time.Second)
		d.bekle(`{"tip":"ekranGirisiIste","istek":"1"}`)
		time.Sleep(3*time.Second - time.Millisecond)
		select {
		case <-sonuc:
			t.Fatal("süre dolmadan vazgeçilmemeliydi")
		default:
		}
		time.Sleep(time.Millisecond)
		if y := <-sonuc; y.tamam || y.parola != nil {
			t.Fatalf("yanıt gelmeyince bilgi dönmemeliydi: %+v", y)
		}
		// Kayıt yerinde sayılır: uygulama birazdan yanıt verebilir. Geç gelen yanıt silinir.
		gec := []byte(testParola)
		d.srv.EkranGirisiYanitlandi("1", testMacKullanicisi, gec)
		if !d.srv.EkranGirisiKayitli() || !bytes.Equal(gec, make([]byte, len(gec))) {
			t.Fatal("geç gelen yanıt silinmeli, kayıt yerinde kalmalıydı")
		}
	})
}

func TestUygulamaKayitYokDerse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.srv.EkranGirisiBildirildi(true)
		sonuc := d.girisIste(time.Minute)
		d.bekle(`{"tip":"ekranGirisiIste","istek":"1"}`)
		d.srv.EkranGirisiYanitlandi("1", "", nil)
		if y := <-sonuc; y.tamam {
			t.Fatal("kayıt yok denince bilgi dönmemeliydi")
		}
		if d.srv.EkranGirisiKayitli() {
			t.Fatal("uygulama bulamadıysa kayıt yok sayılmalıydı")
		}
	})
}

func TestGirisSaklanirVeSilinir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		parola := []byte(testParola)
		d.srv.EkranGirisiSakla(testMacKullanicisi, parola)
		d.bekle(`{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"` + base64.StdEncoding.EncodeToString(parola) + `"}`)
		// Anahtar Zinciri'ne yazılamamış olabilir; "kayıtlı" demek uygulamanın işidir.
		if d.srv.EkranGirisiKayitli() {
			t.Fatal("uygulama bildirmeden kayıtlı sayılmamalıydı")
		}
		if string(parola) != testParola {
			t.Fatal("çağıranın dilimine dokunulmamalıydı; onu çağıran siler")
		}
		d.srv.EkranGirisiBildirildi(true)

		d.srv.EkranGirisiSil(ileti.GirisGecersiz)
		d.bekle(`{"tip":"ekranGirisiSil","neden":"gecersiz"}`)
		// Uygulamanın silmesi beklenmeden kullanılmaz olur.
		if d.srv.EkranGirisiKayitli() {
			t.Fatal("silinmesi istenen kayıt o anda kullanılmaz olmalıydı")
		}
		if y := <-d.girisIste(time.Second); y.tamam {
			t.Fatal("silinen kayıt istenmemeliydi")
		}
		d.bekle()
	})
}

// Telefondaki "Parolayı Unut": kayıt o anda kullanılmaz olur ve uygulamaya sildirilir.
func TestTelefondanUnutulunca(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.srv.EkranGirisiBildirildi(true)
		d.srv.EkranGirisiUnut("")
		d.bekle(`{"tip":"ekranGirisiSil","neden":"unutuldu"}`)
		if d.srv.EkranGirisiKayitli() {
			t.Fatal("unutulan kayıt kullanılmaz olmalıydı")
		}
		if y := <-d.girisIste(time.Second); y.tamam {
			t.Fatal("unutulan kayıt uygulamadan istenmemeliydi")
		}
		d.bekle()
	})
}

func TestGirisKaydindaAdVeParolaYok(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)

		d.srv.EkranGirisiBildirildi(true)
		sonuc := d.girisIste(time.Second)
		d.bekle(`{"tip":"ekranGirisiIste","istek":"1"}`)
		d.srv.EkranGirisiYanitlandi("1", testMacKullanicisi, []byte(testParola))
		<-sonuc
		d.srv.KayitliGirisOldu(cihazID, true, "")
		d.srv.KayitliGirisOldu(cihazID, false, "reddedildi")
		d.srv.EkranGirisiSakla(testMacKullanicisi, []byte(testParola))
		d.srv.EkranGirisiSil(ileti.GirisGecersiz)
		d.srv.EkranGirisiUnut(cihazID)
		synctest.Wait()

		kayit := d.kayitMetni()
		for _, beklenen := range []string{
			"olay=kayitli-giris-basarili cihaz=ornek-telefon cihazId=" + cihazID + "\n",
			"olay=kayitli-giris-basarisiz cihaz=ornek-telefon cihazId=" + cihazID + " neden=reddedildi\n",
			"olay=kayitli-giris-unutuldu cihaz=ornek-telefon cihazId=" + cihazID + "\n",
		} {
			if !strings.Contains(kayit, beklenen) {
				t.Errorf("kayıtta %q olmalıydı:\n%s", beklenen, kayit)
			}
		}
		for _, iz := range append(parolaIzleri(), testMacKullanicisi) {
			if strings.Contains(kayit, iz) {
				t.Errorf("kayıtta %q olmamalıydı:\n%s", iz, kayit)
			}
		}
		// Parola uygulamaya yalnızca saklama iletisinde gider.
		for satir := range strings.Lines(d.cikti.al()) {
			if strings.Contains(satir, base64.StdEncoding.EncodeToString([]byte(testParola))) != strings.HasPrefix(satir, `{"tip":"ekranGirisiSakla"`) {
				t.Errorf("parola yalnızca saklama iletisinde olmalıydı: %s", satir)
			}
			if strings.Contains(satir, testParola) {
				t.Errorf("parola iletide düz metin olmamalıydı: %s", satir)
			}
		}
	})
}
