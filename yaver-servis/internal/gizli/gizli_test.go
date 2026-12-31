package gizli

import (
	"bytes"
	"strings"
	"testing"
)

func TestGidipGelir(t *testing.T) {
	for _, deger := range []string{"a", "çok-Gizli:Parola 7", strings.Repeat("x", Azami)} {
		ham := Ekle(nil, []byte(deger))
		cozulen, tamam := Coz(ham)
		if !tamam || string(cozulen) != deger {
			t.Fatalf("%q geri gelmeliydi: %q %v", deger, cozulen, tamam)
		}
	}
}

func TestBozukDegerKabulEdilmez(t *testing.T) {
	for _, ham := range []string{``, `"`, `""`, `abc`, `"düz metin"`, `"YQ=="x`, `"YQ\u003d\u003d"`, `null`, `12`,
		string(Ekle(nil, bytes.Repeat([]byte("x"), Azami+1)))} {
		if veri, tamam := Coz([]byte(ham)); tamam {
			t.Fatalf("%.40q kabul edilmemeliydi: %q", ham, veri)
		}
	}
}

func TestSilKapasiteninTamaminiSifirlar(t *testing.T) {
	veri := []byte("parola-ve-artani")
	kisa := veri[:6]
	Sil(kisa)
	if !bytes.Equal(veri, make([]byte, len(veri))) {
		t.Fatalf("dilimin arkasındaki bellek de silinmeliydi: %q", veri)
	}
	Sil(nil)
}
