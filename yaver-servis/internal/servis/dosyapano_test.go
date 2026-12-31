package servis

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
)

// bellekPano, Mac'in panosunun yerini tutar; testler gerçek panoya dokunmaz.
type bellekPano struct {
	metin string
	hata  error
	yok   bool
}

func (p *bellekPano) Oku(context.Context) (string, error) { return p.metin, p.hata }

func (p *bellekPano) Yaz(_ context.Context, metin string) error {
	if p.hata == nil {
		p.metin = metin
	}
	return p.hata
}

func (p *bellekPano) Kullanilabilir() bool { return !p.yok }

// aktarimDuzenegi, ortak klasörü geçici bir yerde ve panosu bellekte olan, erişimi açık ve bir
// telefonu tanıyan servis verir.
func aktarimDuzenegi(t *testing.T, p Pano) (d *duzenek, kok, cihazID string) {
	t.Helper()
	kok = filepath.Join(t.TempDir(), "Yaver")
	d = kur(t, yeniTailnet(), t.TempDir(), nil, func(s *Secenekler) {
		s.DosyaKok = kok
		if p != nil {
			s.Pano = p
		}
	})
	d.srv.Baslat(testPort)
	d.bekle(satirKapali, satirKimseYok)
	d.erisimiAc()
	return d, kok, d.tani(telefonAdresi)
}

// Kayda olay, bayt sayısı ve telefon girer; dosya adı, dosya içeriği ve pano metni girmez.
func TestAktarimKaydindaAdVeMetinYok(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			dosyaAdi = "maas-bordrosu-ozel.pdf"
			icerik   = "dosyanin-gizli-icerigi"
			giden    = "telefondan-giden-parola-metni"
			gelen    = "mactan-gelen-parola-metni"
		)
		p := &bellekPano{}
		d, _, cihazID := aktarimDuzenegi(t, p)
		ctx := context.Background()

		bilgi, err := d.srv.DosyaYaz(cihazID, dosyaAdi, strings.NewReader(icerik))
		if err != nil || bilgi.Ad != dosyaAdi {
			t.Fatalf("dosya yazılmalıydı: %+v %v", bilgi, err)
		}
		akis, _, err := d.srv.DosyaAc(cihazID, dosyaAdi)
		if err != nil {
			t.Fatal(err)
		}
		// Yarıda bırakılan indirme, gerçekten okunan bayt kadar kayda geçer.
		if _, err := io.CopyN(io.Discard, akis, 7); err != nil {
			t.Fatal(err)
		}
		_ = akis.Close()
		_ = akis.Close()
		if err := d.srv.PanoYaz(ctx, cihazID, giden); err != nil {
			t.Fatal(err)
		}
		p.metin = gelen
		if metin, err := d.srv.PanoOku(ctx, cihazID); err != nil || metin != gelen {
			t.Fatalf("pano okunmalıydı: %q %v", metin, err)
		}

		// Başarısız işler de ad ve metin sızdırmaz.
		if _, _, err := d.srv.DosyaAc(cihazID, "olmayan-"+dosyaAdi); !errors.Is(err, dosya.ErrYok) {
			t.Fatalf("ErrYok bekleniyordu: %v", err)
		}
		if _, err := d.srv.DosyaYaz(cihazID, "../"+dosyaAdi, strings.NewReader(icerik)); !errors.Is(err, dosya.ErrAdGecersiz) {
			t.Fatalf("ErrAdGecersiz bekleniyordu: %v", err)
		}
		if _, err := d.srv.DosyaYaz(cihazID, "kesik-"+dosyaAdi, iotest.ErrReader(errors.New("bağlantı koptu"))); !errors.Is(err, dosya.ErrKaynak) {
			t.Fatalf("ErrKaynak bekleniyordu: %v", err)
		}
		if _, err := d.srv.DosyaBiletiVer(cihazID, "olmayan-"+dosyaAdi); !errors.Is(err, dosya.ErrYok) {
			t.Fatalf("ErrYok bekleniyordu: %v", err)
		}
		p.hata = errors.New("araç çöktü")
		if err := d.srv.PanoYaz(ctx, cihazID, giden); err == nil {
			t.Fatal("pano hatası dönmeliydi")
		}
		if _, err := d.srv.PanoOku(ctx, cihazID); err == nil {
			t.Fatal("pano hatası dönmeliydi")
		}
		p.hata = pano.ErrBos
		if _, err := d.srv.PanoOku(ctx, cihazID); !errors.Is(err, pano.ErrBos) {
			t.Fatalf("ErrBos bekleniyordu: %v", err)
		}

		d.al()
		metin := d.kayitMetni()
		cihaz := " cihaz=ornek-telefon cihazId=" + cihazID
		for _, satir := range []string{
			"olay=dosya-yuklendi bayt=22" + cihaz,
			"olay=dosya-indirildi bayt=7" + cihaz,
			"olay=pano-yazildi bayt=29" + cihaz,
			"olay=pano-okundu bayt=25" + cihaz,
			"nerede=pano-yaz",
			"nerede=pano-oku",
		} {
			if strings.Count(metin, satir) != 1 {
				t.Errorf("kayıtta %q bir kez geçmeliydi:\n%s", satir, metin)
			}
		}
		for _, yasak := range []string{dosyaAdi, "bordro", icerik, giden, gelen, "parola"} {
			if strings.Contains(metin, yasak) {
				t.Errorf("kayıtta %q geçmemeliydi:\n%s", yasak, metin)
			}
		}
		// Yanıtta görülen olağan nedenler kaydı doldurmaz.
		for _, olagan := range []string{"nerede=dosya-ac", "nerede=dosya-yaz", "nerede=dosya-bilet"} {
			if strings.Contains(metin, olagan) {
				t.Errorf("olağan ret kayda geçmemeliydi (%s):\n%s", olagan, metin)
			}
		}
	})
}

// Ortak klasöre servis açılırken dokunulmaz; macOS izni ancak kullanıcı dosyalara bakınca sorar.
func TestOrtakKlasorIlkKullanimdaAcilir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, kok, cihazID := aktarimDuzenegi(t, nil)
		if _, err := os.Lstat(kok); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("klasör ilk kullanımdan önce açılmamalıydı: %v", err)
		}
		if !d.srv.DosyaVar() {
			t.Fatal("klasöre dokunulmadan dosya özelliği açık görünmeliydi")
		}
		if _, err := os.Lstat(kok); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("DosyaVar klasörü açmamalıydı")
		}

		// Klasörün yerinde bir dosya varsa açılamaz; düzelince sıradaki istek açar.
		if err := os.WriteFile(kok, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := d.srv.Dosyalar(); !errors.Is(err, dosya.ErrKokGecersiz) {
			t.Fatalf("ErrKokGecersiz bekleniyordu: %v", err)
		}
		if _, err := d.srv.DosyaYaz(cihazID, "a.txt", strings.NewReader("x")); !errors.Is(err, dosya.ErrKokGecersiz) {
			t.Fatalf("ErrKokGecersiz bekleniyordu: %v", err)
		}
		if d.srv.DosyaVar() {
			t.Fatal("açılamayan klasörle dosya özelliği kapalı görünmeliydi")
		}
		if err := os.Remove(kok); err != nil {
			t.Fatal(err)
		}
		if liste, err := d.srv.Dosyalar(); err != nil || len(liste) != 0 {
			t.Fatalf("klasör açılmalıydı: %v %v", liste, err)
		}
		if bilgi, err := os.Lstat(kok); err != nil || !bilgi.IsDir() || !d.srv.DosyaVar() {
			t.Fatalf("klasör oluşmalı ve özellik açılmalıydı: %v", err)
		}

		// Klasör sonradan silinirse sıradaki iş onu yeniden oluşturur.
		if err := os.RemoveAll(kok); err != nil {
			t.Fatal(err)
		}
		if _, err := d.srv.DosyaYaz(cihazID, "a.txt", strings.NewReader("x")); err != nil {
			t.Fatalf("silinen klasör yeniden oluşmalıydı: %v", err)
		}
		d.al()
	})
}

func TestOrtakKlasorVePanoVerilmediyseKapali(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := baslat(t, yeniTailnet())
		if d.srv.DosyaVar() || d.srv.PanoVar() {
			t.Fatal("klasör ve pano verilmeden özellikler kapalı görünmeliydi")
		}
		if _, err := d.srv.Dosyalar(); !errors.Is(err, dosya.ErrKokGecersiz) {
			t.Fatalf("ErrKokGecersiz bekleniyordu: %v", err)
		}
		if _, err := d.srv.PanoOku(context.Background(), ""); !errors.Is(err, pano.ErrAracYok) {
			t.Fatalf("ErrAracYok bekleniyordu: %v", err)
		}
		if err := d.srv.PanoYaz(context.Background(), "", "metin"); !errors.Is(err, pano.ErrAracYok) {
			t.Fatalf("ErrAracYok bekleniyordu: %v", err)
		}
		d.al()
	})

	synctest.Test(t, func(t *testing.T) {
		p := &bellekPano{}
		d, _, _ := aktarimDuzenegi(t, p)
		if !d.srv.PanoVar() {
			t.Fatal("araçları yerinde olan pano açık görünmeliydi")
		}
		p.yok = true
		if d.srv.PanoVar() {
			t.Fatal("araçları olmayan pano kapalı görünmeliydi")
		}
		d.al()
	})
}

// Dosya bileti yetki zincirinin sorduğu yerden de yalnızca kendi adıyla ve bir kez geçer.
func TestDosyaBiletiAdaBaglidir(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d, kok, cihazID := aktarimDuzenegi(t, nil)
		for _, ad := range []string{"rapor.pdf", "gizli.pdf"} {
			if _, err := d.srv.DosyaYaz(cihazID, ad, strings.NewReader(ad)); err != nil {
				t.Fatal(err)
			}
		}
		denetci := d.srv.BiletDenetcisi()
		ver := func() string {
			t.Helper()
			bilet, err := d.srv.DosyaBiletiVer(cihazID, "rapor.pdf")
			if err != nil {
				t.Fatal(err)
			}
			return bilet
		}

		bilet := ver()
		if id, _, tamam := denetci.BiletKullan(bilet, "dosya", "rapor.pdf"); !tamam || id != cihazID {
			t.Fatalf("bilet kendi adıyla geçmeliydi: %q %v", id, tamam)
		}
		if _, _, tamam := denetci.BiletKullan(bilet, "dosya", "rapor.pdf"); tamam {
			t.Fatal("bilet ikinci kez geçmemeliydi")
		}
		bilet = ver()
		if _, _, tamam := denetci.BiletKullan(bilet, "dosya", "gizli.pdf"); tamam {
			t.Fatal("bilet başka dosyayı açmamalıydı")
		}
		if _, _, tamam := denetci.BiletKullan(bilet, "dosya", "rapor.pdf"); tamam {
			t.Fatal("başka adla denenen bilet harcanmış olmalıydı")
		}
		for _, yanlis := range [][2]string{{"ekran", ""}, {"terminal", ""}, {"dosya", ""}, {"ekran", "rapor.pdf"}} {
			if _, _, tamam := denetci.BiletKullan(ver(), yanlis[0], yanlis[1]); tamam {
				t.Fatalf("dosya bileti %q türü ve %q hedefiyle geçmemeliydi", yanlis[0], yanlis[1])
			}
		}
		ekran, err := d.srv.BiletVer(cihazID, "ekran")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, tamam := denetci.BiletKullan(ekran, "dosya", "rapor.pdf"); tamam {
			t.Fatal("ekran bileti dosya indirmemeliydi")
		}
		if _, err := d.srv.BiletVer(cihazID, "dosya"); err == nil {
			t.Fatal("adsız dosya bileti verilmemeliydi")
		}

		if err := os.Symlink("gizli.pdf", filepath.Join(kok, "bag.pdf")); err != nil {
			t.Fatal(err)
		}
		for ad, beklenen := range map[string]error{
			"yok.pdf": dosya.ErrYok, "bag.pdf": dosya.ErrDuzDosyaDegil, "../rapor.pdf": dosya.ErrAdGecersiz, "": dosya.ErrAdGecersiz,
		} {
			if _, err := d.srv.DosyaBiletiVer(cihazID, ad); !errors.Is(err, beklenen) {
				t.Fatalf("%q için %v bekleniyordu: %v", ad, beklenen, err)
			}
		}

		// Bağlantısı kesilen telefonun elindeki bilet geçmez.
		bilet = ver()
		d.srv.BaglantilariKes(cihazID)
		if _, _, tamam := denetci.BiletKullan(bilet, "dosya", "rapor.pdf"); tamam {
			t.Fatal("kesilen telefonun bileti geçmemeliydi")
		}
		d.al()
	})
}

// hamIste, JSON olmayan gövdeli isteği yollar; ayarla ile gezinmeye çevrilebilir (bkz. gezinme).
func (d *tamDuzenek) hamIste(yontem, yol, tur, govde string, ayarla func(r *http.Request)) *httptest.ResponseRecorder {
	d.t.Helper()
	r := httptest.NewRequest(yontem, yol, strings.NewReader(govde))
	r.Host = testDNS + ":7443"
	r.Header.Set("X-Forwarded-Host", r.Host)
	r.Header.Set("Tailscale-User-Login", testSahip)
	if tur != "" {
		r.Header.Set("Content-Type", tur)
	}
	r.Header.Set("X-Forwarded-For", telefonAdresi.String())
	r.Header.Set("Origin", testAdres)
	if ayarla != nil {
		ayarla(r)
	}
	rec := httptest.NewRecorder()
	d.http.ServeHTTP(rec, r)
	return rec
}

// gezinme, tarayıcının indirme bağlantısına gidişidir: Origin taşımaz.
func gezinme(r *http.Request) {
	r.Header.Del("Origin")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	r.Header.Set("Sec-Fetch-Dest", "document")
}

// Yalnızca Tailscale'in komutu, pano ve klasörün yeri sahtedir: istek gerçek yetki zincirinden,
// gerçek defterin biletlerinden ve gerçek dosya paketinden geçer.
func TestUctanUcaDosyaVePano(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			dosyaAdi = "Gizli Sözleşme 🎬.html"
			icerik   = "<script>sozlesmenin-gizli-icerigi</script>"
			metin    = "Türkçe ığüşöç 👩‍👩‍👧 parola-gibi-metin"
		)
		d := tamKur(t, t.TempDir())
		d.yolla(`{"tip":"erisim","acik":true}`)
		time.Sleep(acilisPayi)
		d.al()
		yol := "/api/dosyalar/" + url.PathEscape(dosyaAdi)

		kimlik := d.isteDogrula("GET", "/api/kimlik", nil, 200, "")
		if oz := kimlik["ozellikler"].(map[string]any); oz["dosya"] != true || oz["pano"] != true {
			t.Fatalf("dosya ve pano açık görünmeliydi: %v", oz)
		}
		if _, err := os.Lstat(d.ortak); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("kimlik sorusu ortak klasörü açmamalıydı")
		}

		// Sahibin cihazı olmayan bir adres hiçbirine ulaşamaz.
		for _, u := range [][2]string{{"GET", "/api/dosyalar"}, {"POST", "/api/dosyalar?ad=a.txt"}, {"GET", "/api/pano"}, {"POST", "/api/pano"}} {
			for _, adres := range []string{"", "127.0.0.1", "100.64.0.9"} {
				rec := d.hamIste(u[0], u[1], "text/plain", "x", func(r *http.Request) { r.Header.Set("X-Forwarded-For", adres) })
				if rec.Code != 403 || !strings.Contains(rec.Body.String(), "izin-yok") {
					t.Fatalf("%s %s %q adresine kapalı olmalıydı: %d %s", u[0], u[1], adres, rec.Code, rec.Body.String())
				}
			}
		}
		if _, err := os.Lstat(d.ortak); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("reddedilen istek ortak klasörü açmamalıydı")
		}

		rec := d.hamIste("POST", "/api/dosyalar?ad="+url.QueryEscape(dosyaAdi), "application/octet-stream", icerik, nil)
		if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"ad":"`+dosyaAdi+`"`) {
			t.Fatalf("yükleme 201 dönmeliydi: %d %s", rec.Code, rec.Body.String())
		}
		liste := d.isteDogrula("GET", "/api/dosyalar", nil, 200, "")["dosyalar"].([]any)
		if len(liste) != 1 || liste[0].(map[string]any)["ad"] != dosyaAdi || liste[0].(map[string]any)["boyut"] != float64(len(icerik)) {
			t.Fatalf("yüklenen dosya listede olmalıydı: %v", liste)
		}

		biletAl := func() string {
			t.Helper()
			return d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "dosya", "ad": dosyaAdi}, 200, "")["bilet"].(string)
		}
		indir := func(bilet string, ayarla func(r *http.Request)) *httptest.ResponseRecorder {
			t.Helper()
			return d.hamIste("GET", yol+"?bilet="+bilet, "", "", func(r *http.Request) {
				gezinme(r)
				if ayarla != nil {
					ayarla(r)
				}
			})
		}
		bilet := biletAl()
		// Gömme olarak ve yabancı kaynaktan istenirse inmez, bilet de harcanmaz.
		for _, ayarla := range []func(r *http.Request){
			func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "script") },
			func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "iframe") },
			func(r *http.Request) { r.Header.Set("Origin", "https://kotu.example.com") },
			func(r *http.Request) { r.Method = "POST"; r.Header.Set("Origin", testAdres) },
		} {
			if rec := indir(bilet, ayarla); rec.Code != 403 || strings.Contains(rec.Body.String(), "sozlesme") {
				t.Fatalf("istek reddedilmeliydi: %d", rec.Code)
			}
		}
		rec = indir(bilet, nil)
		if rec.Code != 200 || rec.Body.String() != icerik {
			t.Fatalf("dosya inmeliydi: %d %q", rec.Code, rec.Body.String())
		}
		h := rec.Header()
		if h.Get("Content-Type") != "application/octet-stream" || h.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || h.Get("Cache-Control") != "no-store" {
			t.Fatalf("indirme başlıkları eksik: %v", h)
		}
		if rec := indir(bilet, nil); rec.Code != 403 {
			t.Fatalf("bilet ikinci kez geçmemeliydi: %d", rec.Code)
		}
		// Bir dosyanın bileti başkasını indirmez.
		if rec := d.hamIste("POST", "/api/dosyalar?ad=obur.txt", "application/octet-stream", "obur-icerik", nil); rec.Code != 201 {
			t.Fatal("ikinci dosya yüklenmeliydi")
		}
		if rec := d.hamIste("GET", "/api/dosyalar/obur.txt?bilet="+biletAl(), "", "", gezinme); rec.Code != 403 || strings.Contains(rec.Body.String(), "obur-icerik") {
			t.Fatalf("başka dosyanın biletiyle inmemeliydi: %d", rec.Code)
		}
		ekran := d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "ekran"}, 200, "")["bilet"].(string)
		if rec := indir(ekran, nil); rec.Code != 403 {
			t.Fatalf("ekran biletiyle inmemeliydi: %d", rec.Code)
		}
		d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "dosya", "ad": "yok.txt"}, 404, "dosya-yok")
		d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "dosya", "ad": "../ayarlar.json"}, 400, "ad-gecersiz")
		d.isteDogrula("POST", "/api/bilet", map[string]string{"tur": "dosya"}, 400, "istek-gecersiz")

		if rec := d.hamIste("POST", "/api/pano", "text/plain; charset=utf-8", metin, nil); rec.Code != 204 || d.pano.metin != metin {
			t.Fatalf("metin Mac'in panosuna konmalıydı: %d %q", rec.Code, d.pano.metin)
		}
		if rec := d.hamIste("GET", "/api/pano", "", "", nil); rec.Code != 200 || rec.Body.String() != metin {
			t.Fatalf("metin Mac'in panosundan okunmalıydı: %d %q", rec.Code, rec.Body.String())
		}

		// Bağlantısı kesilen telefonun bileti geçmez; başka cihazdan denenen bilet de.
		bilet = biletAl()
		d.yolla(`{"tip":"baglantilariKes","id":"nTel"}`)
		d.al()
		if rec := indir(bilet, nil); rec.Code != 403 {
			t.Fatalf("kesilen telefonun bileti geçmemeliydi: %d", rec.Code)
		}
		if rec := indir(biletAl(), func(r *http.Request) { r.Header.Set("X-Forwarded-For", macAdresi) }); rec.Code != 403 {
			t.Fatalf("bilet başka cihazdan geçmemeliydi: %d", rec.Code)
		}

		d.kapat()
		kayit := d.kayitMetni() + d.gunluk.al()
		for _, satir := range []string{
			fmt.Sprintf("olay=dosya-yuklendi bayt=%d cihaz=ornek-telefon cihazId=nTel", len(icerik)),
			fmt.Sprintf("olay=dosya-indirildi bayt=%d cihaz=ornek-telefon cihazId=nTel", len(icerik)),
			fmt.Sprintf("olay=pano-yazildi bayt=%d cihaz=ornek-telefon cihazId=nTel", len(metin)),
			fmt.Sprintf("olay=pano-okundu bayt=%d cihaz=ornek-telefon cihazId=nTel", len(metin)),
		} {
			if !strings.Contains(kayit, satir) {
				t.Errorf("kayıtta %q yok:\n%s", satir, kayit)
			}
		}
		for _, yasak := range []string{dosyaAdi, "Sözleşme", "S%C3%B6zle", "sozlesmenin", "obur.txt", "obur-icerik", "ığüşöç", "parola-gibi", bilet, ekran, telefonAdresi.String()} {
			if strings.Contains(kayit, yasak) {
				t.Errorf("kayıtta %q geçmemeliydi:\n%s", yasak, kayit)
			}
		}
	})
}

// araGiren, ikinci okumadan önce verilen işi yapar: aktarım sürerken olanın yerini tutar.
type araGiren struct {
	parca []byte
	once  func()
	okuma int
}

func (a *araGiren) Read(p []byte) (int, error) {
	a.okuma++
	switch a.okuma {
	case 1:
		return copy(p, a.parca), nil
	case 2:
		a.once()
		return copy(p, a.parca), nil
	default:
		return 0, io.EOF
	}
}

// Aktarım deftere bağlantı olarak işlenmez; telefonun bağlantıları kesilince ya da
// erişim kapanınca süren yükleme ve indirme de durmalıdır.
func TestSurenAktarimKesilir(t *testing.T) {
	kesmeler := map[string]func(d *duzenek, id string){
		"baglantilar kesildi": func(d *duzenek, id string) { d.srv.BaglantilariKes(id) },
		"herkes kesildi":      func(d *duzenek, _ string) { d.srv.BaglantilariKes("") },
		"erisim kapandi": func(d *duzenek, _ string) {
			d.srv.ErisimIste(false)
			synctest.Wait()
		},
	}
	for ad, kes := range kesmeler {
		t.Run(ad+"/yukleme", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d, kok, cihazID := aktarimDuzenegi(t, nil)
				kaynak := &araGiren{parca: []byte("parca"), once: func() { kes(d, cihazID) }}
				if _, err := d.srv.DosyaYaz(cihazID, "yarim.bin", kaynak); !errors.Is(err, dosya.ErrKaynak) {
					t.Fatalf("süren yükleme kesilmeliydi: %v", err)
				}
				if girdiler, _ := os.ReadDir(kok); len(girdiler) != 0 {
					t.Fatalf("kesilen yükleme klasörde iz bırakmamalıydı: %v", girdiler)
				}
				d.al()
			})
		})
		t.Run(ad+"/indirme", func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				d, _, cihazID := aktarimDuzenegi(t, nil)
				if _, err := d.srv.DosyaYaz(cihazID, "buyuk.bin", strings.NewReader(strings.Repeat("x", 4096))); err != nil {
					t.Fatal(err)
				}
				akis, _, err := d.srv.DosyaAc(cihazID, "buyuk.bin")
				if err != nil {
					t.Fatal(err)
				}
				defer akis.Close()
				parca := make([]byte, 16)
				if _, err := akis.Read(parca); err != nil {
					t.Fatal(err)
				}
				kes(d, cihazID)
				if n, err := akis.Read(parca); n != 0 || err == nil {
					t.Fatalf("süren indirme kesilmeliydi: %d bayt, %v", n, err)
				}
				d.al()
			})
		})
	}
}
