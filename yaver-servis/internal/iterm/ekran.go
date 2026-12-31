package iterm

import (
	"strconv"
	"strings"

	"github.com/omerfruk/yaver/yaver-servis/internal/ayna"
)

// tampon, GetBufferResponse'un kullanılan kısmıdır.
type tampon struct {
	durum            uint64
	satirlar         []string
	bas              int64 // ilk satırın terminalin başından beri sırası
	imlecX           int
	imlecY           int64
	imlecBiliniyorMu bool
}

func tamponCoz(b []byte) (t tampon, err error) {
	err = alanlar(b, func(a alan) error {
		switch a.no {
		case 1:
			t.durum = a.sayi
		case 3:
			satir, err := satirCoz(a.veri)
			t.satirlar = append(t.satirlar, satir)
			return err
		case 4:
			x, y, err := konumCoz(a.veri)
			t.imlecX, t.imlecY, t.imlecBiliniyorMu = int(x), y, true
			return err
		case 6: // WindowedCoordRange > CoordRange > başlangıç
			return alanlar(a.veri, func(a alan) error {
				if a.no != 1 {
					return nil
				}
				return alanlar(a.veri, func(a alan) (err error) {
					if a.no == 1 {
						_, t.bas, err = konumCoz(a.veri)
					}
					return err
				})
			})
		}
		return nil
	})
	return t, err
}

func konumCoz(b []byte) (x, y int64, err error) {
	err = alanlar(b, func(a alan) error {
		switch a.no {
		case 1:
			x = int64(a.sayi)
		case 2:
			y = int64(a.sayi)
		}
		return nil
	})
	return x, y, err
}

// azamiHucre, bozuk bir iletideki yineleme sayısının belleği doldurmasını önler.
const azamiHucre = 4096

// satirCoz, satırı renk dizileriyle yazıya çevirir. Yazı ve biçim ayrı ayrı, hücre sayısıyla gelir.
func satirCoz(b []byte) (string, error) {
	var metin []rune
	var boylar []int      // hücre başına karakter
	var bicimler []string // hücre başına renk dizisi
	err := alanlar(b, func(a alan) error {
		switch a.no {
		case 1:
			metin = []rune(ayna.Temizle(string(a.veri)))
		case 2:
			boy, kez := 1, 1
			err := alanlar(a.veri, func(a alan) error {
				switch a.no {
				case 1:
					boy = int(min(a.sayi, 64))
				case 2:
					kez = int(min(a.sayi, azamiHucre))
				}
				return nil
			})
			for range min(kez, azamiHucre-len(boylar)) {
				boylar = append(boylar, boy)
			}
			return err
		case 4:
			bicim, kez, err := bicimCoz(a.veri)
			for range min(kez, azamiHucre-len(bicimler)) {
				bicimler = append(bicimler, bicim)
			}
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	var y strings.Builder
	onceki := ""
	for hucre := 0; len(metin) > 0; hucre++ {
		boy := 1
		if hucre < len(boylar) {
			boy = min(boylar[hucre], len(metin))
		} else if len(boylar) > 0 {
			// Sayılan hücreler bitti; kalan yazı bir hücreye karşılık gelmiyor.
			break
		}
		bicim := ""
		if hucre < len(bicimler) {
			bicim = bicimler[hucre]
		}
		if boy > 0 && bicim != onceki {
			y.WriteString("\x1b[0" + bicim + "m")
			onceki = bicim
		}
		y.WriteString(string(metin[:boy]))
		metin = metin[boy:]
	}
	return y.String(), nil
}

// CellStyle'daki aç/kapa niteliklerin terminaldeki karşılıkları.
var nitelikler = map[int]string{9: ";1", 10: ";2", 11: ";3", 12: ";5", 13: ";4", 14: ";9", 15: ";8", 16: ";7"}

func bicimCoz(b []byte) (bicim string, kez int, err error) {
	kez = 1
	var y strings.Builder
	ters := false
	err = alanlar(b, func(a alan) error {
		switch a.no {
		case 1, 5:
			y.WriteString(renkOnEki(a.no == 1) + "5;" + strconv.FormatUint(min(a.sayi, 255), 10))
		case 2, 6:
			// 3, "varsayılanın tersi": yazıya zeminin, zemine yazının rengi verilir.
			ters = ters || a.sayi == 3
		case 3, 7:
			var r [3]uint64
			err := alanlar(a.veri, func(a alan) error {
				if a.no <= 3 {
					r[a.no-1] = min(a.sayi, 255)
				}
				return nil
			})
			y.WriteString(renkOnEki(a.no == 3) + "2")
			for _, n := range r {
				y.WriteString(";" + strconv.FormatUint(n, 10))
			}
			return err
		case 16:
			ters = ters || a.sayi != 0
		case 22:
			kez = int(min(a.sayi, azamiHucre))
		default:
			if kod := nitelikler[a.no]; kod != "" && a.sayi != 0 {
				y.WriteString(kod)
			}
		}
		return nil
	})
	if ters {
		y.WriteString(nitelikler[16])
	}
	return y.String(), kez, err
}

func renkOnEki(yazi bool) string {
	if yazi {
		return ";38;"
	}
	return ";48;"
}

type boyut struct{ sutun, satir int }

// boyutBul, ListSessionsResponse'ta oturumu arar: pencere > sekme > iç içe bölmeler. Kapanan
// oturum listede yoktur.
func boyutBul(b []byte, oturum string) (bulunan boyut, varMi bool, err error) {
	ozet := func(b []byte) error {
		var kimlik string
		var boy boyut
		err := alanlar(b, func(a alan) error {
			switch a.no {
			case 1:
				kimlik = string(a.veri)
			case 3:
				g, y, err := konumCoz(a.veri)
				boy = boyut{int(g), int(y)}
				return err
			}
			return nil
		})
		if kimlik == oturum {
			bulunan, varMi = boy, true
		}
		return err
	}
	var dugum func(b []byte, derinlik int) error
	dugum = func(b []byte, derinlik int) error {
		if derinlik > 32 {
			return errBozuk
		}
		return alanlar(b, func(a alan) error {
			if a.no != 2 {
				return nil
			}
			return alanlar(a.veri, func(a alan) error {
				switch a.no {
				case 1:
					return ozet(a.veri)
				case 2:
					return dugum(a.veri, derinlik+1)
				}
				return nil
			})
		})
	}
	err = alanlar(b, func(a alan) error {
		switch a.no {
		case 1:
			return alanlar(a.veri, func(a alan) error {
				if a.no != 1 {
					return nil
				}
				return alanlar(a.veri, func(a alan) error {
					switch a.no {
					case 3:
						return dugum(a.veri, 0)
					case 6:
						return ozet(a.veri)
					case 12:
						return alanlar(a.veri, func(a alan) error {
							if a.no == 1 {
								return ozet(a.veri)
							}
							return nil
						})
					}
					return nil
				})
			})
		case 2:
			return ozet(a.veri)
		}
		return nil
	})
	return bulunan, varMi, err
}
