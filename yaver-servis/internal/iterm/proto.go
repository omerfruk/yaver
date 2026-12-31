package iterm

import (
	"encoding/binary"
	"errors"
)

// iTerm'in iletileri protobuf'tur. Kullanılan birkaç alan için kitaplık eklenmedi; yalnızca bu
// dosyadakiler okunur ve yazılır, bilinmeyen alan atlanır (proto/api.proto, sürüm 1.26).

var errBozuk = errors.New("iTerm'in iletisi okunamadı")

type alan struct {
	no   int
	sayi uint64
	veri []byte
}

// alanlar, iletinin alanlarını sırayla verir.
func alanlar(b []byte, ver func(alan) error) error {
	for len(b) > 0 {
		etiket, n := binary.Uvarint(b)
		if n <= 0 || etiket>>3 == 0 || etiket>>3 > 1<<29-1 {
			return errBozuk
		}
		b = b[n:]
		a := alan{no: int(etiket >> 3)}
		switch etiket & 7 {
		case 0:
			if a.sayi, n = binary.Uvarint(b); n <= 0 {
				return errBozuk
			}
			b = b[n:]
		case 1, 5:
			boy := 8
			if etiket&7 == 5 {
				boy = 4
			}
			if len(b) < boy {
				return errBozuk
			}
			b = b[boy:]
		case 2:
			boy, n := binary.Uvarint(b)
			if n <= 0 || boy > uint64(len(b)-n) {
				return errBozuk
			}
			a.veri, b = b[n:n+int(boy)], b[n+int(boy):]
		default:
			return errBozuk
		}
		if err := ver(a); err != nil {
			return err
		}
	}
	return nil
}

func sayiEkle(b []byte, no int, sayi int64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(b, uint64(no)<<3), uint64(sayi))
}

func veriEkle[T string | []byte](b []byte, no int, veri T) []byte {
	b = binary.AppendUvarint(b, uint64(no)<<3|2)
	return append(binary.AppendUvarint(b, uint64(len(veri))), veri...)
}
