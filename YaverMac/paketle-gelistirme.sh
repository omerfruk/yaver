#!/bin/bash
# cikti/Yaver.app paketini kurar. LSUIElement gibi ayarlar yalnızca bir .app içindeki
# Info.plist'ten okunduğu için SwiftPM'in ürettiği tek ikili yetmez.
#
# Kullanım: paketle-gelistirme.sh [yaver-servis ikilisi]
# İkili verilmezse yaver-servis/yaver-servis kullanılır; o da yoksa paket servissiz kurulur.
set -euo pipefail

dizin="$(cd "$(dirname "$0")" && pwd)"
repo="$(dirname "$dizin")"
servis="${1:-$repo/yaver-servis/yaver-servis}"
paket="$repo/cikti/Yaver.app"

if [[ $# -gt 0 && ! -x "$servis" ]]; then
    echo "Servis ikilisi yok ya da çalıştırılamıyor: $servis" >&2
    exit 1
fi

# SDK clang'e ayrıca verilmezse ikiliye SDK sürümü yerine en düşük sürüm yazılır ve sistem
# uygulamayı macOS 26 öncesinin denetimleriyle çizer. dagitim/paketle.sh de aynısını yapar.
sdk="$(xcrun --sdk macosx --show-sdk-path)"
derle=(swift build -c release --package-path "$dizin"
    -Xswiftc -Xclang-linker -Xswiftc -isysroot -Xswiftc -Xclang-linker -Xswiftc "$sdk")
"${derle[@]}"
derleme="$("${derle[@]}" --show-bin-path)"

rm -rf "$paket"
mkdir -p "$paket/Contents/MacOS"
cp "$derleme/Yaver" "$paket/Contents/MacOS/Yaver"
"$repo/dagitim/kaynaklar.sh" "$paket"
# Uygulama yeni sürüm var mı diye buna bakar; dagitim/paketle.sh de aynısını yazar.
plutil -replace YaverSurum -string "$("$repo/dagitim/surum.sh")" "$paket/Contents/Info.plist"

if [[ -x "$servis" ]]; then
    cp "$servis" "$paket/Contents/MacOS/yaver-servis"
    # İçteki ikili önce imzalanır; paketin imzası onun imzasını da kapsar.
    codesign --force --sign - --identifier com.omerfruk.yaver.servis "$paket/Contents/MacOS/yaver-servis"
else
    echo "Uyarı: $servis yok, paket servissiz kuruldu." >&2
fi

codesign --force --sign - "$paket"
codesign --verify --strict "$paket"
"$repo/dagitim/paket-testi.sh" "$paket"
echo "Hazır: $paket"
