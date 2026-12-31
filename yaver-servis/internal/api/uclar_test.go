package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	testAdres   = "100.64.0.7"
	testCihazID = "0011223344556677"
)

type sahteIslemler struct {
	macAdi string

	hata error

	cihazlar []tailnet.Cihaz

	biletCihazi string
	biletTuru   gecis.Tur

	oturumlar     []terminal.OturumBilgisi
	tmuxYok       bool
	oturumCagrisi string // son çağrı: iş, isteyen telefon, ad

	dosyaVar, panoVar bool

	ajanVar       bool
	ajanlar       []ajan.Ajan
	pencereler    []pencere.Pencere
	ajanCagrisi   string // son gösterme: isteyen cihaz, ajan
	orcaTelefonda bool

	gorsel       []byte
	gorselImzasi string

	girisKayitli   bool
	girisiUnutan   []string
	aktarimCagrisi int // dosya ve pano işlerine kaç kez ulaşıldığı
}

func (s *sahteIslemler) EkranGirisiKayitli() bool { return s.girisKayitli }
func (s *sahteIslemler) EkranGirisiUnut(cihazID string) {
	s.girisiUnutan = append(s.girisiUnutan, cihazID)
}

func (s *sahteIslemler) CihazGorseli() ([]byte, string) { return s.gorsel, s.gorselImzasi }

func (s *sahteIslemler) Pencereler(context.Context) []pencere.Pencere { return s.pencereler }

func (s *sahteIslemler) AjanVar() bool                       { return s.ajanVar }
func (s *sahteIslemler) OrcaTelefonda(context.Context) bool  { return s.orcaTelefonda }
func (s *sahteIslemler) Ajanlar(context.Context) []ajan.Ajan { return s.ajanlar }
func (s *sahteIslemler) AjanGoster(_ context.Context, cihazID, id string) error {
	s.ajanCagrisi = cihazID + " " + id
	return s.hata
}

func (s *sahteIslemler) DosyaVar() bool { return s.dosyaVar }
func (s *sahteIslemler) PanoVar() bool  { return s.panoVar }

func (s *sahteIslemler) Dosyalar() ([]dosya.Bilgi, error) {
	s.aktarimCagrisi++
	return nil, s.hata
}

func (s *sahteIslemler) DosyaYaz(_, ad string, kaynak io.Reader) (dosya.Bilgi, error) {
	s.aktarimCagrisi++
	n, _ := io.Copy(io.Discard, kaynak)
	return dosya.Bilgi{Ad: ad, Boyut: n}, s.hata
}

func (s *sahteIslemler) DosyaAc(_, ad string) (io.ReadCloser, dosya.Bilgi, error) {
	s.aktarimCagrisi++
	return io.NopCloser(strings.NewReader("")), dosya.Bilgi{Ad: ad}, s.hata
}

func (s *sahteIslemler) DosyaBiletiVer(cihazID, _ string) (string, error) {
	s.aktarimCagrisi++
	s.biletCihazi, s.biletTuru = cihazID, gecis.TurDosya
	return "dosya-bileti", s.hata
}

func (s *sahteIslemler) PanoOku(context.Context, string) (string, error) {
	s.aktarimCagrisi++
	return "", s.hata
}

func (s *sahteIslemler) PanoYaz(context.Context, string, string) error {
	s.aktarimCagrisi++
	return s.hata
}

func (s *sahteIslemler) MacAdi() string { return s.macAdi }

func (s *sahteIslemler) TailnetCihazlari(context.Context) ([]tailnet.Cihaz, error) {
	return s.cihazlar, s.hata
}

func (s *sahteIslemler) BiletVer(cihazID string, tur gecis.Tur) (string, error) {
	s.biletCihazi, s.biletTuru = cihazID, tur
	return "bilet-metni", s.hata
}

func (s *sahteIslemler) Oturumlar(context.Context) ([]terminal.OturumBilgisi, bool, error) {
	return s.oturumlar, !s.tmuxYok, s.hata
}

func (s *sahteIslemler) OturumAc(_ context.Context, cihazID, ad string) (string, error) {
	s.oturumCagrisi = "ac " + cihazID + " " + ad
	return cmp.Or(ad, "oturum-1"), s.hata
}

func (s *sahteIslemler) OturumBitir(_ context.Context, cihazID, ad string) error {
	s.oturumCagrisi = "bitir " + cihazID + " " + ad
	return s.hata
}

func (s *sahteIslemler) OturumAdlandir(_ context.Context, cihazID, ad, yeni string) error {
	s.oturumCagrisi = "adlandir " + cihazID + " " + ad + " " + yeni
	return s.hata
}

// sahteEkran, köprünün kendisi değil uca bağlanışı sınansın diye yalnızca kimin ulaştığını yazar.
type sahteEkran struct {
	acik  bool
	gelen []string
}

func (e *sahteEkran) Acik() bool { return e.acik }

func (e *sahteEkran) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, _ := yetki.CihazID(r.Context())
	e.gelen = append(e.gelen, id)
	w.WriteHeader(http.StatusSwitchingProtocols)
}

type sahteTerminal struct {
	sahteEkran
	tmux bool
}

func (s *sahteTerminal) TmuxVar() bool { return s.tmux }

func uclarSunucusu(is Islemler) http.Handler {
	return testSunucusu(testYetkisi(), is).Handler
}

func jsonIstek(yol, govde string) *http.Request { return jsonIstekle(http.MethodPost, yol, govde) }

func jsonIstekle(yontem, yol, govde string) *http.Request {
	r := httptest.NewRequest(yontem, yol, strings.NewReader(govde))
	taslak := yetkiliIstek(yontem, yol)
	r.Host, r.Header = taslak.Host, taslak.Header
	r.Header.Set("Content-Type", "application/json")
	return r
}

func sor(t *testing.T, h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("%s yanıtı saklanmamalı, Cache-Control %q", r.URL.Path, cc)
	}
	return rec
}

func hataDogrula(t *testing.T, rec *httptest.ResponseRecorder, durum int, kod, mesajParcasi string) {
	t.Helper()
	var y hataYaniti
	if err := json.Unmarshal(rec.Body.Bytes(), &y); err != nil {
		t.Fatalf("hata gövdesi JSON olmalı: %v %q", err, rec.Body.String())
	}
	if rec.Code != durum || y.Hata != kod || !strings.Contains(y.Mesaj, mesajParcasi) {
		t.Fatalf("beklenen %d %s %q, alınan %d %+v", durum, kod, mesajParcasi, rec.Code, y)
	}
}

// Kimlik ucu, telefonun Mac'i tanıdığı yerdir: cihazı daha listeye düşmemiş telefonda da çalışır.
func TestKimlikAdiVeCihazsizIstek(t *testing.T) {
	h := uclarSunucusu(&sahteIslemler{macAdi: "ornek-mac"})
	for _, r := range []*http.Request{
		yetkiliIstek(http.MethodGet, "/api/kimlik"), taninmayan(yetkiliIstek(http.MethodGet, "/api/kimlik")),
	} {
		rec := sor(t, h, r)
		var y kimlikYaniti
		if err := json.Unmarshal(rec.Body.Bytes(), &y); err != nil || rec.Code != http.StatusOK || y.Ad != "ornek-mac" {
			t.Fatalf("200 ve Tailscale adı bekleniyordu: %d %q", rec.Code, rec.Body.String())
		}
	}
}

func TestKimlikOzellikleri(t *testing.T) {
	e, term, is := &sahteEkran{}, &sahteTerminal{}, &sahteIslemler{}
	h := kopruluSunucu(testYetkisi(), is, e, term).Handler
	for _, acik := range [][4]bool{{false, false, false, false}, {true, false, true, false}, {false, true, false, true}, {true, true, true, true}} {
		e.acik, term.tmux, is.dosyaVar, is.panoVar = acik[0], acik[1], acik[2], acik[3]
		var y kimlikYaniti
		rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/kimlik"))
		// tmux olmasa da terminal açılır; yalnızca oturum kalıcı olmaz.
		beklenen := ozelliklerYaniti{Ekran: acik[0], Terminal: true, Tmux: acik[1], Dosya: acik[2], Pano: acik[3]}
		if err := json.Unmarshal(rec.Body.Bytes(), &y); err != nil || y.Ozellikler != beklenen {
			t.Fatalf("beklenen %+v, alınan %+v %v", beklenen, y.Ozellikler, err)
		}
	}
}

// sahteBilet, tek bir türün biletini tanır.
type sahteBilet struct {
	tur        string
	kullanilan []string
}

func (b *sahteBilet) BiletKullan(bilet, tur, hedef string) (string, uint64, bool) {
	b.kullanilan = append(b.kullanilan, bilet+" "+tur)
	return testCihazID, 0, bilet == "gecerli-bilet" && tur == b.tur && hedef == ""
}

// Köprü bilete bakmaz; uç yanlış sınıfla ya da yanlış türle yazılırsa herkese açılırdı.
func TestKopruUclariBiletIster(t *testing.T) {
	ornekler := []struct {
		ad, sorgu  string
		biletTuru  string // boşsa ucun kendi türü
		yukseltme  bool
		origin     string
		ulasmali   bool
		biletSorgu int
	}{
		{"gecerli", "?bilet=gecerli-bilet", "", true, "https://" + testHost, true, 1},
		{"bilet baska turden", "?bilet=gecerli-bilet", "baska", true, "https://" + testHost, false, 1},
		{"bilet yok", "", "", true, "https://" + testHost, false, 0},
		{"bilet gecersiz", "?bilet=yanlis", "", true, "https://" + testHost, false, 1},
		{"origin yok", "?bilet=gecerli-bilet", "", true, "", false, 0},
		{"yukseltme degil", "?bilet=gecerli-bilet", "", false, "https://" + testHost, false, 0},
	}
	for _, uc := range []string{"ekran", "terminal"} {
		for _, o := range ornekler {
			t.Run(uc+" "+o.ad, func(t *testing.T) {
				e, term, b := &sahteEkran{}, &sahteTerminal{}, &sahteBilet{tur: cmp.Or(o.biletTuru, uc)}
				y := testYetkisi()
				y.Bilet = b
				r := yetkiliIstek(http.MethodGet, "/ws/"+uc+o.sorgu)
				if o.origin != "" {
					r.Header.Set("Origin", o.origin)
				}
				if o.yukseltme {
					r.Header.Set("Connection", "Upgrade")
					r.Header.Set("Upgrade", "websocket")
				}
				rec := httptest.NewRecorder()
				kopruluSunucu(y, &sahteIslemler{}, e, term).Handler.ServeHTTP(rec, r)
				gelen, digeri := e.gelen, term.gelen
				if uc == "terminal" {
					gelen, digeri = digeri, gelen
				}
				if o.ulasmali {
					if len(gelen) != 1 || gelen[0] != testCihazID {
						t.Fatalf("köprüye biletin cihazıyla ulaşılmalıydı: %v (%d)", gelen, rec.Code)
					}
				} else if len(gelen) != 0 || rec.Code != http.StatusForbidden {
					t.Fatalf("403 alıp köprüye ulaşmamalıydı: %d %v", rec.Code, gelen)
				}
				if len(digeri) != 0 {
					t.Fatal("öbür köprüye ulaşılmamalıydı")
				}
				if len(b.kullanilan) != o.biletSorgu {
					t.Fatalf("bilet %d kez sorulmalıydı: %v", o.biletSorgu, b.kullanilan)
				}
			})
		}
	}
}

func TestBozukGovdeler(t *testing.T) {
	tam := `{"tur":"terminal"}`
	buyuk := func(uzunluk int) string {
		return `{"tur":"terminal","dolgu":"` + strings.Repeat("a", uzunluk-len(`{"tur":"terminal","dolgu":""}`)) + `"}`
	}
	ornekler := []struct {
		ad, tur, govde string
		gecer          bool
	}{
		{"karakter kumesi yazili", "application/json; charset=utf-8", tam, true},
		{"sinirda", "application/json", buyuk(azamiGovdeBayti), true},
		{"sinirin ustunde", "application/json", buyuk(azamiGovdeBayti + 1), false},
		{"bos", "application/json", "", false},
		{"yarim", "application/json", `{"tur":"term`, false},
		{"null", "application/json", "null", false},
		{"dizi", "application/json", `["terminal"]`, false},
		{"fazla veri", "application/json", tam + tam, false},
		{"tur yok", "application/json", `{"ad":"x"}`, false},
		{"tur sayi", "application/json", `{"tur":1}`, false},
		{"form", "application/x-www-form-urlencoded", tam, false},
		{"turu yok", "", tam, false},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			is := &sahteIslemler{}
			r := jsonIstek("/api/bilet", o.govde)
			r.Header.Del("Content-Type")
			if o.tur != "" {
				r.Header.Set("Content-Type", o.tur)
			}
			rec := sor(t, uclarSunucusu(is), r)
			if o.gecer {
				if rec.Code != http.StatusOK {
					t.Fatalf("gövde geçmeliydi: %d %s", rec.Code, rec.Body.String())
				}
				return
			}
			hataDogrula(t, rec, http.StatusBadRequest, "istek-gecersiz", "anlaşılamadı")
			if is.biletCihazi != "" {
				t.Fatal("bozuk istek bilet üretmemeliydi")
			}
		})
	}
}

func TestCihazlarUcu(t *testing.T) {
	is := &sahteIslemler{cihazlar: []tailnet.Cihaz{{ID: "n1", Ad: "ornek-mac", BuCihaz: true}}}
	h := uclarSunucusu(is)

	hataDogrula(t, sor(t, h, taninmayan(yetkiliIstek(http.MethodGet, "/api/cihazlar"))), http.StatusForbidden, "izin-yok", "")

	rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/cihazlar"))
	beklenen := `{"cihazlar":[{"id":"n1","ad":"ornek-mac","dnsAdi":"","isletimSistemi":"","acik":false,"buCihaz":true}]}` + "\n"
	if rec.Code != http.StatusOK || rec.Body.String() != beklenen {
		t.Fatalf("beklenen %s, alınan %d %s", beklenen, rec.Code, rec.Body.String())
	}

	is.cihazlar = nil
	if rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/cihazlar")); rec.Body.String() != `{"cihazlar":[]}`+"\n" {
		t.Fatalf("boş liste [] olmalıydı: %s", rec.Body.String())
	}
	is.hata = errors.New("Tailscale kapalı.")
	hataDogrula(t, sor(t, h, yetkiliIstek(http.MethodGet, "/api/cihazlar")), http.StatusServiceUnavailable, "cihazlar-okunamadi", "Tailscale kapalı.")
}

func TestBiletUcu(t *testing.T) {
	is := &sahteIslemler{}
	h := uclarSunucusu(is)

	hataDogrula(t, sor(t, h, taninmayan(jsonIstek("/api/bilet", `{"tur":"ekran"}`))), http.StatusForbidden, "izin-yok", "")
	if is.biletCihazi != "" {
		t.Fatal("tanınmayan cihazın isteği bilet üretmemeliydi")
	}

	rec := sor(t, h, jsonIstek("/api/bilet", `{"tur":"terminal"}`))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"bilet":"bilet-metni"}`+"\n" {
		t.Fatalf("bilet bekleniyordu: %d %s", rec.Code, rec.Body.String())
	}
	if is.biletCihazi != testCihazID || is.biletTuru != gecis.TurTerminal {
		t.Fatalf("bilet isteyen cihaza ve türe verilmeliydi: %q %q", is.biletCihazi, is.biletTuru)
	}

	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{}`)), http.StatusBadRequest, "istek-gecersiz", "")
	is.hata = gecis.ErrTurGecersiz
	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"baska"}`)), http.StatusBadRequest, "tur-gecersiz", "")
	is.hata = errors.New("rastgelelik yok")
	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"ekran"}`)), http.StatusInternalServerError, "ic-hata", "")
}

// Kayıtlı giriş olup olmadığı yalnızca ekran biletiyle söylenir.
func TestEkranBiletiGirisKipiniSoyler(t *testing.T) {
	is := &sahteIslemler{}
	h := uclarSunucusu(is)
	for _, o := range []struct {
		kayitli  bool
		tur      string
		beklenen string
	}{
		{false, "ekran", `{"bilet":"bilet-metni","giris":"sor"}`},
		{true, "ekran", `{"bilet":"bilet-metni","giris":"kayitli"}`},
		{true, "terminal", `{"bilet":"bilet-metni"}`},
	} {
		is.girisKayitli = o.kayitli
		rec := sor(t, h, jsonIstek("/api/bilet", `{"tur":"`+o.tur+`"}`))
		if rec.Code != http.StatusOK || rec.Body.String() != o.beklenen+"\n" {
			t.Fatalf("%s bileti %s olmalıydı: %d %s", o.tur, o.beklenen, rec.Code, rec.Body.String())
		}
	}

	is.girisKayitli = true
	if kimlik := sor(t, h, yetkiliIstek(http.MethodGet, "/api/kimlik")).Body.String(); strings.Contains(kimlik, "kayitli") || strings.Contains(kimlik, "giris") {
		t.Fatalf("kayıtlı giriş kimlikte söylenmemeliydi: %s", kimlik)
	}
	// Bilet hatasında da kip söylenmez.
	is.hata = errors.New("rastgelelik yok")
	if rec := sor(t, h, jsonIstek("/api/bilet", `{"tur":"ekran"}`)); strings.Contains(rec.Body.String(), "kayitli") {
		t.Fatalf("bilet verilmeden kip söylenmemeliydi: %s", rec.Body.String())
	}
}

func TestEkranGirisiUnutUcu(t *testing.T) {
	is := &sahteIslemler{girisKayitli: true}
	h := uclarSunucusu(is)
	sil := func(degistir func(*http.Request)) *httptest.ResponseRecorder {
		r := yetkiliIstek(http.MethodDelete, "/api/ekran-girisi")
		if degistir != nil {
			degistir(r)
		}
		return sor(t, h, r)
	}

	for ad, boz := range map[string]func(*http.Request){
		"başka Tailscale kullanıcısı": func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "baska@example.com") },
		"tanınmayan cihaz":            func(r *http.Request) { taninmayan(r) },
		"kimlik yok":                  func(r *http.Request) { r.Header.Del("Tailscale-User-Login") },
		"yabancı kaynak":              func(r *http.Request) { r.Header.Set("Origin", "https://yabanci.example") },
		"funnel":                      func(r *http.Request) { r.Header.Set("Tailscale-Funnel-Request", "?1") },
	} {
		rec := sil(boz)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: 403 bekleniyordu, %d", ad, rec.Code)
		}
	}
	// Parola ve ad bu uçtan ne istenir ne okunur; başka yöntem yoktur.
	for _, yontem := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
		if rec := sor(t, h, yetkiliIstek(yontem, "/api/ekran-girisi")); rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusForbidden {
			t.Errorf("%s kabul edilmemeliydi: %d", yontem, rec.Code)
		}
	}
	if len(is.girisiUnutan) != 0 {
		t.Fatalf("reddedilen istek kaydı sildirmemeliydi: %v", is.girisiUnutan)
	}

	rec := sil(nil)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || len(is.girisiUnutan) != 1 || is.girisiUnutan[0] != testCihazID {
		t.Fatalf("telefon kaydı sildirebilmeliydi: %d %q %v", rec.Code, rec.Body.String(), is.girisiUnutan)
	}
}

// sureIzleyici, konan okuma sürelerini (true) ve kaldırılmalarını (false) yazar.
type sureIzleyici struct {
	http.ResponseWriter
	sureler *[]bool
}

func (s sureIzleyici) SetReadDeadline(an time.Time) error {
	*s.sureler = append(*s.sureler, !an.IsZero())
	return http.NewResponseController(s.ResponseWriter).SetReadDeadline(an)
}

// Gövdesini yarıda bırakan istek, süre dolunca bağlantıyı bırakır; süre okunduktan sonra kalkar.
func TestGovdeSuresiYalnizcaOkurkenGecerli(t *testing.T) {
	dinleyici, err := Dinle(0)
	if err != nil {
		t.Fatal(err)
	}
	var sureler []bool
	sunucu := testSunucusu(testYetkisi(), &sahteIslemler{})
	ic := sunucu.Handler
	sunucu.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ic.ServeHTTP(sureIzleyici{w, &sureler}, r)
	})
	go func() { _ = sunucu.Serve(dinleyici) }()
	defer sunucu.Close()

	r := jsonIstek("/api/bilet", `{"tur":"terminal"}`)
	r.URL.Scheme, r.URL.Host, r.RequestURI = "http", dinleyici.Addr().String(), ""
	yanit, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, yanit.Body)
	_ = yanit.Body.Close()
	if yanit.StatusCode != http.StatusOK || len(sureler) != 2 || !sureler[0] || sureler[1] {
		t.Fatalf("önce süre konmalı, okuyunca kalkmalıydı: %d %v", yanit.StatusCode, sureler)
	}
}
