package dosya

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func yeniKok(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "yaver-paylasim")
}

func testKlasorAc(t *testing.T, secenekler ...Secenek) (*Klasor, string) {
	t.Helper()
	kok := yeniKok(t)
	k, err := Ac(kok, secenekler...)
	if err != nil {
		t.Fatalf("Ac(%q) başarısız: %v", kok, err)
	}
	return k, kok
}

func dizinGirdileri(t *testing.T, yol string) []string {
	t.Helper()
	girdiler, err := os.ReadDir(yol)
	if err != nil {
		t.Fatalf("ReadDir başarısız: %v", err)
	}
	adlar := make([]string, len(girdiler))
	for i, g := range girdiler {
		adlar[i] = g.Name()
	}
	return adlar
}

func dosyaOkuHam(t *testing.T, yol string) []byte {
	t.Helper()
	veri, err := os.ReadFile(yol)
	if err != nil {
		t.Fatalf("ReadFile başarısız: %v", err)
	}
	return veri
}

func dosyaYazHam(t *testing.T, yol string, icerik string) {
	t.Helper()
	if err := os.WriteFile(yol, []byte(icerik), 0o644); err != nil {
		t.Fatalf("WriteFile başarısız: %v", err)
	}
}

func zamanAyarla(t *testing.T, yol string, zaman time.Time) {
	t.Helper()
	if err := os.Chtimes(yol, zaman, zaman); err != nil {
		t.Fatalf("Chtimes başarısız: %v", err)
	}
}

func acikFdSayisi(t *testing.T) int {
	t.Helper()
	girdiler, err := os.ReadDir("/dev/fd")
	if err != nil {
		t.Fatalf("/dev/fd okunamadı: %v", err)
	}
	return len(girdiler)
}

// sayacliOkuyucu, kaç bayt okunduğunu ölçmek için kullanılır.
type sayacliOkuyucu struct {
	kaynak io.Reader
	okunan int64
}

func (s *sayacliOkuyucu) Read(p []byte) (int, error) {
	n, err := s.kaynak.Read(p)
	s.okunan += int64(n)
	return n, err
}

// hataVerenOkuyucu, belirli sayıda bayt verdikten sonra istenen hatayı döndürür.
type hataVerenOkuyucu struct {
	veri  []byte
	konum int
	hata  error
}

func (h *hataVerenOkuyucu) Read(p []byte) (int, error) {
	if h.konum < len(h.veri) {
		n := copy(p, h.veri[h.konum:])
		h.konum += n
		return n, nil
	}
	return 0, h.hata
}

// panikOkuyucu, ilk parçayı verdikten sonra panic atar.
type panikOkuyucu struct {
	verildi bool
}

func (p *panikOkuyucu) Read(dst []byte) (int, error) {
	if !p.verildi {
		p.verildi = true
		n := copy(dst, "yarim-veri")
		return n, nil
	}
	panic("test okuyucu paniği")
}

// beklemeliOkuyucu, ilk parçayı verdikten sonra bir kanal üzerinden duraklatılır.
type beklemeliOkuyucu struct {
	ilkParca  []byte
	sonParca  []byte
	durum     int
	ilkOkundu chan struct{}
	devamEt   chan struct{}
}

func (b *beklemeliOkuyucu) Read(p []byte) (int, error) {
	switch b.durum {
	case 0:
		b.durum = 1
		n := copy(p, b.ilkParca)
		return n, nil
	case 1:
		b.durum = 2
		close(b.ilkOkundu)
		<-b.devamEt
		n := copy(p, b.sonParca)
		return n, nil
	default:
		return 0, io.EOF
	}
}

// sonsuzOkuyucu, hiç bitmeden aynı baytı üretir ve toplam okunanı sayar.
type sonsuzOkuyucu struct {
	okunan int64
}

func (s *sonsuzOkuyucu) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	s.okunan += int64(len(p))
	return len(p), nil
}

// yalanciOkuyucu, Len ve Size ile 1 bayt bildirip gerçekte çok daha fazlasını üretir.
type yalanciOkuyucu struct {
	ic *bytes.Reader
}

func (y *yalanciOkuyucu) Read(p []byte) (int, error) { return y.ic.Read(p) }
func (y *yalanciOkuyucu) Len() int                   { return 1 }
func (y *yalanciOkuyucu) Size() int64                { return 1 }

// hataVerenYazici, belirli bayttan sonra hata döndürerek disk doluluğunu benzetir.
type hataVerenYazici struct {
	alt       io.Writer
	kalanBayt int
	hata      error
}

func (h *hataVerenYazici) Write(p []byte) (int, error) {
	if h.kalanBayt <= 0 {
		return 0, h.hata
	}
	if len(p) <= h.kalanBayt {
		h.kalanBayt -= len(p)
		return h.alt.Write(p)
	}
	n, err := h.alt.Write(p[:h.kalanBayt])
	h.kalanBayt -= n
	if err != nil {
		return n, err
	}
	return n, h.hata
}
