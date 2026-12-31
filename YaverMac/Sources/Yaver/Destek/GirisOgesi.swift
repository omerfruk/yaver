import Foundation
import ServiceManagement

enum GirisOgesiDurumu: Equatable, Sendable {
    case kapali, acik
    /// Kayıtlı ama Sistem Ayarları'nda kapatılmış ya da onay bekliyor.
    case onayGerekli

    init(_ durum: SMAppService.Status) {
        switch durum {
        case .enabled: self = .acik
        case .requiresApproval: self = .onayGerekli
        // Hiç kaydedilmemiş uygulama için sistem bunu da döner; hata değildir.
        case .notFound, .notRegistered: self = .kapali
        @unknown default: self = .kapali
        }
    }
}

/// Uygulamanın oturum açılınca başlaması. Testler kullanıcının Mac'ine öğe eklemesin diye
/// protokolün arkasındadır.
@MainActor
protocol GirisOgesi {
    var durum: GirisOgesiDurumu { get }
    var uygulamalarKlasorunde: Bool { get }
    func kaydet() throws
    func kaldir() throws
    func sistemAyariniAc()
}

struct MacGirisOgesi: GirisOgesi {
    var durum: GirisOgesiDurumu { GirisOgesiDurumu(SMAppService.mainApp.status) }

    var uygulamalarKlasorunde: Bool {
        let klasorler = FileManager.default.urls(for: .applicationDirectory, in: [.localDomainMask, .userDomainMask])
        return klasorler.contains { Bundle.main.bundleURL.path.hasPrefix($0.path + "/") }
    }

    func kaydet() throws { try SMAppService.mainApp.register() }
    func kaldir() throws { try SMAppService.mainApp.unregister() }
    func sistemAyariniAc() { SMAppService.openSystemSettingsLoginItems() }
}
