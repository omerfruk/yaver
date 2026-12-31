package api

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/yetki"
)

// varsayilanAktarimSuresi, dosya aktarımında tek bir okuma ya da yazmanın bekleyebileceği en
// uzun süredir. Toplam süre sınırı yoktur: 2 GB'lık video yavaş bağlantıda dakikalarca sürer.
// Süre her parçada yenilenir, böylece yalnızca ilerlemeyen bağlantı bırakılır.
const varsayilanAktarimSuresi = 60 * time.Second

// indirmeCSP, indirilen yanıtın bir biçimde belge olarak açılması hâlinde bile hiçbir şey
// çalıştırmamasını sağlar; asıl koruma attachment ve nosniff'tir.
const indirmeCSP = "default-src 'none'; sandbox"

type dosyalarYaniti struct {
	Dosyalar []dosya.Bilgi `json:"dosyalar"`
}

func dosyalarSun(is Islemler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		liste, err := is.Dosyalar()
		if err != nil {
			dosyaHatasiYaz(w, err, false)
			return
		}
		if liste == nil {
			liste = []dosya.Bilgi{}
		}
		jsonYaz(w, http.StatusOK, dosyalarYaniti{Dosyalar: liste})
	}
}

func dosyaYukleSun(is Islemler, sure, govdeSuresi time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Tür birebir aranır: form gönderimiyle (multipart, urlencoded) gelen gövde dosyaya
		// sınır çizgileriyle birlikte yazılırdı.
		if tur, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || tur != "application/octet-stream" {
			istekGecersizYaz(w)
			return
		}
		ad, tamam := sorgudakiAd(r.URL.RawQuery)
		if !tamam || !dosya.AdGecerli(ad) {
			dosyaHatasiYaz(w, dosya.ErrAdGecersiz, true)
			return
		}
		// Bildirilen boyut yalnızca erken ret içindir; asıl sınırı okunan baytları sayan paket uygular.
		if r.ContentLength > dosya.AzamiBoyut {
			dosyaHatasiYaz(w, dosya.ErrCokBuyuk, true)
			return
		}

		denetim := http.NewResponseController(w)
		cihazID, _ := yetki.CihazID(r.Context())
		bilgi, err := is.DosyaYaz(cihazID, ad, &yenilenenOkuyucu{kaynak: r.Body, denetim: denetim, sure: sure})
		if err != nil {
			// Süre kaldırılmaz, kısaltılır: sunucu yanıttan sonra gövdenin kalanını atmak için
			// okur ve süresiz kalsaydı yarım bırakılan yükleme bağlantıyı tutardı.
			_ = denetim.SetReadDeadline(time.Now().Add(govdeSuresi))
			dosyaHatasiYaz(w, err, true)
			return
		}
		_ = denetim.SetReadDeadline(time.Time{})
		jsonYaz(w, http.StatusCreated, bilgi)
	}
}

// sorgudakiAd, adın tam bir kez verilmesini ister: iki ad verilirse hangisinin denetlenip
// hangisinin yazılacağı belirsiz kalmasın.
func sorgudakiAd(hamSorgu string) (string, bool) {
	sorgu, err := url.ParseQuery(hamSorgu)
	if err != nil || len(sorgu["ad"]) != 1 {
		return "", false
	}
	return sorgu["ad"][0], true
}

func dosyaIndirSun(is Islemler, sure time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cihazID, _ := yetki.CihazID(r.Context())
		icerik, bilgi, err := is.DosyaAc(cihazID, r.PathValue("ad"))
		if err != nil {
			dosyaHatasiYaz(w, err, false)
			return
		}
		defer icerik.Close()

		h := w.Header()
		// Yüklenen dosya ne olursa olsun tarayıcıya "indir, açma" denir: HTML ya da SVG bizim
		// kaynağımızda açılsaydı bizim arayüzümüz gibi davranıp terminale ulaşabilirdi.
		h.Set("Content-Type", "application/octet-stream")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Disposition", ekBasligi(bilgi.Ad))
		h.Set("Content-Security-Policy", indirmeCSP)
		h.Set("Content-Length", strconv.FormatInt(bilgi.Boyut, 10))
		// Bilet tek kullanımlıktır; tarayıcı kalan parçayı ikinci istekle isteyemez.
		h.Set("Accept-Ranges", "none")
		w.WriteHeader(http.StatusOK)

		denetim := http.NewResponseController(w)
		// Dosya bu arada büyüdüyse bildirilen boyuttan fazlası yollanmaz.
		_, _ = io.Copy(&yenilenenYazici{hedef: w, denetim: denetim, sure: sure}, io.LimitReader(icerik, bilgi.Boyut))
		_ = denetim.SetWriteDeadline(time.Time{})
	}
}

// ekBasligi, Content-Disposition değerini kurar. Ad iki biçimde verilir: eski tarayıcılar için
// yalnızca zararsız ASCII'den oluşan filename, yenileri için RFC 5987 filename*. İkisinde de
// tırnak, ters eğik çizgi, noktalı virgül ve satır sonu bulunamaz; ad başlığı bölemez.
func ekBasligi(ad string) string {
	var duz, kodlu strings.Builder
	for _, r := range ad {
		if r < 0x80 && guvenliAdBayti(byte(r)) {
			duz.WriteRune(r)
		} else {
			duz.WriteByte('_')
		}
	}
	const onaltilik = "0123456789ABCDEF"
	for i := 0; i < len(ad); i++ {
		b := ad[i]
		if guvenliAdBayti(b) && b != ' ' {
			kodlu.WriteByte(b)
			continue
		}
		kodlu.WriteByte('%')
		kodlu.WriteByte(onaltilik[b>>4])
		kodlu.WriteByte(onaltilik[b&0x0F])
	}
	return `attachment; filename="` + duz.String() + `"; filename*=UTF-8''` + kodlu.String()
}

func guvenliAdBayti(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') ||
		b == '.' || b == '_' || b == '-' || b == ' '
}

// dosyaHatasiYaz'daki kodlar telefon arayüzüyle ortaktır; değişirse arayüz de değişmelidir.
// yazma, beklenmeyen hatanın yükleme sırasında mı okuma sırasında mı olduğunu söyler.
func dosyaHatasiYaz(w http.ResponseWriter, err error, yazma bool) {
	switch {
	case errors.Is(err, dosya.ErrAdGecersiz):
		hataYaz(w, http.StatusBadRequest, "ad-gecersiz", "Bu dosya adı kullanılamaz. Adı kısalt, başındaki noktayı ve özel işaretleri çıkar, sonra yeniden dene.")
	case errors.Is(err, dosya.ErrYok), errors.Is(err, dosya.ErrDuzDosyaDegil):
		// Sembolik bağ ve klasör de "yok"tur: ne olduğunu söylemek klasörün dışını yoklatırdı.
		hataYaz(w, http.StatusNotFound, "dosya-yok", "Bu dosya artık yok. Listeyi yenile.")
	case errors.Is(err, dosya.ErrCokBuyuk):
		hataYaz(w, http.StatusRequestEntityTooLarge, "cok-buyuk", "Dosya çok büyük. En çok 2 GB’lık dosya gönderilebilir.")
	case errors.Is(err, dosya.ErrKokGecersiz):
		hataYaz(w, http.StatusServiceUnavailable, "klasor-acilamadi", "Mac’indeki İndirilenler/Yaver klasörü açılamadı. Mac’inde Yaver’e İndirilenler klasörü için izin verdiğini denetle.")
	case errors.Is(err, dosya.ErrKaynak):
		hataYaz(w, http.StatusBadRequest, "yukleme-kesildi", "Gönderme yarıda kesildi. Yeniden dene.")
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		hataYaz(w, http.StatusInsufficientStorage, "disk-dolu", "Mac’inde yer kalmadı. Yer açıp yeniden dene.")
	case yazma:
		hataYaz(w, http.StatusInternalServerError, "dosya-yazilamadi", "Dosya Mac’ine yazılamadı. Yeniden dene.")
	default:
		hataYaz(w, http.StatusInternalServerError, "dosya-okunamadi", "Dosyalar okunamadı. Yeniden dene.")
	}
}

// yenilenenOkuyucu, her okumadan önce okuma süresini yeniden kurar.
type yenilenenOkuyucu struct {
	kaynak  io.Reader
	denetim *http.ResponseController
	sure    time.Duration
}

func (o *yenilenenOkuyucu) Read(p []byte) (int, error) {
	// Desteklemeyen yazıcıda (test kaydedicisi) süre konmaz, boyut sınırı yine geçerlidir.
	_ = o.denetim.SetReadDeadline(time.Now().Add(o.sure))
	return o.kaynak.Read(p)
}

// yenilenenYazici, her yazmadan önce yazma süresini yeniden kurar; okumayı bırakan telefon
// açık dosyayı ve bağlantıyı sonsuza dek tutmasın.
type yenilenenYazici struct {
	hedef   io.Writer
	denetim *http.ResponseController
	sure    time.Duration
}

func (y *yenilenenYazici) Write(p []byte) (int, error) {
	_ = y.denetim.SetWriteDeadline(time.Now().Add(y.sure))
	return y.hedef.Write(p)
}
