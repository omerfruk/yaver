package terminalkoprusu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/coder/websocket"

	"github.com/omerfruk/yaver/yaver-servis/internal/kopru"
)

const (
	// Bellekteki tek arabellekler bunlardır. Telefon yavaşsa yazma bekler, yazma bekleyince
	// okuma durur, okuma durunca kabuk yavaşlar; araya kuyruk konsaydı büyürdü.
	kabukArabellegi   = 32 << 10
	telefonArabellegi = 16 << 10

	// azamiMetin, denetim iletisinin sınırıdır; bugünküler elli baytı bulmaz.
	azamiMetin = 1 << 10
)

// baglanti, tek bir telefonla terminal oturumu arasındaki köprüdür.
type baglanti struct {
	hat          *kopru.Hat
	kabuk        kabuk
	adlar        chan string // telefona söylenecek oturum adı; yalnızca sonuncusu bekler
	sonSozSuresi time.Duration
	fareAc       func(ctx context.Context)
}

func (b *baglanti) yurut() {
	b.hat.Yurut(
		// tmux oturumu yaşar, yalnızca bu bağlantının istemcisi biter; tmux yoksa kabuk da biter.
		func() { _ = b.kabuk.Close() },
		b.kabuktanTelefona, b.telefondanKabuga, b.kabukBitisiniIzle, b.adlariYolla,
	)
}

// oturumIletisi, telefona hangi oturuma bağlı olduğunu söyler: bağlanınca ve ad değişince gider.
// Telefon kopunca oturumunu adıyla değil kimliğiyle arar; ad o sırada değişmiş olabilir.
type oturumIletisi struct {
	Tip    string `json:"tip"`
	Kimlik string `json:"kimlik"`
	Ad     string `json:"ad"`
}

// adDegisti beklemez: adı değiştiren istek, yavaş bir telefon yüzünden yanıtsız kalmasın.
func (b *baglanti) adDegisti(ad string) {
	for {
		select {
		case b.adlar <- ad:
			return
		default:
		}
		select {
		case <-b.adlar:
		default:
		}
	}
}

func (b *baglanti) adlariYolla() {
	for {
		select {
		case <-b.hat.Yasam().Done():
			return
		case ad := <-b.adlar:
			ileti, err := json.Marshal(oturumIletisi{Tip: "oturum", Kimlik: b.kabuk.Kimlik(), Ad: ad})
			if err != nil || !b.hat.YazMetin(ileti) {
				return
			}
		}
	}
}

func (b *baglanti) kabuktanTelefona() {
	arabellek := make([]byte, kabukArabellegi)
	for {
		n, err := b.kabuk.Read(arabellek)
		if n > 0 && !b.hat.Yaz(arabellek[:n]) {
			return
		}
		if errors.Is(err, io.EOF) {
			b.hat.Bitir(kopru.OturumBitti)
			return
		}
		if err != nil {
			b.hat.Bitir(kopru.IcHata)
			return
		}
	}
}

// kabukBitisiniIzle, süreç bittiği hâlde çıktısının sonu gelmeyen terminali kapatır. Olağan
// hâlde köprüyü, son çıktıyı da yollayan okuma yönü kapatır.
func (b *baglanti) kabukBitisiniIzle() {
	select {
	case <-b.hat.Yasam().Done():
		return
	case <-b.kabuk.Bitti():
	}
	sonSoz := time.NewTimer(b.sonSozSuresi)
	defer sonSoz.Stop()
	select {
	case <-b.hat.Yasam().Done():
	case <-sonSoz.C:
		b.hat.Bitir(kopru.OturumBitti)
	}
}

func (b *baglanti) telefondanKabuga() {
	arabellek := make([]byte, telefonArabellegi)
	for {
		tur, ileti, tamam := b.hat.Sonraki()
		if !tamam {
			return
		}
		if tur == websocket.MessageText {
			tamam = b.denetimIletisi(ileti, arabellek)
		} else {
			tamam = b.hat.Akit(ileti, arabellek, b.kabugaYaz)
		}
		if !tamam {
			return
		}
	}
}

func (b *baglanti) kabugaYaz(veri []byte) (err error) {
	// Uzun süren bir komut girdisini okumuyorsa terminal yeni tuşları almayı bırakır.
	b.hat.Beklet(func() { _, err = b.kabuk.Write(veri) })
	return err
}

// denetimIletisi, anlaşılmayan iletiyi yok sayar: yeni bir arayüz eski servise tanımadığı bir
// ileti yolladı diye açık oturum kapanmasın.
func (b *baglanti) denetimIletisi(ileti io.Reader, arabellek []byte) bool {
	var metin []byte
	tamam := b.hat.Akit(ileti, arabellek, func(parca []byte) error {
		if len(metin) <= azamiMetin {
			metin = append(metin, parca[:min(len(parca), azamiMetin+1-len(metin))]...)
		}
		return nil
	})
	if !tamam || len(metin) > azamiMetin {
		return tamam
	}
	var i struct {
		Tip   string `json:"tip"`
		Sutun int    `json:"sutun"`
		Satir int    `json:"satir"`
	}
	if json.Unmarshal(metin, &i) != nil {
		return true
	}
	switch i.Tip {
	case "boyut":
		_ = b.kabuk.Boyutla(i.Sutun, i.Satir)
	case "fare":
		b.fareAc(b.hat.Yasam())
	}
	return true
}
