package denetim

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/tailnet"
)

var _ TailscaleDurumu = (*tailnet.Istemci)(nil)

type sahteTailscale func(ctx context.Context) (tailnet.Durum, error)

func (s sahteTailscale) Durum(ctx context.Context) (tailnet.Durum, error) { return s(ctx) }

var saglamTailscale = tailnet.Durum{Hal: tailnet.HalCalisiyor, HTTPSAcik: true}

// kimlikler, uygulamanın satırları eşlediği sabit sıradır.
var kimlikler = []string{"tailscale", "tailscale-giris", "https", "ekran-paylasma", "uzaktan-oturum", "tmux"}

func saglam() Bagimliliklar { return durumla(saglamTailscale, nil) }

func durumla(d tailnet.Durum, err error) Bagimliliklar {
	return Bagimliliklar{
		Tailscale: sahteTailscale(func(context.Context) (tailnet.Durum, error) { return d, err }),
		KapiAcik:  func(context.Context, int) (bool, error) { return true, nil },
		TmuxVar:   func() bool { return true },
	}
}

func durumlar(maddeler []Madde) []Durum {
	var d []Durum
	for _, m := range maddeler {
		d = append(d, m.Durum)
	}
	return d
}

// kurallar, senaryodan bağımsız olarak her sonuçta geçerli olanları denetler.
func kurallar(t *testing.T, maddeler []Madde) {
	t.Helper()
	if len(maddeler) != len(kimlikler) {
		t.Fatalf("her madde her zaman dönmeli: %d madde", len(maddeler))
	}
	for i, m := range maddeler {
		if m.ID != kimlikler[i] {
			t.Errorf("%d. madde %q olmalıydı: %q", i, kimlikler[i], m.ID)
		}
		if zorunlu := i < 3; m.Zorunlu != zorunlu {
			t.Errorf("%s: zorunlu=%v beklenmiyordu", m.ID, m.Zorunlu)
		}
		if m.Durum == DurumEksik && !m.Zorunlu || m.Durum == DurumIstegeBagli && m.Zorunlu {
			t.Errorf("%s: %q durumu zorunlu=%v ile çelişiyor", m.ID, m.Durum, m.Zorunlu)
		}

		eksik := m.Durum == DurumEksik || m.Durum == DurumIstegeBagli
		if eylemli := eksik && m.ID != "tmux"; (m.Eylem != nil) != eylemli {
			t.Errorf("%s (%s): eylem beklenenden farklı: %+v", m.ID, m.Durum, m.Eylem)
		}
		metinler := []string{m.Baslik, m.Aciklama}
		if e := m.Eylem; e != nil {
			metinler = append(metinler, e.Baslik)
			if (e.Tur == EylemAdres) != (e.Adres != "") {
				t.Errorf("%s: adres yalnızca %q türünde dolu olmalı: %+v", m.ID, EylemAdres, e)
			}
		}
		for _, metin := range metinler {
			if metin == "" || strings.ContainsAny(metin, "'\"!") || strings.Contains(metin, "Ekran Paylaşımı") {
				t.Errorf("%s: metin tasarımdaki dile uymuyor: %q", m.ID, metin)
			}
		}
	}
}

func TestMaddelerinDurumlari(t *testing.T) {
	const (
		tm = DurumTamam
		ek = DurumEksik
		is = DurumIstegeBagli
		bl = DurumBilinmiyor
	)
	tailscale := func(d tailnet.Durum) func(*Bagimliliklar) {
		return func(b *Bagimliliklar) { b.Tailscale = durumla(d, nil).Tailscale }
	}
	yalnizKapi := func(acik int) func(*Bagimliliklar) {
		return func(b *Bagimliliklar) {
			b.KapiAcik = func(_ context.Context, kapi int) (bool, error) { return kapi == acik, nil }
		}
	}

	senaryolar := []struct {
		ad       string
		boz      func(*Bagimliliklar)
		beklenen []Durum
		eylemler map[string]Eylem // başlıksız; yalnızca tür ve adres karşılaştırılır
		iceren   map[string][]string
		hazir    bool
	}{
		{
			ad:       "hepsi tamam",
			boz:      func(*Bagimliliklar) {},
			beklenen: []Durum{tm, tm, tm, tm, tm, tm},
			hazir:    true,
		},
		{
			ad:       "CLI yok",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalCLIYok}),
			beklenen: []Durum{ek, bl, bl, tm, tm, tm},
			eylemler: map[string]Eylem{"tailscale": {Tur: "adres", Adres: "https://tailscale.com/download"}},
			iceren:   map[string][]string{"tailscale-giris": {"Önce Tailscale’i kur."}, "https": {"Önce Tailscale’i kur."}},
		},
		{
			// Kapalıyken okunan etiket ve sertifika bilgisi eskidir; önce Tailscale açılmalı.
			ad:       "kapalı",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalKapali, Etiketli: true, HTTPSAcik: true}),
			beklenen: []Durum{tm, ek, bl, tm, tm, tm},
			eylemler: map[string]Eylem{"tailscale-giris": {Tur: "tailscale-ac"}},
			iceren:   map[string][]string{"tailscale-giris": {"Tailscale kapalı", "Tailscale’i açıp"}, "https": {"Önce Tailscale’i aç"}},
		},
		{
			ad:       "oturum açık değil",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalGirisYok}),
			beklenen: []Durum{tm, ek, bl, tm, tm, tm},
			eylemler: map[string]Eylem{"tailscale-giris": {Tur: "tailscale-ac"}},
			iceren:   map[string][]string{"tailscale-giris": {"oturum açık değil", "aynı hesapla oturum aç"}},
		},
		{
			ad:       "Tailscale açılıyor",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalBilinmiyor}),
			beklenen: []Durum{tm, bl, bl, tm, tm, tm},
			iceren:   map[string][]string{"tailscale-giris": {"henüz hazır değil"}},
		},
		{
			ad:       "etiketli",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalCalisiyor, HTTPSAcik: true, Etiketli: true}),
			beklenen: []Durum{tm, ek, tm, tm, tm, tm},
			eylemler: map[string]Eylem{"tailscale-giris": {Tur: "tailscale-ac"}},
			iceren:   map[string][]string{"tailscale-giris": {"etikete bağlı", "uzaktan erişim açılamaz", "kendi hesabınla yeniden aç"}},
		},
		{
			ad:       "HTTPS kapalı",
			boz:      tailscale(tailnet.Durum{Hal: tailnet.HalCalisiyor}),
			beklenen: []Durum{tm, tm, ek, tm, tm, tm},
			eylemler: map[string]Eylem{"https": {Tur: "adres", Adres: "https://console.tailscale.com/admin/dns"}},
			iceren:   map[string][]string{"https": {"“HTTPS Certificates”", "“Enable HTTPS”", "herkese açık bir kayda geçer"}},
		},
		{
			ad: "Tailscale okunamadı",
			boz: func(b *Bagimliliklar) {
				// Hatayla gelen değer kullanılmamalı.
				b.Tailscale = durumla(saglamTailscale, errors.New("okunamadı")).Tailscale
			},
			beklenen: []Durum{bl, bl, bl, tm, tm, tm},
		},
		{
			ad:       "Ekran Paylaşma kapalı",
			boz:      yalnizKapi(22),
			beklenen: []Durum{tm, tm, tm, is, tm, tm},
			eylemler: map[string]Eylem{"ekran-paylasma": {Tur: "adres", Adres: "x-apple.systempreferences:com.apple.Sharing-Settings.extension"}},
			iceren:   map[string][]string{"ekran-paylasma": {"telefonundan görmek için gerekir", "Sistem Ayarları > Genel > Paylaşma"}},
			hazir:    true,
		},
		{
			ad:       "Uzaktan Oturum Açma kapalı",
			boz:      yalnizKapi(5900),
			beklenen: []Durum{tm, tm, tm, tm, is, tm},
			eylemler: map[string]Eylem{"uzaktan-oturum": {Tur: "adres", Adres: "x-apple.systempreferences:com.apple.Sharing-Settings.extension"}},
			iceren:   map[string][]string{"uzaktan-oturum": {"başka bir Mac’ten", "telefondaki terminal için gerekmez", "Sistem Ayarları > Genel > Paylaşma"}},
			hazir:    true,
		},
		{
			ad: "kapılar okunamadı",
			boz: func(b *Bagimliliklar) {
				b.KapiAcik = func(context.Context, int) (bool, error) { return true, errors.New("okunamadı") }
			},
			beklenen: []Durum{tm, tm, tm, bl, bl, tm},
			hazir:    true,
		},
		{
			ad:       "tmux yok",
			boz:      func(b *Bagimliliklar) { b.TmuxVar = func() bool { return false } },
			beklenen: []Durum{tm, tm, tm, tm, tm, is},
			iceren:   map[string][]string{"tmux": {"Terminal yine açılır", "kaldığın yerden", "brew install tmux"}},
			hazir:    true,
		},
	}

	for _, s := range senaryolar {
		t.Run(s.ad, func(t *testing.T) {
			b := saglam()
			s.boz(&b)
			maddeler := Denetle(t.Context(), b)

			kurallar(t, maddeler)
			if d := durumlar(maddeler); !slices.Equal(d, s.beklenen) {
				t.Errorf("durumlar %v olmalıydı: %v", s.beklenen, d)
			}
			if HerSeyTamam(maddeler) != s.hazir {
				t.Errorf("HerSeyTamam %v olmalıydı", s.hazir)
			}
			for _, m := range maddeler {
				var eylem Eylem
				if m.Eylem != nil {
					eylem = Eylem{Tur: m.Eylem.Tur, Adres: m.Eylem.Adres}
				}
				if eylem != s.eylemler[m.ID] {
					t.Errorf("%s: eylem %+v olmalıydı: %+v", m.ID, s.eylemler[m.ID], eylem)
				}
				for _, parca := range s.iceren[m.ID] {
					if !strings.Contains(m.Baslik+"\n"+m.Aciklama, parca) {
						t.Errorf("%s: metinde %q geçmeliydi: %q / %q", m.ID, parca, m.Baslik, m.Aciklama)
					}
				}
			}
		})
	}
}

func TestHerSeyTamamDenetlenmemisListe(t *testing.T) {
	if HerSeyTamam(nil) || HerSeyTamam([]Madde{{ID: "tmux", Durum: DurumTamam}}) {
		t.Fatal("zorunlu maddesi olmayan liste hazır sayılmamalı")
	}
}

func TestJSONBicimi(t *testing.T) {
	maddeler := []Madde{
		{ID: "a", Baslik: "b", Durum: DurumTamam, Aciklama: "c", Zorunlu: true},
		{ID: "a", Baslik: "b", Durum: DurumEksik, Aciklama: "c", Eylem: &Eylem{Tur: EylemAdres, Baslik: "d", Adres: "https://ornek"}, Zorunlu: true},
		{ID: "a", Baslik: "b", Durum: DurumIstegeBagli, Aciklama: "c", Eylem: &Eylem{Tur: EylemTailscaleAc, Baslik: "d"}},
		{ID: "a", Baslik: "b", Durum: DurumBilinmiyor, Aciklama: "c"},
	}
	beklenen := `[` +
		`{"id":"a","baslik":"b","durum":"tamam","aciklama":"c","zorunlu":true},` +
		`{"id":"a","baslik":"b","durum":"eksik","aciklama":"c","eylem":{"tur":"adres","baslik":"d","adres":"https://ornek"},"zorunlu":true},` +
		`{"id":"a","baslik":"b","durum":"istegeBagli","aciklama":"c","eylem":{"tur":"tailscale-ac","baslik":"d"},"zorunlu":false},` +
		`{"id":"a","baslik":"b","durum":"bilinmiyor","aciklama":"c","zorunlu":false}]`
	veri, err := json.Marshal(maddeler)
	if err != nil || string(veri) != beklenen {
		t.Fatalf("beklenen %s\ngelen    %s (%v)", beklenen, veri, err)
	}
}

// bozuklar, her soruyu tek tek verilen davranışla değiştirir ve etkilenmesi gereken maddeleri söyler.
func bozuklar(davranis func()) map[string]struct {
	boz        func(*Bagimliliklar)
	bilinmeyen []string
} {
	saglamlar := saglam()
	kapi := func(bozuk int) func(*Bagimliliklar) {
		return func(b *Bagimliliklar) {
			b.KapiAcik = func(ctx context.Context, kapi int) (bool, error) {
				if kapi == bozuk {
					davranis()
				}
				return saglamlar.KapiAcik(ctx, kapi)
			}
		}
	}
	return map[string]struct {
		boz        func(*Bagimliliklar)
		bilinmeyen []string
	}{
		"tailscale": {func(b *Bagimliliklar) {
			b.Tailscale = sahteTailscale(func(ctx context.Context) (tailnet.Durum, error) {
				davranis()
				return saglamlar.Tailscale.Durum(ctx)
			})
		}, []string{"tailscale", "tailscale-giris", "https"}},
		"ekran":  {kapi(5900), []string{"ekran-paylasma"}},
		"oturum": {kapi(22), []string{"uzaktan-oturum"}},
		"tmux": {func(b *Bagimliliklar) {
			b.TmuxVar = func() bool { davranis(); return true }
		}, []string{"tmux"}},
	}
}

func yalnizBunlarBilinmiyor(t *testing.T, maddeler []Madde, bilinmeyen []string) {
	t.Helper()
	kurallar(t, maddeler)
	for _, m := range maddeler {
		beklenen := DurumTamam
		if slices.Contains(bilinmeyen, m.ID) {
			beklenen = DurumBilinmiyor
		}
		if m.Durum != beklenen {
			t.Errorf("%s: %q olmalıydı: %q", m.ID, beklenen, m.Durum)
		}
	}
}

// Takılan soru ctx'e kulak asmasa da ekran beklemez ve öbür yanıtlar kaybolmaz.
func TestTakilanDenetimOburleriniEtkilemez(t *testing.T) {
	for ad, s := range bozuklar(func() { time.Sleep(time.Hour) }) {
		t.Run(ad, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := saglam()
				s.boz(&b)
				basla := time.Now()
				maddeler := Denetle(t.Context(), b)
				if gecen := time.Since(basla); gecen != time.Second {
					t.Errorf("takılan denetim 1 sn'de bırakılmalıydı: %v", gecen)
				}
				yalnizBunlarBilinmiyor(t, maddeler, s.bilinmeyen)
				// Geç yanıtın goroutine'i asılı kalırsa synctest kilitlenme bildirir.
				time.Sleep(2 * time.Hour)
			})
		})
	}
}

func TestPanikleyenDenetimOburleriniEtkilemez(t *testing.T) {
	for ad, s := range bozuklar(func() { panic("deneme") }) {
		t.Run(ad, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := saglam()
				s.boz(&b)
				basla := time.Now()
				maddeler := Denetle(t.Context(), b)
				if gecen := time.Since(basla); gecen != 0 {
					t.Errorf("çöken denetim beklenmemeliydi: %v", gecen)
				}
				yalnizBunlarBilinmiyor(t, maddeler, s.bilinmeyen)
			})
		})
	}
}

func TestBagimliliksizDenetimCokmez(t *testing.T) {
	yalnizBunlarBilinmiyor(t, Denetle(t.Context(), Bagimliliklar{}), kimlikler)
}

func TestDenetimlerAyniAndaYurur(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const yavas = 900 * time.Millisecond
		b := Bagimliliklar{
			Tailscale: sahteTailscale(func(context.Context) (tailnet.Durum, error) {
				time.Sleep(yavas)
				return saglamTailscale, nil
			}),
			KapiAcik: func(context.Context, int) (bool, error) { time.Sleep(yavas); return true, nil },
			TmuxVar:  func() bool { time.Sleep(yavas); return true },
		}

		basla := time.Now()
		maddeler := Denetle(t.Context(), b)
		if gecen := time.Since(basla); gecen != yavas {
			t.Errorf("denetimler birbirini beklememeliydi: %v", gecen)
		}
		yalnizBunlarBilinmiyor(t, maddeler, nil)
	})
}

func TestCagiranVazgecinceBeklenmez(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, iptal := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer iptal()
		b := saglam()
		// Bağlam sorulara da geçmeli; yoksa vazgeçilen komut arkada sürer.
		soruBitti := make(chan struct{})
		b.Tailscale = sahteTailscale(func(ctx context.Context) (tailnet.Durum, error) {
			defer close(soruBitti)
			<-ctx.Done()
			return tailnet.Durum{}, ctx.Err()
		})

		basla := time.Now()
		maddeler := Denetle(ctx, b)
		<-soruBitti
		if gecen := time.Since(basla); gecen != 100*time.Millisecond {
			t.Errorf("çağıranın süresi dolunca dönmeliydi: %v", gecen)
		}
		yalnizBunlarBilinmiyor(t, maddeler, []string{"tailscale", "tailscale-giris", "https"})
	})
}
