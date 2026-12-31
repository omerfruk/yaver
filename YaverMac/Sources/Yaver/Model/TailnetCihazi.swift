import Foundation

/// Tailscale ağındaki bir cihaz.
struct TailnetCihazi: Decodable, Equatable, Identifiable, Sendable {
    var id: String
    var ad: String
    var dnsAdi = ""
    var tur = CihazTuru.bilinmeyen
    /// Bildirilmezse açık sayılmaz; açık görünen kapalı cihazın düğmesi boşa bekletir.
    var acik = false
    var sonGorulme: Date?
    var buCihaz = false

    init(
        id: String, ad: String, dnsAdi: String = "", tur: CihazTuru = .bilinmeyen, acik: Bool = false,
        sonGorulme: Date? = nil, buCihaz: Bool = false
    ) {
        self.id = id
        self.ad = ad
        self.dnsAdi = dnsAdi
        self.tur = tur
        self.acik = acik
        self.sonGorulme = sonGorulme
        self.buCihaz = buCihaz
    }

    private enum Anahtar: String, CodingKey {
        case id, ad, dnsAdi, isletimSistemi, acik, sonGorulme, buCihaz
    }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        func metin(_ anahtar: Anahtar) -> String? { try? kap.decodeIfPresent(String.self, forKey: anahtar) }
        func mantiksal(_ anahtar: Anahtar) -> Bool { (try? kap.decodeIfPresent(Bool.self, forKey: anahtar)) ?? false }
        id = try kap.decode(String.self, forKey: .id)
        dnsAdi = metin(.dnsAdi) ?? ""
        let dnsIlkParca = String(dnsAdi.prefix { $0 != "." })
        ad = [metin(.ad) ?? "", dnsIlkParca].first { !$0.isEmpty } ?? "Adsız cihaz"
        tur = CihazTuru(isletimSistemi: metin(.isletimSistemi) ?? "")
        acik = mantiksal(.acik)
        sonGorulme = metin(.sonGorulme).flatMap { GelenIleti.tarih($0) }
        buCihaz = mantiksal(.buCihaz)
    }

    /// Bu Mac panelin üstünde zaten durur. Açıklar üstte, sonra ada göre; eşit adlar
    /// yenilemeler arasında yer değiştirmesin diye kimliğe bakılır.
    static func sirala(_ cihazlar: [TailnetCihazi]) -> [TailnetCihazi] {
        cihazlar.filter { !$0.buCihaz }.sorted { a, b in
            if a.acik != b.acik { return a.acik }
            let sira = a.ad.compare(
                b.ad, options: [.caseInsensitive, .numeric], range: nil, locale: Locale(identifier: "tr_TR"))
            return sira == .orderedSame ? a.id < b.id : sira == .orderedAscending
        }
    }

    func durumMetni(simdi: Date, zaman: ZamanMetni = ZamanMetni()) -> String {
        if acik { return "Açık" }
        return sonGorulme.map { zaman.goruldu($0, simdi: simdi) } ?? "Kapalı"
    }

    var gorsel: CihazGorseli { tur.gorsel(ad: ad, dnsAdi: dnsAdi) }

    /// Karttaki ve satırdaki düğmeler, soldan sağa. Bu Mac'te gerçekten sunulanları
    /// `CihazAcici.eylemler` verir.
    var eylemler: [CihazEylemi] {
        // Yansıtma iPad'i göstermez.
        tur == .iOS && !CihazTuru.ipadMi(ad) ? [.yansitma] : tur.eylemler
    }
}

enum CihazTuru: Equatable, Sendable, CaseIterable {
    case mac, linux, windows, android
    /// Tailscale iPad'i de böyle bildirir.
    case iOS
    case bilinmeyen

    /// Tailscale'in `OS` değeri.
    init(isletimSistemi: String) {
        switch isletimSistemi.lowercased() {
        case "macos": self = .mac
        case "linux": self = .linux
        case "windows": self = .windows
        case "ios": self = .iOS
        case "android": self = .android
        default: self = .bilinmeyen
        }
    }

    static func ipadMi(_ ad: String) -> Bool { ad.range(of: "ipad", options: .caseInsensitive) != nil }

    func gorsel(ad: String, dnsAdi: String = "") -> CihazGorseli {
        switch self {
        case .mac: .mac(ad: ad, dnsAdi: dnsAdi)
        case .linux: CihazGorseli(cizim: .sunucu)
        case .windows: CihazGorseli(cizim: .kasa)
        // Adı söylemese de iOS cihazı ya iPhone'dur ya iPad.
        case .iOS: .telefon(adi: Self.ipadMi(ad) ? ad : "iPhone")
        case .android: CihazGorseli(cizim: .telefon)
        case .bilinmeyen: CihazGorseli(cizim: .masaustu)
        }
    }

    /// Yalnızca türden belli olan eylemler. Türü bilinmeyen cihaza boşa çıkacak düğme konmaz.
    var eylemler: [CihazEylemi] {
        switch self {
        case .mac: [.ekran, .terminal]
        case .linux: [.terminal]
        case .windows: [.uzakMasaustu]
        case .iOS, .android, .bilinmeyen: []
        }
    }
}

/// Başka bir cihaza bağlanma yolu.
enum CihazEylemi: Equatable, Sendable {
    case ekran, terminal, uzakMasaustu
    /// macOS'un iPhone Yansıtma uygulaması. Tailscale'den geçmez, yakındaki iPhone'a bağlanır.
    case yansitma

    var simge: Simge {
        switch self {
        case .ekran, .uzakMasaustu: .ekran
        case .terminal: .terminal
        case .yansitma: .telefon
        }
    }

    /// Karttaki düğmenin yazısı; hangi cihaz olduğu kartta zaten yazar.
    var kisaBaslik: String {
        switch self {
        case .ekran, .yansitma: "Ekran"
        case .terminal: "Terminal"
        case .uzakMasaustu: "Uzak Masaüstü"
        }
    }

    /// Menü komutu.
    var baslik: String {
        switch self {
        case .ekran: "Ekranı Aç"
        case .terminal: "Terminali Aç"
        case .uzakMasaustu: "Uzak Masaüstünü Aç"
        case .yansitma: "iPhone Yansıtma’yı Aç"
        }
    }

    /// Düğmenin ipucu ve sesli adı.
    var ipucu: String {
        switch self {
        case .ekran: "Ekranı aç"
        case .terminal: "Terminali aç"
        case .uzakMasaustu: "Uzak masaüstünü aç"
        case .yansitma: "iPhone Yansıtma’yı aç"
        }
    }
}
