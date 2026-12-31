package ileti

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/gizli"
	"github.com/omerfruk/yaver/yaver-servis/internal/pencere"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

// AzamiSatirBayti, stdin üzerinden kabul edilen tek bir JSON satırının üst sınırıdır.
const AzamiSatirBayti = 1 << 20

const okumaTamponBayti = 32 * 1024

// Giden, servisten uygulamaya gönderilebilen ileti tiplerini kısıtlar.
// Her tip kendi ayırt edici "tip" değerini telVerisi içinde ekler; çağıran elle yazamaz.
type Giden interface {
	telVerisi() any
}

// ErisimAsamasi, uzaktan erişimin gerçekte nerede olduğunu söyler. Kullanıcının isteği
// (anahtarın konumu) ondan ayrı olarak Durum.Erisim'dedir.
type ErisimAsamasi string

const (
	AsamaKapali       ErisimAsamasi = "kapali"
	AsamaHazirlaniyor ErisimAsamasi = "hazirlaniyor"
	AsamaAcik         ErisimAsamasi = "acik"
	AsamaOnayGerekli  ErisimAsamasi = "onayGerekli"
	AsamaHata         ErisimAsamasi = "hata"
)

type Durum struct {
	Erisim          bool
	ErisimDurumu    ErisimAsamasi
	Adres           string
	BagliSayisi     int
	ServeOnayAdresi string
	Surum           string // servisin sürümü
}

type durumTeli struct {
	Tip             string        `json:"tip"`
	Erisim          bool          `json:"erisim"`
	ErisimDurumu    ErisimAsamasi `json:"erisimDurumu,omitempty"`
	Adres           string        `json:"adres"`
	BagliSayisi     int           `json:"bagliSayisi"`
	ServeOnayAdresi string        `json:"serveOnayAdresi,omitempty"`
	Surum           string        `json:"surum,omitempty"`
}

func (d Durum) telVerisi() any {
	return durumTeli{
		Tip:             "durum",
		Erisim:          d.Erisim,
		ErisimDurumu:    d.ErisimDurumu,
		Adres:           d.Adres,
		BagliSayisi:     d.BagliSayisi,
		ServeOnayAdresi: d.ServeOnayAdresi,
		Surum:           d.Surum,
	}
}

type Cihazlar struct {
	Cihazlar []any
}

type cihazlarTeli struct {
	Tip      string `json:"tip"`
	Cihazlar []any  `json:"cihazlar"`
}

func (c Cihazlar) telVerisi() any {
	return cihazlarTeli{
		Tip:      "cihazlar",
		Cihazlar: nilYerineBos(c.Cihazlar),
	}
}

// BagliCihazlar, o an bağlı olanların tamamıdır; kimse yoksa boş gider.
type BagliCihazlar struct {
	Cihazlar []any
}

func (b BagliCihazlar) telVerisi() any {
	return cihazlarTeli{
		Tip:      "bagliCihazlar",
		Cihazlar: nilYerineBos(b.Cihazlar),
	}
}

type Kurulum struct {
	Maddeler []denetim.Madde
}

type kurulumTeli struct {
	Tip      string          `json:"tip"`
	Maddeler []denetim.Madde `json:"maddeler"`
}

func (k Kurulum) telVerisi() any {
	return kurulumTeli{
		Tip:      "kurulum",
		Maddeler: nilYerineBos(k.Maddeler),
	}
}

// Oturum, uygulamanın oturum listesindeki bir satırdır.
type Oturum struct {
	terminal.OturumBilgisi
	// Telefonda, oturumu o an gösteren telefon bağlantısı sayısıdır; Bagli'nin içindedir.
	Telefonda int `json:"telefonda"`
}

type Oturumlar struct {
	// TmuxYolu, tmux yoksa boştur.
	TmuxYolu  string
	Oturumlar []Oturum
}

type oturumlarTeli struct {
	Tip       string   `json:"tip"`
	Tmux      bool     `json:"tmux"`
	TmuxYolu  string   `json:"tmuxYolu,omitempty"`
	Oturumlar []Oturum `json:"oturumlar"`
}

func (o Oturumlar) telVerisi() any {
	return oturumlarTeli{
		Tip:       "oturumlar",
		Tmux:      o.TmuxYolu != "",
		TmuxYolu:  o.TmuxYolu,
		Oturumlar: nilYerineBos(o.Oturumlar),
	}
}

// OturumAcildi, uygulamanın açtırdığı oturumun hazır olduğunu söyler.
type OturumAcildi struct {
	Ad string
}

type oturumAcildiTeli struct {
	Tip string `json:"tip"`
	Ad  string `json:"ad"`
}

func (o OturumAcildi) telVerisi() any {
	return oturumAcildiTeli{Tip: "oturumAcildi", Ad: o.Ad}
}

// MacAjanlari, bir Mac'in ajan listesidir. Listesi alınamayan Mac hiç gönderilmez.
type MacAjanlari struct {
	// Cihaz, tailnet cihazının kimliğidir; bu Mac'te boş olabilir (Tailscale kapalı).
	Cihaz   string      `json:"cihaz"`
	BuMac   bool        `json:"buMac"`
	Ajanlar []ajan.Ajan `json:"ajanlar"`
	// Oturumlar yalnızca öbür Mac'lerde doludur; bu Mac'inkiler Oturumlar iletisiyle gider.
	Oturumlar  []terminal.OturumBilgisi `json:"oturumlar,omitempty"`
	Pencereler []pencere.Pencere        `json:"pencereler,omitempty"`
}

type Ajanlar struct {
	Macler []MacAjanlari
}

type ajanlarTeli struct {
	Tip    string        `json:"tip"`
	Macler []MacAjanlari `json:"macler"`
}

func (a Ajanlar) telVerisi() any {
	return ajanlarTeli{Tip: "ajanlar", Macler: nilYerineBos(a.Macler)}
}

// AjanGosterildi, Orca'nın ajana geçtiğini söyler. Burada doğruysa bu Mac'in Orca'sıdır; değilse
// ajanın Mac'indekidir ve uygulama ardından o Mac'in ekranını açar.
type AjanGosterildi struct {
	Cihaz  string
	ID     string
	Burada bool
}

type ajanGosterildiTeli struct {
	Tip    string `json:"tip"`
	Cihaz  string `json:"cihaz"`
	ID     string `json:"id"`
	Burada bool   `json:"burada"`
}

func (a AjanGosterildi) telVerisi() any {
	return ajanGosterildiTeli{Tip: "ajanGosterildi", Cihaz: a.Cihaz, ID: a.ID, Burada: a.Burada}
}

// EkranGirisiIste, uygulamadan Anahtar Zinciri'ndeki uzak ekran giriş bilgisini ister.
// Yanıt aynı Istek değeriyle gelen ekranGirisiYaniti'dır.
type EkranGirisiIste struct {
	Istek string
}

type ekranGirisiIsteTeli struct {
	Tip   string `json:"tip"`
	Istek string `json:"istek"`
}

func (e EkranGirisiIste) telVerisi() any {
	return ekranGirisiIsteTeli{Tip: "ekranGirisiIste", Istek: e.Istek}
}

// EkranGirisiSakla, Mac'in kabul ettiği giriş bilgisini Anahtar Zinciri'ne yazdırır.
// Yazıldıktan sonra Parola silinir.
type EkranGirisiSakla struct {
	Kullanici string
	Parola    []byte
}

func (e EkranGirisiSakla) telVerisi() any { return nil }

// satir, iletiyi JSON kodlayıcısına vermeden kurar: kodlayıcı yazdığını kendi havuzundaki
// arabelleklerde tutar ve parola oradan silinemezdi.
func (e EkranGirisiSakla) satir() []byte {
	kullanici, _ := json.Marshal(e.Kullanici)
	s := append([]byte(`{"tip":"ekranGirisiSakla","kullanici":`), kullanici...)
	s = append(s, `,"parola":`...)
	s = gizli.Ekle(s, e.Parola)
	return append(s, "}\n"...)
}

func (e EkranGirisiSakla) sil() { gizli.Sil(e.Parola) }

// GirisSilmeNedeni, kayıtlı giriş bilgisinin neden silindiğidir.
type GirisSilmeNedeni string

const (
	// GirisGecersiz: Mac kayıtlı bilgiyi kabul etmedi.
	GirisGecersiz GirisSilmeNedeni = "gecersiz"
	// GirisUnutuldu: kullanıcı telefondan unutturdu.
	GirisUnutuldu GirisSilmeNedeni = "unutuldu"
)

// EkranGirisiSil, uygulamaya Anahtar Zinciri'ndeki kaydı sildirir.
type EkranGirisiSil struct {
	Neden GirisSilmeNedeni
}

type ekranGirisiSilTeli struct {
	Tip   string           `json:"tip"`
	Neden GirisSilmeNedeni `json:"neden"`
}

func (e EkranGirisiSil) telVerisi() any {
	return ekranGirisiSilTeli{Tip: "ekranGirisiSil", Neden: e.Neden}
}

// gizliGiden, satırını kendisi kuran ve yazıldıktan sonra silinen iletidir.
type gizliGiden interface {
	satir() []byte
	sil()
}

// Istek, uygulamadan gelen iletinin "tip" değeridir.
type Istek string

const (
	IstekErisim            Istek = "erisim"
	IstekCihazlariIste     Istek = "cihazlariIste"
	IstekBaglantilariKes   Istek = "baglantilariKes"
	IstekKurulumDenetle    Istek = "kurulumDenetle"
	IstekOturumlariIste    Istek = "oturumlariIste"
	IstekOturumAc          Istek = "oturumAc"
	IstekOturumBitir       Istek = "oturumBitir"
	IstekOturumAdlandir    Istek = "oturumAdlandir"
	IstekAjanlariIste      Istek = "ajanlariIste"
	IstekAjanGoster        Istek = "ajanGoster"
	IstekEkranGirisi       Istek = "ekranGirisi"
	IstekEkranGirisiYaniti Istek = "ekranGirisiYaniti"
	IstekCihazGorseli      Istek = "cihazGorseli"
)

type Hata struct {
	Mesaj string
	// Istek, hatanın yanıtladığı iletidir; kendiliğinden doğan hatada boştur.
	Istek Istek
}

type hataTeli struct {
	Tip   string `json:"tip"`
	Mesaj string `json:"mesaj"`
	Istek Istek  `json:"istek,omitempty"`
}

func (h Hata) telVerisi() any {
	return hataTeli{
		Tip:   "hata",
		Mesaj: h.Mesaj,
		Istek: h.Istek,
	}
}

// nilYerineBos, JSON çıktısında nil dilimlerin "null" yerine "[]" olarak yazılmasını sağlar.
func nilYerineBos[T any](dilim []T) []T {
	if dilim == nil {
		return []T{}
	}
	return dilim
}

// Yazici, giden iletileri eşzamanlı çağrılarda satırları karıştırmadan tek Write ile yazar.
type Yazici struct {
	kilit sync.Mutex
	hedef io.Writer
}

func YeniYazici(hedef io.Writer) *Yazici {
	return &Yazici{hedef: hedef}
}

func (y *Yazici) Yaz(i Giden) error {
	if g, tamam := i.(gizliGiden); tamam {
		satir := g.satir()
		defer gizli.Sil(satir)
		defer g.sil()
		y.kilit.Lock()
		defer y.kilit.Unlock()
		_, err := y.hedef.Write(satir)
		return err
	}

	var tampon bytes.Buffer
	kodlayici := json.NewEncoder(&tampon)
	// Adreslerdeki '&' gibi karakterlerin okunaklı kalması için HTML kaçışı kapalı tutulur.
	kodlayici.SetEscapeHTML(false)
	if err := kodlayici.Encode(i.telVerisi()); err != nil {
		return err
	}

	y.kilit.Lock()
	defer y.kilit.Unlock()
	_, err := y.hedef.Write(tampon.Bytes())
	return err
}

// Isleyiciler, uygulamadan gelen her ileti tipi için çağrılacak işlevleri tutar.
// Nil bırakılan alanlar "Bu özellik henüz yok." hatasıyla yanıtlanır.
// İşleyiciler okuma döngüsünün içinde sırayla çalışır; uzun süren iş kendi
// goroutine'ini açmalıdır, yoksa bu sürede stdin'in kapandığı fark edilmez ve
// uygulama ölünce servis arkada kalır.
type Isleyiciler struct {
	Erisim         func(acik bool) error
	CihazlariIste  func() error
	KurulumDenetle func() error
	// BaglantilariKes'te id boşsa bütün cihazlar istenmiştir.
	BaglantilariKes func(id string) error
	OturumlariIste  func() error
	// OturumAc'ta ad boşsa adı servis verir.
	OturumAc     func(ad string) error
	OturumBitir  func(ad string) error
	AjanlariIste func() error
	// OturumAdlandir'da ad oturumun bugünkü adıdır.
	OturumAdlandir func(ad, yeni string) error
	// AjanGoster'de cihaz boşsa ajan bu Mac'tedir.
	AjanGoster func(cihaz, id string) error
	// EkranGirisi, Anahtar Zinciri'nde uzak ekran giriş bilgisi olup olmadığını bildirir.
	EkranGirisi func(kayitli bool) error
	// EkranGirisiYaniti'nda parola nil ise kayıt yoktur ya da okunamamıştır. Dilim
	// işleyicinindir; işi bitince siler.
	EkranGirisiYaniti func(istek, kullanici string, parola []byte) error
	// CihazGorseli, bu Mac'in telefondaki kartında duracak PNG'dir. İçeriğini işleyici denetler.
	CihazGorseli func(png []byte) error
}

// Oku, okuyucudan satır satır JSON iletilerini okur ve sırayla işleyicilere iletir.
// EOF'ta nil, diğer okuma hatalarında ilgili hatayı döndürür.
func Oku(okuyucu io.Reader, yazici *Yazici, isleyiciler Isleyiciler) error {
	br := bufio.NewReaderSize(okuyucu, okumaTamponBayti)
	for {
		satir, asilmis, bitti, err := satirOku(br)
		if err != nil {
			return err
		}
		if asilmis {
			_ = yazici.Yaz(Hata{Mesaj: "İleti satır sınırını aşıyor."})
		} else if len(satir) > 0 {
			satirIsle(satir, yazici, isleyiciler)
		}
		// Satır giriş bilgisi taşımış olabilir; hangisinin taşıdığına bakılmadan silinir.
		gizli.Sil(satir)
		if bitti {
			return nil
		}
	}
}

// satirOku, bufio.Scanner'ın aksine sınırı aşan satırda akışı durdurmaz;
// sınırı aşan satırı belleğe almadan satır sonuna kadar atar.
func satirOku(br *bufio.Reader) ([]byte, bool, bool, error) {
	var tampon []byte
	asilmis := false
	for {
		parca, err := br.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return nil, false, false, err
		}

		satirSonu := err == nil
		if !asilmis {
			icerik := parca
			if satirSonu && len(icerik) > 0 && icerik[len(icerik)-1] == '\n' {
				icerik = icerik[:len(icerik)-1]
			}
			if len(tampon)+len(icerik) > AzamiSatirBayti {
				asilmis = true
				tampon = nil
			} else if len(icerik) > 0 {
				tampon = append(tampon, icerik...)
			}
		}
		// parca okuyucunun kendi arabelleğidir ve sıradaki okumaya dek orada kalırdı; kopyası
		// alındığı için silinir. Kapasite kısılır ki daha okunmamış baytlara dokunulmasın.
		gizli.Sil(parca[:len(parca):len(parca)])

		if satirSonu {
			return tampon, asilmis, false, nil
		}
		if errors.Is(err, io.EOF) {
			return tampon, asilmis, true, nil
		}
	}
}

func satirIsle(satir []byte, yazici *Yazici, isleyiciler Isleyiciler) {
	satir = bytes.TrimSpace(satir)
	if len(satir) == 0 {
		return
	}

	var alanlar map[string]json.RawMessage
	if err := json.Unmarshal(satir, &alanlar); err != nil {
		var sozdizimiHatasi *json.SyntaxError
		if errors.As(err, &sozdizimiHatasi) {
			_ = yazici.Yaz(Hata{Mesaj: "Geçersiz JSON iletisi."})
			return
		}
		_ = yazici.Yaz(Hata{Mesaj: "İleti bir JSON nesnesi olmalıdır."})
		return
	}
	if alanlar == nil {
		_ = yazici.Yaz(Hata{Mesaj: "İleti bir JSON nesnesi olmalıdır."})
		return
	}

	hamTip, varMi := alanlar["tip"]
	if !varMi {
		_ = yazici.Yaz(Hata{Mesaj: "İletide 'tip' alanı eksik."})
		return
	}
	if bytes.Equal(bytes.TrimSpace(hamTip), []byte("null")) {
		_ = yazici.Yaz(Hata{Mesaj: "'tip' alanı metin olmalıdır."})
		return
	}
	var tip string
	if err := json.Unmarshal(hamTip, &tip); err != nil {
		_ = yazici.Yaz(Hata{Mesaj: "'tip' alanı metin olmalıdır."})
		return
	}
	if tip == "" {
		_ = yazici.Yaz(Hata{Mesaj: "İletide 'tip' alanı eksik."})
		return
	}

	g := gelen{alanlar: alanlar, istek: Istek(tip), yazici: yazici}
	switch g.istek {
	case IstekEkranGirisi:
		var kayitli *bool
		if ham, varMi := alanlar["kayitli"]; varMi && json.Unmarshal(ham, &kayitli) != nil {
			g.hata("'kayitli' alanı mantıksal değer olmalıdır.")
			return
		}
		if kayitli == nil {
			g.hata("'kayitli' alanı eksik.")
			return
		}
		g.calistir(bagla(isleyiciler.EkranGirisi, *kayitli))
	case IstekEkranGirisiYaniti:
		g.ekranGirisiYaniti(isleyiciler.EkranGirisiYaniti)
	case IstekCihazGorseli:
		// Bayt dilimi JSON'da base64'tür.
		var png []byte
		if json.Unmarshal(alanlar["png"], &png) != nil || len(png) == 0 {
			g.hata("'png' alanı eksik ya da bozuk.")
			return
		}
		g.calistir(bagla(isleyiciler.CihazGorseli, png))
	case IstekErisim:
		var acik *bool
		if ham, varMi := alanlar["acik"]; varMi && json.Unmarshal(ham, &acik) != nil {
			g.hata("'acik' alanı mantıksal değer olmalıdır.")
			return
		}
		if acik == nil {
			g.hata("'acik' alanı eksik.")
			return
		}
		g.calistir(bagla(isleyiciler.Erisim, *acik))
	case IstekCihazlariIste:
		g.calistir(isleyiciler.CihazlariIste)
	case IstekKurulumDenetle:
		g.calistir(isleyiciler.KurulumDenetle)
	case IstekOturumlariIste:
		g.calistir(isleyiciler.OturumlariIste)
	case IstekAjanlariIste:
		g.calistir(isleyiciler.AjanlariIste)
	case IstekAjanGoster:
		// Cihazı bozuk gelen istek bu Mac'e çevrilmez: kullanıcı başka bir Mac'in ajanını istemiştir.
		var cihaz string
		if ham, varMi := alanlar["cihaz"]; varMi && json.Unmarshal(ham, &cihaz) != nil {
			g.hata("'cihaz' alanı metin olmalıdır.")
			return
		}
		var goster func(string) error
		if isleyiciler.AjanGoster != nil {
			goster = func(id string) error { return isleyiciler.AjanGoster(cihaz, id) }
		}
		g.metinle("id", true, goster)
	case IstekBaglantilariKes:
		g.metinle("id", false, isleyiciler.BaglantilariKes)
	case IstekOturumAc:
		g.metinle("ad", false, isleyiciler.OturumAc)
	case IstekOturumBitir:
		g.metinle("ad", true, isleyiciler.OturumBitir)
	case IstekOturumAdlandir:
		var yeni *string
		if json.Unmarshal(alanlar["yeni"], &yeni) != nil || yeni == nil {
			g.hata("'yeni' alanı eksik ya da metin değil.")
			return
		}
		var adlandir func(string) error
		if isleyiciler.OturumAdlandir != nil {
			adlandir = func(ad string) error { return isleyiciler.OturumAdlandir(ad, *yeni) }
		}
		g.metinle("ad", true, adlandir)
	default:
		g.hata("Bilinmeyen ileti tipi.")
	}
}

// gelen, tipi okunmuş tek bir iletidir. Bundan sonraki her hata hangi iletiye ait olduğunu söyler.
type gelen struct {
	alanlar map[string]json.RawMessage
	istek   Istek
	yazici  *Yazici
}

func (g gelen) hata(mesaj string) {
	_ = g.yazici.Yaz(Hata{Mesaj: mesaj, Istek: g.istek})
}

// metinle, tek metin alanı taşıyan iletiyi işler. Boş metin hiçbir zaman "verilmedi"
// sayılmaz: kimliği yanlışlıkla boş yollanan bir kesme bütün telefonları keserdi.
func (g gelen) metinle(alan string, zorunlu bool, isleyici func(string) error) {
	var deger *string
	if ham, varMi := g.alanlar[alan]; varMi {
		if json.Unmarshal(ham, &deger) != nil {
			g.hata("'" + alan + "' alanı metin olmalıdır.")
			return
		}
	}
	switch {
	case deger == nil && !zorunlu:
		g.calistir(bagla(isleyici, ""))
	case deger == nil || strings.TrimSpace(*deger) == "":
		g.hata("'" + alan + "' alanı eksik.")
	default:
		g.calistir(bagla(isleyici, *deger))
	}
}

// ekranGirisiYaniti'nda hata metinleri alanın değerini taşımaz. Yarım gelen yanıt "kayıt yok"
// sayılır: bekleyen bağlantı süresinin dolmasını beklemeden giriş sayfasına düşer.
func (g gelen) ekranGirisiYaniti(isleyici func(istek, kullanici string, parola []byte) error) {
	var istek, kullanici string
	if json.Unmarshal(g.alanlar["istek"], &istek) != nil || istek == "" {
		g.hata("'istek' alanı eksik.")
		return
	}
	if isleyici == nil {
		g.hata("Bu özellik henüz yok.")
		return
	}
	var parola []byte
	if ham, varMi := g.alanlar["parola"]; varMi {
		parola, _ = gizli.Coz(ham)
		gizli.Sil(ham)
	}
	if json.Unmarshal(g.alanlar["kullanici"], &kullanici) != nil || kullanici == "" || parola == nil {
		gizli.Sil(parola)
		kullanici, parola = "", nil
	}
	if err := isleyici(istek, kullanici, parola); err != nil {
		g.hata(err.Error())
	}
}

func (g gelen) calistir(is func() error) {
	if is == nil {
		g.hata("Bu özellik henüz yok.")
		return
	}
	if err := is(); err != nil {
		g.hata(err.Error())
	}
}

func bagla[T any](isleyici func(T) error, deger T) func() error {
	if isleyici == nil {
		return nil
	}
	return func() error { return isleyici(deger) }
}
