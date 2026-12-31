package gecis

import (
	"testing"
	"time"
)

func TestSuresiDoldu(t *testing.T) {
	temel := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	tekduzeTemel := time.Now()

	ornekler := []struct {
		ad        string
		baslangic time.Time
		simdi     time.Time
		sure      time.Duration
		beklenen  bool
	}{
		{
			ad:        "geri giden saat 1ns",
			baslangic: temel,
			simdi:     temel.Add(-time.Nanosecond),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "geri giden saat 1dk",
			baslangic: temel,
			simdi:     temel.Add(-time.Minute),
			sure:      30 * time.Second,
			beklenen:  true,
		},
		{
			ad:        "ayni an 0 fark",
			baslangic: temel,
			simdi:     temel,
			sure:      2 * time.Minute,
			beklenen:  false,
		},
		{
			ad:        "2dk sinirindan 1ns once",
			baslangic: temel,
			simdi:     temel.Add(2*time.Minute - time.Nanosecond),
			sure:      2 * time.Minute,
			beklenen:  false,
		},
		{
			ad:        "tam 2dk siniri",
			baslangic: temel,
			simdi:     temel.Add(2 * time.Minute),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "2dk sonrasi",
			baslangic: temel,
			simdi:     temel.Add(2*time.Minute + time.Nanosecond),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "30sn sinirindan 1ns once",
			baslangic: temel,
			simdi:     temel.Add(30*time.Second - time.Nanosecond),
			sure:      30 * time.Second,
			beklenen:  false,
		},
		{
			ad:        "tam 30sn siniri",
			baslangic: temel,
			simdi:     temel.Add(30 * time.Second),
			sure:      30 * time.Second,
			beklenen:  true,
		},
		{
			ad:        "tekduze saatle geri gidis",
			baslangic: tekduzeTemel,
			simdi:     tekduzeTemel.Add(-time.Nanosecond),
			sure:      time.Minute,
			beklenen:  true,
		},
		{
			ad:        "tekduze saatle sinirdan 1ns once",
			baslangic: tekduzeTemel,
			simdi:     tekduzeTemel.Add(time.Minute - time.Nanosecond),
			sure:      time.Minute,
			beklenen:  false,
		},
		{
			ad:        "tekduze saatle tam sinir",
			baslangic: tekduzeTemel,
			simdi:     tekduzeTemel.Add(time.Minute),
			sure:      time.Minute,
			beklenen:  true,
		},
		{
			ad:        "uykuda tekduze saat durur duvar saati ilerler",
			baslangic: tekduzeTemel,
			simdi:     saatleriAyir(t, tekduzeTemel, time.Second, time.Hour),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "duvar saati geri alinir tekduze saat dolar",
			baslangic: tekduzeTemel,
			simdi:     saatleriAyir(t, tekduzeTemel, 3*time.Minute, time.Second),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "duvar saati baslangictan geriye alinir",
			baslangic: tekduzeTemel,
			simdi:     saatleriAyir(t, tekduzeTemel, time.Second, -time.Hour),
			sure:      2 * time.Minute,
			beklenen:  true,
		},
		{
			ad:        "saatler azicik ayri ikisi de sure icinde",
			baslangic: tekduzeTemel,
			simdi:     saatleriAyir(t, tekduzeTemel, time.Minute, 61*time.Second),
			sure:      2 * time.Minute,
			beklenen:  false,
		},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			if alinan := suresiDoldu(o.baslangic, o.simdi, o.sure); alinan != o.beklenen {
				t.Fatalf("beklenen %v, alınan %v", o.beklenen, alinan)
			}
		})
	}
}

func TestBildirimIcindenDefterYontemleriKilitlenmez(t *testing.T) {
	var d *Defter
	bildirimSayisi := 0
	d = Yeni(BildirimIle(func() {
		bildirimSayisi++
		_ = d.Baglantilar()
		_ = d.BagliSayisi()
	}))
	kilitlenmedenCalistir(t, "bildirim içinden defter çağrıları", func() {
		for range 2 {
			birak, err := d.BaglantiEkle("telefon", d.SimdikiKusak(), TurEkran, func(KesmeNedeni) {})
			if err != nil {
				t.Errorf("BaglantiEkle hata verdi: %v", err)
				return
			}
			defer birak()
		}
		d.Kes("telefon")
	})
	// İki ekleme ve tek kesme; kesilmiş bağlantının birak'ı bir şey değiştirmez.
	if bildirimSayisi != 3 {
		t.Fatalf("3 bildirim bekleniyordu, alınan %d", bildirimSayisi)
	}
}
