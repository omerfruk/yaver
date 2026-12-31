/// tmux oturumunun adı. Var olan her değer denetimden geçmiştir; ham metin kabuk dosyasına
/// ulaşamaz.
struct OturumAdi: Hashable, Sendable {
    let metin: String

    /// `^[A-Za-z0-9_][A-Za-z0-9_-]{0,31}$`; servisteki kuralla aynıdır.
    init?(_ metin: String) {
        guard Self.kusur(metin) == nil else { return nil }
        self.metin = metin
    }

    /// Ad neden kullanılamıyor; kullanılabiliyorsa `nil`.
    static func kusur(_ metin: String) -> String? {
        // Baytlara bakılır; nedeni `KullaniciAdi`ndadır.
        let baytlar = Array(metin.utf8)
        guard let ilk = baytlar.first else { return "Bir ad yaz." }
        guard baytlar.allSatisfy({ $0.kucukHarf || $0.buyukHarf || $0.rakam || "_-".utf8.contains($0) }) else {
            return metin.contains(where: \.isWhitespace)
                ? "Boşluk kullanılamaz. Yerine tire yaz."
                : "Yalnızca a–z, A–Z, rakam, tire ve alt çizgi kullanılabilir."
        }
        // tmux, tireyle başlayan adı seçenek sanır.
        if ilk == UInt8(ascii: "-") { return "Ad tireyle başlayamaz." }
        return baytlar.count > 32 ? "Ad en çok 32 karakter olabilir." : nil
    }
}

/// Başka bir uygulamadaki (iTerm, Orca) terminalin kimliği. Öbür Mac'ten gelir ve kabuk dosyasına
/// yazılır; kural servistekiyle aynıdır.
struct PencereKimligi: Hashable, Sendable {
    let metin: String

    init?(_ metin: String) {
        let onEk = "pencere-", baytlar = metin.utf8
        guard metin.hasPrefix(onEk), baytlar.count > onEk.utf8.count, baytlar.count <= 200,
              baytlar.allSatisfy({ $0.kucukHarf || $0.buyukHarf || $0.rakam || "._:-".utf8.contains($0) })
        else { return nil }
        self.metin = metin
    }
}

/// tmux ikilisinin tam yolu. Servisten gelir, ama kabuk dosyasına yazılacağı için ona da
/// güvenilmez.
struct TmuxYolu: Equatable, Sendable {
    let metin: String

    /// - Parameter calistirilabilir: Yolda çalıştırılabilir bir dosya var mı.
    init?(_ metin: String, calistirilabilir: (String) -> Bool) {
        guard metin.utf8.first == UInt8(ascii: "/"), metin.utf8.count <= 1024,
              metin.utf8.allSatisfy({ $0.kucukHarf || $0.buyukHarf || $0.rakam || "._/-".utf8.contains($0) }),
              !metin.contains(".."), calistirilabilir(metin)
        else { return nil }
        self.metin = metin
    }
}
