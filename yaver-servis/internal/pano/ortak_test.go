package pano

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// sahteCalistiriciPano, gerçek süreç başlatmadan sahte çalıştırıcıyla Pano kurar.
func sahteCalistiriciPano(t *testing.T, calistir Calistirici, secenekler ...Secenek) *Pano {
	t.Helper()
	if calistir == nil {
		t.Fatalf("sahte çalıştırıcı nil olamaz")
	}
	tum := make([]Secenek, 0, len(secenekler)+1)
	tum = append(tum, CalistiriciIle(calistir))
	tum = append(tum, secenekler...)
	p := Yeni(tum...)
	if p.calistir == nil {
		t.Fatalf("sahte çalıştırıcı korunamadı")
	}
	return p
}

// sahteIkiliPano, her zaman geçici klasördeki sahte ikililerle Pano kurar;
// gerçek macOS pano araçlarına yönelmesini engeller.
func sahteIkiliPano(t *testing.T, kopyala, yapistir string, secenekler ...Secenek) *Pano {
	t.Helper()
	if kopyala == "" || yapistir == "" {
		t.Fatalf("sahte ikili yolları boş olamaz")
	}
	if kopyala == varsayilanKopyalaYolu || yapistir == varsayilanYapistirYolu {
		t.Fatalf("test gerçek pano ikilisiyle çalıştırılamaz")
	}
	tum := make([]Secenek, 0, len(secenekler)+1)
	tum = append(tum, IkiliYollari(kopyala, yapistir))
	tum = append(tum, secenekler...)
	p := Yeni(tum...)
	if p.kopyalaYolu == varsayilanKopyalaYolu || p.yapistirYolu == varsayilanYapistirYolu {
		t.Fatalf("sahte ikili testi gerçek pano aracına yönelmemeli")
	}
	return p
}

// sahteBetikYaz, verilen gövdeyle çalıştırılabilir bir #!/bin/sh betiği oluşturur.
func sahteBetikYaz(t *testing.T, dizin, ad, govde string) string {
	t.Helper()
	yol := filepath.Join(dizin, ad)
	icerik := "#!/bin/sh\n" + govde + "\n"
	if err := os.WriteFile(yol, []byte(icerik), 0o755); err != nil {
		t.Fatalf("sahte betik yazılamadı: %v", err)
	}
	return yol
}

func shTekTirnak(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

type sahtePanoAraclari struct {
	dizin               string
	kopyalaYolu         string
	yapistirYolu        string
	veriDosyasi         string
	kopyalaArgDosyasi   string
	kopyalaOrtamDosyasi string
	kopyalaCalisti      string
	yapistirArgDosyasi  string
	yapistirOrtamDosya  string
	yapistirCalisti     string
}

func yeniSahtePanoAraclari(t *testing.T) sahtePanoAraclari {
	t.Helper()
	return sahtePanoAraclariKur(t, false)
}

func yeniOrtamliSahtePanoAraclari(t *testing.T) sahtePanoAraclari {
	t.Helper()
	return sahtePanoAraclariKur(t, true)
}

func sahtePanoAraclariKur(t *testing.T, ortamiKaydet bool) sahtePanoAraclari {
	t.Helper()
	dizin := t.TempDir()
	a := sahtePanoAraclari{
		dizin:               dizin,
		veriDosyasi:         filepath.Join(dizin, "veri.bin"),
		kopyalaArgDosyasi:   filepath.Join(dizin, "kopyala.arg"),
		kopyalaOrtamDosyasi: filepath.Join(dizin, "kopyala.ortam"),
		kopyalaCalisti:      filepath.Join(dizin, "kopyala.calisti"),
		yapistirArgDosyasi:  filepath.Join(dizin, "yapistir.arg"),
		yapistirOrtamDosya:  filepath.Join(dizin, "yapistir.ortam"),
		yapistirCalisti:     filepath.Join(dizin, "yapistir.calisti"),
	}

	kopyalaOrtamSatiri := ""
	yapistirOrtamSatiri := ""
	if ortamiKaydet {
		kopyalaOrtamSatiri = "/usr/bin/env > " + shTekTirnak(a.kopyalaOrtamDosyasi)
		yapistirOrtamSatiri = "/usr/bin/env > " + shTekTirnak(a.yapistirOrtamDosya)
	}

	kopyalaGovde := fmt.Sprintf(`
printf '1' > %s
: > %s
for a in "$@"; do
  printf '%%s\n' "$a" >> %s
done
%s
/bin/cat > %s
`,
		shTekTirnak(a.kopyalaCalisti),
		shTekTirnak(a.kopyalaArgDosyasi),
		shTekTirnak(a.kopyalaArgDosyasi),
		kopyalaOrtamSatiri,
		shTekTirnak(a.veriDosyasi),
	)

	yapistirGovde := fmt.Sprintf(`
printf '1' > %s
: > %s
for a in "$@"; do
  printf '%%s\n' "$a" >> %s
done
%s
if [ -f %s ]; then
  /bin/cat %s
fi
`,
		shTekTirnak(a.yapistirCalisti),
		shTekTirnak(a.yapistirArgDosyasi),
		shTekTirnak(a.yapistirArgDosyasi),
		yapistirOrtamSatiri,
		shTekTirnak(a.veriDosyasi),
		shTekTirnak(a.veriDosyasi),
	)

	a.kopyalaYolu = sahteBetikYaz(t, dizin, "sahte-kopyala", kopyalaGovde)
	a.yapistirYolu = sahteBetikYaz(t, dizin, "sahte-yapistir", yapistirGovde)
	return a
}

func (a sahtePanoAraclari) sifirla(t *testing.T) {
	t.Helper()
	for _, yol := range []string{
		a.veriDosyasi,
		a.kopyalaArgDosyasi,
		a.kopyalaOrtamDosyasi,
		a.kopyalaCalisti,
		a.yapistirArgDosyasi,
		a.yapistirOrtamDosya,
		a.yapistirCalisti,
	} {
		_ = os.Remove(yol)
	}
}

func dosyaVarMi(yol string) bool {
	_, err := os.Stat(yol)
	return err == nil
}

func satirlariOku(t *testing.T, yol string) []string {
	t.Helper()
	veri, err := os.ReadFile(yol)
	if err != nil {
		t.Fatalf("dosya okunamadı: %v", err)
	}
	metin := strings.TrimSuffix(string(veri), "\n")
	if metin == "" {
		return nil
	}
	return strings.Split(metin, "\n")
}

func ortamHaritasiOku(t *testing.T, yol string) map[string]string {
	t.Helper()
	satirlar := satirlariOku(t, yol)
	harita := make(map[string]string, len(satirlar))
	for _, satir := range satirlar {
		ad, deger, ok := strings.Cut(satir, "=")
		if ok {
			harita[ad] = deger
		}
	}
	return harita
}

// surecOlmesiniBekle, verilen süreç numarasının kısa aralıklı yoklamayla
// sonlandığını doğrular.
func surecOlmesiniBekle(t *testing.T, pid int, sinir time.Duration) {
	t.Helper()
	son := time.Now().Add(sinir)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(son) {
			t.Fatalf("süreç %d süre içinde sonlanmadı (son hata: %v)", pid, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// pidleriOku, betiğin yazdığı süreç numaralarının dosyada oluşmasını bekler.
func pidleriOku(t *testing.T, yol string, beklenen int, sinir time.Duration) []int {
	t.Helper()
	son := time.Now().Add(sinir)
	for {
		veri, err := os.ReadFile(yol)
		if err == nil {
			satirlar := strings.Fields(string(veri))
			if len(satirlar) >= beklenen {
				pidler := make([]int, 0, len(satirlar))
				tamam := true
				for _, s := range satirlar {
					pid, cevirErr := strconv.Atoi(s)
					if cevirErr != nil || pid <= 1 {
						tamam = false
						break
					}
					pidler = append(pidler, pid)
				}
				if tamam {
					return pidler
				}
			}
		}
		if time.Now().After(son) {
			t.Fatalf("süreç numaraları dosyası hazır olmadı")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// surecleriTopla, test düşse bile betiğin arka planda bıraktığı süreçlerin
// geliştiricinin makinesinde kalmamasını sağlar.
func surecleriTopla(t *testing.T, pidDosyasi string) {
	t.Helper()
	t.Cleanup(func() {
		veri, err := os.ReadFile(pidDosyasi)
		if err != nil {
			return
		}
		for _, alan := range strings.Fields(string(veri)) {
			if pid, err := strconv.Atoi(alan); err == nil && pid > 1 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})
}

// hataSizintiDenetle, hata zincirinin hiçbir biçimlendirmesinde yasaklı
// metinlerin (içerik, stderr, yol) geçmediğini doğrular.
func hataSizintiDenetle(t *testing.T, err error, yasaklar ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("hata bekleniyordu, nil döndü")
	}
	for mevcut := err; mevcut != nil; mevcut = errors.Unwrap(mevcut) {
		bicimler := []string{
			fmt.Sprintf("%v", mevcut),
			fmt.Sprintf("%+v", mevcut),
			fmt.Sprintf("%#v", mevcut),
		}
		for _, bicim := range bicimler {
			for _, yasak := range yasaklar {
				if yasak != "" && strings.Contains(bicim, yasak) {
					t.Fatalf("hata metni yasaklı bilgi sızdırdı (%q): %s", yasak, bicim)
				}
			}
		}
	}
}
