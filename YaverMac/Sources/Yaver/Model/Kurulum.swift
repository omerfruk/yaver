import Foundation

/// Kurulum denetiminin bir satırı. Metinleri servis yazar; başlık duruma göre değiştiği için
/// satır yalnızca `id` ile tanınır.
struct KurulumMaddesi: Decodable, Equatable, Identifiable, Sendable {
    enum Durum: String, CaseIterable, Sendable {
        case tamam
        case eksik
        /// Eksik ama Yaver onsuz da çalışır.
        case istegeBagli
        case bilinmiyor
    }

    let id: String
    let baslik: String
    let durum: Durum
    let aciklama: String
    let eylem: KurulumEylemi?
    let zorunlu: Bool

    init(
        id: String, baslik: String, durum: Durum, aciklama: String = "", eylem: KurulumEylemi? = nil, zorunlu: Bool = false
    ) {
        self.id = id
        self.baslik = baslik
        self.durum = durum
        self.aciklama = aciklama
        self.eylem = eylem
        self.zorunlu = zorunlu
    }

    private enum Anahtar: String, CodingKey { case id, baslik, durum, aciklama, eylem, zorunlu }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        id = try kap.decode(String.self, forKey: .id)
        baslik = try kap.decode(String.self, forKey: .baslik)
        let durum = (try? kap.decode(String.self, forKey: .durum)).flatMap(Durum.init) ?? .bilinmiyor
        self.durum = durum
        aciklama = (try? kap.decodeIfPresent(String.self, forKey: .aciklama)) ?? ""
        eylem = (try? kap.decodeIfPresent(HamEylem.self, forKey: .eylem))
            .flatMap { KurulumEylemi(tur: $0.tur, baslik: $0.baslik, adres: $0.adres) }
        // Bilinmeyen madde isteğe bağlı sayılsaydı eksik bir kurulum bitmiş görünebilirdi.
        zorunlu = (try? kap.decodeIfPresent(Bool.self, forKey: .zorunlu)) ?? (durum != .istegeBagli)
    }

    private struct HamEylem: Decodable {
        let tur: String
        let baslik: String
        let adres: String?
    }
}

/// Eksiği gidermeye götüren düğme. Yalnızca uygulamanın tanıdığı işler ve izinli adresler için
/// kurulabilir; öbürlerinin düğmesi hiç görünmez.
struct KurulumEylemi: Equatable, Sendable {
    enum Tur: Equatable, Sendable {
        case adres(URL)
        case tailscaleAc
    }

    /// Sistem Ayarları'nın kendisi; istenen sayfa açılamazsa buraya düşülür.
    static let sistemAyarlari = URL(string: "x-apple.systempreferences:")!

    let baslik: String
    let tur: Tur

    init?(tur: String, baslik: String, adres: String? = nil) {
        guard !baslik.isEmpty else { return nil }
        self.baslik = baslik
        switch tur {
        case "adres":
            guard let adres = adres.flatMap(Self.dogrula) else { return nil }
            self.tur = .adres(adres)
        case "tailscale-ac":
            self.tur = .tailscaleAc
        default:
            return nil
        }
    }

    /// Başka şemalar dosya açabilir ya da yabancı bir uygulamayı çalıştırabilir.
    static func dogrula(_ metin: String) -> URL? {
        guard let parcalar = URLComponents(string: metin, encodingInvalidCharacters: false) else { return nil }
        switch parcalar.scheme?.lowercased() {
        case "https":
            guard parcalar.host?.isEmpty == false, parcalar.user == nil, parcalar.password == nil else { return nil }
        case sistemAyarlari.scheme:
            break
        default:
            return nil
        }
        return parcalar.url
    }
}

extension [KurulumMaddesi] {
    /// Zorunlu maddesi olmayan liste henüz denetlenmemiş demektir.
    var hazir: Bool {
        let zorunlular = filter(\.zorunlu)
        return !zorunlular.isEmpty && zorunlular.allSatisfy { $0.durum == .tamam }
    }
}

/// Karşılama penceresindeki listenin durumu. Son liste, yenisi gelene dek yerinde kalır.
struct KurulumDenetimi: Equatable, Sendable {
    /// Denetim en çok 1 saniye sürer; gerisi servisin ilk açılışına kalan paydır.
    static let sabir: TimeInterval = 10

    /// Liste hiç gelmediyse `nil`.
    private(set) var maddeler: [KurulumMaddesi]?
    private(set) var hata: String?
    private(set) var yanitsiz = false
    /// Son yanıttan sonraki ilk isteğin anı. Hazır olmayan servise sorulamayan da sayılır;
    /// hiç açılmayan servisi beklemek sonsuza dek sürmesin.
    private var beklemeBasi: Date?
    private var istekAni: Date?

    /// - Returns: İstek yollanmalı mı. Takılan servise üst üste sorulmaz.
    mutating func iste(servisHazir: Bool, simdi: Date) -> Bool {
        let basi = beklemeBasi ?? simdi
        beklemeBasi = basi
        yanitsiz = abs(simdi.timeIntervalSince(basi)) >= Self.sabir
        guard servisHazir else { return false }
        if let istekAni, abs(simdi.timeIntervalSince(istekAni)) < Self.sabir { return false }
        istekAni = simdi
        return true
    }

    mutating func geldi(_ yeni: [KurulumMaddesi]) {
        istekAni = nil
        // Boş liste denetim değildir; beklemek sürer.
        guard !yeni.isEmpty else { return }
        maddeler = yeni
        hata = nil
        yanitsiz = false
        beklemeBasi = nil
    }

    mutating func hataGeldi(_ mesaj: String) {
        hata = mesaj
        yanitsiz = false
        istekAni = nil
        beklemeBasi = nil
    }

    /// Eksikler Mac'e aittir, servise değil; liste yerinde kalır.
    mutating func servisKapandi() {
        istekAni = nil
    }

    /// Pencere kapandı: yeniden açılınca bekleme baştan sayılır.
    mutating func birak() {
        hata = nil
        yanitsiz = false
        istekAni = nil
        beklemeBasi = nil
    }
}

/// Karşılama penceresinde listenin yerinde ne durduğu.
enum KurulumBolumu: Equatable {
    case yukleniyor
    case liste([KurulumMaddesi])
    case hata(HataMetni, yenidenDenenir: Bool)
}
