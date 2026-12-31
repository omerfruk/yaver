import AppKit
import Foundation
import SwiftUI
import Testing
@testable import Yaver

/// Anahtar Zinciri'nin yerine geçer; testler gerçeğine dokunmaz.
final class BellekGirisDeposu: GirisDeposu, @unchecked Sendable {
    private let kilit = NSLock()
    private var kayit: EkranGirisi?
    private var gunluk: [String] = []
    private var bozuk: Set<String> = []

    init(_ kayit: EkranGirisi? = nil) { self.kayit = kayit }

    /// Sırasıyla yapılan işler; parola yazılmaz.
    var islemler: [String] { kilit.withLock { gunluk } }
    var icerik: EkranGirisi? { kilit.withLock { kayit } }
    /// Adı verilen iş ("yaz", "sil") bundan sonra başarısız olur.
    func boz(_ is_: String) { kilit.withLock { _ = bozuk.insert(is_) } }

    func kullanici() -> String? { kilit.withLock { gunluk.append("kullanici"); return kayit?.kullanici } }
    func oku() -> EkranGirisi? { kilit.withLock { gunluk.append("oku"); return kayit } }

    func yaz(_ giris: EkranGirisi) -> Bool {
        kilit.withLock {
            gunluk.append("yaz \(giris.kullanici)")
            if bozuk.contains("yaz") { return false }
            kayit = giris
            return true
        }
    }

    func sil() -> Bool {
        kilit.withLock {
            gunluk.append("sil")
            if bozuk.contains("sil") { return false }
            kayit = nil
            return true
        }
    }
}

struct EkranGirisiIletiTests {
    private static let parola = "çok-Gizli:Parola 7"
    private static let b64 = Data(parola.utf8).base64EncodedString()

    @Test func gidenIletiler() throws {
        let satir = { (ileti: GidenIleti) in String(decoding: try ileti.satir(), as: UTF8.self) }
        #expect(try satir(.ekranGirisi(kayitli: true)) == #"{"kayitli":true,"tip":"ekranGirisi"}"# + "\n")
        #expect(try satir(.ekranGirisi(kayitli: false)) == #"{"kayitli":false,"tip":"ekranGirisi"}"# + "\n")
        #expect(try satir(.ekranGirisiYaniti(istek: "7", giris: nil)) == #"{"istek":"7","tip":"ekranGirisiYaniti"}"# + "\n")
        // Parola baytların base64'üdür; düz metin olarak hiçbir iletide geçmez.
        let dolu = try satir(.ekranGirisiYaniti(istek: "8", giris: EkranGirisi(kullanici: "mac-kullanicisi", parola: Data(Self.parola.utf8))))
        #expect(dolu == #"{"istek":"8","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)","tip":"ekranGirisiYaniti"}"# + "\n")
        #expect(!dolu.contains("Gizli"))
    }

    @Test func gelenIletiler() throws {
        let coz = { (metin: String) in try GelenIleti(satir: Data(metin.utf8)) }
        #expect(try coz(#"{"tip":"ekranGirisiIste","istek":"3"}"#) == .ekranGirisiIste(istek: "3"))
        #expect(try coz(#"{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)"}"#)
            == .ekranGirisiSakla(EkranGirisi(kullanici: "mac-kullanicisi", parola: Data(Self.parola.utf8))))
        #expect(try coz(#"{"tip":"ekranGirisiSil","neden":"gecersiz"}"#) == .ekranGirisiSil(.gecersiz))
        #expect(try coz(#"{"tip":"ekranGirisiSil","neden":"unutuldu"}"#) == .ekranGirisiSil(.unutuldu))
        // Nedeni tanınmasa da kayıt silinir.
        #expect(try coz(#"{"tip":"ekranGirisiSil","neden":"yarinki"}"#) == .ekranGirisiSil(.bilinmeyen))
        #expect(try coz(#"{"tip":"ekranGirisiSil"}"#) == .ekranGirisiSil(.bilinmeyen))
        // Yarım saklama iletisi saklanmaz.
        #expect(throws: (any Error).self) { try coz(#"{"tip":"ekranGirisiSakla","kullanici":"a"}"#) }
        #expect(throws: (any Error).self) { try coz(#"{"tip":"ekranGirisiSakla","kullanici":"a","parola":"düz metin"}"#) }
    }

    /// Gerçek Anahtar Zinciri'ne yalnızca uygulamanın kendisi bağlanır; depo verilmeden kurulan
    /// yönetici (testlerin çoğu) hiçbir şey saklamaz ve okumaz.
    @Test func gercekAnahtarZincirineYalnizcaUygulamaBaglanir() throws {
        let kaynak = URL(filePath: #filePath).deletingLastPathComponent().appending(path: "../../Sources/Yaver")
        let uygulama = try String(contentsOf: kaynak.appending(path: "YaverApp.swift"), encoding: .utf8)
        #expect(uygulama.contains("ServisYoneticisi(durum: durum, girisDeposu: AnahtarZinciri())"))
        var kuranlar: [String] = []
        for dosya in FileManager.default.enumerator(at: kaynak, includingPropertiesForKeys: nil)?.compactMap({ $0 as? URL }) ?? []
        where dosya.pathExtension == "swift" {
            if try String(contentsOf: dosya, encoding: .utf8).contains("AnahtarZinciri()") { kuranlar.append(dosya.lastPathComponent) }
        }
        #expect(kuranlar == ["YaverApp.swift"])

        let bos = KayitsizGirisDeposu()
        #expect(!bos.yaz(EkranGirisi(kullanici: "a", parola: Data("b".utf8))) && bos.oku() == nil && bos.kullanici() == nil && bos.sil())
    }

    /// Kayıt bu Mac'te kalır: iCloud ile eşitlenmez, kilit açıkken okunur; `security` aracı kullanılmaz.
    @Test func anahtarZinciriKaydiBuMacteKalir() throws {
        let kaynak = try String(contentsOf: URL(filePath: #filePath).deletingLastPathComponent()
            .appending(path: "../../Sources/Yaver/Destek/GirisDeposu.swift"), encoding: .utf8)
        #expect(AnahtarZinciri.hizmet == "com.omerfruk.yaver.uzak-ekran")
        for gereken in ["kSecClassGenericPassword", "kSecAttrSynchronizable: false", "kSecAttrAccessibleWhenUnlockedThisDeviceOnly"] {
            #expect(kaynak.contains(gereken), "\(gereken)")
        }
        #expect(!kaynak.contains("Process(") && !kaynak.contains("/usr/bin/security"))
    }

    @Test func ayarlarMetinleri() {
        #expect(EkranGirisMetni.durum(nil) == "Kayıtlı değil")
        #expect(EkranGirisMetni.durum("ornek") == "Kayıtlı (ornek)")
        #expect(EkranGirisMetni.aciklama(nil).contains("Bu Mac’te hatırla"))
        #expect(EkranGirisMetni.aciklama("ornek").contains("parola yazmadan"))
        for metin in [EkranGirisMetni.aciklama(nil), EkranGirisMetni.aciklama("ornek")] {
            #expect(metin.contains("Anahtar Zinciri") && metin.hasSuffix("."))
        }
    }
}

/// Uygulamanın Anahtar Zinciri ile servis arasındaki işi; servis yerine küçük bir kabuk betiği çalışır.
@MainActor
final class EkranGirisiTests {
    private static let parola = Data("çok-Gizli:Parola 7".utf8)
    private static let giris = EkranGirisi(kullanici: "mac-kullanicisi", parola: parola)
    private static let b64 = parola.base64EncodedString()
    private static let hazir = #"echo '{"tip":"durum","erisim":false,"adres":"","bagliSayisi":0}'"#

    private let klasor: URL
    private let durum = UygulamaDurumu()

    init() throws {
        klasor = FileManager.default.temporaryDirectory.appending(path: "yaver-giris-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
    }

    deinit { try? FileManager.default.removeItem(at: klasor) }

    /// Servis önce hazır olduğunu söyler, sonra `ilk` satırlarını yollar ve gelen her satırı
    /// `gelenler` dosyasına yazar; `yanitlar` gelen satıra göre yollanacakları söyler (case dalları).
    private func yonetici(_ depo: BellekGirisDeposu, ilk: [String] = [], yanitlar: String = "") throws -> ServisYoneticisi {
        let yol = klasor.appending(path: "servis")
        let betik = """
            #!/bin/sh
            \(Self.hazir)
            \(ilk.map { "echo '\($0)'" }.joined(separator: "\n"))
            while read -r satir; do
              echo "$satir" >> '\(klasor.path)/gelenler'
              case "$satir" in
                \(yanitlar)
                *) ;;
              esac
            done
            """
        try betik.write(to: yol, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: yol.path)
        return ServisYoneticisi(durum: durum, girisDeposu: depo, yoluBul: { yol })
    }

    private var gelenler: [String] {
        let metin = (try? String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)) ?? ""
        return metin.split(separator: "\n").map(String.init)
    }

    private func bekle(_ aciklama: Comment, _ kosul: () -> Bool) async throws {
        let sonAn = ContinuousClock.now + .seconds(60)
        while !kosul() {
            guard ContinuousClock.now < sonAn else {
                Issue.record("Zaman doldu: \(aciklama); gelenler: \(gelenler)")
                return
            }
            try await Task.sleep(for: .milliseconds(10))
        }
    }

    @Test func servisHazirOluncaKayitBildirilir() async throws {
        let bos = try yonetici(BellekGirisDeposu())
        bos.baslat()
        try await bekle("kayıt yok bildirimi") { gelenler == [#"{"kayitli":false,"tip":"ekranGirisi"}"#] }
        #expect(durum.ekranGirisKullanicisi == nil)
        await bos.kapat()
    }

    @Test func kayitVarsaAdiylaBildirilirVeParolaOkunmaz() async throws {
        let depo = BellekGirisDeposu(Self.giris)
        let servis = try yonetici(depo)
        servis.baslat()
        try await bekle("kayıt var bildirimi") { gelenler == [#"{"kayitli":true,"tip":"ekranGirisi"}"#] }
        #expect(durum.ekranGirisKullanicisi == "mac-kullanicisi")
        // Açılışta yalnızca ad sorulur; parola ancak bir telefon bağlanırken okunur.
        #expect(depo.islemler == ["kullanici"])
        await servis.kapat()
    }

    @Test func servisIsteyinceBilgiVerilir() async throws {
        let depo = BellekGirisDeposu(Self.giris)
        let servis = try yonetici(depo, ilk: [#"{"tip":"ekranGirisiIste","istek":"41"}"#])
        servis.baslat()
        try await bekle("yanıt") { gelenler.contains { $0.contains("ekranGirisiYaniti") } }
        #expect(gelenler.contains(#"{"istek":"41","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)","tip":"ekranGirisiYaniti"}"#))
        await servis.kapat()
    }

    @Test func kayitYokkenIstenirseBosYanitGider() async throws {
        let servis = try yonetici(BellekGirisDeposu(), ilk: [#"{"tip":"ekranGirisiIste","istek":"5"}"#])
        servis.baslat()
        try await bekle("yanıt") { gelenler.contains(#"{"istek":"5","tip":"ekranGirisiYaniti"}"#) }
        await servis.kapat()
    }

    @Test func servisSaklatincaYazilirVeKayitliDenir() async throws {
        let depo = BellekGirisDeposu()
        let servis = try yonetici(depo, ilk: [#"{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)"}"#])
        servis.baslat()
        try await bekle("kayıtlı bildirimi") { gelenler.last == #"{"kayitli":true,"tip":"ekranGirisi"}"# }
        #expect(depo.icerik == Self.giris, "parola bayt bayt aynı saklanır")
        #expect(durum.ekranGirisKullanicisi == "mac-kullanicisi")
        await servis.kapat()
    }

    /// Anahtar Zinciri'ne yazılamadıysa servis "kayıtlı" sanmamalı; telefon parolayı sormayı sürdürür.
    @Test func saklanamazsaKayitliDenmez() async throws {
        let depo = BellekGirisDeposu()
        depo.boz("yaz")
        let servis = try yonetici(depo, ilk: [#"{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)"}"#])
        servis.baslat()
        try await bekle("iki bildirim") { gelenler.count == 2 }
        #expect(gelenler.allSatisfy { $0 == #"{"kayitli":false,"tip":"ekranGirisi"}"# })
        #expect(depo.icerik == nil && durum.ekranGirisKullanicisi == nil)
        await servis.kapat()
    }

    @Test(arguments: ["gecersiz", "unutuldu"]) func servisSildirinceSilinir(neden: String) async throws {
        let depo = BellekGirisDeposu(Self.giris)
        let servis = try yonetici(depo, ilk: [#"{"tip":"ekranGirisiSil","neden":"\#(neden)"}"#])
        servis.baslat()
        try await bekle("silinme") { depo.icerik == nil && gelenler.last == #"{"kayitli":false,"tip":"ekranGirisi"}"# }
        try await bekle("satır") { durum.ekranGirisKullanicisi == nil }
        await servis.kapat()
    }

    /// Geçmeyen parola silinemese de servise "kayıt yok" denir: bir daha denenirse Mac hesabı bekletir.
    @Test func silinemeyenGecersizKayitYineKullanilmaz() async throws {
        let depo = BellekGirisDeposu(Self.giris)
        depo.boz("sil")
        let servis = try yonetici(depo, ilk: [#"{"tip":"ekranGirisiSil","neden":"gecersiz"}"#])
        servis.baslat()
        try await bekle("bildirim") { gelenler.last == #"{"kayitli":false,"tip":"ekranGirisi"}"# && depo.islemler.contains("sil") }
        try await bekle("satır") { durum.ekranGirisKullanicisi == nil }
        await servis.kapat()
    }

    @Test func ayarlardanUnutuncaSilinirVeServiseSoylenir() async throws {
        let depo = BellekGirisDeposu(Self.giris)
        let servis = try yonetici(depo)
        servis.baslat()
        try await bekle("kayıt var") { durum.ekranGirisKullanicisi == "mac-kullanicisi" }
        servis.ekranGirisiniUnut()
        try await bekle("unutma") { gelenler == [#"{"kayitli":true,"tip":"ekranGirisi"}"#, #"{"kayitli":false,"tip":"ekranGirisi"}"#] }
        #expect(depo.icerik == nil && durum.ekranGirisKullanicisi == nil)
        // Unutulduktan sonra servis isterse boş yanıt alır; parola hiçbir yerden gelmez.
        #expect(depo.islemler == ["kullanici", "sil"])
        await servis.kapat()
    }

    /// Silinemeyen kayıt "unutuldu" diye gösterilmez.
    @Test func unutulamazsaSatirYerindeKalir() async throws {
        let depo = BellekGirisDeposu(Self.giris)
        depo.boz("sil")
        let servis = try yonetici(depo)
        servis.baslat()
        try await bekle("kayıt var") { durum.ekranGirisKullanicisi == "mac-kullanicisi" }
        servis.ekranGirisiniUnut()
        try await bekle("ikinci bildirim") { gelenler.count == 2 }
        #expect(gelenler.last == #"{"kayitli":true,"tip":"ekranGirisi"}"# && durum.ekranGirisKullanicisi == "mac-kullanicisi")
        await servis.kapat()
    }

    /// Saklama bitmeden gelen istek eski kaydı değil yenisini alır.
    @Test func islerSirasiylaYapilir() async throws {
        let depo = BellekGirisDeposu(EkranGirisi(kullanici: "eski", parola: Data("eski".utf8)))
        let servis = try yonetici(depo, ilk: [
            #"{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)"}"#,
            #"{"tip":"ekranGirisiIste","istek":"9"}"#,
        ])
        servis.baslat()
        try await bekle("yanıt") { gelenler.contains { $0.contains("ekranGirisiYaniti") } }
        #expect(gelenler.contains(#"{"istek":"9","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)","tip":"ekranGirisiYaniti"}"#))
        await servis.kapat()
    }

    /// Parola arayüzün durumuna hiç girmez; Ayarlar yalnızca kullanıcı adını bilir.
    @Test func parolaDurumaGirmez() async throws {
        let depo = BellekGirisDeposu()
        let servis = try yonetici(depo, ilk: [
            #"{"tip":"ekranGirisiSakla","kullanici":"mac-kullanicisi","parola":"\#(Self.b64)"}"#,
            #"{"tip":"ekranGirisiIste","istek":"1"}"#,
        ])
        servis.baslat()
        try await bekle("yanıt") { gelenler.contains { $0.contains("ekranGirisiYaniti") } }
        var dokum = ""
        dump(durum, to: &dokum)
        #expect(dokum.contains("mac-kullanicisi"))
        #expect(!dokum.contains("Gizli") && !dokum.contains(Self.b64))
        await servis.kapat()
    }
}
