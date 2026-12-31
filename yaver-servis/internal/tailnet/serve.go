package tailnet

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	azamiServeDenemesi  = 5
	azamiKapiKontrolu   = 3
	sonSatirKapasitesi  = 20
	sonStderrKapasitesi = 3
	satirKayitSiniri    = 500
	satirOnaySiniri     = 2048
	azamiHataOzetRune   = 300
	azamiPort           = 65535
	akisiOkumaTamponu   = 4096
)

// Onay bağlantıları Tailscale çıktısında her zaman satır içi girintili tek bir HTTPS
// adresi olarak yer alır; satır başındaki normal erişim adresleriyle karışmamalıdır.
var onaySatiriDeseni = regexp.MustCompile(`^[ \t]+(https://\S+)[ \t]*$`)

// serveOturumu, tek bir açma-kapama çevrimidir. calisan ve kapatIstendi Istemci.kilit
// altında okunup yazılır. cliYolu, dnsAdi ve hedef açılışta doldurulur; calisan
// yayımlanmadan önce açılıştan başkası bunları okumaz.
type serveOturumu struct {
	bildir      func(ServeOlayi)
	acilisIptal context.CancelFunc
	cliYolu     string
	dnsAdi      string
	hedef       string

	calisan      *calisanSurec // nil: açılıyor
	kapatIstendi bool

	bitti chan struct{}
	hata  error // bitti kapandıktan sonra okunur: açılışın geri alınamamasının nedeni
}

type calisanSurec struct {
	surec       Surec
	bitti       chan struct{}
	yeniSatirCh chan struct{}

	kilit             sync.Mutex
	sonSatirlar       []string
	sonStderrSatirlar []string
	onaylar           []string
	bekleHatasi       error
}

func yeniCalisanSurec(s Surec) *calisanSurec {
	c := &calisanSurec{
		surec:       s,
		bitti:       make(chan struct{}),
		yeniSatirCh: make(chan struct{}, 1),
	}

	var okuyucular sync.WaitGroup
	okuyucular.Add(2)
	go func() {
		defer okuyucular.Done()
		c.akisOku(s.Stdout(), false)
	}()
	go func() {
		defer okuyucular.Done()
		c.akisOku(s.Stderr(), true)
	}()

	go func() {
		okuyucular.Wait()
		// Bekle, her iki akış da EOF olduktan sonra tam bir kez çağrılır.
		err := s.Bekle()
		c.kilit.Lock()
		c.bekleHatasi = err
		c.kilit.Unlock()
		close(c.bitti)
	}()

	return c
}

// akisOku, bufio.Scanner sınırına takılmadan satır satır okur; çok uzun satırların
// fazlasını belleğe almadan atarak okuyucunun durmasını önler.
func (c *calisanSurec) akisOku(r io.Reader, stderrMi bool) {
	if r == nil {
		return
	}
	br := bufio.NewReaderSize(r, akisiOkumaTamponu)
	for {
		satir, bitti, err := sinirliSatirOku(br, satirOnaySiniri)
		if len(satir) > 0 {
			c.satirIsle(satir, stderrMi)
		}
		if bitti || err != nil {
			return
		}
	}
}

func sinirliSatirOku(br *bufio.Reader, sinir int) (string, bool, error) {
	var tampon []byte
	for {
		parca, err := br.ReadSlice('\n')
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) && !errors.Is(err, io.EOF) {
			return string(tampon), true, err
		}

		satirSonu := err == nil
		icerik := parca
		if satirSonu && len(icerik) > 0 && icerik[len(icerik)-1] == '\n' {
			icerik = icerik[:len(icerik)-1]
		}
		if len(tampon) < sinir && len(icerik) > 0 {
			kalan := sinir - len(tampon)
			if len(icerik) > kalan {
				icerik = icerik[:kalan]
			}
			tampon = append(tampon, icerik...)
		}

		if satirSonu {
			tampon = bytes.TrimSuffix(tampon, []byte{'\r'})
			return string(tampon), false, nil
		}
		if errors.Is(err, io.EOF) {
			tampon = bytes.TrimSuffix(tampon, []byte{'\r'})
			return string(tampon), true, nil
		}
	}
}

func (c *calisanSurec) satirIsle(satir string, stderrMi bool) {
	kayit := baytSinirlaUTF8(satir, satirKayitSiniri)
	onayAdresi, onayVar := onayAdresiAyikla(satir)

	c.kilit.Lock()
	c.sonSatirlar = sonaEkle(c.sonSatirlar, kayit, sonSatirKapasitesi)
	if temiz := strings.TrimSpace(kayit); stderrMi && temiz != "" {
		c.sonStderrSatirlar = sonaEkle(c.sonStderrSatirlar, temiz, sonStderrKapasitesi)
	}
	if onayVar {
		c.onaylar = append(c.onaylar, onayAdresi)
	}
	c.kilit.Unlock()

	select {
	case c.yeniSatirCh <- struct{}{}:
	default:
	}
}

func sonaEkle(satirlar []string, yeni string, azami int) []string {
	satirlar = append(satirlar, yeni)
	return slices.Delete(satirlar, 0, max(0, len(satirlar)-azami))
}

func (c *calisanSurec) bittiMi() bool {
	select {
	case <-c.bitti:
		return true
	default:
		return false
	}
}

func (c *calisanSurec) onaylariAl() []string {
	c.kilit.Lock()
	defer c.kilit.Unlock()
	return slices.Clone(c.onaylar)
}

// ciktidaVar, hata türünü ayırt etmek için iki akışın son satırlarında arar.
func (c *calisanSurec) ciktidaVar(parcalar ...string) bool {
	c.kilit.Lock()
	birlesik := strings.ToLower(strings.Join(c.sonSatirlar, "\n"))
	c.kilit.Unlock()
	return slices.ContainsFunc(parcalar, func(parca string) bool {
		return strings.Contains(birlesik, parca)
	})
}

// cikisHatasi, neden'i çıkış kodu ve stderr'in sonuyla sarar. stdout eklenmez: orada
// hata değil, kullanıcıya bir şey söylemeyen olağan açılış metni vardır.
func (c *calisanSurec) cikisHatasi(neden error) error {
	c.kilit.Lock()
	ozet := runeSinirla(strings.Join(c.sonStderrSatirlar, " | "), azamiHataOzetRune)
	kod := cikisKodu(c.bekleHatasi)
	c.kilit.Unlock()

	if ozet == "" {
		return fmt.Errorf("%w (kod %d)", neden, kod)
	}
	return fmt.Errorf("%w (kod %d): %s", neden, kod, ozet)
}

func baytSinirlaUTF8(s string, azamiBayt int) string {
	if len(s) <= azamiBayt {
		return s
	}
	kesim := 0
	for idx := range s {
		if idx > azamiBayt {
			break
		}
		kesim = idx
	}
	return s[:kesim]
}

func runeSinirla(s string, azamiRune int) string {
	if utf8.RuneCountInString(s) <= azamiRune {
		return s
	}
	sayac := 0
	for idx := range s {
		if sayac == azamiRune {
			return s[:idx]
		}
		sayac++
	}
	return s
}

func cikisKodu(err error) int {
	if err == nil {
		return 0
	}
	var kh *KomutHatasi
	if errors.As(err, &kh) {
		return kh.Kod
	}
	return -1
}

// onayAdresiAyikla, Tailscale serve onay bağlantısını sıkı güvenlik kurallarıyla doğrular.
func onayAdresiAyikla(satir string) (string, bool) {
	eslesme := onaySatiriDeseni.FindStringSubmatch(satir)
	if len(eslesme) != 2 {
		return "", false
	}
	ham := eslesme[1]
	u, err := url.Parse(ham)
	if err != nil {
		return "", false
	}
	if u.Scheme != "https" || u.User != nil || u.Port() != "" || strings.Contains(u.Host, ":") {
		return "", false
	}
	alan := strings.ToLower(u.Hostname())
	if alan != "tailscale.com" && !strings.HasSuffix(alan, ".tailscale.com") {
		return "", false
	}
	return ham, true
}

type hamServeDurumu struct {
	TCP        map[string]*hamServeTCP    `json:"TCP"`
	Web        map[string]*hamServeWeb    `json:"Web"`
	Foreground map[string]*hamServeOnPlan `json:"Foreground"`
}

type hamServeOnPlan struct {
	TCP map[string]*hamServeTCP `json:"TCP"`
	Web map[string]*hamServeWeb `json:"Web"`
}

type hamServeTCP struct {
	HTTPS bool `json:"HTTPS"`
}

type hamServeWeb struct {
	Handlers map[string]*hamServeIsleyici `json:"Handlers"`
}

type hamServeIsleyici struct {
	Proxy string `json:"Proxy"`
}

func serveDurumuAyristir(veri []byte) (hamServeDurumu, error) {
	temiz := bytes.TrimSpace(veri)
	if len(temiz) == 0 || bytes.Equal(temiz, []byte("null")) || bytes.Equal(temiz, []byte("{}")) {
		return hamServeDurumu{}, nil
	}
	var durum hamServeDurumu
	if err := json.Unmarshal(temiz, &durum); err != nil {
		return hamServeDurumu{}, err
	}
	return durum, nil
}

func kapiDoluMu(s hamServeDurumu, kapi int) bool {
	anahtar := strconv.Itoa(kapi)
	if _, varMi := s.TCP[anahtar]; varMi {
		return true
	}
	for _, op := range s.Foreground {
		if op == nil {
			continue
		}
		if _, varMi := op.TCP[anahtar]; varMi {
			return true
		}
	}
	return false
}

func onPlandaBizimkiAcikMi(s hamServeDurumu, kapi int, dnsAdi, hedef string) bool {
	kapiAnahtari := strconv.Itoa(kapi)
	webAnahtari := fmt.Sprintf("%s:%d", dnsAdi, kapi)
	for _, op := range s.Foreground {
		if op == nil {
			continue
		}
		tcp, tcpVar := op.TCP[kapiAnahtari]
		if !tcpVar || tcp == nil || !tcp.HTTPS {
			continue
		}
		for anahtar, web := range op.Web {
			if web == nil || !strings.EqualFold(anahtar, webAnahtari) {
				continue
			}
			isleyici, varMi := web.Handlers["/"]
			if varMi && isleyici != nil && isleyici.Proxy == hedef {
				return true
			}
		}
	}
	return false
}

func (i *Istemci) serveDurumuOku(ctx context.Context, cliYolu string) (hamServeDurumu, error) {
	komutCtx, iptal := context.WithTimeout(ctx, i.sureler.serveStatusKomutu)
	defer iptal()

	stdout, err := i.calistirici.Calistir(komutCtx, cliYolu, "serve", "status", "--json")
	if err != nil {
		return hamServeDurumu{}, err
	}
	return serveDurumuAyristir(stdout)
}

func (i *Istemci) kapiKapanmasiniBekle(cliYolu string, acikMi func(hamServeDurumu) bool) error {
	// Bütün doğrulama döngüsü tek bir bağlamla sınırlanır; böylece asılı kalan bir
	// serve status çağrısı kapanış süresini aşamaz.
	ctx, iptal := context.WithTimeout(context.Background(), i.sureler.kapanisDogrulamaToplam)
	defer iptal()

	var sonHata error
	for {
		sDurum, err := i.serveDurumuOku(ctx, cliYolu)
		if err == nil {
			if !acikMi(sDurum) {
				return nil
			}
			sonHata = errors.New("Tailscale serve süreci kapandı ama kapı hâlâ açık görünüyor")
		} else {
			sonHata = fmt.Errorf("Tailscale serve kapısının kapandığı doğrulanamadı: %w", err)
		}

		if !bekleCtx(ctx, i.sureler.kapanisDogrulamaAraligi) {
			return sonHata
		}
	}
}

// acilis, ServeAc'nin süreci açıldığı görülene kadar taşıdığı durumdur; tek goroutine kullanır.
type acilis struct {
	i                 *Istemci
	disCtx            context.Context // çağıranın ctx'i
	ctx               context.Context // ServeKapat da iptal eder
	oturum            *serveOturumu
	calisan           *calisanSurec
	bildirilenOnaylar map[string]bool
}

// ServeAc, yerel porta yönlendiren bir tailscale serve alt sürecini ön planda başlatır
// ve erişim hazır olana kadar bekler. Kullanıcının tailnet'te onay vermesi gerekiyorsa
// bu dakikalar sürebilir.
//
// ctx yalnızca açılışı kapsar; serve açıldıktan sonra ctx'in bitmesi oturumu kapatmaz.
// Başarısız açılış yalnızca dönen hatayla bildirilir; ServeKapandi, ServeAcik'ten sonra
// tam bir kez gelir. Olaylar ayrı bir goroutine'den sırayla iletilir: ServeAc dönmeden
// önce ya da az sonra ulaşabilir.
func (i *Istemci) ServeAc(ctx context.Context, yerelPort int, bildir func(ServeOlayi)) error {
	if yerelPort < 1 || yerelPort > azamiPort {
		return fmt.Errorf("geçersiz yerel port: %d", yerelPort)
	}
	if i.kapi < 1 || i.kapi > azamiPort {
		return fmt.Errorf("geçersiz HTTPS kapısı: %d", i.kapi)
	}
	if i.klasor == "" {
		return errKlasorYok
	}

	acilisCtx, iptal := context.WithCancel(ctx)
	defer iptal()
	oturum := &serveOturumu{
		bildir:      bildir,
		acilisIptal: iptal,
		hedef:       fmt.Sprintf("http://127.0.0.1:%d", yerelPort),
		bitti:       make(chan struct{}),
	}

	i.kilit.Lock()
	if i.oturum != nil {
		i.kilit.Unlock()
		return ErrServeZatenAcik
	}
	i.oturum = oturum
	i.olayEkleKilitte(bildir, ServeOlayi{Tur: ServeHazirlaniyor})
	i.kilit.Unlock()

	a := &acilis{i: i, disCtx: ctx, ctx: acilisCtx, oturum: oturum, bildirilenOnaylar: map[string]bool{}}
	for _, adim := range []func() error{a.hazirla, a.kapiyiDenetle, a.baslat, a.sertifikayiBekle, a.yayimla} {
		if err := adim(); err != nil {
			return a.geriAl(err)
		}
	}
	return nil
}

func (a *acilis) hazirla() error {
	// Kullanıcı Tailscale'i az önce açmış ya da adını değiştirmiş olabilir; açılış
	// önbellekteki eski duruma göre reddedilmesin.
	durum, err := a.i.durumTaze(a.ctx)
	switch {
	case err != nil:
		return err
	case durum.Hal == HalCLIYok:
		return ErrCLIYok
	case durum.Hal != HalCalisiyor:
		return ErrCalismiyor
	case durum.Etiketli:
		return ErrEtiketli
	case durum.BuCihaz.DNSAdi == "":
		return errors.New("bu cihazın Tailscale DNS adı alınamadı")
	}
	a.oturum.dnsAdi = durum.BuCihaz.DNSAdi
	a.oturum.cliYolu, err = a.i.cliYolu()
	return err
}

// kapiyiDenetle, kapı başka bir ayarda kullanılıyorsa süreci hiç başlatmaz.
func (a *acilis) kapiyiDenetle() error {
	for deneme := 1; ; deneme++ {
		serve, err := a.i.serveDurumuOku(a.ctx, a.oturum.cliYolu)
		if err != nil {
			return fmt.Errorf("Tailscale serve durumu okunamadı: %w", err)
		}
		if !kapiDoluMu(serve, a.i.kapi) {
			return nil
		}
		if deneme == azamiKapiKontrolu {
			return a.i.kapiDoluHatasi()
		}
		// Az önce biten bir ön plan oturumunun ayarı birkaç milisaniye daha görünebilir.
		if !bekleCtx(a.ctx, a.i.sureler.kapiKontrolAraligi) {
			return a.ctx.Err()
		}
	}
}

func (a *acilis) baslat() error {
	for deneme := 1; ; deneme++ {
		surec, err := a.i.calistirici.Baslat(a.oturum.cliYolu, "serve", fmt.Sprintf("--https=%d", a.i.kapi), a.oturum.hedef)
		if err != nil {
			return fmt.Errorf("Tailscale serve başlatılamadı: %w", err)
		}
		a.calisan = yeniCalisanSurec(surec)
		// Kaydı olmayan süreç, servis çökerse sahipsiz ve açık kalır; bu yüzden numara
		// yazılamazsa açılış geri alınır.
		if err := pidDosyasiYaz(a.i.klasor, surec.Pid()); err != nil {
			return fmt.Errorf("serve süreç numarası yazılamadı: %w", err)
		}

		tekrarDene, err := a.acilmasiniBekle()
		if err == nil || !tekrarDene || deneme == azamiServeDenemesi {
			return err
		}
		if !bekleCtx(a.ctx, a.i.sureler.etagBekleme*time.Duration(deneme)) {
			return a.ctx.Err()
		}
	}
}

// acilmasiniBekle, serve ayarı görünene ya da süreç bitene kadar bekler. tekrarDene,
// sürecin aynı anda ayar yazan başka bir istemciye yenildiğini söyler.
func (a *acilis) acilmasiniBekle() (tekrarDene bool, err error) {
	sureler := a.i.sureler
	var sinir <-chan time.Time
	if len(a.bildirilenOnaylar) == 0 {
		sinir = time.After(sureler.acilisZamanAsimi)
	}
	aralik := sureler.yoklamaBaslangic
	yoklama := time.After(aralik)

	for {
		select {
		case <-a.ctx.Done():
			return false, a.ctx.Err()
		case <-a.calisan.bitti:
			a.onaylariBildir()
			return a.erkenCikis()
		case <-sinir:
			return false, fmt.Errorf("Tailscale serve açılmadı: %w", ErrZamanAsimi)
		case <-a.calisan.yeniSatirCh:
			a.onaylariBildir()
			if len(a.bildirilenOnaylar) > 0 {
				// Kullanıcı onay sayfasında dakikalarca kalabilir.
				sinir = nil
			}
			aralik = sureler.yoklamaBaslangic
		case <-yoklama:
			aralik = min(aralik*3/2, sureler.yoklamaAzami)
		}

		// Çıktıya değil ayarın kendisine bakılır. Okuma hatası açılışı bozmaz, yeniden bakılır.
		serve, err := a.i.serveDurumuOku(a.ctx, a.oturum.cliYolu)
		if err == nil && a.i.oturumGorunuyor(serve, a.oturum) && !a.calisan.bittiMi() {
			return false, nil
		}
		yoklama = time.After(aralik)
	}
}

// erkenCikis, açılmadan biten süreci yorumlar. Çıkış kodu 0 da başarı değildir: CLI, onay
// bağlantısını yazıp serve'ü açmadan 0 ile çıkabilir.
func (a *acilis) erkenCikis() (tekrarDene bool, err error) {
	switch {
	case a.calisan.ciktidaVar("etag mismatch", "another client is changing the serve config"):
		return true, a.calisan.cikisHatasi(ErrErkenCikti)
	case a.calisan.ciktidaVar("listener already exists"):
		return false, a.i.kapiDoluHatasi()
	case len(a.bildirilenOnaylar) > 0:
		return false, ErrOnayGerekli
	default:
		return false, a.calisan.cikisHatasi(ErrErkenCikti)
	}
}

func (a *acilis) onaylariBildir() {
	for _, adres := range a.calisan.onaylariAl() {
		if a.bildirilenOnaylar[adres] {
			continue
		}
		a.bildirilenOnaylar[adres] = true
		a.i.kilit.Lock()
		if !a.oturum.kapatIstendi {
			a.i.olayEkleKilitte(a.oturum.bildir, ServeOlayi{Tur: ServeOnayGerekli, Adres: adres})
		}
		a.i.kilit.Unlock()
	}
}

// sertifikayiBekle, ilk sertifika alımı yarım dakika sürebildiği için ServeAcik'i
// geciktirir. Hatası açılışı bozmaz: Mac kendi adresine ulaşamasa da telefon ulaşabilir.
func (a *acilis) sertifikayiBekle() error {
	ctx, iptal := context.WithCancel(a.ctx)
	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		_ = a.i.sertifikaBekle(ctx, fmt.Sprintf("%s:%d", a.oturum.dnsAdi, a.i.kapi))
	}()
	select {
	case <-bitti:
	case <-a.calisan.bitti:
	case <-a.ctx.Done():
	}
	iptal()
	<-bitti

	if a.calisan.bittiMi() {
		return a.calisan.cikisHatasi(ErrErkenCikti)
	}
	return a.ctx.Err()
}

func (a *acilis) yayimla() error {
	i := a.i
	i.kilit.Lock()
	defer i.kilit.Unlock()
	if a.oturum.kapatIstendi {
		return ErrServeKapatildi
	}
	a.oturum.calisan = a.calisan
	i.olayEkleKilitte(a.oturum.bildir, ServeOlayi{Tur: ServeAcik, Adres: fmt.Sprintf("https://%s:%d", a.oturum.dnsAdi, i.kapi)})
	go i.serveIzle(a.oturum)
	return nil
}

// geriAl, başarısız açılışta süreci sonlandırır, oturum yerini boşaltır ve dönülecek hatayı verir.
func (a *acilis) geriAl(neden error) error {
	i := a.i
	var temizlikHatasi error
	if a.calisan != nil {
		temizlikHatasi = i.surecSonlandir(a.calisan)
		if temizlikHatasi == nil {
			_ = pidDosyasiSil(i.klasor, a.calisan.surec.Pid())
		}
		// Süreç ölmediyse numarası dosyada kalır ki bir sonraki açılışta ArtikTemizle onu bulsun.
	}

	i.kilit.Lock()
	defer i.kilit.Unlock()
	// İptal edilen adımlar birbirinden farklı hatalar döner; asıl neden burada tek yerden söylenir.
	if a.oturum.kapatIstendi {
		neden = ErrServeKapatildi
	} else if err := a.disCtx.Err(); err != nil {
		neden = fmt.Errorf("Tailscale serve açılışı iptal edildi: %w", err)
	}
	a.oturum.hata = temizlikHatasi
	i.oturum = nil
	close(a.oturum.bitti)
	return errors.Join(neden, temizlikHatasi)
}

func (i *Istemci) kapiDoluHatasi() error {
	return fmt.Errorf("%w: %d (o ayara dokunulmadı)", ErrKapiDolu, i.kapi)
}

func (i *Istemci) oturumGorunuyor(serve hamServeDurumu, oturum *serveOturumu) bool {
	return onPlandaBizimkiAcikMi(serve, i.kapi, oturum.dnsAdi, oturum.hedef)
}

// serveIzle, açık bir oturumun sonunu yazan tek yerdir; beklenmedik ölümle ServeKapat
// aynı ana denk gelse de ServeKapandi bir kez bildirilir.
func (i *Istemci) serveIzle(oturum *serveOturumu) {
	calisan := oturum.calisan
	<-calisan.bitti
	_ = pidDosyasiSil(i.klasor, calisan.surec.Pid())

	i.kilit.Lock()
	defer i.kilit.Unlock()
	var neden error
	if !oturum.kapatIstendi {
		neden = calisan.cikisHatasi(errBeklenmedikKapanis)
	}
	i.oturum = nil
	i.olayEkleKilitte(oturum.bildir, ServeOlayi{Tur: ServeKapandi, Hata: neden})
	close(oturum.bitti)
}

// ServeKapat, açık ya da açılmakta olan serve oturumunu sonlandırır ve kapının
// kapandığını doğrular. Oturum yoksa nil döner. Süreç öldürülemezse hata döner ve oturum
// açık sayılmayı sürdürür. Eşzamanlı çağrılabilir.
func (i *Istemci) ServeKapat() error {
	i.kilit.Lock()
	oturum := i.oturum
	if oturum == nil {
		i.kilit.Unlock()
		return nil
	}
	oturum.kapatIstendi = true
	calisan := oturum.calisan
	i.kilit.Unlock()

	if calisan == nil {
		oturum.acilisIptal()
		<-oturum.bitti
		return oturum.hata
	}

	if err := i.surecSonlandir(calisan); err != nil {
		return err
	}
	<-oturum.bitti
	// CLI'ın kapatma alt komutu kullanılmaz: ön plandaki ayarı kapatamaz, kullanıcının
	// aynı kapıdaki kalıcı ayarını silebilir. Süreç ölünce ayarı Tailscale kendisi siler.
	return i.kapiKapanmasiniBekle(oturum.cliYolu, func(serve hamServeDurumu) bool {
		return i.oturumGorunuyor(serve, oturum)
	})
}

func (i *Istemci) surecSonlandir(calisan *calisanSurec) error {
	if calisan.bittiMi() {
		return nil
	}

	if err := calisan.surec.Sinyal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("serve sürecine SIGTERM gönderilemedi: %w", err)
	}
	if bekleKanal(calisan.bitti, i.sureler.sigtermBekleme) {
		return nil
	}

	if err := calisan.surec.Sinyal(syscall.SIGKILL); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("serve sürecine SIGKILL gönderilemedi: %w", err)
	}
	if bekleKanal(calisan.bitti, i.sureler.sigkillBekleme) {
		return nil
	}

	return errors.New("Tailscale serve süreci sonlandırılamadı")
}

func bekleKanal(ch <-chan struct{}, sure time.Duration) bool {
	if sure <= 0 {
		select {
		case <-ch:
			return true
		default:
			return false
		}
	}
	zamanlayici := time.NewTimer(sure)
	defer zamanlayici.Stop()
	select {
	case <-ch:
		return true
	case <-zamanlayici.C:
		return false
	}
}

func bekleCtx(ctx context.Context, sure time.Duration) bool {
	if sure <= 0 {
		return ctx.Err() == nil
	}
	zamanlayici := time.NewTimer(sure)
	defer zamanlayici.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-zamanlayici.C:
		return true
	}
}
