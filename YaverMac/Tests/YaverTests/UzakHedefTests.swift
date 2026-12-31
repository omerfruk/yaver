import Testing
@testable import Yaver

/// Bu iki tür, kabuk dosyasına ve adrese giren her değişkenin tek kapısıdır.
struct UzakHedefTests {
    /// İki kalıbın da reddetmesi gerekenler.
    private static let kotuler = [
        "", " ", "-oProxyCommand=x", "-", "--", "a b", " a.b", "a.b ", "a;b.c", "a.b;id", "$(id)", "a.$(id)", "`id`.b",
        "a.b\n", "\na.b", "a.b\nid", "a.b\r", "a\t.b", "a.b\0", "a@b.c", "a'b.c", "a\"b.c", "a\\b.c", "a/b.c", "a:b.c",
        "a.b|c", "a.b&c", "a.b>c", "a.b*", "a.b?", "a.b{c}", "a.b!", "~a.b", "a.b#c", "a.b=c", "a.b%20", "ş.b", "şükrü",
        "a.bı", "İ.b", "A.b", "ａ.b", "a\u{0301}.b", "a.b\u{200B}", "а.b", "٣.b",
    ]

    @Test(arguments: kotuler + ["1a", ".a", "-a", "Ornek", "a,b", String(repeating: "a", count: 33)])
    func gecersizKullaniciAdi(ad: String) {
        #expect(KullaniciAdi(ad) == nil, "\(ad.debugDescription)")
    }

    @Test(arguments: ["a", "_", "ornek", "_www", "ornek.ad", "ornek-ad_2", "a-", String(repeating: "a", count: 32)])
    func gecerliKullaniciAdi(ad: String) {
        #expect(KullaniciAdi(ad)?.metin == ad)
    }

    @Test(arguments: kotuler + [
        "ornek", "localhost", ".a.b", "a.b.", "a..b", "-a.b", "a-.b", "a.-b", "a.b-", "a_b.c", "100.64.0.1:22", "[::1]",
        String(repeating: "a", count: 64) + ".b", String(repeating: "a.", count: 127) + "b",
    ])
    func gecersizAnaMakine(ad: String) {
        #expect(AnaMakineAdi(ad) == nil, "\(ad.debugDescription)")
    }

    @Test(arguments: [
        "a.b", "ornek-mac.tail1234.ts.net", "ornek-mac-2.tail1234.ts.net", "1a.b2", "x--y.b",
        String(repeating: "a", count: 63) + ".b", String(repeating: "a.", count: 126) + "b",
    ])
    func gecerliAnaMakine(ad: String) {
        #expect(AnaMakineAdi(ad)?.metin == ad)
    }
}
