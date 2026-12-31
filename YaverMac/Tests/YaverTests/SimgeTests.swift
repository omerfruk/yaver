import AppKit
import Testing
@testable import Yaver

struct SimgeTests {
    @Test(arguments: Simge.allCases)
    func simgeVar(simge: Simge) {
        #expect(NSImage(systemSymbolName: simge.rawValue, accessibilityDescription: nil) != nil, "\(simge.rawValue)")
    }

    /// Bu Mac'te bulunan bir simge en düşük hedefte bulunmayabilir; sistemin kendi
    /// listesinden hangi macOS ile geldiğine bakılır.
    @Test(arguments: Simge.allCases)
    func simgeEnDusukHedefteDeVar(simge: Simge) throws {
        let yol = "/System/Library/CoreServices/CoreGlyphs.bundle/Contents/Resources/name_availability.plist"
        let liste = try #require(NSDictionary(contentsOfFile: yol) as? [String: Any])
        let yillar = try #require(liste["symbols"] as? [String: String])
        let surumler = try #require(liste["year_to_release"] as? [String: [String: String]])
        let yil = try #require(yillar[simge.rawValue], "\(simge.rawValue) listede yok")
        let surum = try #require(surumler[yil]?["macOS"])
        #expect(surum.compare("14.0", options: .numeric) != .orderedDescending, "\(simge.rawValue): macOS \(surum)")
    }

    /// Koda elle yazılan ad yukarıdaki denetimlerden kaçar.
    @Test func kodaElleSimgeAdiYazilmaz() throws {
        let kaynak = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../Sources/Yaver")
        let dosyalar = try #require(FileManager.default.enumerator(at: kaynak, includingPropertiesForKeys: nil))
            .compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
        #expect(!dosyalar.isEmpty)
        for dosya in dosyalar {
            let metin = try String(contentsOf: dosya, encoding: .utf8)
            #expect(!metin.contains(/(systemName|systemImage|systemSymbolName): *"/), "\(dosya.lastPathComponent)")
        }
    }

    // MARK: Menü çubuğu

    private static let kaynaklar = URL(filePath: #filePath).deletingLastPathComponent()
        .appending(path: "../../Sources/Yaver/Resources").standardizedFileURL
    private static let haller: [MenuSimgesi] = [
        .acik, .kapali, .bagli(kim: "Örnek iPhone"), .yapilacakVar(neden: "onay bekliyor"),
    ]

    /// Durum değişince menü çubuğundaki komşu simgeler kaymamalı. Testte `Bundle.main` uygulama
    /// değildir; dosyalar kaynaktan okunur.
    @Test @MainActor func menuSimgesiHerHaldeAyniBoydadir() throws {
        #expect(Set(Self.haller.map(\.cizim)) == Set(MenuCizimi.allCases))
        for durum in Self.haller {
            let resim = MenuCubuguSimgesi.goruntu(durum, klasor: Self.kaynaklar)
            #expect(resim.size == NSSize(width: 18, height: 18))
            #expect(resim.isTemplate)
            #expect(resim.accessibilityDescription == durum.erisilebilirlikEtiketi)
            let doluluk = try enKoyu(resim)
            #expect(abs(doluluk - durum.opaklik) < 0.05, "\(durum): \(doluluk)")
        }
    }

    /// Eksik dosyayı yedek simge gizler. 1x ve 2x ekran kendi çizimini kullanmalı; öbüründen
    /// küçültülen çizgi bulanıklaşır.
    @Test(arguments: haller, [18, 36]) @MainActor
    func ekranKendiCiziminiKullanir(durum: MenuSimgesi, piksel: Int) throws {
        let yol = Self.kaynaklar.appending(path: "\(durum.cizim.rawValue)-\(piksel).png")
        let dosya = try #require(NSImageRep(contentsOf: yol) as? NSBitmapImageRep, "\(yol.lastPathComponent)")
        #expect(dosya.pixelsWide == piksel && dosya.pixelsHigh == piksel)
        let cizilen = try ciz(MenuCubuguSimgesi.goruntu(durum, klasor: Self.kaynaklar), piksel: piksel)
        var fark = 0.0
        for x in 0..<piksel {
            for y in 0..<piksel {
                let beklenen = (dosya.colorAt(x: x, y: y)?.alphaComponent ?? 0) * durum.opaklik
                fark = max(fark, abs((cizilen.colorAt(x: x, y: y)?.alphaComponent ?? 0) - beklenen))
            }
        }
        #expect(fark < 0.03, "\(fark)")
    }

    /// Durum renkle değil biçimle anlatılır; küçük 1x çizimde de iki hâl birbirine benzememeli.
    @Test @MainActor func hallerBirbirindenAyrilir() throws {
        let cizimler = try Self.haller.map { try ciz(MenuCubuguSimgesi.goruntu($0, klasor: Self.kaynaklar), piksel: 18) }
        for ilk in cizimler.indices {
            for ikinci in cizimler.indices where ikinci > ilk {
                var farkli = 0
                for x in 0..<18 {
                    for y in 0..<18 {
                        let a = cizimler[ilk].colorAt(x: x, y: y)?.alphaComponent ?? 0
                        let b = cizimler[ikinci].colorAt(x: x, y: y)?.alphaComponent ?? 0
                        if abs(a - b) > 0.5 { farkli += 1 }
                    }
                }
                #expect(farkli >= 12, "\(Self.haller[ilk]) ile \(Self.haller[ikinci]): \(farkli) piksel")
            }
        }
    }

    /// Pakette dosya yoksa uygulama çökmez, simge de kaybolmaz.
    @Test(arguments: [nil, URL(filePath: "/olmayan-klasor")]) @MainActor
    func goruntuYoksaYedekCizilir(klasor: URL?) throws {
        for durum in Self.haller {
            let resim = MenuCubuguSimgesi.goruntu(durum, klasor: klasor)
            #expect(resim.size == NSSize(width: 18, height: 18))
            #expect(resim.isTemplate)
            #expect(resim.accessibilityDescription == durum.erisilebilirlikEtiketi)
            #expect(try enKoyu(resim) > 0.4)
        }
    }

    @MainActor private func ciz(_ resim: NSImage, piksel: Int) throws -> NSBitmapImageRep {
        let tuval = try #require(NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: piksel, pixelsHigh: piksel, bitsPerSample: 8, samplesPerPixel: 4,
            hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0))
        tuval.size = resim.size
        NSGraphicsContext.saveGraphicsState()
        defer { NSGraphicsContext.restoreGraphicsState() }
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: tuval)
        resim.draw(in: NSRect(origin: .zero, size: resim.size))
        return tuval
    }

    private func enKoyu(_ resim: NSImage) throws -> Double {
        let veri = try #require(resim.tiffRepresentation.flatMap(NSBitmapImageRep.init))
        var enCok = 0.0
        for x in 0..<veri.pixelsWide {
            for y in 0..<veri.pixelsHigh { enCok = max(enCok, veri.colorAt(x: x, y: y)?.alphaComponent ?? 0) }
        }
        return enCok
    }
}
