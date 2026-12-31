import Foundation
import Testing
@testable import Yaver

/// Hiçbir uygulama açmaz ve dosya yazmaz; neyin açılacağını biriktirir.
@MainActor
final class SahteSistem: Sistem {
    enum Is: Equatable {
        case adres(String)
        case betik(icerik: String, uygulama: String)
        case dosya(ad: String, uygulama: String)
        case finder(String)
    }

    var kurulular: Set<String>
    var acilabilenler: Set<String>
    /// Simgesi çizilecek uygulamaların gerçek yerleri.
    var yollar: [String: String] = [:]
    var calistirilabilirler: Set<String> = ["/opt/homebrew/bin/tmux"]
    var acilir = true
    var yazilir = true
    var hesaplar: [String: [String]] = [:]
    /// Kullanıcının kaydetme panelinde seçtiği klasör; `nil` vazgeçmedir.
    var kayitKlasoru: URL?
    private(set) var isler: [Is] = []
    private(set) var yazilanlar: [String] = []
    private(set) var temizlik = 0

    init(kurulular: Set<String> = ["com.apple.Terminal"], acilabilenler: Set<String> = ["vnc"]) {
        self.kurulular = kurulular
        self.acilabilenler = acilabilenler
    }

    func uygulamaYolu(paketKimligi: String) -> URL? {
        guard kurulular.contains(paketKimligi) else { return nil }
        return URL(filePath: yollar[paketKimligi] ?? "/Applications/\(paketKimligi).app")
    }

    func acacakUygulama(_ adres: URL) -> URL? {
        acilabilenler.contains(adres.scheme ?? "") ? URL(filePath: "/Applications/Örnek.app") : nil
    }

    func calistirilabilir(_ yol: String) -> Bool { calistirilabilirler.contains(yol) }

    func ac(_ adres: URL) async -> Bool {
        isler.append(.adres(adres.absoluteString))
        return acilir
    }

    func ac(_ dosya: URL, uygulama: URL) async -> Bool {
        let ad = uygulama.deletingPathExtension().lastPathComponent
        // Terminal betikleri sıra numarasıyla yazılır; başka her ad gerçek bir dosyadır.
        isler.append(Int(dosya.lastPathComponent).map { .betik(icerik: yazilanlar[$0], uygulama: ad) }
            ?? .dosya(ad: dosya.lastPathComponent, uygulama: ad))
        return acilir
    }

    func betikYaz(_ icerik: String) throws -> URL {
        guard yazilir else { throw POSIXError(.ENOSPC) }
        yazilanlar.append(icerik)
        return URL(filePath: "/sahte/\(yazilanlar.count - 1)")
    }

    func eskiBetikleriTemizle() { temizlik += 1 }
    func ekranHesaplari(_ makine: String) async -> [String] { hesaplar[makine] ?? [] }
    func kaydedilecekYer(_ ad: String) async -> URL? { kayitKlasoru?.appending(path: ad) }
    func finderdaGoster(_ dosya: URL) { isler.append(.finder(dosya.lastPathComponent)) }
}

/// Gerçek güç beyanı almaz ve bırakmaz; yapılanları sırasıyla biriktirir.
@MainActor
final class SahteGuc: GucSistemi {
    var prizde: Bool { didSet { degisti() } }
    var beyanVerir = true
    private(set) var isler: [String] = []
    private(set) var tutulan: Set<UInt32> = []
    private var degisti: @MainActor () -> Void = {}

    init(prizde: Bool = true) { self.prizde = prizde }

    func izle(_ degisti: @escaping @MainActor () -> Void) { self.degisti = degisti }

    func beyanAl(_ ad: String) -> UInt32? {
        guard beyanVerir else { return nil }
        isler.append("al \(ad)")
        let kimlik = UInt32(isler.count)
        tutulan.insert(kimlik)
        return kimlik
    }

    func beyanBirak(_ kimlik: UInt32) {
        isler.append(tutulan.remove(kimlik) == nil ? "olmayanı bırak" : "bırak")
    }
}

/// Kullanıcının Mac'ine giriş öğesi eklemez.
@MainActor
final class SahteGirisOgesi: GirisOgesi {
    var durum: GirisOgesiDurumu
    var uygulamalarKlasorunde = true
    /// Kayıt çağrısının fırlattığı hata ve kayıttan sonraki durum.
    var hata: NSError?
    var sonraki: GirisOgesiDurumu?
    private(set) var isler: [String] = []

    init(_ durum: GirisOgesiDurumu = .kapali) { self.durum = durum }

    func kaydet() throws { try yap("kaydet", .acik) }
    func kaldir() throws { try yap("kaldır", .kapali) }
    func sistemAyariniAc() { isler.append("ayar") }

    private func yap(_ ad: String, _ olagan: GirisOgesiDurumu) throws {
        isler.append(ad)
        if let sonraki { durum = sonraki } else if hata == nil { durum = olagan }
        if let hata { throw hata }
    }
}

/// Kullanıcının gerçek ayarlarına dokunmayan, diske hiç yazmayan depo.
final class BellekDeposu: UserDefaults, @unchecked Sendable {
    private var degerler: [String: Any] = [:]

    override func object(forKey ad: String) -> Any? { degerler[ad] }
    override func string(forKey ad: String) -> String? { degerler[ad] as? String }
    override func bool(forKey ad: String) -> Bool { degerler[ad] as? Bool ?? false }
    override func dictionary(forKey ad: String) -> [String: Any]? { degerler[ad] as? [String: Any] }
    override func set(_ deger: Any?, forKey ad: String) { degerler[ad] = deger }
}
