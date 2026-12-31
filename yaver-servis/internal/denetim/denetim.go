// Package denetim, Yaver'in çalışması için bu Mac'te nelerin hazır, nelerin eksik olduğunu
// söyler. Yalnızca okur: eksiği kullanıcı giderir, Yaver hiçbir ayarı kendisi değiştirmez.
package denetim

import (
	"context"
	"fmt"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

// azamiSure, takılan bir denetimin kurulum ekranını bekletebileceği en uzun süredir.
const azamiSure = time.Second

const (
	ekranPaylasmaKapisi = 5900
	uzaktanOturumKapisi = 22
)

// Durum, bir maddenin denetim sonucudur.
type Durum string

const (
	DurumTamam Durum = "tamam"
	// DurumEksik yalnızca zorunlu maddelerde kullanılır.
	DurumEksik Durum = "eksik"
	// DurumIstegeBagli, eksik olan ama Yaver'in çalışmasını engellemeyen maddeyi anlatır.
	DurumIstegeBagli Durum = "istegeBagli"
	// DurumBilinmiyor, denetlenemeyen maddeyi anlatır; eksik demek kullanıcıyı yanlış yere yollardı.
	DurumBilinmiyor Durum = "bilinmiyor"
)

// EylemTuru, düğmeye basılınca uygulamanın ne yapacağını söyler.
type EylemTuru string

const (
	// EylemAdres, Eylem.Adres'i açar.
	EylemAdres EylemTuru = "adres"
	// EylemTailscaleAc, Tailscale uygulamasını açar. Adresi yoktur: uygulamanın yerini ve
	// kimliğini Yaver.app bilir.
	EylemTailscaleAc EylemTuru = "tailscale-ac"
)

// Eylem, eksiği gidermeye götüren düğmedir.
type Eylem struct {
	Tur    EylemTuru `json:"tur"`
	Baslik string    `json:"baslik"`
	Adres  string    `json:"adres,omitempty"`
}

// Madde, kurulum ekranındaki bir satırdır.
type Madde struct {
	ID       string `json:"id"`
	Baslik   string `json:"baslik"`
	Durum    Durum  `json:"durum"`
	Aciklama string `json:"aciklama"`
	// Eylem yalnızca kullanıcının gidereceği bir eksik varken doludur.
	Eylem   *Eylem `json:"eylem,omitempty"`
	Zorunlu bool   `json:"zorunlu"`
}

// TailscaleDurumu, *tailnet.Istemci'nin denetimde kullanılan yüzüdür.
type TailscaleDurumu interface {
	Durum(ctx context.Context) (tailnet.Durum, error)
}

// Bagimliliklar, denetimin dış dünyaya sorduğu sorulardır. Hiçbiri yan etki bırakmamalıdır.
type Bagimliliklar struct {
	Tailscale TailscaleDurumu
	// KapiAcik, bu Mac'te verilen kapıyı dinleyen olup olmadığını söyler.
	KapiAcik func(ctx context.Context, kapi int) (bool, error)
	TmuxVar  func() bool
}

// Denetle bütün maddeleri her zaman aynı sırayla döndürür ve en çok azamiSure kadar sürer.
// Yanıtlanamayan soru yalnızca kendi maddelerini "bilinmiyor" yapar.
func Denetle(ctx context.Context, b Bagimliliklar) []Madde {
	ctx, iptal := context.WithTimeout(ctx, azamiSure)
	defer iptal()

	tailscale := sor(ctx, func() (tailnet.Durum, error) { return b.Tailscale.Durum(ctx) })
	ekran := sor(ctx, func() (bool, error) { return b.KapiAcik(ctx, ekranPaylasmaKapisi) })
	oturum := sor(ctx, func() (bool, error) { return b.KapiAcik(ctx, uzaktanOturumKapisi) })
	tmux := sor(ctx, func() (bool, error) { return b.TmuxVar(), nil })

	// Tek soru üç maddeyi yanıtlar; üçü aynı ana ait olmalı ki birbiriyle çelişmesin.
	t := tailscale()
	return []Madde{
		tailscaleMaddesi(t),
		girisMaddesi(t),
		httpsMaddesi(t),
		ekranMaddesi(ekran()),
		oturumMaddesi(oturum()),
		tmuxMaddesi(tmux()),
	}
}

// HerSeyTamam, zorunlu maddelerin hepsinin tamam olduğunu söyler. Zorunlu maddesi olmayan
// liste henüz denetlenmemiş demektir, hazır sayılmaz.
func HerSeyTamam(maddeler []Madde) bool {
	zorunluVar := false
	for _, m := range maddeler {
		if !m.Zorunlu {
			continue
		}
		if m.Durum != DurumTamam {
			return false
		}
		zorunluVar = true
	}
	return zorunluVar
}

type yanit[T any] struct {
	deger T
	hata  error
}

// sor, soruyu hemen kendi goroutine'inde sorar; dönen işlev yanıtı ya da ctx'in bitmesini bekler.
// Kanal tamponludur: ctx'e kulak asmayan geç bir yanıt, okuyan kalmasa da goroutine'i asılı bırakmaz.
func sor[T any](ctx context.Context, soru func() (T, error)) func() yanit[T] {
	kanal := make(chan yanit[T], 1)
	go func() {
		var y yanit[T]
		defer func() {
			if p := recover(); p != nil {
				y = yanit[T]{hata: fmt.Errorf("denetim çöktü: %v", p)}
			}
			kanal <- y
		}()
		y.deger, y.hata = soru()
	}()

	return func() yanit[T] {
		select {
		case y := <-kanal:
			return y
		case <-ctx.Done():
		}
		// Süre başka bir denetimi beklerken dolmuş olabilir; zamanında gelmiş yanıt atılmaz.
		select {
		case y := <-kanal:
			return y
		default:
			return yanit[T]{hata: ctx.Err()}
		}
	}
}
