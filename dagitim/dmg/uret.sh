#!/bin/bash
# İçinde Yaver.app duran klasörden kurulum görüntüsünü üretir: Uygulamalar kısayolu, zemin ve
# Finder penceresinin düzeni burada eklenir.
#
# Kullanım: dagitim/dmg/uret.sh <klasör> <çıktı.dmg> [derlenmiş araç]
set -euo pipefail

birim="${1:?Kullanım: uret.sh <klasör> <çıktı.dmg> [araç]}"
dmg="${2:?Kullanım: uret.sh <klasör> <çıktı.dmg> [araç]}"
dizin="$(cd "$(dirname "$0")" && pwd -P)"
# Çıktının yanında: çağıran betik yarıda kalan görüntüleri kendi geçici klasöründe arar.
gecici="$(mktemp -d "$(cd "$(dirname "$dmg")" && pwd -P)/dmg.XXXXXX")"
bagli="$gecici/bagli"

topla() {
    if mount | grep -qF " on $bagli ("; then hdiutil detach "$bagli" -force -quiet || true; fi
    rm -rf "$gecici"
}
trap topla EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

arac="${3:-}"
if [[ -z "$arac" ]]; then
    arac="$gecici/dmg-duzeni"
    "$dizin/derle.sh" "$arac"
fi

ln -s /Applications "$birim/Uygulamalar"
mkdir "$birim/.zemin" "$bagli"
"$arac" zemin "$birim/.zemin/zemin.tiff"

# Düzen zemin resmini dosya numarasıyla da gösterir; numara ancak birim oluşunca bellidir. Bu
# yüzden önce yazılabilir görüntü üretilir, düzen onun içine yazılır, sonra sıkıştırılır.
# `-quiet` hatayı da yutar: CI'da düşen adımın nedeni görünmüyordu.
hdiutil create -volname Yaver -srcfolder "$birim" -fs APFS -format UDRW "$gecici/yazilir.dmg" >/dev/null
hdiutil attach -nobrowse -noautoopen -mountpoint "$bagli" "$gecici/yazilir.dmg" >/dev/null
"$arac" duzen "$bagli"
# Birim yazılabilir bağlanınca sistemin açtığı kayıt; dağıtılacak görüntüde işi yok.
rm -rf "$bagli/.fseventsd"
hdiutil detach -quiet "$bagli" || hdiutil detach -quiet -force "$bagli"
# ULMO ve APFS'i en düşük sürüm macOS 14 rahatça açar; en küçük dosyayı bu ikili verdi.
hdiutil convert "$gecici/yazilir.dmg" -format ULMO -o "$gecici/bitmis.dmg" >/dev/null

# Kullanıcının açacağı kopya denetlenir, yazdığımız değil.
hdiutil attach -nobrowse -noautoopen -readonly -mountpoint "$bagli" "$gecici/bitmis.dmg" >/dev/null
"$arac" denetle "$bagli"
hdiutil detach -quiet "$bagli" || hdiutil detach -quiet -force "$bagli"
mv "$gecici/bitmis.dmg" "$dmg"
