import Testing
@testable import Yaver

struct SurumTests {
    @Test(arguments: [
        ("0.2.0", "0.10.0"), ("0.9.9", "1.0.0"), ("1.2.3", "1.2.4"), ("1.9.0", "1.10.0"), ("v0.2.0", "0.3.0"), ("0.2.0", "v0.3.0"),
        ("0.3.0-beta.1", "0.3.0"), ("0.2.9", "0.3.0-beta.1"), ("0.3.0-beta.2", "0.3.0-beta.10"), ("0.3.0-alpha", "0.3.0-beta"),
        ("0.3.0-beta", "0.3.0-beta.1"), ("0.3.0-1", "0.3.0-beta"), ("0.0.0-g1a2b3c4", "0.1.0"),
    ])
    func kucuktur(kucuk: String, buyuk: String) throws {
        let kucuk = try #require(Surum(kucuk)), buyuk = try #require(Surum(buyuk))
        #expect(kucuk < buyuk)
        #expect(!(buyuk < kucuk))
        #expect(kucuk != buyuk)
    }

    /// Etiketten sonraki derleme, etiketin kendisinden yeni ya da eski sayılmaz.
    @Test(arguments: [("v0.3.0", "0.3.0"), ("0.3.0+5.g1a2b3c4.dirty", "0.3.0"), ("0.3.0-beta.1+dirty", "0.3.0-beta.1")])
    func esittir(biri: String, oburu: String) {
        #expect(Surum(biri) == Surum(oburu))
        #expect(Surum(biri)?.metin == oburu)
    }

    @Test(arguments: [
        "", "v", "gelistirme", "1", "0.3", "0.3.0.1", "V0.3.0", "vv0.3.0", " 0.3.0", "0.3.0 ", "0.3.0\n", "01.2.3", "0.03.0", "-1.0.0",
        "+1.0.0", "0.3.x", "0.3.0-", "0.3.0-beta..1", "0.3.0-beta 1", "0.3.0+", "٠.٣.٠", "0.3.0-ş", "99999999999999999999.0.0",
        "0.3.0/../..", "1e3.0.0",
    ])
    func bozukBicimReddedilir(metin: String) {
        #expect(Surum(metin) == nil)
    }

    @Test func turleri() throws {
        #expect(try #require(Surum("0.3.0")).kararli)
        #expect(try !#require(Surum("0.3.0-beta.1")).kararli)
        #expect(try #require(Surum("0.0.0-g1a2b3c4.dirty")).gelistirme)
        #expect(try !#require(Surum("0.0.1")).gelistirme)
        #expect(try !#require(Surum("0.3.0+5.g1a2b3c4")).gelistirme)
    }
}

struct SurumAdresiTests {
    @Test(arguments: [
        "https://github.com/omerfruk/yaver/releases/tag/v0.3.0", "https://github.com/omerfruk/yaver/releases/tag/0.10.0-beta.1",
    ])
    func surumSayfasiGecer(adres: String) {
        #expect(SurumAdresi(adres)?.url.absoluteString == adres)
    }

    @Test(arguments: [
        "", "v0.3.0", "http://github.com/omerfruk/yaver/releases/tag/v0.3.0", "//github.com/omerfruk/yaver/releases/tag/v0.3.0",
        "https://ornek.test/omerfruk/yaver/releases/tag/v0.3.0", "https://github.com.ornek.test/omerfruk/yaver/releases/tag/v0.3.0",
        "https://gist.github.com/omerfruk/yaver/releases/tag/v0.3.0", "https://github.com@ornek.test/omerfruk/yaver/releases/tag/v0.3.0",
        "https://biri:parola@github.com/omerfruk/yaver/releases/tag/v0.3.0", "https://github.com:8443/omerfruk/yaver/releases/tag/v0.3.0",
        "https://ornek.test\\@github.com/omerfruk/yaver/releases/tag/v0.3.0",
        "https://github.com/baskasi/yaver/releases/tag/v0.3.0", "https://github.com/omerfruk/baska/releases/tag/v0.3.0",
        "https://github.com/omerfruk/yaver", "https://github.com/omerfruk/yaver/releases/", "https://github.com/omerfruk/yaver/releases/tag/",
        "https://github.com/omerfruk/yaver/releases/tag/..", "https://github.com/omerfruk/yaver/releases/tag/../../../../baskasi/x",
        "https://github.com/omerfruk/yaver/releases/tag/v1/../../../../../baskasi", "https://github.com/omerfruk/yaver/releases/tag/%2e%2e",
        "https://github.com/omerfruk/yaver/releases/tag/v1%2f..%2f..", "https://github.com/x/../omerfruk/yaver/releases/tag/v0.3.0",
        "https://github.com//omerfruk/yaver/releases/tag/v0.3.0", "https://github.com/omerfruk/yaver/releases/tag/v0.3.0?git=ornek.test",
        "https://github.com/omerfruk/yaver/releases/tag/v0.3.0#x", "https://github.com/omerfruk/yaver/releases/tag/v0.3.0\n",
        " https://github.com/omerfruk/yaver/releases/tag/v0.3.0", "javascript:alert(1)", "file:///omerfruk/yaver/releases/tag/v0.3.0",
    ])
    func digerleriReddedilir(adres: String) {
        #expect(SurumAdresi(adres) == nil)
    }
}
