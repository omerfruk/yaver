package ekran

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
)

// sahteGirisler, Anahtar Zinciri'ni tutan uygulamanın ve servisin yerine geçer.
type sahteGirisler struct {
	kilit     sync.Mutex
	kayitli   bool
	kullanici string
	parola    string
	yanitYok  bool // uygulama yanıt vermiyor

	istenen  int
	verilen  [][]byte // köprüye verilen parola dilimleri
	saklanan []sahterfb.Giris
	// saklamayaGelen, köprünün Sakla'ya verdiği dilimlerin kendisidir (kopya değil).
	saklamayaGelen [][]byte
	silinen        []ileti.GirisSilmeNedeni
	olaylar        []string
}

func kayitliGirisler(parola string) *sahteGirisler {
	return &sahteGirisler{kayitli: true, kullanici: sahterfb.Kullanici, parola: parola}
}

func (g *sahteGirisler) bagla(k *Kopru) { k.girisler = g }

func (g *sahteGirisler) EkranGirisiKayitli() bool {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	return g.kayitli
}

func (g *sahteGirisler) KayitliEkranGirisi(ctx context.Context) (string, []byte, bool) {
	g.kilit.Lock()
	if !g.kayitli {
		g.kilit.Unlock()
		return "", nil, false
	}
	g.istenen++
	if g.yanitYok {
		g.kilit.Unlock()
		<-ctx.Done()
		return "", nil, false
	}
	defer g.kilit.Unlock()
	parola := []byte(g.parola)
	g.verilen = append(g.verilen, parola)
	return g.kullanici, parola, true
}

func (g *sahteGirisler) EkranGirisiSakla(kullanici string, parola []byte) {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	g.saklanan = append(g.saklanan, sahterfb.Giris{Kullanici: kullanici, Parola: string(parola)})
	g.saklamayaGelen = append(g.saklamayaGelen, parola)
}

func (g *sahteGirisler) EkranGirisiSil(neden ileti.GirisSilmeNedeni) {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	g.kayitli = false
	g.silinen = append(g.silinen, neden)
}

func (g *sahteGirisler) KayitliGirisOldu(cihazID string, basarili bool, neden string) {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	g.olaylar = append(g.olaylar, fmt.Sprintf("%v %s", basarili, neden))
}

// ozet, olanların tek satırlık dökümüdür: istek sayısı, saklananlar, silinenler, olaylar.
func (g *sahteGirisler) ozet() string {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	return fmt.Sprintf("istenen=%d saklanan=%v silinen=%v olaylar=%v", g.istenen, g.saklanan, g.silinen, g.olaylar)
}

func (g *sahteGirisler) bellekSilindi() bool {
	g.kilit.Lock()
	defer g.kilit.Unlock()
	for _, dilim := range append(slices.Clone(g.verilen), g.saklamayaGelen...) {
		if !bytes.Equal(dilim, make([]byte, len(dilim))) {
			return false
		}
	}
	return true
}

const sunucuIlkSozu = "ServerInit: 5120x2880 Ofis Mac'i"

// ekranSun, girişten sonra gerçek sunucu gibi ClientInit'i bekler ve ServerInit'i yollar.
func ekranSun(c net.Conn) {
	var paylasimli [1]byte
	if _, err := c.Read(paylasimli[:]); err != nil {
		return
	}
	_, _ = c.Write([]byte(sunucuIlkSozu))
	sahterfb.Bekle(c)
}

func dogruGiris() []sahterfb.Giris {
	return []sahterfb.Giris{{Kullanici: sahterfb.Kullanici, Parola: sahterfb.Parola}}
}

func TestKayitliGirisleTelefonParolasizGirer(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := kayitliGirisler(sahterfb.Parola)
	d := kur(t, rfb.Adres(), g.bagla)

	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	// Telefonun gördüğü selam giriş istemez: sürüm, tek tür "None", sonuç tamam.
	c.bekle([]byte("RFB 003.008\n"))
	c.yolla([]byte("RFB 003.008\n"))
	c.bekle([]byte{1, 1})
	c.yolla([]byte{1})
	c.bekle([]byte{0, 0, 0, 0})
	c.yolla([]byte{1}) // ClientInit
	c.bekle([]byte(sunucuIlkSozu))

	if !slices.Equal(rfb.Denemeler(), dogruGiris()) {
		t.Fatalf("Mac'e kayıtlı bilgiyle bir kez girilmeliydi: %q", rfb.Denemeler())
	}
	if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[] olaylar=[true ]" {
		t.Fatalf("kayıt ne yeniden saklanmalı ne silinmeliydi: %s", o)
	}
	bekle(t, "köprüye verilen parola girişten sonra bellekten silinmeliydi", g.bellekSilindi)
}

// Parola telefona hiçbir biçimde geri gitmez: telefonun aldığı baytlar yalnızca selam ve
// Mac'in girişten sonra yolladıklarıdır.
func TestParolaTelefonaDonmez(t *testing.T) {
	t.Parallel()
	for ad, ileti := range map[string]string{
		"kayıtlı": kayitliIleti, "formdan": girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true),
	} {
		t.Run(ad, func(t *testing.T) {
			t.Parallel()
			d := kur(t, sahterfb.Baslat(t, func(c net.Conn) { _, _ = c.Write([]byte(sunucuIlkSozu)) }).Adres(),
				kayitliGirisler(sahterfb.Parola).bagla)
			c := d.bagla(d.bir)
			c.metinYolla(ileti)
			var alinan []byte
			ctx, iptal := context.WithTimeout(context.Background(), ustSure)
			defer iptal()
			for len(alinan) < surumBoyu {
				_, veri, err := c.ws.Read(ctx)
				if err != nil {
					t.Fatal(err)
				}
				alinan = append(alinan, veri...)
			}
			c.yolla([]byte(rfbSurumu))
			c.yolla([]byte{1})
			kod, neden := c.kapanis()
			alinan = append(alinan, c.artan...)
			if beklenen := rfbSurumu + "\x01\x01\x00\x00\x00\x00" + sunucuIlkSozu; string(alinan) != beklenen || kod != 1000 {
				t.Fatalf("telefon yalnızca selamı ve Mac'in yolladığını almalıydı: %q (%d %s)", alinan, kod, neden)
			}
			for _, iz := range parolaIzleri() {
				if bytes.Contains(alinan, []byte(iz)) || strings.Contains(neden, iz) {
					t.Fatalf("parolanın izi telefona gitmemeliydi: %q", iz)
				}
			}
		})
	}
}

func parolaIzleri() []string {
	p := []byte(sahterfb.Parola)
	return []string{
		sahterfb.Parola, "Gizli", hex.EncodeToString(p),
		base64.StdEncoding.EncodeToString(p), base64.RawURLEncoding.EncodeToString(p),
	}
}

// Mac art arda yanlış girişte hesabı bekletir. Kayıtlı parola yanlışsa aynı anda kaç telefon
// bağlanırsa bağlansın bir kez denenir, silinir ve bir daha kullanılmaz.
func TestKayitliParolaYanlissaTekDeneme(t *testing.T) {
	t.Parallel()
	izin := make(chan struct{})
	rfb := sahterfb.Baslat(t, ekranSun, sahterfb.GirisiBeklet(izin))
	g := kayitliGirisler("eskimis-parola")
	d := kur(t, rfb.Adres(), g.bagla)

	// Telefon başına iki bağlantı sınırı vardır; iki telefondan ikişer bağlantı açılır.
	var telefonlar []*telefon
	for _, kim := range []cihaz{d.bir, d.iki, d.bir, d.iki} {
		telefonlar = append(telefonlar, d.bagla(kim))
	}
	for _, c := range telefonlar {
		c.metinYolla(kayitliIleti)
	}
	// İlk deneme Mac'te yanıt bekliyor; öbür üçü köprüde, Ekran Paylaşma'ya bağlanmış duruyor.
	bekle(t, "ilk deneme Mac'e ulaşmalıydı", func() bool { return len(rfb.Denemeler()) == 1 && rfb.Acik() == 4 })
	// Sıraya girmeyen bir bağlantı bu sürede aynı parolayı Mac'e yollamış olurdu.
	time.Sleep(200 * time.Millisecond)
	if n := len(rfb.Denemeler()); n != 1 || !strings.HasPrefix(g.ozet(), "istenen=1 ") {
		t.Fatalf("ilk denemenin sonucu beklenmeden ikincisi yapılmamalıydı: %d deneme, %s", n, g.ozet())
	}
	close(izin)

	kodlar := map[string]int{}
	for _, c := range telefonlar {
		kod, neden := c.kapanis()
		kodlar[fmt.Sprintf("%d %s", kod, neden)]++
		if len(c.artan) != 0 {
			t.Fatalf("giriş olmadan telefona veri gitmemeliydi: %q", c.artan)
		}
	}
	if kodlar["4462 kayitli-giris-gecersiz"] != 1 || kodlar["4460 giris-gerekli"] != 3 {
		t.Fatalf("biri kaydın geçersizliğini, öbürleri giriş gerektiğini öğrenmeliydi: %v", kodlar)
	}
	if n := len(rfb.Denemeler()); n != 1 {
		t.Fatalf("yanlış parola Mac'e bir kez gitmeliydi: %d", n)
	}
	if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[gecersiz] olaylar=[false reddedildi]" {
		t.Fatalf("kayıt silinmeli ve bir daha istenmemeliydi: %s", o)
	}

	// Kayıt silindikten sonra "kayıtlı" diyen telefon Mac'e hiç gitmez.
	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	c.kapanisBekle(4460, "giris-gerekli")
	if n := len(rfb.Denemeler()); n != 1 {
		t.Fatalf("silinen kayıt yeniden denenmemeliydi: %d", n)
	}
	// Kullanıcı formdan doğrusunu yazınca girer ve yenisi saklanır.
	d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true))
	if !strings.Contains(g.ozet(), "saklanan=[{mac-kullanicisi "+sahterfb.Parola+"}]") {
		t.Fatalf("doğrulanan yeni bilgi saklanmalıydı: %s", g.ozet())
	}
	bekle(t, "parolalar bellekten silinmeliydi", g.bellekSilindi)
}

func TestMacGirisTurunuSunmuyorsa(t *testing.T) {
	t.Parallel()
	for ad, guvenlik := range map[string]string{
		"başka türler":      "\x03\x21\x24\x23",
		"yalnızca parola":   "\x01\x02",
		"hiç tür yok":       "\x00\x00\x00\x00\x1aToo many security failures",
		"neden yarım kalır": "\x00\x00\x00",
	} {
		t.Run(ad, func(t *testing.T) {
			t.Parallel()
			rfb := sahterfb.Baslat(t, ekranSun, sahterfb.GuvenlikIle(guvenlik))
			g := kayitliGirisler(sahterfb.Parola)
			d := kur(t, rfb.Adres(), g.bagla, func(k *Kopru) { k.sureler.macGirisi = 300 * time.Millisecond })

			c := d.bagla(d.bir)
			c.metinYolla(kayitliIleti)
			c.kapanisBekle(4462, "kayitli-giris-gecersiz")
			if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[gecersiz] olaylar=[false tur-yok]" {
				t.Fatalf("kayıt kullanılmaz olmalıydı: %s", o)
			}

			// Formdan gelen bilgi de gidemez; telefon nedenini öğrenir.
			c = d.bagla(d.bir)
			c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true))
			c.kapanisBekle(4463, "giris-desteklenmiyor")
			if len(rfb.Denemeler()) != 0 || strings.Contains(g.ozet(), "saklanan=[{") {
				t.Fatalf("giriş bilgisi yollanmamalı ve saklanmamalıydı: %s", g.ozet())
			}
			bekle(t, "parolalar bellekten silinmeliydi", g.bellekSilindi)
		})
	}
}

func TestMacGirisiYaridaKeserse(t *testing.T) {
	t.Parallel()
	t.Run("giriş bilgisi gitmeden", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, ekranSun, sahterfb.SelamdaKes())
		g := kayitliGirisler(sahterfb.Parola)
		d := kur(t, rfb.Adres(), g.bagla)
		c := d.bagla(d.bir)
		c.metinYolla(kayitliIleti)
		c.kapanisBekle(1000, "oturum-bitti")
		// Parola denenmedi; kayıt hakkında bir şey öğrenilmedi.
		if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[] olaylar=[]" {
			t.Fatalf("denenmemiş kayıt silinmemeliydi: %s", o)
		}
		bekle(t, "parola bellekten silinmeliydi", g.bellekSilindi)
	})
	t.Run("giriş bilgisi gittikten sonra", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, ekranSun, sahterfb.GiristeKes())
		g := kayitliGirisler(sahterfb.Parola)
		d := kur(t, rfb.Adres(), g.bagla)
		c := d.bagla(d.bir)
		c.metinYolla(kayitliIleti)
		c.kapanisBekle(4462, "kayitli-giris-gecersiz")
		// Mac denemeyi yanlış saymış olabilir; aynı kayıt ikinci kez yollanmaz.
		if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[gecersiz] olaylar=[false kesildi]" {
			t.Fatalf("yanıtsız kalan deneme kaydı kullanılmaz kılmalıydı: %s", o)
		}
		c = d.bagla(d.bir)
		c.metinYolla(kayitliIleti)
		c.kapanisBekle(4460, "giris-gerekli")
		if n := len(rfb.Denemeler()); n != 1 {
			t.Fatalf("tek deneme yapılmalıydı: %d", n)
		}
	})
	t.Run("formdan girerken", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, ekranSun, sahterfb.GiristeKes())
		g := &sahteGirisler{}
		d := kur(t, rfb.Adres(), g.bagla)
		c := d.bagla(d.bir)
		c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true))
		c.kapanisBekle(1000, "oturum-bitti")
		if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[] olaylar=[]" {
			t.Fatalf("doğrulanmamış bilgi saklanmamalıydı: %s", o)
		}
	})
	t.Run("Mac yanıt vermezse", func(t *testing.T) {
		t.Parallel()
		// Selamını yollayıp susan sunucu: giriş süresi dolunca köprü bekletmez.
		dinleyici, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = dinleyici.Close() })
		go func() {
			var acik []net.Conn
			for {
				c, err := dinleyici.Accept()
				if err != nil {
					for _, c := range acik {
						_ = c.Close()
					}
					return
				}
				acik = append(acik, c)
			}
		}()
		g := kayitliGirisler(sahterfb.Parola)
		d := kur(t, dinleyici.Addr().String(), g.bagla, func(k *Kopru) { k.sureler.macGirisi = 100 * time.Millisecond })
		c := d.bagla(d.bir)
		c.metinYolla(kayitliIleti)
		c.kapanisBekle(1000, "oturum-bitti")
		if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[] olaylar=[]" {
			t.Fatalf("denenmemiş kayıt silinmemeliydi: %s", o)
		}
	})
}

// Uygulama çalışmıyorsa ya da Anahtar Zinciri yanıt vermiyorsa telefon bekletilmez, giriş
// sayfasına düşer; Mac'e hiçbir deneme gitmez ve kayıt yerinde kalır.
func TestUygulamaYanitVermezseFormaDusulur(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := kayitliGirisler(sahterfb.Parola)
	g.yanitYok = true
	d := kur(t, rfb.Adres(), g.bagla, func(k *Kopru) { k.sureler.uygulama = 50 * time.Millisecond })

	basla := time.Now()
	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	c.kapanisBekle(4460, "giris-gerekli")
	if gecen := time.Since(basla); gecen > 3*time.Second {
		t.Fatalf("telefon süre sınırından uzun bekletilmemeliydi: %v", gecen)
	}
	if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[] olaylar=[]" || len(rfb.Denemeler()) != 0 {
		t.Fatalf("Mac'e gidilmemeli, kayıt silinmemeliydi: %s", o)
	}
	// Form yine çalışır.
	d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true))
}

func TestKayitYokkenKayitliIstenirse(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := &sahteGirisler{}
	d := kur(t, rfb.Adres(), g.bagla)
	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	c.kapanisBekle(4460, "giris-gerekli")
	if len(rfb.Denemeler()) != 0 {
		t.Fatal("kayıt yokken Mac'e giriş denenmemeliydi")
	}
}

func TestFormdanGiris(t *testing.T) {
	t.Parallel()
	t.Run("hatırla açıkken doğrulanan bilgi saklanır", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, ekranSun)
		g := &sahteGirisler{}
		d := kur(t, rfb.Adres(), g.bagla)
		c := d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true))
		c.yolla([]byte{1})
		c.bekle([]byte(sunucuIlkSozu))
		if o := g.ozet(); o != "istenen=0 saklanan=[{mac-kullanicisi "+sahterfb.Parola+"}] silinen=[] olaylar=[]" {
			t.Fatalf("Mac'in kabul ettiği bilgi bir kez saklanmalıydı: %s", o)
		}
		bekle(t, "köprüdeki parola bellekten silinmeliydi", g.bellekSilindi)
	})
	t.Run("hatırla kapalıyken saklanmaz", func(t *testing.T) {
		t.Parallel()
		g := &sahteGirisler{}
		d := kur(t, sahterfb.Baslat(t, ekranSun).Adres(), g.bagla)
		d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
		if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[] olaylar=[]" {
			t.Fatalf("hatırla kapalıyken hiçbir şey saklanmamalıydı: %s", o)
		}
	})
	t.Run("hatırla kapalıyken eski kayıt da silinir", func(t *testing.T) {
		t.Parallel()
		g := kayitliGirisler(sahterfb.Parola)
		d := kur(t, sahterfb.Baslat(t, ekranSun).Adres(), g.bagla)
		d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
		if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[unutuldu] olaylar=[]" {
			t.Fatalf("eski kayıt unutulmalıydı: %s", o)
		}
	})
	t.Run("yanlış parola saklanmaz, nedeni telefona söylenir", func(t *testing.T) {
		t.Parallel()
		rfb := sahterfb.Baslat(t, ekranSun)
		g := kayitliGirisler(sahterfb.Parola)
		d := kur(t, rfb.Adres(), g.bagla)
		c := d.bagla(d.bir)
		c.metinYolla(girisIletisi(sahterfb.Kullanici, "yanlis-parola", true))
		c.kapanisBekle(4461, "giris-reddedildi")
		// Formdaki yanlış, kayıtlı olanı etkilemez.
		if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[] olaylar=[]" || len(rfb.Denemeler()) != 1 || len(c.artan) != 0 {
			t.Fatalf("yanlış bilgi saklanmamalı, kayıt silinmemeliydi: %s", o)
		}
	})
}

func TestGirisIletisiGecersizse(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := kayitliGirisler(sahterfb.Parola)
	d := kur(t, rfb.Adres(), g.bagla)
	b64 := base64.StdEncoding.EncodeToString
	ornekler := map[string]string{
		"json değil":           "merhaba",
		"nesne değil":          `["giris"]`,
		"tip yok":              `{"kayitli":true}`,
		"başka tip":            `{"tip":"boyut","kayitli":true}`,
		"boş nesne":            `{"tip":"giris"}`,
		"kayıtlı ve parola":    `{"tip":"giris","kayitli":true,"kullanici":"a","parola":"` + b64([]byte("b")) + `"}`,
		"kayıtlı ve hatırla":   `{"tip":"giris","kayitli":true,"hatirla":true}`,
		"kayıtlı metin":        `{"tip":"giris","kayitli":"evet"}`,
		"ad yok":               `{"tip":"giris","parola":"` + b64([]byte("b")) + `"}`,
		"ad boş":               `{"tip":"giris","kullanici":"","parola":"` + b64([]byte("b")) + `"}`,
		"ad çok uzun":          girisIletisi(strings.Repeat("a", 256), "b", false),
		"parola yok":           `{"tip":"giris","kullanici":"a"}`,
		"parola boş":           `{"tip":"giris","kullanici":"a","parola":""}`,
		"parola düz metin":     `{"tip":"giris","kullanici":"a","parola":"düz metin!"}`,
		"parola sayı":          `{"tip":"giris","kullanici":"a","parola":12345678}`,
		"parolada sıfır baytı": girisIletisi("a", "b\x00c", false),
		"çok büyük":            girisIletisi("a", strings.Repeat("p", 4000), false),
	}
	for ad, ileti := range ornekler {
		// Sırayla: telefon başına bağlantı sınırı, koşut açılanların en eskisini kapatırdı.
		t.Run(ad, func(t *testing.T) {
			c := d.bagla(d.bir)
			c.metinYolla(ileti)
			c.kapanisBekle(4400, "giris-gecersiz")
		})
	}
	t.Run("ikili ileti", func(t *testing.T) {
		c := d.bagla(d.iki)
		c.yolla([]byte(kayitliIleti))
		c.kapanisBekle(4400, "giris-gecersiz")
	})
	if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[] olaylar=[]" || len(rfb.Denemeler()) != 0 {
		t.Errorf("geçersiz iletiyle hiçbir giriş denenmemeliydi: %s", o)
	}
}

func TestSusanTelefonBeklenmez(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	d := kur(t, rfb.Adres(), func(k *Kopru) { k.sureler.ilkIleti = 80 * time.Millisecond })

	// Giriş iletisini hiç yollamayan telefon.
	c := d.bagla(d.bir)
	if kod, _ := c.kapanis(); kod != -1 {
		t.Fatalf("susan telefonun bağlantısı bırakılmalıydı: %d", kod)
	}
	// Girip RFB selamını sürdürmeyen telefon.
	c = d.bagla(d.bir)
	c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
	c.bekle([]byte(rfbSurumu))
	if kod, _ := c.kapanis(); kod != -1 {
		t.Fatalf("selamı yarıda bırakan telefonun bağlantısı bırakılmalıydı: %d", kod)
	}
	bekle(t, "Ekran Paylaşma'daki bağlantılar kapanmalıydı", func() bool { return rfb.Acik() == 0 })
}

func TestTelefonSelamiBozuksa(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, ekranSun).Adres())
	for ad, yolla := range map[string]func(c *telefon){
		"eski sürüm":    func(c *telefon) { c.yolla([]byte("RFB 003.003\n")) },
		"başka tür":     func(c *telefon) { c.yolla([]byte(rfbSurumu)); c.bekle([]byte{1, 1}); c.yolla([]byte{30}) },
		"metin iletisi": func(c *telefon) { c.metinYolla(rfbSurumu) },
	} {
		t.Run(ad, func(t *testing.T) {
			c := d.bagla(d.bir)
			c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
			c.bekle([]byte(rfbSurumu))
			yolla(c)
			c.kapanisBekle(4400, "giris-gecersiz")
		})
	}
}

// Telefon selamın parçalarını tek iletide ya da bayt bayt yollayabilir; sonrasındaki baytlar
// kaybolmadan Mac'e geçer.
func TestTelefonSelamiParcaliGelebilir(t *testing.T) {
	t.Parallel()
	d := kur(t, sahterfb.Baslat(t, sahterfb.Yanki).Adres())
	t.Run("tek iletide", func(t *testing.T) {
		c := d.bagla(d.bir)
		c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
		c.yolla([]byte(rfbSurumu + "\x01" + "ardından gelen"))
		c.bekle([]byte(rfbSurumu + "\x01\x01\x00\x00\x00\x00" + "ardından gelen"))
	})
	t.Run("bayt bayt", func(t *testing.T) {
		c := d.bagla(d.bir)
		c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola, false))
		for _, b := range []byte(rfbSurumu + "\x01" + "son") {
			c.yolla(nil)
			c.yolla([]byte{b})
		}
		c.bekle([]byte(rfbSurumu + "\x01\x01\x00\x00\x00\x00" + "son"))
	})
}

// Tanınmayan, bağlantısı kesilmiş ya da bileti başka türden olan cihaz kayıtlı girişi tetikleyemez.
func TestKayitliGirisiYalnizcaGecerliBiletTetikler(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := kayitliGirisler(sahterfb.Parola)
	d := kur(t, rfb.Adres(), g.bagla)

	kullanilmis := d.bilet(d.bir)
	c := d.biletleBagla(d.bir, kullanilmis)
	_ = c.ws.Close(websocket.StatusNormalClosure, "")
	kesileninBileti := d.bilet(d.bir)
	d.srv.BaglantilariKes(d.bir.ID)
	terminalBileti, err := d.srv.BiletVer(d.bir.ID, gecis.TurTerminal)
	if err != nil {
		t.Fatal(err)
	}

	baslik := func(ad string, degerler ...string) func(*websocket.DialOptions) {
		return func(o *websocket.DialOptions) { o.HTTPHeader[ad] = degerler }
	}
	for ad, o := range map[string]struct {
		sorgu    string
		degistir func(*websocket.DialOptions)
	}{
		"bilet yok":                   {"", nil},
		"kesilen telefonun bileti":    {"?bilet=" + kesileninBileti, nil},
		"tanınmayan cihaz":            {"?bilet=" + d.bilet(d.bir), baslik("X-Forwarded-For", "100.64.0.99")},
		"başka telefonun bileti":      {"?bilet=" + d.bilet(d.bir), baslik("X-Forwarded-For", d.iki.Adres)},
		"terminal bileti":             {"?bilet=" + terminalBileti, nil},
		"kullanılmış bilet":           {"?bilet=" + kullanilmis, nil},
		"yabancı kaynak":              {"?bilet=" + d.bilet(d.bir), baslik("Origin", "https://yabanci.example")},
		"başka Tailscale kullanıcısı": {"?bilet=" + d.bilet(d.bir), baslik("Tailscale-User-Login", "baska@example.com")},
	} {
		var degistir []func(*websocket.DialOptions)
		if o.degistir != nil {
			degistir = append(degistir, o.degistir)
		}
		ws, yanit, err := d.cevir(d.bir, o.sorgu, degistir...)
		if err == nil {
			// Yükseltilse bile giriş iletisi kabul edilmemelidir.
			yabanci := &telefon{t: t, ws: ws}
			yabanci.metinYolla(kayitliIleti)
			if kod, _ := yabanci.kapanis(); kod == 1000 || len(yabanci.artan) != 0 {
				t.Errorf("%s: köprü açılmamalıydı (%d)", ad, kod)
			}
			continue
		}
		if yanit == nil || yanit.StatusCode != http.StatusForbidden {
			t.Errorf("%s: istek reddedilmeliydi: %v", ad, err)
		}
	}
	if o := g.ozet(); o != "istenen=0 saklanan=[] silinen=[] olaylar=[]" || len(rfb.Denemeler()) != 0 {
		t.Fatalf("yetkisiz istek kayıtlı girişi tetiklememeliydi: %s, %d deneme", o, len(rfb.Denemeler()))
	}

	// Aynı kayıt, geçerli biletle çalışır.
	c = d.gir(d.bir, kayitliIleti)
	c.yolla([]byte{1})
	c.bekle([]byte(sunucuIlkSozu))
}

// Giriş sürerken bağlantı kesilirse köprü de kesilir; yarıda kalan deneme kaydı silmez.
func TestGirisSirasindaKesilirse(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	g := kayitliGirisler(sahterfb.Parola)
	g.yanitYok = true
	d := kur(t, rfb.Adres(), g.bagla, func(k *Kopru) { k.sureler.uygulama = ustSure })
	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	bekle(t, "kayıtlı bilgi istenmeliydi", func() bool { return strings.HasPrefix(g.ozet(), "istenen=1") })
	d.srv.BaglantilariKes(d.bir.ID)
	c.kapanisBekle(4403, "baglanti-kesildi")
	if o := g.ozet(); o != "istenen=1 saklanan=[] silinen=[] olaylar=[]" {
		t.Fatalf("kesilen giriş kaydı değiştirmemeliydi: %s", o)
	}
	bekle(t, "Ekran Paylaşma ucu kapanmalıydı", func() bool { return rfb.Acik() == 0 })
}

func TestGirisKapanisKodlari(t *testing.T) {
	t.Parallel()
	var alinan []string
	for _, k := range []kopru.Kapanis{girisGerekli, girisRet, kayitliGirisGecersiz, girisDesteklenmiyor, girisGecersiz} {
		alinan = append(alinan, fmt.Sprintf("%d %s", int(k.Kod), k.Neden))
	}
	beklenen := "4460 giris-gerekli, 4461 giris-reddedildi, 4462 kayitli-giris-gecersiz, 4463 giris-desteklenmiyor, 4400 giris-gecersiz"
	if strings.Join(alinan, ", ") != beklenen {
		t.Errorf("giriş kapanışları telefon arayüzüyle ortaktır, değişmemeliydi: %s", alinan)
	}
}

// uygulamaOl, servisin uygulamadan istediği giriş bilgisini Anahtar Zinciri'nden okunmuş gibi
// yanıtlar; servisin sildirdiği kaydı da siler.
func (d *duzenek) uygulamaOl(parola string) {
	d.srv.EkranGirisiBildirildi(true)
	go func() {
		yanitlanan := 0
		for d.t.Context().Err() == nil {
			satirlar := strings.Split(d.cikti.metin(), "\n")
			for _, satir := range satirlar[min(yanitlanan, len(satirlar)):] {
				if no, tamam := strings.CutPrefix(satir, `{"tip":"ekranGirisiIste","istek":"`); tamam {
					d.srv.EkranGirisiYanitlandi(strings.TrimSuffix(no, `"}`), sahterfb.Kullanici, []byte(parola))
				}
			}
			yanitlanan = len(satirlar) - 1
			time.Sleep(2 * time.Millisecond)
		}
	}()
}

// Gerçek servisle, uçtan uca: parola ve kullanıcı adı kayda, günlüğe ve kapanış nedenlerine
// düşmez; uygulamaya yalnızca saklama iletisinde gider. Kayıtta yalnızca girişin sonucu durur.
func TestParolaVeAdKaydaDusmez(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	d := kur(t, rfb.Adres())
	var nedenler []string
	kapat := func(c *telefon) {
		_ = c.ws.Close(websocket.StatusNormalClosure, "")
	}

	// Formdan yanlış, sonra doğru ve "hatırla" açık.
	c := d.bagla(d.bir)
	c.metinYolla(girisIletisi(sahterfb.Kullanici, sahterfb.Parola+"-yanlis", true))
	kod, neden := c.kapanis()
	nedenler = append(nedenler, fmt.Sprint(kod, neden))
	kapat(d.gir(d.bir, girisIletisi(sahterfb.Kullanici, sahterfb.Parola, true)))
	bekle(t, "doğrulanan bilgi uygulamaya gitmeliydi", func() bool { return strings.Contains(d.cikti.metin(), `"tip":"ekranGirisiSakla"`) })

	// Kayıtlı bilgiyle doğru giriş.
	d.uygulamaOl(sahterfb.Parola)
	c = d.gir(d.bir, kayitliIleti)
	c.yolla([]byte{1})
	c.bekle([]byte(sunucuIlkSozu))
	kapat(c)
	d.kayitDogrulaBiten(3)

	metin := d.kayitMetni() + d.gunluk.metin()
	for _, iz := range append(parolaIzleri(), sahterfb.Kullanici, "yanlis") {
		if strings.Contains(metin, iz) {
			t.Errorf("kayıtta ve günlükte %q olmamalıydı:\n%s", iz, metin)
		}
		for _, n := range nedenler {
			if strings.Contains(n, iz) {
				t.Errorf("kapanış nedeninde %q olmamalıydı: %s", iz, n)
			}
		}
	}
	if !strings.Contains(d.kayitMetni(), "olay=kayitli-giris-basarili cihaz=Bir cihazId="+d.bir.ID+"\n") {
		t.Errorf("kayıtlı girişin sonucu kayda geçmeliydi:\n%s", d.kayitMetni())
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(sahterfb.Parola))
	saklama := 0
	for satir := range strings.Lines(d.cikti.metin()) {
		sakla := strings.HasPrefix(satir, `{"tip":"ekranGirisiSakla"`)
		if strings.Contains(satir, b64) != sakla || strings.Contains(satir, sahterfb.Parola) || strings.Contains(satir, "yanlis") {
			t.Errorf("parola uygulamaya yalnızca saklama iletisinde ve bir kez gitmeliydi: %s", satir)
		}
		if sakla {
			saklama++
		}
	}
	if saklama != 1 || len(rfb.Denemeler()) != 3 {
		t.Fatalf("bir saklama ve üç deneme bekleniyordu: %d, %d", saklama, len(rfb.Denemeler()))
	}
}

// Gerçek servisle: kayıtlı parola yanlış çıkınca uygulamaya sildirilir, kayda yalnızca neden
// geçer ve sıradaki bilet "sor" der.
func TestKayitliGirisGecersizlesinceUygulamaSiler(t *testing.T) {
	t.Parallel()
	rfb := sahterfb.Baslat(t, ekranSun)
	d := kur(t, rfb.Adres())
	d.uygulamaOl("eskimis-parola")
	if kip := d.girisKipi(d.bir); kip != "kayitli" {
		t.Fatalf("kayıt varken bilet kayitli demeliydi: %q", kip)
	}
	c := d.bagla(d.bir)
	c.metinYolla(kayitliIleti)
	c.kapanisBekle(4462, "kayitli-giris-gecersiz")
	bekle(t, "uygulamaya sildirilmeliydi", func() bool {
		return strings.Contains(d.cikti.metin(), `{"tip":"ekranGirisiSil","neden":"gecersiz"}`)
	})
	if kip := d.girisKipi(d.bir); kip != "sor" {
		t.Fatalf("geçersizleşen kayıttan sonra bilet sor demeliydi: %q", kip)
	}
	kayit := d.kayitMetni()
	if !strings.Contains(kayit, "olay=kayitli-giris-basarisiz cihaz=Bir cihazId="+d.bir.ID+" neden=reddedildi\n") ||
		strings.Contains(kayit, "eskimis") || strings.Contains(kayit, sahterfb.Kullanici) {
		t.Fatalf("kayıtta yalnızca sonuç ve neden olmalıydı:\n%s", kayit)
	}
	if n := len(rfb.Denemeler()); n != 1 {
		t.Fatalf("tek deneme yapılmalıydı: %d", n)
	}
}
