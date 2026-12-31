#!/bin/bash
# Başka Mac'lere verilecek paketi üretir: cikti/Yaver.app ve cikti/Yaver-<sürüm>.dmg.
# Yalnızca bu Mac'te çalışan hızlı derleme YaverMac/paketle-gelistirme.sh'dedir.
#
# Kullanım: dagitim/paketle.sh [sürüm]        (0.3.0, v0.3.0 ya da 0.3.0-beta.1)
# Sürüm verilmezse git etiketinden türetilir (surum.sh).
#
# macOS'un kendi bash'i 3.2'dir; daha yeni söz dizimi kullanılmaz.
set -euo pipefail
# Kullanıcının maskesi dar olsa da kurulan uygulamayı Mac'teki öbür hesaplar açabilsin.
umask 022

repo="$(cd "$(dirname "$0")/.." && pwd -P)"
kaynaklar="$repo/YaverMac/Sources/Yaver/Resources"
cikti="$repo/cikti"
kimlik="com.omerfruk.yaver"
gecici=""

hata() {
    echo "Hata: $*" >&2
    exit 1
}

adim() {
    echo
    echo "==> $*"
}

# MARK: Yarıda kalma

# hdiutil görüntü üretirken de birimi kısa süreliğine bağlar. Bu yüzden yalnızca aşağıda
# elle bağlanana değil, görüntüsü geçici klasörde duran her aygıta bakılır.
birimleri_ayir() {
    local aygit
    hdiutil info 2>/dev/null | awk -v klasor="$gecici/" '
        /^image-path/ { bizim = index($0, klasor) > 0 }
        /^\/dev\/disk/ && bizim { print $1; bizim = 0 }
    ' | while read -r aygit; do
        hdiutil detach "$aygit" -quiet || hdiutil detach "$aygit" -force -quiet || true
    done
}

topla() {
    if [[ -n "$gecici" ]]; then
        birimleri_ayir
        rm -rf "$gecici"
    fi
}
trap topla EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

# MARK: Sürüm

surum="$("$repo/dagitim/surum.sh" "$@")"
# Sistem Info.plist'te yalnızca noktayla ayrılmış sayı bekler.
sayisal="${surum%%[-+]*}"
en_dusuk="$(plutil -extract LSMinimumSystemVersion raw "$kaynaklar/Info.plist")"

# MARK: Hazırlık

for arac in go swift swiftc xcrun lipo otool strip install_name_tool codesign hdiutil plutil; do
    command -v "$arac" >/dev/null || hata "$arac bulunamadı."
done

echo "Yaver $surum paketleniyor (en düşük macOS $en_dusuk)"
mkdir -p "$cikti"
# Yarıda kalan bir denemeden sonra eski dosya yenisi sanılmasın.
rm -rf "$cikti/Yaver.app" "$cikti"/Yaver-*.dmg "$cikti"/Yaver-*.dmg.sha256
gecici="$(mktemp -d "$cikti/paket.XXXXXX")"
birim="$gecici/birim"
paket="$birim/Yaver.app"
ikililer="$paket/Contents/MacOS"
mkdir -p "$ikililer"

# Derlemeden önce: geçersiz ad ya da eksik görüntü hata vermez, simge boş ya da yedek çizilir.
adim "Simgeler"
swift test --package-path "$repo/YaverMac" --filter SimgeTests

# MARK: Derleme

adim "Servis (arm64 ve x86_64)"
for mimari in arm64 amd64; do
    # -trimpath: derleyenin ev yolu ikiliye yazılmasın. -macos: Go kendi alt sınırını yazar;
    # uygulamanınkiyle aynı olsun.
    CGO_ENABLED=0 GOOS=darwin GOARCH="$mimari" go -C "$repo/yaver-servis" build -trimpath \
        -ldflags "-s -w -macos $en_dusuk -X main.surum=$surum" -o "$gecici/servis-$mimari" .
done
lipo -create "$gecici/servis-arm64" "$gecici/servis-amd64" -output "$ikililer/yaver-servis"

adim "Uygulama (arm64 ve x86_64)"
sdk="$(xcrun --sdk macosx --show-sdk-path)"
sdk_surumu="$(xcrun --sdk macosx --show-sdk-version)"
# swiftc bağlarken SDK'nın yerini clang'e söylemez, ikiliye SDK sürümü yerine en düşük sürüm
# yazılır. Sistem görünümü o damgaya göre seçer: uygulama macOS 26 ve sonrasında eski
# denetimlerle çizilirdi.
derle=(swift build -c release --package-path "$repo/YaverMac" --arch arm64 --arch x86_64
    -Xswiftc -Xclang-linker -Xswiftc -isysroot -Xswiftc -Xclang-linker -Xswiftc "$sdk")
"${derle[@]}"
cp "$("${derle[@]}" --show-bin-path)/Yaver" "$ikililer/Yaver"
# Ayıklama kaydı derleyenin ev yolunu taşır. İşlev adları kalır: çökme raporu okunabilsin.
strip -S "$ikililer/Yaver"
# SwiftPM derleme araçlarının klasörünü de arama yoluna yazar; başka Mac'te öyle bir yer yoktur.
otool -l "$ikililer/Yaver" | awk '$1 == "cmd" { rpath = $2 == "LC_RPATH" } rpath && $1 == "path" { print $2 }' |
    sort -u | while read -r yol; do
        case "$yol" in
            /usr/lib/swift) ;;
            *) install_name_tool -delete_rpath "$yol" "$ikililer/Yaver" || hata "arama yolu silinemedi: $yol" ;;
        esac
    done

# MARK: Paket

adim "Paket"
"$repo/dagitim/kaynaklar.sh" "$paket"
"$repo/dagitim/paket-testi.sh" "$paket"
bilgi="$paket/Contents/Info.plist"
plutil -replace CFBundleShortVersionString -string "$sayisal" "$bilgi"
plutil -replace CFBundleVersion -string "$sayisal" "$bilgi"
# "-beta.1" yukarıdaki alanlara sığmaz; uygulama sürüm denetiminde tamamına bakar.
plutil -replace YaverSurum -string "$surum" "$bilgi"
plutil -lint -s "$bilgi"

# Bitmiş ikilinin başka bir Mac'te açılmasını önleyecek ne varsa burada durdurur.
#
# Kullanım: ikiliyi_denetle <ikili> [beklenen SDK sürümü]
ikiliyi_denetle() {
    local ikili="$1" ad mimari komutlar alt sdk_damgasi kitaplik arama yol
    ad="$(basename "$ikili")"
    for mimari in arm64 x86_64; do
        lipo "$ikili" -verify_arch "$mimari" || hata "$ad evrensel değil: $(lipo -archs "$ikili")"
        komutlar="$(otool -arch "$mimari" -l "$ikili")"
        alt="$(awk '$1 == "minos" { print $2 }' <<<"$komutlar")"
        sdk_damgasi="$(awk '$1 == "sdk" { print $2 }' <<<"$komutlar")"
        [[ "$alt" == "$en_dusuk" ]] || hata "$ad ($mimari) en düşük macOS \"$alt\", beklenen $en_dusuk"
        [[ -z "${2:-}" || "$sdk_damgasi" == "$2" ]] || hata "$ad ($mimari) SDK damgası \"$sdk_damgasi\", beklenen $2"
        kitaplik="$(otool -arch "$mimari" -L "$ikili" | awk 'NR > 1 && $1 !~ "^(/usr/lib|/System/Library)/" { print $1 }')"
        [[ -z "$kitaplik" ]] || hata "$ad ($mimari) sistemde olmayan kitaplık istiyor: $kitaplik"
        arama="$(awk '$1 == "cmd" { r = $2 == "LC_RPATH" } r && $1 == "path" && $2 != "/usr/lib/swift" { print $2 }' <<<"$komutlar")"
        [[ -z "$arama" ]] || hata "$ad ($mimari) yabancı arama yolu taşıyor: $arama"
    done
    # `strings` simge tablosuna bakmaz, ayıklama kaydındaki yolları kaçırır.
    for yol in "${HOME:?}/" "$repo/"; do
        if LC_ALL=C grep -aFq -- "$yol" "$ikili"; then hata "$ad derleyenin yolunu taşıyor: $yol"; fi
    done
    echo "$ad: $(lipo -archs "$ikili"), en düşük macOS $alt, SDK $sdk_damgasi"
}

# Paketin söylediği sürüm servisinkiyle aynı mı. Rosetta kurulu değilse Intel dilimi
# çalıştırılamaz; o hâlde sürümü yalnızca içinde aranır.
surumu_denetle() {
    local uygulama="$1" mimari sonuc
    [[ "$(plutil -extract YaverSurum raw "$uygulama/Contents/Info.plist")" == "$surum" ]] || hata "Info.plist başka sürüm söylüyor."
    for mimari in arm64 x86_64; do
        if sonuc="$(LC_ALL=C arch "-$mimari" "$uygulama/Contents/MacOS/yaver-servis" --surum 2>&1)"; then
            [[ "$sonuc" == "$surum" ]] || hata "yaver-servis ($mimari) başka sürüm söylüyor: $sonuc"
            echo "yaver-servis --surum ($mimari): $sonuc"
        elif [[ "$sonuc" == *"Bad CPU type"* ]]; then
            echo "yaver-servis ($mimari): bu Mac'te çalıştırılamadı, yalnızca yapısı doğrulandı"
        else
            hata "yaver-servis ($mimari) çalışmadı: $sonuc"
        fi
    done
}

ikiliyi_denetle "$ikililer/yaver-servis"
ikiliyi_denetle "$ikililer/Yaver" "$sdk_surumu"

# MARK: İmza

adim "İmza"
xattr -cr "$paket"
# Ad-hoc: Apple geliştirici hesabı yok. Hardened runtime bilerek açılmadı; yalnızca noter
# onayı için gerekir ve o onay hesapsız alınamaz. Açılsaydı, telefondaki terminalden
# çalıştırılan komutların istediği izinler (ör. başka uygulamayı yönetmek) sorulmadan
# reddedilirdi: sistem o izinleri terminali başlatan uygulamada arar.
#
# İçteki ikili önce imzalanır; paketin imzası onunkini de kapsar.
codesign --force --sign - --timestamp=none --identifier "$kimlik.servis" "$ikililer/yaver-servis"
codesign --force --sign - --timestamp=none "$paket"
codesign --verify --strict --deep --verbose=2 "$paket"
surumu_denetle "$paket"

# MARK: DMG

adim "DMG"
dmg="Yaver-$surum.dmg"
"$repo/dagitim/dmg/uret.sh" "$birim" "$gecici/$dmg"

# Kullanıcının kuracağı kopya budur: imza ve sürüm bir de görüntünün içinden okunur.
bagli="$gecici/bagli"
mkdir "$bagli"
hdiutil attach -nobrowse -noautoopen -readonly -mountpoint "$bagli" "$gecici/$dmg" >/dev/null
codesign --verify --strict --deep "$bagli/Yaver.app"
[[ "$("$bagli/Yaver.app/Contents/MacOS/yaver-servis" --surum)" == "$surum" ]] || hata "DMG'deki servis başka sürüm söylüyor."
[[ "$(readlink "$bagli/Uygulamalar")" == /Applications ]] || hata "DMG'de Uygulamalar kısayolu yok."
birimleri_ayir

mv "$gecici/$dmg" "$cikti/$dmg"
mv "$paket" "$cikti/Yaver.app"
# Yalnızca dosya adı yazılır; özet, dosya nereye indirilirse indirilsin `shasum -c` ile denetlenebilsin.
(cd "$cikti" && shasum -a 256 "$dmg" >"$dmg.sha256")

adim "Hazır (${SECONDS} sn)"
echo "Uygulama:  $cikti/Yaver.app ($(du -sh "$cikti/Yaver.app" | awk '{ print $1 }'))"
echo "DMG:       $cikti/$dmg ($(du -h "$cikti/$dmg" | awk '{ print $1 }'))"
echo "sha256:    $(awk '{ print $1 }' "$cikti/$dmg.sha256")"
