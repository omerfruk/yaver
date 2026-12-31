#!/bin/bash
# surum.sh'ı geçici bir git deposunda dener.
set -euo pipefail

betik="$(cd "$(dirname "$0")" && pwd)/surum.sh"
gecici="$(mktemp -d)"
trap 'rm -rf "$gecici"' EXIT
kusur=0

bekle() {
    local beklenen="$1" sonuc
    shift
    sonuc="$("$gecici/depo/dagitim/surum.sh" "$@" 2>/dev/null)" || sonuc="hata"
    if [[ "$sonuc" != "$beklenen" ]]; then
        echo "surum.sh $*: \"$sonuc\", beklenen \"$beklenen\"" >&2
        kusur=1
    fi
}

# Geliştiricinin git ayarı (imza, kanca, ad) sonucu değiştirmesin; üst klasördeki bir depo da
# bu depo sanılmasın.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_CEILING_DIRECTORIES="$gecici"
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
depo() { git -C "$gecici/depo" -c user.name=Ornek -c user.email=ornek@example.com "$@"; }
kaydet() { depo commit -q --allow-empty -m "$1"; }
kisa() { depo rev-parse --short HEAD; }

mkdir -p "$gecici/depo/dagitim"
cp "$betik" "$gecici/depo/dagitim/surum.sh"

# Verilen sürüm
bekle 0.3.0 0.3.0
bekle 0.3.0 v0.3.0
bekle 0.10.0-beta.1 v0.10.0-beta.1
bekle 1.2.3+5.gabc 1.2.3+5.gabc
for bozuk in "" v 1 0.3 0.3.0.1 01.2.3 0.3.0- 0.3.0-a..b "0.3.0 " "0.3.0;ls" ../0.3.0 vv0.3.0 gelistirme; do
    bekle hata "$bozuk"
done

# Git'ten türetilen
bekle 0.0.0-gelistirme
depo init -q
depo add dagitim
kaydet ilk
bekle "0.0.0-g$(kisa)"
echo >>"$gecici/depo/dagitim/surum.sh"
bekle "0.0.0-g$(kisa).dirty"
depo commit -qam ikinci
depo tag baska-etiket
bekle "0.0.0-g$(kisa)"
depo tag v0.3.0-beta.1
bekle 0.3.0-beta.1
kaydet ucuncu
bekle "0.3.0-beta.1+1.g$(kisa)"
depo tag -a -m surum v0.3.0
bekle 0.3.0
echo >>"$gecici/depo/dagitim/surum.sh"
bekle 0.3.0+dirty
depo commit -qam dorduncu
kaydet besinci
bekle "0.3.0+2.g$(kisa)"
depo tag v2026
bekle hata

if [[ "$kusur" == 0 ]]; then echo "Paket sürümü testleri geçti."; fi
exit "$kusur"
