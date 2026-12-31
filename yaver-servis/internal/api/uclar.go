package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

const (
	azamiGovdeBayti = 4 << 10
	// Sunucunun genel okuma süresi yoktur; gövdeyi damla damla yollayan ya da hiç yollamayan
	// istek bağlantı tutmasın (bkz. govdeyiSinirla).
	govdeOkumaSuresi = 10 * time.Second
)

// Islemler, uçların arkasındaki iştir; *servis.Servis karşılar.
type Islemler interface {
	// MacAdi, Tailscale'deki adı döndürür; bilinmiyorsa boştur.
	MacAdi() string
	// TailnetCihazlari'nın hata metni kullanıcıya gösterilebilir.
	TailnetCihazlari(ctx context.Context) ([]tailnet.Cihaz, error)
	BiletVer(cihazID string, tur gecis.Tur) (string, error)
	// Oturumlar'da tmux'un olmaması hata değildir.
	Oturumlar(ctx context.Context) (oturumlar []terminal.OturumBilgisi, tmux bool, err error)
	// OturumAc'ta ad boşsa adı servis verir; açılan oturumun adını döndürür.
	OturumAc(ctx context.Context, cihazID, ad string) (string, error)
	OturumBitir(ctx context.Context, cihazID, ad string) error
	OturumAdlandir(ctx context.Context, cihazID, ad, yeni string) error

	// Pencereler, terminal uygulamalarında açık duran sekmelerdir (bkz. internal/pencere).
	Pencereler(ctx context.Context) []pencere.Pencere
	// AjanVar yanlışsa arayüz ajan bölümünü hiç göstermez.
	AjanVar() bool
	Ajanlar(ctx context.Context) []ajan.Ajan
	AjanGoster(ctx context.Context, cihazID, id string) error
	OrcaTelefonda(ctx context.Context) bool

	// DosyaVar ve PanoVar /api/kimlik içindir; klasörü açmaz, panoya dokunmaz.
	DosyaVar() bool
	PanoVar() bool
	Dosyalar() ([]dosya.Bilgi, error)
	// DosyaYaz'ın döndürdüğü ad, çakışma yüzünden istenenden farklı olabilir.
	DosyaYaz(cihazID, ad string, kaynak io.Reader) (dosya.Bilgi, error)
	DosyaAc(cihazID, ad string) (io.ReadCloser, dosya.Bilgi, error)
	// DosyaBiletiVer'in bileti yalnızca verilen adı indirir.
	DosyaBiletiVer(cihazID, ad string) (string, error)
	PanoOku(ctx context.Context, cihazID string) (string, error)
	PanoYaz(ctx context.Context, cihazID, metin string) error

	// EkranGirisiKayitli doğruysa telefon giriş sayfasını göstermeden bağlanır.
	EkranGirisiKayitli() bool
	// EkranGirisiUnut, Anahtar Zinciri'ndeki giriş bilgisini sildirir; kayıt yoksa da hata değildir.
	EkranGirisiUnut(cihazID string)

	// CihazGorseli, bu Mac'in kartta duracak PNG'si ve içeriğinin kısa imzasıdır; ikisi de boş
	// olabilir. Dönen dilim değiştirilmez.
	CihazGorseli() (png []byte, imza string)
}

// Ekran, WS /ws/ekran ucudur; *ekran.Kopru karşılar.
type Ekran interface {
	http.Handler
	// Acik, Ekran Paylaşma'nın şu an bağlantı kabul edip etmediğini söyler.
	Acik() bool
}

// Terminal, WS /ws/terminal ucudur; *terminalkoprusu.Kopru karşılar.
type Terminal interface {
	http.Handler
	// TmuxVar, bağlantı kopunca oturumun yaşayıp yaşamayacağını söyler.
	TmuxVar() bool
}

type kimlikYaniti struct {
	Ad         string           `json:"ad"`
	Surum      string           `json:"surum"`
	API        int              `json:"api"`
	Ozellikler ozelliklerYaniti `json:"ozellikler"`
	// Gorsel, /api/gorsel'deki resmin imzasıdır: telefon resmi ancak imza değişince indirir.
	Gorsel string `json:"gorsel,omitempty"`
}

type ozelliklerYaniti struct {
	Ekran    bool `json:"ekran"`
	Terminal bool `json:"terminal"`
	Tmux     bool `json:"tmux"`
	Dosya    bool `json:"dosya"`
	Pano     bool `json:"pano"`
	Ajan     bool `json:"ajan"`
}

type cihazlarYaniti struct {
	Cihazlar []tailnet.Cihaz `json:"cihazlar"`
}

type biletIstegi struct {
	Tur *string `json:"tur"`
	// Ad yalnızca tur "dosya" iken verilir ve o zaman zorunludur.
	Ad *string `json:"ad"`
}

type biletYaniti struct {
	Bilet string `json:"bilet"`
	// Giris yalnızca ekran biletinde gelir: "kayitli" ise Mac'e girişi servis kayıtlı bilgiyle
	// yapar, "sor" ise telefon adı ve parolayı sorar.
	Giris string `json:"giris,omitempty"`
}

const (
	girisKayitli = "kayitli"
	girisSor     = "sor"
)

// apiUclari, /api ve /ws altındaki bütün uçların tek listesidir. Yeni uç buraya sınıfıyla
// yazılır; yazılmazsa yetki zinciri 403 döner.
func apiUclari(s Secenekler) []uc {
	is := s.Islemler
	aktarimSuresi := s.AktarimSuresi
	if aktarimSuresi <= 0 {
		aktarimSuresi = varsayilanAktarimSuresi
	}
	return []uc{
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/kimlik", Sinif: yetki.SinifKimlik},
			isleyici: kimlikSun(s.Surum, is, s.Ekran, s.Terminal),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/cihazlar", Sinif: yetki.SinifCihaz},
			isleyici: cihazlarSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/gorsel", Sinif: yetki.SinifCihaz},
			isleyici: gorselSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPost, Yol: "/api/bilet", Sinif: yetki.SinifCihaz},
			isleyici: biletSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/ws/ekran", Sinif: yetki.SinifBiletli, BiletTuru: string(gecis.TurEkran)},
			isleyici: s.Ekran.ServeHTTP,
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/ws/terminal", Sinif: yetki.SinifBiletli, BiletTuru: string(gecis.TurTerminal)},
			isleyici: s.Terminal.ServeHTTP,
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodDelete, Yol: "/api/ekran-girisi", Sinif: yetki.SinifCihaz},
			isleyici: ekranGirisiUnutSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/oturumlar", Sinif: yetki.SinifCihaz},
			isleyici: oturumlarSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPost, Yol: "/api/oturumlar", Sinif: yetki.SinifCihaz},
			isleyici: oturumAcSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodDelete, Yol: "/api/oturumlar/{ad}", Sinif: yetki.SinifCihaz},
			isleyici: oturumBitirSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPatch, Yol: "/api/oturumlar/{ad}", Sinif: yetki.SinifCihaz},
			isleyici: oturumAdlandirSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/ajanlar", Sinif: yetki.SinifCihaz},
			isleyici: ajanlarSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPost, Yol: "/api/ajanlar/{id}", Sinif: yetki.SinifCihaz},
			isleyici: ajanGosterSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/dosyalar", Sinif: yetki.SinifCihaz},
			isleyici: dosyalarSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPost, Yol: "/api/dosyalar", Sinif: yetki.SinifCihaz},
			isleyici: dosyaYukleSun(is, aktarimSuresi, s.govdeSuresi()),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/dosyalar/{ad}", Sinif: yetki.SinifIndirme, BiletTuru: string(gecis.TurDosya)},
			isleyici: dosyaIndirSun(is, aktarimSuresi),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodGet, Yol: "/api/pano", Sinif: yetki.SinifCihaz},
			isleyici: panoOkuSun(is),
		},
		{
			Uc:       yetki.Uc{Yontem: http.MethodPost, Yol: "/api/pano", Sinif: yetki.SinifCihaz},
			isleyici: panoYazSun(is, s.govdeSuresi()),
		},
	}
}

func kimlikSun(surum string, is Islemler, ekran Ekran, terminal Terminal) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		ad := is.MacAdi()
		if ad == "" {
			ad = makineAdi()
		}
		yanit := kimlikYaniti{
			Ad:    ad,
			Surum: surum,
			API:   apiSurumu,
			Ozellikler: ozelliklerYaniti{
				Ekran:    ekran.Acik(),
				Terminal: true, // tmux olmasa da kabuk açılır
				Tmux:     terminal.TmuxVar(),
				Dosya:    is.DosyaVar(),
				Pano:     is.PanoVar(),
				Ajan:     is.AjanVar(),
			},
		}
		_, yanit.Gorsel = is.CihazGorseli()
		jsonYaz(w, http.StatusOK, yanit)
	}
}

// gorselSun, bu Mac'in kendi görselini verir. Telefon başka bir Mac'in sayfasındayken de ister.
func gorselSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		png, imza := is.CihazGorseli()
		if imza == "" {
			hataYaz(w, http.StatusNotFound, "gorsel-yok", "Bu Mac’in görseli yok.")
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Content-Length", strconv.Itoa(len(png)))
		_, _ = w.Write(png)
	}
}

func cihazlarSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazlar, err := is.TailnetCihazlari(r.Context())
		if err != nil {
			hataYaz(w, http.StatusServiceUnavailable, "cihazlar-okunamadi", err.Error())
			return
		}
		if cihazlar == nil {
			cihazlar = []tailnet.Cihaz{}
		}
		jsonYaz(w, http.StatusOK, cihazlarYaniti{Cihazlar: cihazlar})
	}
}

func biletSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var istek biletIstegi
		if !govdeOku(w, r, &istek) || istek.Tur == nil {
			istekGecersizYaz(w)
			return
		}
		cihazID, _ := yetki.CihazID(r.Context())
		dosyaBileti := gecis.Tur(*istek.Tur) == gecis.TurDosya
		// Dosya bileti adsız verilmez, öbür biletler ad almaz: adı yok sayılan bir istek,
		// istediği dosyaya bağlı olmayan bir bilet aldığını fark etmezdi.
		if dosyaBileti != (istek.Ad != nil) {
			istekGecersizYaz(w)
			return
		}
		var (
			bilet string
			err   error
		)
		if dosyaBileti {
			if bilet, err = is.DosyaBiletiVer(cihazID, *istek.Ad); err != nil {
				dosyaHatasiYaz(w, err, false)
				return
			}
		} else {
			bilet, err = is.BiletVer(cihazID, gecis.Tur(*istek.Tur))
		}
		switch {
		case err == nil:
			yanit := biletYaniti{Bilet: bilet}
			if gecis.Tur(*istek.Tur) == gecis.TurEkran {
				yanit.Giris = girisSor
				if is.EkranGirisiKayitli() {
					yanit.Giris = girisKayitli
				}
			}
			jsonYaz(w, http.StatusOK, yanit)
		case errors.Is(err, gecis.ErrTurGecersiz):
			hataYaz(w, http.StatusBadRequest, "tur-gecersiz", "Bu bağlantı türü bu Mac’te yok. Mac’inde Yaver’i güncelle.")
		default:
			hataYaz(w, http.StatusInternalServerError, "ic-hata", "Bağlantı açılamadı. Yeniden dene.")
		}
	}
}

func ekranGirisiUnutSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazID, _ := yetki.CihazID(r.Context())
		is.EkranGirisiUnut(cihazID)
		w.WriteHeader(http.StatusNoContent)
	}
}

// govdeOku, küçük bir JSON nesnesini okur; bilinmeyen alanlar yok sayılır.
func govdeOku(w http.ResponseWriter, r *http.Request, hedef any) bool {
	tur, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || tur != "application/json" {
		return false
	}
	// Okuma süresini govdeyiSinirla kurmuştur. Yalnızca sonuna dek okunan gövdeden sonra
	// kaldırılır: yarım kalan gövdenin kalanını sunucu yanıttan önce okuyup atar ve süre
	// kalksaydı gövdesini yollamayan istek bağlantıyı tutmayı sürdürürdü.
	govde, err := io.ReadAll(http.MaxBytesReader(w, r.Body, azamiGovdeBayti))
	if err != nil {
		return false
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	return json.Unmarshal(govde, hedef) == nil
}

func istekGecersizYaz(w http.ResponseWriter) {
	hataYaz(w, http.StatusBadRequest, "istek-gecersiz", "İstek anlaşılamadı. Sayfayı yenileyip yeniden dene.")
}
