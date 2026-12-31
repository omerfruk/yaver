// Package gizli, Mac parolasını iletilerde taşır ve işi bitince bellekten siler.
//
// Parola JSON'da UTF-8 baytlarının base64'ü olarak durur. Düz metin olsaydı çözücü onu
// değiştirilemeyen bir metne (string) kopyalardı ve o kopya silinemezdi; bayt dilimi silinir.
package gizli

import "encoding/base64"

// Azami, kabul edilen en uzun gizli değerdir; bozuk bir ileti belleği doldurmasın.
const Azami = 1024

// Coz, JSON'daki tırnaklı base64 değerini baytlara çevirir. Kaçış içeren, boş ya da sınırı
// aşan değer kabul edilmez.
func Coz(ham []byte) ([]byte, bool) {
	if len(ham) < 2 || ham[0] != '"' || ham[len(ham)-1] != '"' {
		return nil, false
	}
	ic := ham[1 : len(ham)-1]
	boy := base64.StdEncoding.DecodedLen(len(ic))
	if len(ic) == 0 || boy > Azami+2 {
		return nil, false
	}
	veri := make([]byte, boy)
	n, err := base64.StdEncoding.Decode(veri, ic)
	if err != nil || n == 0 || n > Azami {
		Sil(veri)
		return nil, false
	}
	return veri[:n], true
}

// Ekle, veriyi tırnaklı base64 olarak hedefin sonuna yazar.
func Ekle(hedef, veri []byte) []byte {
	hedef = append(hedef, '"')
	hedef = base64.StdEncoding.AppendEncode(hedef, veri)
	return append(hedef, '"')
}

// Sil, dilimin gösterdiği belleği sıfırlar. Çöp toplayıcının taşıdığı ya da işletim
// sisteminin diske yazdığı kopyalara ulaşamaz; yapılabilenin hepsi budur.
func Sil(veri []byte) {
	clear(veri[:cap(veri)])
}
