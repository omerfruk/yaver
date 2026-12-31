package api

import (
	"bufio"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Gövde bildirip hiç yollamayan istek, reddedilse de yanıtını almalı ve bağlantısı kapanmalıdır.
// Sunucunun genel okuma süresi yoktur; uçtan önce süre konmasaydı sunucu, okunmayan gövdeyi
// atmak için süresiz bekler, kimliksiz bir süreç de böyle bağlantı biriktirebilirdi.
func TestGovdesiGelmeyenIstekBaglantiTutmaz(t *testing.T) {
	a := yeniAktarim(t)
	sunucu := YeniSunucu(Secenekler{
		Surum:       "0.9.0",
		Arayuz:      fstest.MapFS{"index.html": {Data: []byte(ornekHTML)}},
		Yetki:       testYetkisi(),
		Islemler:    a,
		Ekran:       &sahteEkran{},
		Terminal:    &sahteTerminal{},
		Kayit:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		GovdeSuresi: 50 * time.Millisecond,
		// Yükleme kendi süresini kurar; o da dolunca bağlantı bırakılmalıdır.
		AktarimSuresi: 50 * time.Millisecond,
	})
	dinleyici, err := Dinle(0)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = sunucu.Serve(dinleyici) }()
	t.Cleanup(func() { _ = sunucu.Close() })

	kimlik := "Host: " + testHost + "\r\nX-Forwarded-Host: " + testHost + "\r\nTailscale-User-Login: " + testSahip + "\r\n"
	kaynak := "Origin: https://" + testHost + "\r\n"
	cihaz := "X-Forwarded-For: " + testAdres + "\r\n"
	ornekler := []struct {
		ad, satir, basliklar string
		durum                int
	}{
		{"listede olmayan yol", "POST /yok", kimlik + kaynak, http.StatusForbidden},
		{"kimliksiz", "POST /api/bilet", "Host: " + testHost + "\r\n" + kaynak + "Content-Type: application/json\r\n", http.StatusForbidden},
		{"Funnel", "POST /api/bilet", kimlik + kaynak + "Tailscale-Funnel-Request: ?1\r\n", http.StatusForbidden},
		{"cihazsiz pano", "POST /api/pano", kimlik + kaynak + "Content-Type: text/plain\r\n", http.StatusForbidden},
		{"govdeyi okumayan uc", "GET /api/kimlik", kimlik, http.StatusOK},
		{"bilet", "POST /api/bilet", kimlik + kaynak + cihaz + "Content-Type: application/json\r\n", http.StatusBadRequest},
		{"yukleme turu yanlis", "POST /api/dosyalar?ad=a.txt", kimlik + kaynak + cihaz + "Content-Type: text/plain\r\n", http.StatusBadRequest},
		{"yukleme", "POST /api/dosyalar?ad=a.txt", kimlik + kaynak + cihaz + "Content-Type: application/octet-stream\r\n", http.StatusBadRequest},
	}
	for _, o := range ornekler {
		t.Run(o.ad, func(t *testing.T) {
			t.Parallel()
			for _, govde := range []string{"Content-Length: 1000\r\n", "Transfer-Encoding: chunked\r\n"} {
				baglanti, err := net.Dial("tcp", dinleyici.Addr().String())
				if err != nil {
					t.Fatal(err)
				}
				defer baglanti.Close()
				// Olağan hâlde yanıt onda bir saniyede gelir; sınır yalnızca asılı kalan testi bitirir.
				_ = baglanti.SetDeadline(time.Now().Add(5 * time.Second))
				if _, err := io.WriteString(baglanti, o.satir+" HTTP/1.1\r\n"+o.basliklar+govde+"\r\n"); err != nil {
					t.Fatal(err)
				}
				okuyucu := bufio.NewReader(baglanti)
				yanit, err := http.ReadResponse(okuyucu, nil)
				if err != nil {
					t.Fatalf("%s: yanıt gelmeliydi: %v", strings.TrimSpace(govde), err)
				}
				_, _ = io.Copy(io.Discard, yanit.Body)
				_ = yanit.Body.Close()
				if yanit.StatusCode != o.durum {
					t.Fatalf("%s: beklenen %d, alınan %d", strings.TrimSpace(govde), o.durum, yanit.StatusCode)
				}
				if _, err := okuyucu.ReadByte(); err != io.EOF {
					t.Fatalf("%s: sunucu bağlantıyı kapatmalıydı: %v", strings.TrimSpace(govde), err)
				}
			}
		})
	}
	// Süre dolduktan sonra aynı sunucu olağan isteğe yanıt vermeyi sürdürür.
	t.Run("olagan istek", func(t *testing.T) {
		istek, _ := http.NewRequest(http.MethodPost, "http://"+dinleyici.Addr().String()+"/api/pano", strings.NewReader("merhaba"))
		istek.Host = testHost
		istek.Header.Set("X-Forwarded-Host", testHost)
		istek.Header.Set("Tailscale-User-Login", testSahip)
		istek.Header.Set("Origin", "https://"+testHost)
		istek.Header.Set("X-Forwarded-For", testAdres)
		istek.Header.Set("Content-Type", "text/plain")
		yanit, err := http.DefaultClient.Do(istek)
		if err != nil {
			t.Fatal(err)
		}
		defer yanit.Body.Close()
		if yanit.StatusCode != http.StatusNoContent {
			t.Fatalf("beklenen 204, alınan %d", yanit.StatusCode)
		}
	})
}
