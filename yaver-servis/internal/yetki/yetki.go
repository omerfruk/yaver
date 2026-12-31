package yetki

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Sinif, bir HTTP ucunun gerektirdiği en düşük yetki düzeyini belirler.
// Sıfır değer (SinifKapali) kapalıdır ki sınıfı unutulan bir uç açık kalmasın.
type Sinif int

const (
	SinifKapali Sinif = iota // sıfır değer: sınıfı yazılmayan uç kapalıdır
	SinifKimlik              // Tailscale kimliği + kaynak denetimi
	// SinifCihaz, SinifKimlik'e iki koşul ekler: istek sahibin tailnet'teki bir cihazından
	// gelmeli ve kendi arayüzümüzden geldiği tarayıcının başlığıyla kanıtlanmalıdır.
	SinifCihaz
	SinifBiletli // WebSocket: cihaz + Origin + o cihaza verilmiş tek kullanımlık ?bilet=
	// SinifIndirme, tarayıcının doğrudan gittiği dosya indirmesidir: cihaz + Host + yoldaki
	// ada bağlı tek kullanımlık ?bilet=. Gezinme isteği Origin taşıyamadığı için aranmaz;
	// yerine gömme hedefleri (Sec-Fetch-Dest) reddedilir.
	SinifIndirme
)

// KimlikKaynagi, Mac sahibini, tailnet DNS bilgilerini ve sahibin cihazlarını sağlar.
type KimlikKaynagi interface {
	Sahip() (girisAdi string, tamam bool)
	DNSAdi() string
	Sonek() string
	// Cihaz, tailnet adresinin sahibin hangi cihazına ait olduğunu söyler.
	Cihaz(adres netip.Addr) (cihazID string, tamam bool)
	// SahibininAdi, tam DNS adının sahibin bir cihazına ait olup olmadığını söyler.
	SahibininAdi(dnsAdi string) bool
}

// BiletDenetcisi, tek kullanımlık biletleri tüketir. hedef, biletin bağlı olması gereken
// addır (indirmede dosya adı); WebSocket biletlerinde boştur. kusak, biletin harcandığı andaki
// kesme sırasıdır: işleyici onu bağlantıyı deftere işlerken geri verir, böylece bilet ile
// bağlantı arasına giren "bağlantıları kes" bu isteği de kapsar.
type BiletDenetcisi interface {
	BiletKullan(bilet, tur, hedef string) (cihazID string, kusak uint64, tamam bool)
}

// Uc, izin verilen tek bir HTTP yöntem ve yol kalıbını tanımlar.
type Uc struct {
	Yontem    string
	Yol       string
	Sinif     Sinif
	BiletTuru string
}

// RedNedeni, bir isteğin neden reddedildiğini yalnızca iç gözlem için sınıflandırır.
type RedNedeni string

const (
	RedListedeYok      RedNedeni = "listede-yok"
	RedFunnel          RedNedeni = "funnel"
	RedSahipBilinmiyor RedNedeni = "sahip-bilinmiyor"
	RedKimlik          RedNedeni = "kimlik"
	RedHost            RedNedeni = "host"
	RedKaynak          RedNedeni = "kaynak"
	RedYukseltme       RedNedeni = "yukseltme"
	RedCihaz           RedNedeni = "cihaz"
	RedBilet           RedNedeni = "bilet"
)

// Secenek, Zincir kurulumunda isteğe bağlı davranış ekler.
type Secenek func(*Zincir)

// RedBildir, reddedilen her istekte çağrılacak bildirim işlevini ayarlar.
func RedBildir(f func(neden RedNedeni, yontem, yol string)) Secenek {
	return func(z *Zincir) {
		z.redBildir = f
	}
}

type kapaliKaynak struct{}

func (kapaliKaynak) Sahip() (string, bool)           { return "", false }
func (kapaliKaynak) DNSAdi() string                  { return "" }
func (kapaliKaynak) Sonek() string                   { return "" }
func (kapaliKaynak) SahibininAdi(string) bool        { return false }
func (kapaliKaynak) Cihaz(netip.Addr) (string, bool) { return "", false }
func (kapaliKaynak) BiletKullan(string, string, string) (string, uint64, bool) {
	return "", 0, false
}

type cihazIDAnahtari struct{}
type kusakAnahtari struct{}

// Kusak, SinifBiletli veya SinifIndirme denetiminden geçmiş isteğin biletinin harcandığı
// andaki kesme sırasını döner.
func Kusak(ctx context.Context) (uint64, bool) {
	if ctx == nil {
		return 0, false
	}
	kusak, ok := ctx.Value(kusakAnahtari{}).(uint64)
	return kusak, ok
}

// CihazID, SinifCihaz, SinifBiletli veya SinifIndirme denetiminden geçmiş isteğin cihaz kimliğini döner.
func CihazID(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	id, ok := ctx.Value(cihazIDAnahtari{}).(string)
	if !ok || id == "" {
		return "", false
	}
	return id, true
}

// Zincir, gelen HTTP isteklerini sabit sırayla denetleyen değişmez güvenlik katmanıdır.
type Zincir struct {
	kimlik      KimlikKaynagi
	bilet       BiletDenetcisi
	kapiEki     string
	sabitYollar map[string]*yolKaydi
	paramYollar map[string]*yolKaydi
	redBildir   func(neden RedNedeni, yontem, yol string)
}

// Yeni, verilen bağımlılıklar ve sabit uç listesiyle değişmez bir yetki zinciri kurar.
// Uç listesi veya kapı geçersizse açılışta panic ile durur; eksik bağımlılıklar kapalı kaynakla doldurulur.
func Yeni(
	kimlik KimlikKaynagi,
	bilet BiletDenetcisi,
	kapi int,
	uclar []Uc,
	secenekler ...Secenek,
) *Zincir {
	if kapi < 1 || kapi > 65535 {
		panic(fmt.Sprintf("yetki: geçersiz kapı: %d", kapi))
	}
	if kimlik == nil {
		kimlik = kapaliKaynak{}
	}
	if bilet == nil {
		bilet = kapaliKaynak{}
	}

	sabitYollar, paramYollar := uclariKur(uclar)

	z := &Zincir{
		kimlik:      kimlik,
		bilet:       bilet,
		kapiEki:     kapiEki(kapi),
		sabitYollar: sabitYollar,
		paramYollar: paramYollar,
	}
	for _, s := range secenekler {
		if s != nil {
			s(z)
		}
	}
	return z
}

// Sar, verilen işleyiciyi yetki ve CORS denetim zinciriyle sarmalar.
// ResponseWriter sarmalanmaz; WebSocket yükseltmesi Hijack erişimine gerek duyar.
func (z *Zincir) Sar(sonraki http.Handler) http.Handler {
	if sonraki == nil {
		panic("yetki: sarılacak işleyici yok")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 0. Kapalı başla: en sıkı güvenlik başlıkları her yanıta en başta yazılır.
		sikiBasliklariYaz(w.Header())

		yontem := r.Method
		hamYol := ""
		if r.URL != nil {
			hamYol = r.URL.EscapedPath()
		}
		bildirimYolu := hamYol

		// 1. Uç listede mi?
		if r.URL == nil || r.URL.Scheme != "" || r.URL.Host != "" || r.URL.Opaque != "" || r.URL.User != nil {
			z.reddet(w, RedListedeYok, yontem, bildirimYolu)
			return
		}
		if r.URL.RawPath != "" && r.URL.RawPath != hamYol {
			z.reddet(w, RedListedeYok, yontem, bildirimYolu)
			return
		}

		kayit, parametre, ok := z.yolEsle(r.URL, hamYol)
		if !ok {
			z.reddet(w, RedListedeYok, yontem, bildirimYolu)
			return
		}
		// Listeli uçta dosya adı gibi parametre değerleri kayda düşmesin diye kalıp kullanılır.
		bildirimYolu = kayit.yol

		var (
			hedefUc Uc
			onIstek bool
		)
		if yontem == http.MethodOptions {
			// OPTIONS yalnızca CORS ön isteğidir; Origin ve tek ACRM başlığı olmadan geçersizdir.
			if len(r.Header["Origin"]) != 1 {
				z.reddet(w, RedListedeYok, yontem, bildirimYolu)
				return
			}
			istenen, acrmTamam := tekBaslik(r.Header, "Access-Control-Request-Method")
			if !acrmTamam {
				z.reddet(w, RedListedeYok, yontem, bildirimYolu)
				return
			}
			u, varMi := kayit.yontemler[istenen]
			if !varMi || (u.Sinif != SinifKimlik && u.Sinif != SinifCihaz) {
				z.reddet(w, RedListedeYok, yontem, bildirimYolu)
				return
			}
			hedefUc = u
			onIstek = true
		} else {
			u, varMi := kayit.yontemler[yontem]
			if !varMi || u.Sinif == SinifKapali {
				z.reddet(w, RedListedeYok, yontem, bildirimYolu)
				return
			}
			hedefUc = u
		}

		// 2. Funnel: genel internetten gelen her istek koşulsuz reddedilir.
		if _, funnelVar := r.Header["Tailscale-Funnel-Request"]; funnelVar {
			z.reddet(w, RedFunnel, yontem, bildirimYolu)
			return
		}

		// 3. Kimlik: dinamik kaynak istek başına bir kez okunup tutarlı anlık görüntüye alınır.
		anlik := z.anlikKimlikOku()
		if !anlik.sahipTamam || anlik.sahip == "" {
			z.reddet(w, RedSahipBilinmiyor, yontem, bildirimYolu)
			return
		}
		hamGiris, girisTamam := tekBaslik(r.Header, "Tailscale-User-Login")
		if !girisTamam {
			z.reddet(w, RedKimlik, yontem, bildirimYolu)
			return
		}
		cozulmusGiris, cozTamam := girisAdiCoz(hamGiris)
		if !cozTamam || asciiKucuk(cozulmusGiris) != asciiKucuk(anlik.sahip) {
			z.reddet(w, RedKimlik, yontem, bildirimYolu)
			return
		}

		// 4. Host: DNS yeniden bağlamaya karşı hem r.Host hem X-Forwarded-Host denetlenir.
		if !z.hostGecerli(r, anlik.dnsAdi) {
			z.reddet(w, RedHost, yontem, bildirimYolu)
			return
		}

		// 5. Kaynak (Origin / Sec-Fetch-Site) ve yükseltme denetimi.
		izinliOrigin, kaynakTamam := z.kaynakDenetle(r, anlik.sonek, hedefUc.Sinif, onIstek)
		if !kaynakTamam {
			z.reddet(w, RedKaynak, yontem, bildirimYolu)
			return
		}
		if izinliOrigin != "" {
			w.Header().Set("Access-Control-Allow-Origin", izinliOrigin)
		}

		if !yukseltmeDenetle(r.Header, hedefUc.Sinif, onIstek) {
			z.reddet(w, RedYukseltme, yontem, bildirimYolu)
			return
		}

		if onIstek {
			onIstekYanitla(w, kayit.onIstekYontemleri)
			return
		}

		// 6. Sınıf denetimi.
		switch hedefUc.Sinif {
		case SinifKimlik:
			// Hangi cihaz olduğu sorulmaz: sayfa, tailnet'e daha yeni katılmış telefonda da açılsın.
		case SinifCihaz, SinifBiletli, SinifIndirme:
			cihazID, tamam := z.cihazDenetle(r.Header)
			if !tamam {
				z.reddet(w, RedCihaz, yontem, bildirimYolu)
				return
			}
			ctx := context.WithValue(r.Context(), cihazIDAnahtari{}, cihazID)
			if hedefUc.Sinif != SinifCihaz {
				hedef := ""
				if hedefUc.Sinif == SinifIndirme {
					// Bilet yoldaki ada bağlıdır; bir dosya için alınan bilet başkasını indiremez.
					hedef = parametre
				}
				kusak, tamam := z.biletDenetle(r.URL.RawQuery, hedefUc.BiletTuru, hedef, cihazID)
				if !tamam {
					z.reddet(w, RedBilet, yontem, bildirimYolu)
					return
				}
				ctx = context.WithValue(ctx, kusakAnahtari{}, kusak)
			}
			r = r.WithContext(ctx)
		default:
			z.reddet(w, RedListedeYok, yontem, bildirimYolu)
			return
		}

		// Bütün denetimler geçti: başlıkları geçen istek düzeyine gevşet.
		w.Header().Set("Content-Security-Policy", cspOlustur(anlik.sonek, z.kapiEki))
		if !strings.HasPrefix(hedefUc.Yol, "/api/") {
			w.Header().Del("Cache-Control")
		}

		sonraki.ServeHTTP(w, r)
	})
}

// cihazDenetle, isteği yollayan cihazı bulur. X-Forwarded-For'u, gelen değeri atıp bağlantının
// tailnet'teki kaynak adresini yazan tailscale serve koyar.
func (z *Zincir) cihazDenetle(h http.Header) (string, bool) {
	deger, ok := tekBaslik(h, "X-Forwarded-For")
	if !ok {
		return "", false
	}
	adres, err := netip.ParseAddr(deger)
	if err != nil || adres.Zone() != "" {
		return "", false
	}
	cihazID, tamam := z.kimlik.Cihaz(adres.Unmap())
	return cihazID, tamam && cihazID != ""
}

// biletDenetle, bileti harcar. Bilet yalnızca verildiği cihazdan geçer: adresle birlikte
// kopyalanmış bir bilet başka cihazda işe yaramaz.
func (z *Zincir) biletDenetle(hamSorgu, tur, hedef, cihazID string) (kusak uint64, tamam bool) {
	bilet, ok := biletAyikla(hamSorgu)
	if !ok {
		return 0, false
	}
	sahibi, kusak, tamam := z.bilet.BiletKullan(bilet, tur, hedef)
	if !tamam || sahibi != cihazID {
		return 0, false
	}
	return kusak, true
}
