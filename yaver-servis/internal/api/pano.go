package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

// 1 MB'lık metin yavaş bağlantıda da bu sürede gelir; gövdeyi damla damla yollayan istek
// bağlantı tutmasın.
const panoOkumaSuresi = 30 * time.Second

const duzMetinTuru = "text/plain; charset=utf-8"

func panoOkuSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazID, _ := yetki.CihazID(r.Context())
		metin, err := is.PanoOku(r.Context(), cihazID)
		if err != nil {
			panoHatasiYaz(w, err, false)
			return
		}
		w.Header().Set("Content-Type", duzMetinTuru)
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, metin)
	}
}

func panoYazSun(is Islemler, govdeSuresi time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !duzMetinMi(r.Header.Get("Content-Type")) {
			istekGecersizYaz(w)
			return
		}
		if r.ContentLength > pano.AzamiBoyut {
			panoHatasiYaz(w, pano.ErrCokBuyuk, true)
			return
		}
		denetim := http.NewResponseController(w)
		_ = denetim.SetReadDeadline(time.Now().Add(panoOkumaSuresi))
		// Sınır okurken uygulanır: boyutunu bildirmeyen gövde belleğe sınırsız alınmasın.
		// Geçerli UTF-8 olup olmadığına pano paketi bakar.
		govde, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pano.AzamiBoyut))
		var tasti *http.MaxBytesError
		switch {
		case errors.As(err, &tasti):
			panoHatasiYaz(w, pano.ErrCokBuyuk, true)
			return
		case err != nil:
			// Süre kaldırılmaz, kısaltılır: sunucu yanıttan önce gövdenin kalanını atmak için
			// okur ve süresiz kalsaydı gövdesini yollamayan istek bağlantıyı tutardı.
			_ = denetim.SetReadDeadline(time.Now().Add(govdeSuresi))
			istekGecersizYaz(w)
			return
		}
		_ = denetim.SetReadDeadline(time.Time{})
		cihazID, _ := yetki.CihazID(r.Context())
		if err := is.PanoYaz(r.Context(), cihazID, string(govde)); err != nil {
			panoHatasiYaz(w, err, true)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// duzMetinMi, charset verilmişse yalnızca UTF-8'i kabul eder; başka kodlamadaki metin panoya
// bozuk yazılırdı.
func duzMetinMi(baslik string) bool {
	tur, parametreler, err := mime.ParseMediaType(baslik)
	if err != nil || tur != "text/plain" {
		return false
	}
	kodlama, varMi := parametreler["charset"]
	return !varMi || strings.EqualFold(kodlama, "utf-8")
}

// panoHatasiYaz'daki kodlar telefon arayüzüyle ortaktır; değişirse arayüz de değişmelidir.
func panoHatasiYaz(w http.ResponseWriter, err error, yazma bool) {
	switch {
	case errors.Is(err, pano.ErrBos) && yazma:
		hataYaz(w, http.StatusBadRequest, "metin-bos", "Gönderilecek metin yok. Önce bir şey yaz ya da yapıştır.")
	case errors.Is(err, pano.ErrBos):
		hataYaz(w, http.StatusConflict, "pano-bos", "Mac’inin panosunda metin yok. Mac’inde bir metin kopyalayıp yeniden dene.")
	case errors.Is(err, pano.ErrCokBuyuk) && yazma:
		hataYaz(w, http.StatusRequestEntityTooLarge, "cok-buyuk", "Metin çok uzun. En çok 1 MB metin gönderilebilir.")
	case errors.Is(err, pano.ErrCokBuyuk):
		hataYaz(w, http.StatusRequestEntityTooLarge, "cok-buyuk", "Mac’inin panosundaki metin çok uzun. En çok 1 MB metin alınabilir.")
	case errors.Is(err, pano.ErrMetinDegil) && yazma:
		hataYaz(w, http.StatusBadRequest, "metin-degil", "Bu içerik düz metin değil. Yalnızca metin gönderilebilir.")
	case errors.Is(err, pano.ErrMetinDegil):
		hataYaz(w, http.StatusConflict, "metin-degil", "Mac’inin panosundaki içerik düz metin değil. Yalnızca metin alınabilir.")
	case errors.Is(err, pano.ErrAracYok):
		hataYaz(w, http.StatusServiceUnavailable, "pano-yok", "Bu Mac’te pano kullanılamıyor.")
	case yazma:
		hataYaz(w, http.StatusInternalServerError, "pano-yazilamadi", "Metin Mac’inin panosuna konamadı. Yeniden dene.")
	default:
		hataYaz(w, http.StatusInternalServerError, "pano-okunamadi", "Mac’inin panosu okunamadı. Yeniden dene.")
	}
}
