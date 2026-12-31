package gecis

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"
)

// sahteSaat, testlerde uyku olmadan zamanı ileri ya da geri almayı sağlar.
type sahteSaat struct {
	kilit sync.Mutex
	simdi time.Time
}

func yeniSahteSaat(baslangic time.Time) *sahteSaat {
	return &sahteSaat{simdi: baslangic}
}

func (s *sahteSaat) Simdi() time.Time {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.simdi
}

func (s *sahteSaat) Ilerlet(sure time.Duration) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.simdi = s.simdi.Add(sure)
}

func (s *sahteSaat) Ayarla(yeni time.Time) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.simdi = yeni
}

// siraliRastgele, her okumada belirlenimli ve yinelenmeyen baytlar üretir.
// Defter kilidi dışında kullanılsa bile veri yarışı oluşturmaz.
type siraliRastgele struct {
	kilit sync.Mutex
	sayac uint64
}

func yeniSiraliRastgele() *siraliRastgele {
	return &siraliRastgele{sayac: 1}
}

func (r *siraliRastgele) Read(p []byte) (int, error) {
	r.kilit.Lock()
	defer r.kilit.Unlock()

	for i := range p {
		p[i] = byte((r.sayac + uint64(i)*31) & 0xff)
	}
	r.sayac++
	return len(p), nil
}

// hataliRastgele, her okumada verilen hatayı döndürür.
type hataliRastgele struct {
	hata error
}

func (h hataliRastgele) Read([]byte) (int, error) {
	return 0, h.hata
}

type testOrtami struct {
	defter *Defter
	saat   *sahteSaat
	// bildirim, bağlantı listesinin kaç kez değiştiğinin bildirildiğidir.
	bildirim atomic.Int32
}

func yeniTestOrtami(ekstra ...Secenek) *testOrtami {
	o := &testOrtami{saat: yeniSahteSaat(time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC))}
	o.defter = Yeni(append([]Secenek{
		SaatIle(o.saat.Simdi),
		RastgeleIle(yeniSiraliRastgele()),
		BildirimIle(func() { o.bildirim.Add(1) }),
	}, ekstra...)...)
	return o
}

// bagla, o anki kuşakla bağlantı ekler.
func (o *testOrtami) bagla(t *testing.T, cihazID string, tur Tur, kapat func(KesmeNedeni)) (birak func()) {
	t.Helper()
	birak, err := o.defter.BaglantiEkle(cihazID, o.defter.SimdikiKusak(), tur, kapat)
	if err != nil {
		t.Fatalf("BaglantiEkle hata verdi: %v", err)
	}
	return birak
}

func (o *testOrtami) biletAl(t *testing.T, cihazID string, tur Tur) string {
	t.Helper()
	bilet, err := o.defter.BiletVer(cihazID, tur)
	if err != nil {
		t.Fatalf("BiletVer hata verdi: %v", err)
	}
	return bilet
}

// kilitlenmedenCalistir, kilitlenme sınayan işleri ayrı goroutine'de çalıştırır;
// süre dolarsa testin sonsuza dek asılı kalması yerine hemen düşmesini sağlar.
func kilitlenmedenCalistir(t *testing.T, ad string, islev func()) {
	t.Helper()

	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		islev()
	}()

	select {
	case <-bitti:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s 5 saniye içinde tamamlanmadı (olası kilitlenme)", ad)
	}
}

// saatleriAyir, tekdüze saati ve duvar saatini birbirinden bağımsız ilerletilmiş bir an üretir.
// Mac uyurken yalnızca duvar saati, kullanıcı saati geri alınca yalnızca tekdüze saat ilerlemiş
// görünür; time paketi böyle bir değer kurmaya izin vermediği için iç alana doğrudan yazılır.
func saatleriAyir(t *testing.T, temel time.Time, tekduze, duvar time.Duration) time.Time {
	t.Helper()

	an := temel.Add(duvar)
	ic := (*struct {
		duvar  uint64
		ek     int64
		konumu *time.Location
	})(unsafe.Pointer(&an))
	ic.ek += int64(tekduze - duvar)

	// Go bir gün iç düzeni değiştirirse test sessizce anlamsızlaşmasın, burada düşsün.
	if an.Sub(temel) != tekduze || an.Round(0).Sub(temel.Round(0)) != duvar {
		t.Fatalf("saatler ayrılamadı: tekdüze %v, duvar %v", an.Sub(temel), an.Round(0).Sub(temel.Round(0)))
	}
	return an
}
