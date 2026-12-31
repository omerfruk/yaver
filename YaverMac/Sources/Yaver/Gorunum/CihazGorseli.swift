import AppKit
import Observation
import SwiftUI
import UniformTypeIdentifiers

/// Cihazın kartta ve satırda duran görseli: macOS'un o model için kendi içinde taşıdığı resim,
/// yoksa bizim çizimimiz.
///
/// Resimler Apple'ındır: çalışırken sistemden istenir, depoya ve pakete konmaz.
struct CihazGorseli: Hashable, Sendable {
    /// Sistemde görsel yoksa bu çizilir; resmin kartta kaplayacağı yeri de tür belirler.
    let cizim: CihazCizimi
    /// Aranacak modeller, yeniden eskiye: eski macOS yeni modeli tanımaz.
    var modeller: [String] = []
    /// Bu Mac'in resmi sistemden rengiyle birlikte gelir, modeli sezilmez.
    var buMac = false

    static func buMac(ad: String, model: String? = BuMac.model) -> CihazGorseli {
        CihazGorseli(cizim: BuMac.cizim(turAdi: model.flatMap { modelTuru($0)?.identifier }) ?? .mac(ad: ad), buMac: true)
    }

    /// Tailscale modeli bildirmez; adından sezilir. Sezilemeyen Mac bir modele benzetilmez, sistemin
    /// genel Mac'i çizilir.
    static func mac(ad: String, dnsAdi: String = "") -> CihazGorseli {
        let cizim = CihazCizimi.mac(ad: ad, dnsAdi: dnsAdi)
        let metin = CihazCizimi.sade(ad, dnsAdi)
        let modeller = switch cizim {
        case .dizustu where metin.contains(/\bair\b|macbook ?air|\bmba\b/): ["Mac16,12", "Mac15,12", "Mac14,2"]
        case .dizustu: ["Mac16,1", "Mac15,3", "Mac14,9", "MacBookPro18,3"]
        case .mini: ["Mac16,10", "Mac14,3"]
        case .studyo where metin.contains(/mac ?pro(?![a-z])/): ["Mac14,8"]
        case .studyo: ["Mac16,9", "Mac14,13", "Mac13,1"]
        case .masaustu where metin.contains("imac"): ["Mac16,2", "Mac15,4", "iMac21,1"]
        default: [genelMac]
        }
        return CihazGorseli(cizim: cizim, modeller: modeller)
    }

    /// Adı bir Apple ürününü söylemeyen telefon bizim çizimimizle durur.
    static func telefon(adi: String) -> CihazGorseli {
        func gecer(_ urun: String) -> Bool { adi.range(of: urun, options: .caseInsensitive) != nil }
        if gecer("ipad") { return CihazGorseli(cizim: .tablet, modeller: ["iPad16,3", "iPad13,4"]) }
        return CihazGorseli(cizim: .telefon, modeller: gecer("iphone") ? ["iPhone17,1", "iPhone15,2", "iPhone14,7"] : [])
    }

    /// Model kodu değil, sistemin "Mac" türünün adı.
    static let genelMac = "com.apple.mac"

    private static func modelTuru(_ model: String) -> UTType? {
        let tur = model == genelMac
            ? UTType(model)
            : UTType(tag: model, tagClass: UTTagClass(rawValue: "com.apple.device-model-code"), conformingTo: nil)
        // Tanınmayan modele de geçici bir tür verilir; onun simgesi boş bir belgedir.
        return tur.flatMap { $0.isDeclared ? $0 : nil }
    }

    /// Sistemden gelen ham resim.
    @MainActor static func sistemdenBul(_ gorsel: CihazGorseli) -> NSImage? {
        if gorsel.buMac { return NSImage(named: NSImage.computerName) }
        return gorsel.modeller.lazy.compactMap(modelTuru).first.map { NSWorkspace.shared.icon(for: $0) }
    }

    /// Sistemin resimleri karedir ve içlerindeki boşluk modele göre değişir. Cihazın kendisi bulunup
    /// çizimlerimizin tuvaline oturtulur: yan yana kartlarda bütün cihazlar aynı zeminde durur.
    @MainActor static func yerlestir(_ ham: NSImage, _ cizim: CihazCizimi) -> NSImage? {
        var kare = NSRect(x: 0, y: 0, width: 512, height: 512)
        guard let cg = ham.cgImage(forProposedRect: &kare, context: nil, hints: nil) else { return nil }
        let ham = NSImage(cgImage: cg, size: kare.size)
        guard let kaynak = tuval(kare.size, { ham.draw(in: kare) }), let govde = govde(kaynak) else { return nil }
        let kutu = cizim.govdeKutusu
        let olcek = min(kutu.width / govde.width, kutu.height / govde.height)
        let tuvalBoyu = CihazCizimi.boy
        let yer = NSRect(
            x: tuvalBoyu.width / 2 - govde.midX * olcek, y: CihazCizimi.zemin - govde.minY * olcek,
            width: 512 * olcek, height: 512 * olcek)
        // Dört kat: kart resmi en çok bu tuvalin boyunda, iki kat yoğun ekranda durur.
        guard let sonuc = tuval(NSSize(width: tuvalBoyu.width * 4, height: tuvalBoyu.height * 4), {
            ham.draw(in: NSRect(x: yer.minX * 4, y: yer.minY * 4, width: yer.width * 4, height: yer.height * 4))
        }) else { return nil }
        let resim = NSImage(size: tuvalBoyu)
        sonuc.size = tuvalBoyu
        resim.addRepresentation(sonuc)
        return resim
    }

    /// Telefona gidecek hâli. Kart en çok 236 noktadır, telefonun ekranı üç kat yoğundur.
    static func png(_ resim: NSImage) -> Data? {
        let boy = NSSize(width: 720, height: 480)
        return tuval(boy) { resim.draw(in: NSRect(origin: .zero, size: boy)) }?
            .converting(to: .sRGB, renderingIntent: .default)?
            .representation(using: .png, properties: [:])
    }

    private static func tuval(_ boy: NSSize, _ ciz: () -> Void) -> NSBitmapImageRep? {
        guard let resim = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: Int(boy.width), pixelsHigh: Int(boy.height), bitsPerSample: 8,
            samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0),
            let baglam = NSGraphicsContext(bitmapImageRep: resim)
        else { return nil }
        NSGraphicsContext.saveGraphicsState()
        defer { NSGraphicsContext.restoreGraphicsState() }
        NSGraphicsContext.current = baglam
        baglam.imageInterpolation = .high
        ciz()
        return resim
    }

    /// Yarı saydam gölge dışında kalan yer; y yukarı doğru artar.
    private static func govde(_ resim: NSBitmapImageRep) -> NSRect? {
        guard let veri = resim.bitmapData else { return nil }
        var (sol, sag, ust, alt) = (resim.pixelsWide, -1, resim.pixelsHigh, -1)
        for y in 0..<resim.pixelsHigh {
            for x in 0..<resim.pixelsWide where veri[y * resim.bytesPerRow + x * resim.samplesPerPixel + 3] > 200 {
                (sol, sag, ust, alt) = (min(sol, x), max(sag, x), min(ust, y), max(alt, y))
            }
        }
        guard sag >= sol else { return nil }
        return NSRect(x: sol, y: resim.pixelsHigh - 1 - alt, width: sag - sol + 1, height: alt - ust + 1)
    }
}

/// Hazırlanmış görseller. Sistem bir resmi ilk kez istendiğinde yerine boş ya da kesik çizgili geçici
/// bir çerçeve verebilir ve gerçeğini arkada yükler, bittiğini de bildirmez. Bu yüzden ilk gösterimden
/// sonra resim yeniden istenir; değiştiyse ekrandaki de değişir.
@MainActor
@Observable
final class CihazGorselleri {
    static let ortak = CihazGorselleri()

    private var hazirlar: [CihazGorseli: NSImage] = [:]
    @ObservationIgnored private var ilkler: [CihazGorseli: NSImage] = [:]
    @ObservationIgnored private var izleyenler: [CihazGorseli: (NSImage) -> Void] = [:]
    @ObservationIgnored private let bul: (CihazGorseli) -> NSImage?
    @ObservationIgnored private let bekle: (Duration) async -> Void

    /// Yavaş bir Mac'te geç gelen resim de yakalansın diye araları açılır.
    private static let beklemeler: [Duration] = [.milliseconds(500), .seconds(2), .seconds(6)]

    /// - Parameter bekle: Testler gerçek zaman beklemez.
    init(
        bul: @escaping (CihazGorseli) -> NSImage? = { CihazGorseli.sistemdenBul($0) },
        bekle: @escaping (Duration) async -> Void = { try? await Task.sleep(for: $0) }
    ) {
        self.bul = bul
        self.bekle = bekle
    }

    func resim(_ gorsel: CihazGorseli) -> NSImage {
        if let hazir = hazirlar[gorsel] ?? ilkler[gorsel] { return hazir }
        let ilk = iste(gorsel)
        // Görünüm çizilirken izlenen değer değiştirilmez; ilk resim izlenmeyen yerde durur.
        ilkler[gorsel] = ilk
        if !gorsel.modeller.isEmpty || gorsel.buMac { Task { await denetle(gorsel, ilk) } }
        return ilk
    }

    /// Sistemin resmini hemen ve sonradan değiştikçe bildirir. Sistemde resim yoksa çağrılmaz:
    /// telefonun kendi çizimi zaten vardır.
    func izle(_ gorsel: CihazGorseli, _ degisti: @escaping (NSImage) -> Void) {
        izleyenler[gorsel] = degisti
        bildir(gorsel, resim(gorsel))
    }

    private func bildir(_ gorsel: CihazGorseli, _ resim: NSImage) {
        if resim !== gorsel.cizim.goruntu { izleyenler[gorsel]?(resim) }
    }

    private func iste(_ gorsel: CihazGorseli) -> NSImage {
        bul(gorsel).flatMap { CihazGorseli.yerlestir($0, gorsel.cizim) } ?? gorsel.cizim.goruntu
    }

    private func denetle(_ gorsel: CihazGorseli, _ ilk: NSImage) async {
        var son = ilk.tiffRepresentation
        for sure in Self.beklemeler {
            await bekle(sure)
            let yeni = iste(gorsel), veri = yeni.tiffRepresentation
            guard veri != son else { continue }
            son = veri
            hazirlar[gorsel] = yeni
            bildir(gorsel, yeni)
        }
    }
}

/// Süstür: cihazın adı ve durumu yazıyla söylenir.
struct CihazResmi: View {
    let gorsel: CihazGorseli
    let genislik: CGFloat
    /// Ulaşılamayan cihazın resmi söner; durum yazıdan önce de göze çarpar.
    var sonuk = false

    var body: some View {
        Image(nsImage: CihazGorselleri.ortak.resim(gorsel))
            .resizable()
            .interpolation(.high)
            .frame(width: genislik, height: genislik * 2 / 3)
            .saturation(sonuk ? 0.15 : 1)
            .opacity(sonuk ? 0.55 : 1)
            .accessibilityHidden(true)
    }
}
