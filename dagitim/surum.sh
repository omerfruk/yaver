#!/bin/bash
# Paketin sürümünü yazar: verilen sürümü denetler, verilmezse git etiketinden türetir.
#
# Kullanım: dagitim/surum.sh [sürüm]
set -euo pipefail

repo="$(cd "$(dirname "$0")/.." && pwd -P)"

# Etiketten sonraki commit'ler "+" ile eklenir: "0.3.0-5" yazılsaydı anlamsal sürümde
# 0.3.0'dan eski sayılır ve uygulama kullanıcıya elindekinden eskisini önerirdi.
turet() {
    local tarif ek=""
    if ! tarif="$(git -C "$repo" describe --tags --long --always --dirty \
        --match 'v[0-9]*' --match '[0-9]*' 2>/dev/null)"; then
        echo "0.0.0-gelistirme"
        return
    fi
    if [[ "$tarif" == *-dirty ]]; then
        ek="dirty"
        tarif="${tarif%-dirty}"
    fi
    if [[ "$tarif" =~ ^(.+)-([0-9]+)-(g[0-9a-f]+)$ ]]; then
        if [[ "${BASH_REMATCH[2]}" != 0 ]]; then
            ek="${BASH_REMATCH[2]}.${BASH_REMATCH[3]}${ek:+.$ek}"
        fi
        echo "${BASH_REMATCH[1]}${ek:++$ek}"
    else
        # Yalnızca rakamdan oluşan ve sıfırla başlayan bir commit, "g" olmadan geçersiz olurdu.
        echo "0.0.0-g$tarif${ek:+.$ek}"
    fi
}

surum="${1-$(turet)}"
surum="${surum#v}"
sayi='(0|[1-9][0-9]*)'
parca='[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*'
if [[ ! "$surum" =~ ^$sayi\.$sayi\.$sayi(-$parca)?(\+$parca)?$ ]]; then
    echo "Hata: geçersiz sürüm: \"$surum\" (0.3.0 ya da 0.3.0-beta.1 gibi olmalı)" >&2
    exit 1
fi
echo "$surum"
