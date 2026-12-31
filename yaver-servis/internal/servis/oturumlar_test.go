package servis

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// oturumSatiri, balonun saati ilerlemeden açılmış, kimsenin bağlı olmadığı oturumdur.
func oturumSatiri(ad string, bizim bool, telefonda int) string {
	return fmt.Sprintf(`{"ad":%q,"olusturma":"2000-01-01T00:00:00Z","bagli":0,"bizim":%v,"pencere":1,"telefonda":%d}`, ad, bizim, telefonda)
}

func satirOturumlar(oturumlar ...string) string {
	return `{"tip":"oturumlar","tmux":true,"tmuxYolu":"` + testTmux + `","oturumlar":[` + strings.Join(oturumlar, ",") + `]}`
}

const satirTmuxYok = `{"tip":"oturumlar","tmux":false,"oturumlar":[]}`

func satirOturumAcildi(ad string) string { return `{"tip":"oturumAcildi","ad":"` + ad + `"}` }

func TestOturumlariIste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		_ = d.terminal.ekle("proje", true)
		_ = d.terminal.ekle("elle", false)
		d.srv.OturumlariIste()
		d.bekle(satirOturumlar(oturumSatiri("proje", true, 0), oturumSatiri("elle", false, 0)))

		// Telefonun bağlanıp ayrılması kendiliğinden bir şey yollatmaz, yalnızca sayıyı değiştirir.
		yok := func(string) { t.Error("adı değişmeyen oturum için bir şey söylenmemeliydi") }
		bir, iki := d.srv.OturumaBaglandi("ilk-elle", yok), d.srv.OturumaBaglandi("ilk-elle", yok)
		d.bekle()
		d.srv.OturumlariIste()
		d.bekle(satirOturumlar(oturumSatiri("proje", true, 0), oturumSatiri("elle", false, 2)))
		bir()
		d.srv.OturumlariIste()
		d.bekle(satirOturumlar(oturumSatiri("proje", true, 0), oturumSatiri("elle", false, 1)))
		iki()
		d.srv.OturumlariIste()
		d.bekle(satirOturumlar(oturumSatiri("proje", true, 0), oturumSatiri("elle", false, 0)))
		if len(d.srv.telefondakiler) != 0 {
			t.Fatalf("ayrılanların kaydı kalmamalıydı: %v", d.srv.telefondakiler)
		}

		d.terminal.hata = errors.New("tmux yanıt vermedi")
		d.srv.OturumlariIste()
		d.bekle(satirHataMesaji(metinOturumlarOkunamadi, ileti.IstekOturumlariIste))
		if metin := d.kayitMetni(); !strings.Contains(metin, "nerede=oturum-listele") {
			t.Fatalf("beklenmeyen hata kayda geçmeliydi:\n%s", metin)
		}

		// tmux'un olmaması hata değildir.
		d.terminal.yol = ""
		d.srv.OturumlariIste()
		d.bekle(satirTmuxYok)
	})
}

func TestOturumAcIste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		// Önce liste gelir: uygulama açılan oturumu listesinde arar.
		d.srv.OturumAcIste("proje")
		d.bekle(satirOturumlar(oturumSatiri("proje", true, 0)), satirOturumAcildi("proje"))
		d.srv.OturumAcIste("proje")
		d.bekle(satirHataMesaji(metinOturumVar, ileti.IstekOturumAc))
		d.srv.OturumAcIste("-x")
		d.bekle(satirHataMesaji(metinOturumAdiGecersiz, ileti.IstekOturumAc))

		d.terminal.hata = errors.New("tmux yanıt vermedi")
		d.srv.OturumAcIste("baska")
		d.bekle(satirHataMesaji(metinOturumAcilamadi, ileti.IstekOturumAc))
		d.terminal.hata, d.terminal.yol = nil, ""
		for _, ad := range []string{"baska", ""} {
			d.srv.OturumAcIste(ad)
			d.bekle(satirHataMesaji(metinTmuxYok, ileti.IstekOturumAc))
		}

		metin := d.kayitMetni()
		if strings.Count(metin, "olay=oturum-acildi oturum=proje\n") != 1 || strings.Count(metin, "olay=oturum-acildi") != 1 {
			t.Fatalf("yalnızca açılan oturum kayda geçmeliydi:\n%s", metin)
		}
		if strings.Count(metin, "olay=hata") != 1 {
			t.Fatalf("kullanıcının gördüğü olağan nedenler kayda geçmemeliydi:\n%s", metin)
		}
	})
}

func TestAdsizOturumSiradakiBosAdiAlir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		ac := func(beklenen string) {
			t.Helper()
			ad, err := d.srv.OturumAc(context.Background(), "", "")
			if err != nil || ad != beklenen {
				t.Fatalf("%s açılmalıydı: %q %v", beklenen, ad, err)
			}
		}
		ac("oturum-1")
		_ = d.terminal.ekle("oturum-3", false) // kullanıcı elle açmış
		ac("oturum-2")
		ac("oturum-4")
		if err := d.srv.OturumBitir(context.Background(), "", "oturum-1"); err != nil {
			t.Fatal(err)
		}
		ac("oturum-1")

		// Listeye bakıldıktan sonra aynı adı başkası alırsa sıradakine geçilir.
		araya := 5
		d.terminal.once = func() {
			if araya <= 6 {
				_ = d.terminal.ekle(fmt.Sprintf("oturum-%d", araya), false)
				araya++
			}
		}
		ac("oturum-7")

		// Sürekli yarışan biri isteği sonsuza dek döndürmez.
		d.terminal.once = func() {
			liste, _ := d.terminal.Listele(context.Background())
			_ = d.terminal.ekle(siradakiOturumAdi(liste), false)
		}
		if _, err := d.srv.OturumAc(context.Background(), "", ""); !errors.Is(err, terminal.ErrOturumVar) {
			t.Fatalf("denemeler sınırlı olmalıydı: %v", err)
		}
	})
}

func TestOturumBitirIste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		_ = d.terminal.ekle("proje", true)
		_ = d.terminal.ekle("elle", false)
		d.srv.OturumBitirIste("elle")
		d.bekle(satirHataMesaji(metinOturumBizimDegil, ileti.IstekOturumBitir))
		d.srv.OturumBitirIste("proje")
		d.bekle(satirOturumlar(oturumSatiri("elle", false, 0)))
		d.srv.OturumBitirIste("proje")
		d.bekle(satirHataMesaji(metinOturumYok, ileti.IstekOturumBitir))
		d.srv.OturumBitirIste("a;b")
		d.bekle(satirHataMesaji(metinOturumAdiGecersiz, ileti.IstekOturumBitir))
		d.terminal.hata = errors.New("tmux yanıt vermedi")
		d.srv.OturumBitirIste("elle")
		d.bekle(satirHataMesaji(metinOturumBitirilemedi, ileti.IstekOturumBitir))
		if metin := d.kayitMetni(); strings.Count(metin, "olay=oturum-bitirildi oturum=proje\n") != 1 || strings.Count(metin, "olay=oturum-bitirildi") != 1 {
			t.Fatalf("yalnızca biten oturum kayda geçmeliydi:\n%s", metin)
		}
	})
}

func TestOturumAdlandirIste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		_ = d.terminal.ekle("proje", true)
		_ = d.terminal.ekle("elle", false)
		var projede, ellede []string
		defer d.srv.OturumaBaglandi("ilk-proje", func(ad string) { projede = append(projede, ad) })()
		defer d.srv.OturumaBaglandi("ilk-elle", func(ad string) { ellede = append(ellede, ad) })()

		// Oturumu gösteren telefon yeni adı öğrenir ve oturumda sayılmayı sürdürür.
		d.srv.OturumAdlandirIste("proje", "derleme")
		d.bekle(satirOturumlar(oturumSatiri("derleme", true, 1), oturumSatiri("elle", false, 1)))
		if fmt.Sprint(projede, ellede) != "[derleme] []" {
			t.Fatalf("yeni ad yalnızca o oturumun telefonuna söylenmeliydi: %v %v", projede, ellede)
		}
		// Aynı ad değişiklik değildir: ne telefona söylenir ne kayda geçer.
		d.srv.OturumAdlandirIste("derleme", "derleme")
		d.bekle(satirOturumlar(oturumSatiri("derleme", true, 1), oturumSatiri("elle", false, 1)))

		for _, o := range []struct{ ad, yeni, metin string }{
			{"derleme", "elle", metinOturumVar},
			{"proje", "yeni", metinOturumYok},
			{"elle", "yeni", metinAdiDegistirilemez},
			{"derleme", "a;b", metinOturumAdiGecersiz},
		} {
			d.srv.OturumAdlandirIste(o.ad, o.yeni)
			d.bekle(satirHataMesaji(o.metin, ileti.IstekOturumAdlandir))
		}
		d.terminal.hata = errors.New("tmux yanıt vermedi")
		d.srv.OturumAdlandirIste("derleme", "yeni")
		d.bekle(satirHataMesaji(metinAdDegistirilemedi, ileti.IstekOturumAdlandir))
		if len(projede) != 1 || len(ellede) != 0 {
			t.Fatalf("değişmeyen ad söylenmemeliydi: %v %v", projede, ellede)
		}
		metin := d.kayitMetni()
		if strings.Count(metin, "olay=oturum-adlandirildi oturum=proje yeni=derleme\n") != 1 || strings.Count(metin, "olay=oturum-adlandirildi") != 1 {
			t.Fatalf("yalnızca değişen ad kayda geçmeliydi:\n%s", metin)
		}
	})
}

// Telefonun istediği iş kayda kimin istediğiyle geçer.
func TestOturumuTelefonAcincaKaydi(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)
		if _, err := d.srv.OturumAc(context.Background(), cihazID, "proje"); err != nil {
			t.Fatal(err)
		}
		if err := d.srv.OturumAdlandir(context.Background(), cihazID, "proje", "derleme"); err != nil {
			t.Fatal(err)
		}
		if err := d.srv.OturumBitir(context.Background(), cihazID, "derleme"); err != nil {
			t.Fatal(err)
		}
		d.bekle() // uygulama yalnızca kendi isteğinin yanıtını alır
		metin := d.kayitMetni()
		for _, olay := range []string{"oturum-acildi oturum=proje", "oturum-adlandirildi oturum=proje yeni=derleme", "oturum-bitirildi oturum=derleme"} {
			if satir := "olay=" + olay + " cihaz=ornek-telefon cihazId=" + cihazID; !strings.Contains(metin, satir) {
				t.Errorf("kayıtta %q yok:\n%s", satir, metin)
			}
		}
	})
}

// tmux yavaşken de istekler geliş sırasıyla yanıtlanır ve okuma döngüsü beklemez.
func TestOturumIstekleriSirayla(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.terminal.sure = 300 * time.Millisecond
		basla := time.Now()
		i := d.srv.Isleyiciler()
		if err := errors.Join(i.OturumAc("bir"), i.OturumAc(""), i.OturumBitir("bir"), i.OturumlariIste()); err != nil {
			t.Fatal(err)
		}
		if sure := time.Since(basla); sure != 0 {
			t.Fatalf("okuma döngüsü tmux'u beklememeliydi: %v", sure)
		}
		time.Sleep(5 * time.Second)
		alinan := d.al()
		var ozet []string
		for _, satir := range alinan {
			switch {
			case strings.HasPrefix(satir, `{"tip":"oturumAcildi"`):
				ozet = append(ozet, "açıldı")
			case strings.Contains(satir, `"bir"`) && strings.Contains(satir, `"oturum-1"`):
				ozet = append(ozet, "ikisi")
			case strings.Contains(satir, `"bir"`):
				ozet = append(ozet, "bir")
			case strings.Contains(satir, `"oturum-1"`):
				ozet = append(ozet, "oturum-1")
			}
		}
		if beklenen := "bir açıldı ikisi açıldı oturum-1 oturum-1"; strings.Join(ozet, " ") != beklenen {
			t.Fatalf("beklenen sıra %q, alınan %q:\n%s", beklenen, ozet, strings.Join(alinan, "\n"))
		}
	})
}

func TestTakilanTmuxKapanisiBekletmez(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.terminal.sure = time.Hour
		d.srv.OturumlariIste()
		d.srv.OturumAcIste("proje")
		synctest.Wait()
		basla := time.Now()
		d.kapat()
		if sure := time.Since(basla); sure != 0 {
			t.Fatalf("kapanış tmux'u beklememeliydi: %v", sure)
		}
		d.bekle() // yarıda kesilen iş hata sayılmaz
	})
}

func TestBaglantilariKes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		bir, iki := d.tani(telefonAdresi), d.tani(tabletAdresi)
		kesilen := map[string]*atomic.Int32{"bir": {}, "iki": {}}
		ac := func(ad, cihazID string, tur gecis.Tur) {
			t.Helper()
			birak, err := d.srv.BaglantiAc(cihazID, d.kusak(), tur, func(neden gecis.KesmeNedeni) {
				if neden != gecis.KesmeKullanici {
					t.Errorf("köprü kullanıcının kestiğini bilmeliydi: %v", neden)
				}
				kesilen[ad].Add(1)
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(birak)
		}
		durum := func(bagli int) string {
			return strings.Replace(satirAcik, `"bagliSayisi":0`, fmt.Sprintf(`"bagliSayisi":%d`, bagli), 1)
		}
		ac("bir", bir, gecis.TurTerminal)
		ac("iki", iki, gecis.TurEkran)
		bilet, err := d.srv.BiletVer(bir, gecis.TurTerminal)
		if err != nil {
			t.Fatal(err)
		}
		d.al()

		d.srv.BaglantilariKes(bir)
		alinan := d.al()
		if len(alinan) != 2 || alinan[1] != durum(1) || strings.Contains(alinan[0], bir) || !strings.HasPrefix(alinan[0], `{"tip":"bagliCihazlar","cihazlar":[{"id":"nTablet"`) {
			t.Fatalf("güncel liste ve durum bekleniyordu: %v", alinan)
		}
		if kesilen["bir"].Load() != 1 || kesilen["iki"].Load() != 0 {
			t.Fatalf("yalnızca o telefon kesilmeliydi: %d %d", kesilen["bir"].Load(), kesilen["iki"].Load())
		}
		if _, _, gecer := d.srv.BiletDenetcisi().BiletKullan(bilet, "terminal", ""); gecer {
			t.Fatal("bekleyen bilet kesilen telefonu geri getirmemeliydi")
		}
		if !d.srv.ErisimAcik() {
			t.Fatal("erişim açık kalmalıydı")
		}
		d.al()

		// Kimliksiz istek hepsini keser.
		ac("bir", bir, gecis.TurTerminal)
		ac("bir", bir, gecis.TurEkran)
		d.al()
		d.srv.BaglantilariKes("")
		d.bekle(satirKimseYok, satirAcik)
		if kesilen["bir"].Load() != 3 || kesilen["iki"].Load() != 1 {
			t.Fatalf("hepsi birer kez kesilmeliydi: %d %d", kesilen["bir"].Load(), kesilen["iki"].Load())
		}

		// Kesilecek bir şey kalmamışsa da uygulama yanıtını alır.
		for _, id := range []string{iki, "yok", ""} {
			d.srv.BaglantilariKes(id)
			d.bekle(satirKimseYok, satirAcik)
		}

		metin := d.kayitMetni()
		if !strings.Contains(metin, "olay=baglantilar-kesildi kesilen=1 cihaz=ornek-telefon cihazId="+bir+"\n") ||
			!strings.Contains(metin, "olay=baglantilar-kesildi kesilen=3\n") || strings.Count(metin, "olay=baglantilar-kesildi") != 2 {
			t.Fatalf("kesmeler kayda geçmeliydi:\n%s", metin)
		}
	})
}

// Bilet harcandıktan sonra, köprü daha deftere işlenmeden "Bağlantıları Kes" gelirse kesme o
// köprüyü göremez; köprü kendini eklerken reddedilmelidir. Kesmeden sonra alınan bilet geçer.
func TestBiletIleBaglantiArasindaKesilenKopruAcilmaz(t *testing.T) {
	kesmeler := map[string]func(d *duzenek, id string){
		"o telefon": func(d *duzenek, id string) { d.srv.BaglantilariKes(id) },
		"herkes":    func(d *duzenek, _ string) { d.srv.BaglantilariKes("") },
	}
	for ad, kes := range kesmeler {
		t.Run(ad, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d := baslat(t, yeniTailnet())
				d.erisimiAc()
				cihaz, oteki := d.tani(telefonAdresi), d.tani(tabletAdresi)
				harca := func(id string) uint64 {
					t.Helper()
					bilet, err := d.srv.BiletVer(id, gecis.TurTerminal)
					if err != nil {
						t.Fatal(err)
					}
					alinan, kusak, gecer := d.srv.BiletDenetcisi().BiletKullan(bilet, "terminal", "")
					if !gecer || alinan != id {
						t.Fatalf("bilet geçmeliydi: %q %v", alinan, gecer)
					}
					return kusak
				}
				onceki, otekininki := harca(cihaz), harca(oteki)

				kes(d, cihaz)

				if _, err := d.srv.BaglantiAc(cihaz, onceki, gecis.TurTerminal, func(gecis.KesmeNedeni) {}); !errors.Is(err, gecis.ErrKesildi) {
					t.Fatalf("kesmeden önce harcanan biletin köprüsü açılmamalıydı: %v", err)
				}
				if n := d.srv.defter.BagliSayisi(); n != 0 {
					t.Fatalf("bağlantı defterde kalmamalıydı: %d", n)
				}
				otekiBirak, err := d.srv.BaglantiAc(oteki, otekininki, gecis.TurTerminal, func(gecis.KesmeNedeni) {})
				if err == nil {
					defer otekiBirak()
				}
				if herkes := ad == "herkes"; herkes != errors.Is(err, gecis.ErrKesildi) || (!herkes && err != nil) {
					t.Fatalf("öbür telefonun köprüsü yalnızca herkes kesilince reddedilmeliydi: %v", err)
				}
				birak, err := d.srv.BaglantiAc(cihaz, harca(cihaz), gecis.TurTerminal, func(gecis.KesmeNedeni) {})
				if err != nil {
					t.Fatalf("kesmeden sonra alınan biletle bağlanılabilmeliydi: %v", err)
				}
				birak()
				d.al()
			})
		})
	}
}
