package yetki

import "net/http"

const (
	// Ret yanıtındaki CSP tailnet adını taşımaz; DNS yeniden bağlama yapan yabancı bir sayfa
	// kendi 403 yanıtının başlıklarını okuyabilir.
	sikiCSP = "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

	azamiBildirimYontem = 16
	azamiBildirimYol    = 200
)

var govdeIzinYok = []byte("{\"hata\":\"izin-yok\",\"mesaj\":\"Bu isteğe izin verilmiyor.\"}\n")

func sikiBasliklariYaz(h http.Header) {
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-site")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Vary", "Origin")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", sikiCSP)
}

// cspOlustur, geçen yanıtlar için CSP metnini tek noktadan kurar.
//
// Gevşek olan iki yönerge üçüncü taraf kitaplıklar içindir: xterm.js `<style>` öğesi üretir ve
// `style` özniteliği yazar; noVNC, JPEG parçalarını ve fare imlecini `data:` adresiyle çizer.
// script-src, default-src ile aynı olsa da yazılır: default-src bir gün gevşerse betik
// onunla birlikte gevşemesin.
func cspOlustur(sonek, kapiEki string) string {
	baglanti := "'self'"
	if sonek != "" {
		adres := "*." + sonek + kapiEki
		baglanti += " https://" + adres + " wss://" + adres
	}
	return "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src " + baglanti + "; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
}

func onIstekYanitla(w http.ResponseWriter, yontemler string) {
	h := w.Header()
	h.Set("Access-Control-Allow-Methods", yontemler)
	h.Set("Access-Control-Allow-Headers", "Content-Type")
	h.Set("Access-Control-Max-Age", "600")
	w.WriteHeader(http.StatusNoContent)
}

func (z *Zincir) reddet(w http.ResponseWriter, neden RedNedeni, yontem, yol string) {
	if z.redBildir != nil {
		z.redBildir(neden, kirp(yontem, azamiBildirimYontem), kirp(yol, azamiBildirimYol))
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write(govdeIzinYok)
}

func kirp(s string, azami int) string {
	if len(s) <= azami {
		return s
	}
	return s[:azami]
}
