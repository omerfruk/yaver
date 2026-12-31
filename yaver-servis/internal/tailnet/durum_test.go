package tailnet

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHalStringVeSifirDeger(t *testing.T) {
	var sifir Hal
	if sifir == HalCalisiyor {
		t.Fatalf("Hal sıfır değeri HalCalisiyor olmamalı")
	}
	if sifir != HalBilinmiyor {
		t.Fatalf("Hal sıfır değeri HalBilinmiyor olmalı")
	}

	ornekler := []struct {
		hal      Hal
		beklenen string
	}{
		{HalBilinmiyor, "bilinmiyor"},
		{HalCalisiyor, "çalışıyor"},
		{HalKapali, "kapalı"},
		{HalGirisYok, "giriş yapılmamış"},
		{HalCLIYok, "yüklü değil"},
		{Hal(99), "bilinmiyor"},
	}
	for _, o := range ornekler {
		if alinan := o.hal.String(); alinan != o.beklenen {
			t.Errorf("Hal(%d).String() = %q, beklenen %q", o.hal, alinan, o.beklenen)
		}
	}
}

func TestDurumOrnekJSONlar(t *testing.T) {
	t.Run("calisan tam alan karsilastirmasi", func(t *testing.T) {
		sc := &sahteCalistirici{
			durumIslevi: func(context.Context) ([]byte, error) {
				return []byte(ornekCalisanDurumJSON), nil
			},
		}
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))
		d, err := ist.Durum(context.Background())
		if err != nil {
			t.Fatalf("Durum hata verdi: %v", err)
		}

		if d.Hal != HalCalisiyor {
			t.Fatalf("Hal = %v, beklenen %v", d.Hal, HalCalisiyor)
		}
		if d.SahipGirisAdi != "kullanici@example.com" {
			t.Fatalf("SahipGirisAdi = %q", d.SahipGirisAdi)
		}
		if d.Sonek != "tail1234.ts.net" {
			t.Fatalf("Sonek = %q", d.Sonek)
		}
		if !d.HTTPSAcik {
			t.Fatalf("HTTPSAcik true bekleniyordu")
		}
		if d.Etiketli {
			t.Fatalf("Etiketli false bekleniyordu")
		}

		beklenenBuCihaz := Cihaz{
			ID:             "nOrnekMac1CNTRL",
			Ad:             "ornek-mac",
			DNSAdi:         "ornek-mac.tail1234.ts.net",
			IsletimSistemi: "macOS",
			Acik:           true,
			SonGorulme:     time.Time{},
			BuCihaz:        true,
		}
		if d.BuCihaz != beklenenBuCihaz {
			t.Fatalf("BuCihaz = %+v, beklenen %+v", d.BuCihaz, beklenenBuCihaz)
		}

		beklenenCihazlar := []Cihaz{
			{
				ID:             "nOrnekTel1CNTRL",
				Ad:             "ornek-iphone",
				DNSAdi:         "ornek-iphone.tail1234.ts.net",
				IsletimSistemi: "iOS",
				Acik:           false,
				SonGorulme:     time.Date(2026, 12, 26, 19, 30, 0, 0, time.UTC),
				BuCihaz:        false,
			},
		}
		if len(d.Cihazlar) != 1 || d.Cihazlar[0] != beklenenCihazlar[0] {
			t.Fatalf("Cihazlar = %+v, beklenen %+v", d.Cihazlar, beklenenCihazlar)
		}
	})

	t.Run("tailscale kapali", func(t *testing.T) {
		d, err := durumAyristir([]byte(`{"BackendState":"Stopped","Self":null,"Peer":null,"User":null,"CertDomains":null}`))
		if err != nil {
			t.Fatalf("hata: %v", err)
		}
		if d.Hal != HalKapali {
			t.Fatalf("Hal = %v, beklenen HalKapali", d.Hal)
		}
		if d.Cihazlar == nil || len(d.Cihazlar) != 0 {
			t.Fatalf("boş ama nil olmayan dilim bekleniyordu: %#v", d.Cihazlar)
		}
	})

	t.Run("giris yapilmamis ve self bos", func(t *testing.T) {
		for _, durum := range []string{"NeedsLogin", "NeedsMachineAuth"} {
			d, err := durumAyristir([]byte(`{"BackendState":"` + durum + `"}`))
			if err != nil {
				t.Fatalf("%s hata: %v", durum, err)
			}
			if d.Hal != HalGirisYok {
				t.Fatalf("%s için HalGirisYok beklendi, alınan %v", durum, d.Hal)
			}
			if d.Cihazlar == nil || len(d.Cihazlar) != 0 {
				t.Fatalf("%s için boş dilim beklendi", durum)
			}
		}
	})

	t.Run("bilinmeyen durumlar", func(t *testing.T) {
		for _, durum := range []string{"NoState", "Starting", "BaskaDurum", ""} {
			d, err := durumAyristir([]byte(`{"BackendState":"` + durum + `"}`))
			if err != nil {
				t.Fatalf("%q hata: %v", durum, err)
			}
			if d.Hal != HalBilinmiyor {
				t.Fatalf("%q için HalBilinmiyor beklendi, alınan %v", durum, d.Hal)
			}
		}
	})

	t.Run("etiketli Mac sahip ve cihazlar bos", func(t *testing.T) {
		veri := `{
			"BackendState":"Running",
			"Self":{"ID":"nMac","HostName":"ornek-mac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":9999,"Online":true,"Tags":["tag:sunucu"]},
			"Peer":{"k1":{"ID":"nTel","HostName":"ornek-iphone","DNSName":"ornek-iphone.tail1234.ts.net.","OS":"iOS","UserID":9999,"Online":true}},
			"User":{"9999":{"ID":9999,"LoginName":"tagged-devices"}},
			"CertDomains":["ornek-mac.tail1234.ts.net"]
		}`
		d, err := durumAyristir([]byte(veri))
		if err != nil {
			t.Fatalf("hata: %v", err)
		}
		if !d.Etiketli {
			t.Fatalf("Etiketli true bekleniyordu")
		}
		if d.SahipGirisAdi != "" {
			t.Fatalf("etiketli düğümde SahipGirisAdi boş olmalıydı, alınan %q", d.SahipGirisAdi)
		}
		if d.Cihazlar == nil || len(d.Cihazlar) != 0 {
			t.Fatalf("etiketli düğümde Cihazlar boş dilim olmalıydı: %#v", d.Cihazlar)
		}
	})

	t.Run("HTTPS kapali", func(t *testing.T) {
		d, err := durumAyristir([]byte(`{"BackendState":"Running","CertDomains":[]}`))
		if err != nil {
			t.Fatalf("hata: %v", err)
		}
		if d.HTTPSAcik {
			t.Fatalf("HTTPSAcik false bekleniyordu")
		}
	})

	t.Run("paylasilan cihaz ve etiketli es filtrelenir", func(t *testing.T) {
		veri := `{
			"BackendState":"Running",
			"Self":{"ID":"nMac","HostName":"ornek-mac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":1001,"Online":true},
			"Peer":{
				"k0":{"ID":"nMac","HostName":"ornek-mac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":1001,"Online":true},
				"k1":{"ID":"nTel","HostName":"ornek-iphone","DNSName":"ornek-iphone.tail1234.ts.net.","OS":"iOS","UserID":1001,"Online":true},
				"k2":{"ID":"nBaska","HostName":"ornek-sunucu","DNSName":"ornek-sunucu.tail1234.ts.net.","OS":"linux","UserID":2002,"Online":true},
				"k3":{"ID":"nEtiketliAyniUser","HostName":"ornek-sunucu","DNSName":"ornek-sunucu.tail1234.ts.net.","OS":"linux","UserID":1001,"Online":true,"Tags":["tag:sunucu"]},
				"k4":null
			},
			"User":{
				"1001":{"ID":1001,"LoginName":"Kullanici@Example.com"},
				"2002":{"ID":2002,"LoginName":"baskasi@example.com"}
			}
		}`
		d, err := durumAyristir([]byte(veri))
		if err != nil {
			t.Fatalf("hata: %v", err)
		}
		if len(d.Cihazlar) != 1 || d.Cihazlar[0].ID != "nTel" {
			t.Fatalf("yalnızca kendi etiketsiz cihazı gelmeliydi, alınan: %+v", d.Cihazlar)
		}
	})
}

func TestDurumHatalarVeCLIDegisimi(t *testing.T) {
	t.Run("CLI yok ve saklanmaz", func(t *testing.T) {
		kuruldu := false
		sc := &sahteCalistirici{
			durumIslevi: func(context.Context) ([]byte, error) {
				return []byte(ornekCalisanDurumJSON), nil
			},
		}
		ist := Yeni(CalistiriciIle(sc))
		ist.cliBulIslevi = func() (string, error) {
			if !kuruldu {
				return "", ErrCLIYok
			}
			return testCLIYolu, nil
		}

		d1, err := ist.Durum(context.Background())
		if err != nil || d1.Hal != HalCLIYok {
			t.Fatalf("HalCLIYok beklendi, alınan: %+v, %v", d1, err)
		}
		// CLI kurulduktan hemen sonra aynı istemci bunu yakalamalı (HalCLIYok önbelleklenmez).
		kuruldu = true
		d2, err := ist.Durum(context.Background())
		if err != nil || d2.Hal != HalCalisiyor {
			t.Fatalf("HalCalisiyor beklendi, alınan: %+v, %v", d2, err)
		}
	})

	t.Run("bozuk JSON bos cikti komut hatasi saklanmaz", func(t *testing.T) {
		vakalar := []struct {
			ad    string
			cikti []byte
			hata  error
		}{
			{ad: "bozuk json", cikti: []byte(`{bozuk`)},
			{ad: "bos cikti", cikti: []byte("")},
			{ad: "null cikti", cikti: []byte("null")},
			{ad: "komut hatasi", hata: &KomutHatasi{Kod: 1, Stderr: "beklenmeyen hata"}},
		}

		for _, v := range vakalar {
			t.Run(v.ad, func(t *testing.T) {
				var cagriSayisi atomic.Int32
				sc := &sahteCalistirici{
					durumIslevi: func(context.Context) ([]byte, error) {
						if cagriSayisi.Add(1) == 1 {
							return v.cikti, v.hata
						}
						return []byte(ornekCalisanDurumJSON), nil
					},
				}
				ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))
				d, err := ist.Durum(context.Background())
				if err == nil || d.Hal != HalBilinmiyor {
					t.Fatalf("hata ve HalBilinmiyor beklendi, alınan: %+v, %v", d, err)
				}
				// Hata saklanmamış olmalı; ikinci çağrı başarılı dönmeli.
				d2, err := ist.Durum(context.Background())
				if err != nil || d2.Hal != HalCalisiyor {
					t.Fatalf("ikinci çağrı başarılı olmalıydı, alınan: %+v, %v", d2, err)
				}
				if cagriSayisi.Load() != 2 {
					t.Fatalf("2 komut beklendi, alınan: %d", cagriSayisi.Load())
				}
			})
		}
	})

	t.Run("baglanti hatasi kapali sayilir", func(t *testing.T) {
		for _, stderr := range []string{
			"failed to connect to local tailscaled",
			"CLI failed to start",
		} {
			sc := &sahteCalistirici{
				durumIslevi: func(context.Context) ([]byte, error) {
					return nil, &KomutHatasi{Kod: 1, Stderr: stderr}
				},
			}
			ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))
			d, err := ist.Durum(context.Background())
			if err != nil || d.Hal != HalKapali {
				t.Fatalf("%q için HalKapali beklendi, alınan: %+v, %v", stderr, d, err)
			}
		}
	})

	t.Run("zaman asimi ErrZamanAsimi sarar", func(t *testing.T) {
		sc := &sahteCalistirici{
			durumIslevi: func(ctx context.Context) ([]byte, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))
		ist.sureler.durumKomutu = 25 * time.Millisecond

		d, err := ist.Durum(context.Background())
		if !errors.Is(err, ErrZamanAsimi) {
			t.Fatalf("ErrZamanAsimi beklendi, alınan: %v", err)
		}
		if d.Hal != HalBilinmiyor {
			t.Fatalf("HalBilinmiyor beklendi, alınan: %v", d.Hal)
		}
	})
}

func TestDurumOnbellekVeEszamanlilik(t *testing.T) {
	t.Run("sure icinde tek komut tam surede ve saat geri gidince yenisi", func(t *testing.T) {
		saat := yeniSahteSaat(time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC))
		var cagri atomic.Int32
		sc := &sahteCalistirici{
			durumIslevi: func(context.Context) ([]byte, error) {
				cagri.Add(1)
				return []byte(ornekCalisanDurumJSON), nil
			},
		}
		ist := Yeni(
			CLIYoluIle(testCLIYolu),
			CalistiriciIle(sc),
			SaatIle(saat.simdi),
			OnbellekIle(5*time.Second),
		)

		if _, err := ist.Durum(context.Background()); err != nil {
			t.Fatalf("1. çağrı hatası: %v", err)
		}
		saat.ilerlet(4999 * time.Millisecond)
		if _, err := ist.Durum(context.Background()); err != nil {
			t.Fatalf("2. çağrı hatası: %v", err)
		}
		if cagri.Load() != 1 {
			t.Fatalf("süre içinde 1 komut beklendi, alınan %d", cagri.Load())
		}

		// Tam 5. saniyede yenilenmeli.
		saat.ilerlet(1 * time.Millisecond)
		if _, err := ist.Durum(context.Background()); err != nil {
			t.Fatalf("3. çağrı hatası: %v", err)
		}
		if cagri.Load() != 2 {
			t.Fatalf("tam sürede 2. komut beklendi, alınan %d", cagri.Load())
		}

		// Saat geri alındığında yenilenmeli.
		saat.ilerlet(-1 * time.Second)
		if _, err := ist.Durum(context.Background()); err != nil {
			t.Fatalf("4. çağrı hatası: %v", err)
		}
		if cagri.Load() != 3 {
			t.Fatalf("saat geri gidince 3. komut beklendi, alınan %d", cagri.Load())
		}
	})

	t.Run("50 eszamanli cagrida tek komut ve kopya korumasi", func(t *testing.T) {
		basladi := make(chan struct{}, 1)
		serbest := make(chan struct{})
		var cagri atomic.Int32

		sc := &sahteCalistirici{
			durumIslevi: func(context.Context) ([]byte, error) {
				cagri.Add(1)
				select {
				case basladi <- struct{}{}:
				default:
				}
				<-serbest
				return []byte(ornekCalisanDurumJSON), nil
			},
		}
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))

		const adet = 50
		var wg sync.WaitGroup
		hatalar := make(chan error, adet)
		for range adet {
			wg.Add(1)
			go func() {
				defer wg.Done()
				d, err := ist.Durum(context.Background())
				if err != nil {
					hatalar <- err
					return
				}
				// Dönen kopyayı bozmak önbelleği etkilememeli.
				if len(d.Cihazlar) > 0 {
					d.Cihazlar[0].Ad = "bozulmus"
				}
			}()
		}

		<-basladi
		close(serbest)
		wg.Wait()
		close(hatalar)
		for err := range hatalar {
			t.Fatalf("eşzamanlı çağrı hatası: %v", err)
		}
		if cagri.Load() != 1 {
			t.Fatalf("50 eşzamanlı çağrıda 1 komut beklendi, alınan %d", cagri.Load())
		}

		d, err := ist.Durum(context.Background())
		if err != nil {
			t.Fatalf("önbellek okuma hatası: %v", err)
		}
		if len(d.Cihazlar) != 1 || d.Cihazlar[0].Ad != "ornek-iphone" {
			t.Fatalf("dönen kopya değişikliği önbelleği bozdu: %+v", d.Cihazlar)
		}
	})

	t.Run("ilk cagiranin ctx iptali otekileri dusurmez", func(t *testing.T) {
		basladi := make(chan struct{})
		serbest := make(chan struct{})

		sc := &sahteCalistirici{
			durumIslevi: func(ctx context.Context) ([]byte, error) {
				close(basladi)
				select {
				case <-serbest:
					return []byte(ornekCalisanDurumJSON), nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		}
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc))

		ctx1, iptal1 := context.WithCancel(context.Background())
		hata1 := make(chan error, 1)
		go func() {
			_, err := ist.Durum(ctx1)
			hata1 <- err
		}()
		<-basladi

		sonuc2 := make(chan Durum, 1)
		hata2 := make(chan error, 1)
		go func() {
			d, err := ist.Durum(context.Background())
			if err != nil {
				hata2 <- err
				return
			}
			sonuc2 <- d
		}()

		// İkinci çağıranın da aynı uçuşa bağlanmasını bekliyoruz.
		for {
			ist.durumKilit.Lock()
			ucustaVar := ist.ucusta != nil
			ist.durumKilit.Unlock()
			if ucustaVar {
				break
			}
			time.Sleep(time.Millisecond)
		}

		iptal1()
		if err := <-hata1; !errors.Is(err, context.Canceled) {
			t.Fatalf("ilk çağıran context.Canceled almalıydı, alınan: %v", err)
		}

		close(serbest)
		select {
		case err := <-hata2:
			t.Fatalf("ikinci çağıran başarısız oldu: %v", err)
		case d := <-sonuc2:
			if d.Hal != HalCalisiyor {
				t.Fatalf("ikinci çağıran HalCalisiyor almalıydı, alınan: %v", d.Hal)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("ikinci çağıran zamanında dönmedi")
		}
	})
}

func TestSiralamaAdGeriDususuCihazJSONVeAdres(t *testing.T) {
	veri := `{
		"BackendState":"Running",
		"Self":{"ID":"nMac","HostName":"Örnek Mac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":1001,"Online":true},
		"Peer":{
			"p1":{"ID":"id-b","HostName":"ornek-sunucu","DNSName":"","OS":"linux","UserID":1001,"Online":false},
			"p2":{"ID":"id-a","HostName":"ornek-iphone","DNSName":"Ornek-Iphone.tail1234.ts.net.","OS":"iOS","UserID":1001,"Online":true,"LastSeen":"2026-12-26T19:30:00.987Z"},
			"p3":{"ID":"id-c","HostName":"ornek-iphone","DNSName":"ornek-iphone.tail1234.ts.net.","OS":"iOS","UserID":1001,"Online":true},
			"p4":{"ID":"id-d","HostName":"ornek-sunucu","DNSName":"ornek-sunucu.tail1234.ts.net.","OS":"linux","UserID":1001,"Online":true}
		},
		"User":{"1001":{"ID":1001,"LoginName":"KULLANICI@EXAMPLE.COM"}}
	}`

	d, err := durumAyristir([]byte(veri))
	if err != nil {
		t.Fatalf("durumAyristir hatası: %v", err)
	}
	if d.SahipGirisAdi != "kullanici@example.com" {
		t.Fatalf("küçük harf giriş adı beklendi, alınan %q", d.SahipGirisAdi)
	}
	if d.BuCihaz.DNSAdi != "ornek-mac.tail1234.ts.net" {
		t.Fatalf("sondaki nokta atılmalıydı: %q", d.BuCihaz.DNSAdi)
	}

	beklenenIDler := []string{"id-a", "id-c", "id-d", "id-b"}
	if len(d.Cihazlar) != len(beklenenIDler) {
		t.Fatalf("beklenen %d cihaz, alınan %d", len(beklenenIDler), len(d.Cihazlar))
	}
	for idx, id := range beklenenIDler {
		if d.Cihazlar[idx].ID != id {
			t.Fatalf("sıra %d: beklenen ID %q, alınan %q (%+v)", idx, id, d.Cihazlar[idx].ID, d.Cihazlar)
		}
	}
	// DNSName boşsa HostName'e geri düşer.
	if d.Cihazlar[3].Ad != "ornek-sunucu" || d.Cihazlar[3].DNSAdi != "" {
		t.Fatalf("ad geri düşüşü başarısız: %+v", d.Cihazlar[3])
	}

	// Cihaz JSON altın metinleri: sonGorulme dolu (kesirli saniyesiz) ve sıfır (omitzero).
	doluJSON, err := json.Marshal(d.Cihazlar[0])
	if err != nil {
		t.Fatalf("Marshal hatası: %v", err)
	}
	beklenenDolu := `{"id":"id-a","ad":"Ornek-Iphone","dnsAdi":"Ornek-Iphone.tail1234.ts.net","isletimSistemi":"iOS","acik":true,"sonGorulme":"2026-12-26T19:30:00Z","buCihaz":false}`
	if string(doluJSON) != beklenenDolu {
		t.Fatalf("sonGorulme dolu JSON:\nbeklenen: %s\nalinan:   %s", beklenenDolu, string(doluJSON))
	}

	sifirJSON, err := json.Marshal(d.BuCihaz)
	if err != nil {
		t.Fatalf("Marshal hatası: %v", err)
	}
	beklenenSifir := `{"id":"nMac","ad":"ornek-mac","dnsAdi":"ornek-mac.tail1234.ts.net","isletimSistemi":"macOS","acik":true,"buCihaz":true}`
	if string(sifirJSON) != beklenenSifir {
		t.Fatalf("sonGorulme sıfır JSON:\nbeklenen: %s\nalinan:   %s", beklenenSifir, string(sifirJSON))
	}

	// Adres() dış komut çalıştırmadan son okunan DNSAdi'ni kullanır.
	var komutSayisi atomic.Int32
	sc := &sahteCalistirici{
		durumIslevi: func(context.Context) ([]byte, error) {
			komutSayisi.Add(1)
			return []byte(ornekCalisanDurumJSON), nil
		},
	}
	ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(sc), KapiIle(8443))
	if adres := ist.Adres(); adres != "" {
		t.Fatalf("ilk okuma öncesi boş adres beklendi, alınan %q", adres)
	}
	if komutSayisi.Load() != 0 {
		t.Fatalf("Adres() komut çalıştırmamalı")
	}

	if _, err := ist.Durum(context.Background()); err != nil {
		t.Fatalf("Durum hatası: %v", err)
	}
	if adres := ist.Adres(); adres != "https://ornek-mac.tail1234.ts.net:8443" {
		t.Fatalf("beklenen adres, alınan %q", adres)
	}
	if komutSayisi.Load() != 1 {
		t.Fatalf("Adres() ek komut çalıştırmamalı, alınan %d", komutSayisi.Load())
	}
}

// Telefon adresinden tanınır: yalnızca sahibin etiketsiz cihazlarının adresleri bilinir.
func TestAdresinCihazi(t *testing.T) {
	d, err := durumAyristir([]byte(`{
		"BackendState":"Running",
		"Self":{"ID":"nMac","DNSName":"ornek-mac.tail1234.ts.net.","OS":"macOS","UserID":1,"Online":true,"TailscaleIPs":["100.64.0.1","fd7a:115c:a1e0::1"]},
		"Peer":{
			"a":{"ID":"nTel","DNSName":"ornek-telefon.tail1234.ts.net.","OS":"iOS","UserID":1,"TailscaleIPs":["100.64.0.7","fd7a:115c:a1e0::7","bozuk"]},
			"b":{"ID":"nBaska","DNSName":"baskasi.tail1234.ts.net.","OS":"iOS","UserID":2,"TailscaleIPs":["100.64.0.9"]},
			"c":{"ID":"nEtiketli","DNSName":"sunucu.tail1234.ts.net.","OS":"linux","UserID":1,"Tags":["tag:sunucu"],"TailscaleIPs":["100.64.0.10"]},
			"d":{"ID":"","DNSName":"kimliksiz.tail1234.ts.net.","OS":"iOS","UserID":1,"TailscaleIPs":["100.64.0.11"]},
			"e":{"ID":"nAdressiz","DNSName":"adressiz.tail1234.ts.net.","OS":"iOS","UserID":1,"TailscaleIPs":null}
		},
		"User":{"1":{"ID":1,"LoginName":"kullanici@example.com"}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	// Önbellekten dönen kopya da aynı yanıtı verir.
	d = durumKopyala(d)
	for adres, beklenen := range map[string]string{
		"100.64.0.1": "nMac", "fd7a:115c:a1e0::1": "nMac", "100.64.0.7": "nTel", "fd7a:115c:a1e0::7": "nTel",
		"100.64.0.9": "", "100.64.0.10": "", "100.64.0.11": "", "100.64.0.99": "",
	} {
		if c, varMi := d.AdresinCihazi(netip.MustParseAddr(adres)); c.ID != beklenen || varMi != (beklenen != "") {
			t.Errorf("%s: beklenen %q, alınan %q %v", adres, beklenen, c.ID, varMi)
		}
	}
	for ad, beklenen := range map[string]bool{
		"ornek-mac.tail1234.ts.net": true, "ornek-telefon.tail1234.ts.net": true, "adressiz.tail1234.ts.net": true,
		"baskasi.tail1234.ts.net": false, "sunucu.tail1234.ts.net": false, "ornek-mac": false, "": false,
	} {
		if d.SahibininAdi(ad) != beklenen {
			t.Errorf("%q sahibin mi: %v bekleniyordu", ad, beklenen)
		}
	}
	if _, varMi := (Durum{}).AdresinCihazi(netip.MustParseAddr("100.64.0.7")); varMi {
		t.Error("okunmamış durum kimseyi tanımamalıydı")
	}
}
