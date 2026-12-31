#!/bin/bash
# Pakette ikon, menü çubuğu görüntüleri ve lisans metinleri var mı. Eksikleri hata vermez: ikon boş
# uygulama ikonuna, menü çubuğu simgesi yedeğine düşer, lisanslar satırı Hakkında'da görünmez.
#
# Kullanım: dagitim/paket-testi.sh [Yaver.app]
# Paket verilmezse kaynaklar.sh geçici bir pakette denenir; derleme gerekmez.
set -euo pipefail

dizin="$(cd "$(dirname "$0")" && pwd)"
repo="$(dirname "$dizin")"
paket="${1:-}"
if [[ -z "$paket" ]]; then
    gecici="$(mktemp -d)"
    trap 'rm -rf "$gecici"' EXIT
    paket="$gecici/Yaver.app"
    "$dizin/kaynaklar.sh" "$paket"
fi
icerik="$paket/Contents"
kusur=0

kusurlu() {
    echo "$(basename "$paket"): $*" >&2
    kusur=1
}

for anahtar in CFBundleIconFile CFBundleIconName; do
    deger="$(plutil -extract "$anahtar" raw "$icerik/Info.plist" 2>/dev/null)" || deger=""
    [[ "$deger" == Yaver ]] || kusurlu "Info.plist'te $anahtar \"$deger\", beklenen \"Yaver\""
done

# Açıklama yoksa macOS izin sormadan reddeder, ortak klasör hiç açılmaz.
[[ -n "$(plutil -extract NSDownloadsFolderUsageDescription raw "$icerik/Info.plist" 2>/dev/null)" ]] || kusurlu "Info.plist'te NSDownloadsFolderUsageDescription yok"

# Aynısı iTerm izni için geçerlidir.
[[ -n "$(plutil -extract NSAppleEventsUsageDescription raw "$icerik/Info.plist" 2>/dev/null)" ]] || kusurlu "Info.plist'te NSAppleEventsUsageDescription yok"

[[ "$(head -c 4 "$icerik/Resources/Yaver.icns" 2>/dev/null)" == icns ]] || kusurlu "Yaver.icns yok ya da bozuk"
varliklar="$(assetutil -I "$icerik/Resources/Assets.car" 2>/dev/null)" || varliklar=""
[[ "$varliklar" == *'"Name" : "Yaver"'* ]] || kusurlu "Assets.car yok ya da içinde Yaver ikonu yok"

for hal in olagan bagli dikkat kapali; do
    for piksel in 18 36; do
        dosya="menu-$hal-$piksel.png"
        boy="$(sips -g pixelWidth -g pixelHeight "$icerik/Resources/$dosya" 2>/dev/null | awk '/pixel/ { printf "%s ", $2 }')" || boy=""
        [[ "$boy" == "$piksel $piksel " ]] || kusurlu "$dosya yok ya da boyu yanlış: \"$boy\""
    done
done

cmp -s "$repo/LICENSE" "$icerik/Resources/LICENSE" || kusurlu "LICENSE yok ya da depodakinden farklı"
lisanslar="$(cat "$icerik/Resources/UCUNCU-TARAF.md" 2>/dev/null)" || lisanslar=""
[[ -n "$lisanslar" ]] || kusurlu "UCUNCU-TARAF.md yok ya da boş"
servis="$icerik/MacOS/yaver-servis"
# İkiliye derlenen her Go modülü listede olmalı; metni depoda başka yerde durmaz.
while read -r modul; do
    [[ "$lisanslar" == *"### $modul ("* ]] || kusurlu "UCUNCU-TARAF.md'de $modul modülünün lisansı yok"
done < <(awk '$1 == "require" && $2 == "(" { ic = 1; next } $1 == ")" { ic = 0 } ic { print $1 } $1 == "require" && NF == 3 { print $2 }' "$repo/yaver-servis/go.mod")
[[ "$lisanslar" == *"### Go (BSD 3-Clause)"* ]] || kusurlu "UCUNCU-TARAF.md'de Go'nun lisansı yok"
[[ "$lisanslar" == *"by Jef Poskanzer"*"SUCH DAMAGE."* ]] || kusurlu "UCUNCU-TARAF.md'de DES'in lisansı yok"
while read -r dosya; do
    ad="${dosya#"$repo/yaver-servis/web/ucuncu-taraf/"}"
    [[ "$lisanslar" == *"$(cat "$dosya")"* ]] || kusurlu "UCUNCU-TARAF.md'de $ad metni yok"
    # Arayüz telefona da bu ikiliden gider; metin orada da kitaplığın yanında durmalı. Dosyanın en
    # uzun satırı aranır: kısa satırlar başka lisanslarda da geçer.
    if [[ -f "$servis" ]]; then
        satir="$(awk 'length > n { n = length; s = $0 } END { print s }' "$dosya")"
        LC_ALL=C grep -aFq -- "$satir" "$servis" || kusurlu "yaver-servis ikilisinde $ad gömülü değil"
    fi
done < <(find "$repo/yaver-servis/web/ucuncu-taraf" -type f \( -name 'LICENSE*' -o -name AUTHORS \))

if [[ "$kusur" == 0 ]]; then echo "Paket içeriği testi geçti: $(basename "$paket")"; fi
exit "$kusur"
