package api

import (
	"errors"
	"net/http"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

type ajanlarYaniti struct {
	Ajanlar []ajan.Ajan `json:"ajanlar"`
	// OrcaTelefonda doğruysa telefonda Orca'nın uygulaması da vardır.
	OrcaTelefonda bool `json:"orcaTelefonda"`
}

func ajanlarSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ajanlar := is.Ajanlar(r.Context())
		if ajanlar == nil {
			ajanlar = []ajan.Ajan{}
		}
		jsonYaz(w, http.StatusOK, ajanlarYaniti{Ajanlar: ajanlar, OrcaTelefonda: is.OrcaTelefonda(r.Context())})
	}
}

// ajanGosterSun, bu Mac'in ekranında Orca'yı ajana geçirir ya da pencereyi öne getirir; içinde
// çalışana bir şey yapmaz.
func ajanGosterSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazID, _ := yetki.CihazID(r.Context())
		switch err := is.AjanGoster(r.Context(), cihazID, r.PathValue("id")); {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, ajan.ErrAjanYok):
			hataYaz(w, http.StatusNotFound, "ajan-yok", "Bu ajan artık açık değil. Listeyi yenile.")
		case errors.Is(err, ajan.ErrOrcaYok):
			hataYaz(w, http.StatusConflict, "orca-yok", "Orca kapalı. Mac’inde Orca’yı aç, sonra yeniden dene.")
		case errors.Is(err, pencere.ErrPencereYok):
			hataYaz(w, http.StatusNotFound, "pencere-yok", "Bu pencere artık açık değil. Listeyi yenile.")
		case errors.Is(err, pencere.ErrAcilamadi):
			hataYaz(w, http.StatusInternalServerError, "ic-hata", "Pencere öne getirilemedi. Yeniden dene.")
		default:
			hataYaz(w, http.StatusInternalServerError, "ic-hata", "Orca bu ajana geçemedi. Yeniden dene.")
		}
	}
}
