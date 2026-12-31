import AppKit
import SwiftUI

struct MenuCubuguSimgesi: View {
    let durum: UygulamaDurumu

    var body: some View {
        let simge = durum.menuSimgesi
        Image(nsImage: Self.goruntu(simge))
            .accessibilityLabel(simge.erisilebilirlikEtiketi)
    }

    /// Bütün hâller bu boydadır; durum değişince komşu simgeler kaymaz.
    static let boy = NSSize(width: 18, height: 18)

    /// Menü çubuğu etiketi `opacity` gibi görünüm değiştiricilerini uygulamaz; soluk hâl
    /// görüntünün kendisine çizilir.
    ///
    /// Dosyalar `Bundle.module`'den okunmaz: o klasör pakete girmez, arandığında uygulama çöker.
    static func goruntu(_ durum: MenuSimgesi, klasor: URL? = Bundle.main.resourceURL) -> NSImage {
        let cizim = oku(durum.cizim, klasor) ?? yedek()
        let resim = NSImage(size: boy, flipped: false) { alan in
            // Yedek kare değildir; oranı bozulmadan ortalanır.
            let olcek = min(alan.width / cizim.size.width, alan.height / cizim.size.height)
            let en = cizim.size.width * olcek, yukseklik = cizim.size.height * olcek
            cizim.draw(
                in: NSRect(x: alan.midX - en / 2, y: alan.midY - yukseklik / 2, width: en, height: yukseklik),
                from: .zero, operation: .sourceOver, fraction: durum.opaklik)
            return true
        }
        resim.isTemplate = true
        resim.accessibilityDescription = durum.erisilebilirlikEtiketi
        return resim
    }

    private static func oku(_ cizim: MenuCizimi, _ klasor: URL?) -> NSImage? {
        guard let klasor else { return nil }
        let resim = NSImage(size: boy)
        for piksel in [18, 36] {
            guard let temsil = NSImageRep(contentsOf: klasor.appending(path: "\(cizim.rawValue)-\(piksel).png")) else { continue }
            temsil.size = boy
            resim.addRepresentation(temsil)
        }
        return resim.representations.isEmpty ? nil : resim
    }

    /// Görüntüsüz simge menü çubuğunda görünmez olur ve uygulamaya ulaşılamaz.
    private static func yedek() -> NSImage {
        Kayit.uygulama.error("Menü çubuğu görüntüsü pakette yok")
        let ayar = NSImage.SymbolConfiguration(textStyle: .body, scale: .medium)
        return NSImage(systemSymbolName: Simge.ekran.rawValue, accessibilityDescription: nil)?
            .withSymbolConfiguration(ayar) ?? NSImage(size: boy)
    }
}
