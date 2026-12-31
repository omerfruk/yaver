package yetki

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const (
	testSahip    = "kullanici@example.com"
	testDNSAdi   = "ornek-mac.tail1234.ts.net"
	testSonek    = "tail1234.ts.net"
	testKapi     = 7443
	testHost     = "ornek-mac.tail1234.ts.net:7443"
	testOrigin   = "https://ornek-mac.tail1234.ts.net:7443"
	testDigerOrg = "https://diger-mac.tail1234.ts.net:7443"
	testAdres    = "100.64.0.7"
	testAdres6   = "fd7a:115c:a1e0::7"
	testCihazID  = "cihaz-1"
	testBilet    = "tek-kullanimlik-bilet-123"
	testKusak    = uint64(7)
	testBiletTur = "terminal"

	// Koddaki sabitler yerine düz metin: sabit değişirse testler bunu görsün.
	beklenenSikiCSP    = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"
	beklenen403Govdesi = `{"hata":"izin-yok","mesaj":"Bu isteğe izin verilmiyor."}` + "\n"
)

type sahteKimlik struct {
	sahip      string
	sahipTamam bool
	dnsAdi     string
	sonek      string
	cihazlar   map[netip.Addr]string

	// adlar, sahibin cihazlarının DNS adlarıdır.
	adlar []string

	cihazCagri  atomic.Int64
	sahipCagri  atomic.Int64
	dnsAdiCagri atomic.Int64
	sonekCagri  atomic.Int64
}

func yeniSahteKimlik() *sahteKimlik {
	return &sahteKimlik{
		sahip:      testSahip,
		sahipTamam: true,
		dnsAdi:     testDNSAdi,
		sonek:      testSonek,
		adlar:      []string{testDNSAdi, "diger-mac.tail1234.ts.net"},
		cihazlar: map[netip.Addr]string{
			netip.MustParseAddr(testAdres):  testCihazID,
			netip.MustParseAddr(testAdres6): testCihazID,
		},
	}
}

func (s *sahteKimlik) SahibininAdi(ad string) bool { return slices.Contains(s.adlar, ad) }

func (s *sahteKimlik) Cihaz(adres netip.Addr) (string, bool) {
	s.cihazCagri.Add(1)
	id, varMi := s.cihazlar[adres]
	return id, varMi
}

func (s *sahteKimlik) Sahip() (string, bool) {
	s.sahipCagri.Add(1)
	return s.sahip, s.sahipTamam
}

func (s *sahteKimlik) DNSAdi() string {
	s.dnsAdiCagri.Add(1)
	return s.dnsAdi
}

func (s *sahteKimlik) Sonek() string {
	s.sonekCagri.Add(1)
	return s.sonek
}

type biletKaydi struct {
	tur     string
	hedef   string
	cihazID string
	kusak   uint64
}

type sahteBilet struct {
	kilit       sync.Mutex
	biletler    map[string]biletKaydi
	cagriSayisi atomic.Int64
}

func yeniSahteBilet() *sahteBilet {
	return &sahteBilet{
		biletler: map[string]biletKaydi{
			testBilet: {tur: testBiletTur, cihazID: testCihazID, kusak: testKusak},
		},
	}
}

// Gerçek defter gibi davranır: bulunan bilet, türü ya da hedefi tutmasa da silinir.
func (s *sahteBilet) BiletKullan(bilet, tur, hedef string) (string, uint64, bool) {
	s.cagriSayisi.Add(1)
	s.kilit.Lock()
	defer s.kilit.Unlock()
	k, ok := s.biletler[bilet]
	if !ok {
		return "", 0, false
	}
	delete(s.biletler, bilet)
	if k.tur != tur || k.hedef != hedef {
		return "", 0, false
	}
	return k.cihazID, k.kusak, true
}

type redKaydi struct {
	neden  RedNedeni
	yontem string
	yol    string
}

type testOrtam struct {
	kimlik          *sahteKimlik
	bilet           *sahteBilet
	zincir          *Zincir
	isleyici        http.Handler
	sonrakiCagrildi atomic.Int64
	kilit           sync.Mutex
	sonCihazID      string
	sonCihazVar     bool
	sonKusak        uint64
	sonKusakVar     bool
	redler          []redKaydi
}

func varsayilanUclar() []Uc {
	return []Uc{
		{Yontem: http.MethodGet, Yol: "/", Sinif: SinifKimlik},
		{Yontem: http.MethodHead, Yol: "/", Sinif: SinifKimlik},
		{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: SinifKimlik},
		{Yontem: http.MethodHead, Yol: "/api/kimlik", Sinif: SinifKimlik},
		{Yontem: http.MethodPost, Yol: "/api/kimlik", Sinif: SinifKimlik},
		{Yontem: http.MethodGet, Yol: "/api/sadece-get", Sinif: SinifKimlik},
		{Yontem: http.MethodGet, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodHead, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodPost, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodPut, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodPatch, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodDelete, Yol: "/api/cihaz-isi", Sinif: SinifCihaz},
		{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
		{Yontem: http.MethodDelete, Yol: "/api/dosyalar/{ad}", Sinif: SinifCihaz},
		{Yontem: http.MethodPost, Yol: "/api/dosyalar/yukle", Sinif: SinifCihaz},
		{Yontem: http.MethodGet, Yol: "/api/kapali", Sinif: SinifKapali},
		{Yontem: http.MethodGet, Yol: "/api/ws", Sinif: SinifBiletli, BiletTuru: testBiletTur},
	}
}

func yeniTestOrtam(kapi int, uclar []Uc) *testOrtam {
	if uclar == nil {
		uclar = varsayilanUclar()
	}
	o := &testOrtam{
		kimlik: yeniSahteKimlik(),
		bilet:  yeniSahteBilet(),
	}
	o.zincir = Yeni(o.kimlik, o.bilet, kapi, uclar, RedBildir(func(neden RedNedeni, yontem, yol string) {
		o.kilit.Lock()
		defer o.kilit.Unlock()
		o.redler = append(o.redler, redKaydi{neden: neden, yontem: yontem, yol: yol})
	}))
	o.isleyici = o.zincir.Sar(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.sonrakiCagrildi.Add(1)
		id, varMi := CihazID(r.Context())
		o.kilit.Lock()
		o.sonCihazID = id
		o.sonCihazVar = varMi
		o.sonKusak, o.sonKusakVar = Kusak(r.Context())
		o.kilit.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	return o
}

func (o *testOrtam) calistir(r *http.Request) *httptest.ResponseRecorder {
	kaydedici := httptest.NewRecorder()
	o.isleyici.ServeHTTP(kaydedici, r)
	return kaydedici
}

func gecerliKimlikIstegi(yontem, yol string) *http.Request {
	r := httptest.NewRequest(yontem, yol, nil)
	r.Host = testHost
	r.Header.Set("X-Forwarded-Host", testHost)
	r.Header.Set("X-Forwarded-For", testAdres)
	r.Header.Set("Tailscale-User-Login", testSahip)
	if yontem == http.MethodGet || yontem == http.MethodHead {
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	} else {
		r.Header.Set("Origin", testOrigin)
	}
	return r
}

func gecerliWSIstegi(yol string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, yol, nil)
	r.Host = testHost
	r.Header.Set("X-Forwarded-Host", testHost)
	r.Header.Set("X-Forwarded-For", testAdres)
	r.Header.Set("Tailscale-User-Login", testSahip)
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	return r
}

func gecerliOnIstek(yol, acrm string) *http.Request {
	r := httptest.NewRequest(http.MethodOptions, yol, nil)
	r.Host = testHost
	r.Header.Set("X-Forwarded-Host", testHost)
	r.Header.Set("X-Forwarded-For", testAdres)
	r.Header.Set("Tailscale-User-Login", testSahip)
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Access-Control-Request-Method", acrm)
	return r
}

func temelGuvenlikBasliklariniDogrula(t *testing.T, h http.Header) {
	t.Helper()
	beklenen := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Resource-Policy": "same-site",
		"X-Frame-Options":              "DENY",
		"Vary":                         "Origin",
	}
	for k, v := range beklenen {
		if alinan := h.Get(k); alinan != v {
			t.Errorf("%s başlığı beklenen %q, alınan %q", k, v, alinan)
		}
	}
	if acao := h.Get("Access-Control-Allow-Origin"); acao == "*" {
		t.Errorf("Access-Control-Allow-Origin asla * olamaz")
	}
	if _, varMi := h["Access-Control-Allow-Credentials"]; varMi {
		t.Errorf("Access-Control-Allow-Credentials asla yazılmamalı")
	}
}

func corsBasligiYokDogrula(t *testing.T, h http.Header) {
	t.Helper()
	for k := range h {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("beklenmeyen CORS başlığı: %s=%v", k, h[k])
		}
	}
}

func redDogrula(t *testing.T, o *testOrtam, rec *httptest.ResponseRecorder, beklenenDurum int, beklenenNeden RedNedeni) {
	t.Helper()
	if rec.Code != beklenenDurum {
		t.Fatalf("beklenen durum %d, alınan %d (gövde: %q)", beklenenDurum, rec.Code, rec.Body.String())
	}
	if n := o.sonrakiCagrildi.Load(); n != 0 {
		t.Fatalf("reddedilen istekte sonraki işleyici çağrılmamalıydı, çağrı=%d", n)
	}
	o.kilit.Lock()
	redler := append([]redKaydi(nil), o.redler...)
	o.kilit.Unlock()
	if len(redler) != 1 {
		t.Fatalf("beklenen 1 red bildirimi, alınan %d (%+v)", len(redler), redler)
	}
	if redler[0].neden != beklenenNeden {
		t.Fatalf("beklenen red nedeni %q, alınan %q", beklenenNeden, redler[0].neden)
	}

	temelGuvenlikBasliklariniDogrula(t, rec.Header())
	if csp := rec.Header().Get("Content-Security-Policy"); csp != beklenenSikiCSP {
		t.Errorf("ret CSP sıkı olmalıydı: alınan %q", csp)
	}
	izinliOrigin := rec.Header().Get("Access-Control-Allow-Origin")
	for ad, degerler := range rec.Header() {
		for _, deger := range degerler {
			if deger != izinliOrigin && strings.Contains(deger, testSonek) {
				t.Errorf("ret başlığı %s tailnet adını taşımamalıydı: %q", ad, deger)
			}
		}
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("ret Cache-Control beklenen no-store, alınan %q", cc)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("ret Content-Type beklenen application/json; charset=utf-8, alınan %q", ct)
	}

	if rec.Body.String() != beklenen403Govdesi {
		t.Errorf("beklenen gövde %q, alınan %q", beklenen403Govdesi, rec.Body.String())
	}
}
