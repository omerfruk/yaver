/// Uzak cihazdaki kullanıcı adı. Var olan her değer denetimden geçmiştir; ham metin
/// kabuk dosyasına ya da adrese ulaşamaz.
struct KullaniciAdi: Equatable, Sendable {
    let metin: String

    /// `^[a-z_][a-z0-9_.-]{0,31}$`
    ///
    /// Baytlara bakılır: harfin üstüne ayrı kodla eklenen işaretler ve satır sonları
    /// düzenli ifadelerde gözden kaçabilir, bayt karşılaştırmasında kaçamaz.
    init?(_ metin: String) {
        let baytlar = Array(metin.utf8)
        guard (1...32).contains(baytlar.count),
              let ilk = baytlar.first, ilk.kucukHarf || ilk == UInt8(ascii: "_"),
              baytlar.allSatisfy({ $0.kucukHarf || $0.rakam || "_.-".utf8.contains($0) })
        else { return nil }
        self.metin = metin
    }
}

/// Tailnet'teki cihazın tam DNS adı (`ornek-mac.tail1234.ts.net`).
struct AnaMakineAdi: Equatable, Sendable {
    let metin: String

    /// En az iki parça ister: tek sözcük, kullanıcının ssh ayarındaki bir takma ada ya da
    /// yerel ağdaki başka bir makineye çözülebilir.
    init?(_ metin: String) {
        let parcalar = metin.utf8.split(separator: UInt8(ascii: "."), omittingEmptySubsequences: false)
        guard metin.utf8.count <= 253, parcalar.count >= 2, parcalar.allSatisfy(Self.parcaGecerli) else { return nil }
        self.metin = metin
    }

    private static func parcaGecerli(_ parca: Substring.UTF8View) -> Bool {
        let tire = UInt8(ascii: "-")
        return (1...63).contains(parca.count) && parca.first != tire && parca.last != tire
            && parca.allSatisfy { $0.kucukHarf || $0.rakam || $0 == tire }
    }
}

extension UInt8 {
    var kucukHarf: Bool { (UInt8(ascii: "a")...UInt8(ascii: "z")).contains(self) }
    var buyukHarf: Bool { (UInt8(ascii: "A")...UInt8(ascii: "Z")).contains(self) }
    var rakam: Bool { (UInt8(ascii: "0")...UInt8(ascii: "9")).contains(self) }
}
