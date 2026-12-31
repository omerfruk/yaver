package servis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// Bu Mac'in uygulaması öbür Mac'lerdeki ajanları ve oturumları da gösterir. Onların listesi, telefonun
// sorduğu uçtan ve aynı denetimlerden geçerek alınır: istek tailnet'te kalır, karşı Mac'in
// Yaver'i isteyenin sahibin cihazı olduğuna kendisi bakar. Ayrı bir yetki ya da anahtar yoktur.

var errMacYanitVermedi = errors.New("öbür Mac yanıt vermedi")

const (
	macYanitSuresi  = 3 * time.Second
	macGosterSuresi = 15 * time.Second
	// susanMacArasi: Yaver'i olmayan Mac her yenilemede listeyi bekletmesin.
	susanMacArasi   = time.Minute
	azamiYanitBayti = 1 << 20
)

type tailnetCihazi = tailnet.Cihaz

type oburMacler struct {
	istemci *http.Client
	kapi    int

	kilit    sync.Mutex
	susanlar map[string]time.Time // cihaz kimliğine göre, son yanıtsız kalan sorgu
}

func yeniOburMacler(yol http.RoundTripper, kapi int) *oburMacler {
	if yol == nil {
		// Vekil sunucu kullanılmaz: tailnet adresi dışarıdaki bir vekile sorulmamalıdır.
		yol = &http.Transport{Proxy: nil, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 1, IdleConnTimeout: 30 * time.Second}
	}
	return &oburMacler{
		istemci: &http.Client{
			Transport:     yol,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		kapi:     kapi,
		susanlar: map[string]time.Time{},
	}
}

// sorulacaklar, açık olan ve az önce yanıtsız kalmamış öbür Mac'lerdir.
func (o *oburMacler) sorulacaklar(d tailnet.Durum) []tailnet.Cihaz {
	o.kilit.Lock()
	defer o.kilit.Unlock()
	var macler []tailnet.Cihaz
	for _, c := range d.Cihazlar {
		sustu, varMi := o.susanlar[c.ID]
		if c.IsletimSistemi == "macOS" && c.Acik && c.DNSAdi != "" && (!varMi || time.Since(sustu) >= susanMacArasi) {
			macler = append(macler, c)
		}
	}
	return macler
}

func (o *oburMacler) ajanlar(ctx context.Context, d tailnet.Durum, mac tailnet.Cihaz) ([]ajan.Ajan, error) {
	ctx, iptal := context.WithTimeout(ctx, macYanitSuresi)
	defer iptal()
	durum, govde, err := o.sor(ctx, d, mac, http.MethodGet, "/api/ajanlar")
	var yanit struct {
		Ajanlar []ajan.Ajan `json:"ajanlar"`
	}
	if err == nil && (durum != http.StatusOK || json.Unmarshal(govde, &yanit) != nil) {
		// Yaver'i eski olan Mac'te bu uç yoktur.
		err = errMacYanitVermedi
	}
	o.kilit.Lock()
	defer o.kilit.Unlock()
	if err != nil {
		o.susanlar[mac.ID] = time.Now()
		return nil, err
	}
	delete(o.susanlar, mac.ID)
	return ajan.Suz(yanit.Ajanlar), nil
}

// oturumlar, öbür Mac'in tmux oturumları ve açık pencereleridir. Alınamaması ajanlarını gizlemez;
// Mac'in yanıt verip vermediğine ajanlar bakar.
func (o *oburMacler) oturumlar(ctx context.Context, d tailnet.Durum, mac tailnet.Cihaz) ([]terminal.OturumBilgisi, []pencere.Pencere) {
	ctx, iptal := context.WithTimeout(ctx, macYanitSuresi)
	defer iptal()
	durum, govde, err := o.sor(ctx, d, mac, http.MethodGet, "/api/oturumlar")
	var yanit struct {
		Oturumlar  []terminal.OturumBilgisi `json:"oturumlar"`
		Pencereler []pencere.Pencere        `json:"pencereler"`
	}
	if err != nil || durum != http.StatusOK || json.Unmarshal(govde, &yanit) != nil {
		return nil, nil
	}
	oturumlar := slices.DeleteFunc(yanit.Oturumlar, func(b terminal.OturumBilgisi) bool { return !terminal.AdGecerli(b.Ad) })
	return oturumlar[:min(len(oturumlar), ajan.AzamiAjan)], pencere.Suz(yanit.Pencereler)
}

func (o *oburMacler) goster(ctx context.Context, d tailnet.Durum, mac tailnet.Cihaz, id string) error {
	if !ajan.KimlikGecerli(id) {
		return ajan.ErrAjanYok
	}
	ctx, iptal := context.WithTimeout(ctx, macGosterSuresi)
	defer iptal()
	durum, _, err := o.sor(ctx, d, mac, http.MethodPost, "/api/ajanlar/"+url.PathEscape(id))
	switch {
	case err != nil:
		return err
	case durum == http.StatusNoContent:
		return nil
	case pencere.Bizim(id) && durum == http.StatusNotFound:
		return pencere.ErrPencereYok
	case pencere.Bizim(id):
		return fmt.Errorf("%w: öbür Mac %d döndü", pencere.ErrAcilamadi, durum)
	case durum == http.StatusNotFound:
		return ajan.ErrAjanYok
	case durum == http.StatusConflict:
		return ajan.ErrOrcaYok
	default:
		return fmt.Errorf("öbür Mac %d döndü", durum)
	}
}

func (o *oburMacler) sor(ctx context.Context, d tailnet.Durum, mac tailnet.Cihaz, yontem, yol string) (durum int, govde []byte, err error) {
	istek, err := http.NewRequestWithContext(ctx, yontem, o.kok(mac.DNSAdi)+yol, nil)
	if err != nil {
		return 0, nil, errMacYanitVermedi
	}
	// Karşı taraf, isteğin sahibin bir cihazının sunduğu arayüzden geldiğini bununla anlar.
	istek.Header.Set("Origin", o.kok(d.BuCihaz.DNSAdi))
	yanit, err := o.istemci.Do(istek)
	if err != nil {
		return 0, nil, errMacYanitVermedi
	}
	defer yanit.Body.Close()
	govde, err = io.ReadAll(io.LimitReader(yanit.Body, azamiYanitBayti+1))
	if err != nil || len(govde) > azamiYanitBayti {
		return 0, nil, errMacYanitVermedi
	}
	return yanit.StatusCode, govde, nil
}

func (o *oburMacler) kok(dnsAdi string) string {
	adres := "https://" + strings.ToLower(dnsAdi)
	if o.kapi != 443 {
		adres += fmt.Sprintf(":%d", o.kapi)
	}
	return adres
}
