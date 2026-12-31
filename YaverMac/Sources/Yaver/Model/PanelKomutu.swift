/// Panelden verilen komutlar ve panelin onlardan sonra durup durmayacağı.
///
/// Sistemin kendi menü çubuğu panelleri gibi: komut başka bir pencereye götürüyorsa panel onun
/// önünden çekilir, işi panelin içinde bitiyorsa yerinde kalır.
enum PanelKomutu: CaseIterable {
    // Yaver'in ana penceresi, istenen sayfasında
    case pencere, ayarlar, kurulum
    // Başka uygulama. `oturum` yeni açılanı da kapsar, `ajan` Orca'ya, `sayfa` tarayıcıya ya da App Store'a gider.
    case ekran, terminal, uzakMasaustu, yansitma, oturum, ajan, tailscale, onaySayfasi, sayfa
    // Panelin içi; güncellemenin aşaması da satırında yazar
    case vazgec, geri, erisim, baglantiyiKes, kullaniciAdi, cihazinAjanlari, tumOturumlar, adVer, bitir, surumuErtele, guncelle

    var paneliKapatir: Bool {
        switch self {
        case .pencere, .ayarlar, .kurulum: true
        case .ekran, .terminal, .uzakMasaustu, .yansitma, .oturum, .ajan, .tailscale, .onaySayfasi, .sayfa: true
        case .vazgec, .geri, .erisim, .baglantiyiKes, .kullaniciAdi, .cihazinAjanlari, .tumOturumlar, .adVer, .bitir, .surumuErtele, .guncelle: false
        }
    }
}

/// Paneli komuttan sonra kapatan tek yer. Dışarı götüren iki kapı ona haber verir: Yaver'in
/// ana penceresi `AnaGorunum`'dan, başka uygulamalar `CihazAcici`'dan açılır. Düğmeler bilmez.
@MainActor
final class PanelKapatici {
    /// Panel ekrana gelince bağlanır.
    var kapat: () -> Void = {}

    func komutVerildi(_ komut: PanelKomutu) {
        if komut.paneliKapatir { kapat() }
    }
}
