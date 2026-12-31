[← Yaver](../README.md)

# Geliştirme

Gerekenler: Go 1.27, Xcode 27 (Swift 6.4), testler için Node 22 ya da yenisi ve
tmux. Derleme adımı olan bir web aracı yoktur; telefon arayüzü Go ikilisine
olduğu gibi gömülür.

## Kaynaktan derleme

Mac'inde Xcode ve Go kurulu olmalı (sürümler yukarıda).

```sh
git clone https://github.com/omerfruk/yaver.git
cd yaver
make kur
```

`make kur` uygulamayı derler, `/Applications/Yaver.app` olarak kopyalar ve açar
(çalışan bir Yaver varsa önce onu kapatır). Yalnızca derlemek için `make uygulama`
yeter; paket `cikti/Yaver.app` olur ve yalnızca derlendiği Mac'in işlemci
mimarisinde çalışır. Bütün Mac'ler için tek paketi ve DMG'yi `make paket` üretir.

## Komutlar

```sh
make test        # Go, telefon arayüzü, Swift ve paketleme testleri
make calistir    # servisi uygulama olmadan, geliştirme kipinde başlatır
make uygulama    # cikti/Yaver.app (yalnızca bu Mac'in mimarisi)
make paket       # evrensel paket ve DMG
make yardim      # bütün komutlar
```

Kendi kurulu Yaver'ine, veri klasörüne ve tmux oturumlarına dokunmadan denemek
için ayrı kapı, klasör ve tmux sunucusu ver:

```sh
make calistir DIS_KAPI=7448 VERI=/tmp/yaver-deneme TMUX_SOKET=yaver-deneme
```

Telefon arayüzünü Tailscale olmadan görmek için sahte servis vardır:

```sh
node yaver-servis/web-testleri/sahte-sunucu.mjs --port 7750
```

Klasörler: `YaverMac/` menü çubuğu uygulaması (SwiftUI), `yaver-servis/` arka
plan servisi (Go) ve `yaver-servis/web/` telefon arayüzü, `dagitim/` paketleme
ve ikon.
