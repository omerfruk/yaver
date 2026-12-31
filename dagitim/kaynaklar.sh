#!/bin/bash
# Pakete derlenmeyen dosyaları koyar: Info.plist, menü çubuğu görüntüleri, uygulama ikonu ve
# lisans metinleri.
# İki paketleme betiği de bunu çağırır; ayrı ayrı kopyalasalardı biri ikonsuz kalabilirdi.
# İmzadan önce çalıştırılır.
#
# Kullanım: dagitim/kaynaklar.sh <Yaver.app>
set -euo pipefail

paket="${1:?Kullanım: kaynaklar.sh <Yaver.app>}"
repo="$(cd "$(dirname "$0")/.." && pwd -P)"
kaynaklar="$repo/YaverMac/Sources/Yaver/Resources"
gomulenler="$repo/yaver-servis/web/ucuncu-taraf"

mkdir -p "$paket/Contents/Resources"
for dosya in "$kaynaklar"/*; do
    if [[ "$(basename "$dosya")" == Info.plist ]]; then
        cp "$dosya" "$paket/Contents/Info.plist"
    else
        cp -R "$dosya" "$paket/Contents/Resources/"
    fi
done
# İkisi birden gerekir: yalnız .icns ile macOS 26 ve sonrası ikonu küçük boylarda gri bir
# çerçeveye koyar, koyu ve renkli görünümler de yalnızca Assets.car'dan okunur.
cp "$repo/dagitim/ikon/Yaver.icns" "$repo/dagitim/ikon/Assets.car" "$paket/Contents/Resources/"

# Kitaplıkların lisansları metnin ikiliyle birlikte verilmesini ister. Listedeki bağlantılar depodaki
# dosyalara gider, pakette boşa düşer; bu yüzden metinlerin kendisi sonuna eklenir.
metin() {
    printf '\n### %s\n\n```\n' "$1"
    cat
    printf '\n```\n'
}
cp "$repo/LICENSE" "$paket/Contents/Resources/LICENSE"
{
    cat "$repo/UCUNCU-TARAF.md"
    printf '\n## Gömülen kitaplıkların lisans metinleri\n'
    find "$gomulenler" -type f \( -name 'LICENSE*' -o -name AUTHORS \) | LC_ALL=C sort | while read -r dosya; do
        metin "${dosya#"$gomulenler/"}" <"$dosya"
    done
    # DES'in lisansı ayrı dosyada değil, kaynağın başındaki açıklamadadır.
    sed '/\*\//q' "$gomulenler/novnc/core/crypto/des.js" | metin "novnc/core/crypto/des.js"
} >"$paket/Contents/Resources/UCUNCU-TARAF.md"
