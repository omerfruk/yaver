import Foundation
import Observation

enum TerminalUygulamasi: String, CaseIterable, Sendable {
    case terminal, iterm

    var ad: String {
        switch self {
        case .terminal: "Terminal"
        case .iterm: "iTerm"
        }
    }

    var paketKimligi: String {
        switch self {
        case .terminal: "com.apple.Terminal"
        case .iterm: "com.googlecode.iterm2"
        }
    }
}

/// Uygulamanın kalıcı seçimleri. Değer her okunuşta depodan gelir, bellekte ikinci bir kopyası
/// yoktur; izleyenler değişikliği yine de görür.
///
/// Açılışta başlatma burada durmaz: onu sistem tutar (`AcilistaBaslat`).
@MainActor
@Observable
final class Ayarlar {
    /// Depodaki adlar. Yayımlanan ad değiştirilmez; biçimi değişen ayar yeni ad alır.
    enum Anahtar {
        static let terminal = "terminalUygulamasi"
        static let kullaniciAdlari = "cihazKullaniciAdlari"
        static let uyanikTut = "uzaktanErisimdeUyanikTut"
        static let kurulumTamamlandi = "kurulumTamamlandi"
        static let surumDenetimi = "yeniSurumleriDenetle"
        static let sonSurumDenetimi = "sonSurumDenetimi"
        static let sonYayin = "sonYayin"
        static let gizlenenSurum = "gizlenenSurum"
    }

    @ObservationIgnored private let depo: UserDefaults

    init(depo: UserDefaults = .standard) {
        self.depo = depo
    }

    var terminalUygulamasi: TerminalUygulamasi {
        get {
            access(keyPath: \.terminalUygulamasi)
            return depo.string(forKey: Anahtar.terminal).flatMap(TerminalUygulamasi.init) ?? .terminal
        }
        set { withMutation(keyPath: \.terminalUygulamasi) { depo.set(newValue.rawValue, forKey: Anahtar.terminal) } }
    }

    /// Uzaktan erişim açıkken ve Mac prizdeyken boşta uykuya geçilmesin.
    var uyanikTut: Bool {
        get {
            access(keyPath: \.uyanikTut)
            return depo.object(forKey: Anahtar.uyanikTut) as? Bool ?? false
        }
        set { withMutation(keyPath: \.uyanikTut) { depo.set(newValue, forKey: Anahtar.uyanikTut) } }
    }

    /// Karşılama penceresi zorunlular tamamken kapatıldı; açılışta kendiliğinden bir daha açılmaz.
    var kurulumTamamlandi: Bool {
        get {
            access(keyPath: \.kurulumTamamlandi)
            return depo.bool(forKey: Anahtar.kurulumTamamlandi)
        }
        set { withMutation(keyPath: \.kurulumTamamlandi) { depo.set(newValue, forKey: Anahtar.kurulumTamamlandi) } }
    }

    /// Kapalıyken GitHub'a hiç istek gitmez.
    var surumDenetimi: Bool {
        get {
            access(keyPath: \.surumDenetimi)
            return depo.object(forKey: Anahtar.surumDenetimi) as? Bool ?? true
        }
        set { withMutation(keyPath: \.surumDenetimi) { depo.set(newValue, forKey: Anahtar.surumDenetimi) } }
    }

    /// Sonucu ne olursa olsun, son istek ne zaman yollandı.
    var sonSurumDenetimi: Date? {
        get { depo.object(forKey: Anahtar.sonSurumDenetimi) as? Date }
        set { depo.set(newValue, forKey: Anahtar.sonSurumDenetimi) }
    }

    /// GitHub'dan son okunan yayın. Saklanır, çünkü bir sonraki yanıt yalnızca "değişmedi" olabilir.
    var sonYayin: KayitliYayin? {
        get {
            access(keyPath: \.sonYayin)
            return depo.dictionary(forKey: Anahtar.sonYayin).flatMap(KayitliYayin.init(depodaki:))
        }
        set { withMutation(keyPath: \.sonYayin) { depo.set(newValue?.depodaki, forKey: Anahtar.sonYayin) } }
    }

    /// Panelde "Sonra" denen sürüm.
    var gizlenenSurum: String? {
        get {
            access(keyPath: \.gizlenenSurum)
            return depo.string(forKey: Anahtar.gizlenenSurum)
        }
        set { withMutation(keyPath: \.gizlenenSurum) { depo.set(newValue, forKey: Anahtar.gizlenenSurum) } }
    }

    /// Kullanıcının bu cihaz için yazdığı ad; yazmadıysa `nil`.
    func kullaniciAdi(cihazID: String) -> String? {
        kullaniciAdlari[cihazID]
    }

    /// `nil`, bu Mac'teki ada geri döner.
    func kullaniciAdiniYaz(_ ad: KullaniciAdi?, cihazID: String) {
        kullaniciAdlari[cihazID] = ad?.metin
    }

    private var kullaniciAdlari: [String: String] {
        get {
            access(keyPath: \.kullaniciAdlari)
            return depo.dictionary(forKey: Anahtar.kullaniciAdlari) as? [String: String] ?? [:]
        }
        set { withMutation(keyPath: \.kullaniciAdlari) { depo.set(newValue, forKey: Anahtar.kullaniciAdlari) } }
    }
}
