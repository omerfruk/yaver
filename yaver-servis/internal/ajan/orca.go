package ajan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

var (
	// ErrOrcaYok, Orca kurulu değilse ya da kapalıysa döner. Komut kapalı Orca'yı açmaz.
	ErrOrcaYok = errors.New("Orca kurulu değil ya da kapalı")
	// ErrAjanYok, ajan artık listede değilse döner.
	ErrAjanYok = errors.New("ajan artık yok")
	// ErrBuradaAcilmaz, öbür Mac'teki ajan bu Mac'in Orca'sında açılamıyorsa döner: Orca'lar
	// eşli değildir, ajan bir sohbettir ya da terminali uyuyordur.
	ErrBuradaAcilmaz = errors.New("ajan bu Mac'in Orca'sında açılmaz")

	errCiktiBuyuk = errors.New("Orca'nın yanıtı beklenenden büyük")
)

const (
	varsayilanKomutSuresi = 5 * time.Second
	komutBeklemeSuresi    = 300 * time.Millisecond
	azamiCiktiBayti       = 4 << 20
	// BitenOmru, biten ajanın listede kaldığı süredir. Orca onları haftalarca tutar.
	BitenOmru = 24 * time.Hour
	orcaOnEki = "orca-"
	acYolu    = "/usr/bin/open"
	paketIci  = "/Contents/Resources/bin/orca"
	// Orca'nın sekmesiz çalışma alanının adı; kullanıcı için bir proje değildir.
	yuzenAlan = "Floating workspace"
	// Orca uzun mesajı bu uzunlukta keser ve kestiğini söylemez.
	orcaMesajSiniri = 200
	// Orca pencerenin gösterdiği yeri geçişten az sonra bildirebilir.
	pencereDenemesi = 5
	pencereArasi    = 200 * time.Millisecond
)

var (
	tutamacDeseni = regexp.MustCompile(`^term_[A-Za-z0-9_-]{1,100}$`)
	ortamDeseni   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
)

// Orca, Orca'nın kendi komut satırı aracıyla konuşur. Araç yalnızca uygulamanın paketinden
// alınır; PATH'teki aynı adlı başka bir program çalıştırılmaz.
type Orca struct {
	adaylar     []string
	acYolu      string
	komutSuresi time.Duration
	simdi       func() time.Time
}

type Secenek func(*Orca)

// Adaylar, uygulama paketinin aranacağı yerleri değiştirir.
func Adaylar(paketler ...string) Secenek { return func(o *Orca) { o.adaylar = paketler } }

// AcYolu, uygulamayı öne getiren komutu değiştirir.
func AcYolu(yol string) Secenek { return func(o *Orca) { o.acYolu = yol } }

func KomutSuresi(sure time.Duration) Secenek { return func(o *Orca) { o.komutSuresi = sure } }

// Saat, biten ajanların yaşını ölçen saati değiştirir.
func Saat(simdi func() time.Time) Secenek { return func(o *Orca) { o.simdi = simdi } }

func YeniOrca(secenekler ...Secenek) *Orca {
	o := &Orca{adaylar: []string{"/Applications/Orca.app"}, acYolu: acYolu, komutSuresi: varsayilanKomutSuresi, simdi: time.Now}
	if ev, err := os.UserHomeDir(); err == nil {
		o.adaylar = append(o.adaylar, filepath.Join(ev, "Applications", "Orca.app"))
	}
	for _, secenek := range secenekler {
		secenek(o)
	}
	return o
}

// Var, Orca'nın kurulu olduğunu söyler. Sonuç saklanmaz: sonradan kurulan Orca da görülür.
func (o *Orca) Var() bool { return o.paket() != "" }

func (o *Orca) paket() string {
	for _, paket := range o.adaylar {
		if bilgi, err := os.Stat(paket + paketIci); err == nil && bilgi.Mode().IsRegular() && bilgi.Mode()&0o111 != 0 {
			return paket
		}
	}
	return ""
}

// hamAjan'da yalnızca kullandığımız alanlar vardır; Orca'nın eklediği öbür alanlar yok sayılır.
type hamAjan struct {
	Tur          string `json:"kind"`
	Ajan         string `json:"agent"`
	Durum        string `json:"state"`
	CalismaAlani string `json:"workspace"`
	AlanKimligi  string `json:"worktreeId"`
	Depo         string `json:"repo"`
	Bolme        string `json:"paneKey"`
	Tutamac      string `json:"terminalHandle"`
	Baslik       string `json:"title"`
	SonMesaj     string `json:"lastAssistantMessage"`
	Guncelleme   int64  `json:"updatedAt"` // ms
}

type hamTerminal struct {
	Tutamac     string `json:"handle"`
	Sekme       string `json:"tabId"`
	Yaprak      string `json:"leafId"`
	AlanKimligi string `json:"worktreeId"`
	Bagli       bool   `json:"connected"`
}

// Listele, Orca'daki ajanları döndürür. Orca yoksa ya da kapalıysa ErrOrcaYok döner.
func (o *Orca) Listele(ctx context.Context) ([]Ajan, error) {
	hamlar, err := o.hamListele(ctx)
	if err != nil {
		return nil, err
	}
	simdi := o.simdi()
	ajanlar := make([]Ajan, 0, len(hamlar))
	for _, h := range hamlar {
		durum, tanindi := durumCevir(h.Durum)
		if !tanindi || h.Bolme == "" {
			continue
		}
		a := Ajan{
			ID: orcaOnEki + h.Bolme, Kaynak: KaynakOrca, Ajan: h.Ajan, Durum: durum,
			Baslik: h.Baslik, Proje: h.Depo, Dal: h.CalismaAlani, Mesaj: mesajDuzelt(h.SonMesaj),
		}
		if h.Depo == "" {
			// Depoya bağlı olmayan alanın adı bir dal değil, kullanıcının verdiği addır.
			a.Proje, a.Dal = h.CalismaAlani, ""
			if a.Proje == yuzenAlan {
				a.Proje = ""
			}
		}
		if h.Tur == "terminal" {
			a.Tutamac = h.Tutamac
		}
		if h.Guncelleme > 0 {
			a.Zaman = time.UnixMilli(h.Guncelleme).UTC()
		}
		if durum == DurumBitti && simdi.Sub(a.Zaman) > BitenOmru {
			continue
		}
		ajanlar = append(ajanlar, a)
	}
	Sirala(ajanlar)
	return Suz(ajanlar), nil
}

// Goster, Orca'yı ajanın durduğu yere geçirir ve öne getirir. Kimlik komuta verilmez: o anki
// listede aranır, komuta Orca'nın kendi verdiği değerler gider.
func (o *Orca) Goster(ctx context.Context, id string) error {
	bolme, bizim := strings.CutPrefix(id, orcaOnEki)
	if !bizim || bolme == "" {
		return ErrAjanYok
	}
	hamlar, err := o.hamListele(ctx)
	if err != nil {
		return err
	}
	for _, h := range hamlar {
		if h.Bolme == bolme {
			if err := o.gec(ctx, h); err != nil {
				return err
			}
			return o.oneGetir(ctx)
		}
	}
	return ErrAjanYok
}

func (o *Orca) gec(ctx context.Context, h hamAjan) error {
	if h.Tur == "terminal" {
		tutamac := h.Tutamac
		if tutamac == "" {
			t, err := o.terminalBul(ctx, h.Bolme)
			if err != nil {
				return err
			}
			tutamac = t.Tutamac
		}
		if tutamacDeseni.MatchString(tutamac) {
			return o.sor(ctx, nil, "terminal", "switch", "--terminal", tutamac)
		}
	}
	// Sohbetin ve uyuyan terminalin sekmesine geçen bir komut yok; çalışma alanı açılır.
	if h.Depo == "" || h.AlanKimligi == "" {
		return nil
	}
	return o.sor(ctx, nil, "worktree", "activate", "--worktree", "id:"+h.AlanKimligi)
}

// terminalBul: Orca'nın bazı sürümleri tutamacı ajan listesinde vermez. Bulunamazsa boştur.
func (o *Orca) terminalBul(ctx context.Context, bolme string, nerede ...string) (hamTerminal, error) {
	var yanit struct {
		Terminaller []hamTerminal `json:"terminals"`
	}
	if err := o.sor(ctx, &yanit, append([]string{"terminal", "list"}, nerede...)...); err != nil {
		return hamTerminal{}, err
	}
	for _, t := range yanit.Terminaller {
		if t.Bagli && t.Sekme+":"+t.Yaprak == bolme {
			return t, nil
		}
	}
	return hamTerminal{}, nil
}

// BuradaGoster, öbür Mac'teki ajanı bu Mac'in Orca'sında açar; ajan orada çalışmayı sürdürür.
// Orca'ların önceden eşlenmiş olması gerekir, Yaver eşlemez. oMac, eşli Orca'nın adresinin o
// Mac'e ait olduğunu söyler: eşlemenin adı kullanıcının yazdığıdır, güvenilmez.
func (o *Orca) BuradaGoster(ctx context.Context, id string, oMac func(anaMakine string) bool) error {
	bolme, bizim := strings.CutPrefix(id, orcaOnEki)
	if !bizim || bolme == "" {
		return ErrAjanYok
	}
	ortam, err := o.ortamBul(ctx, oMac)
	if err != nil {
		return err
	}
	t, err := o.terminalBul(ctx, bolme, "--environment", ortam)
	if err != nil {
		return err
	}
	if !tutamacDeseni.MatchString(t.Tutamac) || t.AlanKimligi == "" {
		return ErrBuradaAcilmaz
	}
	if err := o.sor(ctx, nil, "terminal", "switch", "--environment", ortam, "--terminal", t.Tutamac); err != nil {
		return err
	}
	// Orca ajanı burada açamazsa öbür Mac'in penceresini değiştirir ve ikisine de aynı yanıtı
	// verir; hangisi olduğunu bu Mac'in penceresi söyler.
	for deneme := range pencereDenemesi {
		if deneme > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(pencereArasi):
			}
		}
		if gorunuyor, err := o.pencerede(ctx, "runtime:"+ortam, t.AlanKimligi); err != nil {
			return err
		} else if gorunuyor {
			return o.oneGetir(ctx)
		}
	}
	return ErrBuradaAcilmaz
}

func (o *Orca) ortamBul(ctx context.Context, oMac func(string) bool) (string, error) {
	var yanit struct {
		Ortamlar []struct {
			ID    string `json:"id"`
			Uclar []struct {
				Adres string `json:"endpoint"`
			} `json:"endpoints"`
		} `json:"environments"`
	}
	if err := o.sor(ctx, &yanit, "environment", "list"); err != nil {
		return "", err
	}
	for _, ortam := range yanit.Ortamlar {
		for _, uc := range ortam.Uclar {
			adres, err := url.Parse(uc.Adres)
			if err == nil && adres.Hostname() != "" && ortamDeseni.MatchString(ortam.ID) && oMac(adres.Hostname()) {
				return ortam.ID, nil
			}
		}
	}
	return "", ErrBuradaAcilmaz
}

func (o *Orca) pencerede(ctx context.Context, bilgisayar, alan string) (bool, error) {
	var yanit struct {
		Pencereler []struct {
			Gorunum struct {
				Alan struct {
					Bilgisayar string `json:"hostId"`
					Anahtar    string `json:"workspaceKey"`
				} `json:"activeWorkspace"`
			} `json:"view"`
		} `json:"windows"`
	}
	if err := o.sor(ctx, &yanit, "window", "list"); err != nil {
		return false, err
	}
	for _, p := range yanit.Pencereler {
		if p.Gorunum.Alan.Bilgisayar == bilgisayar && p.Gorunum.Alan.Anahtar == alan {
			return true, nil
		}
	}
	return false, nil
}

// TelefonEsli, bu Mac'in Orca'sına bir telefonun eşli olduğunu söyler: o telefonda Orca'nın
// uygulaması vardır.
func (o *Orca) TelefonEsli(ctx context.Context) (bool, error) {
	var yanit struct {
		Cihazlar []struct {
			Kapsam string `json:"scope"`
		} `json:"devices"`
	}
	if err := o.sor(ctx, &yanit, "pair", "devices"); err != nil {
		return false, err
	}
	for _, c := range yanit.Cihazlar {
		if c.Kapsam == "mobile" {
			return true, nil
		}
	}
	return false, nil
}

func (o *Orca) oneGetir(ctx context.Context) error {
	paket := o.paket()
	if paket == "" {
		return ErrOrcaYok
	}
	_, err := o.calistir(ctx, o.acYolu, paket)
	return err
}

func (o *Orca) hamListele(ctx context.Context) ([]hamAjan, error) {
	var yanit struct {
		Ajanlar []hamAjan `json:"agents"`
	}
	if err := o.sor(ctx, &yanit, "agent", "list"); err != nil {
		return nil, err
	}
	return yanit.Ajanlar, nil
}

// sor, komutu çalıştırıp yanıtın "result" alanını hedefe çözer; hedef nil ise yalnızca
// başarıya bakar. Hata metni kayda geçer, bu yüzden Orca'nın yazdıklarını taşımaz.
func (o *Orca) sor(ctx context.Context, hedef any, komut ...string) error {
	paket := o.paket()
	if paket == "" {
		return ErrOrcaYok
	}
	cikti, calismaHatasi := o.calistir(ctx, paket+paketIci, append(komut, "--json")...)
	var yanit struct {
		Tamam bool            `json:"ok"`
		Sonuc json.RawMessage `json:"result"`
		Hata  struct {
			Kod string `json:"code"`
		} `json:"error"`
	}
	// Orca hatayı da JSON olarak yazar; çıkış kodundan daha çok şey söyler.
	cozmeHatasi := json.Unmarshal(cikti, &yanit)
	ad := strings.Join(komut[:2], " ")
	switch {
	case cozmeHatasi == nil && yanit.Hata.Kod == "runtime_unavailable":
		return ErrOrcaYok
	case calismaHatasi != nil:
		return fmt.Errorf("orca %s: %w", ad, calismaHatasi)
	case cozmeHatasi != nil || !yanit.Tamam:
		return fmt.Errorf("orca %s: beklenmeyen yanıt", ad)
	case hedef == nil:
		return nil
	}
	if err := json.Unmarshal(yanit.Sonuc, hedef); err != nil {
		return fmt.Errorf("orca %s: yanıtın biçimi değişmiş", ad)
	}
	return nil
}

func (o *Orca) calistir(ctx context.Context, yol string, argumanlar ...string) ([]byte, error) {
	komutCtx, iptal := context.WithTimeout(ctx, o.komutSuresi)
	defer iptal()
	komut := exec.CommandContext(komutCtx, yol, argumanlar...)
	komut.Env = kucukOrtam()
	komut.Dir = "/"
	// Araç bir kabuk betiğidir; süre dolunca torunlarıyla birlikte kapanır.
	komut.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	komut.WaitDelay = komutBeklemeSuresi
	komut.Cancel = func() error {
		if err := syscall.Kill(-komut.Process.Pid, syscall.SIGKILL); errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		} else {
			return err
		}
	}
	cikti := &sinirliTampon{}
	komut.Stdout = cikti
	err := komut.Run()
	switch {
	case komutCtx.Err() != nil:
		return nil, komutCtx.Err()
	case cikti.tasti:
		return nil, errCiktiBuyuk
	}
	return cikti.veri.Bytes(), err
}

// kucukOrtam: Orca'nın içinden başlatılmış bir Yaver'in ORCA_ değişkenleri aracı başka bir
// oturuma ya da başka bir Mac'e yönlendirirdi.
func kucukOrtam() []string {
	ortam := []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LANG=en_US.UTF-8"}
	for _, ad := range []string{"HOME", "USER", "LOGNAME", "TMPDIR"} {
		if deger := os.Getenv(ad); deger != "" {
			ortam = append(ortam, ad+"="+deger)
		}
	}
	return ortam
}

// sinirliTampon, bytes.Buffer'ı gömmez: gömseydi io.Copy onun ReadFrom'unu kullanır, sınır
// hiç denetlenmezdi.
type sinirliTampon struct {
	veri  bytes.Buffer
	tasti bool
}

// Write taşınca hata dönmez: boru kapansa araç yarım yazıp belirsiz bir hatayla çıkardı.
func (t *sinirliTampon) Write(p []byte) (int, error) {
	if t.tasti = t.tasti || t.veri.Len()+len(p) > azamiCiktiBayti; t.tasti {
		return len(p), nil
	}
	return t.veri.Write(p)
}

func durumCevir(durum string) (Durum, bool) {
	switch durum {
	case "working":
		return DurumCalisiyor, true
	case "blocked", "waiting":
		return DurumBekliyor, true
	case "done":
		return DurumBitti, true
	default:
		return "", false
	}
}

// mesajDuzelt, düz yazıda gürültü olan işaretleri atar ve Orca'nın kestiği mesaja üç nokta koyar.
func mesajDuzelt(mesaj string) string {
	mesaj = strings.TrimSpace(mesaj)
	uzunluk := utf8.RuneCountInString(mesaj)
	kesik := uzunluk >= orcaMesajSiniri-1 && uzunluk <= orcaMesajSiniri && !strings.HasSuffix(mesaj, ".") && !strings.HasSuffix(mesaj, "?")
	mesaj = strings.NewReplacer("**", "", "`", "").Replace(mesaj)
	if kesik {
		mesaj += "…"
	}
	return mesaj
}
