package iterm

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	// ErrIzinBekleniyor: macOS "Yaver iTerm'i denetlemek istiyor" diye sordu, yanıt gelmedi.
	ErrIzinBekleniyor = errors.New("iTerm izni Mac'te onay bekliyor")
	ErrIzinYok        = errors.New("iTerm izni verilmedi")
)

const (
	// izinSuresi boyunca macOS'un sorusu ekranda kalır; komut kesilirse soru da kapanabilir.
	izinSuresi = 2 * time.Minute

	// Betikler sabittir, içlerine hiçbir değer konmaz. Uygulama kimliğiyle seçilir: adı değiştirilmiş olabilir.
	cerezBetigi = `tell application id "com.googlecode.iterm2" to request cookie and key for app named "Yaver"`
	ucBetigi    = `tell application id "com.googlecode.iterm2"
	set cikti to ""
	repeat with p in windows
		repeat with s in tabs of p
			repeat with o in sessions of s
				set cikti to cikti & (tty of o) & " " & (id of o) & linefeed
			end repeat
		end repeat
	end repeat
	return cikti
end tell`
)

var (
	cerezDeseni = regexp.MustCompile(`^([0-9a-fA-F]{32}) ([0-9A-Za-z-]{8,64})$`)
	ucDeseni    = regexp.MustCompile(`(?m)^/dev/(ttys\d+) ([0-9A-Fa-f-]{36})$`)
)

// Betik, bir AppleScript'i çalıştırıp çıktısını döndürür.
type Betik func(ctx context.Context, betik string) (string, error)

func osascript(ctx context.Context, betik string) (string, error) {
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-")
	cmd.Stdin = strings.NewReader(betik)
	var hata strings.Builder
	cmd.Stderr = &hata
	cikti, err := cmd.Output()
	if err != nil {
		// -1743: errAEEventNotPermitted. İleti sistem diline göre değişir, sayı değişmez.
		if strings.Contains(hata.String(), "-1743") {
			return "", ErrIzinYok
		}
		return "", fmt.Errorf("osascript: %w", err)
	}
	return strings.TrimSpace(string(cikti)), nil
}

// calistir, soruyu soran isteğin ömrüne bağlı değildir: telefon beklemekten vazgeçse de soru
// ekranda kalır ve onaylanınca sonraki deneme geçer.
func calistir(ctx context.Context, betik Betik, metin string) (string, error) {
	type sonuc struct {
		cikti string
		err   error
	}
	bitti := make(chan sonuc, 1)
	go func() {
		uzun, iptal := context.WithTimeout(context.WithoutCancel(ctx), izinSuresi)
		defer iptal()
		cikti, err := betik(uzun, metin)
		bitti <- sonuc{cikti, err}
	}()
	select {
	case s := <-bitti:
		return s.cikti, s.err
	case <-ctx.Done():
		return "", ErrIzinBekleniyor
	}
}

// oturumBul, uç birimin (ttys003) iTerm'deki kimliğini verir; o sekme kapandıysa boştur.
func oturumBul(ctx context.Context, betik Betik, uc string) (string, error) {
	cikti, err := calistir(ctx, betik, ucBetigi)
	if err != nil {
		return "", err
	}
	for _, m := range ucDeseni.FindAllStringSubmatch(cikti, -1) {
		if m[1] == uc {
			return m[2], nil
		}
	}
	return "", nil
}

func cerezAl(ctx context.Context, betik Betik) (cerez, anahtar string, err error) {
	cikti, err := calistir(ctx, betik, cerezBetigi)
	if err != nil {
		return "", "", err
	}
	m := cerezDeseni.FindStringSubmatch(cikti)
	if m == nil {
		// Çıktı bir anahtardır; hataya konmaz ki kayda geçmesin.
		return "", "", errors.New("iTerm beklenen anahtarı vermedi")
	}
	return m[1], m[2], nil
}
