import Foundation

/// Uygulamadan servise giden iletiler.
enum GidenIleti: Encodable, Equatable, Sendable {
    case erisim(acik: Bool)
    case cihazlariIste
    case kurulumDenetle
    /// `id` yoksa bütün bağlantılar kesilir. Uzaktan erişim açık kalır, cihaz yeniden bağlanabilir.
    case baglantilariKes(id: String?)
    case oturumlariIste
    /// Ad yoksa servis `oturum-1`, `oturum-2`… verir.
    case oturumAc(ad: OturumAdi?)
    /// Servis yalnızca Yaver'in açtığı oturumu bitirir.
    case oturumBitir(ad: OturumAdi)
    /// Bağlı telefonlar oturumda kalır.
    case oturumAdlandir(ad: OturumAdi, yeni: OturumAdi)
    case ajanlariIste
    /// Orca'yı ajana geçirir. `cihaz` yoksa ajan bu Mac'tedir.
    case ajanGoster(cihaz: String?, id: String)
    /// Anahtar Zinciri'nde uzak ekran giriş bilgisi var mı. Servis hazır olunca ve her değişimde gider.
    case ekranGirisi(kayitli: Bool)
    /// `ekranGirisiIste`'nin yanıtı. Kayıt yoksa ya da okunamadıysa `giris` boştur.
    case ekranGirisiYaniti(istek: String, giris: EkranGirisi?)
    /// Bu Mac'in telefondaki kartında duracak resim. Servis onu diske yazmaz.
    case cihazGorseli(png: Data)

    private enum Anahtar: String, CodingKey {
        case tip, acik, id, ad, yeni, cihaz, kayitli, istek, kullanici, parola, png
    }

    func encode(to encoder: any Encoder) throws {
        var kap = encoder.container(keyedBy: Anahtar.self)
        switch self {
        case .erisim(let acik):
            try kap.encode("erisim", forKey: .tip)
            try kap.encode(acik, forKey: .acik)
        case .cihazlariIste:
            try kap.encode("cihazlariIste", forKey: .tip)
        case .kurulumDenetle:
            try kap.encode("kurulumDenetle", forKey: .tip)
        case .baglantilariKes(let id):
            try kap.encode("baglantilariKes", forKey: .tip)
            try kap.encodeIfPresent(id, forKey: .id)
        case .oturumlariIste:
            try kap.encode("oturumlariIste", forKey: .tip)
        case .oturumAc(let ad):
            try kap.encode("oturumAc", forKey: .tip)
            try kap.encodeIfPresent(ad?.metin, forKey: .ad)
        case .oturumBitir(let ad):
            try kap.encode("oturumBitir", forKey: .tip)
            try kap.encode(ad.metin, forKey: .ad)
        case .oturumAdlandir(let ad, let yeni):
            try kap.encode("oturumAdlandir", forKey: .tip)
            try kap.encode(ad.metin, forKey: .ad)
            try kap.encode(yeni.metin, forKey: .yeni)
        case .ajanlariIste:
            try kap.encode("ajanlariIste", forKey: .tip)
        case .ajanGoster(let cihaz, let id):
            try kap.encode("ajanGoster", forKey: .tip)
            try kap.encodeIfPresent(cihaz, forKey: .cihaz)
            try kap.encode(id, forKey: .id)
        case .ekranGirisi(let kayitli):
            try kap.encode("ekranGirisi", forKey: .tip)
            try kap.encode(kayitli, forKey: .kayitli)
        case .ekranGirisiYaniti(let istek, let giris):
            try kap.encode("ekranGirisiYaniti", forKey: .tip)
            try kap.encode(istek, forKey: .istek)
            try kap.encodeIfPresent(giris?.kullanici, forKey: .kullanici)
            // `Data` base64 olarak yazılır; servis de öyle bekler.
            try kap.encodeIfPresent(giris?.parola, forKey: .parola)
        case .cihazGorseli(let png):
            try kap.encode("cihazGorseli", forKey: .tip)
            try kap.encode(png, forKey: .png)
        }
    }

    /// Satır sonu dahil, borunun beklediği biçim. Metinlerdeki satır sonlarını
    /// kodlayıcı kaçırdığı için ileti her zaman tek satırda kalır.
    func satir() throws -> Data {
        let kodlayici = JSONEncoder()
        kodlayici.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
        return try kodlayici.encode(self) + Data([0x0A])
    }
}
