//go:build gercek

package tailnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// Bu dosya gerçek Tailscale'e karşı çalışır, bu yüzden "make test"e girmez. Elle:
//
//	go test -tags gercek -count=1 -v -run '^TestGercek' ./internal/tailnet/
//
// Yalnızca 7445 kapısını (YAVER_GERCEK_KAPI ile değişir) açıp kapatır ve cihaz adı yazdırmaz.
// YAVER_GERCEK_CLI verilirse o CLI kullanılır: /usr/local/bin/tailscale sarmalayıcısıyla da
// asıl sürecin öldüğü böyle görülür.

const (
	gercekOrtam       = "YAVER_GERCEK_YARDIMCI"
	gercekKlasorOrtam = "YAVER_GERCEK_KLASOR"
	gercekPortOrtam   = "YAVER_GERCEK_PORT"
)

func gercekKapi(t *testing.T) int {
	t.Helper()
	deger := os.Getenv("YAVER_GERCEK_KAPI")
	if deger == "" {
		return 7445
	}
	kapi, err := strconv.Atoi(deger)
	if err != nil {
		t.Fatalf("YAVER_GERCEK_KAPI sayı değil: %v", err)
	}
	return kapi
}

func gercekIstemci(t *testing.T, klasor string) *Istemci {
	t.Helper()
	secenekler := []Secenek{KapiIle(gercekKapi(t)), KlasorIle(klasor)}
	if yol := os.Getenv("YAVER_GERCEK_CLI"); yol != "" {
		secenekler = append(secenekler, CLIYoluIle(yol))
	}
	return Yeni(secenekler...)
}

// gercekAyar, "serve status --json" çıktısını bizim kapımız ayıklanmış olarak döner:
// kullanıcının kalıcı ayarı ham JSON'uyla, ön plandaki oturumları da kimlikleriyle.
func gercekAyar(t *testing.T, kapi int) (ust map[string]string, oturumlar map[string]string, bizimki bool) {
	t.Helper()
	yol, err := CLIBul()
	if err != nil {
		t.Fatal(err)
	}
	komut := exec.Command(yol, "serve", "status", "--json")
	komut.Env = append(os.Environ(), "TAILSCALE_BE_CLI=true")
	cikti, err := komut.Output()
	if err != nil {
		t.Fatalf("serve durumu okunamadı: %v", err)
	}
	var ham map[string]json.RawMessage
	if err := json.Unmarshal(cikti, &ham); err != nil {
		t.Fatal(err)
	}
	ust, oturumlar = map[string]string{}, map[string]string{}
	for ad, deger := range ham {
		if ad != "Foreground" {
			ust[ad] = string(deger)
			continue
		}
		var on map[string]json.RawMessage
		if err := json.Unmarshal(deger, &on); err != nil {
			t.Fatal(err)
		}
		for kimlik, ayar := range on {
			if bytes.Contains(ayar, []byte(`"`+strconv.Itoa(kapi)+`"`)) {
				bizimki = true
				continue
			}
			oturumlar[kimlik] = string(ayar)
		}
	}
	return ust, oturumlar, bizimki
}

func gercekAyarAyni(t *testing.T, kapi int, onceUst, onceOturum map[string]string) {
	t.Helper()
	ust, oturumlar, _ := gercekAyar(t, kapi)
	if len(ust) != len(onceUst) {
		t.Errorf("kalıcı serve ayarının alan sayısı değişti: %d, önce %d", len(ust), len(onceUst))
	}
	for ad, deger := range onceUst {
		if ust[ad] != deger {
			t.Errorf("kalıcı serve ayarının %s alanı değişti", ad)
		}
	}
	for kimlik, deger := range onceOturum {
		if oturumlar[kimlik] != deger {
			t.Error("başka bir ön plan serve oturumu değişti ya da kapandı (bu sırada sahibi kapatmış olabilir)")
		}
	}
}

func gercekSunucu(t *testing.T, govde string) int {
	t.Helper()
	dinleyici, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sunucu := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, govde)
	})}
	go func() { _ = sunucu.Serve(dinleyici) }()
	t.Cleanup(func() { _ = sunucu.Close() })
	return dinleyici.Addr().(*net.TCPAddr).Port
}

func gercekIstek(adres string) (string, error) {
	istemci := &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	yanit, err := istemci.Get(adres)
	if err != nil {
		return "", errors.New("istek başarısız") // asıl hata adresi içerir
	}
	defer yanit.Body.Close()
	govde, err := io.ReadAll(yanit.Body)
	return string(govde), err
}

func TestGercekDurum(t *testing.T) {
	basla := time.Now()
	d, err := Yeni().Durum(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	acik := 0
	for _, c := range d.Cihazlar {
		if c.Acik {
			acik++
		}
		if c.ID == "" || c.Ad == "" || c.DNSAdi == "" || c.IsletimSistemi == "" || c.BuCihaz {
			t.Error("eksik alanlı cihaz var")
		}
	}
	if d.Hal != HalCalisiyor || d.SahipGirisAdi == "" || !d.BuCihaz.BuCihaz || d.BuCihaz.DNSAdi == "" || d.Sonek == "" {
		t.Errorf("beklenen alanlar boş (hal %v, sahip dolu mu: %t)", d.Hal, d.SahipGirisAdi != "")
	}
	t.Logf("hal %v, başka %d cihaz (%d açık), HTTPS açık: %t, etiketli: %t, %v", d.Hal, len(d.Cihazlar), acik, d.HTTPSAcik, d.Etiketli, time.Since(basla).Round(time.Millisecond))
}

func TestGercekServeAcilipKapanir(t *testing.T) {
	kapi := gercekKapi(t)
	onceUst, onceOturum, acik := gercekAyar(t, kapi)
	if acik {
		t.Fatalf("%d kapısı zaten açık, dokunulmadı", kapi)
	}
	port := gercekSunucu(t, "yaver-deneme")
	i := gercekIstemci(t, filepath.Join(t.TempDir(), "durum"))
	olaylar := make(chan ServeOlayi, 16)
	t.Cleanup(func() { _ = i.ServeKapat() })

	basla := time.Now()
	if err := i.ServeAc(t.Context(), port, func(o ServeOlayi) { olaylar <- o }); err != nil {
		t.Fatal(err)
	}
	t.Logf("açıldı: %v", time.Since(basla).Round(time.Millisecond))
	if o := <-olaylar; o.Tur != ServeHazirlaniyor {
		t.Fatalf("ilk olay %v", o.Tur)
	}
	o := <-olaylar
	if o.Tur != ServeAcik || o.Adres != i.Adres() {
		t.Fatalf("ikinci olay %v", o.Tur)
	}
	basla = time.Now()
	govde, err := gercekIstek(o.Adres + "/")
	if err != nil || govde != "yaver-deneme" {
		t.Fatalf("dış adresten beklenen gövde gelmedi: %v", err)
	}
	t.Logf("dış adresten yanıt: %v", time.Since(basla).Round(time.Millisecond))
	gercekAyarAyni(t, kapi, onceUst, onceOturum)

	basla = time.Now()
	if err := i.ServeKapat(); err != nil {
		t.Fatal(err)
	}
	t.Logf("kapandı: %v", time.Since(basla).Round(time.Millisecond))
	if o := <-olaylar; o.Tur != ServeKapandi || o.Hata != nil {
		t.Fatalf("kapanış olayı %v (hata: %v)", o.Tur, o.Hata)
	}
	if _, _, acik := gercekAyar(t, kapi); acik {
		t.Fatalf("%d kapısı kapanmadı", kapi)
	}
	if _, err := gercekIstek(o.Adres + "/"); err == nil {
		t.Fatal("kapatılan adres hâlâ yanıt veriyor")
	}
	gercekAyarAyni(t, kapi, onceUst, onceOturum)
}

// TestGercekYardimci, bir sonraki testin zorla öldürdüğü "servis" sürecidir.
func TestGercekYardimci(t *testing.T) {
	if os.Getenv(gercekOrtam) == "" {
		t.Skip("yalnızca alt süreç olarak çalışır")
	}
	port, _ := strconv.Atoi(os.Getenv(gercekPortOrtam))
	i := gercekIstemci(t, os.Getenv(gercekKlasorOrtam))
	if err := i.ServeAc(context.Background(), port, nil); err != nil {
		t.Fatal(err)
	}
	_, _ = os.Stdout.WriteString("HAZIR\n")
	select {}
}

func TestGercekArtikTemizle(t *testing.T) {
	kapi := gercekKapi(t)
	onceUst, onceOturum, acik := gercekAyar(t, kapi)
	if acik {
		t.Fatalf("%d kapısı zaten açık, dokunulmadı", kapi)
	}
	klasor := filepath.Join(t.TempDir(), "durum")
	port := gercekSunucu(t, "yaver-deneme")
	i := gercekIstemci(t, klasor)

	servis := exec.Command(os.Args[0], "-test.run=^TestGercekYardimci$")
	servis.Env = append(os.Environ(), gercekOrtam+"=1", gercekKlasorOrtam+"="+klasor, gercekPortOrtam+"="+strconv.Itoa(port))
	cikti, err := servis.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := servis.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = servis.Process.Kill()
		_, _ = servis.Process.Wait()
		_ = i.ArtikTemizle()
	})
	tampon := make([]byte, 6)
	if _, err := io.ReadFull(cikti, tampon); err != nil || string(tampon) != "HAZIR\n" {
		t.Fatal("yardımcı servis serve'ü açamadı")
	}

	// Sahibi yaşarken artık sayılmaz: çalışan ikinci bir servis örneğinin erişimi kesilmesin.
	if err := i.ArtikTemizle(); !errors.Is(err, ErrBaskaServis) {
		t.Fatalf("yaşayan servisin serve süreci artık sanıldı: %v", err)
	}

	if err := servis.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = servis.Wait()
	ham, err := os.ReadFile(filepath.Join(klasor, "serve.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(string(bytes.TrimSpace(ham)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("serve süreci servisle birlikte öldü: %v", err)
	}
	if _, _, acik := gercekAyar(t, kapi); !acik {
		t.Fatal("servis öldürülünce kapı kendiliğinden kapandı; bu test artık bir şey sınamıyor")
	}
	t.Log("servis SIGKILL ile öldü, serve süreci yaşıyor ve kapı açık")

	basla := time.Now()
	if err := i.ArtikTemizle(); err != nil {
		t.Fatal(err)
	}
	t.Logf("temizlendi: %v", time.Since(basla).Round(time.Millisecond))
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Fatalf("serve süreci hâlâ yaşıyor: %v", err)
	}
	if _, _, acik := gercekAyar(t, kapi); acik {
		t.Fatalf("%d kapısı kapanmadı", kapi)
	}
	if _, err := os.Stat(filepath.Join(klasor, "serve.pid")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("süreç numarası dosyası kaldı")
	}
	gercekAyarAyni(t, kapi, onceUst, onceOturum)
}
