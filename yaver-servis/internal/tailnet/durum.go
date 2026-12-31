package tailnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Hal, yerel Tailscale arka plan hizmetinin çalışma durumunu gösterir.
// Sıfır değer bilinmeyen durumdur; yanlışlıkla çalışıyor varsayılmasını önler.
type Hal int

const (
	// HalBilinmiyor, durum henüz belirlenemediğinde veya bilinmeyen bir durum geldiğinde kullanılır.
	HalBilinmiyor Hal = iota
	// HalCalisiyor, Tailscale'in etkin ve bağlı olduğunu gösterir.
	HalCalisiyor
	// HalKapali, Tailscale'in kapalı veya durdurulmuş olduğunu gösterir.
	HalKapali
	// HalGirisYok, Tailscale oturumunun açılmadığını veya makine onayı beklediğini gösterir.
	HalGirisYok
	// HalCLIYok, makinede Tailscale komut satırı aracının bulunmadığını gösterir.
	HalCLIYok
)

// String, halin kullanıcıya gösterilebilir Türkçe karşılığını döndürür.
func (h Hal) String() string {
	switch h {
	case HalCalisiyor:
		return "çalışıyor"
	case HalKapali:
		return "kapalı"
	case HalGirisYok:
		return "giriş yapılmamış"
	case HalCLIYok:
		return "yüklü değil"
	default:
		return "bilinmiyor"
	}
}

// Cihaz, tailnet içindeki bir düğümü temsil eder.
type Cihaz struct {
	ID             string    `json:"id"`
	Ad             string    `json:"ad"`
	DNSAdi         string    `json:"dnsAdi"`
	IsletimSistemi string    `json:"isletimSistemi"`
	Acik           bool      `json:"acik"`
	SonGorulme     time.Time `json:"sonGorulme,omitzero"`
	BuCihaz        bool      `json:"buCihaz"`
}

// Durum, Tailscale durum sorgusunun ayrıştırılmış özetidir.
type Durum struct {
	Hal           Hal
	SahipGirisAdi string
	BuCihaz       Cihaz
	Cihazlar      []Cihaz
	Sonek         string
	HTTPSAcik     bool
	Etiketli      bool

	// adresler, sahibin cihazlarının tailnet adresleridir; kurulduktan sonra değişmez.
	adresler map[netip.Addr]string
}

// AdresinCihazi, tailnet adresinin sahibin hangi cihazına ait olduğunu söyler.
func (d Durum) AdresinCihazi(adres netip.Addr) (Cihaz, bool) {
	id, varMi := d.adresler[adres]
	if !varMi {
		return Cihaz{}, false
	}
	if d.BuCihaz.ID == id {
		return d.BuCihaz, true
	}
	i := slices.IndexFunc(d.Cihazlar, func(c Cihaz) bool { return c.ID == id })
	if i < 0 {
		return Cihaz{}, false
	}
	return d.Cihazlar[i], true
}

// SahibininAdi, tam DNS adının sahibin bir cihazına ait olduğunu söyler. ad küçük harflidir ve
// sonunda nokta yoktur.
func (d Durum) SahibininAdi(ad string) bool {
	ayni := func(c Cihaz) bool { return c.DNSAdi != "" && strings.ToLower(c.DNSAdi) == ad }
	return ayni(d.BuCihaz) || slices.ContainsFunc(d.Cihazlar, ayni)
}

// AdresVer, cihaza bir tailnet adresi ekler. Eşlem kopyalanarak değişir; önbellekteki durumla
// paylaşılır.
func (d *Durum) AdresVer(adres netip.Addr, cihazID string) {
	yeni := maps.Clone(d.adresler)
	if yeni == nil {
		yeni = map[netip.Addr]string{}
	}
	yeni[adres] = cihazID
	d.adresler = yeni
}

type durumCagrisi struct {
	bitti chan struct{}
	durum Durum
	err   error
}

// Durum, yerel Tailscale durumunu okur. Başarılı sonuçlar (HalCLIYok hariç)
// önbellek süresince saklanır ve eşzamanlı çağrılar tek dış komut paylaşır.
func (i *Istemci) Durum(ctx context.Context) (Durum, error) {
	if err := ctx.Err(); err != nil {
		return Durum{}, err
	}

	i.durumKilit.Lock()
	if i.onbellekVar && i.onbellekSuresi > 0 {
		fark := i.saat().Sub(i.onbellekZaman)
		// Saat geri alındıysa (negatif fark) önbellek eskimiş sayılır.
		if fark >= 0 && fark < i.onbellekSuresi {
			kopya := durumKopyala(i.onbellekDurum)
			i.durumKilit.Unlock()
			return kopya, nil
		}
	}

	cagri := i.ucusta
	if cagri == nil {
		cagri = &durumCagrisi{bitti: make(chan struct{})}
		i.ucusta = cagri
		// Komut çağıranların bağlamından bağımsız çalışır; böylece ilk çağıranın
		// iptali aynı sonucu bekleyen diğer çağıranları düşürmez.
		go func() {
			d, err := i.durumOku()
			i.durumKilit.Lock()
			if err == nil && d.Hal != HalCLIYok {
				i.onbellekVar = true
				i.onbellekDurum = durumKopyala(d)
				i.onbellekZaman = i.saat()
				i.sonDNSAdi = d.BuCihaz.DNSAdi
			}
			cagri.durum = d
			cagri.err = err
			if i.ucusta == cagri {
				i.ucusta = nil
			}
			close(cagri.bitti)
			i.durumKilit.Unlock()
		}()
	}
	i.durumKilit.Unlock()

	select {
	case <-cagri.bitti:
		if cagri.err != nil {
			return Durum{}, cagri.err
		}
		return durumKopyala(cagri.durum), nil
	case <-ctx.Done():
		return Durum{}, ctx.Err()
	}
}

// durumTaze, önbelleği atlayarak okur.
func (i *Istemci) durumTaze(ctx context.Context) (Durum, error) {
	i.durumKilit.Lock()
	i.onbellekVar = false
	i.durumKilit.Unlock()
	return i.Durum(ctx)
}

// Adres, dış komut çalıştırmadan son başarılı durum okumasından elde edilen
// HTTPS erişim adresini döndürür. Henüz okuma yapılmadıysa veya DNS adı boşsa "" döner.
func (i *Istemci) Adres() string {
	i.durumKilit.Lock()
	dnsAdi := i.sonDNSAdi
	i.durumKilit.Unlock()

	if dnsAdi == "" {
		return ""
	}
	return fmt.Sprintf("https://%s:%d", dnsAdi, i.kapi)
}

func (i *Istemci) durumOku() (Durum, error) {
	cliYolu, err := i.cliYolu()
	if err != nil {
		if errors.Is(err, ErrCLIYok) {
			return Durum{Hal: HalCLIYok}, nil
		}
		return Durum{}, err
	}

	komutCtx, iptal := context.WithTimeout(context.Background(), i.sureler.durumKomutu)
	defer iptal()

	stdout, err := i.calistirici.Calistir(komutCtx, cliYolu, "status", "--json")
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrZamanAsimi) {
			return Durum{}, fmt.Errorf("Tailscale durumu alınırken süre doldu: %w", ErrZamanAsimi)
		}
		var komutHatasi *KomutHatasi
		if errors.As(err, &komutHatasi) {
			kucuk := strings.ToLower(komutHatasi.Stderr)
			if strings.Contains(kucuk, "failed to connect to local") ||
				strings.Contains(kucuk, "cli failed to start") {
				return Durum{Hal: HalKapali}, nil
			}
		}
		return Durum{}, fmt.Errorf("Tailscale durumu alınamadı: %w", err)
	}

	return durumAyristir(stdout)
}

type esnekZaman struct {
	zaman time.Time
}

func (e *esnekZaman) UnmarshalJSON(veri []byte) error {
	temiz := bytes.TrimSpace(veri)
	if len(temiz) == 0 || bytes.Equal(temiz, []byte("null")) || bytes.Equal(temiz, []byte(`""`)) {
		e.zaman = time.Time{}
		return nil
	}
	var t time.Time
	if err := json.Unmarshal(temiz, &t); err != nil {
		return err
	}
	e.zaman = t
	return nil
}

type hamDurum struct {
	BackendState   string                   `json:"BackendState"`
	Self           *hamDugum                `json:"Self"`
	Peer           map[string]*hamDugum     `json:"Peer"`
	User           map[string]*hamKullanici `json:"User"`
	MagicDNSSuffix string                   `json:"MagicDNSSuffix"`
	CertDomains    []string                 `json:"CertDomains"`
}

type hamDugum struct {
	ID       string     `json:"ID"`
	HostName string     `json:"HostName"`
	DNSName  string     `json:"DNSName"`
	OS       string     `json:"OS"`
	Adresler []string   `json:"TailscaleIPs"`
	UserID   int64      `json:"UserID"`
	LastSeen esnekZaman `json:"LastSeen"`
	Online   bool       `json:"Online"`
	Tags     []string   `json:"Tags"`
}

type hamKullanici struct {
	ID          int64  `json:"ID"`
	LoginName   string `json:"LoginName"`
	DisplayName string `json:"DisplayName"`
}

func durumAyristir(veri []byte) (Durum, error) {
	temiz := bytes.TrimSpace(veri)
	if len(temiz) == 0 {
		return Durum{}, errors.New("Tailscale durum çıktısı boş")
	}
	if bytes.Equal(temiz, []byte("null")) {
		return Durum{}, errors.New("Tailscale durum çıktısı geçersiz")
	}

	var ham *hamDurum
	if err := json.Unmarshal(temiz, &ham); err != nil {
		return Durum{}, fmt.Errorf("Tailscale durum çıktısı çözümlenemedi: %w", err)
	}
	if ham == nil {
		return Durum{}, errors.New("Tailscale durum çıktısı çözümlenemedi")
	}

	sonuc := Durum{
		Hal:       backendHal(ham.BackendState),
		Cihazlar:  []Cihaz{},
		Sonek:     ham.MagicDNSSuffix,
		HTTPSAcik: len(ham.CertDomains) > 0,
	}

	if ham.Self != nil {
		sonuc.Etiketli = len(ham.Self.Tags) > 0
		sonuc.BuCihaz = dugumdenCihaz(ham.Self, true)
		// Etiketli düğümler ortak özel bir kullanıcıya bağlıdır; kişi sanılmaması için sahip boş bırakılır.
		if !sonuc.Etiketli {
			kullaniciAnahtari := strconv.FormatInt(ham.Self.UserID, 10)
			if u, ok := ham.User[kullaniciAnahtari]; ok && u != nil {
				sonuc.SahipGirisAdi = strings.ToLower(u.LoginName)
			}
			sonuc.adresleriEkle(ham.Self)

			for _, es := range ham.Peer {
				if es == nil {
					continue
				}
				if ham.Self.ID != "" && es.ID == ham.Self.ID {
					continue
				}
				if len(es.Tags) > 0 {
					continue
				}
				if es.UserID != ham.Self.UserID {
					continue
				}
				sonuc.Cihazlar = append(sonuc.Cihazlar, dugumdenCihaz(es, false))
				sonuc.adresleriEkle(es)
			}

			slices.SortFunc(sonuc.Cihazlar, func(a, b Cihaz) int {
				if a.Acik != b.Acik {
					if a.Acik {
						return -1
					}
					return 1
				}
				if fark := strings.Compare(strings.ToLower(a.Ad), strings.ToLower(b.Ad)); fark != 0 {
					return fark
				}
				return strings.Compare(a.ID, b.ID)
			})
		}
	}

	return sonuc, nil
}

func (d *Durum) adresleriEkle(dugum *hamDugum) {
	if dugum.ID == "" {
		return
	}
	for _, ham := range dugum.Adresler {
		if adres, err := netip.ParseAddr(ham); err == nil {
			d.AdresVer(adres, dugum.ID)
		}
	}
}

func backendHal(durum string) Hal {
	switch durum {
	case "Running":
		return HalCalisiyor
	case "Stopped":
		return HalKapali
	case "NeedsLogin", "NeedsMachineAuth":
		return HalGirisYok
	case "NoState", "Starting":
		return HalBilinmiyor
	default:
		return HalBilinmiyor
	}
}

func dugumdenCihaz(d *hamDugum, buCihaz bool) Cihaz {
	dnsAdi := strings.TrimSuffix(d.DNSName, ".")
	ad, _, _ := strings.Cut(dnsAdi, ".")
	if ad == "" {
		ad = d.HostName
	}

	var sonGorulme time.Time
	if !d.LastSeen.zaman.IsZero() {
		// macOS uygulamasının ISO 8601 çözücüsü kesirli saniyeyi reddettiği için
		// UTC saniye çözünürlüğüne indirgenir.
		sonGorulme = d.LastSeen.zaman.UTC().Truncate(time.Second)
	}

	return Cihaz{
		ID:             d.ID,
		Ad:             ad,
		DNSAdi:         dnsAdi,
		IsletimSistemi: d.OS,
		Acik:           d.Online,
		SonGorulme:     sonGorulme,
		BuCihaz:        buCihaz,
	}
}

func durumKopyala(d Durum) Durum {
	kopya := d
	if d.Cihazlar != nil {
		kopya.Cihazlar = make([]Cihaz, len(d.Cihazlar))
		copy(kopya.Cihazlar, d.Cihazlar)
	}
	return kopya
}
