import Foundation
import Testing
@testable import Yaver

/// `URLSession`'ın önüne geçer; hiçbir istek ağa çıkmaz.
final class SahteAg: URLProtocol {
    struct Yanit {
        var kod = 200
        var basliklar: [String: String] = [:]
        var govde = Data()
        /// Gövdenin art arda kaç kez yollanacağı.
        var yineleme = 1
        var hata: URLError?
        var yonlendirme: URL?
    }

    private static let kilit = NSLock()
    nonisolated(unsafe) private static var yanitlar: [Yanit] = []
    nonisolated(unsafe) private static var gelenler: [URLRequest] = []

    static func kur(_ yanitlar: [Yanit]) {
        kilit.withLock {
            Self.yanitlar = yanitlar
            gelenler = []
        }
    }

    static var istekler: [URLRequest] { kilit.withLock { gelenler } }

    override class func canInit(with istek: URLRequest) -> Bool { true }
    override class func canonicalRequest(for istek: URLRequest) -> URLRequest { istek }
    override func stopLoading() {}

    override func startLoading() {
        let yanit = Self.kilit.withLock {
            Self.gelenler.append(request)
            return Self.yanitlar.isEmpty ? Yanit(hata: URLError(.resourceUnavailable)) : Self.yanitlar.removeFirst()
        }
        if let hata = yanit.hata {
            client?.urlProtocol(self, didFailWithError: hata)
            return
        }
        let http = HTTPURLResponse(url: request.url!, statusCode: yanit.kod, httpVersion: "HTTP/1.1", headerFields: yanit.basliklar)!
        if let adres = yanit.yonlendirme {
            var yeni = request
            yeni.url = adres
            client?.urlProtocol(self, wasRedirectedTo: yeni, redirectResponse: http)
            // Yönlendirme izlenirse bu yükleme iptal edilir; izlenmezse yanıtın kendisi sonuçtur.
        }
        client?.urlProtocol(self, didReceive: http, cacheStoragePolicy: .notAllowed)
        for _ in 0..<yanit.yineleme { client?.urlProtocol(self, didLoad: yanit.govde) }
        client?.urlProtocolDidFinishLoading(self)
    }
}

/// Sahte ağın yanıtları ortaktır, testler bu yüzden sırayla koşar.
@Suite(.serialized)
struct GitHubSurumleriTests {
    private let surum = Surum("0.2.0")!
    private let kaynak = GitHubSurumleri(protokoller: [SahteAg.self])

    static func govde(
        _ etiket: String = "v0.3.0", adres: String = "https://github.com/omerfruk/yaver/releases/tag/v0.3.0", ek: String = ""
    ) -> Data {
        Data(#"{"tag_name": "\#(etiket)", "html_url": "\#(adres)", "body": "Notlar", "assets": []\#(ek)}"#.utf8)
    }

    private func sor(_ yanitlar: SahteAg.Yanit..., etiket: String? = nil) async -> SurumYaniti {
        SahteAg.kur(yanitlar)
        return await kaynak.sor(surum: surum, etiket: etiket)
    }

    private func basarisiz(_ yanit: SurumYaniti) -> Bool {
        if case .basarisiz = yanit { true } else { false }
    }

    @Test func sonYayinOkunur() async throws {
        let yanit = await sor(.init(basliklar: ["ETag": "W/\"abc\""], govde: Self.govde(ek: #", "draft": false, "prerelease": false"#)))
        let yayin = Yayin(
            surum: try #require(Surum("0.3.0")), adres: try #require(SurumAdresi("https://github.com/omerfruk/yaver/releases/tag/v0.3.0")))
        #expect(yanit == .yayin(yayin, etiket: "W/\"abc\""))
    }

    /// Kurulacak dosyanın adresi, adı ve özeti beklenen biçimde değilse yayın yine bildirilir, paketi yok sayılır.
    @Test func paketYalnizcaBuYayininDMGsidir() async throws {
        let ozet = "sha256:" + String(repeating: "0f", count: 32), kok = "https://github.com/omerfruk/yaver/releases/download"
        func paket(_ dosyalar: String) async -> SurumPaketi? {
            let govde = Data(#"{"tag_name": "v0.3.0", "html_url": "https://github.com/omerfruk/yaver/releases/tag/v0.3.0", "assets": [\#(dosyalar)]}"#.utf8)
            guard case .yayin(let yayin, _) = await sor(.init(govde: govde)) else {
                Issue.record("yayın okunamadı: \(dosyalar)")
                return nil
            }
            return yayin.paket
        }
        func dosya(_ adres: String, boy: Int = 9_600_000, ozet: String) -> String {
            #"{"browser_download_url": "\#(adres)", "size": \#(boy), "digest": "\#(ozet)"}"#
        }
        let dogru = dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg", ozet: ozet)
        let gelen = try #require(await paket(#"{"name": "özetsiz"}, \#(dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg.sha256", boy: 80, ozet: ozet)), \#(dogru)"#))
        #expect(gelen.adres.absoluteString == "\(kok)/v0.3.0/Yaver-0.3.0.dmg")
        #expect(gelen.boy == 9_600_000 && gelen.ozet == String(repeating: "0f", count: 32))
        for bozuk in [
            dosya("https://ornek.test/v0.3.0/Yaver-0.3.0.dmg", ozet: ozet), dosya("\(kok)/v0.2.0/Yaver-0.3.0.dmg", ozet: ozet),
            dosya("\(kok)/v0.3.0/Yaver-0.2.0.dmg", ozet: ozet), dosya("https://github.com/baska/yaver/releases/download/v0.3.0/Yaver-0.3.0.dmg", ozet: ozet),
            dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg", ozet: "md5:00"), dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg", ozet: ""),
            dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg", boy: 0, ozet: ozet), dosya("\(kok)/v0.3.0/Yaver-0.3.0.dmg", boy: SurumPaketi.enCokBayt + 1, ozet: ozet), "",
        ] { #expect(await paket(bozuk) == nil, "\(bozuk)") }
    }

    /// İstek, Yaver'in sürümünden başka hiçbir şey söylemez.
    @Test func istekYalnizcaSurumuSoyler() async throws {
        _ = await sor(.init(kod: 404))
        #expect(SahteAg.istekler.count == 1)
        let istek = try #require(SahteAg.istekler.first)
        #expect(istek.url?.absoluteString == "https://api.github.com/repos/omerfruk/yaver/releases/latest")
        #expect(istek.httpMethod == "GET")
        #expect(istek.httpBody == nil && istek.httpBodyStream == nil)
        #expect(istek.allHTTPHeaderFields == [
            "User-Agent": "Yaver/0.2.0", "Accept": "application/vnd.github+json", "Accept-Language": "en",
        ])
        // Yerel derlemenin commit'i de yazılmaz.
        let ekli = GitHubSurumleri.istek(GitHubSurumleri.adres, surum: try #require(Surum("0.3.0-beta.1+5.g1a2b3c4")), etiket: nil)
        #expect(ekli.value(forHTTPHeaderField: "User-Agent") == "Yaver/0.3.0-beta.1")
    }

    @Test func oturumIzBirakmaz() {
        let ayar = GitHubSurumleri.ayar()
        #expect(ayar.httpCookieStorage == nil && !ayar.httpShouldSetCookies)
        #expect(ayar.urlCredentialStorage == nil)
        #expect(ayar.urlCache == nil)
        #expect(ayar.timeoutIntervalForResource <= 30)
        #expect(ayar.waitsForConnectivity && !GitHubSurumleri.ayar(hemen: true).waitsForConnectivity, "elle denetim ağı beklemez")
    }

    @Test func etiketGeriYollanirVeDegismediOkunur() async {
        let yanit = await sor(.init(kod: 304), etiket: "W/\"abc\"")
        #expect(yanit == .degismedi)
        #expect(SahteAg.istekler.first?.value(forHTTPHeaderField: "If-None-Match") == "W/\"abc\"")
    }

    @Test func asiriUzunEtiketSaklanmaz() async {
        for (uzunluk, saklanir) in [(256, true), (257, false)] {
            let etiket = String(repeating: "a", count: uzunluk)
            guard case .yayin(_, let gelen) = await sor(.init(basliklar: ["ETag": etiket], govde: Self.govde())) else {
                Issue.record("yayın okunamadı")
                continue
            }
            #expect(gelen == (saklanir ? etiket : nil))
        }
    }

    @Test func yayinYoksaHataSayilmaz() async {
        #expect(await sor(.init(kod: 404, govde: Data(#"{"message": "Not Found"}"#.utf8))) == .yayinYok)
    }

    @Test(arguments: [401, 403, 429, 500, 502, 503, 204])
    func oburKodlarBasarisizdir(kod: Int) async {
        // Gövdesi geçerli olsa da okunmaz.
        #expect(basarisiz(await sor(.init(kod: kod, govde: Self.govde()))))
    }

    @Test(arguments: [URLError.Code.timedOut, .notConnectedToInternet, .cannotFindHost, .secureConnectionFailed])
    func agHatasiBasarisizdir(kod: URLError.Code) async {
        #expect(basarisiz(await sor(.init(hata: URLError(kod)))))
    }

    @Test(arguments: [
        "", "{", "[]", "null", "{}", #"{"tag_name": "v0.3.0"}"#, #"{"tag_name": 3, "html_url": "x"}"#, "<html></html>",
    ])
    func bozukYanitBasarisizdir(metin: String) async {
        #expect(basarisiz(await sor(.init(govde: Data(metin.utf8)))))
    }

    @Test func kabulEdilmeyenYayinlar() async {
        #expect(basarisiz(await sor(.init(govde: Self.govde("son-surum")))))
        #expect(basarisiz(await sor(.init(govde: Self.govde("v0.3.0-beta.1")))))
        #expect(basarisiz(await sor(.init(govde: Self.govde(ek: #", "prerelease": true"#)))))
        #expect(basarisiz(await sor(.init(govde: Self.govde(ek: #", "draft": true"#)))))
        #expect(basarisiz(await sor(.init(govde: Self.govde(adres: "https://ornek.test/omerfruk/yaver/releases/tag/v0.3.0")))))
    }

    /// Boyunu söyleyen de söylemeden akıtan da sınırda kesilir; sınırın altındaki okunur.
    @Test func asiriBuyukYanitOkunmaz() async {
        let bosluk = Data(repeating: 0x20, count: 1 << 16)
        #expect(await sor(.init(govde: bosluk, yineleme: 17)) == .basarisiz(neden: "yanıt çok büyük"))
        let boy = String(GitHubSurumleri.enCokBayt + 1)
        #expect(await sor(.init(basliklar: ["Content-Length": boy], govde: Self.govde())) == .basarisiz(neden: "yanıt çok büyük"))
        guard case .yayin = await sor(.init(govde: Self.govde(ek: ", \"x\": \"" + String(repeating: "a", count: 1 << 19) + "\""))) else {
            Issue.record("sınırın altındaki yanıt okunmadı")
            return
        }
    }

    @Test func yonlendirmeYalnizcaGitHubIcindeIzlenir() async throws {
        let icerde = try #require(URL(string: "https://api.github.com/repositories/1/releases/latest"))
        guard case .yayin = await sor(.init(kod: 301, yonlendirme: icerde), .init(govde: Self.govde())) else {
            Issue.record("GitHub içindeki yönlendirme izlenmedi")
            return
        }
        #expect(SahteAg.istekler.map(\.url) == [GitHubSurumleri.adres, icerde])

        for adres in ["https://ornek.test/x", "http://api.github.com/x", "https://api.github.com.ornek.test/x", "https://api.github.com:8443/x"] {
            let yanit = await sor(.init(kod: 302, yonlendirme: URL(string: adres)), .init(govde: Self.govde()))
            #expect(basarisiz(yanit), "\(adres): \(yanit)")
            #expect(SahteAg.istekler.count == 1, "\(adres)")
        }
    }
}
