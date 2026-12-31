package tailnet

import (
	"context"
	"crypto/tls"
	"net"
	"os"
	"sync"
	"time"
)

const (
	varsayilanOnbellekSuresi = 5 * time.Second
	varsayilanKapi           = 7443
)

type sureler struct {
	durumKomutu             time.Duration
	serveStatusKomutu       time.Duration
	psKomutu                time.Duration
	kapiKontrolAraligi      time.Duration
	yoklamaBaslangic        time.Duration
	yoklamaAzami            time.Duration
	acilisZamanAsimi        time.Duration
	etagBekleme             time.Duration
	sertifikaBaglanti       time.Duration
	sertifikaToplam         time.Duration
	sigtermBekleme          time.Duration
	sigkillBekleme          time.Duration
	kapanisDogrulamaAraligi time.Duration
	kapanisDogrulamaToplam  time.Duration
	artikYoklamaAraligi     time.Duration
	artikSigtermBekleme     time.Duration
	artikSigkillBekleme     time.Duration
}

func varsayilanSureler() sureler {
	return sureler{
		durumKomutu:             5 * time.Second,
		serveStatusKomutu:       5 * time.Second,
		psKomutu:                5 * time.Second,
		kapiKontrolAraligi:      300 * time.Millisecond,
		yoklamaBaslangic:        200 * time.Millisecond,
		yoklamaAzami:            2 * time.Second,
		acilisZamanAsimi:        30 * time.Second,
		etagBekleme:             300 * time.Millisecond,
		sertifikaBaglanti:       5 * time.Second,
		sertifikaToplam:         90 * time.Second,
		sigtermBekleme:          1 * time.Second,
		sigkillBekleme:          1 * time.Second,
		kapanisDogrulamaAraligi: 100 * time.Millisecond,
		kapanisDogrulamaToplam:  1 * time.Second,
		artikYoklamaAraligi:     50 * time.Millisecond,
		artikSigtermBekleme:     1 * time.Second,
		artikSigkillBekleme:     1 * time.Second,
	}
}

// ServeOlayTuru, serve oturumunun yaşam döngüsü olaylarını ayırt eder.
type ServeOlayTuru int

const (
	// ServeHazirlaniyor, serve açılış sürecinin başladığını bildirir.
	ServeHazirlaniyor ServeOlayTuru = iota + 1
	// ServeAcik, serve oturumunun etkinleşip erişime hazır olduğunu bildirir.
	ServeAcik
	// ServeOnayGerekli, tailnet üzerinde serve yetkisi için kullanıcının açması gereken bağlantıyı bildirir.
	ServeOnayGerekli
	// ServeKapandi, daha önce açılmış bir serve oturumunun kapandığını bildirir.
	ServeKapandi
)

// ServeOlayi, serve yaşam döngüsü değişikliklerini bildirir.
type ServeOlayi struct {
	Tur   ServeOlayTuru
	Adres string
	Hata  error
}

type kuyrukOgesi struct {
	bildir func(ServeOlayi)
	olay   ServeOlayi
}

// Istemci, Tailscale durumunu sorgular ve tailscale serve alt sürecini yönetir.
// Bütün yöntemleri eşzamanlı çağrıya uygundur.
type Istemci struct {
	cliYoluAyarli  string
	calistirici    Calistirici
	saat           func() time.Time
	onbellekSuresi time.Duration
	klasor         string
	kapi           int
	sertifikaBekle func(ctx context.Context, adres string) error

	cliBulIslevi func() (string, error)
	cliAdaylari  []string
	uidGetir     func() int
	sureler      sureler

	durumKilit    sync.Mutex
	onbellekVar   bool
	onbellekDurum Durum
	onbellekZaman time.Time
	sonDNSAdi     string
	ucusta        *durumCagrisi

	kilit             sync.Mutex
	oturum            *serveOturumu
	olayKuyrugu       []kuyrukOgesi
	dagiticiCalisiyor bool
}

// Secenek, Yeni ile oluşturulan bir Istemci'yi yapılandırır.
type Secenek func(*Istemci)

// Yeni, verilen seçeneklerle yeni bir Tailscale istemcisi oluşturur.
func Yeni(secenekler ...Secenek) *Istemci {
	i := &Istemci{
		calistirici:    gercekCalistirici{},
		saat:           time.Now,
		onbellekSuresi: varsayilanOnbellekSuresi,
		kapi:           varsayilanKapi,
		cliBulIslevi:   CLIBul,
		cliAdaylari:    varsayilanCLIAdaylari,
		uidGetir:       os.Getuid,
		sureler:        varsayilanSureler(),
	}
	i.sertifikaBekle = i.varsayilanSertifikaBekle
	for _, s := range secenekler {
		if s != nil {
			s(i)
		}
	}
	return i
}

// CLIYoluIle, Tailscale ikilisinin sabit yolunu belirler.
// Verilmezse her komutta CLIBul çağrılır; böylece sonradan kurulan Tailscale kendiliğinden bulunur.
func CLIYoluIle(yol string) Secenek {
	return func(i *Istemci) {
		i.cliYoluAyarli = yol
	}
}

// CalistiriciIle, dış komutların yürütüleceği çalıştırıcıyı belirler.
func CalistiriciIle(c Calistirici) Secenek {
	return func(i *Istemci) {
		if c != nil {
			i.calistirici = c
		}
	}
}

// SaatIle, zaman ölçümlerinde kullanılacak saat işlevini belirler.
func SaatIle(saat func() time.Time) Secenek {
	return func(i *Istemci) {
		if saat != nil {
			i.saat = saat
		}
	}
}

// OnbellekIle, durum sorgularının önbellekte tutulma süresini belirler.
func OnbellekIle(sure time.Duration) Secenek {
	return func(i *Istemci) {
		i.onbellekSuresi = sure
	}
}

// KlasorIle, serve.pid dosyasının saklanacağı klasörü belirler.
func KlasorIle(klasor string) Secenek {
	return func(i *Istemci) {
		i.klasor = klasor
	}
}

// KapiIle, tailscale serve'ün dinleyeceği HTTPS kapısını belirler.
func KapiIle(kapi int) Secenek {
	return func(i *Istemci) {
		i.kapi = kapi
	}
}

// SertifikaIle, serve etkinleştikten sonra TLS sertifikasının hazır olmasını
// bekleyen işlevi belirler.
func SertifikaIle(bekle func(ctx context.Context, adres string) error) Secenek {
	return func(i *Istemci) {
		if bekle != nil {
			i.sertifikaBekle = bekle
		}
	}
}

func (i *Istemci) cliYolu() (string, error) {
	if i.cliYoluAyarli != "" {
		return i.cliYoluAyarli, nil
	}
	return i.cliBulIslevi()
}

func (i *Istemci) varsayilanSertifikaBekle(ctx context.Context, adres string) error {
	toplamCtx, iptal := context.WithTimeout(ctx, i.sureler.sertifikaToplam)
	defer iptal()

	// Yalnızca TLS el sıkışması tamamlanır ve bağlantı kapatılır; HTTP isteği gönderilmez.
	baglayici := tls.Dialer{
		NetDialer: &net.Dialer{
			Timeout: i.sureler.sertifikaBaglanti,
		},
	}
	baglanti, err := baglayici.DialContext(toplamCtx, "tcp", adres)
	if err != nil {
		return err
	}
	_ = baglanti.Close()
	return nil
}

// olayEkleKilitte, i.kilit tutulurken çağrılmalıdır. Durum değişikliğiyle aynı kilit
// altında kuyruğa ekleme yaparak olayların sırasının bozulmamasını sağlar.
func (i *Istemci) olayEkleKilitte(bildir func(ServeOlayi), olay ServeOlayi) {
	if bildir == nil {
		return
	}
	i.olayKuyrugu = append(i.olayKuyrugu, kuyrukOgesi{
		bildir: bildir,
		olay:   olay,
	})
	if !i.dagiticiCalisiyor {
		i.dagiticiCalisiyor = true
		go i.olaylariDagit()
	}
}

func (i *Istemci) olaylariDagit() {
	for {
		i.kilit.Lock()
		if len(i.olayKuyrugu) == 0 {
			i.dagiticiCalisiyor = false
			i.kilit.Unlock()
			return
		}
		oge := i.olayKuyrugu[0]
		i.olayKuyrugu[0] = kuyrukOgesi{}
		i.olayKuyrugu = i.olayKuyrugu[1:]
		if len(i.olayKuyrugu) == 0 {
			i.olayKuyrugu = nil
		}
		i.kilit.Unlock()

		// Geri çağırım kilit dışındayken çalışır; böylece içinden ServeKapat dahil
		// her yöntem kilitlenme olmadan çağrılabilir.
		oge.bildir(oge.olay)
	}
}
