import Foundation

/// GitHub'daki bir yayın.
struct Yayin: Equatable, Sendable {
    let surum: Surum
    let adres: SurumAdresi
    /// Yayında bu Mac'e kurulabilecek paket yoksa `nil`; o zaman yalnızca sayfası açılır.
    var paket: SurumPaketi?
}

/// Yayının DMG'si. Adres ağdan gelir; bu projenin kendi yayınından başka bir yeri gösteremez.
struct SurumPaketi: Equatable, Sendable {
    /// Bugünkü paket 10 MB; bundan büyüğü bir yanlışlıktır.
    static let enCokBayt = 200 << 20

    let adres: URL
    let boy: Int
    /// GitHub'ın yüklenen dosyadan kendi hesapladığı SHA-256, onaltılık.
    let ozet: String

    init?(adres: String, boy: Int, ozet: String, etiketAdi: String, surum: Surum) {
        guard adres == "https://github.com/omerfruk/yaver/releases/download/\(etiketAdi)/Yaver-\(surum.metin).dmg",
              let url = URL(string: adres), (1...Self.enCokBayt).contains(boy),
              let es = ozet.wholeMatch(of: /sha256:([0-9a-f]{64})/)
        else { return nil }
        self.adres = url
        self.boy = boy
        self.ozet = String(es.1)
    }
}

enum SurumYaniti: Equatable, Sendable {
    /// `etiket` sunucunun verdiği `ETag`'dir; bir sonraki soruda geri yollanır.
    case yayin(Yayin, etiket: String?)
    case degismedi
    /// Hiç yayın yok ya da son yayın geri çekilmiş.
    case yayinYok
    case basarisiz(neden: String)
}

/// Son yayını okuyan taraf. Testler ağa çıkmasın diye protokolün arkasındadır.
protocol SurumKaynagi: Sendable {
    /// `hemen`: başında bekleyen biri var; ağ yoksa bağlanması beklenmez.
    func sor(surum: Surum, etiket: String?, hemen: Bool) async -> SurumYaniti
}

/// Yaver'in kendiliğinden dışarıya yaptığı tek istek. Çerez, kimlik ve sorgu parametresi taşımaz; GitHub'ın
/// gördüğü yalnızca IP adresi ve Yaver'in sürümüdür.
struct GitHubSurumleri: SurumKaynagi {
    static let adres = URL(string: "https://api.github.com/repos/omerfruk/yaver/releases/latest")!
    /// Olağan yanıt birkaç KB'tır; en uzun sürüm notu da buna sığar.
    static let enCokBayt = 1 << 20
    /// Bundan uzun `ETag` saklanmaz: ayar dosyası sunucunun yolladığıyla şişmesin.
    static let enUzunEtiket = 256

    var adres = Self.adres
    /// Testlerin ağın yerine koyduğu protokol sınıfları.
    var protokoller: [AnyClass]?

    static func istek(_ adres: URL, surum: Surum, etiket: String?) -> URLRequest {
        var istek = URLRequest(url: adres)
        istek.setValue("Yaver/\(surum.metin)", forHTTPHeaderField: "User-Agent")
        istek.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        // Boş bırakılsaydı sistem kullanıcının dil listesini eklerdi.
        istek.setValue("en", forHTTPHeaderField: "Accept-Language")
        if let etiket { istek.setValue(etiket, forHTTPHeaderField: "If-None-Match") }
        return istek
    }

    static func ayar(hemen: Bool = false) -> URLSessionConfiguration {
        let ayar = URLSessionConfiguration.ephemeral
        ayar.httpCookieStorage = nil
        ayar.httpShouldSetCookies = false
        ayar.urlCredentialStorage = nil
        // Önbellek 304'ü kendisi karşılar, bize eski yanıtı 200 gibi verirdi.
        ayar.urlCache = nil
        ayar.requestCachePolicy = .reloadIgnoringLocalCacheData
        // Günün tek denemesi, uykudan yeni uyanmış Mac'in ağa bağlanmasını bekleyebilsin. Bu ayar
        // açıkken `timeoutIntervalForRequest` işlemez; işin tamamını aşağıdaki süre sınırlar.
        ayar.waitsForConnectivity = !hemen
        ayar.timeoutIntervalForRequest = 15
        ayar.timeoutIntervalForResource = 30
        return ayar
    }

    func sor(surum: Surum, etiket: String?, hemen: Bool = false) async -> SurumYaniti {
        let ayar = Self.ayar(hemen: hemen)
        if let protokoller { ayar.protocolClasses = protokoller }
        let oturum = URLSession(configuration: ayar)
        // Yarıda bırakılan yanıtın gerisi indirilmesin.
        defer { oturum.invalidateAndCancel() }
        do {
            let (baytlar, yanit) = try await oturum.bytes(
                for: Self.istek(adres, surum: surum, etiket: etiket), delegate: YonlendirmeSuzgeci())
            guard let yanit = yanit as? HTTPURLResponse else { return .basarisiz(neden: "HTTP yanıtı değil") }
            switch yanit.statusCode {
            case 200: break
            case 304: return .degismedi
            case 404: return .yayinYok
            default: return .basarisiz(neden: "HTTP \(yanit.statusCode)")
            }
            let cokBuyuk = SurumYaniti.basarisiz(neden: "yanıt çok büyük")
            guard yanit.expectedContentLength <= Self.enCokBayt else { return cokBuyuk }
            var veri = Data()
            for try await bayt in baytlar {
                guard veri.count < Self.enCokBayt else { return cokBuyuk }
                veri.append(bayt)
            }
            return Self.coz(veri, etiket: yanit.value(forHTTPHeaderField: "ETag"))
        } catch {
            return .basarisiz(neden: error.localizedDescription)
        }
    }

    static func coz(_ veri: Data, etiket: String?) -> SurumYaniti {
        guard let gelen = try? JSONDecoder().decode(GelenYayin.self, from: veri) else {
            return .basarisiz(neden: "yanıt çözülemedi")
        }
        guard let surum = Surum(gelen.etiketAdi), let adres = SurumAdresi(gelen.sayfa) else {
            return .basarisiz(neden: "sürüm ya da adres beklenen biçimde değil")
        }
        guard surum.kararli, gelen.taslak != true, gelen.onSurum != true else {
            return .basarisiz(neden: "yayın kararlı değil")
        }
        let paket = gelen.dosyalar?.lazy.compactMap(\.deger).compactMap {
            SurumPaketi(adres: $0.adres, boy: $0.boy, ozet: $0.ozet, etiketAdi: gelen.etiketAdi, surum: surum)
        }.first
        return .yayin(
            Yayin(surum: surum, adres: adres, paket: paket), etiket: etiket.flatMap { $0.utf8.count <= enUzunEtiket ? $0 : nil })
    }

    /// Depo taşınırsa API kendi içinde yönlendirir; istek GitHub'ın dışına çıkmaz.
    static func izlenir(_ adres: URL?) -> Bool {
        adres?.scheme == "https" && ["api.github.com", "github.com"].contains(adres?.host()) && adres?.port == nil
    }

    private struct GelenYayin: Decodable {
        let etiketAdi: String
        let sayfa: String
        let taslak: Bool?
        let onSurum: Bool?
        /// Biri okunamazsa öbürleri ve yayının kendisi yine de okunur.
        let dosyalar: [Gevsek<Dosya>]?

        struct Dosya: Decodable {
            let adres: String
            let boy: Int
            let ozet: String

            enum CodingKeys: String, CodingKey { case adres = "browser_download_url", boy = "size", ozet = "digest" }
        }

        enum CodingKeys: String, CodingKey {
            case etiketAdi = "tag_name", sayfa = "html_url", taslak = "draft", onSurum = "prerelease", dosyalar = "assets"
        }
    }
}

private final class YonlendirmeSuzgeci: NSObject, URLSessionTaskDelegate {
    func urlSession(
        _ oturum: URLSession, task: URLSessionTask, willPerformHTTPRedirection yanit: HTTPURLResponse,
        newRequest istek: URLRequest
    ) async -> URLRequest? {
        GitHubSurumleri.izlenir(istek.url) ? istek : nil
    }
}
