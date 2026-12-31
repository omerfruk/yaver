package gecis

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBaglantiEkleListeleVeBirak(t *testing.T) {
	o := yeniTestOrtami()
	if bos := o.defter.Baglantilar(); bos == nil || len(bos) != 0 || o.defter.BagliSayisi() != 0 {
		t.Fatalf("yeni defter boş olmalıydı: %#v", bos)
	}

	bosKapat := func(KesmeNedeni) {}
	for _, orn := range []struct {
		cihazID string
		tur     Tur
		kapat   func(KesmeNedeni)
		neden   error // nil ise herhangi bir hata
	}{
		{"telefon", "gecersiz", bosKapat, ErrTurGecersiz},
		{"", TurEkran, bosKapat, ErrCihazBos},
		{"telefon", TurEkran, nil, nil},
	} {
		birak, err := o.defter.BaglantiEkle(orn.cihazID, 0, orn.tur, orn.kapat)
		if err == nil || birak != nil || orn.neden != nil && !errors.Is(err, orn.neden) {
			t.Fatalf("%q %q reddedilmeliydi (%v): birak=%v err=%v", orn.cihazID, orn.tur, orn.neden, birak != nil, err)
		}
	}
	if n := o.bildirim.Load(); n != 0 {
		t.Fatalf("reddedilen bağlantı bildirilmemeliydi: %d", n)
	}

	var kapatildi atomic.Int32
	t1 := o.saat.Simdi()
	birak1 := o.bagla(t, "telefon", TurEkran, func(KesmeNedeni) { kapatildi.Add(1) })
	o.saat.Ilerlet(10 * time.Second)
	birak2 := o.bagla(t, "tablet", TurTerminal, bosKapat)

	liste := o.defter.Baglantilar()
	beklenen := []Baglanti{
		{CihazID: "telefon", Tur: TurEkran, Baslangic: t1},
		{CihazID: "tablet", Tur: TurTerminal, Baslangic: t1.Add(10 * time.Second)},
	}
	if !slices.Equal(liste, beklenen) || o.defter.BagliSayisi() != 2 {
		t.Fatalf("bağlantılar ekleniş sırasıyla durmalıydı: %+v", liste)
	}
	liste[0].CihazID = "değişti"
	if o.defter.Baglantilar()[0].CihazID != "telefon" {
		t.Fatal("dönen liste bağımsız bir kopya olmalıydı")
	}

	// Aynı birak'ın eşzamanlı çağrıları tek değişikliktir ve kapat'ı çağırmaz.
	o.bildirim.Store(0)
	var bekle sync.WaitGroup
	for range 16 {
		bekle.Go(birak1)
	}
	bekle.Wait()
	if n := o.bildirim.Load(); n != 1 || o.defter.BagliSayisi() != 1 {
		t.Fatalf("birak tek bildirim üretmeliydi: %d, kalan %d", n, o.defter.BagliSayisi())
	}
	o.defter.Kes("telefon")
	birak2()
	if kapatildi.Load() != 0 || o.defter.BagliSayisi() != 0 {
		t.Fatalf("bırakılan bağlantı bir daha kapatılmamalıydı: %d, kalan %d", kapatildi.Load(), o.defter.BagliSayisi())
	}
}

// Köprü nedeni telefona iletir: kesilen telefon beklemede kalır, erişim kapanınca vazgeçer.
func TestKesmeNedenleri(t *testing.T) {
	cihazlar := []string{"bir", "iki"}
	for _, orn := range []struct {
		ad      string
		kes     func(d *Defter) int
		neden   KesmeNedeni
		kesilen int
	}{
		{"tek cihaz", func(d *Defter) int { return d.Kes("bir") }, KesmeKullanici, 1},
		{"butun cihazlar", func(d *Defter) int { return d.Kes("") }, KesmeKullanici, 2},
		{"erisim", func(d *Defter) int { d.HepsiniKes(); return 2 }, KesmeErisimBitti, 2},
	} {
		t.Run(orn.ad, func(t *testing.T) {
			o := yeniTestOrtami()
			biletler := make([]string, len(cihazlar))
			nedenler := make([][]KesmeNedeni, len(cihazlar))
			for i, id := range cihazlar {
				biletler[i] = o.biletAl(t, id, TurTerminal)
				o.bagla(t, id, TurTerminal, func(n KesmeNedeni) { nedenler[i] = append(nedenler[i], n) })
			}
			o.bildirim.Store(0)

			if kesilen := orn.kes(o.defter); kesilen != orn.kesilen {
				t.Fatalf("%d bağlantı kesilmeliydi: %d", orn.kesilen, kesilen)
			}
			for i := range cihazlar {
				kesildi := i < orn.kesilen
				if kesildi && !slices.Equal(nedenler[i], []KesmeNedeni{orn.neden}) || !kesildi && len(nedenler[i]) != 0 {
					t.Errorf("%d. bağlantının nedenleri yanlış: %v", i+1, nedenler[i])
				}
				if _, _, gecer := o.defter.BiletKullan(biletler[i], TurTerminal); gecer == kesildi {
					t.Errorf("%d. telefonun bekleyen bileti: geçti %v", i+1, gecer)
				}
			}
			if n := o.defter.BagliSayisi(); n != len(cihazlar)-orn.kesilen {
				t.Errorf("defterde kalan bağlantı sayısı yanlış: %d", n)
			}
			if n := o.bildirim.Load(); n != 1 {
				t.Errorf("bir kesme bir kez bildirilmeliydi: %d", n)
			}

			// Kesilecek bir şey kalmayınca değişen de yoktur.
			o.bildirim.Store(0)
			if orn.kes(o.defter); o.bildirim.Load() != 0 {
				t.Error("değişmeyen liste bildirilmemeliydi")
			}
			// Kesilen telefon yeni biletle geri gelebilir.
			_, kusak, gecer := o.defter.BiletKullan(o.biletAl(t, "bir", TurEkran), TurEkran)
			if !gecer {
				t.Fatal("kesilen telefon yeni bilet alabilmeliydi")
			}
			if _, err := o.defter.BaglantiEkle("bir", kusak, TurEkran, func(KesmeNedeni) {}); err != nil {
				t.Fatalf("kesilen telefon yeniden bağlanabilmeliydi: %v", err)
			}
		})
	}
}

// Bileti harcanmış ama deftere daha işlenmemiş bağlantıyı kesme göremez; kuşağı eskimiştir.
func TestBiletIleBaglantiArasindaKesme(t *testing.T) {
	for _, orn := range []struct {
		ad    string
		kes   func(d *Defter)
		neden error // nil ise bağlantı kabul edilir
	}{
		{"kendisi", func(d *Defter) { d.Kes("telefon") }, ErrKesildi},
		{"herkes", func(d *Defter) { d.Kes("") }, ErrKesildi},
		{"erisim", func(d *Defter) { d.HepsiniKes() }, ErrErisimBitti},
		{"baskasi", func(d *Defter) { d.Kes("tablet") }, nil},
	} {
		t.Run(orn.ad, func(t *testing.T) {
			o := yeniTestOrtami()
			cihaz, kusak, gecer := o.defter.BiletKullan(o.biletAl(t, "telefon", TurTerminal), TurTerminal)
			if !gecer || cihaz != "telefon" {
				t.Fatalf("bilet geçmeliydi: %q", cihaz)
			}
			orn.kes(o.defter)
			if gecerli := o.defter.KusakGecerli(cihaz, kusak); gecerli != (orn.neden == nil) {
				t.Errorf("süren dosya aktarımının izni yanlış: %v", gecerli)
			}
			birak, err := o.defter.BaglantiEkle(cihaz, kusak, TurTerminal, func(KesmeNedeni) {})
			if !errors.Is(err, orn.neden) || (birak != nil) != (orn.neden == nil) {
				t.Fatalf("%v bekleniyordu: %v", orn.neden, err)
			}
		})
	}
}

func TestKapatIcindenDefterCagrilinca(t *testing.T) {
	for ad, kes := range map[string]func(*Defter){
		"Kes":        func(d *Defter) { d.Kes("telefon") },
		"HepsiniKes": (*Defter).HepsiniKes,
	} {
		t.Run(ad, func(t *testing.T) {
			o := yeniTestOrtami()
			var kapatildi atomic.Int32
			var birak func()
			birak = o.bagla(t, "telefon", TurEkran, func(KesmeNedeni) {
				birak()
				_ = o.defter.Baglantilar()
				_ = o.defter.BagliSayisi()
				kapatildi.Add(1)
			})
			kilitlenmedenCalistir(t, ad, func() { kes(o.defter) })
			if kapatildi.Load() != 1 {
				t.Fatalf("kapat tam bir kez çağrılmalıydı: %d", kapatildi.Load())
			}
		})
	}
}

// Bağlantı kaydedilirken telefon kesilirse iki sonuç vardır: ya kayıt reddedilir ya da kabul
// edilen bağlantı kesilir. Arada kalan bağlantı, kesildi sanılan telefonun açık kabuğu demektir.
func TestEszamanliKesmeVeBaglantiEkleAcikBaglantiBirakmaz(t *testing.T) {
	o := yeniTestOrtami()
	const turSayisi, istekSayisi = 40, 8

	for tur := range turSayisi {
		var kapatSayilari [istekSayisi]atomic.Int32
		var kabul [istekSayisi]bool
		kusak := o.defter.SimdikiKusak()

		basla := make(chan struct{})
		var bekle sync.WaitGroup
		for i := range istekSayisi {
			bekle.Go(func() {
				<-basla
				_, err := o.defter.BaglantiEkle("telefon", kusak, TurTerminal, func(KesmeNedeni) { kapatSayilari[i].Add(1) })
				if err != nil && !errors.Is(err, ErrKesildi) && !errors.Is(err, ErrErisimBitti) {
					t.Errorf("beklenmeyen hata: %v", err)
				}
				kabul[i] = err == nil
			})
		}
		// Aynı bağlantıyı iki kesme birden görse de kapat bir kez çağrılmalı.
		bekle.Go(func() { <-basla; o.defter.Kes("telefon") })
		bekle.Go(func() { <-basla; o.defter.HepsiniKes() })
		close(basla)
		bekle.Wait()

		if n := o.defter.BagliSayisi(); n != 0 {
			t.Fatalf("%d. turda kesilen telefonun %d bağlantısı açık kaldı", tur+1, n)
		}
		for i := range istekSayisi {
			beklenen := int32(0)
			if kabul[i] {
				beklenen = 1
			}
			if n := kapatSayilari[i].Load(); n != beklenen {
				t.Fatalf("%d. turda kabul=%v bağlantının kapat'ı %d kez çağrıldı", tur+1, kabul[i], n)
			}
		}
	}
}

func TestParalelKapatmaTakilanBaglantiyiBeklemez(t *testing.T) {
	o := yeniTestOrtami()
	engel := make(chan struct{})
	ikinci := make(chan struct{})
	o.bagla(t, "telefon", TurEkran, func(KesmeNedeni) { <-engel })
	o.bagla(t, "telefon", TurTerminal, func(KesmeNedeni) { close(ikinci) })

	bitti := make(chan struct{})
	go func() {
		defer close(bitti)
		o.defter.Kes("telefon")
	}()

	// İlk kapat takılıyken ikincisi beklemeden çalışmış olmalıdır.
	select {
	case <-ikinci:
	case <-time.After(5 * time.Second):
		t.Error("birinci kapat takılıyken ikinci kapat çağrılmadı")
	}
	close(engel)
	select {
	case <-bitti:
	case <-time.After(5 * time.Second):
		t.Fatal("engel kalktıktan sonra tamamlanmadı")
	}
}
