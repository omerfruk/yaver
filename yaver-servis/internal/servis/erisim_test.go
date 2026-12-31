package servis

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayar"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

// iptaldeBekle, onay ya da sertifika bekleyen açılış gibi yalnızca iptalle biter.
func iptaldeBekle(d *acmaDenemesi) error {
	<-d.ctx.Done()
	return d.ctx.Err()
}

func TestAcilisSirasiErisimKapali(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		baslat(t, tn)
		if !slices.Equal(tn.cagriListesi(), []string{"artik", "kapat"}) {
			t.Fatalf("artık temizlenmeli, serve açılmamalıydı: %v", tn.cagriListesi())
		}
	})
}

func TestErisimAcKapat(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		dosya := filepath.Join(d.klasor, ayarDosyaAdi)

		d.erisimiAc()
		if !d.srv.ErisimAcik() || tn.denemeListesi()[0].port != testPort {
			t.Fatalf("serve gerçek dinleyicinin portuna açılmalıydı: %+v", tn.denemeListesi()[0])
		}
		if a, err := ayar.Oku(dosya); err != nil || !a.Erisim {
			t.Fatalf("açık seçimi saklanmalıydı: %+v %v", a, err)
		}

		// Aynı istek yanıtlanır ama oturumu yeniden kurmaz.
		d.srv.ErisimIste(true)
		d.bekle(satirAcik)
		if n := tn.denemeSayisi(); n != 1 {
			t.Fatalf("tek açılış bekleniyordu, alınan %d", n)
		}

		d.srv.ErisimIste(false)
		d.bekle(satirKapali)
		if d.srv.ErisimAcik() || tn.serveAcik() {
			t.Fatal("erişim ve serve kapanmalıydı")
		}
		if a, err := ayar.Oku(dosya); err != nil || a.Erisim {
			t.Fatalf("kapalı seçimi saklanmalıydı: %+v %v", a, err)
		}
		d.srv.ErisimIste(false)
		d.bekle(satirKapali)

		metin := d.kayitMetni()
		for _, olay := range []string{"olay=erisim-acildi kapi=7443", "olay=erisim-kapandi neden=istek"} {
			if strings.Count(metin, olay) != 1 {
				t.Errorf("kayıtta %q tam bir kez olmalıydı:\n%s", olay, metin)
			}
		}
	})
}

// Kapatma isteği verildiği anda, serve süreci daha kapanmadan geçişler biter; "kapali" ise
// ancak süreç gerçekten kapanınca söylenir.
func TestKapatmaHemenReddederKapaliyiSonraSoyler(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)
		kesildi := false
		d.baglantiAc(cihazID, gecis.TurEkran, func() { kesildi = true })
		d.al()

		surecKapandi := make(chan struct{})
		tn.ayarla(func() { tn.kapatOncesi = func() { <-surecKapandi } })
		d.srv.ErisimIste(false)
		synctest.Wait()
		if d.srv.ErisimAcik() || !kesildi {
			t.Fatalf("istekler hemen reddedilmeli, bağlantı hemen kesilmeliydi (kesildi=%v)", kesildi)
		}
		for _, satir := range d.al() {
			if strings.Contains(satir, `"tip":"durum"`) {
				t.Fatalf("serve kapanmadan durum yollanmamalıydı: %s", satir)
			}
		}
		close(surecKapandi)
		d.bekle(satirKapali)
	})
}

func TestHizliAcKapaAc(t *testing.T) {
	t.Run("son istek acik", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			tn.ac = iptaldeBekle
			d := baslat(t, tn)

			d.srv.ErisimIste(true)
			synctest.Wait()
			d.srv.ErisimIste(false)
			tn.ayarla(func() { tn.ac = nil })
			d.srv.ErisimIste(true)
			d.bekleGecisle(satirHazirlaniyor, satirHazirlaniyor, satirAcik)
			if !d.srv.ErisimAcik() || !tn.serveAcik() || tn.denemeSayisi() != 2 {
				t.Fatalf("ikinci açılış geçerli olmalıydı: %v", tn.cagriListesi())
			}
		})
	})

	t.Run("acikken kapa ac yeni oturum kurar", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			d.srv.ErisimIste(false)
			d.srv.ErisimIste(true)
			d.bekleGecisle(satirHazirlaniyor, satirAcik)
			if tn.denemeSayisi() != 2 {
				t.Fatalf("eski oturum taşınmamalıydı: %v", tn.cagriListesi())
			}
		})
	})

	t.Run("son istek kapali", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			tn.ac = iptaldeBekle
			d := baslat(t, tn)
			d.srv.ErisimIste(true)
			synctest.Wait()
			for _, acik := range []bool{false, true, false} {
				d.srv.ErisimIste(acik)
			}
			d.bekleGecisle(satirHazirlaniyor, satirHazirlaniyor, satirKapali)
			if d.srv.ErisimAcik() || tn.serveAcik() {
				t.Fatal("erişim kapalı kalmalıydı")
			}
		})
	})
}

func TestGecGelenOlayDurumuBozmaz(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.ac = iptaldeBekle
		d := baslat(t, tn)
		d.srv.ErisimIste(true)
		synctest.Wait()
		eski := tn.denemeListesi()[0].bildir
		d.srv.ErisimIste(false)
		d.bekle(satirHazirlaniyor, satirKapali)

		eski(tailnet.ServeOlayi{Tur: tailnet.ServeAcik, Adres: testAdres})
		eski(tailnet.ServeOlayi{Tur: tailnet.ServeOnayGerekli, Adres: testOnay})
		d.bekle()
		if d.srv.ErisimAcik() {
			t.Fatal("eski oturumun olayı kapalı erişimi açmamalıydı")
		}

		// Yeni oturum açıkken de eskisinin olayı etkisizdir.
		tn.ayarla(func() { tn.ac = nil })
		d.erisimiAc()
		eski(tailnet.ServeOlayi{Tur: tailnet.ServeOnayGerekli, Adres: testOnay})
		d.bekle()
	})
}

func TestOnayBeklenirSonraKendiligindenAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.ac = func(d *acmaDenemesi) error {
			d.bildir(tailnet.ServeOlayi{Tur: tailnet.ServeOnayGerekli, Adres: testOnay})
			return tailnet.ErrOnayGerekli
		}
		d := baslat(t, tn)
		d.srv.ErisimIste(true)
		onay := `{"tip":"durum","erisim":true,"erisimDurumu":"onayGerekli","adres":"","bagliSayisi":0,"serveOnayAdresi":"` + testOnay + `"}`
		d.bekle(satirHazirlaniyor, onay)

		// Onay ne kadar gecikirse geciksin aralık büyümez ve ekrandaki adres titremez.
		time.Sleep(10*time.Minute + time.Second)
		d.bekle()
		if n := tn.denemeSayisi(); n != 121 {
			t.Fatalf("10 dakikada 5 sn arayla 120 yeniden deneme bekleniyordu, alınan %d", n-1)
		}
		if d.srv.ErisimAcik() {
			t.Fatal("onay beklenirken istek geçmemeliydi")
		}

		tn.ayarla(func() { tn.ac = nil })
		time.Sleep(onayDenemeAraligi)
		d.bekle(satirAcik)

		tn.ayarla(func() {
			tn.ac = func(d *acmaDenemesi) error {
				d.bildir(tailnet.ServeOlayi{Tur: tailnet.ServeOnayGerekli, Adres: testOnay})
				return tailnet.ErrOnayGerekli
			}
		})
		d.srv.ErisimIste(false)
		d.srv.ErisimIste(true)
		d.bekleGecisle(satirHazirlaniyor, onay)
		d.srv.ErisimIste(false)
		d.bekle(satirKapali)
		n := tn.denemeSayisi()
		time.Sleep(time.Minute)
		if tn.denemeSayisi() != n {
			t.Fatal("erişim kapandıktan sonra yeniden denenmemeliydi")
		}
	})
}

func TestBeklenmedikServeOlumu(t *testing.T) {
	olum := errors.New("serve öldü")

	t.Run("yeniden acilir ve arada istek gecmez", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			tn.oldur(olum)
			d.bekle(satirHazirlaniyor)
			if d.srv.ErisimAcik() {
				t.Fatal("serve ölünce istek geçmemeliydi")
			}
			time.Sleep(ilkYenidenAcmaBeklemesi)
			d.bekle(satirAcik)
			if metin := d.kayitMetni(); !strings.Contains(metin, "olay=erisim-kapandi neden=beklenmedik") {
				t.Fatalf("beklenmedik kapanış kayda geçmeliydi:\n%s", metin)
			}
		})
	})

	t.Run("art arda olunce artan araliklarla sinirli denenir", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			for range azamiYenidenAcma {
				tn.oldur(olum)
				time.Sleep(ilkYenidenAcmaBeklemesi << azamiYenidenAcma)
			}
			var araliklar []time.Duration
			denemeler := tn.denemeListesi()
			for i := 1; i < len(denemeler); i++ {
				araliklar = append(araliklar, denemeler[i].ani.Sub(denemeler[i-1].ani))
			}
			if len(araliklar) != azamiYenidenAcma {
				t.Fatalf("%d yeniden açma bekleniyordu: %v", azamiYenidenAcma, araliklar)
			}
			d.al()

			tn.oldur(olum)
			d.bekle(satirHazirlaniyor, satirHata, satirHataMesaji(metinArtArdaKapandi, ""))
			time.Sleep(time.Hour)
			d.bekle()
			if n := tn.denemeSayisi(); n != azamiYenidenAcma+1 {
				t.Fatalf("sınırdan sonra denenmemeliydi: %d", n)
			}

			// Kullanıcı yeniden isterse baştan başlar.
			d.srv.ErisimIste(true)
			d.bekle(satirHazirlaniyor, satirAcik)
		})
	})

	t.Run("bekleme ikiye katlanir", func(t *testing.T) {
		var alinan []time.Duration
		for i := 1; i <= azamiYenidenAcma; i++ {
			alinan = append(alinan, yenidenAcmaBeklemesi(i))
		}
		beklenen := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
		if !slices.Equal(alinan, beklenen) {
			t.Fatalf("beklenen %v, alınan %v", beklenen, alinan)
		}
	})

	t.Run("yeniden acilis tutmazsa da sinirli denenir", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			tn.ayarla(func() { tn.ac = func(*acmaDenemesi) error { return tailnet.ErrErkenCikti } })
			tn.oldur(olum)
			time.Sleep(time.Hour)
			d.bekle(satirHazirlaniyor, satirHata, satirHataMesaji(metinErisimAcilmadi, ""))
			if n := tn.denemeSayisi(); n != azamiYenidenAcma+1 {
				t.Fatalf("%d yeniden açma bekleniyordu, alınan %d", azamiYenidenAcma, n-1)
			}
		})
	})

	t.Run("saglam oturumdan sonra sayac sifirlanir", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			for range 3 * azamiYenidenAcma {
				time.Sleep(saglamOturumSuresi)
				tn.oldur(olum)
				time.Sleep(ilkYenidenAcmaBeklemesi)
				d.bekle(satirHazirlaniyor, satirAcik)
			}
		})
	})
}

func TestErisimHatalari(t *testing.T) {
	httpsKapali := calisanTailscale()
	httpsKapali.HTTPSAcik = false
	ornekler := []struct {
		ad      string
		hata    error
		durum   tailnet.Durum
		beklene string
	}{
		{"kurulu degil", tailnet.ErrCLIYok, tailnet.Durum{Hal: tailnet.HalCLIYok}, "kurulu değil"},
		{"kapali", tailnet.ErrCalismiyor, tailnet.Durum{Hal: tailnet.HalKapali}, "Tailscale kapalı"},
		{"giris yok", tailnet.ErrCalismiyor, tailnet.Durum{Hal: tailnet.HalGirisYok}, "oturum aç"},
		{"basliyor", tailnet.ErrCalismiyor, tailnet.Durum{}, "henüz hazır değil"},
		{"https kapali", fmt.Errorf("%w (kod 1)", tailnet.ErrErkenCikti), httpsKapali, "HTTPS kapalı"},
		{"etiketli", tailnet.ErrEtiketli, calisanTailscale(), "oturumu kapatıp kendi hesabınla yeniden aç"},
		{"kapi dolu", fmt.Errorf("%w: 7443", tailnet.ErrKapiDolu), calisanTailscale(), "7443 numaralı kapıyı başka"},
		{"zaman asimi", fmt.Errorf("açılmadı: %w", tailnet.ErrZamanAsimi), calisanTailscale(), "zamanında yanıt vermedi"},
		{"bilinmeyen", errors.New("beklenmedik"), calisanTailscale(), "açılamadı"},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tn := yeniTailnet()
				tn.durum = o.durum
				tn.ac = func(*acmaDenemesi) error { return o.hata }
				d := baslat(t, tn)
				d.srv.ErisimIste(true)
				alinan := d.al()
				// Uygulama hatadan çıkarken eski nedeni siler; neden durumdan sonra gelmeli.
				if len(alinan) != 3 || alinan[0] != satirHazirlaniyor || alinan[1] != satirHata || !strings.Contains(alinan[2], o.beklene) {
					t.Fatalf("hazırlanıyor, hata ve %q içeren neden bekleniyordu: %v", o.beklene, alinan)
				}
				if d.srv.ErisimAcik() {
					t.Fatal("hatada istek geçmemeliydi")
				}
				d.srv.ErisimIste(false)
				d.bekle(satirKapali)
			})
		})
	}
}

// Mac açılırken Yaver, Tailscale'den önce başlayabilir: kullanıcı bir şey yapmadan düzelmeli.
func TestTailscaleGelinceErisimKendiligindenAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.durum = tailnet.Durum{Hal: tailnet.HalKapali}
		tn.ac = func(*acmaDenemesi) error { return tailnet.ErrCalismiyor }
		d := baslat(t, tn)
		d.srv.ErisimIste(true)
		d.bekle(satirHazirlaniyor, satirHata, satirHataMesaji(tailscaleHalMetni(tailnet.HalKapali), ileti.IstekErisim))

		time.Sleep(5 * time.Minute)
		d.bekle()
		tn.ayarla(func() { tn.durum = tailnet.Durum{Hal: tailnet.HalGirisYok} })
		time.Sleep(tailscaleBeklemeAraligi)
		d.bekle(satirHataMesaji(tailscaleHalMetni(tailnet.HalGirisYok), ""))
		tn.ayarla(func() { tn.durumHatasi = errors.New("okunamadı") })
		time.Sleep(tailscaleBeklemeAraligi)
		d.bekle()
		if n := tn.denemeSayisi(); n != 1 {
			t.Fatalf("Tailscale yokken serve denenmemeliydi: %d", n)
		}

		// Yeni açılan Tailscale ilk denemeyi geri çevirebilir.
		tn.ayarla(func() {
			tn.durum, tn.durumHatasi = calisanTailscale(), nil
			tn.ac = func(d *acmaDenemesi) error {
				if d == tn.denemeListesi()[1] {
					return tailnet.ErrErkenCikti
				}
				return nil
			}
		})
		time.Sleep(tailscaleBeklemeAraligi)
		d.bekle(satirHazirlaniyor)
		time.Sleep(yenidenAcmaBeklemesi(2))
		d.bekle(satirAcik)
	})
}

func TestServeKapatilamazsaSoylenir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		d.erisimiAc()
		tn.ayarla(func() { tn.kapatHatasi = errors.New("öldürülemedi") })
		d.srv.ErisimIste(false)
		d.bekle(satirKapali, satirHataMesaji(metinServeKapatilamadi, ileti.IstekErisim))
	})
}

func TestYenidenAcilistaErisimKendiligindenAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		klasor := t.TempDir()
		ilk := kur(t, yeniTailnet(), klasor, nil)
		ilk.srv.Baslat(testPort)
		ilk.al()
		ilk.erisimiAc()
		ilk.kapat() // kapanış kullanıcının seçimi değildir, saklanan ayarı değiştirmez

		temizlendi := make(chan struct{})
		tn := yeniTailnet()
		tn.artikOncesi = func() { <-temizlendi }
		d := kur(t, tn, klasor, nil)
		d.srv.Baslat(testPort)
		d.bekle(satirHazirlaniyor, satirKimseYok)
		if tn.denemeSayisi() != 0 {
			t.Fatal("önceki çalışmanın serve süreci temizlenmeden açılmamalıydı")
		}
		close(temizlendi)
		d.bekle(satirAcik)

		// Artık temizliğinin başarısız olması erişimi engellemez; kapı doluysa bunu açılış söyler.
		d.kapat()
		tn = yeniTailnet()
		tn.artikHatasi = tailnet.ErrBaskaServis
		d = kur(t, tn, klasor, nil)
		d.srv.Baslat(testPort)
		d.bekle(satirHazirlaniyor, satirKimseYok, satirAcik)
	})
}

func TestAyarYazilamazsaErisimYineDegisir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		if err := os.Mkdir(filepath.Join(d.klasor, ayarDosyaAdi), 0o700); err != nil {
			t.Fatal(err)
		}
		d.srv.ErisimIste(true)
		d.bekle(satirHataMesaji(metinAyarYazilamadi, ileti.IstekErisim), satirHazirlaniyor, satirAcik)
	})
}

func TestKapanis(t *testing.T) {
	t.Run("serve kapanir ve baglanti biter", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			cihazID := d.tani(telefonAdresi)
			kesildi := false
			d.baglantiAc(cihazID, gecis.TurTerminal, func() { kesildi = true })
			d.al()
			basla := time.Now()
			d.kapat()
			if tn.serveAcik() || !kesildi || d.srv.ErisimAcik() {
				t.Fatalf("kapanış her şeyi bitirmeliydi: serve=%v kesildi=%v", tn.serveAcik(), kesildi)
			}
			if sure := time.Since(basla); sure != 0 {
				t.Fatalf("engelsiz kapanış beklememeli: %v", sure)
			}
			// Kapanıştan sonraki istek hiçbir şeyi yeniden açmaz.
			d.srv.ErisimIste(true)
			d.srv.CihazlariIste()
			synctest.Wait()
			if tn.serveAcik() {
				t.Fatal("kapanıştan sonra erişim açılmamalıydı")
			}
		})
	})

	// Köprü, kesildikten sonra telefona nedenini söyler. Süreç ondan önce çıkarsa telefon onu
	// öğrenemez, bağlantının bittiği de kayda düşmez.
	t.Run("kesilen baglantinin bitmesi beklenir", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := baslat(t, yeniTailnet())
			d.erisimiAc()
			cihazID := d.tani(telefonAdresi)
			kesildi := make(chan struct{})
			birak, err := d.srv.BaglantiAc(cihazID, 0, gecis.TurEkran, func(gecis.KesmeNedeni) { close(kesildi) })
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				<-kesildi
				time.Sleep(700 * time.Millisecond)
				birak()
			}()
			basla := time.Now()
			d.kapat()
			if sure := time.Since(basla); sure != 700*time.Millisecond {
				t.Fatalf("kapanış bağlantının bitmesini beklemeliydi: %v", sure)
			}
			if metin := d.kayitMetni(); strings.Count(metin, "olay=baglanti-bitti") != 1 {
				t.Fatalf("bağlantının bittiği kayda geçmeliydi:\n%s", metin)
			}
		})
	})

	t.Run("bitmeyen baglanti kapanisi sure sinirindan cok tutmaz", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			d := baslat(t, yeniTailnet())
			d.erisimiAc()
			birak, err := d.srv.BaglantiAc(d.tani(telefonAdresi), 0, gecis.TurEkran, func(gecis.KesmeNedeni) {})
			if err != nil {
				t.Fatal(err)
			}
			ctx, iptal := context.WithTimeout(context.Background(), 2*time.Second)
			defer iptal()
			basla := time.Now()
			d.kapali = true
			d.srv.Kapat(ctx)
			if sure := time.Since(basla); sure != 2*time.Second {
				t.Fatalf("kapanış süresinde dönmeliydi: %v", sure)
			}
			birak()
		})
	})

	t.Run("acilis surerken de serve kalmaz", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			tn.ac = iptaldeBekle
			d := baslat(t, tn)
			d.srv.ErisimIste(true)
			synctest.Wait()
			d.kapat()
			if tn.serveAcik() || !strings.HasSuffix(strings.Join(tn.cagriListesi(), " "), "kapat") {
				t.Fatalf("son iş serve'ün kapatılması olmalıydı: %v", tn.cagriListesi())
			}
		})
	})

	t.Run("olmeyen serve kapanisi sinirda birakir", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			tn := yeniTailnet()
			d := baslat(t, tn)
			d.erisimiAc()
			birak := make(chan struct{})
			tn.ayarla(func() { tn.kapatOncesi = func() { <-birak } })
			basla := time.Now()
			ctx, iptal := context.WithTimeout(t.Context(), 2500*time.Millisecond)
			defer iptal()
			d.kapali = true
			d.srv.Kapat(ctx)
			if sure := time.Since(basla); sure != 2500*time.Millisecond {
				t.Fatalf("kapanış verilen sürede bitmeliydi: %v", sure)
			}
			close(birak)
		})
	})
}

// Uygulama okumayı bırakırsa boru dolar; istek denetimi ve kapanış bundan etkilenmemeli.
func TestOkunmayanBoruServisiDurdurmaz(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		oku, yaz := io.Pipe()
		d := kur(t, yeniTailnet(), t.TempDir(), yaz)
		d.srv.Baslat(testPort)
		d.srv.ErisimIste(true)
		synctest.Wait()
		if !d.srv.ErisimAcik() {
			t.Fatal("ileti yazılamasa da erişim açılmalıydı")
		}
		ctx, iptal := context.WithTimeout(t.Context(), time.Second)
		defer iptal()
		d.kapali = true
		d.srv.Kapat(ctx)
		_ = oku.Close()
	})
}

func TestDurumYalnizcaDegisinceYollanir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)
		durum := func(bagli int) string {
			return strings.Replace(satirAcik, `"bagliSayisi":0`, fmt.Sprintf(`"bagliSayisi":%d`, bagli), 1)
		}
		liste := func(baglantilar ...string) string {
			return `{"tip":"bagliCihazlar","cihazlar":[{"id":"nTel","ad":"ornek-telefon","isletimSistemi":"iOS","baglantilar":[` + strings.Join(baglantilar, ",") + `]}]}`
		}

		time.Sleep(90*time.Second + 400*time.Millisecond)
		birak1, err := d.srv.BaglantiAc(cihazID, 0, gecis.TurEkran, func(gecis.KesmeNedeni) {})
		if err != nil {
			t.Fatal(err)
		}
		ekran, terminal := `{"tur":"ekran","baslangic":"2000-01-01T00:01:30Z"}`, `{"tur":"terminal","baslangic":"2000-01-01T00:01:31Z"}`
		d.bekle(liste(ekran), durum(1))
		time.Sleep(time.Second)
		birak2, err := d.srv.BaglantiAc(cihazID, 0, gecis.TurTerminal, func(gecis.KesmeNedeni) {})
		if err != nil {
			t.Fatal(err)
		}
		d.bekle(liste(ekran, terminal), durum(2))
		birak1()
		d.bekle(liste(terminal), durum(1))
		birak2()
		d.bekle(satirKimseYok, durum(0))
		birak2()
		d.bekle()

		metin := d.kayitMetni()
		if strings.Count(metin, "olay=baglanti-basladi") != 2 || strings.Count(metin, "olay=baglanti-bitti") != 2 {
			t.Fatalf("her bağlantının başı ve sonu kayda bir kez geçmeliydi:\n%s", metin)
		}
	})
}
