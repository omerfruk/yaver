package ileti

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/omerfruk/yaver/yaver-servis/internal/denetim"
	"github.com/omerfruk/yaver/yaver-servis/internal/terminal"
)

func TestGidenIletilerAltinJSON(t *testing.T) {
	trt := time.FixedZone("TRT", 3*3600)
	ornekZaman := time.Date(2026, 12, 28, 12, 35, 56, 987654321, trt)

	ornekler := []struct {
		ad       string
		ileti    Giden
		beklenen string
	}{
		{
			ad:       "durum sifir degerler",
			ileti:    Durum{},
			beklenen: `{"tip":"durum","erisim":false,"adres":"","bagliSayisi":0}`,
		},
		{
			ad: "durum serveOnayAdresi ile ve HTML kacissiz",
			ileti: Durum{
				Erisim:          true,
				Adres:           "https://ornek-mac.tail1234.ts.net:7443",
				BagliSayisi:     2,
				ServeOnayAdresi: "https://login.tailscale.com/a/123?a=1&b=2",
			},
			beklenen: `{"tip":"durum","erisim":true,"adres":"https://ornek-mac.tail1234.ts.net:7443","bagliSayisi":2,"serveOnayAdresi":"https://login.tailscale.com/a/123?a=1&b=2"}`,
		},
		{
			ad: "durum erisimDurumu ile",
			ileti: Durum{
				Erisim:       true,
				ErisimDurumu: AsamaHazirlaniyor,
			},
			beklenen: `{"tip":"durum","erisim":true,"erisimDurumu":"hazirlaniyor","adres":"","bagliSayisi":0}`,
		},
		{
			ad:       "durum surum ile",
			ileti:    Durum{ErisimDurumu: AsamaKapali, Surum: "1.2.3"},
			beklenen: `{"tip":"durum","erisim":false,"erisimDurumu":"kapali","adres":"","bagliSayisi":0,"surum":"1.2.3"}`,
		},
		{
			ad:       "cihazlar nil dilim",
			ileti:    Cihazlar{},
			beklenen: `{"tip":"cihazlar","cihazlar":[]}`,
		},
		{
			ad:       "bagliCihazlar nil dilim",
			ileti:    BagliCihazlar{},
			beklenen: `{"tip":"bagliCihazlar","cihazlar":[]}`,
		},
		{
			ad:       "kurulum nil dilim",
			ileti:    Kurulum{},
			beklenen: `{"tip":"kurulum","maddeler":[]}`,
		},
		{
			ad: "kurulum maddeleri",
			ileti: Kurulum{Maddeler: []denetim.Madde{
				{ID: "https", Baslik: "HTTPS kapalı", Durum: denetim.DurumEksik, Aciklama: "Aç.", Zorunlu: true,
					Eylem: &denetim.Eylem{Tur: denetim.EylemAdres, Baslik: "Aç", Adres: "https://ornek.example/?a=1&b=2"}},
				{ID: "tmux", Baslik: "tmux kurulu", Durum: denetim.DurumTamam},
			}},
			beklenen: `{"tip":"kurulum","maddeler":[` +
				`{"id":"https","baslik":"HTTPS kapalı","durum":"eksik","aciklama":"Aç.","eylem":{"tur":"adres","baslik":"Aç","adres":"https://ornek.example/?a=1&b=2"},"zorunlu":true},` +
				`{"id":"tmux","baslik":"tmux kurulu","durum":"tamam","aciklama":"","zorunlu":false}]}`,
		},
		{
			ad:       "oturumlar tmux yokken",
			ileti:    Oturumlar{},
			beklenen: `{"tip":"oturumlar","tmux":false,"oturumlar":[]}`,
		},
		{
			ad: "oturumlar",
			ileti: Oturumlar{TmuxYolu: "/opt/homebrew/bin/tmux", Oturumlar: []Oturum{{
				OturumBilgisi: terminal.OturumBilgisi{Ad: "proje", Olusturma: ornekZaman.UTC().Truncate(time.Second), Bagli: 2, Bizim: true, Pencere: 3},
				Telefonda:     1,
			}, {OturumBilgisi: terminal.OturumBilgisi{Ad: "elle", Olusturma: ornekZaman.UTC().Truncate(time.Second), Pencere: 1}}}},
			beklenen: `{"tip":"oturumlar","tmux":true,"tmuxYolu":"/opt/homebrew/bin/tmux","oturumlar":[` +
				`{"ad":"proje","olusturma":"2026-12-28T09:35:56Z","bagli":2,"bizim":true,"pencere":3,"telefonda":1},` +
				`{"ad":"elle","olusturma":"2026-12-28T09:35:56Z","bagli":0,"bizim":false,"pencere":1,"telefonda":0}]}`,
		},
		{
			ad:       "oturumAcildi",
			ileti:    OturumAcildi{Ad: "oturum-1"},
			beklenen: `{"tip":"oturumAcildi","ad":"oturum-1"}`,
		},
		{
			ad:       "hata istegiyle",
			ileti:    Hata{Mesaj: "Olmadı.", Istek: IstekOturumAc},
			beklenen: `{"tip":"hata","mesaj":"Olmadı.","istek":"oturumAc"}`,
		},
		{
			ad:       "hata HTML kacissiz",
			ileti:    Hata{Mesaj: "Bağlantı & yetki hatası."},
			beklenen: `{"tip":"hata","mesaj":"Bağlantı & yetki hatası."}`,
		},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			var cikti bytes.Buffer
			y := YeniYazici(&cikti)
			if err := y.Yaz(o.ileti); err != nil {
				t.Fatalf("Yaz hata verdi: %v", err)
			}
			alinan := cikti.String()
			if alinan != o.beklenen+"\n" {
				t.Fatalf("beklenen:\n%s\nalinan:\n%s", o.beklenen+"\n", alinan)
			}
		})
	}
}

// kayitliYazici bilerek kilitsizdir: kendi kilidi olsaydı Yazici'deki eksik bir kilidi gizlerdi.
type kayitliYazici struct {
	cagrilar [][]byte
}

func (k *kayitliYazici) Write(p []byte) (int, error) {
	kopya := append([]byte(nil), p...)
	k.cagrilar = append(k.cagrilar, kopya)
	return len(p), nil
}

func TestYaziciEszamanliTekWrite(t *testing.T) {
	const goroutineSayisi = 16
	const iletiSayisi = 40

	hedef := &kayitliYazici{}
	y := YeniYazici(hedef)

	var wg sync.WaitGroup
	for g := range goroutineSayisi {
		wg.Add(1)
		go func(no int) {
			defer wg.Done()
			for i := range iletiSayisi {
				err := y.Yaz(Durum{
					Erisim:      i%2 == 0,
					Adres:       "https://ornek.local/?a=1&b=2",
					BagliSayisi: no*100 + i,
				})
				if err != nil {
					t.Errorf("Yaz hata verdi: %v", err)
				}
			}
		}(g)
	}
	wg.Wait()

	beklenenToplam := goroutineSayisi * iletiSayisi
	if len(hedef.cagrilar) != beklenenToplam {
		t.Fatalf("beklenen Write sayısı %d, alınan %d", beklenenToplam, len(hedef.cagrilar))
	}

	for idx, parca := range hedef.cagrilar {
		if len(parca) == 0 || parca[len(parca)-1] != '\n' {
			t.Fatalf("çağrı %d '\\n' ile bitmiyor: %q", idx, parca)
		}
		satir := parca[:len(parca)-1]
		if bytes.ContainsRune(satir, '\n') {
			t.Fatalf("çağrı %d birden fazla satır içeriyor: %q", idx, parca)
		}
		var cozulmus map[string]any
		if err := json.Unmarshal(satir, &cozulmus); err != nil {
			t.Fatalf("çağrı %d geçersiz JSON (%v): %q", idx, err, satir)
		}
		if cozulmus["tip"] != "durum" {
			t.Fatalf("çağrı %d beklenmeyen tip: %v", idx, cozulmus["tip"])
		}
	}
}

func TestOkuGecerliIletiler(t *testing.T) {
	var erisimler []bool
	var cihazIstendi, kurulumDenetlendi, oturumlarIstendi int
	var metinliler []string
	metinli := func(tip string) func(string) error {
		return func(deger string) error {
			metinliler = append(metinliler, tip+" "+deger)
			return nil
		}
	}

	isleyiciler := Isleyiciler{
		Erisim: func(acik bool) error {
			erisimler = append(erisimler, acik)
			return nil
		},
		CihazlariIste: func() error {
			cihazIstendi++
			return nil
		},
		KurulumDenetle: func() error {
			kurulumDenetlendi++
			return nil
		},
		OturumlariIste: func() error {
			oturumlarIstendi++
			return nil
		},
		BaglantilariKes: metinli("kes"),
		OturumAc:        metinli("ac"),
		OturumBitir:     metinli("bitir"),
		OturumAdlandir:  func(ad, yeni string) error { return metinli("adlandir " + ad)(yeni) },
	}

	girdi := strings.Join([]string{
		"",
		"   ",
		`{"tip":"erisim","acik":true,"fazla":123}`,
		`{"tip":"erisim","acik":false}`,
		`{"tip":"cihazlariIste","ek":"yoksay"}`,
		`{"tip":"oturumlariIste"}`,
		`{"tip":"baglantilariKes","id":"cihaz-7"}`,
		`{"tip":"baglantilariKes"}`,
		`{"tip":"baglantilariKes","id":null}`,
		`{"tip":"oturumAc","ad":"proje"}`,
		`{"tip":"oturumAc"}`,
		`{"tip":"oturumBitir","ad":"proje"}`,
		`{"tip":"oturumAdlandir","ad":"proje","yeni":"derleme"}`,
		`{"tip":"kurulumDenetle"}`, // sondaki \n yok
	}, "\n")

	var cikti bytes.Buffer
	if err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), isleyiciler); err != nil {
		t.Fatalf("Oku hata verdi: %v", err)
	}
	if cikti.Len() != 0 {
		t.Fatalf("beklenmeyen çıktı: %s", cikti.String())
	}

	if len(erisimler) != 2 || !erisimler[0] || erisimler[1] {
		t.Fatalf("erisim çağrıları yanlış: %v", erisimler)
	}
	if cihazIstendi != 1 || kurulumDenetlendi != 1 {
		t.Fatalf("işleyici sayıları yanlış: cihaz=%d kurulum=%d", cihazIstendi, kurulumDenetlendi)
	}
	if beklenen := []string{"kes cihaz-7", "kes ", "kes ", "ac proje", "ac ", "bitir proje", "adlandir proje derleme"}; oturumlarIstendi != 1 || !slices.Equal(metinliler, beklenen) {
		t.Fatalf("oturum ve kesme çağrıları yanlış: %d %q", oturumlarIstendi, metinliler)
	}
}

func TestOkuGecersizSatirlarVeKurtarma(t *testing.T) {
	ornekler := []struct {
		ad           string
		satir        string
		yasakIcerik  string
		beklenenHata string
		istek        string
	}{
		{ad: "bozuk json", satir: `{bozuk-gizli-token`, yasakIcerik: "gizli-token"},
		{ad: "json null", satir: `null`},
		{ad: "json dizi", satir: `["gizli-dizi"]`, yasakIcerik: "gizli-dizi"},
		{ad: "json sayi", satir: `42`},
		{ad: "json metin", satir: `"gizli-metin"`, yasakIcerik: "gizli-metin"},
		{ad: "json bool", satir: `true`},
		{ad: "tip yok", satir: `{"acik":true,"gizli":"deger"}`, yasakIcerik: "deger"},
		{ad: "tip bos", satir: `{"tip":""}`},
		{ad: "tip sayi", satir: `{"tip":123}`},
		{ad: "tip null", satir: `{"tip":null}`},
		{ad: "bilinmeyen tip", satir: `{"tip":"gizliBilinmeyenTip"}`, yasakIcerik: "gizliBilinmeyenTip", beklenenHata: "Bilinmeyen ileti tipi.", istek: "gizliBilinmeyenTip"},
		{ad: "erisim acik yok", satir: `{"tip":"erisim"}`, istek: "erisim"},
		{ad: "erisim acik null", satir: `{"tip":"erisim","acik":null}`, istek: "erisim"},
		{ad: "erisim acik yanlis tur", satir: `{"tip":"erisim","acik":"evet"}`, yasakIcerik: "evet", istek: "erisim"},
		{ad: "erisim acik sayi", satir: `{"tip":"erisim","acik":1}`, istek: "erisim"},
		{ad: "oturumBitir ad yok", satir: `{"tip":"oturumBitir"}`, istek: "oturumBitir"},
		{ad: "oturumBitir ad bos", satir: `{"tip":"oturumBitir","ad":""}`, istek: "oturumBitir"},
		{ad: "oturumBitir ad bosluk", satir: `{"tip":"oturumBitir","ad":"   "}`, istek: "oturumBitir"},
		{ad: "oturumBitir ad null", satir: `{"tip":"oturumBitir","ad":null}`, istek: "oturumBitir"},
		{ad: "oturumBitir ad yanlis tur", satir: `{"tip":"oturumBitir","ad":99}`, istek: "oturumBitir"},
		{ad: "oturumAdlandir yeni yok", satir: `{"tip":"oturumAdlandir","ad":"proje"}`, beklenenHata: "'yeni' alanı eksik ya da metin değil.", istek: "oturumAdlandir"},
		{ad: "oturumAdlandir yeni null", satir: `{"tip":"oturumAdlandir","ad":"proje","yeni":null}`, istek: "oturumAdlandir"},
		{ad: "oturumAdlandir ad yok", satir: `{"tip":"oturumAdlandir","yeni":"derleme"}`, istek: "oturumAdlandir"},
		{ad: "oturumAdlandir nil isleyici", satir: `{"tip":"oturumAdlandir","ad":"proje","yeni":"derleme"}`, beklenenHata: "Bu özellik henüz yok.", istek: "oturumAdlandir"},
		{ad: "nil isleyici", satir: `{"tip":"erisim","acik":true}`, beklenenHata: "Bu özellik henüz yok.", istek: "erisim"},
		{ad: "kalkmis tip", satir: `{"tip":"eslestirmeBaslat"}`, beklenenHata: "Bilinmeyen ileti tipi.", istek: "eslestirmeBaslat"},
		{ad: "isleyici hatasi", satir: `{"tip":"kurulumDenetle"}`, beklenenHata: "kurulum başarısız", istek: "kurulumDenetle"},
		{ad: "metinli nil isleyici", satir: `{"tip":"oturumAc"}`, beklenenHata: "Bu özellik henüz yok.", istek: "oturumAc"},
		// Boş kimlik "hepsi" demek değildir; bütün telefonlar yanlışlıkla kesilmesin.
		{ad: "baglantilariKes id bos", satir: `{"tip":"baglantilariKes","id":""}`, beklenenHata: "'id' alanı eksik.", istek: "baglantilariKes"},
		{ad: "baglantilariKes id sayi", satir: `{"tip":"baglantilariKes","id":7}`, beklenenHata: "'id' alanı metin olmalıdır.", istek: "baglantilariKes"},
		{ad: "oturumAc ad bos", satir: `{"tip":"oturumAc","ad":" "}`, beklenenHata: "'ad' alanı eksik.", istek: "oturumAc"},
		{ad: "oturumBitir ad yok", satir: `{"tip":"oturumBitir"}`, beklenenHata: "'ad' alanı eksik.", istek: "oturumBitir"},
	}

	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			kurtarildi := false
			isleyiciler := Isleyiciler{
				CihazlariIste: func() error {
					kurtarildi = true
					return nil
				},
				KurulumDenetle: func() error {
					return errors.New("kurulum başarısız")
				},
				BaglantilariKes: func(string) error {
					t.Error("bozuk ileti bağlantı kesmemeliydi")
					return nil
				},
			}

			girdi := o.satir + "\n" + `{"tip":"cihazlariIste"}` + "\n"
			var cikti bytes.Buffer
			if err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), isleyiciler); err != nil {
				t.Fatalf("Oku hata verdi: %v", err)
			}
			if !kurtarildi {
				t.Fatalf("hatalı satırdan sonraki geçerli satır işlenmedi")
			}

			satirlar := strings.Split(strings.TrimSuffix(cikti.String(), "\n"), "\n")
			if len(satirlar) != 1 || satirlar[0] == "" {
				t.Fatalf("tam olarak 1 hata satırı bekleniyordu, alınan (%d): %q", len(satirlar), cikti.String())
			}

			var yanit struct {
				Tip   string `json:"tip"`
				Mesaj string `json:"mesaj"`
				Istek string `json:"istek"`
			}
			if err := json.Unmarshal([]byte(satirlar[0]), &yanit); err != nil {
				t.Fatalf("hata yanıtı geçersiz JSON: %v (%q)", err, satirlar[0])
			}
			if yanit.Tip != "hata" || yanit.Mesaj == "" {
				t.Fatalf("beklenmeyen hata yanıtı: %+v", yanit)
			}
			if yanit.Istek != o.istek {
				t.Fatalf("hatanın isteği %q olmalıydı, alınan %q", o.istek, yanit.Istek)
			}
			if o.beklenenHata != "" && yanit.Mesaj != o.beklenenHata {
				t.Fatalf("beklenen hata %q, alınan %q", o.beklenenHata, yanit.Mesaj)
			}
			if o.yasakIcerik != "" && strings.Contains(yanit.Mesaj, o.yasakIcerik) {
				t.Fatalf("hata mesajı gelen satır içeriğini sızdırıyor: %q", yanit.Mesaj)
			}
		})
	}
}

func TestOkuSatirSiniri(t *testing.T) {
	t.Run("tam sinirdaki satir islenir", func(t *testing.T) {
		onEk := `{"tip":"cihazlariIste","dolgu":"`
		sonEk := `"}`
		dolguUzunlugu := AzamiSatirBayti - len(onEk) - len(sonEk)
		satir := onEk + strings.Repeat("a", dolguUzunlugu) + sonEk
		if len(satir) != AzamiSatirBayti {
			t.Fatalf("test satırı uzunluğu %d, beklenen %d", len(satir), AzamiSatirBayti)
		}

		cagrildi := false
		var cikti bytes.Buffer
		err := Oku(strings.NewReader(satir+"\n"), YeniYazici(&cikti), Isleyiciler{
			CihazlariIste: func() error {
				cagrildi = true
				return nil
			},
		})
		if err != nil {
			t.Fatalf("Oku hata verdi: %v", err)
		}
		if !cagrildi {
			t.Fatalf("tam sınırdaki satır işlenmedi")
		}
		if cikti.Len() != 0 {
			t.Fatalf("beklenmeyen hata çıktısı: %s", cikti.String())
		}
	})

	t.Run("siniri asan satir atilir ve sonraki islenir", func(t *testing.T) {
		uzunSatir := strings.Repeat("x", AzamiSatirBayti+1)
		cokUzunSatir := strings.Repeat("y", AzamiSatirBayti+128*1024)
		girdi := uzunSatir + "\n" + cokUzunSatir + "\n" + `{"tip":"cihazlariIste"}`

		cagrildi := 0
		var cikti bytes.Buffer
		err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), Isleyiciler{
			CihazlariIste: func() error {
				cagrildi++
				return nil
			},
		})
		if err != nil {
			t.Fatalf("Oku hata verdi: %v", err)
		}
		if cagrildi != 1 {
			t.Fatalf("sonraki geçerli satır 1 kez işlenmeliydi, alınan: %d", cagrildi)
		}

		satirlar := strings.Split(strings.TrimSuffix(cikti.String(), "\n"), "\n")
		if len(satirlar) != 2 {
			t.Fatalf("2 hata satırı bekleniyordu, alınan %d: %q", len(satirlar), cikti.String())
		}
		for i, s := range satirlar {
			var yanit struct {
				Tip   string `json:"tip"`
				Mesaj string `json:"mesaj"`
			}
			if err := json.Unmarshal([]byte(s), &yanit); err != nil {
				t.Fatalf("satır %d geçersiz JSON: %v", i, err)
			}
			if yanit.Tip != "hata" || strings.Contains(yanit.Mesaj, "xxx") || strings.Contains(yanit.Mesaj, "yyy") {
				t.Fatalf("satır %d beklenmeyen yanıt: %+v", i, yanit)
			}
		}
	})
}

type hataliOkuyucu struct {
	hata error
}

func (h hataliOkuyucu) Read([]byte) (int, error) {
	return 0, h.hata
}

func TestOkuOkumaHatasiDondurur(t *testing.T) {
	beklenen := errors.New("boru koptu")
	var cikti bytes.Buffer
	err := Oku(hataliOkuyucu{hata: beklenen}, YeniYazici(&cikti), Isleyiciler{})
	if !errors.Is(err, beklenen) {
		t.Fatalf("beklenen hata %v, alınan %v", beklenen, err)
	}
	if err := Oku(strings.NewReader(""), YeniYazici(&cikti), Isleyiciler{}); err != nil {
		t.Fatalf("boş girdide nil bekleniyordu, alınan: %v", err)
	}
	// io.EOF açıkça nil döndürür.
	if err := Oku(hataliOkuyucu{hata: io.EOF}, YeniYazici(&cikti), Isleyiciler{}); err != nil {
		t.Fatalf("EOF için nil bekleniyordu, alınan: %v", err)
	}
}
