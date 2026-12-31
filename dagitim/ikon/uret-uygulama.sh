#!/bin/bash
# Yaver.icon belgesinden Assets.car ve Yaver.icns üretir; ikisi de bu klasöre yazılır.
# Icon Composer'lı Xcode gerekir (actool, ictool); 27.3 ile denendi. Başka bağımlılık yok.
#
# Assets.car: macOS 26 ve sonrasının katmanlı ikonu (açık, koyu, renksiz) ile eski sürümler için hazır resimler.
# Yaver.icns: actool'un ürettiği .icns 256 pikselde bittiği için tam boy seti burada ayrıca kurulur.
# İkisi birlikte pakete girmelidir: Assets.car ve CFBundleIconName yoksa macOS 26 ve sonrası .icns'in
# 16 ve 32 piksellik resimlerini gri bir çerçeveye küçültür (16'da actool'un kendi .icns'i de aynı).
set -euo pipefail

dizin="$(cd "$(dirname "$0")" && pwd -P)"
ictool="$(xcode-select -p)/../Applications/Icon Composer.app/Contents/Executables/ictool"
[[ -x "$ictool" ]] || { echo "Hata: ictool yok, Icon Composer içeren bir Xcode gerekli." >&2; exit 1; }

gecici="$(mktemp -d "$dizin/.gecici.XXXXXX")"
trap 'rm -rf "$gecici"' EXIT
mkdir "$gecici/derlenen" "$gecici/Yaver.iconset"

xcrun actool "$dizin/Yaver.icon" --compile "$gecici/derlenen" \
    --platform macosx --minimum-deployment-target 14.0 --app-icon Yaver \
    --output-partial-info-plist "$gecici/bilgi.plist" >"$gecici/actool.log" ||
    { cat "$gecici/actool.log" >&2; exit 1; }

# ictool gövdeyi kenardan kenara çizer. .icns ise 1024'lük tuvalde 824'lük gövde ve gölge bekler.
"$ictool" "$dizin/Yaver.icon" --export-image --output-file "$gecici/govde.png" \
    --platform macOS --rendition Default --width 824 --height 824 --scale 1 >/dev/null

cat >"$gecici/boylar.swift" <<'SWIFT'
import AppKit

let klasor = CommandLine.arguments[1]
let renkUzayi = CGColorSpace(name: CGColorSpace.displayP3)!

func tuval(_ boy: Int, _ ciz: (CGContext) -> Void) -> CGImage {
    let c = CGContext(data: nil, width: boy, height: boy, bitsPerComponent: 8, bytesPerRow: 0, space: renkUzayi,
                      bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    c.interpolationQuality = .high
    ciz(c)
    return c.makeImage()!
}
func renk(_ onalti: Int, _ alfa: CGFloat = 1) -> CGColor {
    CGColor(srgbRed: CGFloat(onalti >> 16 & 255) / 255, green: CGFloat(onalti >> 8 & 255) / 255,
            blue: CGFloat(onalti & 255) / 255, alpha: alfa)
}
func yaz(_ resim: CGImage, _ ad: String) throws {
    try NSBitmapImageRep(cgImage: resim).representation(using: .png, properties: [:])!
        .write(to: URL(fileURLWithPath: "\(klasor)/Yaver.iconset/\(ad).png"))
}

let govde = NSImage(contentsOfFile: "\(klasor)/govde.png")!.cgImage(forProposedRect: nil, context: nil, hints: nil)!
let ana = tuval(1024) { c in
    c.setShadow(offset: CGSize(width: 0, height: -11), blur: 28, color: renk(0x000000, 0.30))
    c.draw(govde, in: CGRect(x: 100, y: 100, width: 824, height: 824))
}

/// 16 pikselde küçültme iki pencerenin kenarını iki piksele yayar. Yalnızca bu boy, bütün
/// kenarları piksele oturan ayrı bir çizimdir; koordinatlar sol üstten sayılır.
let onAlti = tuval(16) { c in
    c.translateBy(x: 0, y: 16); c.scaleBy(x: 1, y: -1)
    func kutu(_ x: CGFloat, _ y: CGFloat, _ g: CGFloat, _ h: CGFloat, _ kose: CGFloat, _ dolgu: CGColor) {
        c.setFillColor(dolgu)
        c.addPath(CGPath(roundedRect: CGRect(x: x, y: y, width: g, height: h), cornerWidth: kose, cornerHeight: kose, transform: nil))
        c.fillPath()
    }
    c.saveGState()
    c.setShadow(offset: CGSize(width: 0, height: -0.4), blur: 1, color: renk(0x000000, 0.35))
    kutu(1, 1, 14, 14, 3.6, renk(0xF8FAFE))
    c.restoreGState()
    kutu(3, 4, 8, 6, 1, renk(0x1787FF))
    kutu(9, 6, 4, 6, 1, renk(0x31C5F2))
    kutu(9, 6, 2, 4, 0, renk(0x0050D8))
}

for nokta in [16, 32, 128, 256, 512] {
    for kat in [1, 2] {
        let boy = nokta * kat
        let resim = boy == 16 ? onAlti : boy == 1024 ? ana : tuval(boy) { $0.draw(ana, in: CGRect(x: 0, y: 0, width: boy, height: boy)) }
        try yaz(resim, "icon_\(nokta)x\(nokta)" + (kat == 2 ? "@2x" : ""))
    }
}
SWIFT
swift "$gecici/boylar.swift" "$gecici"
iconutil -c icns "$gecici/Yaver.iconset" -o "$gecici/Yaver.icns"

mv "$gecici/derlenen/Assets.car" "$dizin/Assets.car"
mv "$gecici/Yaver.icns" "$dizin/Yaver.icns"
echo "Hazır: $dizin/Assets.car, $dizin/Yaver.icns"
