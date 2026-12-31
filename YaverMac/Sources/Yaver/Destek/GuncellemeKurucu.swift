import AppKit
import CryptoKit
import Security

enum GuncellemeAsamasi: Equatable, Sendable {
    /// 0 ile 100 arası.
    case indiriliyor(Int)
    case kuruluyor
}

/// `mesaj` kullanıcıya gösterilir.
struct GuncellemeHatasi: Error, Equatable {
    let mesaj: String
}

/// Yeni sürümü çalışan uygulamanın yerine koyan taraf. Testler ağa çıkmasın ve uygulamayı
/// kapatmasın diye protokolün arkasındadır.
protocol GuncellemeKurucu: Sendable {
    /// Akış hatasız biterse yeni sürüm yerindedir; çalışan hâlâ eskisidir.
    func kur(_ paket: SurumPaketi, surum: Surum) -> AsyncThrowingStream<GuncellemeAsamasi, any Error>
    @MainActor func yenidenAc()
}

/// GitHub'daki DMG'yi indirir ve uygulamanın yerine koyar. Kurulu uygulamaya ancak yenisi bütünüyle
/// inip doğrulanınca dokunulur; ondan önceki her hatada çalışan sürüm olduğu gibi kalır.
struct PaketKurucu: GuncellemeKurucu {
    var hedef = Bundle.main.bundleURL
    var kimlik = Bundle.main.bundleIdentifier ?? ""
    /// Testlerin ağın yerine koyduğu protokol sınıfları.
    var protokoller: [AnyClass]?
    /// Yeni sürümü açan komut.
    var acan = "/usr/bin/open"

    func kur(_ paket: SurumPaketi, surum: Surum) -> AsyncThrowingStream<GuncellemeAsamasi, any Error> {
        AsyncThrowingStream { akis in
            let is_ = Task.detached {
                do {
                    try await kur(paket, surum: surum) { akis.yield($0) }
                    akis.finish()
                } catch {
                    akis.finish(throwing: error)
                }
            }
            akis.onTermination = { _ in is_.cancel() }
        }
    }

    private func kur(_ paket: SurumPaketi, surum: Surum, bildir: @escaping @Sendable (GuncellemeAsamasi) -> Void) async throws {
        try yeriDenetle()
        // Hedefle aynı birimde açılır: yer değiştirme tek adımdır, yarıda kalmış uygulama olmaz.
        let klasor: URL
        do {
            klasor = try FileManager.default.url(for: .itemReplacementDirectory, in: .userDomainMask, appropriateFor: hedef, create: true)
        } catch {
            throw GuncellemeHatasi(mesaj: "Güncelleme için geçici klasör açılamadı. Diskte yer olduğundan emin ol.")
        }
        defer { try? FileManager.default.removeItem(at: klasor) }

        bildir(.indiriliyor(0))
        let dmg = klasor.appending(path: "Yaver.dmg")
        try await indir(paket, dmg, bildir)
        bildir(.kuruluyor)
        guard try Self.ozet(dmg) == paket.ozet else {
            throw GuncellemeHatasi(mesaj: "İnen dosya GitHub’dakiyle aynı değil. Yeniden dene.")
        }
        let yeni = klasor.appending(path: hedef.lastPathComponent)
        try await cikar(dmg, birim: klasor.appending(path: "birim"), yeni)
        try Self.denetle(yeni, kimlik: kimlik, surum: surum)
        guard renamex_np(yeni.path, hedef.path, UInt32(RENAME_SWAP)) == 0 else {
            Kayit.uygulama.error("Uygulama değiştirilemedi: \(String(cString: strerror(errno)), privacy: .public)")
            throw Self.yazilamiyor
        }
    }

    // MARK: Yer

    private static let yazilamiyor = GuncellemeHatasi(
        mesaj: "macOS, Yaver’in değiştirilmesine izin vermedi. Yeni sürümü sayfasından indirip Uygulamalar’a sürükle.")

    /// İndirmeden önce bakılır: kurulamayacak bir paket boşuna inmesin.
    private func yeriDenetle() throws {
        guard hedef.pathExtension == "app" else {
            throw GuncellemeHatasi(mesaj: "Yaver paketinden çalışmıyor, güncellenemez.")
        }
        // DMG'nin içinden ya da İndirilenler'den açılan uygulamayı macOS salt okunur bir kopyadan çalıştırır.
        guard !hedef.path.contains("/AppTranslocation/"), !hedef.path.hasPrefix("/Volumes/Yaver") else {
            throw GuncellemeHatasi(mesaj: "Yaver’i önce Uygulamalar klasörüne taşı ve oradan aç.")
        }
        guard access(hedef.deletingLastPathComponent().path, W_OK) == 0, access(hedef.path, W_OK) == 0 else { throw Self.yazilamiyor }
    }

    // MARK: İndirme

    static func ayar() -> URLSessionConfiguration {
        let ayar = GitHubSurumleri.ayar(hemen: true)
        // Yavaş bağlantıda da inebilsin; takılan indirmeyi yukarıdaki istek süresi keser.
        ayar.timeoutIntervalForResource = 30 * 60
        return ayar
    }

    /// GitHub dosyayı kendi depolama adresinden verir.
    static func izlenir(_ adres: URL?) -> Bool {
        guard adres?.scheme == "https", adres?.port == nil, let makine = adres?.host() else { return false }
        return makine == "github.com" || makine.hasSuffix(".githubusercontent.com")
    }

    private func indir(_ paket: SurumPaketi, _ dosya: URL, _ bildir: @escaping @Sendable (GuncellemeAsamasi) -> Void) async throws {
        let ayar = Self.ayar()
        if let protokoller { ayar.protocolClasses = protokoller }
        let oturum = URLSession(configuration: ayar)
        defer { oturum.invalidateAndCancel() }
        var istek = URLRequest(url: paket.adres)
        istek.setValue("Yaver", forHTTPHeaderField: "User-Agent")
        istek.setValue("en", forHTTPHeaderField: "Accept-Language")
        do {
            let (inen, yanit) = try await oturum.download(for: istek, delegate: IndirmeIzleyicisi(boy: paket.boy, bildir: bildir))
            guard (yanit as? HTTPURLResponse)?.statusCode == 200 else { throw URLError(.badServerResponse) }
            try FileManager.default.moveItem(at: inen, to: dosya)
        } catch {
            Kayit.uygulama.error("Güncelleme indirilemedi: \(error)")
            throw GuncellemeHatasi(mesaj: "Yeni sürüm indirilemedi. İnternet bağlantını denetleyip yeniden dene.")
        }
    }

    static func ozet(_ dosya: URL) throws -> String {
        let tutamac = try FileHandle(forReadingFrom: dosya)
        defer { try? tutamac.close() }
        var ozet = SHA256()
        while let parca = try tutamac.read(upToCount: 1 << 20), !parca.isEmpty { ozet.update(data: parca) }
        return ozet.finalize().map { String(format: "%02x", $0) }.joined()
    }

    // MARK: Paket

    private func cikar(_ dmg: URL, birim: URL, _ yeni: URL) async throws {
        let acilamadi = GuncellemeHatasi(mesaj: "İnen paket açılamadı. Yeniden dene.")
        try FileManager.default.createDirectory(at: birim, withIntermediateDirectories: false)
        // -noverify: dosyanın bütünü az önce özetiyle doğrulandı, macOS'un kendi denetimi 3-4 sn daha sürer.
        guard try await Self.calistir("/usr/bin/hdiutil", [
            "attach", "-quiet", "-nobrowse", "-noautoopen", "-readonly", "-noverify", "-mountpoint", birim.path, dmg.path,
        ]) == 0 else { throw acilamadi }
        let kopya = Result { try FileManager.default.copyItem(at: birim.appending(path: "Yaver.app"), to: yeni) }
        // Bağlı kalan birim geçici klasörün silinmesini engeller.
        if try await Self.calistir("/usr/bin/hdiutil", ["detach", "-quiet", birim.path]) != 0 {
            _ = try await Self.calistir("/usr/bin/hdiutil", ["detach", "-quiet", "-force", birim.path])
        }
        if case .failure(let hata) = kopya {
            Kayit.uygulama.error("Paketten kopyalanamadı: \(hata)")
            throw acilamadi
        }
    }

    /// İnen şey gerçekten beklenen Yaver mi ve bu Mac'te açılır mı. İmza ad-hoc olduğu için kimin
    /// ürettiğini değil, yalnızca bozulmadığını söyler; kaynağın güvencesi GitHub'ın verdiği özettir.
    static func denetle(_ uygulama: URL, kimlik: String, surum: Surum) throws {
        let bilgi = NSDictionary(contentsOf: uygulama.appending(path: "Contents/Info.plist")) as? [String: Any]
        guard let bilgi, bilgi["CFBundleIdentifier"] as? String == kimlik, UygulamaSurumu.oku(bilgi) == surum else {
            throw GuncellemeHatasi(mesaj: "İnen paket beklenen sürüm değil, kurulmadı.")
        }
        let parcalar = (bilgi["LSMinimumSystemVersion"] as? String ?? "").split(separator: ".").compactMap { Int($0) }
        let enDusuk = OperatingSystemVersion(
            majorVersion: parcalar.first ?? 0, minorVersion: parcalar.dropFirst().first ?? 0, patchVersion: parcalar.dropFirst(2).first ?? 0)
        guard ProcessInfo.processInfo.isOperatingSystemAtLeast(enDusuk) else {
            throw GuncellemeHatasi(mesaj: "Yeni sürüm macOS \(parcalar.map(String.init).joined(separator: ".")) ya da yenisini istiyor.")
        }
        var kod: SecStaticCode?
        let bayraklar = SecCSFlags(rawValue: kSecCSCheckAllArchitectures | kSecCSCheckNestedCode | kSecCSStrictValidate)
        guard SecStaticCodeCreateWithPath(uygulama as CFURL, [], &kod) == errSecSuccess, let kod,
              SecStaticCodeCheckValidity(kod, bayraklar, nil) == errSecSuccess
        else { throw GuncellemeHatasi(mesaj: "İnen paketin imzası bozuk, kurulmadı.") }
    }

    private static func calistir(_ yol: String, _ argumanlar: [String]) async throws -> Int32 {
        try await withCheckedThrowingContinuation { devam in
            let surec = Process()
            surec.executableURL = URL(filePath: yol)
            surec.arguments = argumanlar
            surec.standardInput = FileHandle.nullDevice
            surec.standardOutput = FileHandle.nullDevice
            surec.standardError = FileHandle.nullDevice
            surec.terminationHandler = { devam.resume(returning: $0.terminationStatus) }
            do { try surec.run() } catch { devam.resume(throwing: error) }
        }
    }

    // MARK: Yeniden açma

    /// Yenisi eskisi kapanmadan açılamaz: servis aynı kapıyı ister. Bunu bekleyecek olan, uygulamadan
    /// sonra da yaşayan küçük bir kabuktur; süreç kimliği ve yol ona argüman olarak gider.
    ///
    /// Açılana dek yeniden dener: süreç bittikten sonra macOS onu bir an daha çalışıyor sayabilir ve
    /// `open` -600 ile döner. Tek denemede kalınsaydı Yaver kapalı kalır, Mac'e uzaktan ulaşılamazdı.
    static func yenidenAcici(_ surec: Int32, _ uygulama: URL, ac: String) -> Process {
        let betik = #"""
            while /bin/kill -0 "$1" 2>/dev/null; do /bin/sleep 0.2; done
            n=0
            until "$3" "$2"; do n=$((n + 1)); [ "$n" -lt 40 ] || exit 1; /bin/sleep 0.5; done
            """#
        let kabuk = Process()
        kabuk.executableURL = URL(filePath: "/bin/sh")
        kabuk.arguments = ["-c", betik, "yaver", String(surec), uygulama.path, ac]
        kabuk.standardInput = FileHandle.nullDevice
        kabuk.standardOutput = FileHandle.nullDevice
        kabuk.standardError = FileHandle.nullDevice
        return kabuk
    }

    @MainActor func yenidenAc() {
        do {
            try Self.yenidenAcici(ProcessInfo.processInfo.processIdentifier, hedef, ac: acan).run()
        } catch {
            // Kapanıp açılmamaktansa eski sürümle çalışmayı sürdürsün; yenisi sonraki açılışta gelir.
            Kayit.uygulama.error("Yeniden açma hazırlanamadı: \(error)")
            return
        }
        // `terminate`, servis kapanana dek kendi iç döngüsünde bekler. Buraya bir görevin, yani ana kuyruktaki
        // bir işin içinden gelinir; doğrudan çağrılsa o kuyruk döngü bitene dek boşalmaz, kapanışı bitirecek iş
        // de orada sıra beklerdi: uygulama "Kuruluyor"da sonsuza dek kalırdı.
        RunLoop.main.perform(inModes: [.common]) { MainActor.assumeIsolated { NSApp.terminate(nil) } }
    }
}

/// İndirmenin yüzdesi. Söylenen boyu aşan indirme kesilir, disk dolmasın.
private final class IndirmeIzleyicisi: NSObject, URLSessionTaskDelegate {
    private let boy: Int
    private let bildir: @Sendable (GuncellemeAsamasi) -> Void
    private let kilit = NSLock()
    nonisolated(unsafe) private var gozlem: NSKeyValueObservation?
    nonisolated(unsafe) private var son = 0

    init(boy: Int, bildir: @escaping @Sendable (GuncellemeAsamasi) -> Void) {
        self.boy = boy
        self.bildir = bildir
    }

    func urlSession(_ oturum: URLSession, didCreateTask is_: URLSessionTask) {
        let gozlem = is_.observe(\.countOfBytesReceived) { [weak self] is_, _ in self?.geldi(is_) }
        kilit.withLock { self.gozlem = gozlem }
    }

    private func geldi(_ is_: URLSessionTask) {
        let gelen = Int(is_.countOfBytesReceived)
        if gelen > boy { return is_.cancel() }
        let yuzde = gelen * 100 / boy
        let yeni = kilit.withLock {
            defer { son = max(son, yuzde) }
            return yuzde > son
        }
        if yeni { bildir(.indiriliyor(yuzde)) }
    }

    func urlSession(
        _ oturum: URLSession, task: URLSessionTask, willPerformHTTPRedirection yanit: HTTPURLResponse, newRequest istek: URLRequest
    ) async -> URLRequest? {
        PaketKurucu.izlenir(istek.url) ? istek : nil
    }
}
