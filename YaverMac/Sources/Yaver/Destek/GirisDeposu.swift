import Foundation
import Security

/// Uzak ekrana girişte kullanılan Mac hesabı.
struct EkranGirisi: Equatable, Sendable {
    let kullanici: String
    /// Parolanın UTF-8 baytları. Servisle arasında base64 olarak gider gelir; metne çevrilmez.
    let parola: Data
}

/// Uzak ekran giriş bilgisinin durduğu yer. Testler gerçek Anahtar Zinciri'ne dokunmasın diye
/// protokolün arkasındadır.
///
/// Yöntemler arka plandaki bir kuyruktan çağrılır: Anahtar Zinciri kullanıcıya izin sorarsa
/// yanıt gelene dek döner, arayüz bu sürede donmamalıdır.
protocol GirisDeposu: Sendable {
    /// Kayıtlı kullanıcı adı. Parolayı okumaz; Ayarlar'da göstermek için.
    func kullanici() -> String?
    func oku() -> EkranGirisi?
    /// Öncekinin yerine yazar. Yazılamadıysa `false`.
    func yaz(_ giris: EkranGirisi) -> Bool
    /// Kayıt zaten yoksa da `true`.
    func sil() -> Bool
}

/// Hiçbir şey saklamayan depo. `ServisYoneticisi` verilmezse bunu kullanır: gerçek Anahtar
/// Zinciri'ne yalnızca uygulamanın kendisi, bilerek bağlanır; bir test yanlışlıkla dokunamaz.
struct KayitsizGirisDeposu: GirisDeposu {
    func kullanici() -> String? { nil }
    func oku() -> EkranGirisi? { nil }
    func yaz(_ giris: EkranGirisi) -> Bool { false }
    func sil() -> Bool { true }
}

/// macOS Anahtar Zinciri'ndeki tek kayıt: hizmet adı sabit, hesap kullanıcı adıdır.
///
/// Kayıt yalnızca bu Mac'te durur: iCloud Anahtar Zinciri'yle eşitlenmez ve Mac'in kilidi
/// açıkken okunur. Komut satırındaki `security` aracı kullanılmaz; parola süreç listesinde
/// görünürdü.
struct AnahtarZinciri: GirisDeposu {
    static let hizmet = "com.omerfruk.yaver.uzak-ekran"

    private var sorgu: [CFString: Any] {
        [kSecClass: kSecClassGenericPassword, kSecAttrService: Self.hizmet, kSecAttrSynchronizable: false]
    }

    func kullanici() -> String? {
        bul(veriyle: false).flatMap { $0[kSecAttrAccount] as? String }
    }

    func oku() -> EkranGirisi? {
        guard let kayit = bul(veriyle: true), let kullanici = kayit[kSecAttrAccount] as? String,
              let parola = kayit[kSecValueData] as? Data, !kullanici.isEmpty, !parola.isEmpty
        else { return nil }
        return EkranGirisi(kullanici: kullanici, parola: parola)
    }

    func yaz(_ giris: EkranGirisi) -> Bool {
        // Hesap adı değişmiş olabilir; eskisi kalırsa hangisinin okunacağı belirsizleşir.
        guard sil() else { return false }
        var kayit = sorgu
        kayit[kSecAttrAccount] = giris.kullanici
        kayit[kSecValueData] = giris.parola
        kayit[kSecAttrLabel] = "Yaver: uzak ekran girişi"
        kayit[kSecAttrAccessible] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        let sonuc = SecItemAdd(kayit as CFDictionary, nil)
        if sonuc != errSecSuccess { Kayit.uygulama.error("Giriş bilgisi saklanamadı: \(sonuc)") }
        return sonuc == errSecSuccess
    }

    func sil() -> Bool {
        let sonuc = SecItemDelete(sorgu as CFDictionary)
        if sonuc != errSecSuccess, sonuc != errSecItemNotFound { Kayit.uygulama.error("Giriş bilgisi silinemedi: \(sonuc)") }
        return sonuc == errSecSuccess || sonuc == errSecItemNotFound
    }

    private func bul(veriyle: Bool) -> [CFString: Any]? {
        var arama = sorgu
        arama[kSecMatchLimit] = kSecMatchLimitOne
        arama[kSecReturnAttributes] = true
        if veriyle { arama[kSecReturnData] = true }
        var bulunan: CFTypeRef?
        let sonuc = SecItemCopyMatching(arama as CFDictionary, &bulunan)
        if sonuc != errSecSuccess, sonuc != errSecItemNotFound { Kayit.uygulama.error("Giriş bilgisi okunamadı: \(sonuc)") }
        return bulunan as? [CFString: Any]
    }
}

/// Ayarlar'daki satırın metinleri. Görünümden ayrı durur ki sınanabilsin.
enum EkranGirisMetni {
    static func durum(_ kullanici: String?) -> String {
        kullanici.map { "Kayıtlı (\($0))" } ?? "Kayıtlı değil"
    }

    static func aciklama(_ kullanici: String?) -> String {
        kullanici == nil
            ? "Telefonda uzak ekrana girerken “Bu Mac’te hatırla” açıksa parolan bu Mac’in Anahtar Zinciri’nde saklanır ve bir daha sorulmaz."
            : "Telefonun uzak ekrana parola yazmadan girer. Parola yalnızca bu Mac’in Anahtar Zinciri’nde durur, telefona gitmez."
    }
}
