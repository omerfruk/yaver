package ileti

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

const testParola = "çok-Gizli:Parola 7"

func TestEkranGirisiGidenIletiler(t *testing.T) {
	parola := []byte(testParola)
	b64 := base64.StdEncoding.EncodeToString(parola)
	for _, o := range []struct {
		ileti    Giden
		beklenen string
	}{
		{EkranGirisiIste{Istek: "7"}, `{"tip":"ekranGirisiIste","istek":"7"}`},
		{EkranGirisiSil{Neden: GirisGecersiz}, `{"tip":"ekranGirisiSil","neden":"gecersiz"}`},
		{EkranGirisiSil{Neden: GirisUnutuldu}, `{"tip":"ekranGirisiSil","neden":"unutuldu"}`},
		{EkranGirisiSakla{Kullanici: "mac-kullanicisi", Parola: parola}, `{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"` + b64 + `"}`},
		// Ad satırı bölemez: tırnak ve satır sonu kaçırılır.
		{EkranGirisiSakla{Kullanici: "a\"b\n", Parola: []byte("x")}, `{"tip":"ekranGirisiSakla","kullanici":"a\"b\n","parola":"eA=="}`},
	} {
		var cikti bytes.Buffer
		if err := YeniYazici(&cikti).Yaz(o.ileti); err != nil {
			t.Fatal(err)
		}
		if cikti.String() != o.beklenen+"\n" {
			t.Errorf("beklenen %s, alınan %s", o.beklenen, cikti.String())
		}
	}
	// Yazıldıktan sonra iletinin taşıdığı parola bellekten silinir.
	if !bytes.Equal(parola, make([]byte, len(parola))) {
		t.Fatalf("yazılan iletinin parolası silinmeliydi: %q", parola)
	}
}

func TestEkranGirisiGelenIletiler(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte(testParola))
	var olanlar []string
	isleyiciler := Isleyiciler{
		EkranGirisi: func(kayitli bool) error {
			olanlar = append(olanlar, fmt.Sprint("durum ", kayitli))
			return nil
		},
		EkranGirisiYaniti: func(istek, kullanici string, parola []byte) error {
			olanlar = append(olanlar, fmt.Sprintf("yanit %s %q %q", istek, kullanici, parola))
			return nil
		},
	}
	girdi := strings.Join([]string{
		`{"tip":"ekranGirisi","kayitli":true}`,
		`{"tip":"ekranGirisi","kayitli":false}`,
		`{"tip":"ekranGirisi"}`,
		`{"tip":"ekranGirisi","kayitli":"evet"}`,
		`{"tip":"ekranGirisiYaniti","istek":"3","kullanici":"mac-kullanicisi","parola":"` + b64 + `"}`,
		`{"tip":"ekranGirisiYaniti","istek":"4"}`,
		// Yarım ya da bozuk yanıt "kayıt yok" sayılır; bekleyen bağlantı süresini beklemez.
		`{"tip":"ekranGirisiYaniti","istek":"5","kullanici":"mac-kullanicisi"}`,
		`{"tip":"ekranGirisiYaniti","istek":"6","parola":"` + b64 + `"}`,
		`{"tip":"ekranGirisiYaniti","istek":"7","kullanici":"mac-kullanicisi","parola":"` + testParola + `"}`,
		`{"tip":"ekranGirisiYaniti","istek":"8","kullanici":7,"parola":"` + b64 + `"}`,
		`{"tip":"ekranGirisiYaniti","kullanici":"mac-kullanicisi","parola":"` + b64 + `"}`,
	}, "\n") + "\n"

	var cikti bytes.Buffer
	if err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), isleyiciler); err != nil {
		t.Fatal(err)
	}
	beklenen := []string{
		"durum true", "durum false",
		fmt.Sprintf("yanit 3 %q %q", "mac-kullanicisi", testParola),
		`yanit 4 "" ""`, `yanit 5 "" ""`, `yanit 6 "" ""`, `yanit 7 "" ""`, `yanit 8 "" ""`,
	}
	if strings.Join(olanlar, "\n") != strings.Join(beklenen, "\n") {
		t.Fatalf("beklenen:\n%s\nalınan:\n%s", strings.Join(beklenen, "\n"), strings.Join(olanlar, "\n"))
	}
	hatalar := `{"tip":"hata","mesaj":"'kayitli' alanı eksik.","istek":"ekranGirisi"}
{"tip":"hata","mesaj":"'kayitli' alanı mantıksal değer olmalıdır.","istek":"ekranGirisi"}
{"tip":"hata","mesaj":"'istek' alanı eksik.","istek":"ekranGirisiYaniti"}
`
	if cikti.String() != hatalar {
		t.Fatalf("beklenen hatalar:\n%s\nalınan:\n%s", hatalar, cikti.String())
	}
	// Hata iletileri gelen satırı ya da alanlarını geri yazmaz.
	for _, iz := range []string{testParola, "Gizli", b64, "mac-kullanicisi"} {
		if strings.Contains(cikti.String(), iz) {
			t.Fatalf("hata iletisinde %q olmamalıydı", iz)
		}
	}
}

func TestEkranGirisiIsleyicisiYoksa(t *testing.T) {
	var cikti bytes.Buffer
	girdi := `{"tip":"ekranGirisi","kayitli":true}` + "\n" + `{"tip":"ekranGirisiYaniti","istek":"1"}` + "\n"
	if err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), Isleyiciler{}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(cikti.String(), "Bu özellik henüz yok.") != 2 {
		t.Fatalf("işleyicisi olmayan ileti söylenmeliydi: %s", cikti.String())
	}
}
