package pencere

import (
	"context"
	"encoding/json"
	"os"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

// claudeEkle, Claude Code'un konuşmaya verdiği adı ve durumunu ekler. İkisini de dışarıya bu komutla
// verir (code.claude.com/docs/en/agent-view); kendi dosyaları okunmaz, onların biçimi söz verilmiş değildir.
func (k *Kaynak) claudeEkle(ctx context.Context, pencereler []*Pencere) {
	kimle := map[int]*Pencere{}
	for _, p := range pencereler {
		if p.Ajan == "claude" {
			kimle[p.surec] = p
		}
	}
	yol := k.claudeYolu()
	if len(kimle) == 0 || yol == "" {
		return
	}
	cikti, err := k.calistir(ctx, yol, "agents", "--json")
	var oturumlar []struct {
		Surec int    `json:"pid"`
		Ad    string `json:"name"`
		Durum string `json:"status"`
	}
	// Eski sürümde bu komut yoktur; pencere adsız ve durumsuz görünür.
	if err != nil || json.Unmarshal([]byte(cikti), &oturumlar) != nil {
		return
	}
	for _, o := range oturumlar {
		p := kimle[o.Surec]
		if p == nil {
			continue
		}
		p.Baslik = o.Ad
		switch o.Durum {
		case "waiting":
			p.Durum = ajan.DurumBekliyor
		case "busy":
			p.Durum = ajan.DurumCalisiyor
		case "idle":
			p.Durum = ajan.DurumBitti
		}
	}
}

func (k *Kaynak) claudeYolu() string {
	for _, yol := range k.claudeAdaylari {
		if bilgi, err := os.Stat(yol); err == nil && bilgi.Mode().IsRegular() && bilgi.Mode()&0o111 != 0 {
			return yol
		}
	}
	return ""
}
