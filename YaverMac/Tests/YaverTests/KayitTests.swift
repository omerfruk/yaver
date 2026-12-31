import Foundation
import Testing
@testable import Yaver

struct KayitTests {
    private static func klasor() -> URL {
        FileManager.default.temporaryDirectory.appending(path: "yaver kayıt \(UUID().uuidString)")
    }

    private func adlar(_ klasor: URL) throws -> [String] { try FileManager.default.contentsOfDirectory(atPath: klasor.path).sorted() }

    // MARK: Günlük dosyası

    /// Sistem günlüğü herkesçe okunabilir, değerler oraya örtülü gider; dosyada tamdır.
    @Test func ayrintiSistemGunluguneOrtuluGider() {
        let metin: KayitMetni = "İndirilemedi (\(3)): \("ofis-mac")"
        #expect(metin.tam == "İndirilemedi (3): ofis-mac")
        #expect(metin.acik == "İndirilemedi (<private>): <private>")
        #expect(("Kod \(1, privacy: .public)" as KayitMetni).acik == "Kod 1")
    }

    @Test func testlerKullanicininKayitlarinaYazmaz() { #expect(Kayit.dosya == nil) }

    @Test func satirServisinBicimindeVeYalnizKullaniciyaAcik() throws {
        let klasor = Self.klasor()
        defer { try? FileManager.default.removeItem(at: klasor) }
        let dosya = KayitDosyasi(klasor: klasor)
        dosya.yaz("kaynak=uygulama bir\niki")
        dosya.yaz("kaynak=servis üç")
        let yol = klasor.appending(path: try #require(adlar(klasor).first))
        let satirlar = try String(contentsOf: yol, encoding: .utf8).split(separator: "\n")
        #expect(satirlar.count == 2, "satır sonu yeni satır açmaz")
        #expect(satirlar.first?.wholeMatch(of: /zaman=\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d) kaynak=uygulama bir\\niki/) != nil, "\(satirlar)")
        func izin(_ yer: URL) throws -> Int? { try FileManager.default.attributesOfItem(atPath: yer.path)[.posixPermissions] as? Int }
        #expect(try izin(klasor) == 0o700 && izin(yol) == 0o600)
    }

    /// Servisin dosyalarını servis siler, kullanıcınınkilere kimse dokunmaz.
    @Test func yediGundenEskisiSilinir() throws {
        let klasor = Self.klasor()
        defer { try? FileManager.default.removeItem(at: klasor) }
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
        let simdi = try Date("2026-12-29T12:00:00Z", strategy: .iso8601)
        for ad in ["uygulama-2026-12-22.log", "uygulama-2026-12-22.1.log", "uygulama-2026-12-23.log", "yaver-2026-12-01.log", "not.txt"] {
            try Data().write(to: klasor.appending(path: ad))
        }
        KayitDosyasi(klasor: klasor).yaz("a", simdi: simdi)
        #expect(try adlar(klasor) == ["not.txt", "uygulama-2026-12-23.log", "uygulama-2026-12-29.log", "yaver-2026-12-01.log"])
    }

    @Test func dolanDosyaDondurulurSonSatirlarKalir() throws {
        let klasor = Self.klasor()
        defer { try? FileManager.default.removeItem(at: klasor) }
        let dosya = KayitDosyasi(klasor: klasor, enCok: 200)
        for i in 0..<50 { dosya.yaz("satır \(i)") }
        let icerikler = try adlar(klasor).map { try String(contentsOf: klasor.appending(path: $0), encoding: .utf8) }
        #expect(icerikler.count <= 2 && icerikler.allSatisfy { $0.utf8.count < 300 })
        #expect(icerikler.contains { $0.contains("satır 49\n") })
    }

    @Test func baglantiIzlenmez() throws {
        let klasor = Self.klasor()
        defer { try? FileManager.default.removeItem(at: klasor) }
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
        let kurban = klasor.appending(path: "kurban")
        try Data("dokunma".utf8).write(to: kurban)
        try FileManager.default.createSymbolicLink(at: klasor.appending(path: "uygulama-\(KayitDosyasi.gun(.now)).log"), withDestinationURL: kurban)
        KayitDosyasi(klasor: klasor).yaz("a")
        #expect(try String(contentsOf: kurban, encoding: .utf8) == "dokunma")
    }

    // MARK: Gizleme

    private let bilinen = KayitGizleyici.Bilinen(
        macAdi: "Örnek’in Mac’i", kullanici: "ornek", tamAd: "Örnek Kişi", cihazlar: [("ofis", "nOFIS11"), ("ofis-mac", "nMAC22")])

    @Test(arguments: [
        ("olay=baglanti-basladi cihaz=ofis-mac cihazId=nMAC22 tur=ekran", "olay=baglanti-basladi cihaz=cihaz-2 cihazId=cihaz-2 tur=ekran"),
        ("OFIS yanıt vermiyor, ofisler durur", "cihaz-1 yanıt vermiyor, ofisler durur"),
        ("Örnek’in Mac’i açıldı", "bu-mac açıldı"),
        ("dial tcp 100.64.0.1:5900, 127.0.0.1:7717", "dial tcp [ip]:5900, 127.0.0.1:7717"),
        ("[fd7a:115c:a1e0::1]:443 ve [::1]:80", "[[ip]]:443 ve [::1]:80"),
        ("zaman=2026-12-29T16:51:26+03:00 surum=0.1.0", "zaman=2026-12-29T16:51:26+03:00 surum=0.1.0"),
        ("https://ornek-mac.tail1234.ts.net:7443/", "https://[adres].ts.net:7443/"),
        ("https://login.tailscale.com/a/1a2b3c aç", "https://login.tailscale.com/[gizli] aç"),
        ("open /Users/ornek/Library/Logs: ornek@example.com", "open ~/Library/Logs: [e-posta]"),
        ("kullanıcı ornek (Örnek Kişi), ornekler", "kullanıcı [kullanıcı] ([kullanıcı]), ornekler"),
        ("olay=oturum-adlandirildi oturum=oturum-1 yeni=\"gizli iş\" cihaz=\"\"", "olay=oturum-adlandirildi oturum=oturum-1 yeni=[ad] cihaz=\"\""),
    ])
    func gizlenir(metin: String, beklenen: String) {
        #expect(KayitGizleyici(bilinen, kayitlar: []).gizle(metin) == beklenen)
    }

    /// Artık listede olmayan cihazın adı da kayıtlardan öğrenilir ve başka satırlarda da örtülür.
    @Test func eskiCihazKayitlardanBulunur() {
        let kayit = #"""
            zaman=x olay=a cihaz="Eski \"iPhone\"" cihazId=nESKI33 tur=ekran
            zaman=x olay=b cihaz=yeni-adi cihazId=nESKI33
            zaman=x olay=hata hata="nESKI33 ve yeni-adi yok"
            """#
        #expect(KayitGizleyici(bilinen, kayitlar: [kayit]).gizle(kayit) == """
            zaman=x olay=a cihaz="cihaz-3" cihazId=cihaz-3 tur=ekran
            zaman=x olay=b cihaz=cihaz-3 cihazId=cihaz-3
            zaman=x olay=hata hata="cihaz-3 ve cihaz-3 yok"
            """)
    }

    // MARK: Dışa aktarma

    @Test func yalnizKayitlarEskidenYeniyeGider() throws {
        let klasor = Self.klasor()
        defer { try? FileManager.default.removeItem(at: klasor) }
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
        for ad in ["yaver-2026-12-29.log", "yaver-2026-12-29.1.log", "yaver-2026-12-28.log", "uygulama-2026-12-29.log", "gizli.txt", "yaver-x.log"] {
            try Data("\(ad) ornek\n".utf8).write(to: klasor.appending(path: ad))
        }
        let metin = KayitAktarimi(klasor: klasor).metin(ozet: "özet ornek\n", gizlenecek: bilinen)
        let beklenen = ["yaver-2026-12-28.log", "uygulama-2026-12-29.log", "yaver-2026-12-29.1.log", "yaver-2026-12-29.log"]
        #expect(metin.matches(of: /== (.+) ==/).map { String($0.1) } == beklenen)
        #expect(metin.hasPrefix("özet [kullanıcı]\n") && !metin.contains("ornek") && !metin.contains("gizli.txt"))
        #expect(KayitAktarimi(klasor: klasor.appending(path: "yok")).metin(ozet: "özet", gizlenecek: bilinen).contains("Kayıt dosyası yok."))
    }

    @MainActor @Test func ozetSorunuAnlatir() {
        let durum = UygulamaDurumu(macAdi: "Örnek Mac")
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .hata, surum: "0.2.0")))
        durum.isle(.kurulum([KurulumMaddesi(id: "https", baslik: "HTTPS", durum: .eksik)]))
        durum.isle(.cihazlar([TailnetCihazi(id: "1", ad: "ofis", tur: .mac, acik: true), TailnetCihazi(id: "2", ad: "ev", tur: .mac)]))
        durum.sonHata = "Uzaktan erişim açılamadı."
        let ozet = durum.kayitOzeti(bilgi: ["YaverSurum": "0.1.0"])
        for beklenen in ["Yaver: 0.1.0, servis 0.2.0\n", "istenen açık, durum hata", "https eksik", "Cihazlar: 2, açık 1", "Son hata: Uzaktan erişim açılamadı.", "macOS "] {
            #expect(ozet.contains(beklenen), "\(beklenen) yok: \(ozet)")
        }
    }
}
