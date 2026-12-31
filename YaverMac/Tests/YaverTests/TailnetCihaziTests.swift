import Foundation
import Testing
@testable import Yaver

struct TailnetCihaziTests {
    private func coz(_ ogeler: String) throws -> [TailnetCihazi] {
        guard case .cihazlar(let liste) = try GelenIleti(satir: Data(#"{"tip":"cihazlar","cihazlar":\#(ogeler)}"#.utf8))
        else { throw CocoaError(.coderInvalidValue) }
        return liste
    }

    /// Servisin yazdığı biçim, alan adları dahil.
    @Test func servisinListesiAyristirilir() throws {
        let liste = try coz(#"""
            [{"id":"nMac","ad":"ornek-mac","dnsAdi":"ornek-mac.tail1234.ts.net","isletimSistemi":"macOS","acik":true,"buCihaz":true},
            {"id":"nTel","ad":"ornek-telefon","dnsAdi":"","isletimSistemi":"iOS","acik":false,"sonGorulme":"2027-01-05T10:00:00Z","buCihaz":false,"yeni":{"a":[1]}}]
            """#)
        #expect(liste == [
            TailnetCihazi(
                id: "nMac", ad: "ornek-mac", dnsAdi: "ornek-mac.tail1234.ts.net", tur: .mac, acik: true, buCihaz: true),
            TailnetCihazi(id: "nTel", ad: "ornek-telefon", tur: .iOS, sonGorulme: Date(timeIntervalSince1970: 1_799_143_200)),
        ])
    }

    @Test func eksikVeBozukAlanListeyiDusurmez() throws {
        let liste = try coz(#"""
            [{"id":"1"},{"ad":"kimliksiz"},5,null,{"id":"2","ad":"","dnsAdi":"ev-mini.tail1234.ts.net"},
            {"id":"3","ad":7,"dnsAdi":null,"isletimSistemi":[],"acik":"evet","sonGorulme":"dün","buCihaz":null}]
            """#)
        #expect(liste == [
            TailnetCihazi(id: "1", ad: "Adsız cihaz"),
            TailnetCihazi(id: "2", ad: "ev-mini", dnsAdi: "ev-mini.tail1234.ts.net"),
            TailnetCihazi(id: "3", ad: "Adsız cihaz"),
        ])
    }

    @Test(arguments: [
        ("macOS", CihazTuru.mac), ("iOS", .iOS), ("linux", .linux), ("windows", .windows), ("android", .android),
        ("MACOS", .mac), ("Windows", .windows), ("LINUX", .linux), ("IOS", .iOS), ("tvOS", .bilinmeyen),
        ("freebsd", .bilinmeyen), ("", .bilinmeyen),
    ])
    func isletimSistemi(metin: String, tur: CihazTuru) {
        #expect(CihazTuru(isletimSistemi: metin) == tur)
    }

    @Test func dugmelerTureGoredir() {
        let tablo: [(CihazTuru, [CihazEylemi])] = [
            (.mac, [.ekran, .terminal]), (.linux, [.terminal]), (.windows, [.uzakMasaustu]), (.iOS, []),
            (.android, []), (.bilinmeyen, []),
        ]
        #expect(tablo.count == CihazTuru.allCases.count)
        for (tur, eylemler) in tablo { #expect(tur.eylemler == eylemler, "\(tur)") }
        // Yansıtma yalnızca iPhone içindir; iPad'i adı söyler.
        #expect(TailnetCihazi(id: "1", ad: "ornek", tur: .iOS).eylemler == [.yansitma])
        #expect(TailnetCihazi(id: "1", ad: "ORNEK-IPAD", tur: .iOS).eylemler.isEmpty)
        #expect(TailnetCihazi(id: "1", ad: "iphone-adli-pixel", tur: .android).eylemler.isEmpty)
    }

    @Test(arguments: [
        ("ornek-macbook-pro", CihazTuru.mac, CihazCizimi.dizustu), ("EV-MINI", .mac, .mini), ("mac-studio", .mac, .studyo),
        ("ofis", .mac, .masaustu), ("mini", .linux, .sunucu), ("ornek", .windows, .kasa), ("salon", .bilinmeyen, .masaustu),
        ("ORNEK-IPAD", .iOS, .tablet), ("ornek-iphone", .iOS, .telefon), ("pixel", .android, .telefon),
    ])
    func gorselTureVeAdaGoredir(ad: String, tur: CihazTuru, cizim: CihazCizimi) {
        #expect(TailnetCihazi(id: "1", ad: ad, tur: tur).gorsel.cizim == cizim)
    }

    /// Apple'ın resmi yalnızca Apple cihazında durur.
    @Test func sistemGorseliYalnizcaAppleCihazindadir() {
        for tur in CihazTuru.allCases {
            let gorsel = TailnetCihazi(id: "1", ad: "macbook iphone", tur: tur).gorsel
            #expect(gorsel.modeller.isEmpty == ![.mac, .iOS].contains(tur), "\(tur)")
            #expect(!gorsel.buMac)
        }
    }

    @Test func acikOlanlarUstteSonraAdaGore() {
        func cihaz(_ id: String, _ ad: String, acik: Bool, buCihaz: Bool = false) -> TailnetCihazi {
            TailnetCihazi(id: id, ad: ad, acik: acik, buCihaz: buCihaz)
        }
        let liste = [
            cihaz("9", "arsiv", acik: false), cihaz("0", "aaa", acik: true, buCihaz: true), cihaz("5", "zeytin", acik: true),
            cihaz("4", "sunucu-10", acik: true), cihaz("3", "sunucu-2", acik: true), cihaz("2", "ayni", acik: true),
            cihaz("1", "ayni", acik: true), cihaz("6", "Çalışma", acik: true), cihaz("7", "defne", acik: true),
        ]
        let beklenen = ["1", "2", "6", "7", "3", "4", "5", "9"]
        #expect(TailnetCihazi.sirala(liste).map(\.id) == beklenen)
        // Servisin sırası değişse de satırlar yerinde kalır.
        #expect(TailnetCihazi.sirala(liste.reversed()).map(\.id) == beklenen)
    }

    @Test func durumMetni() throws {
        var takvim = Calendar(identifier: .gregorian)
        takvim.timeZone = try #require(TimeZone(identifier: "Europe/Istanbul"))
        let simdi = Date(timeIntervalSince1970: 1_799_143_200)  // 5 Ocak 2027, 13.00
        func metin(_ acik: Bool, _ once: TimeInterval?) -> String {
            TailnetCihazi(id: "1", ad: "a", acik: acik, sonGorulme: once.map { simdi - $0 })
                .durumMetni(simdi: simdi, zaman: ZamanMetni(takvim: takvim))
        }
        #expect(metin(true, 7200) == "Açık")
        #expect(metin(false, 3 * 3600) == "3 saat önce görüldü")
        #expect(metin(false, 24 * 3600) == "Dün 13.00 görüldü")
        #expect(metin(false, 10 * 86400) == "Son görülme: 26 Aralık 2026")
        #expect(metin(false, nil) == "Kapalı")
    }

    @Test func adreslerDogruKurulur() throws {
        let makine = try #require(AnaMakineAdi("ornek-mac.tail1234.ts.net"))
        let ekran = CihazAcici.ekranAdresi(makine, kullanici: KullaniciAdi("ornek"))
        #expect(ekran?.absoluteString == "vnc://ornek@ornek-mac.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0")
        #expect(ekran?.host() == "ornek-mac.tail1234.ts.net")
        #expect(ekran?.user() == "ornek")
        #expect(CihazAcici.ekranAdresi(makine, kullanici: nil)?.absoluteString
            == "vnc://ornek-mac.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0")
        #expect(CihazAcici.uzakMasaustuAdresi(makine)?.absoluteString == "rdp://full%20address=s:ornek-mac.tail1234.ts.net")
    }
}
