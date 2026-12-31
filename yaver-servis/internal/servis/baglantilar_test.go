package servis

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

func TestBaglantiErisimKapanirkenAcilmaz(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		cihazID, kusak := d.tani(telefonAdresi), d.kusak()
		d.srv.ErisimIste(false)
		d.bekle(satirKapali)

		// Bilet kapanıştan önce ya da sonra harcanmış olsun, erişim kapalıyken köprü açılmaz.
		for _, k := range []uint64{kusak, d.kusak()} {
			if _, err := d.srv.BaglantiAc(cihazID, k, gecis.TurEkran, func(gecis.KesmeNedeni) {}); !errors.Is(err, ErrErisimKapali) {
				t.Fatalf("erişim kapalıyken bağlantı açılmamalıydı: %v", err)
			}
		}
		if n := d.srv.defter.BagliSayisi(); n != 0 {
			t.Fatalf("bağlantı defterde kalmamalıydı: %d", n)
		}
	})
}

func TestCihazlariIste(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		d.srv.CihazlariIste()
		d.bekle(`{"tip":"cihazlar","cihazlar":[` +
			`{"id":"nMac","ad":"ornek-mac","dnsAdi":"ornek-mac.tail1234.ts.net","isletimSistemi":"macOS","acik":true,"buCihaz":true},` +
			`{"id":"nTel","ad":"ornek-telefon","dnsAdi":"","isletimSistemi":"iOS","acik":false,"buCihaz":false},` +
			`{"id":"nTablet","ad":"ornek-tablet","dnsAdi":"","isletimSistemi":"iOS","acik":false,"buCihaz":false}]}`)

		tn.ayarla(func() { tn.durumHatasi = errors.New("okunamadı") })
		d.srv.CihazlariIste()
		d.bekle(satirHataMesaji(metinCihazlarOkunamadi, ileti.IstekCihazlariIste))

		// Tailscale kapalıyken boş liste yerine ne yapılacağı söylenir.
		tn.ayarla(func() { tn.durum, tn.durumHatasi = tailnet.Durum{Hal: tailnet.HalKapali}, nil })
		d.srv.CihazlariIste()
		d.bekle(satirHataMesaji(tailscaleHalMetni(tailnet.HalKapali), ileti.IstekCihazlariIste))
	})
}

// Tailscale okunamaz olsa da süren bağlantının kime ait olduğu bilinir.
func TestBagliCihazinAdiTailscaleGidinceKalir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)
		tn.ayarla(func() { tn.durumHatasi = errors.New("okunamadı") })
		birak, err := d.srv.BaglantiAc(cihazID, d.kusak(), gecis.TurEkran, func(gecis.KesmeNedeni) {})
		if err != nil {
			t.Fatal(err)
		}
		defer birak()
		if alinan := d.al(); len(alinan) != 2 || !strings.Contains(alinan[0], `"id":"nTel","ad":"ornek-telefon","isletimSistemi":"iOS"`) {
			t.Fatalf("bağlı cihaz adıyla bildirilmeliydi: %v", alinan)
		}
	})
}

func TestBiletVerKullan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		cihazID := d.tani(telefonAdresi)
		bilet, err := d.srv.BiletVer(cihazID, gecis.TurEkran)
		if err != nil {
			t.Fatal(err)
		}
		denetci := d.srv.BiletDenetcisi()
		if id, _, tamam := denetci.BiletKullan(bilet, "ekran", ""); !tamam || id != cihazID {
			t.Fatalf("bilet geçmeliydi: %q %v", id, tamam)
		}
		if _, _, tamam := denetci.BiletKullan(bilet, "ekran", ""); tamam {
			t.Fatal("bilet ikinci kez geçmemeliydi")
		}
	})
}

// Cihaz adresinden tanınır; başkasının ya da hiç bilinmeyen bir adresin cihazı yoktur.
func TestCihazAdresindenTaninir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		d.erisimiAc()
		if a, b := d.tani(telefonAdresi), d.tani(tabletAdresi); a != telefon.ID || b != tablet.ID {
			t.Fatalf("her adres kendi cihazını bulmalıydı: %q %q", a, b)
		}
		for _, yabanci := range []netip.Addr{netip.MustParseAddr("100.64.0.99"), netip.MustParseAddr("127.0.0.1"), {}} {
			if id, tamam := d.srv.KimlikKaynagi().Cihaz(yabanci); tamam {
				t.Fatalf("%v tanınmamalıydı: %q", yabanci, id)
			}
		}
	})
}

func TestKimlikKaynagiEminDegilseReddeder(t *testing.T) {
	ornekler := []struct {
		ad    string
		durum func(*tailnet.Durum)
		hata  error
	}{
		{"okunamadi", nil, errors.New("okunamadı")},
		{"tailscale kapali", func(d *tailnet.Durum) { d.Hal = tailnet.HalKapali }, nil},
		{"hal bilinmiyor", func(d *tailnet.Durum) { d.Hal = tailnet.HalBilinmiyor }, nil},
		{"etiketli", func(d *tailnet.Durum) { d.Etiketli = true }, nil},
		{"sahip adi yok", func(d *tailnet.Durum) { d.SahipGirisAdi = "" }, nil},
	}
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		d := baslat(t, tn)
		kaynak := d.srv.KimlikKaynagi()

		once := tn.durumSayisi
		if ad, tamam := kaynak.Sahip(); tamam || ad != "" || kaynak.DNSAdi() != "" || kaynak.Sonek() != "" || d.srv.MacAdi() != "" {
			t.Fatalf("erişim kapalıyken sahip bilinmemeliydi: %q %v", ad, tamam)
		}
		if id, tamam := kaynak.Cihaz(telefonAdresi); tamam || id != "" {
			t.Fatalf("erişim kapalıyken cihaz tanınmamalıydı: %q", id)
		}
		if tn.durumSayisi != once {
			t.Fatal("erişim kapalıyken Tailscale'e sorulmamalıydı")
		}

		d.erisimiAc()
		if ad, tamam := kaynak.Sahip(); !tamam || ad != testSahip || kaynak.DNSAdi() != testDNS || kaynak.Sonek() != "tail1234.ts.net" || d.srv.MacAdi() != "ornek-mac" {
			t.Fatalf("açıkken Tailscale'in söylediği dönmeliydi: %q %v", ad, tamam)
		}
		for _, o := range ornekler {
			durum := calisanTailscale()
			if o.durum != nil {
				o.durum(&durum)
			}
			tn.ayarla(func() { tn.durum, tn.durumHatasi = durum, o.hata })
			if ad, tamam := kaynak.Sahip(); tamam {
				t.Errorf("%s: sahip bilinmemeliydi: %q", o.ad, ad)
			}
			if id, tamam := kaynak.Cihaz(telefonAdresi); tamam != (o.ad == "sahip adi yok") {
				t.Errorf("%s: cihaz tanınması yanlış: %q %v", o.ad, id, tamam)
			}
		}
	})
}

func TestTailnetCihazlariBuCihazYoksa(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tn := yeniTailnet()
		tn.durum.BuCihaz = tailnet.Cihaz{}
		d := baslat(t, tn)
		cihazlar, err := d.srv.TailnetCihazlari(context.Background())
		if err != nil || len(cihazlar) != 2 || cihazlar[0].BuCihaz {
			t.Fatalf("boş cihaz listeye girmemeliydi: %+v %v", cihazlar, err)
		}
	})
}
