import AppKit

/// Bozuk bir düzen hata vermez: Finder onu yok sayar, pencere düz ve boş açılır. Bu yüzden bitmiş
/// görüntü burada, yazan koddan ayrı bir okuyucuyla ve sistemin kendi çözücüsüyle yeniden okunur.
struct Denetim {
    let birim: URL

    @MainActor func calistir() throws {
        let dosya = try Data(contentsOf: birim.appending(path: ".DS_Store"))
        let kayitlar = try oku(dosya)

        let gorunenler = try FileManager.default.contentsOfDirectory(atPath: birim.path).filter { !$0.hasPrefix(".") }
        try kosul(Set(gorunenler) == [Duzen.uygulama, Duzen.kisayol], "birimde beklenmeyen dosyalar: \(gorunenler)")
        for (ad, kart) in zip([Duzen.uygulama, Duzen.kisayol], Duzen.kartlar) {
            guard let konum = kayitlar["\(ad)/Iloc"], konum.count == 16 else { throw Hata("\(ad) için konum yok") }
            let orta = CGPoint(x: Double(konum.sayi(0)), y: Double(konum.sayi(4)))
            let simge = CGRect(x: orta.x - Duzen.simge / 2, y: orta.y - Duzen.simge / 2, width: Duzen.simge, height: Duzen.simge)
            try kosul(kart.contains(simge.union(Duzen.adAlani(kart))) && orta.x == kart.midX, "\(ad) kartında durmuyor: \(orta)")
        }

        let pencere = try liste(kayitlar["./bwsp"])
        try kosul(NSRectFromString(pencere["WindowBounds"] as? String ?? "").size
            == CGSize(width: Duzen.icerik.width, height: Duzen.icerik.height + Duzen.baslikCubugu), "pencere boyu yanlış")
        try kosul(kayitlar["./icvl"] == Data("icnv".utf8), "klasör simge görünümünde açılmıyor")
        let gorunum = try liste(kayitlar["./icvp"])
        try kosul(gorunum["backgroundType"] as? Int == 2, "zemin resim değil")
        guard let zeminKaydi = gorunum["backgroundImageAlias"] as? Data else { throw Hata("zemin kaydı yok") }

        let zemin = birim.appending(path: Duzen.zeminKlasoru).appending(path: Duzen.zeminDosyasi)
        let bulunan = try coz(zeminKaydi)
        try kosul(try kimlik(bulunan) == kimlik(zemin), "zemin kaydı başka dosyayı gösteriyor: \(bulunan.path)")

        // Kayıt görüntünün derlendiği yeri taşımasın: bu dosya herkese gider.
        for iz in [NSHomeDirectory(), NSUserName()] {
            let bicimler = [Data(iz.utf8), iz.data(using: .utf16BigEndian), iz.data(using: .utf16LittleEndian)]
            for bicim in bicimler.compactMap({ $0 }) where dosya.range(of: bicim) != nil { throw Hata("düzen derleyenin izini taşıyor: \(iz)") }
        }
        try zeminiDenetle(zemin)
    }

    // MARK: Zemin

    private func zeminiDenetle(_ yol: URL) throws {
        let katlar = NSBitmapImageRep.imageReps(with: try Data(contentsOf: yol)).compactMap { $0 as? NSBitmapImageRep }
        try kosul(katlar.map(\.pixelsWide) == [1, 2].map { Int(Duzen.resim.width) * $0 }, "zemin 1x ve 2x taşımıyor")
        try kosul(katlar.allSatisfy { $0.size == Duzen.resim }, "zeminin nokta boyu yanlış")
        let kat = katlar[0]
        // Finder adı siyah yazar, rengi seçilemez.
        for kart in Duzen.kartlar {
            let oran = (enKoyu(kat, Duzen.adAlani(kart)) + 0.05) / 0.05
            try kosul(oran >= 4.5, "ad kartın üstünde okunmuyor: \(oran)")
            // Cam da manzara da çizilmiş olmalı: ikisi aynı renkse biri eksiktir.
            let icerde = enKoyu(kat, CGRect(x: kart.midX, y: kart.maxY - 6, width: 4, height: 2))
            let disarda = enKoyu(kat, CGRect(x: Duzen.icerik.width / 2, y: kart.maxY - 6, width: 4, height: 2))
            try kosul(icerde > disarda * 1.5, "kart manzaradan ayrılmıyor: \(icerde), \(disarda)")
        }
    }

    /// Alandaki en koyu noktanın bağıl parlaklığı (WCAG).
    private func enKoyu(_ kat: NSBitmapImageRep, _ alan: CGRect) -> Double {
        func dogrusal(_ k: CGFloat) -> Double { k <= 0.04045 ? k / 12.92 : pow((k + 0.055) / 1.055, 2.4) }
        var en = 1.0
        for x in Int(alan.minX)..<Int(alan.maxX) {
            for y in Int(alan.minY)..<Int(alan.maxY) {
                guard let renk = kat.colorAt(x: x, y: y)?.usingColorSpace(.sRGB) else { return 0 }
                en = min(en, 0.2126 * dogrusal(renk.redComponent) + 0.7152 * dogrusal(renk.greenComponent)
                    + 0.0722 * dogrusal(renk.blueComponent))
            }
        }
        return en
    }

    // MARK: Okuma

    /// "ad/kod" → değer. Dosyanın içindeki adresleri izler, yazanın yerleşimini bilmez.
    private func oku(_ dosya: Data) throws -> [String: Data] {
        let govde = Data(dosya.dropFirst(4))
        try kosul(govde.prefix(4) == Data("Bud1".utf8), "Finder kaydı değil")
        let dizin = Data(govde.dropFirst(govde.sayi(4)).prefix(govde.sayi(8)))
        func bolum(_ sira: Int) -> Data {
            let adres = dizin.sayi(8 + 4 * sira)
            return Data(govde.dropFirst(adres & ~31).prefix(1 << (adres & 31)))
        }
        let icindekiler = 8 + 4 * 256
        try kosul(dizin.sayi(icindekiler) == 1 && dizin.dropFirst(icindekiler + 5).prefix(4) == Data("DSDB".utf8), "dizin bozuk")
        let ust = bolum(dizin.sayi(icindekiler + 9))
        let yaprak = bolum(ust.sayi(0))
        try kosul(ust.sayi(4) == 0 && yaprak.sayi(0) == 0 && yaprak.sayi(4) == ust.sayi(8), "kayıt sayısı tutmuyor")

        var kayitlar: [String: Data] = [:]
        var yer = 8
        func al(_ boy: Int) -> Data {
            defer { yer += boy }
            return Data(yaprak.dropFirst(yer).prefix(boy))
        }
        for _ in 0..<yaprak.sayi(4) {
            let ad = String(data: al(al(4).sayi(0) * 2), encoding: .utf16BigEndian) ?? ""
            let kod = String(decoding: al(4), as: UTF8.self)
            let tur = String(decoding: al(4), as: UTF8.self)
            kayitlar["\(ad)/\(kod)"] = al(tur == "blob" ? al(4).sayi(0) : 4)
        }
        return kayitlar
    }

    private func liste(_ veri: Data?) throws -> [String: Any] {
        guard let veri, let liste = try PropertyListSerialization.propertyList(from: veri, format: nil) as? [String: Any]
        else { throw Hata("Finder ayarı okunamadı") }
        return liste
    }

    /// İşlev eski sayılıyor ama bu tür kaydı okuyan tek sistem işlevi budur; Finder da aynı kaydı okur.
    private func coz(_ kayit: Data) throws -> URL {
        guard let imlec = CFURLCreateBookmarkDataFromAliasRecord(nil, kayit as CFData)?.takeRetainedValue() else {
            throw Hata("zemin kaydı sistemce okunamadı")
        }
        var eski = false
        return try URL(resolvingBookmarkData: imlec as Data, options: [.withoutUI, .withoutMounting], bookmarkDataIsStale: &eski)
    }

    private func kimlik(_ yol: URL) throws -> [Int?] {
        let ozellik = try FileManager.default.attributesOfItem(atPath: yol.path)
        return [.systemNumber, .systemFileNumber].map { (ozellik[$0] as? NSNumber)?.intValue }
    }

    private func kosul(_ dogru: Bool, _ mesaj: String) throws {
        if !dogru { throw Hata(mesaj) }
    }
}

extension Data {
    /// Dört baytlık sayı; dosya kısaysa 0.
    fileprivate func sayi(_ yer: Int) -> Int {
        let parca = dropFirst(yer).prefix(4)
        return parca.count == 4 ? parca.reduce(0) { $0 << 8 | Int($1) } : 0
    }
}
