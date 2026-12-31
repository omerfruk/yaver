//go:build uzun

package main

import (
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/ekran/sahterfb"
)

// Ekran köprüsünün uzun koşusu. make test'e girmez:
//
//	go test -tags uzun -run TestUzunKosu -timeout 0 -v . -sure 60m -olcum /tam/yol/olcum.csv
//
// Servis ayrı bir süreçtir; ölçülen bellek yalnızca onundur. Sahte Ekran Paylaşma ve telefon
// bu sürecin içindedir. Yarış denetimiyle (-race) koşulmaz, bellek ölçüsünü bozar.
var (
	uzunSure  = flag.Duration("sure", 3*time.Minute, "uzun koşunun süresi")
	uzunOlcum = flag.String("olcum", "uzun-kosu.yerel.csv", "ölçümlerin yazılacağı dosya")
)

const (
	olcumOrtami   = "YAVER_TEST_OLCUM" // servisin kendi ölçümlerini yazacağı dosya
	olcumAraligi  = 10 * time.Second
	isinmaSuresi  = time.Minute // havuzlar ve yığın bu sürede oturur
	kosuBitHizi   = 20_000_000
	azamiRSSArtis = 4 << 10 // KB; koşu ne kadar uzarsa uzasın aynı kalır
)

// Ölçüm servis sürecinin içinden yapılır, çünkü goroutine sayısı dışarıdan görülmez.
func init() {
	yol := os.Getenv(olcumOrtami)
	if yol == "" || os.Getenv(ikiliOrtami) == "" || slices.Contains(os.Args, "serve") || slices.Contains(os.Args, "status") {
		return
	}
	dosya, err := os.Create(yol)
	if err != nil {
		panic(err)
	}
	fmt.Fprintln(dosya, "saniye,rss_kb,yigin_kb,goroutine")
	go func() {
		basi := time.Now()
		for range time.Tick(olcumAraligi) {
			rss, _ := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(os.Getpid())).Output()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			fmt.Fprintf(dosya, "%.0f,%s,%d,%d\n", time.Since(basi).Seconds(), strings.TrimSpace(string(rss)), m.HeapInuse>>10, runtime.NumGoroutine())
		}
	}()
}

// ekraniOynat, değişen bir ekran gibi sabit hızla yollar. Her parçanın başındaki sıra
// numarası, telefonun bir şey kaçırıp kaçırmadığını gösterir.
func ekraniOynat(c net.Conn) {
	go sahterfb.Bekle(c)
	const parcaBoyu, saniyede = 50_000, kosuBitHizi / 8 / 50_000
	parca := make([]byte, parcaBoyu)
	_, _ = rand.NewChaCha8([32]byte{}).Read(parca)
	tik := time.NewTicker(time.Second / saniyede)
	defer tik.Stop()
	for sira := uint64(0); ; sira++ {
		<-tik.C
		binary.BigEndian.PutUint64(parca, sira)
		if _, err := c.Write(parca); err != nil {
			return
		}
	}
}

func TestUzunKosu(t *testing.T) {
	rfb := sahterfb.Baslat(t, ekraniOynat)
	o := yeniAltOrtam(t)
	o.ek = []string{ekranOrtami + "=" + rfb.Adres(), olcumOrtami + "=" + *uzunOlcum}
	s := altSurecBaslat(t, o, "--port", "0")
	ws := s.ekranaBaglan(t)
	ctx, iptal := context.WithCancel(context.Background())
	defer iptal()

	ekranaGir(t, ws)
	var gelen atomic.Int64
	koptu := make(chan error, 1)
	ws.SetReadLimit(-1)
	go func() { koptu <- ekraniIzle(ctx, ws, &gelen) }()

	// Parmak: saniyede yirmi dokunuş iletisi.
	go func() {
		for range time.Tick(50 * time.Millisecond) {
			if ws.Write(ctx, websocket.MessageBinary, []byte{5, 1, 0, 100, 0, 100}) != nil {
				return
			}
		}
	}()

	t.Logf("servis süreci %d, süre %v, ölçümler %s", s.komut.Process.Pid, *uzunSure, *uzunOlcum)
	select {
	case err := <-koptu:
		t.Fatalf("bağlantı koşu bitmeden koptu: %v", err)
	case err := <-s.cikisKanali:
		t.Fatalf("servis koşu bitmeden çıktı: %v", err)
	case <-time.After(*uzunSure):
	}
	t.Logf("%d MB geçti, ortalama %.1f Mbit/sn", gelen.Load()>>20, float64(gelen.Load())*8/1e6/uzunSure.Seconds())

	iptal()
	for son := time.Now().Add(beklemeUstSuresi); rfb.Acik() != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(son) {
			t.Fatal("telefon gidince Ekran Paylaşma ucu kapanmalıydı")
		}
	}
	_ = s.stdin.Close()
	if err := cikisBekle(t, s.cikisKanali); err != nil {
		t.Errorf("servis 0 ile çıkmalıydı: %v", err)
	}
	kararVer(t)
}

// ekraniIzle, akışın eksiksiz geldiğini parça başlarındaki sıra numaralarından doğrular.
func ekraniIzle(ctx context.Context, ws *websocket.Conn, gelen *atomic.Int64) error {
	const parcaBoyu = 50_000
	konum, sira := 0, uint64(0)
	var baslik []byte
	for {
		_, veri, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		gelen.Add(int64(len(veri)))
		for len(veri) > 0 {
			adet := min(len(veri), parcaBoyu-konum)
			if konum < 0 {
				adet = min(len(veri), -konum)
			} else if konum < 8 {
				adet = min(adet, 8-konum)
				baslik = append(baslik, veri[:adet]...)
				if len(baslik) == 8 {
					if n := binary.BigEndian.Uint64(baslik); n != sira {
						return fmt.Errorf("akış bozuldu: %d. parça yerine %d geldi", sira, n)
					}
					sira, baslik = sira+1, baslik[:0]
				}
			}
			veri = veri[adet:]
			if konum += adet; konum == parcaBoyu {
				konum = 0
			}
		}
	}
}

// kararVer, ısınmadan sonraki ilk ve son çeyreğin ortancalarını karşılaştırır: tek tek
// ölçümler çöp toplamayla iner çıkar, sızıntı ise ortancayı kaldırır.
func kararVer(t *testing.T) {
	t.Helper()
	ham, err := os.ReadFile(*uzunOlcum)
	if err != nil {
		t.Fatal(err)
	}
	var sn, rss, yigin, goroutine []float64
	for _, satir := range strings.Split(strings.TrimSpace(string(ham)), "\n")[1:] {
		alanlar := strings.Split(satir, ",")
		var d [4]float64
		for i := range d {
			if d[i], err = strconv.ParseFloat(alanlar[i], 64); err != nil {
				t.Fatalf("ölçüm okunamadı: %q", satir)
			}
		}
		if d[0] < isinmaSuresi.Seconds() {
			continue
		}
		sn, rss, yigin, goroutine = append(sn, d[0]), append(rss, d[1]), append(yigin, d[2]), append(goroutine, d[3])
	}
	if len(rss) < 8 {
		t.Fatalf("karar için ısınmadan sonra en az 8 ölçüm gerekir: %d", len(rss))
	}
	ceyrek := len(rss) / 4
	artis := ortanca(rss[len(rss)-ceyrek:]) - ortanca(rss[:ceyrek])
	t.Logf("%d ölçüm; RSS ilk çeyrek %.1f MB, son çeyrek %.1f MB, en çok %.1f MB, eğim %+.1f KB/dk; yığın %.1f → %.1f MB; goroutine %v–%v",
		len(rss), ortanca(rss[:ceyrek])/1024, ortanca(rss[len(rss)-ceyrek:])/1024, slices.Max(rss)/1024, egim(sn, rss)*60,
		ortanca(yigin[:ceyrek])/1024, ortanca(yigin[len(yigin)-ceyrek:])/1024, slices.Min(goroutine), slices.Max(goroutine))
	if artis > azamiRSSArtis {
		t.Errorf("bellek büyüdü: %+.0f KB", artis)
	}
	if ortanca(goroutine[len(goroutine)-ceyrek:]) > ortanca(goroutine[:ceyrek]) {
		t.Error("goroutine sayısı arttı")
	}
}

func ortanca(d []float64) float64 {
	s := slices.Sorted(slices.Values(d))
	return s[len(s)/2]
}

// egim, en küçük kareler doğrusunun eğimidir (birim/sn).
func egim(x, y []float64) float64 {
	var ox, oy, pay, payda float64
	for i := range x {
		ox, oy = ox+x[i]/float64(len(x)), oy+y[i]/float64(len(y))
	}
	for i := range x {
		pay, payda = pay+(x[i]-ox)*(y[i]-oy), payda+(x[i]-ox)*(x[i]-ox)
	}
	return pay / payda
}
