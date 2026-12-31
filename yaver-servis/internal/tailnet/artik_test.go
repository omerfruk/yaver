package tailnet

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestPidDosyasiIzinlerIcerikVeSahiplik(t *testing.T) {
	klasor := filepath.Join(t.TempDir(), "alt-klasor")
	if err := pidDosyasiYaz(klasor, 12345); err != nil {
		t.Fatalf("pidDosyasiYaz hatası: %v", err)
	}

	klasorBilgi, err := os.Stat(klasor)
	if err != nil {
		t.Fatalf("klasör bilgisi alınamadı: %v", err)
	}
	if izin := klasorBilgi.Mode().Perm(); izin != 0o700 {
		t.Fatalf("klasör izni 0700 beklendi, alınan %o", izin)
	}

	dosyaYolu := pidDosyasiYolu(klasor)
	dosyaBilgi, err := os.Stat(dosyaYolu)
	if err != nil {
		t.Fatalf("dosya bilgisi alınamadı: %v", err)
	}
	if izin := dosyaBilgi.Mode().Perm(); izin != 0o600 {
		t.Fatalf("dosya izni 0600 beklendi, alınan %o", izin)
	}

	veri, err := os.ReadFile(dosyaYolu)
	if err != nil {
		t.Fatalf("dosya okunamadı: %v", err)
	}
	if string(veri) != "12345\n" {
		t.Fatalf("dosya içeriği %q, beklenen %q", string(veri), "12345\n")
	}

	// Başka bir sayı yazılmışsa silinmemeli.
	if err := pidDosyasiSil(klasor, 99999); err != nil {
		t.Fatalf("pidDosyasiSil hatası: %v", err)
	}
	if _, err := os.Stat(dosyaYolu); err != nil {
		t.Fatalf("başka pid için dosya silinmemeliydi: %v", err)
	}

	// Kendi numaramızsa silinmeli.
	if err := pidDosyasiSil(klasor, 12345); err != nil {
		t.Fatalf("pidDosyasiSil hatası: %v", err)
	}
	if _, err := os.Stat(dosyaYolu); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dosya silinmeliydi, alınan: %v", err)
	}
}

func TestArtikTemizleOnKosullar(t *testing.T) {
	t.Run("klasor yoksa hata", func(t *testing.T) {
		ist := Yeni(CLIYoluIle(testCLIYolu), CalistiriciIle(&sahteCalistirici{}))
		if err := ist.ArtikTemizle(); err == nil {
			t.Fatalf("klasörsüz ArtikTemizle hata dönmeliydi")
		}
	})

	t.Run("serve acikken dokunmaz ve hata doner", func(t *testing.T) {
		surec := yeniSahteSurec(6001, false)
		ist, sc, klasor := yeniServeDuzeni(t, surec)
		sc.psIslevi = func(context.Context) ([]byte, error) {
			return fmt.Appendf(nil, "6001 1 6001 %d Mon Dec 28 10:10:28 2020 %s serve --https=7443 http://127.0.0.1:7717\n", os.Getuid(), testCLIYolu), nil
		}
		if err := ist.ServeAc(context.Background(), 7717, nil); err != nil {
			t.Fatalf("ServeAc hatası: %v", err)
		}
		if err := ist.ArtikTemizle(); err == nil {
			t.Fatalf("serve açıkken ArtikTemizle hata dönmeliydi")
		}
		if len(sc.sinyalCagrilari) != 0 {
			t.Fatalf("açık oturumun sürecine sinyal yollandı: %+v", sc.sinyalCagrilari)
		}
		pidDosyasiDogrula(t, klasor, 6001)
		_ = ist.ServeKapat()
		surec.bekleSayisiDogrula(t)
	})
}

func TestArtikTemizleTablosu(t *testing.T) {
	const testUID = 501
	dosyaZamani := time.Date(2026, 12, 28, 10, 10, 28, 0, time.UTC)
	tarihAyni := "Mon Dec 28 10:10:28 2026"
	tarihSonra := "Mon Dec 28 10:10:35 2026"

	psSatir := func(pid, ppid, pgid, uid int, tarih, komut string) string {
		return fmt.Sprintf("%5d %5d %5d %5d %s     %s\n", pid, ppid, pgid, uid, tarih, komut)
	}

	bizimKomut := "/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --https=7443 http://127.0.0.1:7717"
	sarmalayiciKomut := "/bin/sh /usr/local/bin/tailscale serve --https=7443 http://127.0.0.1:7717"
	yabanciSatir := psSatir(1, 0, 1, 0, tarihAyni, "/sbin/launchd")

	type senaryo struct {
		ad                string
		dosyaYok          bool
		dosyaIcerigi      string
		psYanitlari       func(cagriNo int, sinyaller []sinyalKaydi) ([]byte, error)
		beklenenSinyaller []sinyalKaydi
		dosyaKalmali      bool
		beklenenHata      error
		hataBeklenir      bool
	}

	senaryolar := []senaryo{
		{
			ad:           "bizim surec SIGTERM ile kapanir",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(cagriNo int, _ []sinyalKaydi) ([]byte, error) {
				if cagriNo == 1 {
					return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, bizimKomut)), nil
				}
				return []byte(yabanciSatir), nil
			},
			beklenenSinyaller: []sinyalKaydi{{pid: 16593, sinyal: syscall.SIGTERM}},
		},
		{
			ad:       "dosya yok",
			dosyaYok: true,
		},
		{
			ad:           "bozuk icerik",
			dosyaIcerigi: "degil-sayi\n",
		},
		{
			ad:           "pid sifir",
			dosyaIcerigi: "0\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(psSatir(555, 1, 0, testUID, tarihAyni, bizimKomut)), nil
			},
		},
		{
			ad:           "pid eksi bir",
			dosyaIcerigi: "-1\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(psSatir(555, 1, -1, testUID, tarihAyni, bizimKomut)), nil
			},
		},
		{
			ad:           "pid bir",
			dosyaIcerigi: "1\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(psSatir(555, 1, 1, testUID, tarihAyni, bizimKomut)), nil
			},
		},
		{
			ad:           "ayni numara baska komut",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, "/usr/bin/sleep 60")), nil
			},
		},
		{
			ad:           "baska kapi 7444",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				komut := "/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --https=7444 http://127.0.0.1:7717"
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, komut)), nil
			},
		},
		{
			ad:           "baska kapi 74430",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				komut := "/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --https=74430 http://127.0.0.1:7717"
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, komut)), nil
			},
		},
		{
			ad:           "baska kullanici",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, 502, tarihAyni, bizimKomut)), nil
			},
		},
		{
			ad:           "dosyadan sonra baslamis surec",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihSonra, bizimKomut)), nil
			},
		},
		{
			ad:           "sahibi yasayan surec ErrBaskaServis",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 888, 16593, testUID, tarihAyni, bizimKomut)), nil
			},
			dosyaKalmali: true,
			beklenenHata: ErrBaskaServis,
		},
		{
			ad:           "vim argumaninda gecen komut",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, "vim serve --https=7443 http://127.0.0.1:7717")), nil
			},
		},
		{
			ad:           "sonunda fazladan arguman",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, bizimKomut+" fazladan")), nil
			},
		},
		{
			ad:           "baska CLI yolu",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				komut := "/baska/bin/tailscale serve --https=7443 http://127.0.0.1:7717"
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, komut)), nil
			},
		},
		{
			ad:           "izinli olmayan yorumlayici caffeinate sinyal yok",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				komut := "/usr/bin/caffeinate " + bizimKomut
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, komut)), nil
			},
		},
		{
			ad:           "sarmalayici ve cocuk ikisine de sinyal",
			dosyaIcerigi: "2101\n",
			psYanitlari: func(cagriNo int, _ []sinyalKaydi) ([]byte, error) {
				if cagriNo == 1 {
					return []byte(yabanciSatir +
						psSatir(2101, 1, 2101, testUID, tarihAyni, sarmalayiciKomut) +
						psSatir(2102, 2101, 2101, testUID, tarihAyni, bizimKomut)), nil
				}
				return []byte(yabanciSatir), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 2101, sinyal: syscall.SIGTERM},
				{pid: 2102, sinyal: syscall.SIGTERM},
			},
		},
		{
			ad:           "yalniz cocuk kalmis",
			dosyaIcerigi: "2101\n",
			psYanitlari: func(cagriNo int, _ []sinyalKaydi) ([]byte, error) {
				if cagriNo == 1 {
					return []byte(yabanciSatir +
						psSatir(2102, 1, 2101, testUID, tarihAyni, bizimKomut)), nil
				}
				return []byte(yabanciSatir), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 2102, sinyal: syscall.SIGTERM},
			},
		},
		{
			// Kullanıcının kendi başlattığı, komutu bizimkiyle birebir aynı süreç.
			ad:           "ayni komut baska grupta",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(777, 1, 777, testUID, tarihAyni, bizimKomut)), nil
			},
		},
		{
			// Port ile ardındaki argüman birlikte beş karakteri geçmiyor.
			ad:           "kisa portun ardinda fazladan arguman",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				komut := "/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --https=7443 http://127.0.0.1:80 -x"
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, komut)), nil
			},
		},
		{
			ad:           "gruptaki yabanci surece dokunulmaz",
			dosyaIcerigi: "2101\n",
			psYanitlari: func(cagriNo int, _ []sinyalKaydi) ([]byte, error) {
				yabanciGrup := psSatir(2103, 1, 2101, testUID, tarihAyni, "/usr/bin/baska-program")
				if cagriNo == 1 {
					return []byte(yabanciSatir +
						psSatir(2101, 1, 2101, testUID, tarihAyni, bizimKomut) +
						yabanciGrup), nil
				}
				return []byte(yabanciSatir + yabanciGrup), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 2101, sinyal: syscall.SIGTERM},
			},
		},
		{
			ad:           "SIGTERM direnen surece SIGKILL",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(_ int, sinyaller []sinyalKaydi) ([]byte, error) {
				for _, s := range sinyaller {
					if s.sinyal == syscall.SIGKILL {
						return []byte(yabanciSatir), nil
					}
				}
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, bizimKomut)), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 16593, sinyal: syscall.SIGTERM},
				{pid: 16593, sinyal: syscall.SIGKILL},
			},
		},
		{
			ad:           "SIGTERM sonrasi numara baska surece gecmis SIGKILL yok",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(cagriNo int, _ []sinyalKaydi) ([]byte, error) {
				if cagriNo == 1 {
					return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, bizimKomut)), nil
				}
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihSonra, "/usr/bin/yeni-surec")), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 16593, sinyal: syscall.SIGTERM},
			},
		},
		{
			ad:           "SIGKILL sonrasi bile olmeyen surec dosya kalir",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte(yabanciSatir + psSatir(16593, 1, 16593, testUID, tarihAyni, bizimKomut)), nil
			},
			beklenenSinyaller: []sinyalKaydi{
				{pid: 16593, sinyal: syscall.SIGTERM},
				{pid: 16593, sinyal: syscall.SIGKILL},
			},
			dosyaKalmali: true,
			hataBeklenir: true,
		},
		{
			ad:           "ps hatasi dosya durur sinyal yok",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return nil, &KomutHatasi{Kod: 1, Stderr: "ps basarisiz"}
			},
			dosyaKalmali: true,
			hataBeklenir: true,
		},
		{
			ad:           "ayristirilamayan ps ciktisi dosya durur sinyal yok",
			dosyaIcerigi: "16593\n",
			psYanitlari: func(int, []sinyalKaydi) ([]byte, error) {
				return []byte("gecersiz ps satiri\n"), nil
			},
			dosyaKalmali: true,
			hataBeklenir: true,
		},
	}

	for _, s := range senaryolar {
		t.Run(s.ad, func(t *testing.T) {
			klasor := t.TempDir()
			dosyaYolu := pidDosyasiYolu(klasor)
			if !s.dosyaYok {
				if err := os.WriteFile(dosyaYolu, []byte(s.dosyaIcerigi), 0o600); err != nil {
					t.Fatalf("pid dosyası yazılamadı: %v", err)
				}
				if err := os.Chtimes(dosyaYolu, dosyaZamani, dosyaZamani); err != nil {
					t.Fatalf("dosya zamanı ayarlanamadı: %v", err)
				}
			}

			var psSayisi atomic.Int32
			sc := &sahteCalistirici{}
			sc.psIslevi = func(context.Context) ([]byte, error) {
				n := int(psSayisi.Add(1))
				sc.kilit.Lock()
				sinyaller := slices.Clone(sc.sinyalCagrilari)
				sc.kilit.Unlock()
				if s.psYanitlari != nil {
					return s.psYanitlari(n, sinyaller)
				}
				return []byte(yabanciSatir), nil
			}

			ist := testIstemcisi(t, sc, KlasorIle(klasor))
			ist.uidGetir = func() int { return testUID }

			err := ist.ArtikTemizle()
			if s.beklenenHata != nil {
				if !errors.Is(err, s.beklenenHata) {
					t.Fatalf("beklenen hata %v, alınan %v", s.beklenenHata, err)
				}
			} else if s.hataBeklenir {
				if err == nil {
					t.Fatalf("hata bekleniyordu, nil alındı")
				}
			} else if err != nil {
				t.Fatalf("beklenmeyen hata: %v", err)
			}

			sc.kilit.Lock()
			alinanSinyaller := slices.Clone(sc.sinyalCagrilari)
			sc.kilit.Unlock()
			if !slices.Equal(alinanSinyaller, s.beklenenSinyaller) {
				t.Fatalf("sinyaller = %+v, beklenen %+v", alinanSinyaller, s.beklenenSinyaller)
			}

			_, statErr := os.Stat(dosyaYolu)
			dosyaVar := statErr == nil
			if !s.dosyaYok && dosyaVar != s.dosyaKalmali {
				t.Fatalf("dosya var=%v, beklenen kalmalı=%v", dosyaVar, s.dosyaKalmali)
			}
			sc.offKullanilmadiginiDogrula(t)
		})
	}
}
