#!/bin/bash
# Kurulum penceresi Finder'ın okuyacağı biçimde üretiliyor mu, bozuk bir düzen denetimde yakalanıyor mu.
# Derlenmiş uygulama gerekmez: yerine boş bir Yaver.app konur.
#
# Kullanım: dagitim/dmg/dmg-testi.sh
set -euo pipefail

dizin="$(cd "$(dirname "$0")" && pwd -P)"
gecici="$(cd "$(mktemp -d)" && pwd -P)"
bagli="$gecici/bagli"
topla() {
    if mount | grep -qF " on $bagli ("; then hdiutil detach "$bagli" -force -quiet || true; fi
    rm -rf "$gecici"
}
trap topla EXIT

kusur=0
kusurlu() {
    echo "Kurulum penceresi: $*" >&2
    kusur=1
}

# Denetimin geçirmemesi gereken bir birim; nedeni de doğru söylenmeli.
reddedilmeli() {
    local neden="$1" klasor="$2" cikti
    if cikti="$("$gecici/arac" denetle "$klasor" 2>&1)"; then
        kusurlu "denetim bunu kaçırdı: $neden"
    elif [[ "$cikti" != *"$neden"* ]]; then
        kusurlu "beklenen \"$neden\", gelen \"$cikti\""
    fi
}

"$dizin/derle.sh" "$gecici/arac"
mkdir -p "$gecici/birim/Yaver.app/Contents" "$bagli"
# uret.sh bitmiş görüntüyü kendisi de denetler.
"$dizin/uret.sh" "$gecici/birim" "$gecici/deneme.dmg" "$gecici/arac"

hdiutil attach -nobrowse -noautoopen -readonly -mountpoint "$bagli" "$gecici/deneme.dmg" >/dev/null
[[ "$(readlink "$bagli/Uygulamalar")" == /Applications ]] || kusurlu "Uygulamalar kısayolu yok"

for ad in baska-ad eksik-zemin bozuk; do cp -R "$bagli" "$gecici/$ad"; done
mv "$gecici/baska-ad/Uygulamalar" "$gecici/baska-ad/Applications"
reddedilmeli "beklenmeyen dosyalar" "$gecici/baska-ad"
rm "$gecici/eksik-zemin/.zemin/zemin.tiff"
reddedilmeli "zemin" "$gecici/eksik-zemin"
printf 'xxxx' | dd of="$gecici/bozuk/.DS_Store" bs=1 seek=4 conv=notrunc 2>/dev/null
reddedilmeli "Finder kaydı değil" "$gecici/bozuk"

if [[ "$kusur" == 0 ]]; then echo "Kurulum penceresi testi geçti"; fi
exit "$kusur"
