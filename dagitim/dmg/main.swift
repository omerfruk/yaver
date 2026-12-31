import Foundation

// Kullanım:
//   dmg-duzeni zemin <dosya.tiff>     zemin resmini çizer
//   dmg-duzeni duzen <bağlı birim>    pencere düzenini yazar; zemin birimde durmalıdır
//   dmg-duzeni denetle <bağlı birim>  bitmiş görüntüyü Finder'ın okuyacağı gibi okur
do {
    let girdiler = CommandLine.arguments.dropFirst()
    guard girdiler.count == 2, let komut = girdiler.first, let yol = girdiler.last else {
        throw Hata("kullanım: dmg-duzeni zemin|duzen|denetle <yol>")
    }
    let hedef = URL(filePath: yol)
    switch komut {
    case "zemin": try MainActor.assumeIsolated { try Zemin.tiff() }.write(to: hedef)
    case "duzen": try Duzen.kayit(hedef).dosya().write(to: hedef.appending(path: ".DS_Store"))
    case "denetle": try Denetim(birim: hedef).calistir()
    default: throw Hata("bilinmeyen komut: \(komut)")
    }
} catch {
    FileHandle.standardError.write(Data("Hata: \(error)\n".utf8))
    exit(1)
}

extension Duzen {
    static func kayit(_ birim: URL) throws -> FinderKaydi {
        var kayit = FinderKaydi()
        // Çubuklar kapalı: açık olsalardı içerik alanından yer alır, kartların altını keserlerdi.
        try kayit.pencere([
            "ShowToolbar": false, "ShowSidebar": false, "ContainerShowSidebar": false, "ShowTabView": false,
            "ShowStatusBar": false, "ShowPathbar": false, "PreviewPaneVisibility": false,
            "WindowBounds": "{{400, 320}, {\(Int(icerik.width)), \(Int(icerik.height + baslikCubugu))}}",
        ])
        try kayit.simgeGorunumu([
            "viewOptionsVersion": 1, "arrangeBy": "none", "iconSize": Double(simge), "textSize": Double(yazi),
            "labelOnBottom": true, "showIconPreview": true, "showItemInfo": false,
            "gridOffsetX": 0.0, "gridOffsetY": 0.0, "gridSpacing": 100.0,
            "backgroundType": 2, "backgroundColorRed": 1.0, "backgroundColorGreen": 1.0, "backgroundColorBlue": 1.0,
            "backgroundImageAlias": try ZeminKaydi(birim: birim, klasor: zeminKlasoru, dosya: zeminDosyasi).veri,
        ])
        kayit.konum(uygulama, simgeOrtasi(kartlar[0]))
        kayit.konum(kisayol, simgeOrtasi(kartlar[1]))
        // Gizli dosyaları gösteren Mac'te kartların arasına düşmesin.
        kayit.konum(zeminKlasoru, CGPoint(x: icerik.width / 2, y: icerik.height * 3))
        return kayit
    }
}
