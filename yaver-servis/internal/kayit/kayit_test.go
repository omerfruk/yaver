package kayit

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type sahteSaat struct {
	kilit sync.Mutex
	an    time.Time
}

func yeniSahteSaat(baslangic time.Time) *sahteSaat {
	return &sahteSaat{an: baslangic}
}

func (s *sahteSaat) Simdi() time.Time {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	return s.an
}

func (s *sahteSaat) Ayarla(t time.Time) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.an = t
}

func (s *sahteSaat) Ilerlet(d time.Duration) {
	s.kilit.Lock()
	defer s.kilit.Unlock()
	s.an = s.an.Add(d)
}

func trtZamani(yil int, ay time.Month, gun, saat, dakika, saniye int) time.Time {
	trt := time.FixedZone("TRT", 3*3600)
	return time.Date(yil, ay, gun, saat, dakika, saniye, 0, trt)
}

func klasorBaytlariniOku(t *testing.T, klasor string) []byte {
	t.Helper()
	var hepsi []byte
	err := filepath.WalkDir(klasor, func(yol string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		veri, okumaHatasi := os.ReadFile(yol)
		if okumaHatasi != nil {
			return okumaHatasi
		}
		hepsi = append(hepsi, veri...)
		return nil
	})
	if err != nil {
		t.Fatalf("klasör okunamadı: %v", err)
	}
	return hepsi
}

func klasorToplamBayti(t *testing.T, klasor string) int64 {
	t.Helper()
	// Koddaki listeleme kullanılmaz: orada atlanan bir dosya burada da görünmez olurdu.
	girdiler, err := os.ReadDir(klasor)
	if err != nil {
		t.Fatalf("klasör okunamadı: %v", err)
	}
	var toplam int64
	for _, g := range girdiler {
		bilgi, err := g.Info()
		if err != nil {
			t.Fatalf("dosya bilgisi alınamadı (%s): %v", g.Name(), err)
		}
		toplam += bilgi.Size()
	}
	return toplam
}

func dosyaSatirlari(t *testing.T, yol string) []string {
	t.Helper()
	veri, err := os.ReadFile(yol)
	if err != nil {
		t.Fatalf("dosya okunamadı (%s): %v", yol, err)
	}
	if len(veri) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(veri), "\n"), "\n")
}

type eszamanliTampon struct {
	kilit sync.Mutex
	buf   bytes.Buffer
}

func (e *eszamanliTampon) Write(p []byte) (int, error) {
	e.kilit.Lock()
	defer e.kilit.Unlock()
	return e.buf.Write(p)
}

func (e *eszamanliTampon) String() string {
	e.kilit.Lock()
	defer e.kilit.Unlock()
	return e.buf.String()
}

type hataliYazici struct{}

func (hataliYazici) Write([]byte) (int, error) {
	return 0, errors.New("hedef yazım hatası")
}

type yenidenGirisliStringer struct {
	k     *Kayit
	mesaj string
}

func (y yenidenGirisliStringer) String() string {
	y.k.Yaz(OlayErisimAcildi, A("durum", "ic-cagri"))
	return y.mesaj
}

func TestAnaGizlilikSizmaYok(t *testing.T) {
	klasor := t.TempDir()
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 15, 0))
	var ayrica eszamanliTampon

	k, err := Ac(klasor, SaatIle(saat.Simdi), AyricaYaz(&ayrica))
	if err != nil {
		t.Fatalf("Ac hata verdi: %v", err)
	}
	defer func() { _ = k.Kapat() }()

	const (
		macParolasi   = "CokGizliMacParolasi99"
		anahtar43     = "K7x9Pq2Lm5Nv8Rt3Wz6Yb1Cd4Fg0Hj2Kn5Mp8Qr1St4"
		hex64         = "a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f90"
		bilet         = "blt_gizli_99887766"
		kod6          = "847291"
		terminalCikti = "gizli-terminal-satiri-001"
		bearerParca   = "brr_super_gizli_parca"
		panoIcerigi   = "gizli-pano-metni-777"
		komutArgumani = "gizli-komut-argumani"
	)

	// 1. Duyarlı alan adları
	k.Yaz(OlayServisBasladi,
		A("parola", macParolasi),
		A("ANAHTAR", anahtar43),
		A("BİLET", bilet),
		A("cihazKodu", kod6),
		A("pano", panoIcerigi),
		A("durum", "basladi"),
	)

	// 2. Masum alan adlarında anahtar, hex, Bearer, URL kullanıcı bilgisi ve sorgu
	k.Yaz(OlayYetkiReddi,
		A("neden", "Authorization: Bearer "+bearerParca),
		A("adres", "vnc://kullanici:"+macParolasi+"@ornek-mac.tail1234.ts.net/api?bilet="+bilet+"&ekran=1"),
		A("detay", "anahtar="+anahtar43+" hex="+hex64+" kod="+kod6+" anahtar%3D"+bilet),
	)

	// 3. Sarmalanmış ve errors.Join ile çok satırlı hata metinleri
	icHata := fmt.Errorf("doğrulama reddedildi: parola=%q", macParolasi)
	sarmaliHata := fmt.Errorf("oturum açılamadı (%s): %w", anahtar43, icHata)
	birlesikHata := errors.Join(
		sarmaliHata,
		fmt.Errorf("ikinci satır: https://ornek-mac.tail1234.ts.net/?bilet=%s&kod=%s", bilet, kod6),
		fmt.Errorf("üçüncü satır: Bearer %s ve %s", bearerParca, hex64),
	)
	k.Hata(OlayHata, birlesikHata, A("port", 7443))

	// 4. Bayt dilimi, Buffer, Builder ve *exec.Cmd
	var buf bytes.Buffer
	buf.WriteString(terminalCikti)
	var bld strings.Builder
	bld.WriteString(panoIcerigi)
	cmd := exec.Command("echo", komutArgumani)
	k.Yaz(OlayErisimAcildi,
		A("ham", []byte(terminalCikti)),
		A("jsonVeri", json.RawMessage(`{"gizli":"`+macParolasi+`"}`)),
		A("tampon", &buf),
		A("olusturucu", &bld),
		A("islem", cmd),
	)

	// 5. BaglantiBasladi: cihaz adı, cihaz kimliği ve türe gömülü sırlar
	bitti := k.BaglantiBasladi(
		"cihaz-"+anahtar43,
		"Telefon parola="+macParolasi+" Bearer "+bearerParca,
		"ekran?bilet="+bilet+"&kod="+kod6,
	)
	saat.Ilerlet(3 * time.Minute)
	bitti()

	// 6. Alan adına gömülü sır
	k.Yaz(OlayServisBasladi, A("ad_"+anahtar43, "tamam"))

	if err := k.Kapat(); err != nil {
		t.Fatalf("Kapat hata verdi: %v", err)
	}

	diskBaytlari := klasorBaytlariniOku(t, klasor)
	ayricaMetni := ayrica.String()

	if len(diskBaytlari) == 0 {
		t.Fatalf("diskteki kayıt dosyaları boş")
	}
	if len(ayricaMetni) == 0 {
		t.Fatalf("AyricaYaz hedefi boş")
	}
	if string(diskBaytlari) != ayricaMetni {
		t.Fatalf("disk içeriği ile AyricaYaz içeriği farklı\ndisk:\n%s\nayrica:\n%s", diskBaytlari, ayricaMetni)
	}

	yasaklilar := []string{
		macParolasi,
		anahtar43,
		anahtar43[:12], // 32 rune'a kesilen alan adında anahtarın başı da kalmamalı
		hex64,
		bilet,
		kod6,
		terminalCikti,
		bearerParca,
		panoIcerigi,
		komutArgumani,
	}
	for _, sir := range yasaklilar {
		if bytes.Contains(diskBaytlari, []byte(sir)) {
			t.Errorf("duyarlı değer diskteki kayda sızdı: %q\nkayıt:\n%s", sir, diskBaytlari)
		}
		if strings.Contains(ayricaMetni, sir) {
			t.Errorf("duyarlı değer AyricaYaz çıktısına sızdı: %q", sir)
		}
	}

	satirlar := strings.Split(strings.TrimSuffix(string(diskBaytlari), "\n"), "\n")
	if len(satirlar) != 7 {
		t.Fatalf("beklenen 7 olay satırı, alınan %d:\n%s", len(satirlar), string(diskBaytlari))
	}
	beklenenOlaylar := []string{
		"olay=servis-basladi",
		"olay=yetki-reddi",
		"olay=hata",
		"olay=erisim-acildi",
		"olay=baglanti-basladi",
		"olay=baglanti-bitti",
		"olay=servis-basladi",
	}
	for i, olay := range beklenenOlaylar {
		if !strings.Contains(satirlar[i], olay) {
			t.Errorf("satır %d beklenen olayı (%s) içermiyor: %s", i, olay, satirlar[i])
		}
	}
}

func TestOlayVeHataSatirBicimi(t *testing.T) {
	klasor := t.TempDir()
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 15, 0))

	k, err := Ac(klasor, SaatIle(saat.Simdi))
	if err != nil {
		t.Fatalf("Ac hata verdi: %v", err)
	}
	defer func() { _ = k.Kapat() }()

	k.Yaz(Olay("serbest metin gizli"), A("durum", "deneme"))
	k.Hata(OlayHata, nil, A("neden", "bos-hata"))
	k.Hata(OlayHata, errors.New("bağlantı kesildi"), A("port", 7443))
	k.Yaz(OlayOturumAcildi, A("oturum", "oturum-1"), A("cihaz", "Telefon"), A("cihazId", "0123456789abcdef"))
	k.Yaz(OlayOturumBitirildi, A("oturum", "proje_2"))
	k.Yaz(OlayBaglantilarKesildi, A("kesilen", 2))

	satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
	beklenen := []string{
		`zaman=2026-12-28T10:15:00+03:00 olay=bilinmeyen durum=deneme`,
		`zaman=2026-12-28T10:15:00+03:00 olay=hata neden=bos-hata`,
		`zaman=2026-12-28T10:15:00+03:00 olay=hata hata="bağlantı kesildi" port=7443`,
		`zaman=2026-12-28T10:15:00+03:00 olay=oturum-acildi oturum=oturum-1 cihaz=Telefon cihazId=0123456789abcdef`,
		`zaman=2026-12-28T10:15:00+03:00 olay=oturum-bitirildi oturum=proje_2`,
		`zaman=2026-12-28T10:15:00+03:00 olay=baglantilar-kesildi kesilen=2`,
	}
	if len(satirlar) != len(beklenen) {
		t.Fatalf("satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
	}
	for i := range beklenen {
		if satirlar[i] != beklenen[i] {
			t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
		}
	}
}

func TestNilKapatVeKlasorKurtarma(t *testing.T) {
	t.Run("nil kayit sessiz", func(t *testing.T) {
		var k *Kayit
		k.Yaz(OlayServisBasladi, A("durum", "acik"))
		k.Hata(OlayHata, errors.New("hata"))
		bitti := k.BaglantiBasladi("id", "ad", "ekran")
		if bitti == nil {
			t.Fatalf("nil Kayit için BaglantiBasladi nil işlev döndürdü")
		}
		bitti()
		if err := k.Kapat(); err != nil {
			t.Fatalf("nil Kayit Kapat hata verdi: %v", err)
		}
	})

	t.Run("kapat sonrasi yazim yok sayilir ve cift kapat", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		var ayrica eszamanliTampon

		k, err := Ac(klasor, SaatIle(saat.Simdi), AyricaYaz(&ayrica))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		k.Yaz(OlayServisBasladi)
		bitti := k.BaglantiBasladi("c1", "Telefon", "ekran")

		if err := k.Kapat(); err != nil {
			t.Fatalf("ilk Kapat hata verdi: %v", err)
		}
		if err := k.Kapat(); err != nil {
			t.Fatalf("ikinci Kapat hata verdi: %v", err)
		}

		k.Yaz(OlayServisKapandi)
		k.Hata(OlayHata, errors.New("yazilmamali"))
		bitti()

		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		if len(satirlar) != 2 {
			t.Fatalf("Kapat sonrası yazım gerçekleşti; satır sayısı %d: %v", len(satirlar), satirlar)
		}
		if strings.Contains(ayrica.String(), "servis-kapandi") || strings.Contains(ayrica.String(), "baglanti-bitti") {
			t.Fatalf("Kapat sonrası AyricaYaz hedefine yazıldı: %s", ayrica.String())
		}
	})

	t.Run("klasor ve dosya silinince yeniden olusur", func(t *testing.T) {
		ana := t.TempDir()
		klasor := filepath.Join(ana, "Yaver")
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		k.Yaz(OlayServisBasladi)

		// Önce klasörü tümüyle sil.
		if err := os.RemoveAll(klasor); err != nil {
			t.Fatalf("klasör silinemedi: %v", err)
		}
		k.Yaz(OlayErisimAcildi)

		dosyaYolu := filepath.Join(klasor, "yaver-2026-12-28.log")
		satirlar := dosyaSatirlari(t, dosyaYolu)
		if len(satirlar) != 1 || satirlar[0] != "zaman=2026-12-28T10:00:00+03:00 olay=erisim-acildi" {
			t.Fatalf("klasör silindikten sonra dosya yeniden oluşmadı: %v", satirlar)
		}

		// Dosya dışarıdan taşınırsa eski tanımlayıcıya yazmaya devam etmemeli.
		tasinanYol := filepath.Join(ana, "tasinan.log")
		if err := os.Rename(dosyaYolu, tasinanYol); err != nil {
			t.Fatalf("dosya taşınamadı: %v", err)
		}
		k.Yaz(OlayErisimKapandi)

		yeniSatirlar := dosyaSatirlari(t, dosyaYolu)
		if len(yeniSatirlar) != 1 || yeniSatirlar[0] != "zaman=2026-12-28T10:00:00+03:00 olay=erisim-kapandi" {
			t.Fatalf("taşınma sonrası yeni dosyaya yazılmadı: %v", yeniSatirlar)
		}
		eskiSatirlar := dosyaSatirlari(t, tasinanYol)
		if len(eskiSatirlar) != 1 {
			t.Fatalf("taşınan eski dosyaya yazmaya devam edildi: %v", eskiSatirlar)
		}
	})
}

func TestYazilamayanKlasorVeTekStderrNotu(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root kullanıcısında izin kısıtı uygulanmaz")
	}

	klasor := filepath.Join(t.TempDir(), "Yaver")
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
	var ayrica eszamanliTampon
	var hataNotu bytes.Buffer

	k, err := Ac(klasor, SaatIle(saat.Simdi), AyricaYaz(&ayrica))
	if err != nil {
		t.Fatalf("Ac hata verdi: %v", err)
	}
	defer func() { _ = k.Kapat() }()
	k.hataHedefi = &hataNotu

	k.Yaz(OlayServisBasladi, A("durum", "ilk"))

	t.Cleanup(func() {
		_ = os.Chmod(klasor, 0o700)
	})
	if err := os.Chmod(klasor, 0o000); err != nil {
		t.Fatalf("klasör izni kaldırılamadı: %v", err)
	}

	k.Yaz(OlayErisimAcildi, A("neden", "ozel-satir-icerigi-1"))
	k.Yaz(OlayErisimKapandi, A("neden", "ozel-satir-icerigi-2"))
	k.Yaz(OlayYetkiReddi, A("neden", "ozel-satir-icerigi-3"))

	notMetni := hataNotu.String()
	notSatirlari := strings.Split(strings.TrimSuffix(notMetni, "\n"), "\n")
	if notMetni == "" || len(notSatirlari) != 1 {
		t.Fatalf("stderr notu tam 1 satır olmalıydı, alınan (%d): %q", len(notSatirlari), notMetni)
	}
	if strings.Contains(notMetni, "ozel-satir-icerigi") {
		t.Fatalf("stderr notu kayıt satırının içeriğini taşıyor: %q", notMetni)
	}

	// Dosya yazımı başarısız olsa da AyricaYaz satırları almış olmalı.
	if !strings.Contains(ayrica.String(), "ozel-satir-icerigi-3") {
		t.Fatalf("AyricaYaz başarısız dosya yazımında satırı almadı: %s", ayrica.String())
	}

	// İzin geri verilince kayıt kaldığı yerden sürer.
	if err := os.Chmod(klasor, 0o700); err != nil {
		t.Fatalf("klasör izni geri verilemedi: %v", err)
	}
	k.Yaz(OlayServisKapandi, A("durum", "kurtarildi"))

	satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
	beklenen := []string{
		"zaman=2026-12-28T10:00:00+03:00 olay=servis-basladi durum=ilk",
		"zaman=2026-12-28T10:00:00+03:00 olay=servis-kapandi durum=kurtarildi",
	}
	if len(satirlar) != len(beklenen) {
		t.Fatalf("kurtarma sonrası satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
	}
	for i := range beklenen {
		if satirlar[i] != beklenen[i] {
			t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
		}
	}
}

func TestAyricaYazHatasiYokSayilirVeYenidenGirisKilitlenmez(t *testing.T) {
	klasor := t.TempDir()
	saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
	var hataNotu bytes.Buffer

	k, err := Ac(klasor, SaatIle(saat.Simdi), AyricaYaz(hataliYazici{}))
	if err != nil {
		t.Fatalf("Ac hata verdi: %v", err)
	}
	defer func() { _ = k.Kapat() }()
	k.hataHedefi = &hataNotu

	k.Yaz(OlayServisBasladi, A("durum", yenidenGirisliStringer{k: k, mesaj: "dis-cagri"}))

	if hataNotu.Len() != 0 {
		t.Fatalf("AyricaYaz hatası stderr'e yazılmamalıydı: %q", hataNotu.String())
	}
	satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
	beklenen := []string{
		"zaman=2026-12-28T10:00:00+03:00 olay=erisim-acildi durum=ic-cagri",
		"zaman=2026-12-28T10:00:00+03:00 olay=servis-basladi durum=dis-cagri",
	}
	if len(satirlar) != len(beklenen) {
		t.Fatalf("satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
	}
	for i := range beklenen {
		if satirlar[i] != beklenen[i] {
			t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
		}
	}
}

func TestBaglantiBasladiVeBitti(t *testing.T) {
	t.Run("cift ve eszamanli bitti tek satir yazar", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 15, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		bitti := k.BaglantiBasladi("ab12", "Örnek iPhone", "ekran")
		saat.Ilerlet(12*time.Minute + 4*time.Second + 300*time.Millisecond)

		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				bitti()
			}()
		}
		wg.Wait()
		bitti()

		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		beklenen := []string{
			`zaman=2026-12-28T10:15:00+03:00 olay=baglanti-basladi cihaz="Örnek iPhone" cihazId=ab12 tur=ekran`,
			`zaman=2026-12-28T10:27:04+03:00 olay=baglanti-bitti cihaz="Örnek iPhone" cihazId=ab12 tur=ekran sure=12m4s`,
		}
		if len(satirlar) != len(beklenen) {
			t.Fatalf("satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
		}
		for i := range beklenen {
			if satirlar[i] != beklenen[i] {
				t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
			}
		}
	})

	t.Run("gun degisimini asan baglanti", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 23, 59, 50))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		bitti := k.BaglantiBasladi("c9", "Ayşe'nin iPhone'u", "terminal")
		saat.Ilerlet(25 * time.Second)
		bitti()

		dun := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		bugun := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-29.log"))

		if len(dun) != 1 || dun[0] != `zaman=2026-12-28T23:59:50+03:00 olay=baglanti-basladi cihaz="Ayşe'nin iPhone'u" cihazId=c9 tur=terminal` {
			t.Fatalf("ilk gün satırı yanlış: %v", dun)
		}
		if len(bugun) != 1 || bugun[0] != `zaman=2026-12-29T00:00:15+03:00 olay=baglanti-bitti cihaz="Ayşe'nin iPhone'u" cihazId=c9 tur=terminal sure=25s` {
			t.Fatalf("ertesi gün satırı yanlış: %v", bugun)
		}
	})

	t.Run("saat geri giderse sure sifir ve ozel tur suzulur", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 12, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		bitti := k.BaglantiBasladi("c2", "Telefon", "baska?bilet=gizli123&ekran=1")
		saat.Ilerlet(-3 * time.Minute)
		bitti()

		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		beklenen := []string{
			`zaman=2026-12-28T12:00:00+03:00 olay=baglanti-basladi cihaz=Telefon cihazId=c2 tur="baska?bilet=[gizli]&ekran=1"`,
			`zaman=2026-12-28T11:57:00+03:00 olay=baglanti-bitti cihaz=Telefon cihazId=c2 tur="baska?bilet=[gizli]&ekran=1" sure=0s`,
		}
		if len(satirlar) != len(beklenen) {
			t.Fatalf("satır sayısı %d, beklenen %d: %v", len(satirlar), len(beklenen), satirlar)
		}
		for i := range beklenen {
			if satirlar[i] != beklenen[i] {
				t.Errorf("satır %d\nbeklenen: %s\nalınan:   %s", i, beklenen[i], satirlar[i])
			}
		}
	})
}

func TestEszamanliYazim(t *testing.T) {
	t.Run("tum satirlar eksiksiz ve butun", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))

		k, err := Ac(klasor, SaatIle(saat.Simdi))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		const (
			goroutineSayisi = 24
			satirSayisi     = 40
		)
		var wg sync.WaitGroup
		for g := range goroutineSayisi {
			wg.Add(1)
			go func(no int) {
				defer wg.Done()
				for i := range satirSayisi {
					k.Yaz(OlayErisimAcildi, A("cihazId", fmt.Sprintf("g%02d-s%02d", no, i)), A("port", 7443))
				}
			}(g)
		}
		wg.Wait()

		satirlar := dosyaSatirlari(t, filepath.Join(klasor, "yaver-2026-12-28.log"))
		beklenenToplam := goroutineSayisi * satirSayisi
		if len(satirlar) != beklenenToplam {
			t.Fatalf("satır sayısı %d, beklenen %d", len(satirlar), beklenenToplam)
		}
		gorulen := make(map[string]bool, beklenenToplam)
		for _, s := range satirlar {
			if !strings.HasPrefix(s, "zaman=2026-12-28T10:00:00+03:00 olay=erisim-acildi cihazId=") || !strings.HasSuffix(s, " port=7443") {
				t.Fatalf("bozuk satır: %q", s)
			}
			gorulen[s] = true
		}
		if len(gorulen) != beklenenToplam {
			t.Fatalf("benzersiz satır sayısı %d, beklenen %d", len(gorulen), beklenenToplam)
		}
	})

	t.Run("farkli baglantilarin bitisi ve yazimlar ayni anda", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, 2048))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		var wg sync.WaitGroup
		for i := range 24 {
			bitti := k.BaglantiBasladi(fmt.Sprintf("c%02d", i), "Örnek iPhone", "ekran")
			wg.Add(2)
			go func() {
				defer wg.Done()
				bitti()
			}()
			go func() {
				defer wg.Done()
				k.Yaz(OlayYetkiReddi, A("neden", "kimlik"))
			}()
		}
		wg.Wait()

		for _, s := range strings.Split(strings.TrimSuffix(string(klasorBaytlariniOku(t, klasor)), "\n"), "\n") {
			if strings.Count(s, "zaman=") != 1 || !strings.HasPrefix(s, "zaman=2026-12-28T10:00:00+03:00 olay=") {
				t.Fatalf("bozuk satır: %q", s)
			}
		}
	})

	t.Run("kucuk sinirla dondurme sirasinda eszamanli yazim", func(t *testing.T) {
		klasor := t.TempDir()
		saat := yeniSahteSaat(trtZamani(2026, 12, 28, 10, 0, 0))
		const sinir int64 = 2048

		k, err := Ac(klasor, SaatIle(saat.Simdi), SinirlarIle(7, sinir))
		if err != nil {
			t.Fatalf("Ac hata verdi: %v", err)
		}
		defer func() { _ = k.Kapat() }()

		var wg sync.WaitGroup
		for g := range 24 {
			wg.Add(1)
			go func(no int) {
				defer wg.Done()
				for i := range 50 {
					k.Yaz(OlayBaglantiBasladi, A("cihaz", "Örnek iPhone"), A("cihazId", fmt.Sprintf("c%02d-%02d", no, i)), A("tur", "ekran"))
				}
			}(g)
		}
		wg.Wait()

		if toplam := klasorToplamBayti(t, klasor); toplam > sinir {
			t.Fatalf("klasör toplamı sınırı aştı: %d > %d", toplam, sinir)
		}
		dosyalar, _, err := kayitDosyalariniListele(klasor)
		if err != nil {
			t.Fatalf("dosyalar listelenemedi: %v", err)
		}
		if len(dosyalar) == 0 {
			t.Fatalf("hiç kayıt dosyası kalmadı")
		}
		for _, d := range dosyalar {
			for _, s := range dosyaSatirlari(t, d.yol) {
				if !strings.HasPrefix(s, `zaman=2026-12-28T10:00:00+03:00 olay=baglanti-basladi cihaz="Örnek iPhone" cihazId=`) || !strings.HasSuffix(s, " tur=ekran") {
					t.Fatalf("döndürme sırasında bozuk satır (%s): %q", d.ad, s)
				}
			}
		}
	})
}

func TestVarsayilanKlasor(t *testing.T) {
	yol, err := VarsayilanKlasor()
	if err != nil {
		t.Fatalf("VarsayilanKlasor hata verdi: %v", err)
	}
	ek := filepath.Join("Library", "Logs", "Yaver")
	if !strings.HasSuffix(yol, ek) {
		t.Fatalf("beklenen son ek %q, alınan %q", ek, yol)
	}
}
