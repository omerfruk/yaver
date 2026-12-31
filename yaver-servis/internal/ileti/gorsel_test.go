package ileti

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestCihazGorseli(t *testing.T) {
	resim := []byte("\x89PNG\r\n\x1a\nornek")
	b64 := base64.StdEncoding.EncodeToString(resim)
	var gelenler [][]byte
	girdi := strings.Join([]string{
		`{"tip":"cihazGorseli","png":"` + b64 + `"}`,
		`{"tip":"cihazGorseli"}`,
		`{"tip":"cihazGorseli","png":null}`,
		`{"tip":"cihazGorseli","png":""}`,
		`{"tip":"cihazGorseli","png":"%%%"}`,
		`{"tip":"cihazGorseli","png":7}`,
	}, "\n") + "\n"
	var cikti bytes.Buffer
	err := Oku(strings.NewReader(girdi), YeniYazici(&cikti), Isleyiciler{CihazGorseli: func(png []byte) error {
		gelenler = append(gelenler, png)
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	// Okunan satır işlendikten sonra silinir; resim onun parçası olmamalıdır.
	if len(gelenler) != 1 || !bytes.Equal(gelenler[0], resim) {
		t.Fatalf("beklenen tek resim, alınan %q", gelenler)
	}
	hata := `{"tip":"hata","mesaj":"'png' alanı eksik ya da bozuk.","istek":"cihazGorseli"}` + "\n"
	if cikti.String() != strings.Repeat(hata, 5) {
		t.Fatalf("beklenen beş hata, alınan:\n%s", cikti.String())
	}
}
