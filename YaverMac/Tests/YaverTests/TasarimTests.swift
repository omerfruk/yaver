import AppKit
import Foundation
import Testing
@testable import Yaver

/// Mac uygulaması telefonla aynı renkleri ve çizimleri kullanır. İki kopya sessizce
/// ayrışmasın diye telefon arayüzünün dosyalarıyla karşılaştırılır.
struct TasarimTests {
    private static let web = URL(filePath: #filePath).deletingLastPathComponent()
        .appending(path: "../../../yaver-servis/web").standardizedFileURL

    private static let belirtecler = Result { try String(contentsOf: web.appending(path: "stil/belirtecler.css"), encoding: .utf8) }
    private static let ikonlar = Result { try String(contentsOf: web.appending(path: "ikonlar.svg"), encoding: .utf8) }

    /// `#RRGGBB` ya da `rgb(r g b / a)`.
    private func boya(_ css: Substring) throws -> Renk.Boya {
        if let es = css.wholeMatch(of: /#([0-9A-Fa-f]{6})/) { return Renk.Boya(try #require(UInt32(es.1, radix: 16))) }
        let es = try #require(css.wholeMatch(of: /rgb\((\d+) (\d+) (\d+) \/ ([\d.]+)\)/), "\(css)")
        let kanallar = try [es.1, es.2, es.3].map { try #require(UInt32($0)) }
        return Renk.Boya(kanallar[0] << 16 | kanallar[1] << 8 | kanallar[2], try #require(Double(es.4)))
    }

    @Test(arguments: Renk.allCases.filter { $0 != .camTonu })
    func renkTelefondakiyleAynidir(renk: Renk) throws {
        // İlk tanım asıl değerdir; yüksek karşıtlık gibi hâller dosyanın sonunda yeniden yazar.
        let satir = try #require(
            Self.belirtecler.get().split(separator: "\n").first { $0.contains("\(renk.rawValue):") }, "\(renk.rawValue)")
        let es = try #require(satir.firstMatch(of: /light-dark\((#\w+|rgb\([^)]*\)), (#\w+|rgb\([^)]*\))\)/), "\(satir)")
        #expect(try renk.tonlar.acik == boya(es.1))
        #expect(try renk.tonlar.koyu == boya(es.2))
    }

    private func sade(_ metin: some StringProtocol) -> [String] {
        metin.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty }
    }

    @Test(arguments: [CihazCizimi.dizustu, .masaustu, .mini, .studyo, .telefon])
    func cizimTelefondakiyleAynidir(cizim: CihazCizimi) throws {
        let dosya = try Self.ikonlar.get()
        let bas = try #require(dosya.range(of: "<symbol id=\"cihaz-\(cizim.rawValue)\" viewBox=\"0 0 240 160\">"))
        let son = try #require(dosya.range(of: "</symbol>", range: bas.upperBound..<dosya.endIndex))
        #expect(sade(cizim.govde) == sade(dosya[bas.upperBound..<son.lowerBound]))
        for satir in sade(CihazCizimi.boyalar) { #expect(dosya.contains(satir), "\(satir)") }
    }

    /// Okunamayan çizim hata vermez, kartta boş yer kalır.
    @Test(arguments: CihazCizimi.allCases) @MainActor
    func cizimBosDegildir(cizim: CihazCizimi) throws {
        let boy = NSSize(width: 120, height: 80)
        let tuval = try #require(NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: 120, pixelsHigh: 80, bitsPerSample: 8, samplesPerPixel: 4,
            hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0))
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: tuval)
        cizim.goruntu.draw(in: NSRect(origin: .zero, size: boy))
        NSGraphicsContext.restoreGraphicsState()
        var dolu = 0
        var renkler = Set<Int>()
        for x in stride(from: 0, to: 120, by: 2) {
            for y in stride(from: 0, to: 80, by: 2) {
                guard let renk = tuval.colorAt(x: x, y: y), renk.alphaComponent > 0.95 else { continue }
                dolu += 1
                renkler.insert(Int(renk.brightnessComponent * 20))
            }
        }
        #expect(dolu > 250, "\(dolu)")
        // Geçişler okunmazsa gövde tek renk çıkar.
        #expect(renkler.count > 5, "\(renkler.sorted())")
    }

    @Test(arguments: [
        ("Ömer’in MacBook Air’i", "", CihazCizimi.dizustu), ("Örnek Mac", "ornek-macbook.tail1234.ts.net", .dizustu),
        ("TAŞINABİLİR", "", .dizustu), ("Macmini9,1", "", .mini), ("ev-mac-mini", "", .mini), ("Stüdyo", "", .studyo),
        ("Mac Pro", "", .studyo), ("Ofis iMac’i", "", .masaustu), ("Örnek Mac", "", .masaustu),
        // Tailnet'in adı Mac'in türünü söylemez.
        ("Ofis", "ofis.macbook.ts.net", .masaustu),
    ])
    func macinCizimiAdindanSezilir(ad: String, dnsAdi: String, cizim: CihazCizimi) {
        #expect(CihazCizimi.mac(ad: ad, dnsAdi: dnsAdi) == cizim)
    }

    // MARK: Sistemin görselleri

    @Test(arguments: [
        ("Ömer’in MacBook Air’i", "Mac16,12"), ("ornek-macbook-pro", "Mac16,1"), ("ev-mac-mini", "Mac16,10"), ("Stüdyo", "Mac16,9"),
        ("Mac Pro", "Mac14,8"), ("Ofis iMac’i", "Mac16,2"), ("Örnek Mac", CihazGorseli.genelMac),
    ])
    func macinModeliAdindanSezilir(ad: String, model: String) {
        #expect(CihazGorseli.mac(ad: ad).modeller.first == model)
    }

    @Test func buMacinTuruModelindenBilinir() {
        #expect(BuMac.cizim(turAdi: "com.apple.macbookpro-14-2024") == .dizustu)
        #expect(BuMac.cizim(turAdi: "com.apple.macmini-2024") == .mini)
        #expect(BuMac.cizim(turAdi: "com.apple.macstudio-2025") == .studyo)
        #expect(BuMac.cizim(turAdi: "com.apple.imac-2024") == .masaustu)
        #expect(BuMac.cizim(turAdi: "dyn.age4d4") == nil)
        #expect(BuMac.model?.isEmpty == false)
        #expect(CihazGorseli.buMac(ad: "Ev mini", model: nil).cizim == .mini, "model bilinmiyorsa ada bakılır")
    }

    /// Kare tuvalin ortasında bir gövde, altında yarı saydam gölge.
    @MainActor private func ornekResim(_ govde: NSRect) -> NSImage {
        NSImage(size: NSSize(width: 512, height: 512), flipped: false) { _ in
            NSColor.black.withAlphaComponent(0.3).setFill()
            NSRect(x: govde.minX, y: govde.minY - 20, width: govde.width, height: 20).fill()
            NSColor.red.setFill()
            govde.fill()
            return true
        }
    }

    @MainActor private func govde(_ resim: NSImage) throws -> NSRect {
        let veri = try #require(resim.representations.first as? NSBitmapImageRep)
        var kutu = NSRect.null
        for x in 0..<veri.pixelsWide {
            for y in 0..<veri.pixelsHigh where (veri.colorAt(x: x, y: y)?.alphaComponent ?? 0) > 0.8 {
                kutu = kutu.union(NSRect(x: x, y: veri.pixelsHigh - 1 - y, width: 1, height: 1))
            }
        }
        let olcek = resim.size.width / CGFloat(veri.pixelsWide)
        return kutu.applying(CGAffineTransform(scaleX: olcek, y: olcek))
    }

    /// Yan yana kartlarda cihazlar aynı çizgide durur; resmin içindeki boşluk yeri değiştirmez.
    @Test @MainActor func gorsellerAyniZemindeDurur() throws {
        for (ham, cizim) in [
            (NSRect(x: 60, y: 200, width: 400, height: 90), CihazCizimi.mini), (NSRect(x: 180, y: 30, width: 150, height: 440), .telefon),
            (NSRect(x: 30, y: 90, width: 300, height: 180), .dizustu),
        ] {
            let resim = try #require(CihazGorseli.yerlestir(ornekResim(ham), cizim))
            let yer = try govde(resim)
            #expect(resim.size == CihazCizimi.boy)
            #expect(abs(yer.minY - CihazCizimi.zemin) <= 1, "\(cizim): \(yer)")
            #expect(abs(yer.midX - CihazCizimi.boy.width / 2) <= 1, "\(cizim): \(yer)")
            #expect(yer.width <= cizim.govdeKutusu.width + 1 && yer.height <= cizim.govdeKutusu.height + 1)
            #expect(abs(yer.width / yer.height - ham.width / ham.height) < 0.1, "oranı bozulmaz")
        }
        #expect(CihazGorseli.yerlestir(NSImage(size: NSSize(width: 512, height: 512), flipped: false) { _ in true }, .mini) == nil, "boş resim")
    }

    /// Sistem ilk istekte geçici bir çerçeve verir; gerçeği gelince ekrandaki değişir.
    @Test @MainActor func gecGelenGorselYerineGecer() async throws {
        let gecici = ornekResim(NSRect(x: 100, y: 100, width: 300, height: 300))
        let gercek = ornekResim(NSRect(x: 60, y: 200, width: 400, height: 90))
        var istek = 0
        let gorseller = CihazGorselleri(bul: { _ in istek += 1; return istek < 3 ? gecici : gercek }, bekle: { _ in await Task.yield() })
        let gorsel = CihazGorseli.mac(ad: "ev-mini")
        let ilk = gorseller.resim(gorsel)
        #expect(gorseller.resim(gorsel) === ilk)
        for _ in 0..<1000 where istek < 4 { await Task.yield() }
        let son = gorseller.resim(gorsel)
        #expect(son !== ilk)
        #expect(try govde(son).width > 2 * govde(son).height)
        for _ in 0..<50 { await Task.yield() }
        #expect(istek == 4, "sonsuza dek sorulmaz")
    }

    /// Servise önce eldeki, sonra gerçeği gider; sistemde resim yoksa hiçbiri gitmez.
    @Test @MainActor func telefonaGidecekResimDegisinceYenilenir() async throws {
        let gecici = ornekResim(NSRect(x: 100, y: 100, width: 300, height: 300))
        let gercek = ornekResim(NSRect(x: 60, y: 200, width: 400, height: 90))
        var istek = 0, gidenler: [NSImage] = []
        let gorseller = CihazGorselleri(bul: { _ in istek += 1; return istek < 2 ? gecici : gercek }, bekle: { _ in await Task.yield() })
        gorseller.izle(.buMac(ad: "Örnek", model: nil)) { gidenler.append($0) }
        #expect(gidenler.count == 1)
        for _ in 0..<1000 where istek < 4 { await Task.yield() }
        #expect(gidenler.count == 2, "aynı resim yeniden yollanmaz")
        #expect(gidenler.last.flatMap(CihazGorseli.png) != gidenler.first.flatMap(CihazGorseli.png))

        let bos = CihazGorselleri(bul: { _ in nil }, bekle: { _ in })
        bos.izle(.buMac(ad: "Örnek", model: nil)) { _ in Issue.record("çizim yollanmaz") }
    }

    /// Servis 512 KB'tan büyüğünü almaz; telefon da onu saklar.
    @Test(arguments: CihazCizimi.allCases) @MainActor
    func telefonaGidecekResimKucuktur(cizim: CihazCizimi) throws {
        let png = try #require(CihazGorseli.png(cizim.goruntu))
        let resim = try #require(NSBitmapImageRep(data: png))
        #expect(resim.pixelsWide == 720 && resim.pixelsHigh == 480 && resim.hasAlpha)
        #expect(png.count < 256 << 10, "\(png.count)")
    }

    /// Sistemde görsel yoksa kart boş kalmaz.
    @Test @MainActor func gorselYoksaCizimDurur() {
        let gorseller = CihazGorselleri(bul: { _ in nil }, bekle: { _ in })
        #expect(gorseller.resim(.mac(ad: "ev-mini")) === CihazCizimi.mini.goruntu)
    }

    // MARK: Yerleşim

    @Test(arguments: [
        (1, 3, [1]), (2, 3, [2]), (3, 3, [3]), (4, 3, [2, 2]), (5, 3, [3, 2]), (7, 3, [3, 2, 2]), (8, 3, [3, 3, 2]), (3, 1, [1, 1, 1]),
        (0, 3, []),
    ] as [(Int, Int, [Int])])
    @MainActor func kartlarSiralaraDengeliBolunur(sayi: Int, enCok: Int, beklenen: [Int]) {
        let siralar = CihazlarSayfasi.dagit(Array(0..<sayi), enCok: enCok)
        #expect(siralar.map(\.count) == beklenen)
        #expect(siralar.flatMap { $0 } == Array(0..<sayi), "sıra bozulmaz")
    }

    /// Alttaki iki yüzeyin arası, üstteki kartların bir aralığının tam altındadır.
    @Test @MainActor func altYuzeylerKartlarlaHizalidir() {
        let aralik = Olcu.pencereKenari
        for ustSira in 1...4 {
            let sol = CihazlarSayfasi.solEn(en: 900, ustSira: ustSira)
            let sutun = CGFloat(max(2, ustSira)), kart = (900 - (sutun - 1) * aralik) / sutun
            let sinirlar = (1..<Int(sutun)).map { CGFloat($0) * kart + CGFloat($0 - 1) * aralik }
            #expect(sinirlar.contains { abs($0 - sol) < 0.01 }, "\(ustSira): \(sol), \(sinirlar)")
        }
    }

    @Test @MainActor func baglanilabilenAcikCihazKarttir() {
        func cihaz(_ id: String, _ tur: CihazTuru, acik: Bool = true) -> TailnetCihazi {
            TailnetCihazi(id: id, ad: id, tur: tur, acik: acik)
        }
        let karisik = [cihaz("mac", .mac), cihaz("linux", .linux), cihaz("tel", .iOS), cihaz("kapali", .mac, acik: false)]
        let durum = UygulamaDurumu(macAdi: "Örnek Mac")
        func acici(_ kurulular: Set<String>) -> CihazAcici {
            CihazAcici(durum: durum, sistem: SahteSistem(kurulular: kurulular), ayarlar: Ayarlar(depo: BellekDeposu()))
        }
        let eylemler = acici([]).eylemler
        let (kartlar, satirlar) = CihazListesiGorunumu.ayir(karisik, eylemler: eylemler)
        #expect(kartlar.map(\.id) == ["mac", "linux"])
        #expect(satirlar.map(\.id) == ["tel", "kapali"])
        // iPhone, macOS'ta iPhone Yansıtma varsa kart olur.
        let yansitmali = acici(["com.apple.ScreenContinuity"]).eylemler
        #expect(CihazListesiGorunumu.ayir(karisik, eylemler: yansitmali).kartlar.map(\.id) == ["mac", "linux", "tel"])
        // Sınır aşılınca hiçbiri kart olmaz: yarısı kart yarısı satır duran liste taranmaz.
        let cok = (1...5).map { cihaz("\($0)", .mac) } + [cihaz("tel", .iOS)]
        #expect(CihazListesiGorunumu.ayir(cok, eylemler: eylemler).kartlar.isEmpty)
        #expect(CihazListesiGorunumu.ayir(cok, eylemler: eylemler).satirlar.map(\.id) == cok.map(\.id))
        #expect(CihazListesiGorunumu.ayir(Array(cok.dropFirst()), eylemler: eylemler).kartlar.count == 4)
    }
}
