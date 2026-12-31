package denetim

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// kapiSuresi, bu Mac'in kendisine bağlanmak için fazlasıyla yeterlidir; dolması kapının
// kapalı olduğunu değil, dinleyenin yanıt veremediğini gösterir.
const kapiSuresi = 300 * time.Millisecond

// Yaver.app'in altında PATH yalnızca sistem dizinlerini içerir; Homebrew'un yerlerine ayrıca bakılır.
var tmuxAdaylari = []string{
	"/opt/homebrew/bin/tmux",
	"/usr/local/bin/tmux",
}

// Varsayilan, denetimi bu Mac'in kendisine bağlar.
func Varsayilan(tailscale TailscaleDurumu) Bagimliliklar {
	return Bagimliliklar{
		Tailscale: tailscale,
		KapiAcik: func(ctx context.Context, kapi int) (bool, error) {
			return kapiyaBak(ctx, kapi, new(net.Dialer).DialContext)
		},
		TmuxVar: func() bool { return tmuxVar(tmuxAdaylari) },
	}
}

type baglayici func(ctx context.Context, ag, adres string) (net.Conn, error)

// kapiyaBak bağlanır ve tek bayt göndermeden kapatır. "localhost" yerine adres yazılır, çünkü
// Yaver bu kapılara 127.0.0.1'den bağlanır; yalnızca ::1'i dinleyen bir süreç işine yaramaz.
func kapiyaBak(ctx context.Context, kapi int, baglan baglayici) (bool, error) {
	ctx, iptal := context.WithTimeout(ctx, kapiSuresi)
	defer iptal()

	adres := netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(kapi))
	baglanti, err := baglan(ctx, "tcp", adres.String())
	if errors.Is(err, syscall.ECONNREFUSED) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_ = baglanti.Close()
	return true, nil
}

func tmuxVar(adaylar []string) bool {
	for _, aday := range adaylar {
		if calistirilabilir(aday) {
			return true
		}
	}
	// LookPath çalıştırma iznine de bakar; göreli PATH girdisinde bulduğunu hatayla döndürür.
	_, err := exec.LookPath("tmux")
	return err == nil
}

func calistirilabilir(yol string) bool {
	bilgi, err := os.Stat(yol)
	return err == nil && bilgi.Mode().IsRegular() && bilgi.Mode()&0o111 != 0
}
