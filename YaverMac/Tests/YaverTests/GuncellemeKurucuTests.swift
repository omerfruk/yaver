import Foundation
import Testing
@testable import Yaver

/// Gerçek bir DMG indirilir gibi verilir ve geçici klasördeki sahte uygulamanın yerine kurulur. Sahte
/// ağın yanıtları ortak olduğu için aynı dizinin (sırayla koşan) testlerindendir.
extension GitHubSurumleriTests {
    private static let kimlik = "com.ornek.guncelleme"

    private static func calistir(_ yol: String, _ argumanlar: String...) throws {
        let surec = Process()
        surec.executableURL = URL(filePath: yol)
        surec.arguments = argumanlar
        surec.standardOutput = FileHandle.nullDevice
        surec.standardError = FileHandle.nullDevice
        let bitti = DispatchSemaphore(value: 0)
        surec.terminationHandler = { _ in bitti.signal() }
        try surec.run()
        try #require(bitti.wait(timeout: .now() + 60) == .success, "bitmedi: \(yol) \(argumanlar)")
        try #require(surec.terminationStatus == 0, "\(yol) \(argumanlar)")
    }

    private static func uygulama(_ yer: URL, surum: String, kimlik: String = kimlik, enDusuk: String = "14.0", bozuk: Bool = false) throws {
        let ikili = yer.appending(path: "Contents/MacOS/Yaver")
        try FileManager.default.createDirectory(at: ikili.deletingLastPathComponent(), withIntermediateDirectories: true)
        try FileManager.default.copyItem(at: URL(filePath: "/usr/bin/true"), to: ikili)
        let bilgi: NSDictionary = [
            "CFBundleIdentifier": kimlik, "CFBundleExecutable": "Yaver", "CFBundlePackageType": "APPL", "YaverSurum": surum, "LSMinimumSystemVersion": enDusuk,
        ]
        try bilgi.write(to: yer.appending(path: "Contents/Info.plist"))
        let kaynak = yer.appending(path: "Contents/Resources/veri.txt")
        try FileManager.default.createDirectory(at: kaynak.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data(surum.utf8).write(to: kaynak)
        try calistir("/usr/bin/codesign", "--force", "--sign", "-", yer.path)
        if bozuk { try Data("değişti".utf8).write(to: kaynak) }
    }

    private func dene(
        kaynak: (URL) throws -> Void, ozet: String? = nil, boyFarki: Int = 0, yanit: ((Data) -> [SahteAg.Yanit])? = nil
    ) async throws -> (hata: String?, icerik: String, asamalar: [GuncellemeAsamasi], artik: [String]) {
        // Boşluklu klasör: yollar komuta argüman olarak gitmeli.
        let klasor = FileManager.default.temporaryDirectory.appending(path: "yaver güncelleme \(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: klasor) }
        let birim = klasor.appending(path: "birim"), dmg = klasor.appending(path: "Yaver.dmg")
        let hedef = klasor.appending(path: "Uygulamalar/Yaver.app")
        try FileManager.default.createDirectory(at: birim, withIntermediateDirectories: true)
        try kaynak(birim.appending(path: "Yaver.app"))
        try Self.uygulama(hedef, surum: "0.2.0")
        // `create` 5 sn sürer; bu, aynı biçimde bağlanan bir görüntüyü 0,04 sn'de yazar.
        try Self.calistir("/usr/bin/hdiutil", "makehybrid", "-quiet", "-hfs", "-hfs-volume-name", "Yaver", "-o", dmg.path, birim.path)

        let veri = try Data(contentsOf: dmg)
        let paket = try #require(SurumPaketi(
            adres: "https://github.com/omerfruk/yaver/releases/download/v0.3.0/Yaver-0.3.0.dmg", boy: veri.count + boyFarki,
            ozet: "sha256:" + (ozet ?? PaketKurucu.ozet(dmg)), etiketAdi: "v0.3.0", surum: Surum("0.3.0")!))
        SahteAg.kur(yanit?(veri) ?? [.init(govde: veri)])
        var hata: String?
        var asamalar: [GuncellemeAsamasi] = []
        do {
            let kurucu = PaketKurucu(hedef: hedef, kimlik: Self.kimlik, protokoller: [SahteAg.self])
            for try await asama in kurucu.kur(paket, surum: Surum("0.3.0")!) { asamalar.append(asama) }
        } catch let e as GuncellemeHatasi {
            hata = e.mesaj
        }
        let icerik = try String(contentsOf: hedef.appending(path: "Contents/Resources/veri.txt"), encoding: .utf8)
        // --strict değil: makehybrid dosyalara boş Finder bilgisi ekler, gerçek DMG eklemez.
        try Self.calistir("/usr/bin/codesign", "--verify", hedef.path)
        let yaninda = try FileManager.default.contentsOfDirectory(atPath: hedef.deletingLastPathComponent().path)
        return (hata, icerik, asamalar, yaninda.filter { $0 != "Yaver.app" })
    }

    @Test func inenPaketUygulamaninYerineGecer() async throws {
        let depo = try #require(URL(string: "https://release-assets.githubusercontent.com/ornek"))
        let sonuc = try await dene(kaynak: { try Self.uygulama($0, surum: "0.3.0") }) { [.init(kod: 302, yonlendirme: depo), .init(govde: $0)] }
        #expect(sonuc.hata == nil)
        #expect(sonuc.icerik == "0.3.0")
        #expect(sonuc.asamalar.first == .indiriliyor(0) && sonuc.asamalar.last == .kuruluyor)
        #expect(sonuc.artik.isEmpty, "\(sonuc.artik)")
        #expect(SahteAg.istekler.map { $0.url?.host() } == ["github.com", "release-assets.githubusercontent.com"])
        #expect(SahteAg.istekler.first?.value(forHTTPHeaderField: "User-Agent") == "Yaver")
    }

    /// Her birinde kurulu uygulama olduğu gibi kalır.
    @Test(arguments: [
        ("özet", "GitHub’dakiyle aynı değil"), ("sürüm", "beklenen sürüm değil"), ("kimlik", "beklenen sürüm değil"), ("imza", "imzası bozuk"),
        ("macos", "macOS 99.0"), ("boş", "açılamadı"), ("404", "indirilemedi"), ("yabancı", "indirilemedi"), ("ağ", "indirilemedi"), ("büyük", "indirilemedi"),
    ])
    func supheliPaketKurulmaz(durum: String, beklenen: String) async throws {
        let yabanci = try #require(URL(string: "https://ornek.test/Yaver.dmg"))
        let sonuc = try await dene(
            kaynak: { yer in
                if durum == "boş" { return try Data().write(to: yer.deletingLastPathComponent().appending(path: "bos.txt")) }
                try Self.uygulama(
                    yer, surum: durum == "sürüm" ? "0.2.9" : "0.3.0", kimlik: durum == "kimlik" ? "com.ornek.baska" : Self.kimlik,
                    enDusuk: durum == "macos" ? "99.0" : "14.0", bozuk: durum == "imza")
            }, ozet: durum == "özet" ? String(repeating: "a", count: 64) : nil, boyFarki: durum == "büyük" ? -1000 : 0
        ) { veri in
            switch durum {
            case "404": [.init(kod: 404)]
            case "yabancı": [.init(kod: 302, yonlendirme: yabanci), .init(govde: veri)]
            case "ağ": [.init(hata: URLError(.networkConnectionLost))]
            default: [.init(govde: veri)]
            }
        }
        #expect(sonuc.hata?.contains(beklenen) == true, "\(sonuc.hata ?? "kuruldu")")
        #expect(sonuc.icerik == "0.2.0")
        #expect(sonuc.artik.isEmpty, "\(sonuc.artik)")
    }

    @Test(arguments: [
        ("/usr/local/bin/Yaver", "paketinden çalışmıyor"), ("/private/var/folders/x/AppTranslocation/1/d/Yaver.app", "Uygulamalar klasörüne taşı"),
        ("/System/Applications/Yaver.app", "izin vermedi"),
    ])
    func guncellenemeyenYerdeIndirilmez(yol: String, beklenen: String) async throws {
        SahteAg.kur([])
        guard case .yayin(let yayin, _) = SahteSurumKaynagi.yayin("0.3.0"), let paket = yayin.paket else { return }
        let kurucu = PaketKurucu(hedef: URL(filePath: yol), kimlik: Self.kimlik, protokoller: [SahteAg.self])
        await #expect { for try await _ in kurucu.kur(paket, surum: yayin.surum) {} } throws: {
            ($0 as? GuncellemeHatasi)?.mesaj.contains(beklenen) == true
        }
        #expect(SahteAg.istekler.isEmpty)
    }

    /// Eskisi kapanmadan açılmaz: servis aynı kapıyı ister.
    @Test func yeniSurumEskisiKapanincaAcilir() async throws {
        let eski = Process()
        eski.executableURL = URL(filePath: "/bin/sleep")
        eski.arguments = ["60"]
        try eski.run()
        defer { eski.terminate() }
        let klasor = FileManager.default.temporaryDirectory.appending(path: "yaver $(iz) \(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: klasor) }
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
        let iz = klasor.appending(path: "açıldı"), ac = klasor.appending(path: "ac")
        // `open` eski süreç yeni bitmişken -600 verebilir; bu da ilk denemede hata verir, ikincide açar.
        try Data("#!/bin/sh\nif [ -e \"$0.denendi\" ]; then exec /usr/bin/touch \"$1\"; fi\n/usr/bin/touch \"$0.denendi\"\nexit 1\n".utf8).write(to: ac)
        try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: ac.path)
        let acici = PaketKurucu.yenidenAcici(eski.processIdentifier, iz, ac: ac.path)
        try acici.run()
        try await Task.sleep(for: .milliseconds(400))
        #expect(!FileManager.default.fileExists(atPath: ac.path + ".denendi"), "eskisi çalışırken denenmez")
        eski.terminate()
        // `waitUntilExit` değil: süreç başka bir iş parçacığında başlatıldıysa asılı kalabiliyor, CI'da kaldı.
        for _ in 0..<500 where eski.isRunning { try await Task.sleep(for: .milliseconds(10)) }
        for _ in 0..<500 where acici.isRunning { try await Task.sleep(for: .milliseconds(20)) }
        #expect(FileManager.default.fileExists(atPath: iz.path))
    }
}
