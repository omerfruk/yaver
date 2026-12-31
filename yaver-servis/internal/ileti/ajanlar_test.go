package ileti

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/omerfruk/yaver/yaver-servis/internal/ajan"
)

func TestAjanIletileri(t *testing.T) {
	var cikti bytes.Buffer
	yazici := YeniYazici(&cikti)
	for _, i := range []Giden{
		Ajanlar{},
		Ajanlar{Macler: []MacAjanlari{{Cihaz: "nMac", BuMac: true, Ajanlar: []ajan.Ajan{{ID: "orca-a", Kaynak: ajan.KaynakOrca, Ajan: "claude", Durum: ajan.DurumBitti, Baslik: "A & B"}}}}},
		AjanGosterildi{Cihaz: "nMac", ID: "orca-a"},
		AjanGosterildi{Cihaz: "nMac", ID: "orca-a", Burada: true},
	} {
		if err := yazici.Yaz(i); err != nil {
			t.Fatal(err)
		}
	}
	beklenen := `{"tip":"ajanlar","macler":[]}
{"tip":"ajanlar","macler":[{"cihaz":"nMac","buMac":true,"ajanlar":[{"id":"orca-a","kaynak":"orca","ajan":"claude","durum":"bitti","baslik":"A & B"}]}]}
{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-a","burada":false}
{"tip":"ajanGosterildi","cihaz":"nMac","id":"orca-a","burada":true}
`
	if cikti.String() != beklenen {
		t.Fatalf("beklenen\n%s\nalınan\n%s", beklenen, cikti.String())
	}
}

func TestAjanIstekleri(t *testing.T) {
	var cagrilar []string
	isleyiciler := Isleyiciler{
		AjanlariIste: func() error { cagrilar = append(cagrilar, "iste"); return nil },
		AjanGoster:   func(cihaz, id string) error { cagrilar = append(cagrilar, cihaz+"/"+id); return nil },
	}
	girdi := strings.Join([]string{
		`{"tip":"ajanlariIste"}`,
		`{"tip":"ajanGoster","cihaz":"nMac","id":"orca-a"}`,
		`{"tip":"ajanGoster","id":"orca-b"}`,
		`{"tip":"ajanGoster","cihaz":7,"id":"orca-a"}`,
		`{"tip":"ajanGoster","cihaz":"nMac"}`,
		`{"tip":"ajanGoster","id":" "}`,
	}, "\n")
	var cikti bytes.Buffer
	if err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), isleyiciler); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cagrilar, []string{"iste", "nMac/orca-a", "/orca-b"}) {
		t.Fatalf("beklenmeyen çağrılar: %q", cagrilar)
	}
	eksik := `{"tip":"hata","mesaj":"'id' alanı eksik.","istek":"ajanGoster"}` + "\n"
	if beklenen := `{"tip":"hata","mesaj":"'cihaz' alanı metin olmalıdır.","istek":"ajanGoster"}` + "\n" + eksik + eksik; cikti.String() != beklenen {
		t.Fatalf("beklenmeyen hatalar:\n%s", cikti.String())
	}

	cikti.Reset()
	if err := Oku(strings.NewReader(`{"tip":"ajanGoster","id":"a"}`), YeniYazici(&cikti), Isleyiciler{}); err != nil || !strings.Contains(cikti.String(), "Bu özellik henüz yok.") {
		t.Fatalf("işleyicisiz istek hata almalıydı: %v %s", err, cikti.String())
	}
}
