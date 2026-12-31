import AppKit
import SwiftUI
import Testing

/// Pencereyi ekrana getirmeden çizer. `YAVER_GORUNTU_KLASORU` verilirse PNG'leri oraya
/// yazar: `YAVER_GORUNTU_KLASORU=/tmp/y swift test --filter GorunumTests`
///
/// PNG'ler yerleşim içindir; camı ve malzemeyi pencere sunucusu çizdiği için zemin düzdür.
@MainActor
enum Cizim {
    /// Etkin pencere gibi davranır; yoksa açık anahtar da kapalı gibi gri çizilir.
    final class EtkinPencere: NSWindow {
        /// Bu pencerenin üstünde açılmak istenen uyarılar.
        private(set) var uyarilar: [NSWindow] = []

        override var isKeyWindow: Bool { true }
        override var isMainWindow: Bool { true }
        // Denetimler rengini `isKeyWindow`'dan değil buradan seçer; ad AppKit'in kendi adıdır.
        @objc func hasKeyAppearance() -> Bool { true }

        // Uyarı, görünmeyen pencereyi de ekrana getirirdi; testler kimsenin önüne pencere açmaz.
        override func beginSheet(_ uyari: NSWindow, completionHandler: ((NSApplication.ModalResponse) -> Void)? = nil) {
            uyarilar.append(uyari)
        }
    }

    struct Oge {
        let etiket: String
        let rol: String
        /// VoiceOver'ın etiketten sonra okuduğu; boşsa `nil`.
        let deger: String?
        /// Ekran koordinatında; y yukarı doğru artar.
        let cerceve: CGRect
        let bas: () -> Void

        var boy: CGFloat { cerceve.height }
    }

    nonisolated static let klasor = ProcessInfo.processInfo.environment["YAVER_GORUNTU_KLASORU"]

    /// Görünümü ekrana gelmeyen bir pencereye koyar. Öğelerine bakmak ve basmak için yeter;
    /// görüntü üretmek çok daha uzun sürer.
    static func yerlestir(_ kok: NSView, _ gorunum: NSAppearance.Name = .aqua) {
        // Anahtar gibi AppKit denetimleri pencere olmadan çizilmez.
        let pencere = EtkinPencere(
            contentRect: NSRect(origin: .zero, size: kok.fittingSize), styleMask: .borderless, backing: .buffered,
            defer: false)
        pencere.isReleasedWhenClosed = false
        pencere.appearance = NSAppearance(named: gorunum)
        pencere.contentView = kok
        kok.layoutSubtreeIfNeeded()
    }

    @discardableResult static func ciz(
        _ kok: NSView, _ gorunum: NSAppearance.Name, ad: String, eski: Bool = false
    ) throws -> NSBitmapImageRep {
        yerlestir(kok, gorunum)
        let resim = try #require(kok.bitmapImageRepForCachingDisplay(in: kok.bounds))
        kok.cacheDisplay(in: kok.bounds, to: resim)
        if let klasor {
            let ek = (gorunum == .darkAqua ? "koyu" : "acik") + (eski ? "-14" : "")
            try resim.representation(using: .png, properties: [:])?
                .write(to: URL(fileURLWithPath: klasor).appending(path: "\(ad)-\(ek).png"))
        }
        return resim
    }

    /// Çizilmiş görünümün VoiceOver'a sunduğu öğeler: ekranda ne olduğunu ve neye basılabildiğini
    /// piksellere bakmadan söyler.
    static func ogeler(_ kok: NSView) -> [Oge] {
        // SwiftUI bu ağacı ancak bir yardımcı teknoloji açıkken kurar; o varmış gibi yapılır.
        yardimciTeknoloji(true)
        defer { yardimciTeknoloji(false) }
        func gez(_ oge: AnyObject) -> [Oge] {
            // Düz yazı kendini etiketinde değil değerinde taşır.
            let etiket = [oge.accessibilityLabel?(), yazi(oge)]
                .compactMap { $0 }.first { !$0.isEmpty } ?? ""
            let cocuklar = (oge.accessibilityChildren?() ?? []).map { $0 as AnyObject }
            let kendisi = Oge(etiket: etiket, rol: rol(oge), deger: yazi(oge), cerceve: oge.accessibilityFrame?() ?? .zero) {
                _ = oge.accessibilityPerformPress?()
            }
            return (etiket.isEmpty ? [] : [kendisi]) + cocuklar.flatMap(gez)
        }
        // İlk istekte ağaç bir sonraki turda kurulur.
        for _ in 0..<50 where gez(kok).isEmpty { RunLoop.current.run(until: .now + 0.01) }
        return gez(kok)
    }

    private static func rol(_ oge: AnyObject) -> String {
        let secici = NSSelectorFromString("accessibilityRole")
        guard oge.responds(to: secici) else { return "" }
        return oge.perform(secici)?.takeUnretainedValue() as? String ?? ""
    }

    /// SwiftUI'nin öğeleri `NSAccessibilityProtocol`'ü bildirmez, yalnızca yöntemlerini taşır.
    private static func yazi(_ oge: AnyObject) -> String? {
        let secici = NSSelectorFromString("accessibilityValue")
        guard oge.responds(to: secici) else { return nil }
        return oge.perform(secici)?.takeUnretainedValue() as? String
    }

    /// Formdaki anahtarlar, yukarıdan aşağıya. Etiketleri ayrı bir öğe olduğu için yukarıdaki
    /// listede görünmezler.
    static func anahtarlar(_ kok: NSView) -> [NSSwitch] {
        func gez(_ gorunum: NSView) -> [NSSwitch] {
            (gorunum as? NSSwitch).map { [$0] } ?? gorunum.subviews.flatMap(gez)
        }
        // Pencere koordinatında y yukarı doğru artar.
        return gez(kok).sorted { $0.convert($0.bounds, to: nil).minY > $1.convert($1.bounds, to: nil).minY }
    }

    private static func yardimciTeknoloji(_ acik: Bool) {
        NSApplication.shared.perform(
            NSSelectorFromString("accessibilitySetValue:forAttribute:"), with: acik as NSNumber,
            with: "AXEnhancedUserInterface")
    }
}
