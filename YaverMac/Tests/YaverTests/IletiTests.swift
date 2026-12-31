import Foundation
import Testing
@testable import Yaver

struct GidenIletiTests {
    @Test(arguments: [
        (GidenIleti.erisim(acik: true), #"{"acik":true,"tip":"erisim"}"#),
        (.cihazlariIste, #"{"tip":"cihazlariIste"}"#),
        (.kurulumDenetle, #"{"tip":"kurulumDenetle"}"#),
        (.baglantilariKes(id: nil), #"{"tip":"baglantilariKes"}"#),
        (.baglantilariKes(id: "a/b\nc"), #"{"id":"a/b\nc","tip":"baglantilariKes"}"#),
    ])
    func tekSatirJSON(ileti: GidenIleti, beklenen: String) throws {
        #expect(String(decoding: try ileti.satir(), as: UTF8.self) == beklenen + "\n")
    }
}

struct GelenIletiTests {
    private func coz(_ metin: String) throws -> GelenIleti {
        try GelenIleti(satir: Data(metin.utf8))
    }

    @Test func durum() throws {
        #expect(
            try coz(#"{"tip":"durum","erisim":true,"adres":"https://ornek-mac.tail1234.ts.net:7443","bagliSayisi":2}"#)
                == .durum(ErisimDurumu(
                    erisim: true, adres: "https://ornek-mac.tail1234.ts.net:7443", bagliSayisi: 2)))
        #expect(
            try coz(#"{"tip":"durum","erisim":false,"serveOnayAdresi":"https://ornek.test/onay","yeniAlan":[1]}"#)
                == .durum(ErisimDurumu(serveOnayAdresi: "https://ornek.test/onay")))
    }

    /// `erisim` isteği, `erisimDurumu` gerçekte olanı söyler; eski servis ikincisini yollamaz.
    @Test(arguments: [
        (#""erisim":true"#, ErisimAsamasi.acik), (#""erisim":false"#, .kapali),
        (#""erisim":true,"erisimDurumu":"hazirlaniyor""#, .hazirlaniyor),
        (#""erisim":true,"erisimDurumu":"onayGerekli""#, .onayGerekli),
        (#""erisim":true,"erisimDurumu":"acik""#, .acik),
        (#""erisim":true,"erisimDurumu":"hata""#, .hata),
        (#""erisim":true,"erisimDurumu":"kapali""#, .kapali),
        (#""erisim":true,"erisimDurumu":"yarinki""#, .bilinmeyen),
        (#""erisim":true,"erisimDurumu":null"#, .acik),
    ])
    func erisimAsamasi(alanlar: String, beklenen: ErisimAsamasi) throws {
        guard case .durum(let durum) = try coz(#"{"tip":"durum",\#(alanlar)}"#) else {
            Issue.record("durum değil")
            return
        }
        #expect(durum.asama == beklenen)
    }

    @Test func bagliCihazlar() throws {
        #expect(
            try coz(#"""
                {"tip":"bagliCihazlar","cihazlar":[
                {"id":"a1","ad":"ornek-iphone","isletimSistemi":"iOS","baglantilar":[{"tur":"ekran","baslangic":"2027-01-05T10:00:00.25Z"}],"yeni":[1]},
                {"id":"b2","ad":"şükrünün-mac","isletimSistemi":"macOS","baglantilar":[]}]}
                """#)
                == .bagliCihazlar([
                    BagliCihaz(
                        id: "a1", ad: "ornek-iphone", tur: .iOS,
                        baglantilar: [.init(tur: "ekran", baslangic: Date(timeIntervalSince1970: 1_799_143_200))]),
                    BagliCihaz(id: "b2", ad: "şükrünün-mac", tur: .mac),
                ]))
    }

    /// Bağlı cihaz, bozuk bir alan yüzünden listeden düşmemeli; bağlantısı kesilemez olurdu.
    @Test func eksikAlanliBagliCihazListedeKalir() throws {
        #expect(
            try coz(#"{"tip":"bagliCihazlar","cihazlar":[{"id":"a1"},{"id":"b2","ad":"","isletimSistemi":5}]}"#)
                == .bagliCihazlar([BagliCihaz(id: "a1", ad: "Adsız cihaz"), BagliCihaz(id: "b2", ad: "Adsız cihaz")]))
    }

    /// Go, içi boş dilimi `[]` değil `null` yazar.
    @Test(arguments: ["null", "[]"])
    func bosListe(deger: String) throws {
        #expect(try coz(#"{"tip":"cihazlar","cihazlar":\#(deger)}"#) == .cihazlar([]))
        #expect(try coz(#"{"tip":"bagliCihazlar","cihazlar":\#(deger)}"#) == .bagliCihazlar([]))
        #expect(try coz(#"{"tip":"kurulum","maddeler":\#(deger)}"#) == .kurulum([]))
    }

    @Test(arguments: [
        "2027-01-05T10:00:00Z", "2027-01-05T13:00:00+03:00", "2027-01-05T13:00:00.123456789+03:00",
    ])
    func tarih(metin: String) { #expect(GelenIleti.tarih(metin) == Date(timeIntervalSince1970: 1_799_143_200)) }

    @Test func digerIletiler() throws {
        #expect(try coz(#"{"tip":"hata","mesaj":"olmadı"}"#) == .hata(mesaj: "olmadı"))
        #expect(try coz(#"{"tip":"yarinki","x":1}"#) == .bilinmeyen(tip: "yarinki"))
    }

    @Test(arguments: ["", "{", "[]", "null", #"{"erisim":true}"#, #"{"tip":5}"#, #"{"tip":"durum"}"#, "panic: x",
        #"{"tip":"bagliCihazlar","cihazlar":[{"ad":"kimliksiz"}]}"#,
    ])
    func bozukSatirHataFirlatir(satir: String) {
        #expect(throws: (any Error).self) { try coz(satir) }
    }
}
