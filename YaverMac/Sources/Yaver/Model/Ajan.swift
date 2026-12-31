import Foundation

/// Bir Mac'te çalışan kod ajanı. Yaver onu yönetmez: ne yaptığını gösterir, açık olduğu yere götürür.
struct Ajan: Decodable, Equatable, Identifiable, Sendable {
    /// Sıra listedeki sıradır: önce kullanıcıyı bekleyenler.
    enum Durum: String, CaseIterable, Sendable {
        case bekliyor, calisiyor
        /// tmux'taki ajan ne yaptığını bildirmez; yalnızca açık olduğu bilinir.
        case acik
        case bitti

        var metin: String {
            switch self {
            case .bekliyor: "Seni bekliyor"
            case .calisiyor: "Çalışıyor"
            case .acik: "Terminalde açık"
            case .bitti: "Bitti"
            }
        }
    }

    enum Yer: Equatable, Sendable {
        case orca
        case terminal(OturumAdi)
        /// tmux dışındaki bir terminal sekmesi (iTerm…).
        case pencere
    }

    let id: String
    /// Programın komut adı: "claude", "codex". Bilinmiyorsa boştur.
    var program = ""
    var yer = Yer.orca
    var durum = Durum.calisiyor
    var baslik: String
    var proje = ""
    var mesaj = ""
    /// Son hareket.
    var zaman: Date?
    /// Doluysa terminali başka bir Mac'te de açılır.
    var pencere: PencereKimligi?

    init(
        id: String, program: String = "", yer: Yer = .orca, durum: Durum = .calisiyor, baslik: String, proje: String = "", mesaj: String = "", zaman: Date? = nil,
        pencere: PencereKimligi? = nil
    ) {
        self.pencere = pencere
        self.id = id
        self.program = program
        self.yer = yer
        self.durum = durum
        self.baslik = baslik
        self.proje = proje
        self.mesaj = mesaj
        self.zaman = zaman
    }

    private enum Anahtar: String, CodingKey { case id, kaynak, ajan, durum, baslik, proje, mesaj, zaman, oturum, pencere }

    /// Durumu ya da yeri tanınmayan ajan listeye girmez: basınca nereye gidileceği bilinmezdi.
    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        func gecersiz(_ anahtar: Anahtar) -> DecodingError {
            .dataCorruptedError(forKey: anahtar, in: kap, debugDescription: "Tanınmayan değer")
        }
        func yazi(_ anahtar: Anahtar) -> String { (try? kap.decodeIfPresent(String.self, forKey: anahtar)) ?? "" }
        id = try kap.decode(String.self, forKey: .id)
        guard let durum = Durum(rawValue: try kap.decode(String.self, forKey: .durum)) else { throw gecersiz(.durum) }
        self.durum = durum
        switch try kap.decode(String.self, forKey: .kaynak) {
        case "orca": yer = .orca
        case "pencere": yer = .pencere
        case "terminal":
            guard let oturum = OturumAdi(yazi(.oturum)) else { throw gecersiz(.oturum) }
            yer = .terminal(oturum)
        default: throw gecersiz(.kaynak)
        }
        program = yazi(.ajan)
        let ad = yazi(.baslik)
        baslik = ad.isEmpty ? "Ajan" : ad
        proje = yazi(.proje)
        mesaj = yazi(.mesaj)
        zaman = GelenIleti.tarih(yazi(.zaman))
        pencere = PencereKimligi(yazi(.pencere))
    }

    /// Programın okunan adı; telefondakiyle aynıdır (cekirdek/ajanlar.js).
    var programAdi: String {
        if program == "opencode" { return "OpenCode" }
        return program.split(separator: "-").map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined(separator: " ")
    }

    /// Logosu olmayan programın karosunda duran iki harf.
    var programHarfi: String {
        switch program {
        // İlk iki harf yetmez: Codex, Copilot'la karışır; Antigravity'nin komutu "agy"dir.
        case "codex": "Cx"
        case "antigravity": "Ag"
        default: String((programAdi.isEmpty ? "Ajan" : programAdi).prefix(2))
        }
    }

    /// Satırın sonundaki kısa süre. Çalışan ajan zaten hareketlidir, ona "şimdi" yazılmaz.
    func sure(simdi: Date) -> String? {
        guard let zaman else { return nil }
        let dakika = Int(max(0, simdi.timeIntervalSince(zaman)) / 60)
        if dakika < 1 { return durum == .bekliyor || durum == .bitti ? "şimdi" : nil }
        if dakika < 60 { return "\(dakika) dk" }
        return dakika < 24 * 60 ? "\(dakika / 60) sa" : "\(dakika / (24 * 60)) gün"
    }
}

/// Bir Mac'in ajanları; `ajanlar` iletisinin bir öğesi.
struct MacAjanlari: Decodable, Equatable, Sendable {
    /// Tailnet cihazının kimliği; Tailscale kapalıyken bu Mac'te boştur.
    var cihaz = ""
    var buMac = false
    var ajanlar: [Ajan] = []
    /// Yalnızca öbür Mac'lerde; bu Mac'inkiler `oturumlar` iletisiyle gelir.
    var oturumlar: [Oturum] = []
    var pencereler: [Pencere] = []

    init(cihaz: String = "", buMac: Bool = false, ajanlar: [Ajan] = [], oturumlar: [Oturum] = [], pencereler: [Pencere] = []) {
        self.cihaz = cihaz
        self.buMac = buMac
        self.ajanlar = ajanlar
        self.oturumlar = oturumlar
        self.pencereler = pencereler
    }

    private enum Anahtar: String, CodingKey { case cihaz, buMac, ajanlar, oturumlar, pencereler }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        cihaz = (try? kap.decodeIfPresent(String.self, forKey: .cihaz)) ?? ""
        buMac = (try? kap.decodeIfPresent(Bool.self, forKey: .buMac)) ?? false
        ajanlar = (try kap.decodeIfPresent([Gevsek<Ajan>].self, forKey: .ajanlar) ?? []).compactMap(\.deger)
        oturumlar = ((try? kap.decodeIfPresent([Gevsek<Oturum>].self, forKey: .oturumlar)) ?? []).compactMap(\.deger)
        pencereler = ((try? kap.decodeIfPresent([Gevsek<Pencere>].self, forKey: .pencereler)) ?? []).compactMap(\.deger)
    }
}

/// Listedeki bir ajan ve bulunduğu Mac.
struct AjanSatiri: Equatable, Identifiable, Sendable {
    /// Bu Mac, cihaz listesinde olmasa da (Tailscale kapalı) kendi kartıyla eşleşsin.
    static let buMac = "bu-mac"

    let ajan: Ajan
    /// Bu Mac'te `buMac`, öbürlerinde tailnet cihazının kimliği.
    let cihazID: String
    let macAdi: String
    /// İkinci satırın bütünü; yoksa projeden ve Mac'in adından kurulur. Açık terminallerde vardır.
    var ayrinti: String?

    var id: String { "\(cihazID) \(ajan.id)" }
    var buradaMi: Bool { cihazID == Self.buMac }

    /// Bekleyenlerde ve bitenlerde en yeni öndedir. Çalışanın ve terminaldekinin zamanı durmadan
    /// değişir: sıraları ona bağlı olsaydı satır tam tıklanırken yer değiştirirdi.
    static func sirala(_ satirlar: [AjanSatiri]) -> [AjanSatiri] {
        func sira(_ satir: AjanSatiri) -> Int { Ajan.Durum.allCases.firstIndex(of: satir.ajan.durum) ?? 0 }
        return satirlar.sorted { sol, sag in
            if sira(sol) != sira(sag) { return sira(sol) < sira(sag) }
            guard sol.ajan.durum == .bekliyor || sol.ajan.durum == .bitti else { return sol.id < sag.id }
            let (solAn, sagAn) = (sol.ajan.zaman ?? .distantPast, sag.ajan.zaman ?? .distantPast)
            return solAn == sagAn ? sol.id < sag.id : solAn > sagAn
        }
    }

    /// Öbür Mac'teki terminal ekran paylaşılmadan, bu Mac'in terminalinde açılabilir.
    var terminalde: PencereKimligi? { buradaMi ? nil : ajan.pencere }

    /// Satırın ne yapacağı; VoiceOver okur.
    var acma: String {
        switch ajan.yer {
        case .orca: "Orca’da açar"
        case .terminal: "Terminalde açar"
        case .pencere: terminalde == nil ? "Penceresini öne getirir" : "Terminalde açar"
        }
    }

    /// Satırın ipucu: adı satıra sığmayabilir; programın adı ve son sözü yalnızca burada yazar.
    var tamami: String {
        let hedef = switch ajan.yer {
        case .orca: buradaMi ? "Orca’da açmak için tıkla." : "Orca’da açmak için tıkla. Burada açılamazsa \(terminalde == nil ? "o Mac’in ekranı" : "terminalde") açılır."
        case .terminal: "Terminalde açmak için tıkla."
        case .pencere where terminalde != nil: "Terminalde açmak için tıkla."
        case .pencere: buradaMi ? "Penceresini öne getirmek için tıkla." : "O Mac’te öne getirip ekranını açmak için tıkla."
        }
        return [ajan.baslik, ajan.programAdi, ajan.mesaj, hedef].filter { !$0.isEmpty }.joined(separator: "\n")
    }
}

/// Servisten gösterilmesi istenen, yanıtı beklenen ajan.
struct GosterilenAjan: Equatable {
    /// Servis bu Mac'in Orca'sını en çok 5, öbür Mac'i 15 saniye bekler; ondan sonra yanıt gelmez.
    static let sabir: TimeInterval = 25

    let satirID: String
    let an: Date
}

/// Ajanı açamayınca satırının altında duran neden.
struct AjanUyarisi: Equatable {
    let satirID: String
    let uyari: CihazUyarisi
}
