package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	apiSurumu       = 2
	azamiPortArtisi = 20
	yerelAdres      = "127.0.0.1"
	azamiPort       = 65535
)

// Dinle, yalnızca 127.0.0.1 üzerinde verilen porttan başlayarak dinleyici açar.
// Port 0 işletim sistemine boş port seçtirir; diğer portlar doluysa en çok +20 denenir.
func Dinle(port int) (net.Listener, error) {
	return dinleAralik(port, azamiPortArtisi, func(adres string) (net.Listener, error) {
		return net.Listen("tcp4", adres)
	})
}

func dinleAralik(port, azamiArtis int, ac func(adres string) (net.Listener, error)) (net.Listener, error) {
	if port < 0 || port > azamiPort {
		return nil, fmt.Errorf("geçersiz port: %d (0 ile %d arasında olmalıdır)", port, azamiPort)
	}
	if port == 0 {
		return ac(fmt.Sprintf("%s:0", yerelAdres))
	}

	sonPort := min(port+azamiArtis, azamiPort)
	for aday := port; aday <= sonPort; aday++ {
		dinleyici, err := ac(fmt.Sprintf("%s:%d", yerelAdres, aday))
		if err == nil {
			return dinleyici, nil
		}
		if !errors.Is(err, syscall.EADDRINUSE) {
			return nil, fmt.Errorf("%s:%d dinlenemedi: %w", yerelAdres, aday, err)
		}
	}

	return nil, fmt.Errorf("uygun yerel port bulunamadı (%d–%d aralığı dolu)", port, sonPort)
}

// Yetki, HTTP sunucusunun yetki zinciri için gereken bağımlılıkları taşır.
type Yetki struct {
	Kimlik    yetki.KimlikKaynagi
	Bilet     yetki.BiletDenetcisi
	Kapi      int
	RedBildir func(yetki.RedNedeni, string, string)
}

type uc struct {
	yetki.Uc
	isleyici http.HandlerFunc
}

type hataYaniti struct {
	Hata  string `json:"hata"`
	Mesaj string `json:"mesaj"`
}

// Secenekler, sunucunun kurulması için gerekenlerdir. Hepsi zorunludur; Yetki'nin boş
// bırakılan parçaları her isteği reddeder.
type Secenekler struct {
	Surum  string
	Arayuz fs.FS
	// Logolar, kullanıcının ajan programları için logo koyduğu klasördür. Zorunlu değildir.
	Logolar  fs.FS
	Yetki    Yetki
	Islemler Islemler
	Ekran    Ekran
	Terminal Terminal
	Kayit    *slog.Logger
	// AktarimSuresi, dosya aktarımında ilerlemeyen bağlantının bırakılacağı süredir;
	// sıfırsa varsayılan kullanılır. Zorunlu değildir.
	AktarimSuresi time.Duration
	// GovdeSuresi, okunmayan ya da yarım kalan istek gövdesinin bağlantıyı tutabileceği en
	// uzun süredir; sıfırsa varsayılan kullanılır. Zorunlu değildir.
	GovdeSuresi time.Duration
}

// YeniSunucu, yerel HTTP sunucusunu tek bir uç listesi ve en dışta yetki zinciriyle kurar.
func YeniSunucu(s Secenekler) *http.Server {
	uclar := slices.Concat(arayuzUclari(s.Arayuz), logoUclari(s.Logolar, s.Kayit), apiUclari(s))

	mux := http.NewServeMux()
	isleyici := govdeyiSinirla(isleyiciKur(mux, uclar, s.Yetki), s.govdeSuresi())

	return &http.Server{
		Handler: isleyici,
		// OPTIONS * isteği Go'nun yerleşik 200 yanıtına gitmesin, yetki zincirinden geçsin diye kapatılır.
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            10 * time.Second,
		IdleTimeout:                  60 * time.Second,
		MaxHeaderBytes:               64 << 10,
		// ReadTimeout ve WriteTimeout özellikle verilmez: WebSocket bağlantıları ve büyük dosya
		// akışları bu sunucudan geçer, gövde süresi uç başına belirlenmeli.
		ErrorLog: slog.NewLogLogger(s.Kayit.Handler(), slog.LevelError),
	}
}

func (s Secenekler) govdeSuresi() time.Duration {
	if s.GovdeSuresi > 0 {
		return s.GovdeSuresi
	}
	return govdeOkumaSuresi
}

// govdeyiSinirla, gövdeli her isteğe yetki zincirinden de önce okuma süresi koyar. Sunucu,
// işleyicinin okumadığı gövdeyi yanıttan önce kendisi okuyup atar ve genel okuma süresi
// olmadığı için gövdesini hiç yollamayan istek, reddedilse bile, bağlantıyı süresiz tutardı.
// Gövdeyi sonuna dek okuyan işleyici süreyi kaldırır; uzun süren yükleme kendi süresini kurar.
func govdeyiSinirla(sonraki http.Handler, sure time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 {
			// Desteklemeyen yazıcıda (test kaydedicisi) süre konmaz.
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(sure))
		}
		sonraki.ServeHTTP(w, r)
	})
}

func isleyiciKur(mux *http.ServeMux, uclar []uc, erisim Yetki) http.Handler {
	kayitli := make(map[string]bool, len(uclar))
	yetkiUclar := make([]yetki.Uc, len(uclar))
	for i, u := range uclar {
		yetkiUclar[i] = u.Uc
		desen := u.Yontem + " " + muxYol(u.Yol)
		mux.HandleFunc(desen, u.isleyici)
		kayitli[desen] = true
	}

	var secenekler []yetki.Secenek
	if erisim.RedBildir != nil {
		secenekler = append(secenekler, yetki.RedBildir(erisim.RedBildir))
	}
	zincir := yetki.Yeni(erisim.Kimlik, erisim.Bilet, erisim.Kapi, yetkiUclar, secenekler...)

	icIsleyici := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Listeye yazılmadan mux'a eklenen bir uç, parametreli bir uçun altına düşse bile açılmaz.
		_, desen := mux.Handler(r)
		if !kayitli[desen] {
			hataYaz(w, http.StatusForbidden, "izin-yok", "Bu isteğe izin verilmiyor.")
			return
		}
		mux.ServeHTTP(w, r)
	})

	// Yetki zinciri en dışta kurulur ki mux'ın 301 yol temizlemesi zincirden önce çalışmasın.
	return zincir.Sar(icIsleyici)
}

func muxYol(yol string) string {
	if yol == "/" {
		return "/{$}"
	}
	return yol
}

func hataYaz(w http.ResponseWriter, durum int, kod, mesaj string) {
	jsonYaz(w, durum, hataYaniti{Hata: kod, Mesaj: mesaj})
}

func jsonYaz(w http.ResponseWriter, durum int, govde any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(durum)
	kodlayici := json.NewEncoder(w)
	kodlayici.SetEscapeHTML(false)
	_ = kodlayici.Encode(govde)
}

func makineAdi() string {
	ad, err := os.Hostname()
	return makineAdiCoz(ad, err)
}

func makineAdiCoz(ham string, err error) string {
	if err != nil {
		return "Mac"
	}
	if nokta := strings.IndexByte(ham, '.'); nokta >= 0 {
		ham = ham[:nokta]
	}
	ham = strings.TrimSpace(ham)
	if ham == "" {
		return "Mac"
	}
	return ham
}
