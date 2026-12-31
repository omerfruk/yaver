import Foundation

/// O an bu Mac'e bağlı olan bir cihaz: telefon, tablet ya da başka bir Mac.
struct BagliCihaz: Decodable, Equatable, Identifiable, Sendable {
    /// Bağlantı var ama kime ait olduğunu servis daha söylemedi. Kimliği gerçek kimliklerle
    /// karışmaz: servis boş kimlik yollamaz.
    static let bilinmeyen = BagliCihaz(id: "", ad: "Bir cihaz bağlı")

    /// Cihaz listesindeki kimlikle aynıdır.
    var id: String
    var ad: String
    var tur = CihazTuru.bilinmeyen
    /// Açık bağlantıların türü ve başlangıcı.
    var baglantilar: [Baglanti] = []

    struct Baglanti: Decodable, Equatable, Sendable {
        /// Servisteki bağlantı türü: `ekran`, `terminal`.
        var tur: String
        var baslangic: Date?

        init(tur: String, baslangic: Date? = nil) {
            self.tur = tur
            self.baslangic = baslangic
        }

        private enum Anahtar: String, CodingKey { case tur, baslangic }

        init(from decoder: any Decoder) throws {
            let kap = try decoder.container(keyedBy: Anahtar.self)
            tur = try kap.decode(String.self, forKey: .tur)
            baslangic = (try? kap.decodeIfPresent(String.self, forKey: .baslangic)).flatMap { GelenIleti.tarih($0) }
        }
    }

    init(id: String, ad: String, tur: CihazTuru = .bilinmeyen, baglantilar: [Baglanti] = []) {
        self.id = id
        self.ad = ad
        self.tur = tur
        self.baglantilar = baglantilar
    }

    private enum Anahtar: String, CodingKey { case id, ad, isletimSistemi, baglantilar }

    /// Yalnızca `id` zorunlu: bağlı bir cihaz, adı ya da tarihi okunamadı diye listeden düşerse
    /// kullanıcı bağlantısını kesemez.
    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        id = try kap.decode(String.self, forKey: .id)
        let hamAd = (try? kap.decodeIfPresent(String.self, forKey: .ad)) ?? ""
        ad = hamAd.isEmpty ? "Adsız cihaz" : hamAd
        tur = CihazTuru(isletimSistemi: (try? kap.decodeIfPresent(String.self, forKey: .isletimSistemi)) ?? "")
        baglantilar = (try? kap.decodeIfPresent([Baglanti].self, forKey: .baglantilar)) ?? []
    }

    var bilinen: Bool { id != Self.bilinmeyen.id }
    var gorsel: CihazGorseli { tur.gorsel(ad: ad) }

    /// Ne kullandığı: "Ekran, Terminal · 12 dk". Tür bilinmiyorsa yalnızca bağlı olduğu.
    func baglantiMetni(simdi: Date, zaman: ZamanMetni = ZamanMetni()) -> String {
        let turler = [("ekran", "Ekran"), ("terminal", "Terminal")]
            .filter { tur in baglantilar.contains { $0.tur == tur.0 } }
            .map(\.1).joined(separator: ", ")
        let sure = baglantilar.compactMap(\.baslangic).min().flatMap { zaman.sure($0, simdi: simdi) }
        return [turler.isEmpty ? "Şimdi bağlı" : turler, sure].compactMap { $0 }.joined(separator: " · ")
    }
}
