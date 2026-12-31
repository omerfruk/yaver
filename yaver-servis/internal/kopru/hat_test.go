package kopru

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
)

// Hat'ın gerçek köprülerdeki davranışı ekran ve terminalkoprusu paketlerinde uçtan uca
// sınanır; burada yalnızca onların tek tek göremediği parçalar vardır.

// Zincir bir gün yanlış bir kaynağı geçirse bile köprü kendi denetimiyle durdurur. Zincir
// burada araya girmesin diye kitaplığa aynı seçenekler doğrudan verilir.
func TestKaynakIkinciKezDenetlenir(t *testing.T) {
	t.Parallel()
	const (
		testHost   = "ornek-mac.tail1234.ts.net:7443"
		testOrigin = "https://" + testHost
	)
	sunucu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ws, err := websocket.Accept(w, r, kabulSecenekleri(r.Host, nil)); err == nil {
			_ = ws.CloseNow()
		}
	}))
	defer sunucu.Close()
	for _, o := range []struct {
		host, origin string
		gecer        bool
	}{
		{testHost, testOrigin, true},
		{testHost, "https://obur-mac.tail1234.ts.net:7443", true},
		{testHost, "https://obur-mac.tail1234.ts.net:8443", false},
		{testHost, "https://obur-mac.tail1234.ts.net", false},
		{testHost, "http://obur-mac.tail1234.ts.net:7443", false},
		{testHost, "https://mac.baska.ts.net:7443", false},
		{testHost, "https://yabanci.example", false},
		{"localhost", "https://yabanci.example", false},
	} {
		ws, yanit, err := websocket.Dial(context.Background(), sunucu.URL, &websocket.DialOptions{
			Host: o.host, HTTPHeader: http.Header{"Origin": {o.origin}},
		})
		if err == nil {
			_ = ws.CloseNow()
		}
		if (err == nil) != o.gecer || (!o.gecer && yanit.StatusCode != http.StatusForbidden) {
			t.Errorf("%s adresine %s: geçmesi %v olmalıydı: %v", o.host, o.origin, o.gecer, err)
		}
	}
}

// Kodlar telefon arayüzüyle ortaktır; biri değişirse arayüz de değişmelidir.
func TestKapanisKodlari(t *testing.T) {
	t.Parallel()
	for _, o := range []struct {
		alinan Kapanis
		kod    int
		neden  string
	}{
		{OturumBitti, 1000, "oturum-bitti"},
		{IletiCokBuyuk, 1009, ""},
		{ErisimKapandi, 4401, "erisim-kapandi"},
		{BaglantiKesildi, 4403, "baglanti-kesildi"},
		{CokBaglanti, 4429, "cok-baglanti"},
		{IcHata, 4500, "ic-hata"},
	} {
		if int(o.alinan.Kod) != o.kod || o.alinan.Neden != o.neden {
			t.Errorf("beklenen %d %q, alınan %+v", o.kod, o.neden, o.alinan)
		}
	}
	if KesmeKapanisi(gecis.KesmeErisimBitti) != ErisimKapandi || KesmeKapanisi(gecis.KesmeKullanici) != BaglantiKesildi {
		t.Error("kesme nedenleri kendi koduyla kapanmalıydı")
	}
	// Tanınmayan neden erişim kapanmış sayılır; "kendin bağlanma" demez.
	if KesmeKapanisi(0) != ErisimKapandi {
		t.Error("bilinmeyen neden erişim kapandı sayılmalıydı")
	}
}

// Mac'teki uç girdiyi almıyorsa telefonun yanıtları okunmaz; suçu telefona yazılmaz.
func TestBekletilenTelefonKapatilmaz(t *testing.T) {
	t.Parallel()
	const bekletme = 500 * time.Millisecond
	bitti := make(chan Kapanis, 1)
	sunucu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := Kabul(w, r, Sureler{Yazma: time.Second, Yoklama: 20 * time.Millisecond, Sessizlik: bekletme / 4, Kapanis: time.Second})
		if h == nil {
			return
		}
		h.Yurut(func() {}, func() {
			arabellek := make([]byte, 64)
			for {
				_, ileti, tamam := h.Sonraki()
				if !tamam || !h.Akit(ileti, arabellek, func(p []byte) error {
					h.Beklet(func() { time.Sleep(bekletme) })
					h.Yaz(p)
					return nil
				}) {
					return
				}
			}
		})
		bitti <- h.neden
	}))
	defer sunucu.Close()

	ctx, iptal := context.WithTimeout(context.Background(), 10*time.Second)
	defer iptal()
	ws, _, err := websocket.Dial(ctx, sunucu.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if err := ws.Write(ctx, websocket.MessageBinary, []byte("yapıştırılan")); err != nil {
		t.Fatal(err)
	}
	if _, veri, err := ws.Read(ctx); err != nil || string(veri) != "yapıştırılan" {
		t.Fatalf("bekletilen telefon bağlı kalmalıydı: %q %v", veri, err)
	}
	_ = ws.Close(websocket.StatusNormalClosure, "")
	if neden := <-bitti; neden != TelefonGitti {
		t.Fatalf("köprü telefon gidince bitmeliydi: %+v", neden)
	}
}

func TestYukseltilemeyenIstek(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	if h := Kabul(rec, httptest.NewRequest(http.MethodGet, "/ws/x", nil), VarsayilanSureler); h != nil || rec.Code < 400 {
		t.Fatalf("yükseltme istemeyen istek reddedilmeliydi: %v %d", h, rec.Code)
	}
}

func TestAciklar(t *testing.T) {
	t.Parallel()
	bitti := func(h *Hat) bool { return h.Yasam().Err() != nil }
	a := YeniAciklar(2)
	ilk, ikinci, ucuncu, baskasi := yeniHat(Sureler{}), yeniHat(Sureler{}), yeniHat(Sureler{}), yeniHat(Sureler{})
	ilkCikar := a.Ekle("bir", ilk)
	ikinciCikar := a.Ekle("bir", ikinci)
	baskaCikar := a.Ekle("iki", baskasi)
	if bitti(ilk) || a.Sayi("bir") != 2 {
		t.Fatal("sınıra dek hiçbiri kapanmamalıydı")
	}
	ucuncuCikar := a.Ekle("bir", ucuncu)
	if !bitti(ilk) || ilk.neden != CokBaglanti || bitti(ikinci) || bitti(ucuncu) || bitti(baskasi) || a.Sayi("bir") != 2 {
		t.Fatalf("yalnızca en eskisi kapanmalıydı: %+v", ilk.neden)
	}
	for _, cikar := range []func(){ilkCikar, ikinciCikar, ucuncuCikar, baskaCikar} {
		cikar()
	}
	if len(a.hatlar) != 0 {
		t.Fatalf("giden telefonların kaydı kalmamalıydı: %v", a.hatlar)
	}
}
