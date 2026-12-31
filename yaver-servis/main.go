package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/api"
	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/ekran"
	"github.com/omerfruk/yaver/yaver-servis/internal/ileti"
	"github.com/omerfruk/yaver/yaver-servis/internal/iterm"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencereac"
	"github.com/omerfruk/yaver/yaver-servis/internal/servis"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminalkoprusu"
)

//go:embed web
var gomuluWeb embed.FS

var surum = "gelistirme"

const (
	varsayilanPort = 7717
	disKapi        = 7443 // serve'ün dışarı açtığı kapı; Host, Origin ve CSP de buna göre denetlenir
	azamiKapi      = 65535
)

// Uygulama stdin'i kapattıktan 2 sn sonra SIGTERM, ondan 1 sn sonra SIGKILL yollar. Toplam
// süre SIGKILL'e yetişmemeli; olağan kapanış zaten onda birkaç saniyede biter.
const (
	varsayilanKapanisSuresi = 2500 * time.Millisecond
	httpKapanisSuresi       = 1 * time.Second
)

// ortam, testlerin gerçek Tailscale'e, gerçek Ekran Paylaşma'ya, kullanıcının tmux sunucusuna
// ve gerçek sürelere dokunmadan çalışması için değişebilen parçalardır.
type ortam struct {
	kapanisSuresi time.Duration
	tailnet       []tailnet.Secenek
	ekran         []ekran.Secenek
	terminal      []terminal.Secenek
	pano          []pano.Secenek
	orca          servis.Orca                                       // nil: Orca'ya bakılmaz
	pencereler    servis.Pencereler                                 // nil: açık pencerelere bakılmaz
	kapiAcik      func(ctx context.Context, kapi int) (bool, error) // nil: bu Mac'in kapılarına bakılır
}

type bayraklar struct {
	port       int
	disKapi    int
	gelistirme bool
	surum      bool
	veri       string
	tmuxSoket  string
	dosyaKok   string
	panoAdi    string
}

func main() {
	if len(os.Args) == 4 && os.Args[1] == "pencere" {
		os.Exit(pencereGoster(os.Args[2], os.Args[3]))
	}
	orca := ajan.YeniOrca()
	os.Exit(calistir(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, ortam{kapanisSuresi: varsayilanKapanisSuresi, orca: orca, pencereler: pencere.Yeni(pencere.Yansitanlar(iterm.Yeni(), orca))}))
}

// pencereGoster, uygulamanın terminal penceresinde çalıştırdığı alt komuttur; servis başlatmaz.
func pencereGoster(mac, id string) int {
	err := pencereac.Goster(context.Background(), pencereac.Istek{
		Mac: mac, ID: id, Durum: tailnet.Yeni().Durum, Kapi: disKapi, Girdi: os.Stdin, Cikti: os.Stdout, Ham: pencereac.HamKip,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// bayraklariCoz'un tamam değeri yanlışsa servis çalışmadan kod ile çıkılır.
func bayraklariCoz(argumanlar []string, stderr io.Writer) (b bayraklar, kod int, tamam bool) {
	kume := flag.NewFlagSet("yaver-servis", flag.ContinueOnError)
	kume.SetOutput(stderr)
	kume.IntVar(&b.port, "port", varsayilanPort, "dinlenecek yerel TCP portu (0–65535)")
	kume.IntVar(&b.disKapi, "dis-kapi", disKapi, "Tailscale'in dışarı açacağı kapı (yalnızca --gelistirme ile)")
	kume.BoolVar(&b.gelistirme, "gelistirme", false, "geliştirme kipinde çalıştır")
	kume.BoolVar(&b.surum, "surum", false, "sürüm bilgisini yazdır ve çık")
	kume.StringVar(&b.veri, "veri", "", "ayarların ve kaydın tutulacağı klasör")
	kume.StringVar(&b.tmuxSoket, "tmux-soket", "", "oturumları bu adla ayrı bir tmux sunucusunda aç (yalnızca --gelistirme ile)")
	kume.StringVar(&b.dosyaKok, "dosya-kok", "", "ortak klasör olarak İndirilenler/Yaver yerine bu klasörü kullan (yalnızca --gelistirme ile)")
	kume.StringVar(&b.panoAdi, "pano-adi", "", "metin panosu olarak bu macOS panosunu kullan: general, find, font, ruler (yalnızca --gelistirme ile)")

	hatali := func(bicim string, degerler ...any) (bayraklar, int, bool) {
		fmt.Fprintf(stderr, bicim+"\n", degerler...)
		return b, 2, false
	}
	if err := kume.Parse(argumanlar); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return b, 0, false
		}
		return b, 2, false
	}
	if kume.NArg() > 0 {
		return hatali("beklenmeyen argüman: %s", kume.Arg(0))
	}
	if b.port < 0 || b.port > azamiKapi {
		return hatali("geçersiz port: %d (0 ile %d arasında olmalıdır)", b.port, azamiKapi)
	}
	verildi := map[string]bool{}
	kume.Visit(func(f *flag.Flag) { verildi[f.Name] = true })
	if verildi["dis-kapi"] && !b.gelistirme {
		// Telefondaki adres ve öbür Mac'lerin bu Mac'i bulması tek ve sabit kapıya dayanır.
		return hatali("--dis-kapi yalnızca --gelistirme ile kullanılabilir")
	}
	if b.disKapi < 1 || b.disKapi > azamiKapi {
		return hatali("geçersiz dış kapı: %d (1 ile %d arasında olmalıdır)", b.disKapi, azamiKapi)
	}
	if verildi["veri"] && b.veri == "" {
		// Boş değişkenle çağıran bir betik sessizce kullanıcının gerçek klasörüne yazmasın.
		return hatali("--veri boş olamaz")
	}
	if verildi["tmux-soket"] {
		if !b.gelistirme {
			// Kullanıcı oturumlarını kendi tmux'unda arar; ayrı sunucudakileri göremezdi.
			return hatali("--tmux-soket yalnızca --gelistirme ile kullanılabilir")
		}
		if !tmuxSoketiGecerli(b.tmuxSoket) {
			return hatali("geçersiz tmux soketi: %q", b.tmuxSoket)
		}
	}
	if verildi["dosya-kok"] {
		if !b.gelistirme {
			// Telefondan gelen dosyayı kullanıcı İndirilenler'de arar; başka yere yazan servis onu saklardı.
			return hatali("--dosya-kok yalnızca --gelistirme ile kullanılabilir")
		}
		if !filepath.IsAbs(b.dosyaKok) {
			return hatali("geçersiz ortak klasör: %q (tam yol olmalıdır)", b.dosyaKok)
		}
	}
	if verildi["pano-adi"] {
		if !b.gelistirme {
			return hatali("--pano-adi yalnızca --gelistirme ile kullanılabilir")
		}
		if !pano.AdGecerli(b.panoAdi) {
			return hatali("geçersiz pano adı: %q", b.panoAdi)
		}
	}
	return b, 0, true
}

// dosyaKokuSec, geliştirme kipinde ortak klasörü veri klasörünün altına alır: denemeler,
// bayrağı unutulsa bile kullanıcının gerçek İndirilenler/Yaver klasörüne yazmaz.
func dosyaKokuSec(b bayraklar, veriKlasoru string) (string, error) {
	switch {
	case b.dosyaKok != "":
		return b.dosyaKok, nil
	case b.gelistirme:
		return filepath.Join(veriKlasoru, "dosyalar"), nil
	default:
		return dosya.VarsayilanKok()
	}
}

// panoSec, geliştirme kipinde pano adı verilmediyse nil döner ve pano uçları kapalı kalır:
// denemeler kullanıcının o an kopyaladığı şeyi okumaz ve ezmez.
func panoSec(b bayraklar, secenekler []pano.Secenek) servis.Pano {
	switch {
	case b.panoAdi != "":
		return pano.Yeni(append([]pano.Secenek{pano.PanoAdi(b.panoAdi)}, secenekler...)...)
	case b.gelistirme:
		return nil
	default:
		return pano.Yeni(secenekler...)
	}
}

// tmuxSoketiGecerli, bayrağın kullanıcının kendi sunucusunu göstermesini de önler: tmux'un
// varsayılan soketinin adı "default"tur ve macOS dosya adında harf büyüklüğüne bakmaz.
func tmuxSoketiGecerli(ad string) bool {
	return terminal.AdGecerli(ad) && !strings.EqualFold(ad, "default")
}

// tmuxSecenekleri, ayrı sunucuda kullanıcının ~/.tmux.conf'unu da okutmaz.
func tmuxSecenekleri(soket string) []terminal.Secenek {
	if soket == "" {
		return nil
	}
	return []terminal.Secenek{terminal.SoketAdi(soket), terminal.AyarDosyasi(os.DevNull)}
}

func calistir(argumanlar []string, stdin io.Reader, stdout, stderr io.Writer, o ortam) int {
	// Uygulama kapandığında stdout borusu da kapanır; SIGPIPE yakalanmazsa Go süreci
	// düzgün kapanış yapmadan öldürür. signal.Ignore yerine signal.Notify kullanılır çünkü
	// yok sayılan sinyal exec ile alt süreçlere miras kalır ve alt kabuklarda boru kapanışını
	// bozar; signal.Notify ile yazma yine EPIPE döner, alt süreçler ise varsayılan davranışı alır.
	sigpipeKanali := make(chan os.Signal, 1)
	signal.Notify(sigpipeKanali, syscall.SIGPIPE)
	defer signal.Stop(sigpipeKanali)

	b, kod, tamam := bayraklariCoz(argumanlar, stderr)
	if !tamam {
		return kod
	}
	if b.surum {
		fmt.Fprintln(stdout, surum)
		return 0
	}

	var gunlukIsleyici slog.Handler
	if b.gelistirme {
		gunlukIsleyici = slog.NewTextHandler(stderr, nil)
	} else {
		gunlukIsleyici = slog.NewJSONHandler(stderr, nil)
	}
	gunluk := slog.New(gunlukIsleyici)

	// Sinyal yakalayıcı, ilk "durum" iletisinden önce kurulur ki üst süreç
	// hazır bildirimini alır almaz SIGTERM gönderse bile zarif kapanış işlesin.
	sinyalKanali := make(chan os.Signal, 1)
	signal.Notify(sinyalKanali, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sinyalKanali)

	klasorler, err := servis.KlasorSec(b.gelistirme, b.veri)
	if err != nil {
		gunluk.Error("klasör seçilemedi", "hata", err)
		return 1
	}
	kayitDefteri := kayitAc(klasorler.Kayit, b.gelistirme, stderr, gunluk)
	defer kayitDefteri.Kapat()
	if err := klasorler.VeriHazirla(); err != nil {
		// Servis sürer; erişim seçiminin yazılamadığını kullanıcıya erişim isteğinin yanıtı söyler.
		gunluk.Error("veri klasörü hazırlanamadı", "hata", err)
	}

	yazici := ileti.YeniYazici(stdout)
	tailscale := tailnet.Yeni(append([]tailnet.Secenek{
		tailnet.KlasorIle(klasorler.Veri),
		tailnet.KapiIle(b.disKapi),
	}, o.tailnet...)...)
	terminaller := terminal.Yeni(append(tmuxSecenekleri(b.tmuxSoket), o.terminal...)...)
	kurulum := denetim.Varsayilan(tailscale)
	// Kurulum ekranı ile terminal tmux'un varlığında ayrı düşmesin.
	kurulum.TmuxVar = terminaller.TmuxVar
	if o.kapiAcik != nil {
		kurulum.KapiAcik = o.kapiAcik
	}
	dosyaKok, err := dosyaKokuSec(b, klasorler.Veri)
	if err != nil {
		// Dosya uçları kapalı kalır; servisin geri kalanı çalışır.
		gunluk.Warn("ortak klasör belirlenemedi", "hata", err)
	}
	srvSecenekleri := servis.Secenekler{
		Surum:       surum,
		VeriKlasoru: klasorler.Veri,
		Kapi:        b.disKapi,
		Tailnet:     tailscale,
		Terminal:    terminaller,
		Kurulum:     kurulum,
		Yazici:      yazici,
		Kayit:       kayitDefteri,
		DosyaKok:    dosyaKok,
		Orca:        o.orca,
		Pencereler:  o.pencereler,
	}
	// nil işaretçi arayüze konursa "pano yok" denetimi onu dolu sanardı.
	if p := panoSec(b, o.pano); p != nil {
		srvSecenekleri.Pano = p
	}
	srv := servis.Yeni(srvSecenekleri)

	dinleyici, err := api.Dinle(b.port)
	if err != nil {
		gunluk.Error("yerel port dinlenemedi", "hata", err)
		kayitDefteri.Hata(kayit.OlayHata, err, kayit.A("nerede", "dinle"))
		return 1
	}
	yerelPort := dinleyici.Addr().(*net.TCPAddr).Port
	gunluk.Info("yerel sunucu dinliyor", "adres", dinleyici.Addr().String())

	sunucu := api.YeniSunucu(api.Secenekler{
		Surum:   surum,
		Arayuz:  arayuzDosyalari(),
		Logolar: os.DirFS(filepath.Join(klasorler.Veri, "logolar")),
		Yetki: api.Yetki{
			Kimlik:    srv.KimlikKaynagi(),
			Bilet:     srv.BiletDenetcisi(),
			Kapi:      b.disKapi,
			RedBildir: srv.RedKaydet,
		},
		Islemler: srv,
		Ekran:    ekran.Yeni(srv, o.ekran...),
		Terminal: terminalkoprusu.Yeni(srv, terminaller),
		Kayit:    gunluk,
	})
	sunucuHatasi := make(chan error, 1)
	go func() {
		err := sunucu.Serve(dinleyici)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			sunucuHatasi <- err
		}
		close(sunucuHatasi)
	}()

	kayitDefteri.Yaz(kayit.OlayServisBasladi,
		kayit.A("surum", surum), kayit.A("port", yerelPort), kayit.A("kapi", b.disKapi), kayit.A("gelistirme", b.gelistirme))
	srv.Baslat(yerelPort)

	stdinBitti := make(chan error, 1)
	go func() {
		stdinBitti <- ileti.Oku(stdin, yazici, srv.Isleyiciler())
	}()

	cikisKodu := 0
	neden := ""
	stdinIzle := stdinBitti
	for neden == "" {
		select {
		case err := <-stdinIzle:
			if err != nil {
				gunluk.Warn("stdin okuma hatası", "hata", err)
			}
			if b.gelistirme {
				// Geliştirme kipinde terminal veya otomasyon stdin'i kapatabilir; süreç sinyal bekler.
				gunluk.Info("stdin kapandı, geliştirme kipinde çalışmayı sürdürüyor")
				stdinIzle = nil
				continue
			}
			neden = "stdin kapandı"
		case sig := <-sinyalKanali:
			neden = sig.String()
		case err := <-sunucuHatasi:
			gunluk.Error("HTTP sunucusu beklenmedik şekilde durdu", "hata", err)
			kayitDefteri.Hata(kayit.OlayHata, err, kayit.A("nerede", "http"))
			neden = "HTTP sunucusu durdu"
			cikisKodu = 1
		}
	}
	gunluk.Info("servis kapanıyor", "neden", neden)

	kapat(srv, sunucu, o.kapanisSuresi)
	kayitDefteri.Yaz(kayit.OlayServisKapandi, kayit.A("neden", neden))
	return cikisKodu
}

// kapat, Tailscale'i ve HTTP'yi aynı anda kapatır; art arda kapatılsalar süreleri toplanır
// ve uygulama serve süreci daha kapanmadan servisi zorla öldürürdü.
func kapat(srv *servis.Servis, sunucu *http.Server, sure time.Duration) {
	ctx, iptal := context.WithTimeout(context.Background(), sure)
	defer iptal()

	var bekle sync.WaitGroup
	bekle.Go(func() { srv.Kapat(ctx) })
	bekle.Go(func() {
		httpCtx, httpIptal := context.WithTimeout(ctx, httpKapanisSuresi)
		defer httpIptal()
		if err := sunucu.Shutdown(httpCtx); err != nil {
			// Yarım kalmış istek kapanışı bekletmesin.
			_ = sunucu.Close()
		}
	})
	bekle.Wait()
}

// kayitAc, kayıt açılamazsa nil döner; nil kayıt bütün çağrıları yok sayar ve servis kayıtsız çalışır.
func kayitAc(klasor string, gelistirme bool, stderr io.Writer, gunluk *slog.Logger) *kayit.Kayit {
	var secenekler []kayit.Secenek
	if gelistirme {
		secenekler = append(secenekler, kayit.AyricaYaz(stderr))
	}
	k, err := kayit.Ac(klasor, secenekler...)
	if err != nil {
		gunluk.Warn("kayıt açılamadı, kayıtsız sürülüyor", "hata", err)
		return nil
	}
	return k
}

func arayuzDosyalari() fs.FS {
	dosyalar, err := fs.Sub(gomuluWeb, "web")
	if err != nil {
		// Yalnızca derleme zamanında bozulabilir.
		panic(err)
	}
	return dosyalar
}
