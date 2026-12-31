package yetki

import (
	"mime"
	"net/http"
	"strings"
	"testing"
)

func TestKimlikDenetimi(t *testing.T) {
	uzunOmer := "ömer-" + strings.Repeat("a", 80) + "@example.com"
	uzunOmerKodlu := mime.QEncoding.Encode("utf-8", uzunOmer)
	if !strings.Contains(uzunOmerKodlu, " ") {
		t.Fatalf("uzun kodlu giriş adı çok sözcüklü olmalıydı: %q", uzunOmerKodlu)
	}

	durumlar := []struct {
		ad          string
		sahip       string
		sahipTamam  bool
		duzenle     func(*http.Request)
		gecerMi     bool
		beklenenRed RedNedeni
	}{
		{
			ad:          "baslik yok",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Del("Tailscale-User-Login") },
			beklenenRed: RedKimlik,
		},
		{
			ad:          "bos baslik",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "") },
			beklenenRed: RedKimlik,
		},
		{
			ad:          "baska kullanici",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "baska@example.com") },
			beklenenRed: RedKimlik,
		},
		{
			ad:          "cift baslik ikisi de sahip",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Add("Tailscale-User-Login", testSahip) },
			beklenenRed: RedKimlik,
		},
		{
			ad:         "buyuk harfli gecer",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle:    func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "KULLANICI@EXAMPLE.COM") },
			gecerMi:    true,
		},
		{
			ad:          "sahip bilinmiyor",
			sahip:       testSahip,
			sahipTamam:  false,
			beklenenRed: RedSahipBilinmiyor,
		},
		{
			ad:          "sahip bos ve bos baslik",
			sahip:       "",
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "") },
			beklenenRed: RedSahipBilinmiyor,
		},
		{
			ad:          "sonek ekli saldirgan",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "kullanici@example.com.saldirgan.net") },
			beklenenRed: RedKimlik,
		},
		{
			ad:          "onek ekli saldirgan",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "x-kullanici@example.com") },
			beklenenRed: RedKimlik,
		},
		{
			ad:          "kisaltilmis alan adi",
			sahip:       testSahip,
			sahipTamam:  true,
			duzenle:     func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "kullanici@example.co") },
			beklenenRed: RedKimlik,
		},
		{
			ad:         "User-Name sahip ama Login baska",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Name", testSahip)
				r.Header.Set("Tailscale-User-Login", "saldirgan@example.com")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "RFC 2047 User-Name ile gecer",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Name", mime.QEncoding.Encode("utf-8", "Ömer Örnek"))
			},
			gecerMi: true,
		},
		{
			ad:         "ASCII disi sahip QEncoding ile gecer",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", "ömer@example.com"))
			},
			gecerMi: true,
		},
		{
			ad:         "75 karakterden uzun cok sozcuklu kodlu giris adi gecer",
			sahip:      uzunOmer,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", uzunOmerKodlu)
			},
			gecerMi: true,
		},
		{
			ad:         "ASCII sahibin gereksiz kodlanmis hali ret",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", "=?utf-8?q?kullanici=40example.com?=")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "base64 kodlu ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.BEncoding.Encode("utf-8", "ömer@example.com"))
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "bozuk kodlu ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", "=?utf-8?q?=ZZmer@example.com?=")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "gecersiz UTF-8 baytli Q kodlama ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", "=?utf-8?q?=C3mer@example.com?=")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "iso-8859-1 kodlu ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", "=?iso-8859-1?q?=F6mer@example.com?=")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "ham UTF-8 ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", "ömer@example.com")
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "noktali buyuk I (U+0130) kodlu ret",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", "kullan\u0130ci@example.com"))
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "Kelvin K (U+212A) kodlu ret",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", "\u212Aullanici@example.com"))
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "uzun s (U+017F) kodlu ret",
			sahip:      "s@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", "\u017F@example.com"))
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "kodlu sozcuk icinde bastaki bosluk ret",
			sahip:      "ömer@example.com",
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", " ömer@example.com"))
			},
			beklenenRed: RedKimlik,
		},
		{
			ad:         "kodlu sozcuk icinde U+00A0 ret",
			sahip:      testSahip,
			sahipTamam: true,
			duzenle: func(r *http.Request) {
				r.Header.Set("Tailscale-User-Login", mime.QEncoding.Encode("utf-8", "\u00a0"+testSahip))
			},
			beklenenRed: RedKimlik,
		},
	}

	for _, d := range durumlar {
		t.Run(d.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			o.kimlik.sahip = d.sahip
			o.kimlik.sahipTamam = d.sahipTamam
			r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
			if d.duzenle != nil {
				d.duzenle(r)
			}
			rec := o.calistir(r)
			if d.gecerMi {
				if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
					t.Fatalf("geçmesi bekleniyordu: durum=%d çağrı=%d", rec.Code, o.sonrakiCagrildi.Load())
				}
				if o.kimlik.sahipCagri.Load() != 1 || o.kimlik.dnsAdiCagri.Load() != 1 || o.kimlik.sonekCagri.Load() != 1 {
					t.Fatalf("KimlikKaynagi her istekte tam 1 kez okunmalıydı: sahip=%d dns=%d sonek=%d",
						o.kimlik.sahipCagri.Load(), o.kimlik.dnsAdiCagri.Load(), o.kimlik.sonekCagri.Load())
				}
				return
			}
			redDogrula(t, o, rec, http.StatusForbidden, d.beklenenRed)
		})
	}
}

func TestFunnelDenetimi(t *testing.T) {
	durumlar := []struct {
		ad      string
		duzenle func(*http.Request)
	}{
		{
			ad:      "standart ?1 degeri",
			duzenle: func(r *http.Request) { r.Header.Set("Tailscale-Funnel-Request", "?1") },
		},
		{
			ad:      "bos degerli baslik",
			duzenle: func(r *http.Request) { r.Header.Set("Tailscale-Funnel-Request", "") },
		},
	}
	for _, d := range durumlar {
		t.Run(d.ad, func(t *testing.T) {
			o := yeniTestOrtam(testKapi, nil)
			r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
			d.duzenle(r)
			rec := o.calistir(r)
			redDogrula(t, o, rec, http.StatusForbidden, RedFunnel)
			corsBasligiYokDogrula(t, rec.Header())
		})
	}
}

func TestHostDenetimi(t *testing.T) {
	durumlar := []struct {
		ad      string
		kapi    int
		dnsAdi  string
		sonek   string
		host    string
		xfh     []string
		xfhYok  bool
		gecerMi bool
	}{
		{ad: "evil.example:7717", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "evil.example:7717", xfh: []string{"evil.example:7717"}},
		{ad: "127.0.0.1:7717", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "127.0.0.1:7717", xfh: []string{"127.0.0.1:7717"}},
		{ad: "localhost", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "localhost", xfh: []string{"localhost"}},
		{ad: "IPv6 loopback", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "[::1]:7717", xfh: []string{"[::1]:7717"}},
		{ad: "kapisiz", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi, xfh: []string{testDNSAdi}},
		{ad: "baska kapi", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi + ":8443", xfh: []string{testDNSAdi + ":8443"}},
		{ad: "istekte sondaki nokta", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi + ".:7443", xfh: []string{testDNSAdi + ".:7443"}},
		{ad: "diger mac", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "diger-mac.tail1234.ts.net:7443", xfh: []string{"diger-mac.tail1234.ts.net:7443"}},
		{ad: "XFH yok", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testHost, xfhYok: true},
		{ad: "XFH cift", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testHost, xfh: []string{testHost, testHost}},
		{ad: "XFH virgullu", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testHost, xfh: []string{testHost + ", " + testHost}},
		{ad: "XFH yanlis", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: testHost, xfh: []string{"evil.example:7443"}},
		{ad: "XFH dogru ama Host yanlis (yeniden baglama)", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "evil.example:7717", xfh: []string{testHost}},
		{ad: "buyuk harfli gecer", kapi: 7443, dnsAdi: testDNSAdi, sonek: testSonek, host: "ORNEK-MAC.TAIL1234.TS.NET:7443", xfh: []string{"ORNEK-MAC.TAIL1234.TS.NET:7443"}, gecerMi: true},
		{ad: "DNSAdi bos iken :7443 ret", kapi: 7443, dnsAdi: "", sonek: testSonek, host: ":7443", xfh: []string{":7443"}},
		{ad: "DNSAdi sonunda nokta ile gelince gecer", kapi: 7443, dnsAdi: testDNSAdi + ".", sonek: testSonek + ".", host: testHost, xfh: []string{testHost}, gecerMi: true},
		{ad: "DNSAdi cift nokta gecersiz", kapi: 7443, dnsAdi: testDNSAdi + "..", sonek: testSonek, host: testHost, xfh: []string{testHost}},
		{ad: "kapi 443 kapisiz gecer", kapi: 443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi, xfh: []string{testDNSAdi}, gecerMi: true},
		{ad: "kapi 443 kapili ret", kapi: 443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi + ":443", xfh: []string{testDNSAdi + ":443"}},
		{ad: "kapi 443 sondaki nokta ret", kapi: 443, dnsAdi: testDNSAdi, sonek: testSonek, host: testDNSAdi + ".", xfh: []string{testDNSAdi + "."}},
	}

	for _, d := range durumlar {
		t.Run(d.ad, func(t *testing.T) {
			o := yeniTestOrtam(d.kapi, nil)
			o.kimlik.dnsAdi = d.dnsAdi
			o.kimlik.sonek = d.sonek

			r := gecerliKimlikIstegi(http.MethodGet, "/api/kimlik")
			r.Host = d.host
			r.Header.Del("X-Forwarded-Host")
			if !d.xfhYok {
				for _, v := range d.xfh {
					r.Header.Add("X-Forwarded-Host", v)
				}
			}

			rec := o.calistir(r)
			if d.gecerMi {
				if rec.Code != http.StatusOK || o.sonrakiCagrildi.Load() != 1 {
					t.Fatalf("geçmesi bekleniyordu: durum=%d çağrı=%d", rec.Code, o.sonrakiCagrildi.Load())
				}
				return
			}
			redDogrula(t, o, rec, http.StatusForbidden, RedHost)
		})
	}
}

// Ad, CSP başlığına ve Host/Origin karşılaştırmasına girer; bozuk bir değer "bilinmiyor" sayılmalı.
func TestAlanAdiDuzelt(t *testing.T) {
	uzunEtiket := strings.Repeat("a", 63)
	durumlar := []struct{ ham, beklenen string }{
		{"tail1234.ts.net", "tail1234.ts.net"},
		{"Tail1234.TS.net.", "tail1234.ts.net"},
		{uzunEtiket + ".net", uzunEtiket + ".net"},
		{"", ""},
		{".", ""},
		{"net", ""},
		{"tail1234..net", ""},
		{"tail1234.ts.net..", ""},
		{".ts.net", ""},
		{"-tail.ts.net", ""},
		{"tail1234.ts.net; script-src *", ""},
		{"tail1234.ts.net:7443", ""},
		{"*.ts.net", ""},
		{"ta\u212Al.ts.net", ""},
		{uzunEtiket + "a.net", ""},
		{strings.Repeat("a.", 126) + "aa", ""},
	}
	for _, d := range durumlar {
		if alinan := alanAdiDuzelt(d.ham); alinan != d.beklenen {
			t.Errorf("alanAdiDuzelt(%q) = %q, beklenen %q", d.ham, alinan, d.beklenen)
		}
	}
}
