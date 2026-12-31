#!/bin/bash
# Kurulum penceresini çizen aracı derler.
#
# Kullanım: dagitim/dmg/derle.sh <çıktı>
set -euo pipefail

cikti="${1:?Kullanım: derle.sh <çıktı>}"
dizin="$(cd "$(dirname "$0")" && pwd -P)"
uygulama="$dizin/../../YaverMac/Sources/Yaver"

# Zemin uygulamanın kendi manzarasını ve camını kullanır; kopyası burada dursaydı renk değişince
# kurulum ekranı eski kalırdı. Yalnızca gereken dosyalar: bütün uygulama üç kat uzun derlenir.
swiftc -swift-version 6 -wmo -num-threads 4 \
    "$uygulama"/Gorunum/{Manzara,Renk,Cam,Bicimler}.swift "$uygulama/Destek/Simge.swift" \
    "$dizin"/*.swift -o "$cikti"
