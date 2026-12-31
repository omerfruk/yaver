package api

import (
	"errors"
	"net/http"

	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

type oturumlarYaniti struct {
	Tmux      bool                     `json:"tmux"`
	Oturumlar []terminal.OturumBilgisi `json:"oturumlar"`
	// Pencereler tmux dışındadır: bağlanılamaz, Mac'te öne getirilir (POST /api/ajanlar/{id}).
	Pencereler []pencere.Pencere `json:"pencereler"`
}

type oturumAcIstegi struct {
	Ad *string `json:"ad"`
}

type oturumAcYaniti struct {
	Ad string `json:"ad"`
}

func oturumlarSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		oturumlar, tmux, err := is.Oturumlar(r.Context())
		if err != nil {
			hataYaz(w, http.StatusInternalServerError, "ic-hata", "Oturumlar okunamadı. Yeniden dene.")
			return
		}
		if oturumlar == nil {
			oturumlar = []terminal.OturumBilgisi{}
		}
		pencereler := is.Pencereler(r.Context())
		if pencereler == nil {
			pencereler = []pencere.Pencere{}
		}
		jsonYaz(w, http.StatusOK, oturumlarYaniti{Tmux: tmux, Oturumlar: oturumlar, Pencereler: pencereler})
	}
}

func oturumAcSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var istek oturumAcIstegi
		if !govdeOku(w, r, &istek) {
			istekGecersizYaz(w)
			return
		}
		ad := ""
		if istek.Ad != nil {
			if ad = *istek.Ad; ad == "" {
				// Boş ad "adı sen ver" sayılsaydı, adını silen kullanıcı beklemediği bir oturum açardı.
				oturumHatasiYaz(w, terminal.ErrAdGecersiz)
				return
			}
		}
		cihazID, _ := yetki.CihazID(r.Context())
		ad, err := is.OturumAc(r.Context(), cihazID, ad)
		if err != nil {
			oturumHatasiYaz(w, err)
			return
		}
		jsonYaz(w, http.StatusCreated, oturumAcYaniti{Ad: ad})
	}
}

func oturumBitirSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazID, _ := yetki.CihazID(r.Context())
		if err := is.OturumBitir(r.Context(), cihazID, r.PathValue("ad")); err != nil {
			oturumHatasiYaz(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func oturumAdlandirSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var istek struct {
			Ad string `json:"ad"`
		}
		if !govdeOku(w, r, &istek) {
			istekGecersizYaz(w)
			return
		}
		cihazID, _ := yetki.CihazID(r.Context())
		err := is.OturumAdlandir(r.Context(), cihazID, r.PathValue("ad"), istek.Ad)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, terminal.ErrBizimDegil):
			hataYaz(w, http.StatusForbidden, "oturum-bizim-degil", "Bu oturumu Yaver açmadı. Adını Mac’inde açtığın terminalden değiştir.")
		default:
			oturumHatasiYaz(w, err)
		}
	}
}

// oturumHatasiYaz'daki kodlar telefon arayüzüyle ortaktır; değişirse arayüz de değişmelidir.
func oturumHatasiYaz(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, terminal.ErrAdGecersiz):
		hataYaz(w, http.StatusBadRequest, "ad-gecersiz", "Bu ad kullanılamaz. Türkçe harf ve boşluk olmadan en çok 32 harf, rakam, tire ya da alt çizgi yaz; tireyle başlama.")
	case errors.Is(err, terminal.ErrOturumVar):
		hataYaz(w, http.StatusConflict, "oturum-var", "Bu adda bir oturum zaten var. Başka bir ad yaz.")
	case errors.Is(err, terminal.ErrTmuxYok):
		hataYaz(w, http.StatusConflict, "tmux-yok", "Mac’inde tmux kurulu değil. Kurmak için Mac’indeki Terminal’de “brew install tmux” yaz.")
	case errors.Is(err, terminal.ErrOturumYok):
		hataYaz(w, http.StatusNotFound, "oturum-yok", "Bu oturum artık yok. Başka bir yerden kapatılmış.")
	case errors.Is(err, terminal.ErrBizimDegil):
		hataYaz(w, http.StatusForbidden, "oturum-bizim-degil", "Bu oturumu Yaver açmadı. Onu Mac’inde açtığın terminalden kapat.")
	default:
		hataYaz(w, http.StatusInternalServerError, "ic-hata", "İşlem yapılamadı. Yeniden dene.")
	}
}
