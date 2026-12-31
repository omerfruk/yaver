// Package pencereac, öbür Mac'te açık duran bir terminali bu Mac'in terminal penceresinde gösterir.
// Bağlantı telefonun kullandığı uçtan ve aynı denetimlerden geçer; SSH gerekmez.
package pencereac

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

const (
	baglanmaSuresi = 20 * time.Second
	izinArasi      = 2 * time.Second
	izinSuresi     = 2 * time.Minute
	azamiYanit     = 64 << 10
	azamiIleti     = 1 << 20

	izinBekleniyor = websocket.StatusCode(4470)

	// toparla, yansıtmanın değiştirdiği terminal kiplerini geri alır.
	toparla = "\x1b[?2026l\x1b[0m\x1b[?7h\x1b[?25h\r\n"
)

// hata, kullanıcıya terminalde gösterilen açıklamadır.
type hata string

func (h hata) Error() string { return string(h) }

const (
	macYok    = hata("Bu Mac Tailscale ağında bulunamadı. Yaver’deki listeyi yenileyip yeniden dene.")
	ulasilmaz = hata("Mac’e ulaşılamadı. Açık olduğunu ve Yaver’in çalıştığını denetle.")
	eski      = hata("O Mac’teki Yaver bu terminali açamadı. Yaver’i orada güncelle.")
	kimlikYok = hata("Bu terminal açılamaz. Yaver’deki listeyi yenileyip yeniden dene.")
	koptu     = hata("Bağlantı koptu.")
)

// Kodlar /ws/terminal'in kapanış kodlarıdır; aynıları telefon arayüzünde de vardır.
var nedenler = map[websocket.StatusCode]hata{
	4401: "O Mac’te uzaktan erişim kapandı.",
	4403: "Bağlantı o Mac’ten kesildi.",
	4429: "Aynı Mac’e yeni bir bağlantı açıldığı için bu kapandı.",
	4470: "O Mac’te izin verilmedi. Oradaki “Yaver, iTerm’i denetlemek istiyor” sorusunu onaylayıp yeniden dene.",
	4471: "Yaver’in iTerm izni yok. O Mac’te Sistem Ayarları > Gizlilik ve Güvenlik > Otomasyon’dan Yaver’in altındaki iTerm’i aç.",
	4472: "iTerm’in API’si kapalı. O Mac’te iTerm > Settings > General > Magic’ten “Enable Python API”yi aç.",
	4473: "Bu terminal kapanmış ya da dışarıdan açılamıyor.",
	4500: "O Mac’te beklenmeyen bir hata oldu. Yeniden dene.",
}

// Istek, neyin nereden nereye gösterileceğidir.
type Istek struct {
	Mac, ID string
	Durum   func(context.Context) (tailnet.Durum, error)
	Kapi    int
	Girdi   io.Reader
	Cikti   io.Writer
	// Ham, terminali tuşları olduğu gibi veren kipe alır; dönen işlev geri koyar.
	Ham func() (geri func(), err error)
	Yol *http.Transport // nil: olağan yol
	ara time.Duration   // testler kısaltır
}

// Goster, terminal kapanana dek dönmez. Olağan bitişte nil döner; hata kullanıcıya gösterilebilir.
func Goster(ctx context.Context, i Istek) error {
	if !pencere.Bizim(i.ID) {
		return kimlikYok
	}
	d, err := i.Durum(ctx)
	mac := strings.ToLower(strings.TrimSuffix(i.Mac, "."))
	if err != nil || !d.SahibininAdi(mac) {
		return macYok
	}
	if i.Yol == nil {
		// Vekil sunucu kullanılmaz: tailnet adresi dışarıdaki bir vekile sorulmamalıdır.
		i.Yol = &http.Transport{Proxy: nil}
	}
	if i.ara == 0 {
		i.ara = izinArasi
	}
	b := &baglayici{istemci: &http.Client{Transport: i.Yol, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		kok: kok(mac, i.Kapi), bizim: kok(strings.ToLower(d.BuCihaz.DNSAdi), i.Kapi), id: i.ID}

	geri, err := i.Ham()
	if err != nil {
		return hata("Bu pencere bir terminal değil.")
	}
	defer geri()
	ctx, iptal := context.WithCancel(ctx)
	defer iptal()
	girdi := make(chan []byte)
	go girdiOku(ctx, i.Girdi, girdi)

	son := time.Now().Add(izinSuresi)
	for ilk := true; ; ilk = false {
		soket, err := b.baglan(ctx)
		if err != nil {
			return err
		}
		basladi, kod := akit(ctx, soket, girdi, i.Cikti)
		if basladi {
			_, _ = io.WriteString(i.Cikti, toparla)
		}
		switch {
		case kod == websocket.StatusNormalClosure || ctx.Err() != nil:
			return nil
		case kod == izinBekleniyor && time.Now().Before(son):
			if ilk {
				_, _ = io.WriteString(i.Cikti, "O Mac’te izin bekleniyor: ekrandaki “Yaver, iTerm’i denetlemek istiyor” sorusunu onayla.\r\n")
			}
			select {
			case <-time.After(i.ara):
			case <-ctx.Done():
				return nil
			}
			continue
		}
		if neden, varMi := nedenler[kod]; varMi {
			return neden
		}
		return koptu
	}
}

func kok(dnsAdi string, kapi int) string {
	if kapi == 443 {
		return "https://" + dnsAdi
	}
	return fmt.Sprintf("https://%s:%d", dnsAdi, kapi)
}

type baglayici struct {
	istemci        *http.Client
	kok, bizim, id string
}

func (b *baglayici) baglan(ctx context.Context) (*websocket.Conn, error) {
	ctx, iptal := context.WithTimeout(ctx, baglanmaSuresi)
	defer iptal()
	istek, err := http.NewRequestWithContext(ctx, http.MethodPost, b.kok+"/api/bilet", bytes.NewReader([]byte(`{"tur":"terminal"}`)))
	if err != nil {
		return nil, macYok
	}
	istek.Header.Set("Content-Type", "application/json")
	// Karşı taraf, isteğin sahibin bir cihazının sunduğu arayüzden geldiğini bununla anlar.
	istek.Header.Set("Origin", b.bizim)
	yanit, err := b.istemci.Do(istek)
	if err != nil {
		return nil, ulasilmaz
	}
	defer yanit.Body.Close()
	var bilet struct {
		Bilet string `json:"bilet"`
	}
	if yanit.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(yanit.Body, azamiYanit)).Decode(&bilet) != nil || bilet.Bilet == "" {
		return nil, eski
	}
	adres := b.kok + "/ws/terminal?" + url.Values{"bilet": {bilet.Bilet}, "pencere": {b.id}}.Encode()
	soket, red, err := websocket.Dial(ctx, adres, &websocket.DialOptions{HTTPClient: b.istemci, HTTPHeader: http.Header{"Origin": {b.bizim}}})
	if err != nil {
		if red != nil {
			return nil, eski
		}
		return nil, ulasilmaz
	}
	soket.SetReadLimit(azamiIleti)
	return soket, nil
}

// akit, bağlantı kapanana dek iki yönü taşır.
func akit(ctx context.Context, soket *websocket.Conn, girdi <-chan []byte, cikti io.Writer) (basladi bool, kod websocket.StatusCode) {
	defer soket.CloseNow()
	yasam, iptal := context.WithCancel(ctx)
	defer iptal()
	go func() {
		for {
			select {
			case <-yasam.Done():
				return
			case veri, acik := <-girdi:
				// Pencere kapandı ya da yazılamıyor: okuma da bitsin.
				if !acik || soket.Write(yasam, websocket.MessageBinary, veri) != nil {
					iptal()
					return
				}
			}
		}
	}()
	for {
		tur, veri, err := soket.Read(yasam)
		if err != nil {
			return basladi, websocket.CloseStatus(err)
		}
		if tur != websocket.MessageBinary {
			continue
		}
		basladi = true
		if _, err := cikti.Write(veri); err != nil {
			return basladi, websocket.StatusNormalClosure
		}
	}
}

func girdiOku(ctx context.Context, girdi io.Reader, kanal chan<- []byte) {
	defer close(kanal)
	for {
		parca := make([]byte, 4096)
		n, err := girdi.Read(parca)
		if n > 0 {
			select {
			case kanal <- parca[:n]:
			case <-ctx.Done():
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// HamKip, standart girdideki terminali ham kipe alır. Bunun için bağımlılık eklenmedi; macOS'un kendi
// `stty`'si yapar.
func HamKip() (geri func(), err error) {
	stty := func(argumanlar ...string) (string, error) {
		cmd := exec.Command("/bin/stty", argumanlar...)
		cmd.Stdin = os.Stdin
		cikti, err := cmd.Output()
		return strings.TrimSpace(string(cikti)), err
	}
	eski, err := stty("-g")
	if err != nil || eski == "" {
		return nil, errors.New("terminal yok")
	}
	if _, err := stty("raw", "-echo"); err != nil {
		return nil, err
	}
	return func() { _, _ = stty(eski) }, nil
}
