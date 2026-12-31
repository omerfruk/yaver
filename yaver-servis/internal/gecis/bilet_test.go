package gecis

import (
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBiletYasamDongusu(t *testing.T) {
	t.Run("tek kullanimlik ve sure siniri", func(t *testing.T) {
		o := yeniTestOrtami()
		c := "telefon"

		b1, err := o.defter.BiletVer(c, TurEkran)
		if err != nil {
			t.Fatalf("BiletVer hata verdi: %v", err)
		}
		o.saat.Ilerlet(30*time.Second - time.Nanosecond)
		cihaz, _, ok := o.defter.BiletKullan(b1, TurEkran)
		if !ok || cihaz != c {
			t.Fatalf("30sn-1ns bilet geçerli olmalıydı: ok=%v cihaz=%q", ok, cihaz)
		}
		// İkinci kullanım false dönmeli.
		if _, _, ok := o.defter.BiletKullan(b1, TurEkran); ok {
			t.Fatalf("bilet ikinci kez geçerli olmamalıydı")
		}

		// Tam 30 saniyede süresi dolmuş olur ve deneme bileti siler.
		b2, err := o.defter.BiletVer(c, TurTerminal)
		if err != nil {
			t.Fatalf("BiletVer 2 hata verdi: %v", err)
		}
		o.saat.Ilerlet(30 * time.Second)
		if _, _, ok := o.defter.BiletKullan(b2, TurTerminal); ok {
			t.Fatalf("tam 30sn'de bilet geçersiz olmalıydı")
		}
		o.defter.kilit.Lock()
		kalan := len(o.defter.biletler)
		o.defter.kilit.Unlock()
		if kalan != 0 {
			t.Fatalf("süresi geçmiş kullanım bileti silmeliydi, kalan: %d", kalan)
		}
	})

	t.Run("yanlis tur ve bilinmeyen tur bileti tuketir", func(t *testing.T) {
		o := yeniTestOrtami()
		c := "telefon"

		b1, err := o.defter.BiletVer(c, TurEkran)
		if err != nil {
			t.Fatalf("BiletVer hata verdi: %v", err)
		}
		if _, _, ok := o.defter.BiletKullan(b1, TurTerminal); ok {
			t.Fatalf("yanlış türle bilet geçmemeliydi")
		}
		if _, _, ok := o.defter.BiletKullan(b1, TurEkran); ok {
			t.Fatalf("yanlış tür denemesi sonrası bilet silinmiş olmalıydı")
		}

		b2, err := o.defter.BiletVer(c, TurEkran)
		if err != nil {
			t.Fatalf("BiletVer 2 hata verdi: %v", err)
		}
		if _, _, ok := o.defter.BiletKullan(b2, Tur("bilinmeyen")); ok {
			t.Fatalf("bilinmeyen türle bilet geçmemeliydi")
		}
		if _, _, ok := o.defter.BiletKullan(b2, TurEkran); ok {
			t.Fatalf("bilinmeyen tür denemesi sonrası bilet silinmiş olmalıydı")
		}
	})

	t.Run("BiletVer hatalari", func(t *testing.T) {
		o := yeniTestOrtami(RastgeleIle(hataliRastgele{io.ErrUnexpectedEOF}))
		if _, err := o.defter.BiletVer("telefon", Tur("baska")); !errors.Is(err, ErrTurGecersiz) {
			t.Fatalf("ErrTurGecersiz bekleniyordu, alınan: %v", err)
		}
		if _, err := o.defter.BiletVer("", TurEkran); !errors.Is(err, ErrCihazBos) {
			t.Fatalf("ErrCihazBos bekleniyordu, alınan: %v", err)
		}
		if bilet, err := o.defter.BiletVer("telefon", TurEkran); !errors.Is(err, io.ErrUnexpectedEOF) || bilet != "" {
			t.Fatalf("rastgelelik hatasında bilet verilmemeliydi: %q %v", bilet, err)
		}
	})

	t.Run("bozuk bilet", func(t *testing.T) {
		o := yeniTestOrtami()
		b := o.biletAl(t, "telefon", TurEkran)
		for _, bozuk := range []string{"", "a", b[:len(b)-1], b + "A", b[:10] + "\n" + b[11:], strings.Repeat("A", 43)} {
			if _, _, ok := o.defter.BiletKullan(bozuk, TurEkran); ok {
				t.Fatalf("%q geçmemeliydi", bozuk)
			}
		}
		if _, _, ok := o.defter.BiletKullan(b, TurEkran); !ok {
			t.Fatal("bozuk denemeler asıl bileti harcamamalıydı")
		}
	})
}

func TestBiletSiniriVeSupurme(t *testing.T) {
	t.Run("17. bilette en eski duser diger cihaz etkilenmez", func(t *testing.T) {
		o := yeniTestOrtami()
		c1 := "birinci"
		c2 := "ikinci"

		digerBilet, err := o.defter.BiletVer(c2, TurTerminal)
		if err != nil {
			t.Fatalf("c2 BiletVer hata verdi: %v", err)
		}

		// Aynı saatte 17 bilet: sıra numarasıyla ilki düşmeli, 2..17 geçerli olmalı.
		biletler := make([]string, 17)
		for i := range 17 {
			b, err := o.defter.BiletVer(c1, TurEkran)
			if err != nil {
				t.Fatalf("%d. BiletVer hata verdi: %v", i+1, err)
			}
			biletler[i] = b
		}

		if _, _, ok := o.defter.BiletKullan(biletler[0], TurEkran); ok {
			t.Fatalf("en eski 1. bilet düşmüş olmalıydı")
		}
		for i := 1; i < 17; i++ {
			if _, _, ok := o.defter.BiletKullan(biletler[i], TurEkran); !ok {
				t.Fatalf("%d. bilet geçerli olmalıydı", i+1)
			}
		}
		if _, _, ok := o.defter.BiletKullan(digerBilet, TurTerminal); !ok {
			t.Fatalf("başka cihazın bileti sınırdan etkilenmemeliydi")
		}

		// Farklı zaman damgalarında da en eski zamanlı bilet düşer.
		zamansal := make([]string, 17)
		for i := range 17 {
			o.saat.Ilerlet(time.Second)
			b, err := o.defter.BiletVer(c1, TurEkran)
			if err != nil {
				t.Fatalf("zamansal %d. BiletVer hata verdi: %v", i+1, err)
			}
			zamansal[i] = b
		}
		if _, _, ok := o.defter.BiletKullan(zamansal[0], TurEkran); ok {
			t.Fatalf("zamansal en eski bilet düşmüş olmalıydı")
		}
		for i := 1; i < 17; i++ {
			if _, _, ok := o.defter.BiletKullan(zamansal[i], TurEkran); !ok {
				t.Fatalf("zamansal %d. bilet geçerli olmalıydı", i+1)
			}
		}
	})

	t.Run("suresi gecen biletler her BiletVer cagrisinda supurulur", func(t *testing.T) {
		o := yeniTestOrtami()
		c1 := "birinci"
		c2 := "ikinci"

		for range 10 {
			if _, err := o.defter.BiletVer(c1, TurEkran); err != nil {
				t.Fatalf("BiletVer hata verdi: %v", err)
			}
		}
		o.saat.Ilerlet(30 * time.Second)

		// Yeni bilet başka cihaz için verilse bile süresi geçen bütün biletler süpürülür.
		if _, err := o.defter.BiletVer(c2, TurTerminal); err != nil {
			t.Fatalf("BiletVer c2 hata verdi: %v", err)
		}
		o.defter.kilit.Lock()
		haritaBoyu := len(o.defter.biletler)
		o.defter.kilit.Unlock()
		if haritaBoyu != 1 {
			t.Fatalf("süpürme sonrası yalnızca 1 bilet kalmalıydı, alınan: %d", haritaBoyu)
		}
	})
}

func TestEszamanliAyniBiletTekBasari(t *testing.T) {
	o := yeniTestOrtami()
	c := "telefon"
	bilet, err := o.defter.BiletVer(c, TurTerminal)
	if err != nil {
		t.Fatalf("BiletVer hata verdi: %v", err)
	}

	const istekSayisi = 24
	basla := make(chan struct{})
	var basari atomic.Int32
	var wg sync.WaitGroup

	for range istekSayisi {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-basla
			if _, _, ok := o.defter.BiletKullan(bilet, TurTerminal); ok {
				basari.Add(1)
			}
		}()
	}

	close(basla)
	wg.Wait()

	if basari.Load() != 1 {
		t.Fatalf("aynı bilet tam olarak 1 kez kullanılmalıydı, alınan: %d", basari.Load())
	}
}

// Dosya bileti yalnızca verildiği adı, yalnızca bir kez açar; bağlantı biletiyle birbirinin
// yerine geçmez.
func TestDosyaBileti(t *testing.T) {
	o := yeniTestOrtami()
	c := "telefon"
	ver := func(ad string) string {
		t.Helper()
		b, err := o.defter.DosyaBiletiVer(c, ad)
		if err != nil {
			t.Fatalf("DosyaBiletiVer hata verdi: %v", err)
		}
		return b
	}

	b := ver("rapor.pdf")
	if cihaz, _, ok := o.defter.DosyaBiletiKullan(b, "rapor.pdf"); !ok || cihaz != c {
		t.Fatalf("bilet kendi adıyla geçmeliydi: ok=%v cihaz=%q", ok, cihaz)
	}
	if _, _, ok := o.defter.DosyaBiletiKullan(b, "rapor.pdf"); ok {
		t.Fatal("dosya bileti ikinci kez geçmemeliydi")
	}

	b = ver("rapor.pdf")
	if _, _, ok := o.defter.DosyaBiletiKullan(b, "gizli.pdf"); ok {
		t.Fatal("bilet başka bir dosya adıyla geçmemeliydi")
	}
	if _, _, ok := o.defter.DosyaBiletiKullan(b, "rapor.pdf"); ok {
		t.Fatal("başka adla denenen bilet silinmiş olmalıydı")
	}

	// Ad bayt bayt karşılaştırılır: büyük harf ve boşluk farkı başka dosyadır.
	for _, yakin := range []string{"Rapor.pdf", "rapor.pdf ", "rapor.pd", ""} {
		if _, _, ok := o.defter.DosyaBiletiKullan(ver("rapor.pdf"), yakin); ok {
			t.Fatalf("bilet %q adıyla geçmemeliydi", yakin)
		}
	}

	if _, _, ok := o.defter.BiletKullan(ver("rapor.pdf"), TurEkran); ok {
		t.Fatal("dosya bileti ekran bağlantısı açmamalıydı")
	}
	if _, _, ok := o.defter.BiletKullan(ver("rapor.pdf"), TurDosya); ok {
		t.Fatal("dosya bileti adsız kullanılamamalıydı")
	}
	for _, tur := range []Tur{TurEkran, TurTerminal} {
		baglanti, err := o.defter.BiletVer(c, tur)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := o.defter.DosyaBiletiKullan(baglanti, "rapor.pdf"); ok {
			t.Fatalf("%s bileti dosya indirmemeliydi", tur)
		}
	}

	if _, err := o.defter.BiletVer(c, TurDosya); !errors.Is(err, ErrTurGecersiz) {
		t.Fatalf("hedefsiz dosya bileti verilmemeliydi: %v", err)
	}
	if _, err := o.defter.DosyaBiletiVer(c, ""); !errors.Is(err, ErrTurGecersiz) {
		t.Fatalf("boş adla dosya bileti verilmemeliydi: %v", err)
	}
	if _, err := o.defter.DosyaBiletiVer("", "rapor.pdf"); !errors.Is(err, ErrCihazBos) {
		t.Fatalf("ErrCihazBos bekleniyordu: %v", err)
	}
	if _, err := o.defter.BaglantiEkle(c, 0, TurDosya, func(KesmeNedeni) {}); !errors.Is(err, ErrTurGecersiz) {
		t.Fatalf("dosya bir bağlantı türü olmamalıydı: %v", err)
	}

	b = ver("rapor.pdf")
	o.saat.Ilerlet(30 * time.Second)
	if _, _, ok := o.defter.DosyaBiletiKullan(b, "rapor.pdf"); ok {
		t.Fatal("süresi dolan dosya bileti geçmemeliydi")
	}
}
