package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"time"
)

const (
	anasayfaDosyasi    = "index.html"
	telefonIkonDosyasi = "ikon-180.png"
)

// telefonIkonYollari, sayfada yazmasa da iOS'un ikon için kendiliğinden yokladığı adlardır.
// Listede olmasalar her yoklama 403 alıp ret kaydını kirletirdi. Hepsi aynı ikona çıkar;
// /favicon.ico da PNG döner, tarayıcı uzantıya değil türe bakar. Boylar: iOS 27 240,
// öncekiler iPhone'da 120, iPad'de 152 ister; başka boy yine 403 alır.
var telefonIkonYollari = []string{
	"/favicon.ico",
	"/apple-touch-icon.png",
	"/apple-touch-icon-precomposed.png",
	"/apple-touch-icon-120x120.png",
	"/apple-touch-icon-120x120-precomposed.png",
	"/apple-touch-icon-152x152.png",
	"/apple-touch-icon-152x152-precomposed.png",
	"/apple-touch-icon-240x240.png",
	"/apple-touch-icon-240x240-precomposed.png",
}

// icerikTurleri elle tutulur: mime.TypeByExtension sistemin tablosuna bakar, aynı ikili
// başka bir Mac'te farklı tür yollayabilirdi. nosniff yüzünden yanlış tür dosyayı çalışmaz kılar.
var icerikTurleri = map[string]string{
	".html":        "text/html; charset=utf-8",
	".js":          "text/javascript; charset=utf-8",
	".mjs":         "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json; charset=utf-8",
	".webmanifest": "application/manifest+json",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".ico":         "image/x-icon",
	".woff2":       "font/woff2",
	".wasm":        "application/wasm",
	".txt":         "text/plain; charset=utf-8",
	".md":          "text/plain; charset=utf-8",
}

func icerikTuru(dosya string) string {
	if path.Base(dosya) == "manifest.json" {
		return icerikTurleri[".webmanifest"]
	}
	if tur, varMi := icerikTurleri[path.Ext(dosya)]; varMi {
		return tur
	}
	return "application/octet-stream"
}

// arayuzUclari, dosya sistemindeki her dosyayı uç listesine ekler: yeni bir arayüz dosyası
// Go koduna dokunmadan sunulur, listede olmayan yol ise yine 403 alır. Dosyalar açılışta
// okunur; eksik ya da adı yola yazılamayan dosya ilk istekte değil burada durdurur.
func arayuzUclari(dosyalar fs.FS) []uc {
	var uclar []uc
	anasayfaVar := false
	err := fs.WalkDir(dosyalar, ".", func(dosya string, girdi fs.DirEntry, err error) error {
		if err != nil || girdi.IsDir() {
			return err
		}
		if dosya == logoListesi {
			return nil // logoUclari sunar
		}
		icerik, err := fs.ReadFile(dosyalar, dosya)
		if err != nil {
			return err
		}
		yollar := []string{"/" + dosya}
		switch dosya {
		case anasayfaDosyasi:
			anasayfaVar = true
			yollar = append(yollar, "/")
		case telefonIkonDosyasi:
			yollar = append(yollar, telefonIkonYollari...)
		}
		for _, yol := range yollar {
			uclar = append(uclar, dosyaUcu(yol, dosya, icerik))
		}
		return nil
	})
	if err != nil {
		panic(fmt.Sprintf("api: arayüz dosyaları okunamadı: %v", err))
	}
	if !anasayfaVar {
		panic("api: arayüzde " + anasayfaDosyasi + " yok")
	}
	return uclar
}

func dosyaSun(dosya string, icerik []byte) http.HandlerFunc {
	tur := icerikTuru(dosya)
	ozet := sha256.Sum256(icerik)
	etiket := `"` + hex.EncodeToString(ozet[:16]) + `"`
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", tur)
		// Servis güncellenince telefon eski arayüzde kalmasın diye her açılışta sorulur;
		// etiket sayesinde değişmeyen dosya yeniden inmez.
		h.Set("Cache-Control", "no-cache")
		h.Set("ETag", etiket)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(icerik))
	}
}
