import Foundation

/// Uzaktan erişimin gerçekte nerede olduğu. Kullanıcının isteği (anahtarın konumu) ayrıdır.
enum ErisimAsamasi: String, Sendable {
    case kapali, hazirlaniyor, acik, onayGerekli, hata
    /// Tanınmayan bir durum "açık" gibi gösterilmesin diye ayrı tutulur.
    case bilinmeyen
}

/// Servisin `durum` iletisi: uzaktan erişimin o anki hâli.
struct ErisimDurumu: Decodable, Equatable, Sendable {
    /// Kullanıcının isteği.
    var erisim = false
    /// `erisimDurumu` alanı; eski servis yollamaz.
    var bildirilenAsama: ErisimAsamasi?
    var adres = ""
    /// Tailscale HTTPS için kullanıcı onayı istediğinde dolu gelir.
    var serveOnayAdresi: String?
    var bagliSayisi = 0
    /// Servisin sürümü.
    var surum: String?

    var asama: ErisimAsamasi { bildirilenAsama ?? (erisim ? .acik : .kapali) }

    init(
        erisim: Bool = false, asama: ErisimAsamasi? = nil, adres: String = "", serveOnayAdresi: String? = nil,
        bagliSayisi: Int = 0, surum: String? = nil
    ) {
        self.erisim = erisim
        bildirilenAsama = asama
        self.adres = adres
        self.serveOnayAdresi = serveOnayAdresi
        self.bagliSayisi = bagliSayisi
        self.surum = surum
    }

    private enum Anahtar: String, CodingKey {
        case erisim, erisimDurumu, adres, serveOnayAdresi, bagliSayisi, surum
    }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        // Yalnızca `erisim` zorunlu: servis boş alanı hiç yazmayabilir.
        erisim = try kap.decode(Bool.self, forKey: .erisim)
        bildirilenAsama = try kap.decodeIfPresent(String.self, forKey: .erisimDurumu)
            .map { ErisimAsamasi(rawValue: $0) ?? .bilinmeyen }
        adres = try kap.decodeIfPresent(String.self, forKey: .adres) ?? ""
        serveOnayAdresi = try kap.decodeIfPresent(String.self, forKey: .serveOnayAdresi)
        bagliSayisi = try kap.decodeIfPresent(Int.self, forKey: .bagliSayisi) ?? 0
        surum = try? kap.decodeIfPresent(String.self, forKey: .surum)
    }
}

/// Servisten uygulamaya gelen iletiler.
enum GelenIleti: Decodable, Equatable, Sendable {
    case durum(ErisimDurumu)
    case cihazlar([TailnetCihazi])
    /// O an bağlı olanların tamamı.
    case bagliCihazlar([BagliCihaz])
    case kurulum([KurulumMaddesi])
    case oturumlar(OturumlarIletisi)
    /// `oturumAc` isteğinin yanıtı; oturum hazırdır, terminalde açılabilir.
    case oturumAcildi(ad: String)
    /// Bu Mac'in ve yanıt veren öbür Mac'lerin ajanları.
    case ajanlar([MacAjanlari])
    /// `ajanGoster` isteğinin yanıtı: Orca ajana geçti. `burada` doğruysa bu Mac'in Orca'sıdır, ajan
    /// öbür Mac'te çalışsa bile. `cihaz` ajanın Mac'idir, bu Mac'te boştur.
    case ajanGosterildi(cihaz: String, id: String, burada: Bool = false)
    /// Servis, bir telefon uzak ekrana bağlanırken Anahtar Zinciri'ndeki giriş bilgisini ister.
    /// Yanıt aynı `istek` ile gider.
    case ekranGirisiIste(istek: String)
    /// Mac'in kabul ettiği giriş bilgisi; Anahtar Zinciri'ne yazılır.
    case ekranGirisiSakla(EkranGirisi)
    /// Kayıt silinir: parola artık geçmiyor ya da kullanıcı telefondan unutturdu.
    case ekranGirisiSil(GirisSilmeNedeni)
    /// `istek`, hatanın yanıtladığı iletinin `tip`'idir. Kendiliğinden doğan hatada yoktur; o zaman
    /// kime ait olduğunu `UygulamaDurumu` tahmin eder.
    case hata(mesaj: String, istek: String? = nil)
    /// Servis uygulamadan yeni olabilir; tanınmayan ileti hata değildir.
    case bilinmeyen(tip: String)

    private enum Anahtar: String, CodingKey {
        case tip, cihazlar, neden, maddeler, mesaj, istek, ad, kullanici, parola, macler, cihaz, id, burada
    }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        let tip = try kap.decode(String.self, forKey: .tip)
        switch tip {
        case "durum":
            self = .durum(try ErisimDurumu(from: decoder))
        // Go boş dilimi `null` yazar; boş liste sayılır.
        case "cihazlar":
            // Kimliği okunamayan tek cihaz yüzünden bütün liste düşmesin.
            let ogeler = try kap.decodeIfPresent([Gevsek<TailnetCihazi>].self, forKey: .cihazlar) ?? []
            self = .cihazlar(ogeler.compactMap(\.deger))
        case "bagliCihazlar":
            self = .bagliCihazlar(try kap.decodeIfPresent([BagliCihaz].self, forKey: .cihazlar) ?? [])
        case "kurulum":
            // Okunamayan madde atlanmaz: zorunlu bir eksik düşerse kurulum bitmiş görünürdü.
            self = .kurulum(try kap.decodeIfPresent([KurulumMaddesi].self, forKey: .maddeler) ?? [])
        case "oturumlar":
            self = .oturumlar(try OturumlarIletisi(from: decoder))
        case "oturumAcildi":
            self = .oturumAcildi(ad: try kap.decode(String.self, forKey: .ad))
        case "ajanlar":
            self = .ajanlar(try kap.decodeIfPresent([MacAjanlari].self, forKey: .macler) ?? [])
        case "ajanGosterildi":
            self = .ajanGosterildi(
                cihaz: (try? kap.decodeIfPresent(String.self, forKey: .cihaz)) ?? "", id: try kap.decode(String.self, forKey: .id),
                burada: (try? kap.decodeIfPresent(Bool.self, forKey: .burada)) ?? false)
        case "ekranGirisiIste":
            self = .ekranGirisiIste(istek: try kap.decode(String.self, forKey: .istek))
        case "ekranGirisiSakla":
            // Parola base64'tür; `Data` onu kendiliğinden çözer.
            self = .ekranGirisiSakla(EkranGirisi(
                kullanici: try kap.decode(String.self, forKey: .kullanici), parola: try kap.decode(Data.self, forKey: .parola)))
        case "ekranGirisiSil":
            // Neden okunamasa da kayıt silinmeli; yoksa geçmeyen parola yerinde kalır.
            self = .ekranGirisiSil(GirisSilmeNedeni(try? kap.decodeIfPresent(String.self, forKey: .neden)))
        case "hata":
            self = .hata(
                mesaj: try kap.decode(String.self, forKey: .mesaj),
                istek: try? kap.decodeIfPresent(String.self, forKey: .istek))
        default:
            self = .bilinmeyen(tip: tip)
        }
    }

    init(satir: Data) throws {
        self = try JSONDecoder().decode(GelenIleti.self, from: satir)
    }

    /// Go tarihi 9 haneye kadar saniye kesriyle yazar; eski macOS sürümlerindeki
    /// çözücüler kesirli biçimi ayrı seçenek ister. Saniye duyarlığı yettiği için kesir atılır.
    static func tarih(_ metin: String) -> Date? {
        try? Date.ISO8601FormatStyle().parse(metin.replacing(/\.\d+/, with: ""))
    }
}

/// Servisin kayıtlı giriş bilgisini neden sildirdiği.
enum GirisSilmeNedeni: String, Sendable {
    /// Mac kayıtlı parolayı kabul etmedi.
    case gecersiz
    /// Kullanıcı telefondan "Parolayı Unut" dedi.
    case unutuldu
    case bilinmeyen

    init(_ ham: String?) { self = ham.flatMap(GirisSilmeNedeni.init(rawValue:)) ?? .bilinmeyen }
}

/// Okunamayan öğeyi hata saymaz, boş bırakır.
struct Gevsek<Deger: Decodable>: Decodable {
    let deger: Deger?

    init(from decoder: any Decoder) throws { deger = try? Deger(from: decoder) }
}
