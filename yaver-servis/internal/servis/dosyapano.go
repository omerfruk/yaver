package servis

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/omerfruk/yaver/yaver-servis/internal/dosya"
	"github.com/omerfruk/yaver/yaver-servis/internal/gecis"
	"github.com/omerfruk/yaver/yaver-servis/internal/kayit"
	"github.com/omerfruk/yaver/yaver-servis/internal/pano"
)

// Pano, servisin Mac'in metin panosundan beklediğidir; *pano.Pano karşılar.
type Pano interface {
	Oku(ctx context.Context) (string, error)
	Yaz(ctx context.Context, metin string) error
	// Kullanilabilir panoya dokunmadan yanıtlar.
	Kullanilabilir() bool
}

// dosyaAlani, ortak klasörü ilk kullanımda açar. Açılışta açılsaydı macOS, kullanıcı daha
// dosyalara hiç bakmadan İndirilenler klasörü için izin sorardı.
type dosyaAlani struct {
	kok        string
	secenekler []dosya.Secenek

	kilit  sync.Mutex
	klasor *dosya.Klasor
	// bozuk, son açma denemesinin başarısız olduğunu söyler; /api/kimlik bunu izin sormadan okur.
	bozuk atomic.Bool
}

// ac'ın başarısızlığı saklanmaz: kullanıcı izni verince sıradaki istek klasörü açar.
func (a *dosyaAlani) ac() (*dosya.Klasor, error) {
	a.kilit.Lock()
	defer a.kilit.Unlock()
	if a.klasor != nil {
		return a.klasor, nil
	}
	if a.kok == "" {
		return nil, dosya.ErrKokGecersiz
	}
	k, err := dosya.Ac(a.kok, a.secenekler...)
	if err != nil {
		a.bozuk.Store(true)
		if errors.Is(err, dosya.ErrKokGecersiz) {
			return nil, err
		}
		// Uç, klasörün açılamamasını tek bir nedenle tanır; asıl hata kayıt için zincirde kalır.
		return nil, fmt.Errorf("%w: %w", dosya.ErrKokGecersiz, err)
	}
	a.bozuk.Store(false)
	a.klasor = k
	return k, nil
}

// DosyaVar, ortak klasörün kullanılabildiğini söyler. Klasörü açmaz: telefonun
// birkaç saniyede bir sorduğu bir uç macOS'a izin penceresi açtırmamalıdır.
func (s *Servis) DosyaVar() bool {
	return s.dosyalar.kok != "" && !s.dosyalar.bozuk.Load()
}

// PanoVar, pano araçlarının yerinde olduğunu söyler.
func (s *Servis) PanoVar() bool {
	return s.pano != nil && s.pano.Kullanilabilir()
}

// Dosyalar, ortak klasördeki dosyaları en yenisi başta döndürür.
func (s *Servis) Dosyalar() ([]dosya.Bilgi, error) {
	klasor, err := s.dosyalar.ac()
	if err != nil {
		s.dosyaHatasiKaydet("dosya-listele", err)
		return nil, err
	}
	liste, err := klasor.Listele()
	if err != nil {
		s.dosyaHatasiKaydet("dosya-listele", err)
		return nil, err
	}
	return liste, nil
}

// DosyaYaz, akışı ortak klasöre yazar; dönen ad çakışma yüzünden istenenden farklı olabilir.
func (s *Servis) DosyaYaz(cihazID, ad string, kaynak io.Reader) (dosya.Bilgi, error) {
	klasor, err := s.dosyalar.ac()
	if err != nil {
		s.dosyaHatasiKaydet("dosya-yaz", err)
		return dosya.Bilgi{}, err
	}
	suruyor := s.aktarimIzni(cihazID)
	bilgi, err := klasor.Yaz(ad, &kesilebilirOkuyucu{kaynak: kaynak, suruyor: suruyor})
	if err != nil {
		s.dosyaHatasiKaydet("dosya-yaz", err)
		return dosya.Bilgi{}, err
	}
	s.aktarimKaydet(kayit.OlayDosyaYuklendi, cihazID, bilgi.Boyut)
	return bilgi, nil
}

// DosyaAc, indirilecek dosyayı açar. Dönen akış kapatılınca kaç bayt okunduğu kayda geçer.
func (s *Servis) DosyaAc(cihazID, ad string) (io.ReadCloser, dosya.Bilgi, error) {
	klasor, err := s.dosyalar.ac()
	if err != nil {
		s.dosyaHatasiKaydet("dosya-ac", err)
		return nil, dosya.Bilgi{}, err
	}
	suruyor := s.aktarimIzni(cihazID)
	icerik, bilgi, err := klasor.Oku(ad)
	if err != nil {
		s.dosyaHatasiKaydet("dosya-ac", err)
		return nil, dosya.Bilgi{}, err
	}
	return &sayanOkuyucu{ReadCloser: icerik, suruyor: suruyor, bitti: func(bayt int64) {
		s.aktarimKaydet(kayit.OlayDosyaIndirildi, cihazID, bayt)
	}}, bilgi, nil
}

// DosyaBiletiVer, yalnızca var olan bir dosya için bilet verir: tarayıcı indirme adresine
// doğrudan gittiğinden, olmayan dosyanın hatasını arayüz ancak burada gösterebilir.
func (s *Servis) DosyaBiletiVer(cihazID, ad string) (string, error) {
	if !dosya.AdGecerli(ad) {
		return "", dosya.ErrAdGecersiz
	}
	klasor, err := s.dosyalar.ac()
	if err != nil {
		s.dosyaHatasiKaydet("dosya-bilet", err)
		return "", err
	}
	icerik, _, err := klasor.Oku(ad)
	if err != nil {
		s.dosyaHatasiKaydet("dosya-bilet", err)
		return "", err
	}
	_ = icerik.Close()
	return s.defter.DosyaBiletiVer(cihazID, ad)
}

// PanoOku, Mac'in panosundaki metni döndürür.
func (s *Servis) PanoOku(ctx context.Context, cihazID string) (string, error) {
	if s.pano == nil {
		return "", pano.ErrAracYok
	}
	metin, err := s.pano.Oku(ctx)
	if err != nil {
		s.panoHatasiKaydet(ctx, "pano-oku", err)
		return "", err
	}
	s.aktarimKaydet(kayit.OlayPanoOkundu, cihazID, int64(len(metin)))
	return metin, nil
}

// PanoYaz, metni Mac'in panosuna koyar.
func (s *Servis) PanoYaz(ctx context.Context, cihazID, metin string) error {
	if s.pano == nil {
		return pano.ErrAracYok
	}
	if err := s.pano.Yaz(ctx, metin); err != nil {
		s.panoHatasiKaydet(ctx, "pano-yaz", err)
		return err
	}
	s.aktarimKaydet(kayit.OlayPanoYazildi, cihazID, int64(len(metin)))
	return nil
}

// aktarimKaydet yalnızca olayı, boyutu ve telefonu yazar; dosya adı ve pano metni kayda girmez.
func (s *Servis) aktarimKaydet(olay kayit.Olay, cihazID string, bayt int64) {
	s.kayit.Yaz(olay, append([]kayit.Alan{kayit.A("bayt", bayt)}, s.cihazAlanlari(cihazID)...)...)
}

// dosyaHatasiKaydet, isteyenin yanıtta gördüğü olağan nedenleri ve telefonun yarıda bıraktığı
// yüklemeyi yazmaz. Paketin hataları yol ve dosya adı taşımaz.
func (s *Servis) dosyaHatasiKaydet(nerede string, err error) {
	olagan := []error{dosya.ErrAdGecersiz, dosya.ErrYok, dosya.ErrDuzDosyaDegil, dosya.ErrCokBuyuk, dosya.ErrKaynak}
	if slices.ContainsFunc(olagan, func(o error) bool { return errors.Is(err, o) }) {
		return
	}
	s.hataKaydet(nerede, err)
}

func (s *Servis) panoHatasiKaydet(ctx context.Context, nerede string, err error) {
	olagan := []error{pano.ErrBos, pano.ErrCokBuyuk, pano.ErrMetinDegil}
	if ctx.Err() != nil || slices.ContainsFunc(olagan, func(o error) bool { return errors.Is(err, o) }) {
		return
	}
	s.hataKaydet(nerede, err)
}

// aktarimIzni, dosya aktarımının sürüp süremeyeceğini soran işlevi verir. Aktarım deftere
// bağlantı olarak işlenmez, bu yüzden kesme onu kapatamaz; aktarım her parçada kendisi sorar.
// Sormasaydı bağlantısı kesilen telefonun başlattığı gigabaytlık indirme sonuna dek sürerdi.
// Bağlantıları kesildiyse ya da erişim kapandıysa yanıt hayırdır.
func (s *Servis) aktarimIzni(cihazID string) (suruyor func() bool) {
	kusak := s.defter.SimdikiKusak()
	return func() bool { return s.defter.KusakGecerli(cihazID, kusak) }
}

// kesilebilirOkuyucu, aktarımın süremeyeceği anda okumayı hatayla bitirir.
type kesilebilirOkuyucu struct {
	kaynak  io.Reader
	suruyor func() bool
}

func (o *kesilebilirOkuyucu) Read(p []byte) (int, error) {
	if !o.suruyor() {
		return 0, gecis.ErrKesildi
	}
	return o.kaynak.Read(p)
}

// sayanOkuyucu, kapatılınca okunan bayt sayısını bir kez bildirir; aktarım süremeyecekse okumaz.
type sayanOkuyucu struct {
	io.ReadCloser
	suruyor func() bool
	okunan  int64
	kapat   sync.Once
	bitti   func(bayt int64)
}

func (o *sayanOkuyucu) Read(p []byte) (int, error) {
	if !o.suruyor() {
		return 0, gecis.ErrKesildi
	}
	n, err := o.ReadCloser.Read(p)
	o.okunan += int64(n)
	return n, err
}

func (o *sayanOkuyucu) Close() error {
	err := o.ReadCloser.Close()
	o.kapat.Do(func() { o.bitti(o.okunan) })
	return err
}
