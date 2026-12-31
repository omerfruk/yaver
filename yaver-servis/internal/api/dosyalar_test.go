package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
)

// sahteBiletler, defterin bilet kurallarını taklit eder: bilet bir türe ve bir hedefe bağlıdır,
// bulunduğu anda silinir.
type sahteBiletler struct {
	kilit    sync.Mutex
	sira     int
	biletler map[string][2]string // bilet → tür, hedef
}

func (b *sahteBiletler) ver(tur, hedef string) string {
	b.kilit.Lock()
	defer b.kilit.Unlock()
	b.sira++
	bilet := fmt.Sprintf("bilet-%d", b.sira)
	if b.biletler == nil {
		b.biletler = map[string][2]string{}
	}
	b.biletler[bilet] = [2]string{tur, hedef}
	return bilet
}

func (b *sahteBiletler) BiletKullan(bilet, tur, hedef string) (string, uint64, bool) {
	b.kilit.Lock()
	defer b.kilit.Unlock()
	kayit, varMi := b.biletler[bilet]
	if !varMi {
		return "", 0, false
	}
	delete(b.biletler, bilet)
	return testCihazID, 0, kayit == [2]string{tur, hedef}
}

func (b *sahteBiletler) duruyor(bilet string) bool {
	b.kilit.Lock()
	defer b.kilit.Unlock()
	_, varMi := b.biletler[bilet]
	return varMi
}

// sahtePanoAraci, pbcopy ve pbpaste'in yerini bellekteki tek bir değerle tutar.
type sahtePanoAraci struct {
	kilit  sync.Mutex
	icerik []byte
	hata   error
}

func (a *sahtePanoAraci) calistir(_ context.Context, k pano.Komut) error {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	if a.hata != nil {
		return a.hata
	}
	if k.Girdi != nil {
		veri, err := io.ReadAll(k.Girdi)
		a.icerik = veri
		return err
	}
	_, err := k.Cikti.Write(a.icerik)
	return err
}

func (a *sahtePanoAraci) koy(veri []byte) {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	a.icerik = veri
}

func (a *sahtePanoAraci) al() string {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	return string(a.icerik)
}

// aktarimIslemleri, uçları geçici bir klasördeki gerçek dosya paketine ve sahte araçlı gerçek
// pano paketine bağlar; kullanıcının İndirilenler klasörüne ve panosuna dokunmaz.
type aktarimIslemleri struct {
	*sahteIslemler
	kok      string
	klasor   *dosya.Klasor
	pano     *pano.Pano
	arac     *sahtePanoAraci
	biletler *sahteBiletler
	// yazildi, her DosyaYaz bittiğinde sonucunu alır; yarıda kesilen yüklemeyi bekleyen testler içindir.
	yazildi chan error
	// kapandi, indirilen dosya kapatılınca kapanır.
	kapandi chan struct{}
}

func yeniAktarim(t *testing.T, secenekler ...dosya.Secenek) *aktarimIslemleri {
	t.Helper()
	kok := filepath.Join(t.TempDir(), "Yaver")
	klasor, err := dosya.Ac(kok, secenekler...)
	if err != nil {
		t.Fatal(err)
	}
	arac := &sahtePanoAraci{}
	return &aktarimIslemleri{
		sahteIslemler: &sahteIslemler{},
		kok:           kok,
		klasor:        klasor,
		pano:          pano.Yeni(pano.CalistiriciIle(arac.calistir), pano.PanoAdi("find")),
		arac:          arac,
		biletler:      &sahteBiletler{},
		yazildi:       make(chan error, 16),
		kapandi:       make(chan struct{}),
	}
}

func (a *aktarimIslemleri) Dosyalar() ([]dosya.Bilgi, error) { return a.klasor.Listele() }

func (a *aktarimIslemleri) DosyaYaz(_, ad string, kaynak io.Reader) (dosya.Bilgi, error) {
	bilgi, err := a.klasor.Yaz(ad, kaynak)
	a.yazildi <- err
	return bilgi, err
}

type kapanisBildiren struct {
	io.ReadCloser
	bir     sync.Once
	kapandi chan struct{}
}

func (k *kapanisBildiren) Close() error {
	k.bir.Do(func() { close(k.kapandi) })
	return k.ReadCloser.Close()
}

func (a *aktarimIslemleri) DosyaAc(_, ad string) (io.ReadCloser, dosya.Bilgi, error) {
	icerik, bilgi, err := a.klasor.Oku(ad)
	if err != nil {
		return nil, dosya.Bilgi{}, err
	}
	return &kapanisBildiren{ReadCloser: icerik, kapandi: a.kapandi}, bilgi, nil
}

func (a *aktarimIslemleri) DosyaBiletiVer(_, ad string) (string, error) {
	if !dosya.AdGecerli(ad) {
		return "", dosya.ErrAdGecersiz
	}
	icerik, _, err := a.klasor.Oku(ad)
	if err != nil {
		return "", err
	}
	_ = icerik.Close()
	return a.biletler.ver(string(gecis.TurDosya), ad), nil
}

func (a *aktarimIslemleri) BiletVer(_ string, tur gecis.Tur) (string, error) {
	return a.biletler.ver(string(tur), ""), nil
}

func (a *aktarimIslemleri) PanoOku(ctx context.Context, _ string) (string, error) {
	return a.pano.Oku(ctx)
}

func (a *aktarimIslemleri) PanoYaz(ctx context.Context, _, metin string) error {
	return a.pano.Yaz(ctx, metin)
}

func (a *aktarimIslemleri) sunucu(sure time.Duration) *http.Server {
	y := testYetkisi()
	y.Bilet = a.biletler
	return YeniSunucu(Secenekler{
		Surum:         "0.9.0",
		Arayuz:        fstest.MapFS{"index.html": {Data: []byte(ornekHTML)}},
		Yetki:         y,
		Islemler:      a,
		Ekran:         &sahteEkran{},
		Terminal:      &sahteTerminal{},
		Kayit:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		AktarimSuresi: sure,
	})
}

func (a *aktarimIslemleri) isleyici() http.Handler { return a.sunucu(0).Handler }

// koy, Mac'te klasöre konmuş bir dosyanın yerini tutar.
func (a *aktarimIslemleri) koy(t *testing.T, ad, icerik string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(a.kok, ad), []byte(icerik), 0o644); err != nil {
		t.Fatal(err)
	}
}

// klasordekiler, geçici yükleme dosyaları dahil klasördeki her şeyin adıdır.
func (a *aktarimIslemleri) klasordekiler(t *testing.T) []string {
	t.Helper()
	girdiler, err := os.ReadDir(a.kok)
	if err != nil {
		t.Fatal(err)
	}
	adlar := make([]string, len(girdiler))
	for i, g := range girdiler {
		adlar[i] = g.Name()
	}
	return adlar
}

func (a *aktarimIslemleri) bosOlmali(t *testing.T) {
	t.Helper()
	if adlar := a.klasordekiler(t); len(adlar) != 0 {
		t.Fatalf("klasörde hiçbir şey kalmamalıydı (geçici dosya dahil): %q", adlar)
	}
}

func yuklemeIstegi(sorgu, govde string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/dosyalar"+sorgu, strings.NewReader(govde))
	taslak := yetkiliIstek(http.MethodPost, "/api/dosyalar")
	r.Host, r.Header = taslak.Host, taslak.Header
	r.Header.Set("Content-Type", "application/octet-stream")
	return r
}

// indirmeIstegi, tarayıcının indirme bağlantısına gidişidir: Origin taşımaz.
func indirmeIstegi(ad, bilet string) *http.Request {
	r := yetkiliIstek(http.MethodGet, "/api/dosyalar/"+url.PathEscape(ad)+"?bilet="+bilet)
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
	return r
}

func (a *aktarimIslemleri) biletAl(t *testing.T, h http.Handler, ad string) string {
	t.Helper()
	govde, _ := json.Marshal(map[string]string{"tur": "dosya", "ad": ad})
	rec := sor(t, h, jsonIstek("/api/bilet", string(govde)))
	var y biletYaniti
	if err := json.Unmarshal(rec.Body.Bytes(), &y); err != nil || rec.Code != http.StatusOK || y.Bilet == "" {
		t.Fatalf("dosya bileti bekleniyordu: %d %s", rec.Code, rec.Body.String())
	}
	return y.Bilet
}

// Uçların hepsi kimlik, cihaz ve Origin denetiminden geçer; reddedilen istek işe ulaşmaz.
func TestDosyaVePanoUclariUcDenetimdenGecer(t *testing.T) {
	uclar := []struct {
		yontem, yol, tur, govde string
	}{
		{http.MethodGet, "/api/dosyalar", "", ""},
		{http.MethodPost, "/api/dosyalar?ad=a.txt", "application/octet-stream", "icerik"},
		{http.MethodGet, "/api/pano", "", ""},
		{http.MethodPost, "/api/pano", "text/plain; charset=utf-8", "metin"},
		{http.MethodPost, "/api/bilet", "application/json", `{"tur":"dosya","ad":"a.txt"}`},
	}
	retler := []struct {
		ad     string
		ayarla func(r *http.Request)
		durum  int
		kod    string
	}{
		{"taninmayan cihaz", func(r *http.Request) { taninmayan(r) }, http.StatusForbidden, "izin-yok"},
		{"cihaz adresi yok", func(r *http.Request) { r.Header.Del("X-Forwarded-For") }, http.StatusForbidden, "izin-yok"},
		{"kimlik yok", func(r *http.Request) { r.Header.Del("Tailscale-User-Login") }, http.StatusForbidden, "izin-yok"},
		{"baska kullanici", func(r *http.Request) { r.Header.Set("Tailscale-User-Login", "baskasi@example.com") }, http.StatusForbidden, "izin-yok"},
		{"yabanci Origin", func(r *http.Request) { r.Header.Set("Origin", "https://kotu.example.com") }, http.StatusForbidden, "izin-yok"},
		{"yabanci siteden", func(r *http.Request) {
			r.Header.Del("Origin")
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}, http.StatusForbidden, "izin-yok"},
		{"kaynagi belirsiz", func(r *http.Request) {
			r.Header.Del("Origin")
			r.Header.Del("Sec-Fetch-Site")
		}, http.StatusForbidden, "izin-yok"},
		{"yabanci Host", func(r *http.Request) { r.Host = "kotu.example.com:7443" }, http.StatusForbidden, "izin-yok"},
		{"Funnel", func(r *http.Request) { r.Header.Set("Tailscale-Funnel-Request", "?1") }, http.StatusForbidden, "izin-yok"},
	}
	for _, u := range uclar {
		for _, ret := range retler {
			t.Run(u.yontem+" "+u.yol+" "+ret.ad, func(t *testing.T) {
				is := &sahteIslemler{}
				r := httptest.NewRequest(u.yontem, u.yol, strings.NewReader(u.govde))
				taslak := yetkiliIstek(u.yontem, u.yol)
				r.Host, r.Header = taslak.Host, taslak.Header
				if u.tur != "" {
					r.Header.Set("Content-Type", u.tur)
				}
				ret.ayarla(r)
				hataDogrula(t, sor(t, uclarSunucusu(is), r), ret.durum, ret.kod, "")
				if is.aktarimCagrisi != 0 || is.biletCihazi != "" {
					t.Fatal("reddedilen istek işe ulaşmamalıydı")
				}
			})
		}
		t.Run(u.yontem+" "+u.yol+" gecerli", func(t *testing.T) {
			is := &sahteIslemler{}
			r := httptest.NewRequest(u.yontem, u.yol, strings.NewReader(u.govde))
			taslak := yetkiliIstek(u.yontem, u.yol)
			r.Host, r.Header = taslak.Host, taslak.Header
			if u.tur != "" {
				r.Header.Set("Content-Type", u.tur)
			}
			if rec := sor(t, uclarSunucusu(is), r); rec.Code/100 != 2 || is.aktarimCagrisi != 1 {
				t.Fatalf("geçerli istek işe bir kez ulaşmalıydı: %d %s (%d)", rec.Code, rec.Body.String(), is.aktarimCagrisi)
			}
		})
	}
}

func TestDosyaListesi(t *testing.T) {
	a := yeniAktarim(t)
	h := a.isleyici()

	rec := sor(t, h, yetkiliIstek(http.MethodGet, "/api/dosyalar"))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"dosyalar":[]}`+"\n" {
		t.Fatalf("boş liste bekleniyordu: %d %s", rec.Code, rec.Body.String())
	}

	a.koy(t, "Türkçe ığüşöç.txt", "12345")
	a.koy(t, ".gizli", "x")
	if err := os.Symlink("/etc/hosts", filepath.Join(a.kok, "bag.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(a.kok, "klasor"), 0o700); err != nil {
		t.Fatal(err)
	}
	rec = sor(t, h, yetkiliIstek(http.MethodGet, "/api/dosyalar"))
	var y struct {
		Dosyalar []struct {
			Ad      string
			Boyut   int64
			Degisim time.Time
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &y); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("liste okunamadı: %d %v", rec.Code, err)
	}
	if len(y.Dosyalar) != 1 || y.Dosyalar[0].Ad != "Türkçe ığüşöç.txt" || y.Dosyalar[0].Boyut != 5 || y.Dosyalar[0].Degisim.IsZero() {
		t.Fatalf("yalnızca düz dosya listelenmeliydi: %s", rec.Body.String())
	}
}

func TestDosyaYukleme(t *testing.T) {
	a := yeniAktarim(t)
	h := a.isleyici()
	yukle := func(ad, govde string) (int, dosya.Bilgi) {
		t.Helper()
		rec := sor(t, h, yuklemeIstegi("?ad="+url.QueryEscape(ad), govde))
		var bilgi dosya.Bilgi
		if rec.Code == http.StatusCreated {
			if err := json.Unmarshal(rec.Body.Bytes(), &bilgi); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Code, bilgi
	}

	if durum, bilgi := yukle("not.txt", "ilk"); durum != http.StatusCreated || bilgi.Ad != "not.txt" || bilgi.Boyut != 3 {
		t.Fatalf("yükleme 201 ile adı ve boyutu dönmeliydi: %d %+v", durum, bilgi)
	}
	// Aynı adın üstüne yazılmaz; dönen ad gösterilecek addır.
	if durum, bilgi := yukle("not.txt", "ikinci"); durum != http.StatusCreated || bilgi.Ad != "not (2).txt" {
		t.Fatalf("çakışmada yeni ad dönmeliydi: %d %+v", durum, bilgi)
	}
	const turkce = "İstanbul’da çekilen 🎬 görüntü.mov"
	if durum, bilgi := yukle(turkce, "video"); durum != http.StatusCreated || bilgi.Ad != turkce {
		t.Fatalf("Türkçe ve emoji içeren ad bozulmamalıydı: %d %+v", durum, bilgi)
	}
	if durum, bilgi := yukle("bos.bin", ""); durum != http.StatusCreated || bilgi.Boyut != 0 {
		t.Fatalf("boş dosya yüklenebilmeliydi: %d %+v", durum, bilgi)
	}
	for ad, beklenen := range map[string]string{"not.txt": "ilk", "not (2).txt": "ikinci", turkce: "video", "bos.bin": ""} {
		if veri, err := os.ReadFile(filepath.Join(a.kok, ad)); err != nil || string(veri) != beklenen {
			t.Fatalf("%q içeriği %q olmalıydı: %q %v", ad, beklenen, veri, err)
		}
	}
}

func TestDosyaYuklemeReddi(t *testing.T) {
	uzun := strings.Repeat("a", 256)
	ornekler := []struct {
		ad, sorgu, tur string
		durum          int
		kod            string
	}{
		{"ad yok", "", "", http.StatusBadRequest, "ad-gecersiz"},
		{"bos ad", "?ad=", "", http.StatusBadRequest, "ad-gecersiz"},
		{"iki ad", "?ad=a.txt&ad=b.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"ust klasor", "?ad=../a.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"yuzde kodlu ust klasor", "?ad=..%2fa.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"cift kodlu ust klasor cozulmez", "?ad=ust..%252fa.txt", "", http.StatusCreated, ""},
		{"yalnizca iki nokta", "?ad=..", "", http.StatusBadRequest, "ad-gecersiz"},
		{"tam yol", "?ad=%2Ftmp%2Fa.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"ters bolu", "?ad=..%5Ca.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"NUL", "?ad=a%00.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"satir sonu", "?ad=a%0d%0a.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"cok uzun", "?ad=" + uzun, "", http.StatusBadRequest, "ad-gecersiz"},
		{"noktayla baslayan", "?ad=.bashrc", "", http.StatusBadRequest, "ad-gecersiz"},
		{"gecici dosya adi", "?ad=.yaver-yukleme-00000000000000000000000000000000", "", http.StatusBadRequest, "ad-gecersiz"},
		{"gecersiz UTF-8", "?ad=a%ff.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"bozuk yuzde kodu", "?ad=a%zz.txt", "", http.StatusBadRequest, "ad-gecersiz"},
		{"form govdesi", "?ad=a.txt", "multipart/form-data; boundary=x", http.StatusBadRequest, "istek-gecersiz"},
		{"JSON govdesi", "?ad=a.txt", "application/json", http.StatusBadRequest, "istek-gecersiz"},
		{"tur yok", "?ad=a.txt", "-", http.StatusBadRequest, "istek-gecersiz"},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			a := yeniAktarim(t)
			r := yuklemeIstegi(o.sorgu, "icerik")
			switch o.tur {
			case "":
			case "-":
				r.Header.Del("Content-Type")
			default:
				r.Header.Set("Content-Type", o.tur)
			}
			rec := sor(t, a.isleyici(), r)
			if o.kod == "" {
				// Sorgu bir kez çözülür; kalan "%2f" düz yazıdır ve dosya klasörün içinde kalır.
				if adlar := a.klasordekiler(t); rec.Code != o.durum || len(adlar) != 1 || adlar[0] != "ust..%2fa.txt" {
					t.Fatalf("dosya klasörün içine yazılmalıydı: %d %q", rec.Code, adlar)
				}
				return
			}
			hataDogrula(t, rec, o.durum, o.kod, "")
			a.bosOlmali(t)
			if _, err := os.Stat(filepath.Join(filepath.Dir(a.kok), "a.txt")); err == nil {
				t.Fatal("klasörün dışına yazıldı")
			}
		})
	}
}

func TestDosyaYuklemeSiniri(t *testing.T) {
	a := yeniAktarim(t, dosya.SinirIle(10))
	h := a.isleyici()

	if rec := sor(t, h, yuklemeIstegi("?ad=tam.bin", "0123456789")); rec.Code != http.StatusCreated {
		t.Fatalf("sınır kadar dosya yüklenebilmeliydi: %d", rec.Code)
	}
	hataDogrula(t, sor(t, h, yuklemeIstegi("?ad=fazla.bin", "0123456789A")), http.StatusRequestEntityTooLarge, "cok-buyuk", "2 GB")
	// Boyutunu bildirmeyen (parçalı) gövde de okunan bayta göre kesilir.
	parcali := yuklemeIstegi("?ad=parcali.bin", "")
	parcali.Body, parcali.ContentLength = io.NopCloser(strings.NewReader(strings.Repeat("x", 4096))), -1
	hataDogrula(t, sor(t, h, parcali), http.StatusRequestEntityTooLarge, "cok-buyuk", "")
	if adlar := a.klasordekiler(t); len(adlar) != 1 || adlar[0] != "tam.bin" {
		t.Fatalf("sınırı aşan yükleme iz bırakmamalıydı: %q", adlar)
	}

	// Paketin sınırını aşan boyut bildiren istek, gövdesi okunmadan reddedilir.
	bildiren := yuklemeIstegi("?ad=dev.bin", "kisa")
	bildiren.ContentLength = dosya.AzamiBoyut + 1
	okundu := &okumaSayan{Reader: strings.NewReader("kisa")}
	bildiren.Body = io.NopCloser(okundu)
	hataDogrula(t, sor(t, yeniAktarim(t).isleyici(), bildiren), http.StatusRequestEntityTooLarge, "cok-buyuk", "")
	if okundu.sayi != 0 {
		t.Fatal("2 GB'ı aşacağını bildiren gövde okunmamalıydı")
	}
}

type okumaSayan struct {
	io.Reader
	sayi int
}

func (o *okumaSayan) Read(p []byte) (int, error) {
	o.sayi++
	return o.Reader.Read(p)
}

// hamYukleme, gerçek sunucuya elle yazılmış bir yükleme isteği yollar ve bağlantıyı döndürür.
func hamYukleme(t *testing.T, adres, baslikEki, govde string) net.Conn {
	t.Helper()
	baglanti, err := net.Dial("tcp", adres)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = baglanti.Close() })
	istek := "POST /api/dosyalar?ad=yarim.bin HTTP/1.1\r\n" +
		"Host: " + testHost + "\r\n" +
		"X-Forwarded-Host: " + testHost + "\r\n" +
		"Tailscale-User-Login: " + testSahip + "\r\n" +
		"Origin: https://" + testHost + "\r\n" +
		"X-Forwarded-For: " + testAdres + "\r\n" +
		"Content-Type: application/octet-stream\r\n" +
		baslikEki + "\r\n" + govde
	if _, err := io.WriteString(baglanti, istek); err != nil {
		t.Fatal(err)
	}
	return baglanti
}

func (a *aktarimIslemleri) gercekSunucu(t *testing.T, sure time.Duration) string {
	t.Helper()
	dinleyici, err := Dinle(0)
	if err != nil {
		t.Fatal(err)
	}
	sunucu := a.sunucu(sure)
	go func() { _ = sunucu.Serve(dinleyici) }()
	t.Cleanup(func() { _ = sunucu.Close() })
	return dinleyici.Addr().String()
}

func (a *aktarimIslemleri) yazmaSonucu(t *testing.T) error {
	t.Helper()
	select {
	case err := <-a.yazildi:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("yükleme bitmedi")
		return nil
	}
}

// Yarıda kesilen ya da boyutu hakkında yalan söyleyen yükleme yarım dosya ve geçici dosya bırakmaz.
func TestDosyaYuklemeYaridaKesilirse(t *testing.T) {
	t.Run("baglanti kopar", func(t *testing.T) {
		a := yeniAktarim(t)
		baglanti := hamYukleme(t, a.gercekSunucu(t, 0), "Content-Length: 100\r\n", "0123456789")
		_ = baglanti.Close()
		if err := a.yazmaSonucu(t); !errors.Is(err, dosya.ErrKaynak) {
			t.Fatalf("kaynak hatası bekleniyordu: %v", err)
		}
		a.bosOlmali(t)
	})

	t.Run("bildirilenden az govde yollayip yazmayi kapatir", func(t *testing.T) {
		a := yeniAktarim(t)
		baglanti := hamYukleme(t, a.gercekSunucu(t, 0), "Content-Length: 100\r\n", "0123456789")
		if err := baglanti.(*net.TCPConn).CloseWrite(); err != nil {
			t.Fatal(err)
		}
		if err := a.yazmaSonucu(t); !errors.Is(err, dosya.ErrKaynak) {
			t.Fatalf("kaynak hatası bekleniyordu: %v", err)
		}
		a.bosOlmali(t)
		yanit, err := http.ReadResponse(bufio.NewReader(baglanti), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer yanit.Body.Close()
		var y hataYaniti
		if err := json.NewDecoder(yanit.Body).Decode(&y); err != nil || yanit.StatusCode != http.StatusBadRequest || y.Hata != "yukleme-kesildi" {
			t.Fatalf("400 yukleme-kesildi bekleniyordu: %d %+v %v", yanit.StatusCode, y, err)
		}
	})

	t.Run("govde ilerlemezse sure dolar", func(t *testing.T) {
		a := yeniAktarim(t)
		baglanti := hamYukleme(t, a.gercekSunucu(t, 50*time.Millisecond), "Content-Length: 100\r\n", "0123456789")
		if err := a.yazmaSonucu(t); !errors.Is(err, dosya.ErrKaynak) || !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("okuma süresi dolmalıydı: %v", err)
		}
		a.bosOlmali(t)
		_ = baglanti.Close()
	})

	t.Run("ilerleyen yavas govde sureye takilmaz", func(t *testing.T) {
		a := yeniAktarim(t)
		// Toplam süre okuma süresinden uzundur; süre her parçada yenilenmeseydi kesilirdi.
		// Aralık sürenin beşte biridir; yavaş bir koşucuda da süreye takılmaz.
		baglanti := hamYukleme(t, a.gercekSunucu(t, time.Second), "Content-Length: 6\r\n", "")
		for range 6 {
			time.Sleep(200 * time.Millisecond)
			if _, err := io.WriteString(baglanti, "x"); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.yazmaSonucu(t); err != nil {
			t.Fatalf("yavaş ama ilerleyen yükleme bitmeliydi: %v", err)
		}
		if veri, err := os.ReadFile(filepath.Join(a.kok, "yarim.bin")); err != nil || string(veri) != "xxxxxx" {
			t.Fatalf("dosya eksiksiz yazılmalıydı: %q %v", veri, err)
		}
	})

	t.Run("bildirilenden fazla govde", func(t *testing.T) {
		a := yeniAktarim(t)
		baglanti := hamYukleme(t, a.gercekSunucu(t, 0), "Content-Length: 5\r\n", "0123456789")
		if err := a.yazmaSonucu(t); err != nil {
			t.Fatal(err)
		}
		yanit, err := http.ReadResponse(bufio.NewReader(baglanti), nil)
		if err != nil || yanit.StatusCode != http.StatusCreated {
			t.Fatalf("201 bekleniyordu: %v %v", yanit, err)
		}
		_ = yanit.Body.Close()
		// Fazlası dosyaya girmez; sunucu onu ayrı (ve bozuk) bir istek sayar.
		if veri, err := os.ReadFile(filepath.Join(a.kok, "yarim.bin")); err != nil || string(veri) != "01234" {
			t.Fatalf("yalnızca bildirilen kadar bayt yazılmalıydı: %q %v", veri, err)
		}
		if adlar := a.klasordekiler(t); len(adlar) != 1 {
			t.Fatalf("tek dosya bekleniyordu: %q", adlar)
		}
	})
}

func TestDosyaIndirme(t *testing.T) {
	a := yeniAktarim(t)
	h := a.isleyici()
	const ad = "Türkçe “rapor” 🎬.html"
	const icerik = "<!doctype html><script>alert(1)</script>"
	a.koy(t, ad, icerik)

	bilet := a.biletAl(t, h, ad)
	rec := sor(t, h, indirmeIstegi(ad, bilet))
	if rec.Code != http.StatusOK || rec.Body.String() != icerik {
		t.Fatalf("dosya inmeliydi: %d %q", rec.Code, rec.Body.String())
	}
	indirmeBasliklariniDogrula(t, rec.Header(), ad, len(icerik))
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("gezinmeyle inen dosya CORS başlığı taşımamalıydı")
	}

	// Tek kullanımlık: aynı adres ikinci kez açılmaz.
	hataDogrula(t, sor(t, h, indirmeIstegi(ad, bilet)), http.StatusForbidden, "izin-yok", "")
}

func indirmeBasliklariniDogrula(t *testing.T, h http.Header, ad string, boyut int) {
	t.Helper()
	if tur := h.Get("Content-Type"); tur != "application/octet-stream" {
		t.Errorf("dosya türü ne olursa olsun application/octet-stream olmalıydı: %q", tur)
	}
	if h.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("X-Content-Type-Options: nosniff yok")
	}
	duzen, parametreler, err := mime.ParseMediaType(h.Get("Content-Disposition"))
	if err != nil || duzen != "attachment" || parametreler["filename"] != ad {
		t.Errorf("Content-Disposition attachment olmalı ve adı taşımalıydı: %q (%v)", h.Get("Content-Disposition"), err)
	}
	if csp := h.Get("Content-Security-Policy"); csp != "default-src 'none'; sandbox" {
		t.Errorf("indirme CSP'si hiçbir şeye izin vermemeliydi: %q", csp)
	}
	if h.Get("Content-Length") != fmt.Sprint(boyut) {
		t.Errorf("Content-Length %d olmalıydı: %q", boyut, h.Get("Content-Length"))
	}
	if h.Get("Cache-Control") != "no-store" {
		t.Errorf("indirilen dosya saklanmamalıydı: %q", h.Get("Cache-Control"))
	}
}

// İşleyici, zincirin koyduğu başlıklara güvenmeden de "indir, açma" der.
func TestDosyaIndirIsleyicisiKendiBasliklariniKoyar(t *testing.T) {
	a := yeniAktarim(t)
	a.koy(t, "sayfa.svg", "<svg onload=alert(1)>")
	r := httptest.NewRequest(http.MethodGet, "/api/dosyalar/sayfa.svg", nil)
	r.SetPathValue("ad", "sayfa.svg")
	rec := httptest.NewRecorder()
	dosyaIndirSun(a, time.Second)(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("200 bekleniyordu: %d", rec.Code)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Fatalf("işleyici indirme başlıklarını kendisi koymalıydı: %v", h)
	}
}

func TestDosyaIndirmeReddi(t *testing.T) {
	const ad, obur = "rapor.pdf", "gizli.pdf"
	kur := func(t *testing.T) (*aktarimIslemleri, http.Handler, string) {
		a := yeniAktarim(t)
		a.koy(t, ad, "rapor")
		a.koy(t, obur, "gizli")
		h := a.isleyici()
		return a, h, a.biletAl(t, h, ad)
	}
	indirilebilir := func(t *testing.T, a *aktarimIslemleri, h http.Handler, bilet string, beklenen bool) {
		t.Helper()
		rec := sor(t, h, indirmeIstegi(ad, bilet))
		if (rec.Code == http.StatusOK) != beklenen {
			t.Fatalf("bilet sonradan geçmeli mi: %v, alınan %d", beklenen, rec.Code)
		}
	}
	reddedilmeli := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		hataDogrula(t, rec, http.StatusForbidden, "izin-yok", "")
		if strings.Contains(rec.Body.String(), "rapor") || strings.Contains(rec.Body.String(), "gizli") || rec.Header().Get("Content-Disposition") != "" {
			t.Fatalf("ret yanıtı dosyadan bir şey taşımamalıydı: %s", rec.Body.String())
		}
	}

	t.Run("biletsiz", func(t *testing.T) {
		a, h, bilet := kur(t)
		r := yetkiliIstek(http.MethodGet, "/api/dosyalar/"+ad)
		reddedilmeli(t, sor(t, h, r))
		indirilebilir(t, a, h, bilet, true)
	})
	t.Run("baska ada bagli biletle", func(t *testing.T) {
		a, h, bilet := kur(t)
		reddedilmeli(t, sor(t, h, indirmeIstegi(obur, bilet)))
		// Bilet denetimine ulaşan yanlış deneme bileti harcar.
		indirilebilir(t, a, h, bilet, false)
	})
	t.Run("ekran biletiyle", func(t *testing.T) {
		a, h, bilet := kur(t)
		reddedilmeli(t, sor(t, h, indirmeIstegi(ad, a.biletler.ver("ekran", ""))))
		reddedilmeli(t, sor(t, h, indirmeIstegi(ad, a.biletler.ver("terminal", ""))))
		indirilebilir(t, a, h, bilet, true)
	})
	for _, yontem := range []string{http.MethodPost, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		t.Run(yontem, func(t *testing.T) {
			a, h, bilet := kur(t)
			r := indirmeIstegi(ad, bilet)
			r.Method = yontem
			r.Header.Set("Origin", "https://"+testHost)
			rec := sor(t, h, r)
			if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "rapor\n") {
				t.Fatalf("%s reddedilmeliydi: %d", yontem, rec.Code)
			}
			indirilebilir(t, a, h, bilet, true)
		})
	}
	basliklar := []struct{ ad, baslik, deger string }{
		{"yabanci Origin", "Origin", "https://kotu.example.com"},
		{"yabanci siteden gezinme", "Sec-Fetch-Site", "cross-site"},
		{"resim olarak gomme", "Sec-Fetch-Dest", "image"},
		{"betik olarak gomme", "Sec-Fetch-Dest", "script"},
		{"cerceve olarak gomme", "Sec-Fetch-Dest", "iframe"},
		{"stil olarak gomme", "Sec-Fetch-Dest", "style"},
		{"video olarak gomme", "Sec-Fetch-Dest", "video"},
		{"baska kullanici", "Tailscale-User-Login", "baskasi@example.com"},
		{"yabanci X-Forwarded-Host", "X-Forwarded-Host", "kotu.example.com:7443"},
	}
	for _, b := range basliklar {
		t.Run(b.ad, func(t *testing.T) {
			a, h, bilet := kur(t)
			r := indirmeIstegi(ad, bilet)
			r.Header.Set(b.baslik, b.deger)
			reddedilmeli(t, sor(t, h, r))
			// Bilet denetiminden önce reddedilen istek bileti harcamaz.
			if !a.biletler.duruyor(bilet) {
				t.Fatal("bilet harcanmamalıydı")
			}
			indirilebilir(t, a, h, bilet, true)
		})
	}
	t.Run("yabanci Host", func(t *testing.T) {
		a, h, bilet := kur(t)
		r := indirmeIstegi(ad, bilet)
		r.Host = "kotu.example.com:7443"
		reddedilmeli(t, sor(t, h, r))
		indirilebilir(t, a, h, bilet, true)
	})
	for _, yol := range []string{
		"/api/dosyalar/../dosyalar/" + ad, "/api/dosyalar/..%2f" + ad, "/api/dosyalar/%2e%2e", "/api/dosyalar/" + ad + "%00",
		"/api/dosyalar/", "/api/dosyalar/" + strings.Repeat("a", 256), "/api/dosyalar/a%0d%0ab",
	} {
		t.Run("yol "+yol, func(t *testing.T) {
			a, h, bilet := kur(t)
			r := indirmeIstegi(ad, bilet)
			hedef, err := url.Parse(yol + "?bilet=" + bilet)
			if err != nil {
				t.Fatal(err)
			}
			r.URL, r.RequestURI = hedef, hedef.RequestURI()
			rec := sor(t, h, r)
			if rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized {
				t.Fatalf("yol reddedilmeliydi: %d %s", rec.Code, rec.Body.String())
			}
			indirilebilir(t, a, h, bilet, true)
		})
	}
}

// Sembolik bağ, klasör ve gizli dosya için bilet verilmez; bilet bir biçimde elde edilse de uç
// bağın gösterdiği dosyayı vermez.
func TestDosyaIndirmeYalnizcaDuzDosya(t *testing.T) {
	a := yeniAktarim(t)
	h := a.isleyici()
	disarisi := filepath.Join(t.TempDir(), "sir.txt")
	if err := os.WriteFile(disarisi, []byte("klasorun-disindaki-sir"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(disarisi, filepath.Join(a.kok, "bag.txt")); err != nil {
		t.Fatal(err)
	}
	a.koy(t, "ic.txt", "icerideki")
	if err := os.Symlink("ic.txt", filepath.Join(a.kok, "ic-bag.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(a.kok, "klasor"), 0o700); err != nil {
		t.Fatal(err)
	}

	biletIste := func(ad string) *httptest.ResponseRecorder {
		govde, _ := json.Marshal(map[string]string{"tur": "dosya", "ad": ad})
		return sor(t, h, jsonIstek("/api/bilet", string(govde)))
	}
	for _, ad := range []string{"bag.txt", "ic-bag.txt", "klasor", "yok.txt"} {
		hataDogrula(t, biletIste(ad), http.StatusNotFound, "dosya-yok", "")
		rec := sor(t, h, indirmeIstegi(ad, a.biletler.ver("dosya", ad)))
		hataDogrula(t, rec, http.StatusNotFound, "dosya-yok", "")
		if strings.Contains(rec.Body.String(), "sir") || strings.Contains(rec.Body.String(), "icerideki") {
			t.Fatalf("%q bağın gösterdiği içeriği vermemeliydi", ad)
		}
	}
	for _, ad := range []string{"", "../ic.txt", ".gizli", "a/b", "a\x00b", strings.Repeat("a", 256)} {
		hataDogrula(t, biletIste(ad), http.StatusBadRequest, "ad-gecersiz", "")
	}
	// Zincirin kabul edip dosya paketinin etmediği ad, bileti olsa da işleyicide durur.
	hataDogrula(t, sor(t, h, indirmeIstegi(".gizli", a.biletler.ver("dosya", ".gizli"))), http.StatusBadRequest, "ad-gecersiz", "")

	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"dosya"}`)), http.StatusBadRequest, "istek-gecersiz", "")
	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"ekran","ad":"ic.txt"}`)), http.StatusBadRequest, "istek-gecersiz", "")
	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"dosya","ad":7}`)), http.StatusBadRequest, "istek-gecersiz", "")
}

// Okumayı bırakan telefon dosyayı ve bağlantıyı açık tutamaz.
func TestDosyaIndirmeOkumayanIstemciyiBirakir(t *testing.T) {
	a := yeniAktarim(t)
	// İçi boş (seyrek) dosya: soket tamponlarını dolduracak kadar büyük ama diske yazılmaz.
	f, err := os.Create(filepath.Join(a.kok, "buyuk.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(256 << 20); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	adres := a.gercekSunucu(t, 100*time.Millisecond)

	baglanti, err := net.Dial("tcp", adres)
	if err != nil {
		t.Fatal(err)
	}
	defer baglanti.Close()
	istek := "GET /api/dosyalar/buyuk.bin?bilet=" + a.biletler.ver("dosya", "buyuk.bin") + " HTTP/1.1\r\n" +
		"Host: " + testHost + "\r\nX-Forwarded-Host: " + testHost + "\r\nX-Forwarded-For: " + testAdres + "\r\nTailscale-User-Login: " + testSahip + "\r\n\r\n"
	if _, err := io.WriteString(baglanti, istek); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.kapandi:
	case <-time.After(10 * time.Second):
		t.Fatal("okumayan istemcinin dosyası kapatılmalıydı")
	}
}

func TestEkBasligi(t *testing.T) {
	adlar := []string{
		"rapor.pdf",
		"Türkçe ığüşöç İĞÜŞÖÇ.txt",
		"🎬 film (2).mov",
		`tirnak"li.txt`,
		`ters\bolu.txt`,
		"noktali;virgul=esit.txt",
		"yuzde%20kodlu.txt",
		"satir\r\nX-Eklenen: 1.txt",
		"tek'tirnak*yildiz.txt",
		"sekme\tvar.txt",
	}
	for _, ad := range adlar {
		deger := ekBasligi(ad)
		if strings.ContainsAny(deger, "\r\n") || strings.Count(deger, `"`) != 2 || strings.Contains(deger, `\`) || strings.Count(deger, ";") != 2 {
			t.Errorf("%q başlığı bölebilecek karakter taşıyor: %q", ad, deger)
		}
		for i := 0; i < len(deger); i++ {
			if deger[i] < 0x20 || deger[i] > 0x7E {
				t.Errorf("%q için başlık yalnızca yazdırılabilir ASCII olmalıydı: %q", ad, deger)
				break
			}
		}
		duzen, parametreler, err := mime.ParseMediaType(deger)
		if err != nil || duzen != "attachment" || parametreler["filename"] != ad {
			t.Errorf("%q başlıktan geri okunamadı: %q → %q (%v)", ad, deger, parametreler["filename"], err)
		}
	}
	if deger := ekBasligi("Türkçe.txt"); deger != `attachment; filename="T_rk_e.txt"; filename*=UTF-8''T%C3%BCrk%C3%A7e.txt` {
		t.Errorf("beklenmeyen başlık: %q", deger)
	}
}

func TestDosyaHataEslemesi(t *testing.T) {
	ornekler := []struct {
		hata  error
		yazma bool
		durum int
		kod   string
	}{
		{dosya.ErrAdGecersiz, true, http.StatusBadRequest, "ad-gecersiz"},
		{dosya.ErrYok, false, http.StatusNotFound, "dosya-yok"},
		{dosya.ErrDuzDosyaDegil, false, http.StatusNotFound, "dosya-yok"},
		{dosya.ErrCokBuyuk, true, http.StatusRequestEntityTooLarge, "cok-buyuk"},
		{dosya.ErrKokGecersiz, false, http.StatusServiceUnavailable, "klasor-acilamadi"},
		{fmt.Errorf("%w: %w", dosya.ErrKokGecersiz, syscall.EPERM), true, http.StatusServiceUnavailable, "klasor-acilamadi"},
		{fmt.Errorf("%w: %w", dosya.ErrKaynak, io.ErrUnexpectedEOF), true, http.StatusBadRequest, "yukleme-kesildi"},
		{fmt.Errorf("geçici dosya yazılamadı: %w", syscall.ENOSPC), true, http.StatusInsufficientStorage, "disk-dolu"},
		{errors.New("beklenmeyen"), true, http.StatusInternalServerError, "dosya-yazilamadi"},
		{errors.New("beklenmeyen"), false, http.StatusInternalServerError, "dosya-okunamadi"},
	}
	for _, o := range ornekler {
		rec := httptest.NewRecorder()
		dosyaHatasiYaz(rec, o.hata, o.yazma)
		hataDogrula(t, rec, o.durum, o.kod, "")
		if strings.Contains(rec.Body.String(), "beklenmeyen") {
			t.Fatal("iç hata metni yanıta girmemeliydi")
		}
	}

	// Uçlar hatayı işten olduğu gibi alır.
	is := &sahteIslemler{hata: dosya.ErrKokGecersiz}
	h := uclarSunucusu(is)
	hataDogrula(t, sor(t, h, yetkiliIstek(http.MethodGet, "/api/dosyalar")), http.StatusServiceUnavailable, "klasor-acilamadi", "İndirilenler")
	hataDogrula(t, sor(t, h, yuklemeIstegi("?ad=a.txt", "x")), http.StatusServiceUnavailable, "klasor-acilamadi", "")
	hataDogrula(t, sor(t, h, jsonIstek("/api/bilet", `{"tur":"dosya","ad":"a.txt"}`)), http.StatusServiceUnavailable, "klasor-acilamadi", "")
}

// Yükleyen cihaz işe bildirilir; indiren cihaz biletin cihazıdır.
func TestDosyaIsleriCihaziBilir(t *testing.T) {
	is := &cihazYazan{sahteIslemler: &sahteIslemler{}}
	biletler := &sahteBiletler{}
	y := testYetkisi()
	y.Bilet = biletler
	h := testSunucusu(y, is).Handler
	sor(t, h, yuklemeIstegi("?ad=a.txt", "x"))
	sor(t, h, indirmeIstegi("a.txt", biletler.ver("dosya", "a.txt")))
	if !bytes.Equal([]byte(strings.Join(is.cagrilar, ",")), []byte("yaz "+testCihazID+" a.txt,ac "+testCihazID+" a.txt")) {
		t.Fatalf("işler cihazı ve adı almalıydı: %q", is.cagrilar)
	}
}

type cihazYazan struct {
	*sahteIslemler
	cagrilar []string
}

func (c *cihazYazan) DosyaYaz(cihazID, ad string, kaynak io.Reader) (dosya.Bilgi, error) {
	c.cagrilar = append(c.cagrilar, "yaz "+cihazID+" "+ad)
	return c.sahteIslemler.DosyaYaz(cihazID, ad, kaynak)
}

func (c *cihazYazan) DosyaAc(cihazID, ad string) (io.ReadCloser, dosya.Bilgi, error) {
	c.cagrilar = append(c.cagrilar, "ac "+cihazID+" "+ad)
	return c.sahteIslemler.DosyaAc(cihazID, ad)
}

// Geçersiz adla ya da türle gelen yükleme işe hiç ulaşmaz: gövdesi okunmaz, ortak klasör
// açılmaz (macOS izin sormaz).
func TestGecersizYuklemeIseUlasmaz(t *testing.T) {
	for _, sorgu := range []string{"", "?ad=", "?ad=../a.txt", "?ad=..%2fa.txt", "?ad=.gizli", "?ad=a%00b", "?ad=a.txt&ad=b.txt"} {
		is := &sahteIslemler{}
		govde := &okumaSayan{Reader: strings.NewReader("icerik")}
		r := yuklemeIstegi(sorgu, "")
		r.Body, r.ContentLength = io.NopCloser(govde), 6
		hataDogrula(t, sor(t, uclarSunucusu(is), r), http.StatusBadRequest, "ad-gecersiz", "")
		if is.aktarimCagrisi != 0 || govde.sayi != 0 {
			t.Fatalf("%q: iş çağrılmamalı ve gövde okunmamalıydı (%d çağrı, %d okuma)", sorgu, is.aktarimCagrisi, govde.sayi)
		}
	}
	is := &sahteIslemler{}
	r := yuklemeIstegi("?ad=a.txt", "icerik")
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	hataDogrula(t, sor(t, uclarSunucusu(is), r), http.StatusBadRequest, "istek-gecersiz", "")
	if is.aktarimCagrisi != 0 {
		t.Fatal("yanlış türdeki yükleme işe ulaşmamalıydı")
	}
}
