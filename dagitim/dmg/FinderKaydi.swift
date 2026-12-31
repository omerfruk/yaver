import Foundation

/// Finder'ın klasör düzenini okuduğu `.DS_Store` dosyası. Düzeni Finder'a kurdurmak için ona komut
/// göndermek gerekirdi: bu, kullanıcıdan izin ister ve CI'da ekran olmadığı için çalışmaz.
///
/// Biçim Apple'ca belgelenmemiştir ama yıllardır değişmedi: sayfalara bölünmüş bir dosya ve içinde
/// ada göre sıralı kayıtlar. Bizim kayıtlarımız tek sayfaya sığar, ağaç kurmak gerekmez.
struct FinderKaydi {
    private struct Kayit {
        let ad: String
        let kod: String
        let deger: Data
    }

    private var kayitlar: [Kayit] = []

    /// Dosyanın simgesinin ortası, pencerenin sol üst köşesinden.
    mutating func konum(_ ad: String, _ nokta: CGPoint) {
        var veri = Data()
        veri.ekle(UInt32(nokta.x))
        veri.ekle(UInt32(nokta.y))
        veri.ekle(UInt32.max)
        veri.ekle(0xFFFF_0000 as UInt32)
        blob(ad, "Iloc", veri)
    }

    mutating func pencere(_ ayar: [String: Any]) throws { blob(".", "bwsp", try liste(ayar)) }
    mutating func simgeGorunumu(_ ayar: [String: Any]) throws {
        blob(".", "icvp", try liste(ayar))
        // Klasör simge görünümünde açılsın; yoksa kullanıcının varsayılanı (ör. liste) geçerli olur.
        kayitlar.append(Kayit(ad: ".", kod: "icvl", deger: Data("typeicnv".utf8)))
        kayitlar.append(Kayit(ad: ".", kod: "vSrn", deger: Data("long".utf8) + [0, 0, 0, 1]))
    }

    private mutating func blob(_ ad: String, _ kod: String, _ veri: Data) {
        var deger = Data("blob".utf8)
        deger.ekle(UInt32(veri.count))
        kayitlar.append(Kayit(ad: ad, kod: kod, deger: deger + veri))
    }

    private func liste(_ ayar: [String: Any]) throws -> Data {
        try PropertyListSerialization.data(fromPropertyList: ayar, format: .binary, options: 0)
    }

    // MARK: Dosya

    private static let sayfa = 4096

    func dosya() throws -> Data {
        // Finder kayıtları ikili aramayla bulur; sırasız dosyada bir kısmını görmez.
        let sirali = kayitlar.sorted { ($0.ad.lowercased(), $0.kod) < ($1.ad.lowercased(), $1.kod) }
        var yaprak = Data()
        yaprak.ekle(0 as UInt32)
        yaprak.ekle(UInt32(sirali.count))
        for kayit in sirali {
            yaprak.ekle(UInt32(kayit.ad.utf16.count))
            for birim in kayit.ad.utf16 { yaprak.ekle(birim) }
            yaprak += Data(kayit.kod.utf8) + kayit.deger
        }
        guard yaprak.count <= Self.sayfa else { throw Hata("Finder kaydı bir sayfaya sığmıyor: \(yaprak.count) bayt") }

        var ust = Data()
        // Kök sayfanın numarası, ağacın derinliği, kayıt ve sayfa sayısı, sayfa boyu.
        for sayi in [2, 0, sirali.count, 1, Self.sayfa] { ust.ekle(UInt32(sayi)) }

        // Bölümler: 0 dizin (2048'de, 2^11), 1 üst bilgi (32'de, 2^5), 2 yaprak (4096'da, 2^12).
        // Adresin alt beş biti boyun üssüdür; yerler de boylarının katı olmak zorundadır.
        let adresler: [UInt32] = [2048 | 11, 32 | 5, 4096 | 12]
        var dizin = Data()
        dizin.ekle(UInt32(adresler.count))
        dizin.ekle(0 as UInt32)
        for adres in adresler + Array(repeating: 0, count: 256 - adresler.count) { dizin.ekle(adres) }
        dizin.ekle(1 as UInt32)
        dizin += [4] + Data("DSDB".utf8)
        dizin.ekle(1 as UInt32)
        for bos in Self.bosYerler {
            dizin.ekle(UInt32(bos.count))
            for yer in bos { dizin.ekle(yer) }
        }

        var bas = Data("Bud1".utf8)
        for sayi in [2048, 2048, 2048] { bas.ekle(UInt32(sayi)) }
        bas += [0, 0, 0x10, 0x0C, 0, 0, 0, 0x87, 0, 0, 0x20, 0x0B, 0, 0, 0, 0]

        var govde = Data(count: 8192)
        for (yer, parca) in [(0, bas), (32, ust), (2048, dizin), (4096, yaprak)] {
            govde.replaceSubrange(yer..<yer + parca.count, with: parca)
        }
        return Data([0, 0, 0, 1]) + govde
    }

    /// Boş yerler, boylarının üssüne göre. Finder düzeni değiştirip kaydederken yeri buradan alır.
    private static let bosYerler: [[UInt32]] = (0..<32).map { us in
        switch us {
        case 6...10: [1 << us]
        case 13...30: [1 << us]
        default: []
        }
    }
}

/// Finder zemin resmini yoluyla değil bu kayıtla bulur ("alias"). Sistemin kendi işlevi buraya
/// görüntünün bu Mac'teki tam yolunu da yazardı; o yol dağıtılan dosyaya girmesin diye elle kurulur.
struct ZeminKaydi {
    let birimAdi: String
    let birimTarihi: Date
    let klasor: String
    let klasorKimligi: UInt32
    let dosya: String
    let dosyaKimligi: UInt32
    let dosyaTarihi: Date

    /// Bağlı birimdeki dosyadan.
    init(birim: URL, klasor: String, dosya: String) throws {
        func bilgi(_ yol: URL) throws -> (kimlik: UInt32, tarih: Date) {
            let ozellik = try FileManager.default.attributesOfItem(atPath: yol.path)
            guard let kimlik = (ozellik[.systemFileNumber] as? NSNumber).flatMap({ UInt32(exactly: $0.uint64Value) }),
                  let tarih = ozellik[.creationDate] as? Date
            else { throw Hata("bilgisi okunamadı: \(yol.path)") }
            return (kimlik, tarih)
        }
        let degerler = try birim.resourceValues(forKeys: [.volumeNameKey, .volumeCreationDateKey])
        guard let ad = degerler.volumeName, let tarih = degerler.volumeCreationDate else {
            throw Hata("birimin adı ya da tarihi okunamadı")
        }
        birimAdi = ad
        birimTarihi = tarih
        self.klasor = klasor
        self.dosya = dosya
        klasorKimligi = try bilgi(birim.appending(path: klasor)).kimlik
        (dosyaKimligi, dosyaTarihi) = try bilgi(birim.appending(path: klasor).appending(path: dosya))
    }

    var veri: Data {
        // Bu biçimdeki zaman 1904'ten başlar.
        func saniye(_ tarih: Date) -> UInt32 { UInt32(tarih.timeIntervalSince1970 + 2_082_844_800) }
        func ince(_ tarih: Date) -> Data {
            var veri = Data()
            veri.ekle(UInt64((tarih.timeIntervalSince1970 + 2_082_844_800) * 65536))
            return veri
        }
        func pascal(_ metin: String, _ boy: Int) -> Data {
            let harfler = Data(metin.utf8.prefix(boy - 1))
            return Data([UInt8(harfler.count)]) + harfler + Data(count: boy - 1 - harfler.count)
        }
        func utf16(_ metin: String) -> Data {
            var veri = Data()
            veri.ekle(UInt16(metin.utf16.count))
            for birim in metin.utf16 { veri.ekle(birim) }
            return veri
        }

        var govde = Data()
        govde.ekle(0 as UInt16)  // hedef dosyadır
        govde += pascal(birimAdi, 28)
        govde.ekle(saniye(birimTarihi))
        govde += Data("H+".utf8)
        govde.ekle(5 as UInt16)  // çıkarılabilir birim
        govde.ekle(klasorKimligi)
        govde += pascal(dosya, 64)
        govde.ekle(dosyaKimligi)
        govde.ekle(saniye(dosyaTarihi))
        govde += Data(count: 8)
        govde.ekle(UInt16.max)
        govde.ekle(UInt16.max)
        govde.ekle(0 as UInt32)
        govde += Data(count: 12)

        var kimlik = Data()
        kimlik.ekle(klasorKimligi)
        let ekler: [(UInt16, Data)] = [
            (0, Data(klasor.utf8)), (1, kimlik), (2, Data("\(birimAdi):\(klasor):\(dosya)".utf8)),
            (14, utf16(dosya)), (15, utf16(birimAdi)), (16, ince(birimTarihi)), (17, ince(dosyaTarihi)),
            (18, Data("/\(klasor)/\(dosya)".utf8)), (19, Data("/Volumes/\(birimAdi)".utf8)),
        ]
        for (tur, ek) in ekler {
            govde.ekle(tur)
            govde.ekle(UInt16(ek.count))
            govde += ek
            if ek.count % 2 == 1 { govde.append(0) }
        }
        govde.ekle(UInt16.max)
        govde.ekle(0 as UInt16)

        var kayit = Data(count: 4)
        kayit.ekle(UInt16(govde.count + 8))
        kayit.ekle(2 as UInt16)
        return kayit + govde
    }
}

struct Hata: Error, CustomStringConvertible {
    let description: String
    init(_ metin: String) { description = metin }
}

extension Data {
    fileprivate mutating func ekle(_ sayi: some FixedWidthInteger) {
        Swift.withUnsafeBytes(of: sayi.bigEndian) { append(contentsOf: $0) }
    }
}
