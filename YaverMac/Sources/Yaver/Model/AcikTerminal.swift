import Foundation

/// tmux dışında, bir terminal uygulamasının (iTerm, Terminal…) sekmesinde açık duran terminal. Uygulama
/// içini veriyorsa öbür Mac'lerde terminalde açılır, vermiyorsa bulunduğu Mac'te öne getirilir.
struct Pencere: Decodable, Equatable, Sendable {
    let id: String
    /// Ön planda çalışan program; yalnızca kabuk açıksa kabuğun adı.
    var program = ""
    var kabuk = false
    /// Program bir kod ajanıysa Orca'nın ona verdiği ad.
    var ajan = ""
    var durum: Ajan.Durum?
    /// Ajanın konuşmaya verdiği ad.
    var baslik = ""
    /// Çalışma klasörünün adı; ev klasöründe "~".
    var klasor = ""
    var uygulama = ""
    var zaman: Date?
    var acilir = false

    init(
        id: String, program: String = "", kabuk: Bool = false, ajan: String = "", durum: Ajan.Durum? = nil, baslik: String = "",
        klasor: String = "", uygulama: String = "iTerm", zaman: Date? = nil, acilir: Bool = false
    ) {
        self.id = id
        self.program = program
        self.kabuk = kabuk
        self.ajan = ajan
        self.durum = durum
        self.baslik = baslik
        self.klasor = klasor
        self.uygulama = uygulama
        self.zaman = zaman
        self.acilir = acilir
    }

    private enum Anahtar: String, CodingKey { case id, program, kabuk, ajan, durum, baslik, klasor, uygulama, zaman, acilir }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        func yazi(_ anahtar: Anahtar) -> String { (try? kap.decodeIfPresent(String.self, forKey: anahtar)) ?? "" }
        id = try kap.decode(String.self, forKey: .id)
        program = yazi(.program)
        kabuk = (try? kap.decodeIfPresent(Bool.self, forKey: .kabuk)) ?? false
        ajan = yazi(.ajan)
        durum = Ajan.Durum(rawValue: yazi(.durum))
        baslik = yazi(.baslik)
        klasor = yazi(.klasor)
        uygulama = yazi(.uygulama)
        zaman = GelenIleti.tarih(yazi(.zaman))
        acilir = (try? kap.decodeIfPresent(Bool.self, forKey: .acilir)) ?? false
    }

    /// Satırın iki yazısı; telefondakiyle aynıdır (cekirdek/acik-terminaller.js).
    var yazilar: (ad: String, ayrinti: String) {
        let klasorAdi = klasor == "~" ? "Ev klasörü" : klasor
        let programAdi = ajan.isEmpty ? program : Ajan(id: "", program: ajan, baslik: "").programAdi
        let ad: String, parcalar: [String]
        if !baslik.isEmpty {
            (ad, parcalar) = (baslik, [programAdi, klasorAdi, uygulama])
        } else if kabuk {
            // Boş kabuğu öbüründen ayıran tek şey klasörüdür.
            (ad, parcalar) = (klasorAdi.isEmpty ? "Kabuk" : klasorAdi, ["Kabuk", uygulama])
        } else {
            (ad, parcalar) = ([programAdi, klasorAdi, uygulama].first { !$0.isEmpty } ?? "Terminal", [klasorAdi, uygulama])
        }
        return (ad, parcalar.filter { !$0.isEmpty && $0 != ad }.joined(separator: " · "))
    }
}

/// Bir Mac'te açık duran terminaller. Satırları ajanlarınki gibi açılır, bu yüzden aynı türdendir.
struct AcikTerminaller: Equatable, Identifiable {
    /// Bu Mac'te `AjanSatiri.buMac`.
    let id: String
    let macAdi: String
    let satirlar: [AjanSatiri]

    var buradaMi: Bool { id == AjanSatiri.buMac }

    init?(cihazID: String, macAdi: String, oturumlar: [Oturum] = [], pencereler: [Pencere]) {
        id = cihazID
        self.macAdi = macAdi
        func satir(_ ajan: Ajan, _ ayrinti: String) -> AjanSatiri { AjanSatiri(ajan: ajan, cihazID: cihazID, macAdi: macAdi, ayrinti: ayrinti) }
        satirlar = (oturumlar.map { oturum in
            satir(
                Ajan(id: "terminal-\(oturum.id)", yer: .terminal(oturum.ad), durum: .acik, baslik: oturum.id, zaman: oturum.hareket ?? oturum.olusturma),
                ["tmux", oturum.bagli > 0 ? "Şu an açık" : nil, oturum.pencere > 1 ? "\(oturum.pencere) pencere" : nil].compactMap { $0 }.joined(separator: " · "))
        } + pencereler.map { pencere in
            let yazilar = pencere.yazilar
            return satir(
                Ajan(id: pencere.id, program: pencere.ajan, yer: .pencere, durum: pencere.durum ?? .acik, baslik: yazilar.ad, zaman: pencere.zaman,
                    pencere: pencere.acilir ? PencereKimligi(pencere.id) : nil),
                yazilar.ayrinti)
        })
        .sorted { sol, sag in
            let (solAn, sagAn) = (Self.dilim(sol.ajan.zaman), Self.dilim(sag.ajan.zaman))
            return solAn == sagAn ? sol.id < sag.id : solAn > sagAn
        }
        if satirlar.isEmpty { return nil }
    }

    /// En son hareket eden başta. Çalışan terminalin zamanı durmadan değişir; sıra on dakikalık dilimlere
    /// göredir ki iki satır tam tıklanırken yer değiştirmesin.
    private static func dilim(_ an: Date?) -> Int { Int((an ?? .distantPast).timeIntervalSince1970 / 600) }
}
