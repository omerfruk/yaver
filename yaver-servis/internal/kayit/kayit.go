package kayit

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	varsayilanSaklamaGunu     = 7
	varsayilanAzamiToplamBayt = 10 << 20
)

type Olay string

const (
	OlayServisBasladi      Olay = "servis-basladi"
	OlayServisKapandi      Olay = "servis-kapandi"
	OlayErisimAcildi       Olay = "erisim-acildi"
	OlayErisimKapandi      Olay = "erisim-kapandi"
	OlayBaglantiBasladi    Olay = "baglanti-basladi"
	OlayBaglantiBitti      Olay = "baglanti-bitti"
	OlayBaglantilarKesildi Olay = "baglantilar-kesildi"
	// Uzak ekrana Anahtar Zinciri'ndeki bilgiyle giriş. Ad ve parola yazılmaz.
	OlayKayitliGirisBasarili  Olay = "kayitli-giris-basarili"
	OlayKayitliGirisBasarisiz Olay = "kayitli-giris-basarisiz"
	OlayKayitliGirisUnutuldu  Olay = "kayitli-giris-unutuldu"
	OlayOturumAcildi          Olay = "oturum-acildi"
	OlayOturumBitirildi       Olay = "oturum-bitirildi"
	OlayOturumAdlandirildi    Olay = "oturum-adlandirildi"
	OlayAjanGosterildi        Olay = "ajan-gosterildi"
	OlayPencereGosterildi     Olay = "pencere-gosterildi"
	OlayPencereAcildi         Olay = "pencere-acildi"
	OlayDosyaYuklendi         Olay = "dosya-yuklendi"
	OlayDosyaIndirildi        Olay = "dosya-indirildi"
	OlayPanoOkundu            Olay = "pano-okundu"
	OlayPanoYazildi           Olay = "pano-yazildi"
	OlayYetkiReddi            Olay = "yetki-reddi"
	OlayHata                  Olay = "hata"
)

func olayMetni(olay Olay) string {
	switch olay {
	case OlayServisBasladi,
		OlayServisKapandi,
		OlayErisimAcildi,
		OlayErisimKapandi,
		OlayBaglantiBasladi,
		OlayBaglantiBitti,
		OlayBaglantilarKesildi,
		OlayKayitliGirisBasarili,
		OlayKayitliGirisBasarisiz,
		OlayKayitliGirisUnutuldu,
		OlayOturumAcildi,
		OlayOturumBitirildi,
		OlayOturumAdlandirildi,
		OlayAjanGosterildi,
		OlayPencereGosterildi, OlayPencereAcildi,
		OlayDosyaYuklendi,
		OlayDosyaIndirildi,
		OlayPanoOkundu,
		OlayPanoYazildi,
		OlayYetkiReddi,
		OlayHata:
		return string(olay)
	default:
		return "bilinmeyen"
	}
}

type Alan struct {
	Ad    string
	Deger any
}

func A(ad string, deger any) Alan {
	return Alan{Ad: ad, Deger: deger}
}

type Secenek func(*Kayit)

func SaatIle(saat func() time.Time) Secenek {
	return func(k *Kayit) {
		if saat != nil {
			k.saat = saat
		}
	}
}

func AyricaYaz(hedef io.Writer) Secenek {
	return func(k *Kayit) {
		k.ayricaYaz = hedef
	}
}

func SinirlarIle(gun int, toplamBayt int64) Secenek {
	return func(k *Kayit) {
		if gun > 0 && gun < varsayilanSaklamaGunu {
			k.saklamaGunu = gun
		} else {
			k.saklamaGunu = varsayilanSaklamaGunu
		}
		if toplamBayt > 0 && toplamBayt < varsayilanAzamiToplamBayt {
			k.azamiToplamBayt = toplamBayt
		} else {
			k.azamiToplamBayt = varsayilanAzamiToplamBayt
		}
	}
}

func VarsayilanKlasor() (string, error) {
	ev, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(ev, "Library", "Logs", "Yaver"), nil
}

type Kayit struct {
	klasor          string
	saat            func() time.Time
	ayricaYaz       io.Writer
	saklamaGunu     int
	azamiToplamBayt int64
	hataHedefi      io.Writer

	kilit         sync.Mutex
	kapali        bool
	dosya         *os.File
	dosyaBilgi    os.FileInfo
	acikTarih     string
	acikAd        string
	hataNotEdildi bool
}

func Ac(klasor string, secenekler ...Secenek) (*Kayit, error) {
	if strings.TrimSpace(klasor) == "" {
		return nil, errors.New("kayıt klasörü boş olamaz")
	}

	k := &Kayit{
		klasor:          filepath.Clean(klasor),
		saat:            time.Now,
		saklamaGunu:     varsayilanSaklamaGunu,
		azamiToplamBayt: varsayilanAzamiToplamBayt,
		hataHedefi:      os.Stderr,
	}
	for _, sec := range secenekler {
		if sec != nil {
			sec(k)
		}
	}

	if err := klasorHazirla(k.klasor); err != nil {
		return nil, err
	}

	simdi := k.saat()
	k.eskiDosyalariTemizle(simdi)

	k.acikTarih = simdi.Format(time.DateOnly)
	k.acikAd = gunlukDosyaAdi(k.acikTarih)
	f, fi, err := gunlukDosyaAc(filepath.Join(k.klasor, k.acikAd))
	if err != nil {
		return nil, err
	}
	k.dosya = f
	k.dosyaBilgi = fi

	if err := k.acilisBoyutunuDenetle(); err != nil {
		_ = k.Kapat()
		return nil, err
	}
	return k, nil
}

func (k *Kayit) Yaz(olay Olay, alanlar ...Alan) {
	if k == nil {
		return
	}
	_ = k.hazirlaVeYaz(olay, alanlar)
}

func (k *Kayit) Hata(olay Olay, hata error, alanlar ...Alan) {
	if k == nil {
		return
	}
	if hata == nil {
		_ = k.hazirlaVeYaz(olay, alanlar)
		return
	}
	ekAlanSayisi := min(len(alanlar), azamiAlanSayisi-1)
	birlesik := make([]Alan, 0, 1+ekAlanSayisi)
	birlesik = append(birlesik, A("hata", hata))
	birlesik = append(birlesik, alanlar[:ekAlanSayisi]...)
	_ = k.hazirlaVeYaz(olay, birlesik)
}

func (k *Kayit) BaglantiBasladi(cihazID, cihazAdi, tur string) (bitti func()) {
	if k == nil {
		return func() {}
	}
	temelAlanlar := []Alan{
		A("cihaz", cihazAdi),
		A("cihazId", cihazID),
		A("tur", tur),
	}
	baslangic := k.hazirlaVeYaz(OlayBaglantiBasladi, temelAlanlar)

	var birKez sync.Once
	return func() {
		birKez.Do(func() {
			// Süzgeç ve biçimleme kilit dışında yapılır; süre ise bitiş damgasıyla aynı anda kilit içinde hesaplanır.
			alanMetni := alanlariBicimle(temelAlanlar)
			k.kilit.Lock()
			defer k.kilit.Unlock()
			if k.kapali {
				return
			}
			simdi := k.saat()
			// macOS uykuda tekdüze saati durdurduğundan süre duvar saatinden hesaplanır.
			sure := simdi.Round(0).Sub(baslangic.Round(0)).Round(time.Second)
			if sure < 0 {
				sure = 0
			}
			k.satiriYazKilitle(simdi, olayMetni(OlayBaglantiBitti), alanMetni+" sure="+sure.String())
		})
	}
}

func (k *Kayit) Kapat() error {
	if k == nil {
		return nil
	}
	k.kilit.Lock()
	defer k.kilit.Unlock()
	if k.kapali {
		return nil
	}
	k.kapali = true
	if k.dosya == nil {
		return nil
	}
	err := k.dosya.Close()
	k.dosya = nil
	k.dosyaBilgi = nil
	return err
}

func (k *Kayit) hazirlaVeYaz(olay Olay, alanlar []Alan) time.Time {
	// String()/Error() çağrılarının yeniden kayıt yazması durumunda kilitlenmeyi önlemek için süzgeç kilit dışında çalışır.
	olayAdi := olayMetni(olay)
	alanMetni := alanlariBicimle(alanlar)

	k.kilit.Lock()
	defer k.kilit.Unlock()
	if k.kapali {
		return time.Time{}
	}
	simdi := k.saat()
	k.satiriYazKilitle(simdi, olayAdi, alanMetni)
	return simdi
}

func (k *Kayit) satiriYazKilitle(simdi time.Time, olayAdi, alanMetni string) {
	zamanMetni := simdi.Format(time.RFC3339)
	satir := make([]byte, 0, len("zaman=")+len(zamanMetni)+len(" olay=")+len(olayAdi)+len(alanMetni)+1)
	satir = append(satir, "zaman="...)
	satir = append(satir, zamanMetni...)
	satir = append(satir, " olay="...)
	satir = append(satir, olayAdi...)
	satir = append(satir, alanMetni...)
	satir = append(satir, '\n')

	if err := k.dosyayaYazKilitle(simdi, satir); err != nil {
		k.hataNotEtKilitle(err)
	}
	if k.ayricaYaz != nil {
		_, _ = k.ayricaYaz.Write(satir)
	}
}

func (k *Kayit) dosyayaYazKilitle(simdi time.Time, satir []byte) error {
	bugunBoyut, err := k.dosyaHazirla(simdi)
	if err != nil {
		return err
	}
	if err := k.yazimOncesiYerAc(bugunBoyut, int64(len(satir))); err != nil {
		return err
	}
	_, err = k.dosya.Write(satir)
	return err
}

func (k *Kayit) hataNotEtKilitle(err error) {
	if k.hataNotEdildi || k.hataHedefi == nil {
		return
	}
	k.hataNotEdildi = true
	_, _ = fmt.Fprintf(k.hataHedefi, "kayıt yazılamadı: %v\n", err)
}
