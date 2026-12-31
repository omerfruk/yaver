import SystemConfiguration

enum BuMac {
    /// Sistem Ayarları > Genel > Hakkında'daki ad. `Host.current().localizedName` aynı
    /// adı verir ama ağ adlarını da çözmeye kalkıp arayüzü bekletebilir.
    static var ad: String {
        let ad = SCDynamicStoreCopyComputerName(nil, nil) as String?
        return ad.flatMap { $0.isEmpty ? nil : $0 } ?? "Bu Mac"
    }

    /// Model kodu: "Mac16,1".
    static let model: String? = {
        var boy = 0
        guard sysctlbyname("hw.model", nil, &boy, nil, 0) == 0, boy > 1 else { return nil }
        var metin = [UInt8](repeating: 0, count: boy)
        guard sysctlbyname("hw.model", &metin, &boy, nil, 0) == 0 else { return nil }
        return String(decoding: metin.prefix { $0 != 0 }, as: UTF8.self)
    }()

    /// Sistemin model için verdiği tür adından ("com.apple.macbookpro-14-2024"); söylemiyorsa `nil`.
    static func cizim(turAdi: String?) -> CihazCizimi? {
        guard let turAdi else { return nil }
        if turAdi.contains("macbook") { return .dizustu }
        if turAdi.contains("macmini") { return .mini }
        if turAdi.contains("macstudio") || turAdi.contains("macpro") { return .studyo }
        return turAdi.contains("imac") ? .masaustu : nil
    }
}
