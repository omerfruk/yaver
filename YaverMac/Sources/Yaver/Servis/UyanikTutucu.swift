import Observation

/// Ayar açıkken, uzaktan erişim açık ve Mac prizdeyken sistemin boşta uyumasını engeller.
@MainActor
final class UyanikTutucu {
    /// `pmset -g assertions` çıktısında görünen ad. O araç adı eski bir kodlamayla yazar;
    /// içinde "ş" ya da "ı" olan ad boş görünür, bu yüzden Türkçe karakter kullanılmaz.
    nonisolated static let beyanAdi = "Yaver: uzaktan erisim acik"

    private let durum: UygulamaDurumu
    private let ayarlar: Ayarlar
    private let guc: any GucSistemi
    private var beyan: UInt32?
    private var kapandi = false

    init(durum: UygulamaDurumu, ayarlar: Ayarlar, guc: any GucSistemi = MacGucu()) {
        self.durum = durum
        self.ayarlar = ayarlar
        self.guc = guc
    }

    nonisolated static func tutulmali(ayar: Bool, asama: ErisimAsamasi, prizde: Bool) -> Bool {
        ayar && asama == .acik && prizde
    }

    func basla() {
        guc.izle { [weak self] in self?.uygula() }
        izle()
    }

    /// Uygulama çıkarken çağrılır; sonra gelen değişiklikler yeni beyan aldırmaz.
    func kapat() {
        kapandi = true
        uygula()
    }

    /// Ayarı ve erişimi izler. Güç bildirimi buradan geçmez, yoksa her bildirim yeni bir
    /// izleme bırakırdı.
    private func izle() {
        withObservationTracking { uygula() } onChange: { [weak self] in
            // Değer bu çağrıdan sonra yerine oturur.
            Task { @MainActor in self?.izle() }
        }
    }

    private func uygula() {
        // Servis kapanınca erişim de kapanmıştır; eski durum yeni servis gelene dek geçersizdir.
        let asama = durum.servisHazir ? durum.erisim.asama : .kapali
        let tut = Self.tutulmali(ayar: ayarlar.uyanikTut, asama: asama, prizde: guc.prizde) && !kapandi
        if tut, beyan == nil {
            beyan = guc.beyanAl(Self.beyanAdi)
        } else if !tut, let kimlik = beyan {
            beyan = nil
            guc.beyanBirak(kimlik)
        }
    }
}
