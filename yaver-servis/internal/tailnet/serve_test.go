package tailnet

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"
)

func testIstemcisi(t *testing.T, sc *sahteCalistirici, ekSecenekler ...Secenek) *Istemci {
	t.Helper()
	secenekler := []Secenek{
		CLIYoluIle(testCLIYolu),
		CalistiriciIle(sc),
		KlasorIle(t.TempDir()),
		SertifikaIle(func(context.Context, string) error { return nil }),
	}
	secenekler = append(secenekler, ekSecenekler...)
	ist := Yeni(secenekler...)
	ist.sureler = hizliSureler()
	return ist
}

func TestOnayAdresiTablosu(t *testing.T) {
	ornekler := []struct {
		ad       string
		satir    string
		kabul    bool
		beklenen string
	}{
		{
			ad:       "login alt alani kabul",
			satir:    "         https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL",
			kabul:    true,
			beklenen: "https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL",
		},
		{
			ad:       "login kisa kabul",
			satir:    "  https://login.tailscale.com/f/serve?node=x",
			kabul:    true,
			beklenen: "https://login.tailscale.com/f/serve?node=x",
		},
		{
			ad:       "kok alan kabul",
			satir:    "\thttps://tailscale.com/x  ",
			kabul:    true,
			beklenen: "https://tailscale.com/x",
		},
		{ad: "http reddedilir", satir: "  http://login.tailscale.com/f/serve?node=x"},
		{ad: "kotu ust alan reddedilir", satir: "  https://tailscale.com.kotu.example/"},
		{ad: "benzer alan adi reddedilir", satir: "  https://kotutailscale.com/"},
		{ad: "kullanici bilgisi reddedilir", satir: "  https://tailscale.com@kotu.example/"},
		{ad: "port iceren adres reddedilir", satir: "  https://login.tailscale.com:8443/"},
		{ad: "satir basindaki adres reddedilir", satir: "https://login.tailscale.com/f/serve?node=x"},
		{ad: "satir ortasindaki adres reddedilir", satir: "Ziyaret et: https://login.tailscale.com/f/serve?node=x"},
		{ad: "normal cikti adresi reddedilir", satir: "https://ornek-mac.tail1234.ts.net:7443/"},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			adres, ok := onayAdresiAyikla(o.satir)
			if ok != o.kabul {
				t.Fatalf("kabul = %v, beklenen %v (adres=%q)", ok, o.kabul, adres)
			}
			if ok && adres != o.beklenen {
				t.Fatalf("adres = %q, beklenen %q", adres, o.beklenen)
			}
		})
	}
}

func TestServeDurumuAyristirSavunmali(t *testing.T) {
	ornekler := []struct {
		ad           string
		girdi        string
		hataBeklenir bool
		kapiDolu     bool
		bizimkiAcik  bool
	}{
		{ad: "null", girdi: "null"},
		{ad: "bos nesne", girdi: "{}"},
		{ad: "bos cikti", girdi: "   "},
		{ad: "foreground girdisi null", girdi: `{"Foreground":{"a":null}}`},
		{ad: "ust duzey TCP degeri null kapi dolu sayilir", girdi: `{"TCP":{"7443":null}}`, kapiDolu: true},
		{ad: "on plan TCP degeri null kapi dolu sayilir", girdi: `{"Foreground":{"a":{"TCP":{"7443":null}}}}`, kapiDolu: true},
		{ad: "on plan Web girdisi null", girdi: `{"Foreground":{"a":{"TCP":{"7443":{"HTTPS":true}},"Web":{"ornek-mac.tail1234.ts.net:7443":null}}}}`, kapiDolu: true},
		{ad: "bizim oturum", girdi: string(onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717")), kapiDolu: true, bizimkiAcik: true},
		{ad: "kapi HTTPS degil", girdi: `{"Foreground":{"a":{"TCP":{"7443":{"HTTP":true}},"Web":{"ornek-mac.tail1234.ts.net:7443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7717"}}}}}}}`, kapiDolu: true},
		{ad: "hedef baska adin altinda", girdi: `{"Foreground":{"a":{"TCP":{"7443":{"HTTPS":true}},"Web":{"baska-ad.tail1234.ts.net:7443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7717"}}}}}}}`, kapiDolu: true},
		{ad: "on plan handler null", girdi: `{"Foreground":{"a":{"TCP":{"7443":{"HTTPS":true}},"Web":{"ornek-mac.tail1234.ts.net:7443":{"Handlers":{"/":null}}}}}}`, kapiDolu: true},
		{ad: "baska turde alan hata verir panic yapmaz", girdi: `{"TCP":{"7443":{"HTTPS":true}},"Web":123}`, hataBeklenir: true},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			d, err := serveDurumuAyristir([]byte(o.girdi))
			if o.hataBeklenir {
				if err == nil {
					t.Fatalf("hata bekleniyordu, nil alındı")
				}
				return
			}
			if err != nil {
				t.Fatalf("beklenmeyen hata: %v", err)
			}
			if got := kapiDoluMu(d, 7443); got != o.kapiDolu {
				t.Fatalf("kapiDoluMu = %v, beklenen %v", got, o.kapiDolu)
			}
			if got := onPlandaBizimkiAcikMi(d, 7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"); got != o.bizimkiAcik {
				t.Fatalf("onPlandaBizimkiAcikMi = %v, beklenen %v", got, o.bizimkiAcik)
			}
		})
	}
}

func TestServeAcTemelVeServeStatusAyrimi(t *testing.T) {
	var durumAsamasi atomic.Int32
	surec := yeniSahteSurec(5101, false)
	var sertAdres string

	sc := &sahteCalistirici{
		serveStatusIslevi: func(context.Context) ([]byte, error) {
			switch durumAsamasi.Add(1) {
			case 1:
				return []byte(`{}`), nil
			case 2:
				// Üst düzey (arka plan) TCP kaydı "açıldı" sayılmamalı.
				return []byte(`{"TCP":{"7443":{"HTTPS":true}},"Web":{"ornek-mac.tail1234.ts.net:7443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7717"}}}}}`), nil
			case 3:
				// Başka hedefli ön plan kaydı sayılmamalı.
				return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:9999"), nil
			case 4:
				// Başka kapıdaki ön plan kaydı sayılmamalı.
				return onPlanServeJSON(8443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
			default:
				if surec.kapandiMi() {
					return []byte(`{}`), nil
				}
				return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
			}
		},
		baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
	}

	ist := testIstemcisi(t, sc, SertifikaIle(func(_ context.Context, adres string) error {
		sertAdres = adres
		return nil
	}))

	olaylar := yeniOlayToplayici()
	ctx, iptal := context.WithCancel(context.Background())

	if err := ist.ServeAc(ctx, 7717, olaylar.bildir); err != nil {
		t.Fatalf("ServeAc hata verdi: %v", err)
	}
	t.Cleanup(func() {
		_ = ist.ServeKapat()
		surec.bekleSayisiDogrula(t)
	})

	sc.kilit.Lock()
	if len(sc.baslatCagrilari) != 1 {
		t.Fatalf("1 Baslat çağrısı beklendi, alınan %d", len(sc.baslatCagrilari))
	}
	beklenenArg := []string{"serve", "--https=7443", "http://127.0.0.1:7717"}
	if !slices.Equal(sc.baslatCagrilari[0].argumanlar, beklenenArg) {
		t.Fatalf("argümanlar = %v, beklenen %v", sc.baslatCagrilari[0].argumanlar, beklenenArg)
	}
	sc.kilit.Unlock()

	if durumAsamasi.Load() < 5 {
		t.Fatalf("yanlış serve status kayıtları açıldı sayıldı (aşama %d)", durumAsamasi.Load())
	}
	if sertAdres != "ornek-mac.tail1234.ts.net:7443" {
		t.Fatalf("sertifika adresi = %q", sertAdres)
	}

	o1 := olaylar.sonraki(t)
	o2 := olaylar.sonraki(t)
	if o1.Tur != ServeHazirlaniyor || o2.Tur != ServeAcik || o2.Adres != "https://ornek-mac.tail1234.ts.net:7443" {
		t.Fatalf("beklenmeyen olay sırası: %+v, %+v", o1, o2)
	}

	if err := ist.ServeAc(context.Background(), 7717, olaylar.bildir); !errors.Is(err, ErrServeZatenAcik) {
		t.Fatalf("ErrServeZatenAcik beklendi, alınan: %v", err)
	}
	olaylar.olayYok(t, 20*time.Millisecond)

	// Açıldıktan sonra ctx iptali serve'ü kapatmaz.
	iptal()
	olaylar.olayYok(t, 25*time.Millisecond)
	if len(surec.alinanSinyaller()) != 0 {
		t.Fatalf("açıldıktan sonra ctx iptali sinyal yollamamalıydı: %v", surec.alinanSinyaller())
	}
	sc.offKullanilmadiginiDogrula(t)
}

func TestServeAcGirdiDurumVeHataMetni(t *testing.T) {
	t.Run("gecersiz port ve klasor yok", func(t *testing.T) {
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(&sahteCalistirici{}))
		if err := ist.ServeAc(context.Background(), 0, nil); err == nil {
			t.Fatalf("port 0 için hata beklendi")
		}
		if err := ist.ServeAc(context.Background(), 65536, nil); err == nil {
			t.Fatalf("port 65536 için hata beklendi")
		}
		if err := ist.ServeAc(context.Background(), 7717, nil); err == nil {
			t.Fatalf("klasörsüz ServeAc hata vermeliydi")
		}
	})

	t.Run("durum on kosul hatalari", func(t *testing.T) {
		vakalar := []struct {
			ad          string
			cliYok      bool
			durumJSON   string
			beklenenErr error
		}{
			{ad: "CLI yok", cliYok: true, beklenenErr: ErrCLIYok},
			{ad: "Tailscale kapali", durumJSON: `{"BackendState":"Stopped"}`, beklenenErr: ErrCalismiyor},
			{ad: "giris yapilmamis", durumJSON: `{"BackendState":"NeedsLogin"}`, beklenenErr: ErrCalismiyor},
			{ad: "etiketli cihaz", durumJSON: `{"BackendState":"Running","Self":{"ID":"n1","DNSName":"ornek-mac.tail1234.ts.net.","Tags":["tag:sunucu"]}}`, beklenenErr: ErrEtiketli},
			{ad: "DNSAdi bos", durumJSON: `{"BackendState":"Running","Self":{"ID":"n1","HostName":"ornek-mac","DNSName":""}}`},
		}

		for _, v := range vakalar {
			t.Run(v.ad, func(t *testing.T) {
				sc := &sahteCalistirici{
					durumIslevi: func(context.Context) ([]byte, error) { return []byte(v.durumJSON), nil },
				}
				ist := testIstemcisi(t, sc)
				if v.cliYok {
					ist.cliYoluAyarli = ""
					ist.cliBulIslevi = func() (string, error) { return "", ErrCLIYok }
				}
				err := ist.ServeAc(context.Background(), 7717, nil)
				if err == nil {
					t.Fatalf("hata bekleniyordu")
				}
				if v.beklenenErr != nil && !errors.Is(err, v.beklenenErr) {
					t.Fatalf("beklenen hata %v, alınan %v", v.beklenenErr, err)
				}
				if sc.baslatSayisi() != 0 {
					t.Fatalf("süreç başlatılmamalıydı")
				}
			})
		}
	})

	t.Run("az once acilan Tailscale onbellekteki kapali durum yuzunden reddedilmez", func(t *testing.T) {
		ist, sc, _ := yeniServeDuzeni(t)
		sc.durumIslevi = func(context.Context) ([]byte, error) { return []byte(`{"BackendState":"Stopped"}`), nil }
		if d, err := ist.Durum(context.Background()); err != nil || d.Hal != HalKapali {
			t.Fatalf("HalKapali beklendi, alınan %v, %v", d.Hal, err)
		}
		sc.kilit.Lock()
		sc.durumIslevi = nil
		sc.kilit.Unlock()
		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
	})

	t.Run("kapi bastan dolu surec baslamaz", func(t *testing.T) {
		var kontrolSayisi atomic.Int32
		sc := &sahteCalistirici{
			serveStatusIslevi: func(context.Context) ([]byte, error) {
				kontrolSayisi.Add(1)
				return []byte(`{"TCP":{"7443":{"HTTPS":true}}}`), nil
			},
		}
		ist := testIstemcisi(t, sc)
		if err := ist.ServeAc(context.Background(), 7717, nil); !errors.Is(err, ErrKapiDolu) {
			t.Fatalf("ErrKapiDolu beklendi, alınan: %v", err)
		}
		if kontrolSayisi.Load() != 3 || sc.baslatSayisi() != 0 {
			t.Fatalf("3 kontrol ve 0 başlatma beklendi, alınan: %d / %d", kontrolSayisi.Load(), sc.baslatSayisi())
		}
	})

	t.Run("listener already exists ErrKapiDolu", func(t *testing.T) {
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				s := yeniSahteSurec(5201, false)
				go func() {
					s.stdoutSatirYaz("listener already exists for port 7443")
					s.bitir(&KomutHatasi{Kod: 1})
				}()
				return s, nil
			},
		}
		ist := testIstemcisi(t, sc)
		if err := ist.ServeAc(context.Background(), 7717, nil); !errors.Is(err, ErrKapiDolu) {
			t.Fatalf("ErrKapiDolu beklendi, alınan: %v", err)
		}
	})

	t.Run("hata metninde yalnizca stderr son 3 bos olmayan satir ve 300 rune siniri", func(t *testing.T) {
		t.Run("stdout sizmaz stderr bosken yalniz kod", func(t *testing.T) {
			sc := &sahteCalistirici{
				baslatIslevi: func(string, []string) (Surec, error) {
					s := yeniSahteSurec(5202, false)
					go func() {
						s.stdoutSatirYaz("Available within your tailnet:")
						s.stdoutSatirYaz("Press Ctrl+C to exit.")
						s.stderrSatirYaz("   ")
						s.bitir(nil)
					}()
					return s, nil
				},
			}
			ist := testIstemcisi(t, sc)
			err := ist.ServeAc(context.Background(), 7717, nil)
			if !errors.Is(err, ErrErkenCikti) {
				t.Fatalf("ErrErkenCikti beklendi, alınan: %v", err)
			}
			if strings.Contains(err.Error(), "Available") || strings.Contains(err.Error(), "Press Ctrl+C") {
				t.Fatalf("stdout satırları hata metnine girmemeli: %v", err)
			}
			if !strings.Contains(err.Error(), "(kod 0)") {
				t.Fatalf("kod 0 bilgisi olmalı: %v", err)
			}
		})

		t.Run("stderr son 3 satir ve UTF-8 rune siniri", func(t *testing.T) {
			sc := &sahteCalistirici{
				baslatIslevi: func(string, []string) (Surec, error) {
					s := yeniSahteSurec(5204, false)
					go func() {
						s.stdoutSatirYaz("stdout-gurultu")
						s.stderrSatirYaz("ilk-satir-gorunmemeli")
						s.stderrSatirYaz("ikinci-hata")
						s.stderrSatirYaz("   ")
						s.stderrSatirYaz("ucuncu-hata")
						s.stderrSatirYaz(strings.Repeat("ğşüöçı", 60))
						s.bitir(&KomutHatasi{Kod: 2})
					}()
					return s, nil
				},
			}
			ist := testIstemcisi(t, sc)
			err := ist.ServeAc(context.Background(), 7717, nil)
			if !errors.Is(err, ErrErkenCikti) {
				t.Fatalf("ErrErkenCikti beklendi, alınan: %v", err)
			}
			metin := err.Error()
			if !utf8.ValidString(metin) {
				t.Fatalf("hata metni geçerli UTF-8 değil")
			}
			if strings.Contains(metin, "stdout-gurultu") || strings.Contains(metin, "ilk-satir-gorunmemeli") {
				t.Fatalf("istenmeyen satır hata metninde: %s", metin)
			}
			if !strings.Contains(metin, "ikinci-hata | ucuncu-hata") {
				t.Fatalf("stderr son satırları eksik: %s", metin)
			}
			// "(kod 2): " sonrasındaki özet 300 rune'u aşmamalı.
			_, ozetVeSon, ok := strings.Cut(metin, "(kod 2): ")
			if !ok {
				t.Fatalf("kod 2 özeti bulunamadı: %s", metin)
			}
			ozet := strings.TrimSuffix(ozetVeSon, ": "+ErrErkenCikti.Error())
			if sayi := utf8.RuneCountInString(ozet); sayi > azamiHataOzetRune {
				t.Fatalf("hata özeti %d rune; en çok %d olmalıydı", sayi, azamiHataOzetRune)
			}
		})
	})

	t.Run("pid yazilamiyorsa surec oldurulur", func(t *testing.T) {
		dosyaYolu := filepath.Join(t.TempDir(), "dosya-klasor-degil")
		if err := os.WriteFile(dosyaYolu, []byte("x"), 0o600); err != nil {
			t.Fatalf("dosya oluşturulamadı: %v", err)
		}
		surec := yeniSahteSurec(5203, false)
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
		}
		ist := testIstemcisi(t, sc, KlasorIle(dosyaYolu))
		if err := ist.ServeAc(context.Background(), 7717, nil); err == nil {
			t.Fatalf("pid yazılamayınca hata beklendi")
		}
		surec.bekleSayisiDogrula(t)
		if len(surec.alinanSinyaller()) == 0 {
			t.Fatalf("pid yazılamayınca süreç öldürülmeliydi")
		}
	})
}

func TestServeAcEtagYenidenDeneme(t *testing.T) {
	t.Run("2 kez etag sonra basari", func(t *testing.T) {
		s1 := yeniSahteSurec(5301, false)
		s2 := yeniSahteSurec(5302, false)
		s3 := yeniSahteSurec(5303, false)
		ist, sc, klasor := yeniServeDuzeni(t, s1, s2, s3)

		var deneme atomic.Int32
		eskiBaslat := sc.baslatIslevi
		sc.baslatIslevi = func(yol string, arg []string) (Surec, error) {
			n := deneme.Add(1)
			s, err := eskiBaslat(yol, arg)
			if n == 1 {
				go func() {
					s1.stderrSatirYaz("etag mismatch")
					s1.bitir(&KomutHatasi{Kod: 1})
				}()
			} else if n == 2 {
				go func() {
					s2.stderrSatirYaz("Another client is changing the serve config")
					s2.bitir(&KomutHatasi{Kod: 1})
				}()
			}
			return s, err
		}
		// Etag hatasıyla ölen süreç kapıyı hiç açmaz. Durum sorgusu sürecin ölümünden
		// önce "açık" derse deneme başarılı sayılır ve sonuç zamanlamaya kalır.
		eskiStatus := sc.serveStatusIslevi
		sc.serveStatusIslevi = func(ctx context.Context) ([]byte, error) {
			if deneme.Load() < 3 {
				return []byte(`{}`), nil
			}
			return eskiStatus(ctx)
		}

		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("3. denemede başarı beklendi, alınan: %v", err)
		}
		if sc.baslatSayisi() != 3 {
			t.Fatalf("3 süreç beklendi, alınan %d", sc.baslatSayisi())
		}
		pidDosyasiDogrula(t, klasor, 5303)

		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		s3.bekleSayisiDogrula(t)
	})

	t.Run("5 kez etag hata ve tam 5 surec", func(t *testing.T) {
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				s := yeniSahteSurec(5350, false)
				go func() {
					s.stderrSatirYaz("etag mismatch")
					s.bitir(&KomutHatasi{Kod: 1})
				}()
				return s, nil
			},
		}
		ist := testIstemcisi(t, sc)
		if err := ist.ServeAc(context.Background(), 7717, nil); err == nil {
			t.Fatalf("5 etag sonrası hata beklendi")
		}
		if sc.baslatSayisi() != 5 {
			t.Fatalf("tam 5 süreç beklendi, alınan %d", sc.baslatSayisi())
		}
	})
}

func TestServeAcOnayVeZamanAsimi(t *testing.T) {
	t.Run("onay bekleyen surec zaman asimini kaldirir ve sonra acilir", func(t *testing.T) {
		var acik atomic.Bool
		surec := yeniSahteSurec(5401, false)
		sc := &sahteCalistirici{
			serveStatusIslevi: func(context.Context) ([]byte, error) {
				if acik.Load() && !surec.kapandiMi() {
					return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
				}
				return []byte(`{}`), nil
			},
			baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
		}

		ist := testIstemcisi(t, sc)
		ist.sureler.acilisZamanAsimi = 250 * time.Millisecond

		olaylar := yeniOlayToplayici()
		sonucCh := make(chan error, 1)
		go func() {
			sonucCh <- ist.ServeAc(context.Background(), 7717, olaylar.bildir)
		}()

		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}

		// Aynı adres iki kez yazılsa da yalnızca bir kez bildirilmeli.
		surec.stdoutSatirYaz("         https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL")
		surec.stderrSatirYaz("         https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL")

		oOnay := olaylar.sonraki(t)
		if oOnay.Tur != ServeOnayGerekli || oOnay.Adres != "https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL" {
			t.Fatalf("beklenmeyen onay olayı: %+v", oOnay)
		}

		// 250ms'lik normal açılış süresi geçtikten sonra bile zaman aşımı olmamalı.
		olaylar.olayYok(t, 300*time.Millisecond)

		acik.Store(true)
		surec.stdoutSatirYaz("Success.")

		if err := <-sonucCh; err != nil {
			t.Fatalf("onay sonrası açılış başarısız: %v", err)
		}
		if o := olaylar.sonraki(t); o.Tur != ServeAcik {
			t.Fatalf("ServeAcik beklendi, alınan %+v", o)
		}

		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		surec.bekleSayisiDogrula(t)
	})

	t.Run("onay sonrasi kod 0 cikis ErrOnayGerekli", func(t *testing.T) {
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				s := yeniSahteSurec(5402, false)
				go func() {
					s.stdoutSatirYaz("         https://login.tailscale.com/f/serve?node=nOrnekMac1CNTRL")
					s.bitir(nil)
				}()
				return s, nil
			},
		}
		ist := testIstemcisi(t, sc)
		olaylar := yeniOlayToplayici()
		if err := ist.ServeAc(context.Background(), 7717, olaylar.bildir); !errors.Is(err, ErrOnayGerekli) {
			t.Fatalf("ErrOnayGerekli beklendi, alınan: %v", err)
		}
		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}
		if o := olaylar.sonraki(t); o.Tur != ServeOnayGerekli {
			t.Fatalf("ServeOnayGerekli beklendi, alınan %+v", o)
		}
		olaylar.olayYok(t, 25*time.Millisecond)
	})

	t.Run("onay yokken zaman asimi ErrZamanAsimi", func(t *testing.T) {
		surec := yeniSahteSurec(5403, false)
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
		}
		ist := testIstemcisi(t, sc)
		ist.sureler.acilisZamanAsimi = 35 * time.Millisecond

		if err := ist.ServeAc(context.Background(), 7717, nil); !errors.Is(err, ErrZamanAsimi) {
			t.Fatalf("ErrZamanAsimi beklendi, alınan: %v", err)
		}
		surec.bekleSayisiDogrula(t)
	})
}

func TestServeAcSertifikaVeUzunSatirVeCtxIptali(t *testing.T) {
	t.Run("sertifika beklenirken ServeAcik gelmez ve hata acilisi bozmaz", func(t *testing.T) {
		surec := yeniSahteSurec(5501, false)
		ist, _, _ := yeniServeDuzeni(t, surec)

		sertBasladi := make(chan struct{})
		sertBirak := make(chan struct{})
		ist.sertifikaBekle = func(context.Context, string) error {
			close(sertBasladi)
			<-sertBirak
			return errors.New("yerel loopback erişilemiyor")
		}

		olaylar := yeniOlayToplayici()
		sonucCh := make(chan error, 1)
		go func() {
			sonucCh <- ist.ServeAc(context.Background(), 7717, olaylar.bildir)
		}()

		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}
		<-sertBasladi
		olaylar.olayYok(t, 25*time.Millisecond)

		close(sertBirak)
		if err := <-sonucCh; err != nil {
			t.Fatalf("sertifika hatası açılışı bozmamalıydı: %v", err)
		}
		if o := olaylar.sonraki(t); o.Tur != ServeAcik {
			t.Fatalf("ServeAcik beklendi, alınan %+v", o)
		}

		_ = ist.ServeKapat()
		surec.bekleSayisiDogrula(t)
	})

	t.Run("sertifika beklerken surec olurse hata ve goroutine sizmaz", func(t *testing.T) {
		surec := yeniSahteSurec(5502, false)
		ist, _, _ := yeniServeDuzeni(t, surec)

		sertBasladi := make(chan struct{})
		sertIptalEdildi := make(chan struct{})
		ist.sertifikaBekle = func(ctx context.Context, _ string) error {
			close(sertBasladi)
			<-ctx.Done()
			close(sertIptalEdildi)
			return ctx.Err()
		}

		sonucCh := make(chan error, 1)
		go func() {
			sonucCh <- ist.ServeAc(context.Background(), 7717, nil)
		}()

		<-sertBasladi
		surec.bitir(&KomutHatasi{Kod: 2})

		if err := <-sonucCh; !errors.Is(err, ErrErkenCikti) {
			t.Fatalf("ErrErkenCikti beklendi, alınan: %v", err)
		}
		select {
		case <-sertIptalEdildi:
		case <-time.After(time.Second):
			t.Fatalf("sertifika goroutine'i iptal edilmedi")
		}
	})

	t.Run("sertifika beklerken ServeKapat acilisi bitirir", func(t *testing.T) {
		surec := yeniSahteSurec(5505, false)
		ist, _, klasor := yeniServeDuzeni(t, surec)
		sertBasladi := make(chan struct{})
		ist.sertifikaBekle = func(ctx context.Context, _ string) error {
			close(sertBasladi)
			<-ctx.Done()
			return ctx.Err()
		}

		olaylar := yeniOlayToplayici()
		sonucCh := make(chan error, 1)
		go func() { sonucCh <- ist.ServeAc(context.Background(), 7717, olaylar.bildir) }()
		<-sertBasladi
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		if err := <-sonucCh; !errors.Is(err, ErrServeKapatildi) {
			t.Fatalf("ErrServeKapatildi beklendi, alınan: %v", err)
		}
		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}
		olaylar.olayYok(t, 25*time.Millisecond)
		pidDosyasiYokDogrula(t, klasor)
	})

	t.Run("acilis sirasinda ctx iptali", func(t *testing.T) {
		surec := yeniSahteSurec(5503, false)
		basladi := make(chan struct{})
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				close(basladi)
				return surec, nil
			},
		}
		ist := testIstemcisi(t, sc)
		ist.sureler.acilisZamanAsimi = 2 * time.Second

		ctx, iptal := context.WithCancel(context.Background())
		sonucCh := make(chan error, 1)
		go func() {
			sonucCh <- ist.ServeAc(ctx, 7717, nil)
		}()

		<-basladi
		iptal()
		if err := <-sonucCh; !errors.Is(err, context.Canceled) {
			t.Fatalf("context.Canceled beklendi, alınan: %v", err)
		}
		surec.bekleSayisiDogrula(t)
	})

	t.Run("1 MB uzun satir okuyucuyu tikamaz", func(t *testing.T) {
		var acik atomic.Bool
		surec := yeniSahteSurec(5504, false)
		sc := &sahteCalistirici{
			serveStatusIslevi: func(context.Context) ([]byte, error) {
				if acik.Load() && !surec.kapandiMi() {
					return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
				}
				return []byte(`{}`), nil
			},
			baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
		}

		ist := testIstemcisi(t, sc)
		olaylar := yeniOlayToplayici()
		sonucCh := make(chan error, 1)
		go func() {
			sonucCh <- ist.ServeAc(context.Background(), 7717, olaylar.bildir)
		}()

		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}

		surec.stdoutSatirYaz(strings.Repeat("a", 1<<20))
		surec.stdoutSatirYaz("  https://login.tailscale.com/f/serve?node=uzun")

		if oOnay := olaylar.sonraki(t); oOnay.Tur != ServeOnayGerekli {
			t.Fatalf("1 MB satırdan sonraki onay okunamadı: %+v", oOnay)
		}

		acik.Store(true)
		surec.stdoutSatirYaz("tamam")
		if err := <-sonucCh; err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		_ = ist.ServeKapat()
		surec.bekleSayisiDogrula(t)
	})
}

func TestServePidDosyasiYasamDongusu(t *testing.T) {
	t.Run("acikken var ServeKapat sonrasi yok", func(t *testing.T) {
		surec := yeniSahteSurec(7101, false)
		ist, _, klasor := yeniServeDuzeni(t, surec)

		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		pidDosyasiDogrula(t, klasor, 7101)

		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		pidDosyasiYokDogrula(t, klasor)
	})

	t.Run("basarisiz acilislardan sonra yok", func(t *testing.T) {
		t.Run("erken cikis", func(t *testing.T) {
			klasor := t.TempDir()
			sc := &sahteCalistirici{
				baslatIslevi: func(string, []string) (Surec, error) {
					s := yeniSahteSurec(7102, false)
					go s.bitir(&KomutHatasi{Kod: 1})
					return s, nil
				},
			}
			ist := testIstemcisi(t, sc, KlasorIle(klasor))
			if err := ist.ServeAc(context.Background(), 7717, nil); err == nil {
				t.Fatalf("hata beklendi")
			}
			pidDosyasiYokDogrula(t, klasor)
		})

		t.Run("ctx iptali", func(t *testing.T) {
			klasor := t.TempDir()
			surec := yeniSahteSurec(7103, false)
			basladi := make(chan struct{})
			sc := &sahteCalistirici{
				baslatIslevi: func(string, []string) (Surec, error) {
					close(basladi)
					return surec, nil
				},
			}
			ist := testIstemcisi(t, sc, KlasorIle(klasor))
			ist.sureler.acilisZamanAsimi = 2 * time.Second

			ctx, iptal := context.WithCancel(context.Background())
			sonucCh := make(chan error, 1)
			go func() { sonucCh <- ist.ServeAc(ctx, 7717, nil) }()
			<-basladi
			iptal()
			if err := <-sonucCh; !errors.Is(err, context.Canceled) {
				t.Fatalf("context.Canceled beklendi, alınan: %v", err)
			}
			pidDosyasiYokDogrula(t, klasor)
		})

		t.Run("zaman asimi", func(t *testing.T) {
			klasor := t.TempDir()
			surec := yeniSahteSurec(7104, false)
			sc := &sahteCalistirici{
				baslatIslevi: func(string, []string) (Surec, error) { return surec, nil },
			}
			ist := testIstemcisi(t, sc, KlasorIle(klasor))
			ist.sureler.acilisZamanAsimi = 30 * time.Millisecond
			if err := ist.ServeAc(context.Background(), 7717, nil); !errors.Is(err, ErrZamanAsimi) {
				t.Fatalf("ErrZamanAsimi beklendi, alınan: %v", err)
			}
			pidDosyasiYokDogrula(t, klasor)
		})
	})

	t.Run("oldurulemeyen surecte dosya kalir ve hata hem ServeAc hem ServeKapat ile doner", func(t *testing.T) {
		klasor := t.TempDir()
		surec := yeniSahteSurec(7105, true)
		surec.sigkillYoksay = true
		basladi := make(chan struct{})
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				close(basladi)
				return surec, nil
			},
		}
		ist := testIstemcisi(t, sc, KlasorIle(klasor))
		ist.sureler.acilisZamanAsimi = 2 * time.Second

		acSonuc := make(chan error, 1)
		go func() {
			acSonuc <- ist.ServeAc(context.Background(), 7717, nil)
		}()

		<-basladi
		kapatErr := ist.ServeKapat()
		acErr := <-acSonuc

		if !errors.Is(acErr, ErrServeKapatildi) {
			t.Fatalf("ServeAc ErrServeKapatildi sarmalıydı, alınan: %v", acErr)
		}
		if !strings.Contains(acErr.Error(), "sonlandırılamadı") {
			t.Fatalf("ServeAc sonlandırma hatasını içermeliydi, alınan: %v", acErr)
		}
		if kapatErr == nil || !strings.Contains(kapatErr.Error(), "sonlandırılamadı") {
			t.Fatalf("açılış sırasında çağrılan ServeKapat sonlandırma hatasını dönmeliydi, alınan: %v", kapatErr)
		}
		pidDosyasiDogrula(t, klasor, 7105)

		// Test sonunda sızıntı kalmaması için sahte süreci kapatırız.
		surec.bitir(nil)
		surec.bekleSayisiDogrula(t)
	})
}

func TestBeklenmedikOlumVeServeKapatSenaryolari(t *testing.T) {
	t.Run("beklenmedik olum pid silinir ve yeniden acilir", func(t *testing.T) {
		surec1 := yeniSahteSurec(5601, false)
		surec2 := yeniSahteSurec(5602, false)
		ist, _, klasor := yeniServeDuzeni(t, surec1, surec2)
		olaylar := yeniOlayToplayici()

		if err := ist.ServeAc(context.Background(), 7717, olaylar.bildir); err != nil {
			t.Fatalf("ilk ServeAc hatası: %v", err)
		}
		_ = olaylar.sonraki(t) // Hazirlaniyor
		_ = olaylar.sonraki(t) // Acik

		surec1.stderrSatirYaz("beklenmedik hata")
		surec1.bitir(&KomutHatasi{Kod: 1})

		oKapandi := olaylar.sonraki(t)
		if oKapandi.Tur != ServeKapandi || oKapandi.Hata == nil {
			t.Fatalf("ServeKapandi{Hata} beklendi, alınan %+v", oKapandi)
		}
		surec1.bekleSayisiDogrula(t)
		pidDosyasiYokDogrula(t, klasor)

		if err := ist.ServeAc(context.Background(), 7717, olaylar.bildir); err != nil {
			t.Fatalf("ikinci ServeAc hatası: %v", err)
		}
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		surec2.bekleSayisiDogrula(t)
	})

	t.Run("yalniz SIGTERM ve iki kez kapatma", func(t *testing.T) {
		surec := yeniSahteSurec(5610, false)
		ist, _, _ := yeniServeDuzeni(t, surec)
		olaylar := yeniOlayToplayici()

		if err := ist.ServeAc(context.Background(), 7717, olaylar.bildir); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		_ = olaylar.sonraki(t) // Hazirlaniyor
		_ = olaylar.sonraki(t) // Acik

		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		surec.bekleSayisiDogrula(t)

		if !slices.Equal(surec.alinanSinyaller(), []syscall.Signal{syscall.SIGTERM}) {
			t.Fatalf("yalnızca SIGTERM beklendi, alınan %v", surec.alinanSinyaller())
		}
		if o := olaylar.sonraki(t); o.Tur != ServeKapandi || o.Hata != nil {
			t.Fatalf("ServeKapandi{Hata:nil} beklendi, alınan %+v", o)
		}
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ikinci ServeKapat nil dönmeliydi: %v", err)
		}
	})

	t.Run("SIGTERM yok sayilinca SIGKILL ve sira", func(t *testing.T) {
		surec := yeniSahteSurec(5611, true)
		ist, _, _ := yeniServeDuzeni(t, surec)

		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("ServeKapat hatası: %v", err)
		}
		surec.bekleSayisiDogrula(t)

		beklenen := []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL}
		if !slices.Equal(surec.alinanSinyaller(), beklenen) {
			t.Fatalf("sinyal sırası %v beklendi, alınan %v", beklenen, surec.alinanSinyaller())
		}
	})

	t.Run("kapi hala gorunuyorsa veya okunamiyorsa ServeKapat hata doner", func(t *testing.T) {
		for _, vaka := range []struct {
			ad        string
			okumaHata bool
		}{
			{ad: "kapi hala gorunuyor", okumaHata: false},
			{ad: "serve status okunamiyor", okumaHata: true},
		} {
			t.Run(vaka.ad, func(t *testing.T) {
				var kapanisModu atomic.Bool
				surec := yeniSahteSurec(5612, false)
				ist, sc, _ := yeniServeDuzeni(t, surec)
				eskiStatus := sc.serveStatusIslevi
				sc.serveStatusIslevi = func(ctx context.Context) ([]byte, error) {
					if kapanisModu.Load() {
						if vaka.okumaHata {
							return nil, &KomutHatasi{Kod: 1, Stderr: "okunamadi"}
						}
						return onPlanServeJSON(7443, "ornek-mac.tail1234.ts.net", "http://127.0.0.1:7717"), nil
					}
					return eskiStatus(ctx)
				}

				if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
					t.Fatalf("ServeAc hatası: %v", err)
				}
				kapanisModu.Store(true)
				if err := ist.ServeKapat(); err == nil {
					t.Fatalf("ServeKapat hata dönmeliydi")
				}
			})
		}
	})

	t.Run("kapanis dogrulamasinda asili serve status toplam sureyi asmaz", func(t *testing.T) {
		var kapanisModu atomic.Bool
		surec := yeniSahteSurec(5616, false)
		ist, sc, _ := yeniServeDuzeni(t, surec)
		ist.sureler.serveStatusKomutu = 2 * time.Second
		ist.sureler.kapanisDogrulamaToplam = 60 * time.Millisecond

		eskiStatus := sc.serveStatusIslevi
		sc.serveStatusIslevi = func(ctx context.Context) ([]byte, error) {
			if kapanisModu.Load() {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return eskiStatus(ctx)
		}

		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		kapanisModu.Store(true)

		baslangic := time.Now()
		err := ist.ServeKapat()
		gecen := time.Since(baslangic)

		if err == nil {
			t.Fatalf("asılı serve status sonrası hata bekleniyordu")
		}
		if gecen > 350*time.Millisecond {
			t.Fatalf("ServeKapat toplam doğrulama süresini aştı: %v", gecen)
		}
	})

	t.Run("SIGKILL ile bile olmeyen surecte oturum yeri dolu kalir", func(t *testing.T) {
		surec := yeniSahteSurec(5615, true)
		surec.sigkillYoksay = true
		ist, _, _ := yeniServeDuzeni(t, surec)

		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		if err := ist.ServeKapat(); err == nil {
			t.Fatalf("ölmeyen süreçte ServeKapat hata dönmeliydi")
		}
		if err := ist.ServeAc(context.Background(), 7717, nil); !errors.Is(err, ErrServeZatenAcik) {
			t.Fatalf("oturum yeri dolu kalmalıydı, alınan: %v", err)
		}

		// Süreç sonradan ölürse serveIzle oturum yerini temizler.
		surec.bitir(&KomutHatasi{Kod: 1})
		surec.bekleSayisiDogrula(t)
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("temizlik sonrası ServeKapat hatası: %v", err)
		}
	})

	t.Run("acilis sirasinda ServeKapat", func(t *testing.T) {
		surec := yeniSahteSurec(5613, false)
		basladi := make(chan struct{})
		sc := &sahteCalistirici{
			baslatIslevi: func(string, []string) (Surec, error) {
				close(basladi)
				return surec, nil
			},
		}

		ist := testIstemcisi(t, sc)
		ist.sureler.acilisZamanAsimi = 2 * time.Second

		olaylar := yeniOlayToplayici()
		acSonuc := make(chan error, 1)
		go func() {
			acSonuc <- ist.ServeAc(context.Background(), 7717, olaylar.bildir)
		}()

		<-basladi
		if err := ist.ServeKapat(); err != nil {
			t.Fatalf("açılış sırasında ServeKapat nil dönmeliydi, alınan: %v", err)
		}
		if err := <-acSonuc; !errors.Is(err, ErrServeKapatildi) {
			t.Fatalf("ServeAc ErrServeKapatildi dönmeliydi, alınan: %v", err)
		}
		surec.bekleSayisiDogrula(t)

		if o := olaylar.sonraki(t); o.Tur != ServeHazirlaniyor {
			t.Fatalf("ServeHazirlaniyor beklendi, alınan %+v", o)
		}
		olaylar.olayYok(t, 25*time.Millisecond)
	})

	t.Run("bildir icinden ServeKapat kilitlenmez ve eszamanli iki kapat", func(t *testing.T) {
		surec := yeniSahteSurec(5614, false)
		ist, _, _ := yeniServeDuzeni(t, surec)

		kapandiCh := make(chan ServeOlayi, 1)
		var bildirKapatHatasi error

		bildir := func(o ServeOlayi) {
			switch o.Tur {
			case ServeAcik:
				var wg sync.WaitGroup
				wg.Add(2)
				go func() {
					defer wg.Done()
					bildirKapatHatasi = ist.ServeKapat()
				}()
				go func() {
					defer wg.Done()
					_ = ist.ServeKapat()
				}()
				wg.Wait()
			case ServeKapandi:
				kapandiCh <- o
			}
		}

		if err := ist.ServeAc(context.Background(), 7717, bildir); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}

		select {
		case o := <-kapandiCh:
			if o.Hata != nil {
				t.Fatalf("beklenen Hata:nil, alınan: %v", o.Hata)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("bildir içinden ServeKapat kilitlendi veya ServeKapandi gelmedi")
		}
		if bildirKapatHatasi != nil {
			t.Fatalf("bildir içinden ServeKapat hata verdi: %v", bildirKapatHatasi)
		}
		surec.bekleSayisiDogrula(t)
	})
}

// ServeKapat, açılışın son denetimiyle yayımlanması arasındaki kısacık ana denk gelebilir.
func TestYayimlaKapatmaIsteginiGorur(t *testing.T) {
	ist, _, _ := yeniServeDuzeni(t)
	olaylar := yeniOlayToplayici()
	oturum := &serveOturumu{bildir: olaylar.bildir, kapatIstendi: true, bitti: make(chan struct{})}
	a := &acilis{i: ist, oturum: oturum}
	if err := a.yayimla(); !errors.Is(err, ErrServeKapatildi) || oturum.calisan != nil {
		t.Fatalf("kapatılmış oturum yayımlandı: %v", err)
	}
	olaylar.olayYok(t, 10*time.Millisecond)
}

func TestOlaySirasiYavasBildirVeEszamanlilikYok(t *testing.T) {
	ist, _, _ := yeniServeDuzeni(t)

	ilkOlayGeldi := make(chan struct{})
	ilkOlayBirak := make(chan struct{})
	var ilkOlayBirKez sync.Once
	var aktifBildir atomic.Int32
	var eszamanliCagri atomic.Bool
	olaylar := yeniOlayToplayici()

	bildir := func(o ServeOlayi) {
		if aktifBildir.Add(1) > 1 {
			eszamanliCagri.Store(true)
		}
		defer aktifBildir.Add(-1)

		ilkOlayBirKez.Do(func() {
			close(ilkOlayGeldi)
			<-ilkOlayBirak
		})
		olaylar.bildir(o)
	}

	if err := ist.ServeAc(context.Background(), 7717, bildir); err != nil {
		t.Fatalf("1. ServeAc hatası: %v", err)
	}
	<-ilkOlayGeldi

	// İlk olay hâlâ bekletilirken kapatıp yeniden açıyoruz.
	if err := ist.ServeKapat(); err != nil {
		t.Fatalf("1. ServeKapat hatası: %v", err)
	}
	if err := ist.ServeAc(context.Background(), 7717, bildir); err != nil {
		t.Fatalf("2. ServeAc hatası: %v", err)
	}

	close(ilkOlayBirak)

	beklenenSira := []ServeOlayTuru{
		ServeHazirlaniyor,
		ServeAcik,
		ServeKapandi,
		ServeHazirlaniyor,
		ServeAcik,
	}
	for idx, beklenen := range beklenenSira {
		alinan := olaylar.sonraki(t)
		if alinan.Tur != beklenen {
			t.Fatalf("olay %d: beklenen %v, alınan %+v", idx, beklenen, alinan)
		}
	}
	if eszamanliCagri.Load() {
		t.Fatalf("bildir işlevi eşzamanlı çağrıldı")
	}

	if err := ist.ServeKapat(); err != nil {
		t.Fatalf("2. ServeKapat hatası: %v", err)
	}
	if son := olaylar.sonraki(t); son.Tur != ServeKapandi {
		t.Fatalf("son olay ServeKapandi olmalıydı, alınan %+v", son)
	}
}

func pidDosyasiDogrula(t *testing.T, klasor string, beklenenPid int) {
	t.Helper()
	veri, err := os.ReadFile(pidDosyasiYolu(klasor))
	if err != nil {
		t.Fatalf("serve.pid okunamadı: %v", err)
	}
	beklenen := strconv.Itoa(beklenenPid) + "\n"
	if string(veri) != beklenen {
		t.Fatalf("serve.pid = %q, beklenen %q", string(veri), beklenen)
	}
}

func pidDosyasiYokDogrula(t *testing.T, klasor string) {
	t.Helper()
	if _, err := os.Stat(pidDosyasiYolu(klasor)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("serve.pid silinmiş olmalıydı, stat hatası: %v", err)
	}
}
