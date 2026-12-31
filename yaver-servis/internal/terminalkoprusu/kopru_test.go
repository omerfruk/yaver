package terminalkoprusu

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
	"github.com/omerfruk/yaver/yaver-servis/internal/servis"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// rastgele'nin tohumu sabittir ki düşen test yeniden koşulunca aynı veriyi görsün.
func rastgele(boyut int) string {
	veri := make([]byte, boyut)
	_, _ = rand.NewChaCha8([32]byte{byte(boyut)}).Read(veri)
	return string(veri)
}

// ikiKip, tmux'un kurulu olmadığı koşucuda da sınanması gerekenler içindir.
var ikiKip = map[string]func(*testing.T, ...func(*Kopru)) *duzenek{"tmuxla": kur, "tmuxsuz": kurTmuxsuz}

func TestYazVeOku(t *testing.T) {
	t.Parallel()
	d := kur(t)
	c := d.bagla(d.bir, "")
	// Yazılan komutun kendi yankısı aranan metni içermez; gelen, kabuğun çıktısıdır.
	c.yaz("printf 'çğıİöşü 🙂 %s\\n' TAMAM\n")
	c.gelmeli("çğıİöşü 🙂 TAMAM")
	if _, err := d.tmux.Dene("has-session", "-t", "=yaver"); err != nil {
		t.Fatal("ad verilmeyince \"yaver\" oturumu açılmalıydı")
	}

	// Çerçeve sınırı bir harfin ortasına gelebilir.
	for _, bayt := range []byte("printf 'ğ🙂%s\\n' BÖLÜK\n") {
		c.yaz(string([]byte{bayt}))
	}
	c.gelmeli("ğ🙂BÖLÜK")
}

// tmux'suz kipte ve ham uçbirimde gelen, giden baytların aynısıdır.
func TestHamBaytlarAynenGecer(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	c := d.bagla(d.bir, "")
	c.yaz("stty raw -echo; printf 'HA%s' ZIR; exec cat\n")
	c.gelmeli("HAZIR")
	_, once, _ := strings.Cut(c.gelen.metin(), "HAZIR")
	if once != "" {
		t.Fatalf("istemden sonra bir şey gelmemeliydi: %q", once)
	}
	// Son boyut izin verilen en büyük iletidir: tek seferde yapıştırılan uzun metin.
	var beklenen strings.Builder
	for _, boyut := range []int{1, telefonArabellegi + 1, kabukArabellegi + 1, kopru.AzamiIleti} {
		veri := rastgele(boyut)
		c.yaz(veri)
		beklenen.WriteString(veri)
	}
	bekle(t, "bütün baytlar geri gelmeliydi", func() bool {
		_, gelen, _ := strings.Cut(c.gelen.metin(), "HAZIR")
		return len(gelen) >= beklenen.Len()
	})
	if _, gelen, _ := strings.Cut(c.gelen.metin(), "HAZIR"); gelen != beklenen.String() {
		t.Fatalf("%d bayt aynen gelmeliydi", beklenen.Len())
	}
}

func TestBoyut(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	varsayilan := d.bagla(d.bir, "")
	varsayilan.yaz("echo \"B=$(stty size)=\"\n")
	varsayilan.gelmeli("B=24 80=")

	c := d.bagla(d.bir, "&sutun=101&satir=37")
	boyut := func(beklenen string) {
		t.Helper()
		c.yaz("echo \"B=$(stty size)=\"\n")
		c.gelmeli("B=" + beklenen + "=")
	}
	boyut("37 101")
	c.metin(`{"tip":"boyut","sutun":90,"satir":33}`)
	boyut("33 90")

	// Anlaşılmayan ya da sınır dışı ileti ne bağlantıyı düşürür ne boyutu değiştirir.
	uzun := `{"tip":"boyut","sutun":70,"satir":20,"dolgu":"` + strings.Repeat("x", azamiMetin) + `"}`
	for _, bozuk := range []string{
		"", "{", "null", `[1]`, `"boyut"`, `{"tip":7}`, `{"tip":"gelecekteki"}`, `{"sutun":70,"satir":20}`,
		`{"tip":"boyut"}`, `{"tip":"boyut","sutun":0,"satir":20}`, `{"tip":"boyut","sutun":70,"satir":1001}`,
		`{"tip":"boyut","sutun":65616,"satir":20}`, `{"tip":"boyut","sutun":"70","satir":20}`, `{"tip":"boyut","sutun":70.5,"satir":20}`,
		"\xff\xfe", uzun,
	} {
		c.metin(bozuk)
	}
	boyut("33 90")

	sinirda := `{"tip":"boyut","sutun":71,"satir":21,"dolgu":"`
	c.metin(sinirda + strings.Repeat("x", azamiMetin-len(sinirda)-2) + `"}`)
	boyut("21 71")
}

// Fare yalnızca telefonun baktığı oturumda açılır; kullanıcının ayarı değişmez.
func TestFare(t *testing.T) {
	t.Parallel()
	d := kur(t)
	d.bagla(d.iki, "&oturum=obur").gelmeli("YAVER>")
	c := d.bagla(d.bir, "&oturum=proje")
	c.gelmeli("YAVER>")
	// Varsayılanı tmux sürümüne göre değişir; istekle değişen yalnızca bu oturum olmalıdır.
	if _, err := d.tmux.Dene("set-option", "-g", "mouse", "off"); err != nil {
		t.Fatal(err)
	}
	c.metin(`{"tip":"fare"}`)
	bekle(t, "fare açılmalıydı", func() bool {
		deger, _ := d.tmux.Dene("show-options", "-v", "-t", "=proje:", "mouse")
		return deger == "on"
	})
	if deger, err := d.tmux.Dene("show-options", "-v", "-t", "=obur:", "mouse"); err != nil || deger != "" {
		t.Fatalf("öbür oturuma dokunulmamalıydı: %q %v", deger, err)
	}
	if deger, err := d.tmux.Dene("show-options", "-g", "-v", "mouse"); err != nil || deger != "off" {
		t.Fatalf("genel ayara dokunulmamalıydı: %q %v", deger, err)
	}
}

func TestKopuncaOturumYasar(t *testing.T) {
	t.Parallel()
	kapatmalar := map[string]func(*websocket.Conn) error{
		"kapanis cercevesiyle": func(ws *websocket.Conn) error { return ws.Close(websocket.StatusNormalClosure, "") },
		"baglanti koparak":     func(ws *websocket.Conn) error { return ws.CloseNow() },
	}
	for ad, kapat := range kapatmalar {
		t.Run(ad, func(t *testing.T) {
			t.Parallel()
			d := kur(t)
			c := d.bagla(d.bir, "&oturum=proje")
			c.yaz("sleep 300 & echo $! > ~/is; printf 'ESKI%s\\n' EKRAN\n")
			c.gelmeli("ESKIEKRAN")
			is := d.surec("is")
			_ = kapat(c.ws)
			d.kayitDogrula(1)

			var liste struct {
				Tmux      bool
				Oturumlar []terminal.OturumBilgisi
			}
			bekle(t, "istemci kapanınca oturum kimsesiz ama listede kalmalıydı", func() bool {
				return d.iste(d.bir, http.MethodGet, "/api/oturumlar", "", &liste) == http.StatusOK && liste.Tmux &&
					len(liste.Oturumlar) == 1 && liste.Oturumlar[0].Ad == "proje" && liste.Oturumlar[0].Bizim && liste.Oturumlar[0].Bagli == 0
			})
			if !yasiyor(is) {
				t.Fatal("oturumda çalışan iş yaşamalıydı")
			}

			// Yeni bağlantı aynı oturumu, son ekranıyla gösterir.
			yeni := d.bagla(d.bir, "&oturum=proje")
			yeni.gelmeli("ESKIEKRAN")
			yeni.yaz("kill -0 $(cat ~/is) && printf 'IS%s\\n' YASIYOR\n")
			yeni.gelmeli("ISYASIYOR")
		})
	}
}

func TestKabukBitinceKapanir(t *testing.T) {
	t.Parallel()
	for ad, kur := range ikiKip {
		t.Run(ad, func(t *testing.T) {
			t.Parallel()
			d := kur(t)
			c := d.bagla(d.bir, "")
			// Son çıktı kapanıştan önce ulaşır.
			c.yaz("printf 'SON%s\\n' SOZ; exit\n")
			c.kapanisBekle(1000, "oturum-bitti")
			if ad == "tmuxsuz" && !strings.Contains(c.gelen.metin(), "SONSOZ") {
				t.Fatalf("son çıktı kaybolmamalıydı: %q", c.son())
			}
			d.kayitDogrula(1)
		})
	}
}

func TestTmuxsuzKipteKopuncaKabukBiter(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	c := d.bagla(d.bir, "&oturum=proje")
	c.metin(`{"tip":"fare"}`) // tmux yokken yok sayılır
	c.yaz("echo $$ > ~/kabuk; printf 'çalı%s\\n' ŞIYOR\n")
	c.gelmeli("çalıŞIYOR")
	kabuk := d.surec("kabuk")
	_ = c.ws.CloseNow()
	bekle(t, "kabuk bitmeliydi", func() bool { return !yasiyor(kabuk) })
	d.kayitDogrula(1)

	var liste struct {
		Tmux      *bool
		Oturumlar []terminal.OturumBilgisi
	}
	if kod := d.iste(d.bir, http.MethodGet, "/api/oturumlar", "", &liste); kod != http.StatusOK || liste.Tmux == nil || *liste.Tmux || liste.Oturumlar == nil || len(liste.Oturumlar) != 0 {
		t.Fatalf("tmux yokken boş liste bekleniyordu: %d %+v", kod, liste)
	}
	var hata struct{ Hata string }
	if kod := d.iste(d.bir, http.MethodPost, "/api/oturumlar", `{}`, &hata); kod != http.StatusConflict || hata.Hata != "tmux-yok" {
		t.Fatalf("tmux yokken oturum açılamamalıydı: %d %+v", kod, hata)
	}
}

func TestReddedilenYukseltmeler(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	taze := func() string { return "?bilet=" + d.bilet(d.bir, gecis.TurTerminal) }
	kullanilmis := taze()
	ws, _, err := d.cevir(d.bir, kullanilmis)
	if err != nil {
		t.Fatalf("ilk kullanım geçmeliydi: %v", err)
	}
	_ = ws.CloseNow()

	baslik := func(ad string, degerler ...string) func(*websocket.DialOptions) {
		return func(o *websocket.DialOptions) { o.HTTPHeader[ad] = degerler }
	}
	oylesine := func(*websocket.DialOptions) {}
	ornekler := []struct {
		ad       string
		sorgu    string
		degistir func(*websocket.DialOptions)
		durum    int
	}{
		{"bilet yok", "", oylesine, 403},
		{"bilet uydurma", "?bilet=" + base64.RawURLEncoding.EncodeToString([]byte(rastgele(32))), oylesine, 403},
		{"bilet ikinci kez", kullanilmis, oylesine, 403},
		{"ekran bileti", "?bilet=" + d.bilet(d.bir, gecis.TurEkran), oylesine, 403},
		{"baska telefonun bileti", taze(), baslik("X-Forwarded-For", d.iki.Adres), 403},
		{"taninmayan cihaz", taze(), baslik("X-Forwarded-For", "100.64.0.99"), 403},
		{"origin yok", taze(), func(o *websocket.DialOptions) { o.HTTPHeader.Del("Origin") }, 403},
		{"yabanci origin", taze(), baslik("Origin", "https://yabanci.example"), 403},
		{"baska kullanici", taze(), baslik("Tailscale-User-Login", "baska@example.com"), 403},
		{"funnel", taze(), baslik("Tailscale-Funnel-Request", "?1"), 403},

		{"ad tireyle baslar", taze() + "&oturum=-x", oylesine, 400},
		{"ad bosluklu", taze() + "&oturum=a%20b", oylesine, 400},
		{"ad komut ayracli", taze() + "&oturum=a%3Bb", oylesine, 400},
		{"ad yol", taze() + "&oturum=..%2Fx", oylesine, 400},
		{"ad hedef sozdizimi", taze() + "&oturum=yaver:0.1", oylesine, 400},
		{"ad bos", taze() + "&oturum=", oylesine, 400},
		{"ad uzun", taze() + "&oturum=" + strings.Repeat("a", 33), oylesine, 400},
		{"iki ad", taze() + "&oturum=a&oturum=b", oylesine, 400},
		{"sutun sifir", taze() + "&sutun=0", oylesine, 400},
		{"sutun eksi", taze() + "&sutun=-1", oylesine, 400},
		{"satir sinirda", taze() + "&satir=1001", oylesine, 400},
		{"satir tasan", taze() + "&satir=65560", oylesine, 400},
		{"sutun metin", taze() + "&sutun=80x", oylesine, 400},
		{"satir bos", taze() + "&satir=", oylesine, 400},
		{"iki sutun", taze() + "&sutun=80&sutun=81", oylesine, 400},
	}
	bekle(t, "ilk kabuk başlamalıydı", func() bool { return d.kabuklar.Load() == 1 })
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			ws, yanit, err := d.cevir(d.bir, o.sorgu, o.degistir)
			if err == nil {
				_ = ws.CloseNow()
				t.Fatal("yükseltme reddedilmeliydi")
			}
			if yanit == nil || yanit.StatusCode != o.durum {
				t.Fatalf("%d bekleniyordu: %v", o.durum, err)
			}
			if o.durum == 400 {
				govde, _ := io.ReadAll(yanit.Body)
				kod := `{"hata":"ad-gecersiz","mesaj":"`
				if !strings.Contains(o.ad, "ad") {
					kod = `{"hata":"boyut-gecersiz","mesaj":"`
				}
				if !strings.HasPrefix(string(govde), kod) {
					t.Fatalf("%s bekleniyordu: %s", kod, govde)
				}
				// Bilet yine de harcanmıştır.
				bilet, _ := url.ParseQuery(strings.TrimPrefix(o.sorgu, "?"))
				if ws, _, err := d.cevir(d.bir, "?bilet="+bilet.Get("bilet")); err == nil {
					_ = ws.CloseNow()
					t.Fatal("reddedilen istekteki bilet yeniden kullanılamamalıydı")
				}
			}
		})
	}
	if n := d.kabuklar.Load(); n != 1 {
		t.Fatalf("reddedilen istek kabuk başlatmamalıydı: %d", n-1)
	}
	d.kayitDogrula(1)
}

func TestZincirdenGecmemisIstek(t *testing.T) {
	t.Parallel()
	sunucu := httptest.NewServer(Yeni(nil, nil))
	defer sunucu.Close()
	_, yanit, err := websocket.Dial(context.Background(), sunucu.URL, nil)
	if err == nil || yanit == nil || yanit.StatusCode != http.StatusForbidden {
		t.Fatalf("zincirden geçmemiş istek köprüyü açmamalıydı: %v", err)
	}
}

func TestOkumaSiniri(t *testing.T) {
	t.Parallel()
	s := yeniSahteKabuk()
	d := kurTmuxsuz(t, sahteyle(s))
	c := d.bagla(d.bir, "")
	c.yaz(strings.Repeat("x", kopru.AzamiIleti))
	// Sınırı aşan ileti yollanırken köprü kapanabilir; yazmanın hatası değil kapanış kodu sınanır.
	_ = c.ws.Write(context.Background(), websocket.MessageBinary, make([]byte, kopru.AzamiIleti+1))
	c.kapanmali("sınırı aşan ileti")
	if c.kod != 1009 {
		t.Fatalf("sınırı aşan ileti 1009 ile kapatılmalıydı: %d", c.kod)
	}
	bekle(t, "kabuk kapanmalıydı", s.kapandi)
}

// Uzun bir metin çerçevesi belleğe alınmaz; ondan sonraki ileti yine okunur.
func TestUzunMetinAtlanir(t *testing.T) {
	t.Parallel()
	var yazilan guvenliArabellek
	s := yeniSahteKabuk()
	s.yaz = yazilan.Write
	d := kurTmuxsuz(t, sahteyle(s))
	c := d.bagla(d.bir, "")
	c.metin(strings.Repeat("x", kopru.AzamiIleti))
	c.yaz("sonraki")
	bekle(t, "sonraki ileti kabuğa ulaşmalıydı", func() bool { return yazilan.metin() == "sonraki" })
}

func TestKesmeler(t *testing.T) {
	t.Parallel()
	ornekler := []struct {
		ad    string
		kes   func(*duzenek)
		kod   websocket.StatusCode
		neden string
		kalan bool // öbür telefon bağlı kalır
		doner bool // kesilen telefon yeni biletle geri dönebilir
	}{
		{"erisim kapandi", func(d *duzenek) { d.srv.ErisimIste(false) }, 4401, "erisim-kapandi", false, false},
		{"kullanici kesti", func(d *duzenek) { d.srv.BaglantilariKes(d.bir.ID) }, 4403, "baglanti-kesildi", true, true},
		{"kullanici hepsini kesti", func(d *duzenek) { d.srv.BaglantilariKes("") }, 4403, "baglanti-kesildi", false, true},
	}
	for kip, kur := range ikiKip {
		for _, o := range ornekler {
			t.Run(kip+" "+o.ad, func(t *testing.T) {
				t.Parallel()
				d := kur(t)
				baskasi, c := d.bagla(d.iki, "&oturum=obur"), d.bagla(d.bir, "&oturum=proje")
				baskasi.gelmeli("YAVER>")
				c.yaz("printf 'ESKI%s\\n' EKRAN\n")
				c.gelmeli("ESKIEKRAN")
				bekleyen := d.bilet(d.bir, gecis.TurTerminal)

				basi := time.Now()
				o.kes(d)
				c.kapanisBekle(o.kod, o.neden)
				if sure := time.Since(basi); sure > time.Second {
					t.Errorf("kesme hemen olmalıydı: %v", sure)
				}
				if o.kalan {
					baskasi.yaz("printf 'BEN%s\\n' KALDIM\n")
					baskasi.gelmeli("BENKALDIM")
				} else {
					baskasi.kapanisBekle(o.kod, o.neden)
				}
				// Kesmeden önce alınmış bilet telefonu geri getirmez.
				if ws, _, err := d.cevir(d.bir, "?bilet="+bekleyen); err == nil {
					_ = ws.CloseNow()
					t.Error("bekleyen bilet geçmemeliydi")
				}
				ekran := "ESKIEKRAN"
				if d.tmux == nil {
					ekran = "YAVER>" // eski kabuk bağlantıyla birlikte bitmiştir
				} else if _, err := d.tmux.Dene("has-session", "-t", "=proje"); err != nil {
					t.Error("oturum tmux'undur, yaşamalıydı")
				}
				if o.doner {
					d.bagla(d.bir, "&oturum=proje").gelmeli(ekran)
				}
			})
		}
	}
}

// Bilet harcandıktan sonra gelen kesme, kabuk açılırken bile beklemez.
func TestAcilirkenKesilirse(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t, func(k *Kopru) {
		k.baglan = func(ctx context.Context, _ string, _, _ int) (kabuk, error) {
			<-ctx.Done() // takılmış bir tmux
			return nil, ctx.Err()
		}
	})
	c := d.bagla(d.bir, "")
	bekle(t, "bağlantı kaydedilmeliydi", func() bool { return strings.Contains(d.cikti.metin(), `"bagliSayisi":1`) })
	basi := time.Now()
	d.srv.BaglantilariKes(d.bir.ID)
	c.kapanisBekle(4403, "baglanti-kesildi")
	d.kayitDogrula(1)
	if sure := time.Since(basi); sure > 2*time.Second {
		t.Fatalf("takılmış tmux kesmeyi bekletmemeliydi: %v", sure)
	}
}

// kapaliServis, bileti harcandıktan sonra uzaktan erişimi kapanan servistir.
type kapaliServis struct{ Servis }

func (kapaliServis) BaglantiAc(string, uint64, gecis.Tur, func(gecis.KesmeNedeni)) (func(), error) {
	return nil, servis.ErrErisimKapali
}

func TestErisimiKapananTelefonaKabukAcilmaz(t *testing.T) {
	t.Parallel()
	var acilan atomic.Int32
	d := kurTmuxsuz(t, func(k *Kopru) {
		k.servis = kapaliServis{k.servis}
		k.baglan = func(context.Context, string, int, int) (kabuk, error) { acilan.Add(1); return yeniSahteKabuk(), nil }
	})
	d.bagla(d.bir, "").kapanisBekle(4401, "erisim-kapandi")
	if acilan.Load() != 0 {
		t.Fatal("deftere yazılamayan bağlantı kabuk açmamalıydı")
	}
}

func TestKabukHatalari(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t, func(k *Kopru) {
		k.baglan = func(context.Context, string, int, int) (kabuk, error) { return nil, errors.New("PTY kalmadı") }
	})
	d.bagla(d.bir, "").kapanisBekle(4500, "ic-hata")

	okunamayan := yeniSahteKabuk()
	okunamayan.oku = func([]byte) (int, error) { return 0, errors.New("okunamadı") }
	d = kurTmuxsuz(t, sahteyle(okunamayan))
	d.bagla(d.bir, "").kapanisBekle(4500, "ic-hata")
	bekle(t, "kabuk kapanmalıydı", okunamayan.kapandi)
}

// Biten kabuğun arkada bıraktığı bir süreç terminali açık tutarsa çıktının sonu gelmez.
func TestSonuGelmeyenCiktiBeklenmez(t *testing.T) {
	t.Parallel()
	s := yeniSahteKabuk()
	d := kurTmuxsuz(t, sahteyle(s), func(k *Kopru) { k.sureler.sonSoz = 200 * time.Millisecond })
	c := d.bagla(d.bir, "")
	bekle(t, "bağlantı kaydedilmeliydi", func() bool { return strings.Contains(d.cikti.metin(), `"bagliSayisi":1`) })
	close(s.bitti)
	c.kapanisBekle(1000, "oturum-bitti")
	bekle(t, "kabuk kapanmalıydı", s.kapandi)
}

// Yazılamayan kabuk çoğu zaman bitmiştir; son sözü telefona yine ulaşır.
func TestYazmaHatasiSonSozuYutmaz(t *testing.T) {
	t.Parallel()
	yazdi, okundu := make(chan struct{}), false
	s := yeniSahteKabuk()
	var birKez sync.Once
	s.yaz = func([]byte) (int, error) {
		birKez.Do(func() { close(yazdi) })
		return 0, io.EOF
	}
	s.oku = func(p []byte) (int, error) {
		<-yazdi
		if okundu {
			return 0, io.EOF
		}
		okundu = true
		time.Sleep(50 * time.Millisecond)
		return copy(p, "son söz"), nil
	}
	d := kurTmuxsuz(t, sahteyle(s))
	c := d.bagla(d.bir, "")
	c.yaz("tuş")
	c.kapanisBekle(1000, "oturum-bitti")
	if c.gelen.metin() != "son söz" {
		t.Fatalf("son söz ulaşmalıydı: %q", c.gelen.metin())
	}
}

// Aynı telefonun beşinci bağlantısı en eskisinin yerini alır; öbür telefonunkine dokunmaz.
func TestAyniTelefondanCokBaglanti(t *testing.T) {
	t.Parallel()
	d := kur(t)
	baskasi := d.bagla(d.iki, "")
	baskasi.gelmeli("YAVER>")
	var acik []*telefon
	for i := range cihazBasinaAzami + 1 {
		c := d.bagla(d.bir, fmt.Sprintf("&oturum=o%d", i))
		c.gelmeli("YAVER>")
		acik = append(acik, c)
	}
	acik[0].kapanisBekle(4429, "cok-baglanti")
	d.kayitDogrulaBiten(1)
	for i, c := range append(acik[1:], baskasi) {
		c.yaz(fmt.Sprintf("printf 'YASIYOR%%s\\n' %d\n", i))
		c.gelmeli(fmt.Sprintf("YASIYOR%d", i))
	}
	if n := d.kopru.aciklar.Sayi(d.bir.ID); n != cihazBasinaAzami {
		t.Fatalf("sınır kadar bağlantı kalmalıydı: %d", n)
	}
}

func (d *duzenek) kayitDogrulaBiten(adet int) {
	d.t.Helper()
	bekle(d.t, "bağlantının bittiği kayda geçmeliydi", func() bool {
		return strings.Count(d.kayitMetni(), "olay=baglanti-bitti") == adet
	})
}

// pompa, okunmasa da durmadan yollar; azami'de durur ki geri basıncı bozan bir köprü testi
// çalıştıran Mac'in belleğini doldurmasın.
type pompa struct {
	*sahteKabuk
	giden atomic.Int64
}

func yeniPompa() *pompa {
	const azami = 96 << 20
	p := &pompa{sahteKabuk: yeniSahteKabuk()}
	p.oku = func(b []byte) (int, error) {
		select {
		case <-p.kapali:
			return 0, io.EOF
		default:
		}
		if p.giden.Load() >= azami {
			<-p.kapali
			return 0, io.EOF
		}
		p.giden.Add(int64(len(b)))
		return len(b), nil
	}
	return p
}

// durul, pompanın artık ilerleyemediği ana kadar bekler.
func (p *pompa) durul(t *testing.T) int64 {
	t.Helper()
	var son int64
	degisim := time.Now()
	bekle(t, "pompa durulmalıydı", func() bool {
		if simdi := p.giden.Load(); simdi != son || simdi == 0 {
			son, degisim = simdi, time.Now()
		}
		return time.Since(degisim) > 150*time.Millisecond
	})
	return son
}

func TestOkumayanTelefon(t *testing.T) {
	t.Parallel()
	p := yeniPompa()
	d := kurTmuxsuz(t, sahteyle(p), func(k *Kopru) { k.sureler.Yazma = time.Second })
	d.okumadanBagla(d.bir, "")
	// Çekirdeğin soket arabellekleri dolunca kabuk da durur; veri bellekte birikmez.
	if yollanan := p.durul(t); yollanan > 32<<20 {
		t.Fatalf("okunmayan çıktı birikmemeliydi: %d MB", yollanan>>20)
	}
	bekle(t, "yazma süresi dolunca kabuk kapanmalıydı", p.kapandi)
	d.kayitDogrula(1)
}

func TestSusanTelefon(t *testing.T) {
	t.Parallel()
	kisalt := func(k *Kopru) { k.sureler.Yoklama, k.sureler.Sessizlik = 50*time.Millisecond, 400*time.Millisecond }
	olu, yasayan := yeniSahteKabuk(), yeniSahteKabuk()
	d := kurTmuxsuz(t, sahteyle(olu), kisalt)
	d.okumadanBagla(d.bir, "") // yoklamaya yanıt vermez
	bekle(t, "ölü bağlantı kapanmalıydı", olu.kapandi)

	d = kurTmuxsuz(t, sahteyle(yasayan), kisalt)
	c := d.bagla(d.bir, "")
	time.Sleep(time.Second)
	c.yaz("buradayım")
	if yasayan.kapandi() {
		t.Fatal("yoklamaya yanıt veren telefon kapatılmamalıydı")
	}
}

// Girdisini okumayan bir komut çalışırken yapıştırılan uzun metin terminali doldurur; bu
// sürede telefonun yanıtları okunamaz ama bağlantı düşmez, çalışan iş ölmez.
func TestGirdisiniOkumayanKomut(t *testing.T) {
	t.Parallel()
	birak := make(chan struct{})
	var yazilan atomic.Int64
	s := yeniSahteKabuk()
	s.yaz = func(p []byte) (int, error) { <-birak; yazilan.Add(int64(len(p))); return len(p), nil }
	d := kurTmuxsuz(t, sahteyle(s), func(k *Kopru) { k.sureler.Yoklama, k.sureler.Sessizlik = 20*time.Millisecond, 100*time.Millisecond })
	c := d.bagla(d.bir, "")
	c.yaz("yapıştırılan")
	time.Sleep(500 * time.Millisecond)
	if s.kapandi() {
		t.Fatal("telefon yaşıyordu, köprü kapanmamalıydı")
	}
	close(birak)
	bekle(t, "metin sonunda yazılmalıydı", func() bool { return yazilan.Load() == int64(len("yapıştırılan")) })
}

// Uygulamanın süresi: telefonlardan biri okumasa, kabuk da kapanma sinyaline uymasa bile
// servis zamanında kapanır.
func TestServisKapanirken(t *testing.T) {
	t.Parallel()
	p := yeniPompa()
	pompala := atomic.Bool{}
	d := kurTmuxsuz(t, func(k *Kopru) {
		asil := k.baglan
		k.baglan = func(ctx context.Context, oturum string, sutun, satir int) (kabuk, error) {
			if pompala.Load() {
				return p, nil
			}
			return asil(ctx, oturum, sutun, satir)
		}
	})
	c := d.bagla(d.bir, "")
	c.yaz("trap '' HUP; echo $$ > ~/kabuk; printf 'INAT%s\\n' CI\n")
	c.gelmeli("INATCI")
	kabuk := d.surec("kabuk")
	pompala.Store(true)
	d.okumadanBagla(d.iki, "")
	p.durul(t)

	ctx, iptal := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer iptal()
	basi := time.Now()
	d.srv.Kapat(ctx)
	if sure := time.Since(basi); sure > 2*time.Second {
		t.Errorf("kapanış, uygulamanın 2,5 sn'lik sınırından rahatça önce bitmeliydi: %v", sure)
	}
	if n := strings.Count(d.kayitMetni(), "olay=baglanti-bitti"); n != 2 {
		t.Errorf("kapanış dönünce iki bağlantının bittiği de yazılmış olmalıydı: %d", n)
	}
	c.kapanisBekle(4401, "erisim-kapandi")
	if yasiyor(kabuk) || !p.kapandi() {
		t.Error("servis kapanınca kabuklar da bitmiş olmalıydı")
	}
}

// oturumListesi, uygulama gibi liste ister ve o isteğin yanıtını döndürür.
func (d *duzenek) oturumListesi() string {
	d.t.Helper()
	listeler := func() (l []string) {
		for satir := range strings.Lines(d.cikti.metin()) {
			if strings.HasPrefix(satir, `{"tip":"oturumlar"`) {
				l = append(l, satir)
			}
		}
		return l
	}
	once := len(listeler())
	d.srv.OturumlariIste()
	bekle(d.t, "liste gelmeliydi", func() bool { return len(listeler()) > once })
	return listeler()[once]
}

func (d *duzenek) listedeBekle(aranan string) {
	d.t.Helper()
	bekle(d.t, "listede "+aranan+" olmalıydı", func() bool { return strings.Contains(d.oturumListesi(), aranan) })
}

func TestOturumUclariGercekTmuxla(t *testing.T) {
	t.Parallel()
	d := kur(t)
	if _, err := d.tmux.Dene("new-session", "-d", "-s", "elle"); err != nil {
		t.Fatal(err)
	}
	ac := func(govde string, durum int, beklenen string) {
		t.Helper()
		var y struct{ Ad, Hata string }
		if kod := d.iste(d.bir, http.MethodPost, "/api/oturumlar", govde, &y); kod != durum || y.Ad+y.Hata != beklenen {
			t.Fatalf("%s: %d %s bekleniyordu, alınan %d %+v", govde, durum, beklenen, kod, y)
		}
	}
	bitir := func(ad string, durum int, hata string) {
		t.Helper()
		var y struct{ Hata string }
		hedef := any(&y)
		if durum == http.StatusNoContent {
			hedef = nil
		}
		if kod := d.iste(d.bir, http.MethodDelete, "/api/oturumlar/"+ad, "", hedef); kod != durum || y.Hata != hata {
			t.Fatalf("%s: %d %s bekleniyordu, alınan %d %+v", ad, durum, hata, kod, y)
		}
	}
	ac(`{}`, 201, "oturum-1")
	ac(`{}`, 201, "oturum-2")
	ac(`{"ad":"proje"}`, 201, "proje")
	ac(`{"ad":"proje"}`, 409, "oturum-var")
	ac(`{"ad":"a;b"}`, 400, "ad-gecersiz")

	c := d.bagla(d.bir, "&oturum=proje")
	c.gelmeli("YAVER>")
	d.listedeBekle(`"ad":"proje","olusturma":"` + d.olusturma("proje") + `","bagli":1,"bizim":true,"pencere":1,"telefonda":1}`)
	d.listedeBekle(`"ad":"elle","olusturma":"` + d.olusturma("elle") + `","bagli":0,"bizim":false,"pencere":1,"telefonda":0}`)

	// Bitirilen oturumun köprüsü de biter.
	bitir("proje", 204, "")
	c.kapanisBekle(1000, "oturum-bitti")
	bitir("proje", 404, "oturum-yok")
	bitir("elle", 403, "oturum-bizim-degil")
	bitir("a;b", 400, "ad-gecersiz")
	bitir("pro", 404, "oturum-yok") // adın başı tutan oturum hedef alınmaz
	if adlar, err := d.tmux.Dene("list-sessions", "-F", "#{session_name}"); err != nil || adlar != "elle\noturum-1\noturum-2" {
		t.Fatalf("öbür oturumlar yaşamalıydı: %q %v", adlar, err)
	}

	// Kesilen köprü oturumu bitirmez ama artık telefonda sayılmaz.
	c = d.bagla(d.bir, "&oturum=oturum-1")
	d.listedeBekle(`"telefonda":1`)
	d.srv.BaglantilariKes("")
	c.kapanisBekle(4403, "baglanti-kesildi")
	d.kayitDogrula(2)
	if l := d.oturumListesi(); strings.Contains(l, `"telefonda":1`) || !strings.Contains(l, `"ad":"oturum-1"`) {
		t.Fatalf("biten köprü telefonda sayılmamalıydı: %s", l)
	}
}

// Bağlı telefonlar ad değişince oturumda kalır, yeni adı öğrenir ve oturumda sayılmayı sürdürür.
func TestAdiDegisenOturum(t *testing.T) {
	t.Parallel()
	d := kur(t)
	c, obur := d.bagla(d.bir, "&oturum=proje"), d.bagla(d.iki, "&oturum=obur")
	c.gelmeli("YAVER>")
	obur.gelmeli("YAVER>")
	kimlik := d.kimlik("proje")
	oturum := func(ad string) string { return `{"tip":"oturum","kimlik":"` + kimlik + `","ad":"` + ad + `"}` + "\n" }
	soylenen := func(beklenen string) {
		t.Helper()
		bekle(t, "telefona söylenmeliydi: "+beklenen, func() bool { return c.metinler.metin() == beklenen })
	}
	soylenen(oturum("proje"))
	if _, err := d.tmux.Dene("set-option", "-g", "mouse", "off"); err != nil {
		t.Fatal(err)
	}

	adlandir := func(ad, yeni string, durum int) {
		t.Helper()
		var hedef any
		if durum != http.StatusNoContent {
			hedef = &struct{}{}
		}
		if kod := d.iste(d.bir, http.MethodPatch, "/api/oturumlar/"+ad, `{"ad":"`+yeni+`"}`, hedef); kod != durum {
			t.Fatalf("%s → %s: %d bekleniyordu, alınan %d", ad, yeni, durum, kod)
		}
	}
	adlandir("proje", "obur", 409)
	adlandir("proje", "derleme", 204)
	soylenen(oturum("proje") + oturum("derleme"))
	if d.kimlik("derleme") != kimlik {
		t.Fatalf("kimlik değişmemeliydi: %q, önce %q", d.kimlik("derleme"), kimlik)
	}
	d.listedeBekle(`"ad":"derleme","olusturma":"` + d.olusturma("derleme") + `","bagli":1,"bizim":true,"pencere":1,"telefonda":1}`)
	if satirlar := strings.Count(obur.metinler.metin(), "\n"); satirlar != 1 {
		t.Fatalf("öbür oturumun telefonuna yalnızca kendi oturumu söylenmeliydi: %q", obur.metinler.metin())
	}

	c.yaz("printf 'HALA%s\\n' ACIK\n")
	c.gelmeli("HALAACIK")
	// Fare, bağlanırken bilinen adla değil oturumun kendisinde açılır.
	c.metin(`{"tip":"fare"}`)
	bekle(t, "fare adı değişen oturumda da açılmalıydı", func() bool {
		deger, _ := d.tmux.Dene("show-options", "-v", "-t", "=derleme:", "mouse")
		return deger == "on"
	})
}

// Yavaş telefon ad değiştireni bekletmez; ona yalnızca son ad ulaşır.
func TestAdDegisinceBeklenmez(t *testing.T) {
	b := &baglanti{adlar: make(chan string, 1)}
	for _, ad := range []string{"bir", "iki", "uc"} {
		b.adDegisti(ad)
	}
	if ad := <-b.adlar; ad != "uc" || len(b.adlar) != 0 {
		t.Fatalf("yalnızca son ad beklemeliydi: %q, kalan %d", ad, len(b.adlar))
	}
}

func (d *duzenek) kimlik(ad string) string {
	d.t.Helper()
	deger, err := d.tmux.Dene("display-message", "-p", "-t", "="+ad+":", "#{session_id}-#{session_created}")
	if err != nil {
		d.t.Fatal(err)
	}
	return strings.TrimPrefix(deger, "$")
}

func (d *duzenek) olusturma(ad string) string {
	d.t.Helper()
	deger, err := d.tmux.Dene("display-message", "-p", "-t", "="+ad+":", "#{session_created}")
	if err != nil {
		d.t.Fatal(err)
	}
	var saniye int64
	if _, err := fmt.Sscan(deger, &saniye); err != nil {
		d.t.Fatal(err)
	}
	return time.Unix(saniye, 0).UTC().Format(time.RFC3339)
}

// cocuklar, bu sürecin yaşayan ve toplanmamış (zombi) çocuklarıdır.
func cocuklar(t *testing.T) []string {
	t.Helper()
	komut := exec.Command("/bin/ps", "-axo", "ppid=,pid=,stat=,comm=")
	cikti, err := komut.Output()
	if err != nil {
		t.Fatal(err)
	}
	var liste []string
	for satir := range strings.Lines(string(cikti)) {
		alanlar := strings.Fields(satir)
		if len(alanlar) >= 3 && alanlar[0] == strconv.Itoa(os.Getpid()) && alanlar[1] != strconv.Itoa(komut.Process.Pid) {
			liste = append(liste, strings.Join(alanlar[1:], " "))
		}
	}
	return liste
}

// durulmusSayilar, ilk köprünün kapanışı tümüyle bittikten sonraki sayılardır. Kayda "bitti"
// düştüğü anda köprünün goroutine'leri ve dosyaları daha kapanmaktadır; o an ölçülen taban
// kimi zaman gereğinden yüksek çıkıp sızıntıyı gizler, kimi zaman düşük çıkıp olmayan sızıntıyı
// gösterir.
func durulmusSayilar(t *testing.T) (goroutine, dosya, cocuk int) {
	t.Helper()
	const ustUste = 5
	ayni := 0
	for son := time.Now().Add(ustSure); time.Now().Before(son); time.Sleep(10 * time.Millisecond) {
		g, f, c := runtime.NumGoroutine(), acikDosyalar(t), len(cocuklar(t))
		if g == goroutine && f == dosya && c == cocuk {
			if ayni++; ayni == ustUste {
				return goroutine, dosya, cocuk
			}
			continue
		}
		goroutine, dosya, cocuk, ayni = g, f, c, 0
	}
	t.Fatalf("ilk köprüden sonra süreç durulmadı: goroutine %d, dosya %d, çocuk %d\n%s\n%s", goroutine, dosya, cocuk, acikDosyaDokumu(), yiginlar())
	return 0, 0, 0
}

// acikDosyaDokumu, sızan dosyanın ne olduğunu (soket, uçbirim, boru) gösterir.
func acikDosyaDokumu() string {
	cikti, err := exec.Command("/usr/sbin/lsof", "-nP", "-p", strconv.Itoa(os.Getpid())).CombinedOutput()
	if err != nil {
		return fmt.Sprintf("lsof çalışmadı: %v", err)
	}
	return string(cikti)
}

func acikDosyalar(t *testing.T) int {
	t.Helper()
	girdiler, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatal(err)
	}
	return len(girdiler)
}

// Tek başına koşar; bütün sürecin sayılarına bakar.
func TestSizintiYok(t *testing.T) {
	const tur = 30
	d := kur(t)
	d.bagla(d.bir, "").gelmeli("YAVER>")
	d.srv.BaglantilariKes("")
	d.kayitDogrula(1)
	http.DefaultClient.CloseIdleConnections()
	once, onceFD, onceCocuk := durulmusSayilar(t)

	for i := range tur {
		c := d.bagla(d.bir, fmt.Sprintf("&oturum=o%d", i%3))
		if i%2 == 0 {
			c.gelmeli("YAVER>")
		}
		switch i % 5 {
		case 0:
			_ = c.ws.Close(websocket.StatusNormalClosure, "")
		case 1:
			_ = c.ws.CloseNow()
		case 2:
			c.yaz("exit\n")
			c.kapanmali(fmt.Sprintf("%d. tur: kabuk exit ile bitti", i))
		case 3:
			// Deftere girmemiş bağlantıyı kesme görmez; tek sayılı turlarda istem beklenmez.
			d.kopruBekle(i + 2)
			d.srv.BaglantilariKes(d.bir.ID)
			c.kapanisBekle(4403, "baglanti-kesildi")
		case 4:
			// Üst sınıra takılanlar da iz bırakmaz.
		}
	}
	// Açık bırakılanların sonuncusu deftere girmeden kesilirse açık kalır.
	d.kopruBekle(tur + 1)
	d.srv.BaglantilariKes("")
	d.kayitDogrula(tur + 1)
	http.DefaultClient.CloseIdleConnections()

	var sonra, sonraFD int
	var sonraCocuk []string
	for son := time.Now().Add(ustSure); time.Now().Before(son); time.Sleep(20 * time.Millisecond) {
		sonra, sonraFD, sonraCocuk = runtime.NumGoroutine(), acikDosyalar(t), cocuklar(t)
		if sonra <= once && sonraFD <= onceFD && len(sonraCocuk) <= onceCocuk {
			return
		}
	}
	t.Fatalf("%d açma kapamadan sonra goroutine %d → %d, dosya %d → %d, çocuk %d → %q\n%s\n%s", tur, once, sonra, onceFD, sonraFD, onceCocuk, sonraCocuk, acikDosyaDokumu(), yiginlar())
}

func TestKayittaYalnizcaBaglantiVar(t *testing.T) {
	t.Parallel()
	for kip, kur := range ikiKip {
		t.Run(kip, func(t *testing.T) {
			t.Parallel()
			kayittaYalnizcaBaglantiVar(t, kur(t))
		})
	}
}

func kayittaYalnizcaBaglantiVar(t *testing.T, d *duzenek) {
	t.Helper()
	c := d.bagla(d.bir, "&oturum=proje")
	const isaret = "gizli-parola-9f3a"
	c.yaz("echo " + isaret + " > /dev/null; printf 'OKU%s\\n' NDU\n")
	c.gelmeli("OKUNDU")
	c.gelmeli(isaret) // telefon görür
	c.metin(`{"tip":"boyut","sutun":91,"satir":31}`)
	c.metin("{" + isaret)
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
	d.kayitDogrula(1)

	metin := d.kayitMetni() + d.gunluk.metin() + d.cikti.metin()
	for _, iz := range []string{isaret, hex.EncodeToString([]byte(isaret)), base64.StdEncoding.EncodeToString([]byte(isaret)), "OKUNDU", "YAVER>", "bayt", "sutun"} {
		if strings.Contains(strings.ReplaceAll(metin, d.bir.ID, ""), iz) {
			t.Errorf("köprüden geçenin izi kayda düşmemeliydi: %q", iz)
		}
	}
	satirlar := regexp.MustCompile(`(?m)^.*olay=baglanti-.*$`).FindAllString(d.kayitMetni(), -1)
	kalip := regexp.MustCompile(`^zaman=\S+ olay=baglanti-(basladi cihaz=Bir cihazId=\w+ tur=terminal|bitti cihaz=Bir cihazId=\w+ tur=terminal sure=\d+s)$`)
	if len(satirlar) != 2 || !kalip.MatchString(satirlar[0]) || !kalip.MatchString(satirlar[1]) {
		t.Fatalf("kayıtta yalnızca cihaz, tür ve süre olmalıydı:\n%s", strings.Join(satirlar, "\n"))
	}
	if g := d.gunluk.metin(); g != "" {
		t.Fatalf("köprü günlüğe yazmamalıydı: %s", g)
	}
}

func TestBagliBilgisiUygulamayaGider(t *testing.T) {
	t.Parallel()
	d := kurTmuxsuz(t)
	c := d.bagla(d.bir, "")
	bekle(t, "bağlantı türüyle bildirilmeliydi", func() bool {
		return strings.Contains(d.cikti.metin(), `"bagliSayisi":1}`) && strings.Contains(d.cikti.metin(), `{"id":"nBir","ad":"Bir","isletimSistemi":"iOS","baglantilar":[{"tur":"terminal","baslangic":"`)
	})
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
	d.kayitDogrula(1)
}

func TestVarsayilanSureler(t *testing.T) {
	t.Parallel()
	// Servisin kapanışı 2,5 sn'ye sığmalıdır; kabuğun kendi kapanışı en çok 1 sn sürer.
	if k := Yeni(nil, nil); k.sureler.Kapanis > time.Second || k.sureler.sonSoz > time.Second {
		t.Fatalf("kapanış süreleri uzamamalıydı: %+v", k.sureler)
	}
}

// Servis, köprünün ondan beklediğini karşılar; uyuşmazlık main'de değil burada görünsün.
var _ Servis = (*servis.Servis)(nil)
