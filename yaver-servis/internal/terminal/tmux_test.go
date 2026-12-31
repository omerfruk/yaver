package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestErrTmuxYokYonetimIslemlerinde(t *testing.T) {
	t.Parallel()

	y := Yeni(TmuxYolu("/yok/tmux"), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	ctx := context.Background()

	if _, err := y.Listele(ctx); !errors.Is(err, ErrTmuxYok) {
		t.Errorf("Listele = %v, beklenen ErrTmuxYok", err)
	}
	if err := y.Olustur(ctx, "deneme"); !errors.Is(err, ErrTmuxYok) {
		t.Errorf("Olustur = %v, beklenen ErrTmuxYok", err)
	}
	if err := y.Bitir(ctx, "deneme"); !errors.Is(err, ErrTmuxYok) {
		t.Errorf("Bitir = %v, beklenen ErrTmuxYok", err)
	}
	if err := y.FareAc(ctx, "deneme"); !errors.Is(err, ErrTmuxYok) {
		t.Errorf("FareAc = %v, beklenen ErrTmuxYok", err)
	}
}

func TestOlusturVeCalismaDizini(t *testing.T) {
	t.Parallel()

	yal, y, ev := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	if err := y.Olustur(ctx, "ana"); err != nil {
		t.Fatalf("Olustur başarısız: %v", err)
	}

	isaret := yal.calistir(t, "display-message", "-p", "-t", "=ana:", "#{@yaver}")
	if isaret != "1" {
		t.Fatalf("@yaver = %q, beklenen \"1\"", isaret)
	}

	gercekEv, err := filepath.EvalSymlinks(ev)
	if err != nil {
		t.Fatalf("EvalSymlinks başarısız: %v", err)
	}
	dizin := yal.calistir(t, "display-message", "-p", "-t", "=ana:", "#{pane_current_path}")
	gercekDizin, err := filepath.EvalSymlinks(dizin)
	if err != nil {
		gercekDizin = dizin
	}
	if gercekDizin != gercekEv {
		t.Errorf("oturum çalışma dizini ev klasörüyle uyuşmuyor")
	}

	if err := y.Olustur(ctx, "ana"); !errors.Is(err, ErrOturumVar) {
		t.Fatalf("ikinci Olustur = %v, beklenen ErrOturumVar", err)
	}
}

func TestBitirVeBizimDenetimi(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	// Sunucu henüz yokken Bitir -> ErrOturumYok.
	if err := y.Bitir(ctx, "yok"); !errors.Is(err, ErrOturumYok) {
		t.Fatalf("sunucu yokken Bitir = %v, beklenen ErrOturumYok", err)
	}

	// Elle açılan oturum baştan durur: bizimki biterken sunucu kapanmasın, yoksa
	// ardından gelen ölçüm komutu kapanan sunucuya denk gelebilir.
	yal.calistir(t, "new-session", "-d", "-s", "elle")

	// Bizim oturumu aç ve bitir.
	if err := y.Olustur(ctx, "bizim"); err != nil {
		t.Fatalf("Olustur başarısız: %v", err)
	}
	if err := y.Bitir(ctx, "bizim"); err != nil {
		t.Fatalf("Bitir(bizim) başarısız: %v", err)
	}
	if _, err := yal.dene("has-session", "-t", "=bizim"); err == nil {
		t.Fatalf("bizim oturum bitirilmedi")
	}

	// Elle açılan oturum bitirilemez, yaşamaya devam eder.
	if err := y.Bitir(ctx, "elle"); !errors.Is(err, ErrBizimDegil) {
		t.Fatalf("Bitir(elle) = %v, beklenen ErrBizimDegil", err)
	}
	if _, err := yal.dene("has-session", "-t", "=elle"); err != nil {
		t.Fatalf("elle açılan oturum silinmemeliydi: %v", err)
	}

	// Sunucu varken olmayan oturum -> ErrOturumYok.
	if err := y.Bitir(ctx, "yok"); !errors.Is(err, ErrOturumYok) {
		t.Fatalf("sunucu varken olmayan oturumda Bitir = %v, beklenen ErrOturumYok", err)
	}

	// Baglan ile elle açılan oturuma bağlanıp kapatınca hâlâ Bizim=false kalır.
	bElle, err := y.Baglan(ctx, "elle", 80, 24)
	if err != nil {
		t.Fatalf("Baglan(elle) başarısız: %v", err)
	}
	_ = bElle.Close()

	// Baglan'ın kendi açtığı oturum Bizim=true olur.
	bYeni, err := y.Baglan(ctx, "baglanla", 80, 24)
	if err != nil {
		t.Fatalf("Baglan(baglanla) başarısız: %v", err)
	}
	_ = bYeni.Close()

	oturumlar, err := y.Listele(ctx)
	if err != nil {
		t.Fatalf("Listele başarısız: %v", err)
	}
	bizimDurum := make(map[string]bool)
	for _, o := range oturumlar {
		bizimDurum[o.Ad] = o.Bizim
	}
	if bizimDurum["elle"] {
		t.Errorf("elle açılan oturum Baglan sonrası Bizim=true oldu")
	}
	if !bizimDurum["baglanla"] {
		t.Errorf("Baglan ile açılan oturum Bizim=false kaldı")
	}
}

func TestAdDegistir(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()
	if _, err := y.AdDegistir(ctx, "yok", "yeni"); !errors.Is(err, ErrOturumYok) {
		t.Fatalf("sunucu yokken AdDegistir = %v, beklenen ErrOturumYok", err)
	}
	yal.calistir(t, "new-session", "-d", "-s", "elle")
	if err := y.Olustur(ctx, "bizim"); err != nil {
		t.Fatal(err)
	}
	b, err := y.Baglan(ctx, "bizim", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = b.Close() }()
	ok := yeniOkuyucu(b, yal)
	yaz(t, b, "printf 'BAG_%s\\n' OK\n")
	ok.bekle(t, "BAG_OK", 15*time.Second)

	kimlik, err := y.AdDegistir(ctx, "bizim", "derleme")
	if err != nil || kimlik == "" || kimlik != b.Kimlik() {
		t.Fatalf("kimlik değişmemeliydi: %q, bağlantınınki %q, %v", kimlik, b.Kimlik(), err)
	}
	liste, err := y.Listele(ctx)
	if err != nil || len(liste) != 2 {
		t.Fatalf("iki oturum bekleniyordu: %v %v", liste, err)
	}
	i := slices.IndexFunc(liste, func(o OturumBilgisi) bool { return o.Kimlik == kimlik })
	if i < 0 || liste[i].Ad != "derleme" || !liste[i].Bizim || liste[i].Bagli != 1 {
		t.Fatalf("oturum yeni adıyla, bağlı ve bizim kalmalıydı: %+v", liste)
	}
	// Bağlı olan istemci oturumda kalır.
	yaz(t, b, "printf 'HALA_%s\\n' ACIK\n")
	ok.bekle(t, "HALA_ACIK", 15*time.Second)

	for _, o := range []struct {
		ad, yeni string
		hata     error
	}{
		{"derleme", "derleme", nil},
		{"derleme", "elle", ErrOturumVar},
		{"bizim", "yeni", ErrOturumYok},
		{"elle", "yeni", ErrBizimDegil},
		{"elle", "elle", ErrBizimDegil},
	} {
		if _, err := y.AdDegistir(ctx, o.ad, o.yeni); !errors.Is(err, o.hata) {
			t.Errorf("AdDegistir(%s, %s) = %v, beklenen %v", o.ad, o.yeni, err, o.hata)
		}
	}
	if adlar := yal.calistir(t, "list-sessions", "-F", "#{session_name}"); adlar != "derleme\nelle" {
		t.Fatalf("reddedilen istek ad değiştirmemeliydi: %q", adlar)
	}
}

func TestOnekTuzagi(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	if err := y.Olustur(ctx, "abc"); err != nil {
		t.Fatalf("Olustur(abc) başarısız: %v", err)
	}
	yal.calistir(t, "set-option", "-g", "mouse", "off")
	yal.calistir(t, "set-option", "-t", "=abc:", "mouse", "off")

	// Yalnızca abc varken ab önek olarak eşleşmemeli.
	if err := y.Bitir(ctx, "ab"); !errors.Is(err, ErrOturumYok) {
		t.Fatalf("Bitir(ab) = %v, beklenen ErrOturumYok", err)
	}
	if _, err := yal.dene("has-session", "-t", "=abc"); err != nil {
		t.Fatalf("abc oturumu zarar gördü: %v", err)
	}

	if _, err := y.AdDegistir(ctx, "ab", "yeni"); !errors.Is(err, ErrOturumYok) {
		t.Fatalf("AdDegistir(ab) = %v, beklenen ErrOturumYok", err)
	}
	if _, err := yal.dene("has-session", "-t", "=abc"); err != nil {
		t.Fatalf("abc oturumunun adı değişti: %v", err)
	}

	// Baglan("ab") ayrı bir ab oturumu açmalıdır.
	b, err := y.Baglan(ctx, "ab", 80, 24)
	if err != nil {
		t.Fatalf("Baglan(ab) başarısız: %v", err)
	}
	_ = b.Close()

	if _, err := yal.dene("has-session", "-t", "=ab"); err != nil {
		t.Fatalf("ayrı ab oturumu açılmadı: %v", err)
	}
	if _, err := yal.dene("has-session", "-t", "=abc"); err != nil {
		t.Fatalf("abc oturumu kayboldu: %v", err)
	}

	// Sahte tmux ile her -t değerinin tam ad ya da kimlik olduğunu doğrula.
	sahte := yeniSahteTmux(t, `
for a in "$@"; do
  if [ "$a" = "list-sessions" ]; then
    printf '$3|1700000000|0|1|1700000000|1|ab\n'
    exit 0
  fi
done
exit 0
`)
	ys := Yeni(TmuxYolu(sahte.Yol), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	_ = ys.Olustur(ctx, "ab")
	_ = ys.Bitir(ctx, "ab")
	_, _ = ys.AdDegistir(ctx, "ab", "yeni")
	_ = ys.FareAc(ctx, "3-1700000000")
	if bs, err := ys.Baglan(ctx, "ab", 80, 24); err == nil {
		_ = bs.Close()
	}

	hedefSayisi := 0
	for _, cagri := range sahte.cagrilar(t) {
		for i := 0; i < len(cagri)-1; i++ {
			if cagri[i] == "-t" {
				hedefSayisi++
				hedef := cagri[i+1]
				if hedef != "=ab" && hedef != "=ab:" && hedef != "$3:" {
					t.Errorf("beklenmeyen -t hedefi: %q (çağrı: %v)", hedef, cagri)
				}
			}
		}
	}
	if hedefSayisi < 5 {
		t.Fatalf("en az 5 tane -t hedefi bekleniyordu, bulunan: %d", hedefSayisi)
	}
}

func TestListele(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	// Sunucu yokken boş ama nil olmayan dilim dönmeli.
	bos, err := y.Listele(ctx)
	if err != nil {
		t.Fatalf("sunucu yokken Listele hata döndü: %v", err)
	}
	if bos == nil || len(bos) != 0 {
		t.Fatalf("sunucu yokken Listele = %#v, beklenen boş (nil olmayan) dilim", bos)
	}

	if err := y.Olustur(ctx, "bizim"); err != nil {
		t.Fatalf("Olustur başarısız: %v", err)
	}
	yal.calistir(t, "new-session", "-d", "-s", "cokpencere")
	yal.calistir(t, "new-window", "-t", "=cokpencere:")

	// @yaver tam "1" olmayan değerler bizim sayılmamalı.
	yal.calistir(t, "new-session", "-d", "-s", "on_isaret")
	yal.calistir(t, "set-option", "-t", "=on_isaret:", "@yaver", "10")
	yal.calistir(t, "new-session", "-d", "-s", "evet_isaret")
	yal.calistir(t, "set-option", "-t", "=evet_isaret:", "@yaver", "evet")

	// Geçersiz adlar gizlenmeli ve hata çıkarmamalı.
	yal.calistir(t, "new-session", "-d", "-s", "bos luk")
	yal.calistir(t, "new-session", "-d", "-s", "x|1|2|1|sahte")
	yal.calistir(t, "new-session", "-d", "-s", "türkçe")

	b, err := y.Baglan(ctx, "bizim", 80, 24)
	if err != nil {
		t.Fatalf("Baglan başarısız: %v", err)
	}
	ok := yeniOkuyucu(b, yal)
	yaz(t, b, "printf 'BAG_%s\\n' OK\n")
	ok.bekle(t, "BAG_OK", 15*time.Second)

	var bulunan map[string]OturumBilgisi
	bekleKosul(t, 15*time.Second, "bizim oturumunda Bagli==1 olması", func() bool {
		liste, err := y.Listele(ctx)
		if err != nil {
			return false
		}
		bulunan = make(map[string]OturumBilgisi, len(liste))
		for _, o := range liste {
			bulunan[o.Ad] = o
		}
		return bulunan["bizim"].Bagli == 1
	})
	_ = b.Close()

	if len(bulunan) != 4 {
		t.Fatalf("beklenen 4 geçerli oturum, bulunan %d", len(bulunan))
	}
	for _, gizli := range []string{"bos luk", "x|1|2|1|sahte", "türkçe", "sahte"} {
		if _, varMi := bulunan[gizli]; varMi {
			t.Errorf("geçersiz adlı oturum listede görünüyor: %q", gizli)
		}
	}

	bizim := bulunan["bizim"]
	if !bizim.Bizim || bizim.Pencere != 1 {
		t.Errorf("bizim oturum bilgileri yanlış: %+v", bizim)
	}
	if bizim.Olusturma.Location() != time.UTC || bizim.Olusturma.Nanosecond() != 0 {
		t.Errorf("Olusturma UTC tam saniye değil: %v", bizim.Olusturma)
	}
	if fark := time.Since(bizim.Olusturma); fark < -5*time.Second || fark > time.Minute {
		t.Errorf("Olusturma zamanı makul değil: %v", bizim.Olusturma)
	}

	if bizim.Hareket.Before(bizim.Olusturma) || time.Since(bizim.Hareket) < -5*time.Second {
		t.Errorf("son hareket açılıştan sonra olmalıydı: %v", bizim.Hareket)
	}

	cok := bulunan["cokpencere"]
	if cok.Bizim || cok.Pencere != 2 || cok.Bagli != 0 {
		t.Errorf("cokpencere bilgileri yanlış: %+v", cok)
	}
	if bulunan["on_isaret"].Bizim {
		t.Errorf("@yaver=10 bizim sayıldı")
	}
	if bulunan["evet_isaret"].Bizim {
		t.Errorf("@yaver=evet bizim sayıldı")
	}

	// JSON alan adlarını doğrula.
	hamJSON, err := json.Marshal(bizim)
	if err != nil {
		t.Fatalf("json.Marshal başarısız: %v", err)
	}
	var alanlar map[string]any
	if err := json.Unmarshal(hamJSON, &alanlar); err != nil {
		t.Fatalf("json.Unmarshal başarısız: %v", err)
	}
	for _, anahtar := range []string{"ad", "kimlik", "olusturma", "bagli", "bizim", "pencere", "hareket"} {
		if _, varMi := alanlar[anahtar]; !varMi {
			t.Errorf("JSON çıktısında %q alanı eksik", anahtar)
		}
	}
	if len(alanlar) != 7 {
		t.Errorf("JSON çıktısında beklenenden fazla alan var: %d", len(alanlar))
	}

	// İzin hatası boş liste değil gerçek hata vermelidir; stderr metni sızmamalıdır.
	sahteIzin := yeniSahteTmux(t, `
echo "error connecting to /tmp/tmux-0/default (Permission denied)" >&2
exit 1
`)
	yIzin := Yeni(TmuxYolu(sahteIzin.Yol), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))
	if _, err := yIzin.Listele(ctx); err == nil {
		t.Fatalf("izin hatasında Listele hata vermeliydi")
	} else if strings.Contains(err.Error(), "Permission denied") || strings.Contains(err.Error(), "/tmp/tmux-0") {
		t.Errorf("hata metnine stderr veya yol sızdı: %q", err.Error())
	}
}

func TestFareAcYalnizcaHedefOturumuEtkiler(t *testing.T) {
	t.Parallel()

	yal, y, _ := yeniYalitilmisYonetici(t)
	ctx := context.Background()

	if err := y.Olustur(ctx, "bir"); err != nil {
		t.Fatalf("Olustur(bir) başarısız: %v", err)
	}
	if err := y.Olustur(ctx, "iki"); err != nil {
		t.Fatalf("Olustur(iki) başarısız: %v", err)
	}
	yal.calistir(t, "set-option", "-g", "mouse", "off")

	liste, err := y.Listele(ctx)
	if err != nil || len(liste) != 2 {
		t.Fatalf("iki oturum bekleniyordu: %v %v", liste, err)
	}
	kimlik := liste[slices.IndexFunc(liste, func(o OturumBilgisi) bool { return o.Ad == "bir" })].Kimlik
	if err := y.FareAc(ctx, kimlik); err != nil {
		t.Fatalf("FareAc(bir) başarısız: %v", err)
	}

	if deger := yal.calistir(t, "show-options", "-t", "=bir:", "-v", "mouse"); deger != "on" {
		t.Errorf("bir oturumu mouse = %q, beklenen on", deger)
	}
	if genel := yal.calistir(t, "show-options", "-g", "-v", "mouse"); genel != "off" {
		t.Errorf("genel mouse = %q, beklenen off (-g verilmiş olabilir)", genel)
	}
	if iki := yal.calistir(t, "show-options", "-t", "=iki:", "mouse"); strings.Contains(iki, "on") {
		t.Errorf("iki oturumu fare ayarı etkilenmiş: %q", iki)
	}

	// Olmayan oturumda FareAc -> ErrOturumYok.
	for _, kimlik := range []string{"", "yok", "999-1", "=bir", "-1"} {
		if err := y.FareAc(ctx, kimlik); !errors.Is(err, ErrOturumYok) {
			t.Errorf("FareAc(%q) = %v, beklenen ErrOturumYok", kimlik, err)
		}
	}
}

func TestSoketVeAyarSecenekleri(t *testing.T) {
	t.Parallel()

	sahteGovde := `
for a in "$@"; do
  if [ "$a" = "list-sessions" ]; then
    printf '$3|1700000000|0|1|1700000000|1|deneme\n'
    exit 0
  fi
done
exit 0
`
	ctx := context.Background()

	t.Run("soket ve ayar verildiğinde başa eklenir", func(t *testing.T) {
		t.Parallel()
		sahte := yeniSahteTmux(t, sahteGovde)
		y := Yeni(
			TmuxYolu(sahte.Yol),
			SoketAdi("ozel-soket"),
			AyarDosyasi("/dev/null"),
			OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")),
		)

		_, _ = y.Listele(ctx)
		_ = y.Olustur(ctx, "deneme")
		_ = y.Bitir(ctx, "deneme")
		_, _ = y.AdDegistir(ctx, "deneme", "yeni")
		_ = y.FareAc(ctx, "3-1700000000")
		if b, err := y.Baglan(ctx, "deneme", 80, 24); err == nil {
			<-b.Bitti()
			_ = b.Close()
		}

		cagrilar := sahte.cagrilar(t)
		// Listele(1) + Olustur(1) + Bitir(2: list+kill) + AdDegistir(2: list+rename) + FareAc(1) +
		// Baglan(3: new+list+attach) = 10
		if len(cagrilar) != 10 {
			t.Fatalf("beklenen 10 tmux çağrısı, gelen %d", len(cagrilar))
		}
		for i, c := range cagrilar {
			if len(c) < 5 || c[0] != "-L" || c[1] != "ozel-soket" || c[2] != "-f" || c[3] != "/dev/null" || c[4] != "-u" {
				t.Errorf("%d. çağrı beklenen önekle başlamadı: %v", i, c)
			}
		}
	})

	t.Run("soket ve ayar boşsa hiç verilmez", func(t *testing.T) {
		t.Parallel()
		sahte := yeniSahteTmux(t, sahteGovde)
		y := Yeni(
			TmuxYolu(sahte.Yol),
			OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")),
		)

		_, _ = y.Listele(ctx)
		_ = y.Olustur(ctx, "deneme")
		_ = y.Bitir(ctx, "deneme")
		_, _ = y.AdDegistir(ctx, "deneme", "yeni")
		_ = y.FareAc(ctx, "3-1700000000")
		if b, err := y.Baglan(ctx, "deneme", 80, 24); err == nil {
			<-b.Bitti()
			_ = b.Close()
		}

		cagrilar := sahte.cagrilar(t)
		if len(cagrilar) != 10 {
			t.Fatalf("beklenen 10 tmux çağrısı, gelen %d", len(cagrilar))
		}
		for i, c := range cagrilar {
			if len(c) < 2 || c[0] != "-u" {
				t.Errorf("%d. çağrı -u ile başlamadı: %v", i, c)
			}
			for _, a := range c {
				if a == "-L" || a == "-f" {
					t.Errorf("%d. çağrıda beklenmeyen %s seçeneği var: %v", i, a, c)
				}
			}
		}
	})
}

func TestAsiliTmuxZamanAsimiVeIptal(t *testing.T) {
	t.Parallel()

	asiliBetik := func(t *testing.T) (yol, betikPidDosya, torunPidDosya string) {
		t.Helper()
		klasor := t.TempDir()
		yol = filepath.Join(klasor, "asili-tmux")
		betikPidDosya = filepath.Join(klasor, "betik.pid")
		torunPidDosya = filepath.Join(klasor, "torun.pid")
		icerik := "#!/bin/sh\n" +
			"echo $$ > \"" + betikPidDosya + "\"\n" +
			"sleep 60 &\n" +
			"echo $! > \"" + torunPidDosya + "\"\n" +
			"wait\n"
		if err := os.WriteFile(yol, []byte(icerik), 0o700); err != nil {
			t.Fatalf("asılı sahte tmux yazılamadı: %v", err)
		}
		return yol, betikPidDosya, torunPidDosya
	}

	t.Run("komut süresi dolunca Listele ve Baglan döner", func(t *testing.T) {
		t.Parallel()
		yol, _, _ := asiliBetik(t)
		y := Yeni(
			TmuxYolu(yol),
			KabukYolu("/bin/sh"),
			KomutSuresi(300*time.Millisecond),
			OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")),
		)

		baslangic := time.Now()
		if _, err := y.Listele(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Listele = %v, beklenen DeadlineExceeded", err)
		}
		b, err := y.Baglan(context.Background(), "asili", 80, 24)
		if b != nil {
			_ = b.Close()
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Baglan = %v, beklenen DeadlineExceeded", err)
		}
		if gecen := time.Since(baslangic); gecen > 5*time.Second {
			t.Errorf("iki zaman aşımı çok uzun sürdü: %v", gecen)
		}
	})

	// Süre dolunca da aynı yol işler; burada iptal kullanılır, çünkü yüklü makinede
	// betik pid dosyalarını yazamadan süresi dolabilir ve test kararsızlaşır.
	t.Run("iptalde süreç ve torunu öldürülür", func(t *testing.T) {
		t.Parallel()
		yol, betikPidDosya, torunPidDosya := asiliBetik(t)
		y := Yeni(
			TmuxYolu(yol),
			KabukYolu("/bin/sh"),
			KomutSuresi(30*time.Second),
			OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")),
		)

		ctx, iptal := context.WithCancel(context.Background())
		defer iptal()
		sonuc := make(chan error, 1)
		go func() {
			_, err := y.Listele(ctx)
			sonuc <- err
		}()

		betikPid := pidDosyasiniBekle(t, betikPidDosya, 10*time.Second)
		torunPid := pidDosyasiniBekle(t, torunPidDosya, 10*time.Second)
		iptal()
		select {
		case err := <-sonuc:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("Listele = %v, beklenen Canceled", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatalf("iptalden sonra Listele dönmedi")
		}
		surecOlmesiniBekle(t, betikPid, 15*time.Second)
		surecOlmesiniBekle(t, torunPid, 15*time.Second)
	})

	t.Run("baştan iptal edilmiş ctx süreç başlatmaz", func(t *testing.T) {
		t.Parallel()
		sahte := yeniSahteTmux(t, "exit 0")
		y := Yeni(TmuxYolu(sahte.Yol), OrtamKurucu(kucukOrtam(t.TempDir(), "en_US.UTF-8")))

		ctx, iptal := context.WithCancel(context.Background())
		iptal()

		if _, err := y.Listele(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("Listele(iptal) = %v, beklenen Canceled", err)
		}
		if b, err := y.Baglan(ctx, "deneme", 80, 24); !errors.Is(err, context.Canceled) {
			if b != nil {
				_ = b.Close()
			}
			t.Errorf("Baglan(iptal) = %v, beklenen Canceled", err)
		}
		if len(sahte.cagrilar(t)) != 0 {
			t.Fatalf("iptal edilmiş ctx ile süreç başlatıldı")
		}
	})
}

func TestBaglanTmuxCalismaDiziniVeBoyutArgumanlari(t *testing.T) {
	t.Parallel()

	ev := geciciEv(t)
	gercekEv, err := filepath.EvalSymlinks(ev)
	if err != nil {
		t.Fatalf("EvalSymlinks başarısız: %v", err)
	}
	dizinKayit := filepath.Join(t.TempDir(), "dizinler.log")
	sahte := yeniSahteTmux(t, `pwd -P >> "`+dizinKayit+`"
exit 0`)

	y := Yeni(
		TmuxYolu(sahte.Yol),
		KabukYolu("/bin/sh"),
		OrtamKurucu(kucukOrtam(ev, "en_US.UTF-8")),
	)

	b, err := y.Baglan(context.Background(), "dizinboyut", 92, 31)
	if err != nil {
		t.Fatalf("Baglan başarısız: %v", err)
	}
	<-b.Bitti()
	if err := b.Close(); err != nil {
		t.Fatalf("Close başarısız: %v", err)
	}

	veri, err := os.ReadFile(dizinKayit)
	if err != nil {
		t.Fatalf("dizin kaydı okunamadı: %v", err)
	}
	satirlar := strings.Split(strings.TrimSpace(string(veri)), "\n")
	if len(satirlar) != 3 {
		t.Fatalf("beklenen 3 çalışma dizini satırı, gelen %d", len(satirlar))
	}
	for i, satir := range satirlar {
		gercekSatir, err := filepath.EvalSymlinks(satir)
		if err != nil {
			gercekSatir = satir
		}
		if gercekSatir != gercekEv {
			t.Errorf("%d. tmux çağrısının çalışma dizini ev klasörü değil", i+1)
		}
	}

	cagrilar := sahte.cagrilar(t)
	if len(cagrilar) != 3 {
		t.Fatalf("beklenen 3 tmux çağrısı, gelen %d", len(cagrilar))
	}
	ilk := cagrilar[0]
	xBulundu, yBulundu := false, false
	for i := 0; i < len(ilk)-1; i++ {
		if ilk[i] == "-x" && ilk[i+1] == "92" {
			xBulundu = true
		}
		if ilk[i] == "-y" && ilk[i+1] == "31" {
			yBulundu = true
		}
	}
	if !xBulundu || !yBulundu {
		t.Errorf("ilk Baglan çağrısında -x 92 -y 31 yok: %v", ilk)
	}
}

// Son oturumu biten sunucu kapanırken gelen istek geçici olarak düşer; kullanıcı
// "bitir" deyip hemen yenisini açtığında hata görmemelidir.
func TestGeciciAcilisHatasindaYenidenDenenir(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	// Sahte tmux ilk kacKez çağrıda verilen iletiyle düşer, sonra başarılı olur.
	kur := func(t *testing.T, ileti string, kacKez int) (*sahteTmux, *Yonetici) {
		t.Helper()
		sayac := filepath.Join(t.TempDir(), "sayac")
		sahte := yeniSahteTmux(t, `echo x >> "`+sayac+`"
if [ "$(wc -l < "`+sayac+`")" -le `+strconv.Itoa(kacKez)+` ]; then
	echo "`+ileti+`" >&2
	exit 1
fi
exit 0`)
		return sahte, Yeni(TmuxYolu(sahte.Yol), KabukYolu("/bin/sh"), OrtamKurucu(kucukOrtam(t.TempDir(), "")))
	}

	for _, ileti := range []string{
		"server exited unexpectedly",
		"no server running on /tmp/ornek",
		"error connecting to /tmp/ornek (Connection refused)",
		"create window failed: fork failed: Device not configured",
	} {
		sahte, y := kur(t, ileti, 1)
		if err := y.Olustur(ctx, "yeni"); err != nil {
			t.Errorf("%q sonrası Olustur = %v, beklenen nil", ileti, err)
		}
		if n := len(sahte.cagrilar(t)); n != 2 {
			t.Errorf("%q sonrası %d çağrı yapıldı, beklenen 2", ileti, n)
		}
	}

	sahte, y := kur(t, "server exited unexpectedly", 1)
	b, err := y.Baglan(ctx, "yeni", 80, 24)
	if err != nil {
		t.Fatalf("Baglan = %v, beklenen nil", err)
	}
	<-b.Bitti()
	_ = b.Close()
	if n := len(sahte.cagrilar(t)); n != 4 {
		t.Errorf("Baglan %d çağrı yaptı, beklenen 4 (iki açma denemesi, liste ve istemci)", n)
	}

	sahte, y = kur(t, "server exited unexpectedly", 1000)
	if err := y.Olustur(ctx, "yeni"); err == nil {
		t.Errorf("hiç açılmayan sunucuda Olustur nil döndü")
	}
	if n := len(sahte.cagrilar(t)); n != enCokAcmaDenemesi {
		t.Errorf("%d kez denendi, beklenen %d", n, enCokAcmaDenemesi)
	}

	sahte, y = kur(t, "error connecting to /tmp/ornek (Permission denied)", 1)
	if err := y.Olustur(ctx, "yeni"); err == nil {
		t.Errorf("izin hatasında Olustur nil döndü")
	}
	if n := len(sahte.cagrilar(t)); n != 1 {
		t.Errorf("izin hatası %d kez denendi, beklenen 1", n)
	}
}
