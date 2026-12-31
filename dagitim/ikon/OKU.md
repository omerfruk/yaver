# Yaver ikonu: taşıma notları

Bu klasör ikonun kaynaklarını ve hazır çıktılarını tutar ("İki pencere"). Üçü de bağlandı: uygulama ikonu, menü
çubuğu simgesi ve web ikonları.

## 1. Ne nerede

| Dosya | Yeri |
|---|---|
| `Yaver.icon/` (klasör) | burada; kaynak belge |
| `Yaver.icns`, `Assets.car` | burada; pakete `dagitim/kaynaklar.sh` koyar |
| `uret-uygulama.sh` | burada |
| `menu-*-18.png`, `menu-*-36.png` | `YaverMac/Sources/Yaver/Resources/`; pakete `dagitim/kaynaklar.sh` koyar |
| `menu/menu-*.pdf` | burada (vektör kaynak; uygulama yüklemez) |
| `web/ikon.svg`, `ikon-180.png`, `ikon-192.png`, `ikon-512.png` | kaynak; aynısı `yaver-servis/web/` altında durur |

## 2. Uygulama ikonu (bağlandı)

`dagitim/ikon/uret-uygulama.sh`, `Yaver.icon`'dan `Assets.car` ile `Yaver.icns`'i yeniden üretir. İçindeki iki asıl komut:

```
xcrun actool <tam yol>/Yaver.icon --compile <tam yol> --platform macosx \
    --minimum-deployment-target 14.0 --app-icon Yaver --output-partial-info-plist <tam yol>/bilgi.plist
iconutil -c icns Yaver.iconset -o Yaver.icns
```

actool'a tam yol ver; göreli yolu yanlış klasörde arıyor.

`Info.plist`'te hem `CFBundleIconFile` hem `CFBundleIconName` durur, **ikisi de gerekli.** Yalnız `.icns` ile
denendi: macOS 27 ikonun 16 ve 32 piksellik hâlini gri bir çerçevenin içine küçültüyor. `Assets.car` ve
`CFBundleIconName` eklenince düzeliyor; koyu ve renksiz kipler de oradan geliyor.

`dagitim/paket-testi.sh` pakette ikonun, anahtarların ve menü çubuğu görüntülerinin durduğunu denetler.

## 3. Menü çubuğu simgesi (bağlandı)

| `MenuSimgesi` | Dosya | Biçim | Opaklık |
|---|---|---|---|
| `.acik` | `menu-olagan` | ekran ve içi boş telefon | 1 |
| `.bagli` | `menu-bagli` | telefonun içi dolu | 1 |
| `.yapilacakVar` | `menu-dikkat` | telefonun yerinde ünlem | 1 |
| `.kapali` | `menu-kapali` | üstünden eğik çizgi | .6 |

Dört hâl de 18×18 pt'dir, menü çubuğu kaymaz. Dosyalar tam siyahtır; solukluğu kod verir
(`Gorunum/MenuCubuguSimgesi.swift`). `-18.png` ayrı bir çizimdir (1 px çizgi, piksele oturur), `-36.png` 1,5 pt
çizgilidir. PDF yüklenmez, çünkü 1x ekranda 1,5 pt çizgi bulanıklaşır.

**Yükleme yolu `Bundle.main`'dir, `Bundle.module` değil:** SwiftPM'in `Yaver_Yaver.bundle` klasörü pakete girmez,
`Bundle.module` onu bulamayınca uygulamayı çökertir. Dosya eksikse `display` simgesi çizilir.

## 4. Web (bağlandı)

İkon değişirse dört dosya `yaver-servis/web/`'e aynı adla kopyalanır; `index.html` ve `uygulama.webmanifest` aynı
kalır. PNG'ler tam kare ve saydamsızdır, simge maskable güvenli alanının içindedir.

- İkon beyaz zeminlidir; açık görünümde beyaz satırın üstünde kaybolmasın diye `stil/ekranlar.css`'te
  `.uygulama-ikonu` ve `.adim-simge img` ince bir kenar alır.
- Ana ekrana daha önce eklenmiş telefonda eski ikon kalabilir; silip yeniden eklemek gerekir.
