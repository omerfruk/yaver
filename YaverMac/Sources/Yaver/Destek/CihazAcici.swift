import Foundation

/// Cihaz ve oturum düğmelerinin yaptığı iş. Açılacak her adres ve betik burada, denetlenmiş
/// adlardan kurulur; olmazsa nedeni satırın altında gösterilir.
@MainActor
final class CihazAcici {
    static let windowsUygulamasi = URL(string: "https://apps.apple.com/app/windows-app/id1295203466")!
    static let tailscaleIndirme = URL(string: "https://tailscale.com/download")!
    private static let yansitmaKimligi = "com.apple.ScreenContinuity"
    /// Tailscale'in kendi sitesinden ve App Store'dan inen sürümlerinin kimliği ayrıdır.
    private static let tailscaleKimlikleri = ["io.tailscale.ipn.macsys", "io.tailscale.ipn.macos"]

    let ayarlar: Ayarlar
    private let durum: UygulamaDurumu
    private let sistem: any Sistem
    private let kapatici: PanelKapatici
    private let macKullanicisi: String
    private let kayitlar: KayitAktarimi
    private let servisYolu: URL?
    /// Orca'dan yanıtı beklenen satır; o Mac'te açıldıysa terminali burada gösterilir.
    private var gosterilen: AjanSatiri?

    init(
        durum: UygulamaDurumu, sistem: any Sistem = MacSistemi(), ayarlar: Ayarlar = Ayarlar(),
        kapatici: PanelKapatici = PanelKapatici(), macKullanicisi: String = NSUserName(),
        kayitlar: KayitAktarimi = KayitAktarimi(), servisYolu: URL? = ServisYolu.bul()
    ) {
        self.durum = durum
        self.sistem = sistem
        self.ayarlar = ayarlar
        self.kapatici = kapatici
        self.macKullanicisi = macKullanicisi
        self.kayitlar = kayitlar
        self.servisYolu = servisYolu
    }

    func eskiBetikleriTemizle() { sistem.eskiBetikleriTemizle() }

    // MARK: Cihazlar

    /// iPhone Yansıtma macOS 15 ile geldi; uygulama açıkken kurulup kalkmaz.
    private lazy var yansitmaYolu = sistem.uygulamaYolu(paketKimligi: Self.yansitmaKimligi)

    /// Cihazın bu Mac'te gerçekten sunulan eylemleri.
    func eylemler(_ cihaz: TailnetCihazi) -> [CihazEylemi] {
        cihaz.eylemler.filter { $0 != .yansitma || yansitmaYolu != nil }
    }

    func yap(_ eylem: CihazEylemi, _ cihaz: TailnetCihazi) async {
        // Düğme görünürken cihaz kapanmış olabilir.
        guard cihaz.acik, eylemler(cihaz).contains(eylem) else { return }
        durum.cihazEki = nil
        if eylem == .yansitma { return await yansitmayiAc(cihaz) }
        guard let makine = AnaMakineAdi(cihaz.dnsAdi) else {
            uyar(cihaz, "“\(cihaz.ad)” için geçerli bir adres yok", "Tailscale’in DNS ayarlarında MagicDNS’i aç.")
            return
        }
        switch eylem {
        case .ekran: await ekraniAc(cihaz, makine)
        case .terminal: await terminaliAc(cihaz, makine)
        case .uzakMasaustu: await uzakMasaustunuAc(cihaz, makine)
        case .yansitma: break
        }
    }

    /// Ekran Paylaşma, adreste hesap adı yoksa parolası kayıtlı olsa bile girişi, tür yoksa "Standart
    /// mı, Yüksek Performans mı" diye sorar. Türün yazılışı onun `.vncloc` dosyalarındakidir. Standart
    /// seçilir: her ağda çalışır, uzaktaki Mac'in ekran düzenini değiştirmez.
    nonisolated static func ekranAdresi(_ makine: AnaMakineAdi, kullanici: KullaniciAdi?) -> URL? {
        let hesap = kullanici.map { "\($0.metin)@" } ?? ""
        return URL(string: "vnc://\(hesap)\(makine.metin)?quality=adaptive&numVirtualDisplays=0")
    }

    /// Windows App'in belgelenen adres biçimi iki noktayı kaçırmadan ister. `URL(string:)`
    /// sonrasını kapı numarası sanıp reddeder, CoreFoundation olduğu gibi alır.
    nonisolated static func uzakMasaustuAdresi(_ makine: AnaMakineAdi) -> URL? {
        let baytlar = Array("rdp://full%20address=s:\(makine.metin)".utf8)
        return CFURLCreateWithBytes(nil, baytlar, baytlar.count, CFStringBuiltInEncodings.UTF8.rawValue, nil) as URL?
    }

    private func ekraniAc(_ cihaz: TailnetCihazi, _ makine: AnaMakineAdi) async {
        // Hesap, panel kapandıktan sonra aranır: Anahtar Zinciri'nin ilk yanıtı yarım saniyeyi bulur.
        let acildi = await disariCik(.ekran) {
            guard let adres = Self.ekranAdresi(makine, kullanici: await ekranKullanicisi(cihaz, makine)) else { return false }
            return await sistem.ac(adres)
        }
        if !acildi { uyar(cihaz, "Ekran Paylaşma açılamadı", "Yeniden dene.") }
    }

    /// Parolası kayıtlı hesap öne geçer: uzaktaki Mac'te ad başka olabilir ve kaydı olmayan adla
    /// Ekran Paylaşma yine parola sorar.
    private func ekranKullanicisi(_ cihaz: TailnetCihazi, _ makine: AnaMakineAdi) async -> KullaniciAdi? {
        let kayitlilar = await sistem.ekranHesaplari(makine.metin).compactMap(KullaniciAdi.init)
        let ad = KullaniciAdi(kullaniciAdi(cihaz))
        if let ad, kayitlilar.contains(ad) { return ad }
        return kayitlilar.first ?? ad
    }

    private func uzakMasaustunuAc(_ cihaz: TailnetCihazi, _ makine: AnaMakineAdi) async {
        guard let adres = Self.uzakMasaustuAdresi(makine), sistem.acacakUygulama(adres) != nil else {
            uyar(
                cihaz, "Windows App gerekiyor",
                "Windows bilgisayarların ekranı Microsoft’un ücretsiz uygulamasıyla açılır.",
                CihazUyarisi.Dugme(metin: "App Store’da Göster", adres: Self.windowsUygulamasi))
            return
        }
        if await !disariCik(.uzakMasaustu, { await sistem.ac(adres) }) { uyar(cihaz, "Windows App açılamadı", "Yeniden dene.") }
    }

    private func yansitmayiAc(_ cihaz: TailnetCihazi) async {
        guard let yansitmaYolu, await disariCik(.yansitma, { await sistem.ac(yansitmaYolu) }) else {
            uyar(cihaz, "iPhone Yansıtma açılamadı", "Yeniden dene.")
            return
        }
    }

    /// - Parameter oturum: Uzaktaki var olan tmux oturumu; yoksa Yaver'in kendi oturumu açılır.
    private func terminaliAc(_ cihaz: TailnetCihazi, _ makine: AnaMakineAdi, oturum: OturumAdi? = nil) async {
        let ad = kullaniciAdi(cihaz)
        guard let kullanici = KullaniciAdi(ad) else {
            durum.cihazEki = .kullaniciAdi(
                cihazID: cihaz.id, hata: "“\(ad)” terminalde kullanılamıyor. Bu cihazdaki kullanıcı adını yaz.")
            return
        }
        if let uyari = await terminaldeAc(TerminalBetigi.icerik(kullanici: kullanici, makine: makine, oturum: oturum), .terminal) {
            durum.cihazEki = .uyari(cihazID: cihaz.id, uyari)
        }
    }

    // MARK: Ajanlar

    /// Terminaldeki ajan kendi oturumunda, Orca'daki Orca'da açılır. Yaver ajanla konuşmaz.
    /// - Parameter goster: Servisten Orca'yı ajana geçirmesini ister; yanıtı `ajanGosterildi`'ye gelir.
    func ajaniAc(_ satir: AjanSatiri, goster: (AjanSatiri) -> Void) async {
        durum.ajanUyarisi = nil
        gosterilen = nil
        if satir.ajan.yer == .pencere, let pencere = satir.terminalde { return await pencereyiAc(satir, pencere) }
        guard case .terminal(let oturum) = satir.ajan.yer else {
            gosterilen = satir
            return goster(satir)
        }
        if satir.buradaMi { return await oturumuAc(oturum.metin) }
        guard let cihaz = cihaz(satir.cihazID), let makine = AnaMakineAdi(cihaz.dnsAdi) else { return }
        await terminaliAc(cihaz, makine, oturum: oturum)
    }

    /// Öbür Mac'te başka bir uygulamada açık duran terminali bu Mac'in terminalinde gösterir.
    private func pencereyiAc(_ satir: AjanSatiri, _ pencere: PencereKimligi) async {
        guard let cihaz = cihaz(satir.cihazID), let makine = AnaMakineAdi(cihaz.dnsAdi), let servisYolu else { return }
        if let uyari = await terminaldeAc(TerminalBetigi.icerik(servis: servisYolu, makine: makine, pencere: pencere), .terminal) {
            durum.ajanUyarisi = AjanUyarisi(satirID: satir.id, uyari: uyari)
        }
    }

    /// Orca ajana geçti. Bu Mac'in Orca'sıysa önümüzdedir; başka bir Mac'inkiyse terminali, o da olmazsa
    /// ekranı açılır.
    /// - Parameter cihazID: Ajanın çalıştığı değil, Orca'nın onu gösterdiği Mac.
    func ajanGosterildi(_ cihazID: String) async {
        let satir = gosterilen
        gosterilen = nil
        guard cihazID != AjanSatiri.buMac else { return kapatici.komutVerildi(.ajan) }
        if let satir, satir.cihazID == cihazID, let pencere = satir.terminalde { return await pencereyiAc(satir, pencere) }
        if let cihaz = cihaz(cihazID) { await yap(.ekran, cihaz) }
    }

    private func cihaz(_ id: String) -> TailnetCihazi? { durum.cihazListesi.cihazlar?.first { $0.id == id } }

    // MARK: Bu Mac'in oturumları

    /// Ad servisten metin olarak gelebilir; denetlenmeden betiğe girmez.
    func oturumuAc(_ ad: String) async {
        durum.oturumEki = nil
        guard let oturum = OturumAdi(ad) else {
            durum.oturumEki = .uyari(CihazUyarisi(baslik: "Oturum açılamadı", aciklama: "Adı terminalde kullanılamıyor."))
            return
        }
        guard let tmux = TmuxYolu(durum.oturumListesi.tmuxYolu ?? "", calistirilabilir: sistem.calistirilabilir) else {
            Kayit.uygulama.error("Servisin bildirdiği tmux yolu kullanılamıyor")
            durum.oturumEki = .uyari(CihazUyarisi(
                baslik: "tmux bulunamadı", aciklama: "Kaldırılmış ya da taşınmış olabilir. Yaver’den çıkıp yeniden aç."))
            return
        }
        if let uyari = await terminaldeAc(TerminalBetigi.icerik(tmux: tmux, oturum: oturum), .oturum) {
            durum.oturumEki = .uyari(uyari)
        }
    }

    // MARK: Terminal uygulaması

    func kurulu(_ uygulama: TerminalUygulamasi) -> Bool { terminalinYolu(uygulama) != nil }

    func terminalinYolu(_ uygulama: TerminalUygulamasi) -> URL? {
        sistem.uygulamaYolu(paketKimligi: uygulama.paketKimligi)
    }

    /// Betiklerin gerçekten açılacağı uygulama. Seçili olan silinmiş olabilir; Terminal her
    /// Mac'te vardır.
    var kullanilanTerminal: TerminalUygulamasi {
        kurulu(ayarlar.terminalUygulamasi) ? ayarlar.terminalUygulamasi : .terminal
    }

    /// - Returns: Açılamadıysa nedeni.
    private func terminaldeAc(_ icerik: String, _ komut: PanelKomutu) async -> CihazUyarisi? {
        guard let uygulama = terminalinYolu(kullanilanTerminal) else {
            return CihazUyarisi(baslik: "Terminal uygulaması bulunamadı")
        }
        let betik: URL
        do {
            betik = try sistem.betikYaz(icerik)
        } catch {
            Kayit.uygulama.error("Terminal betiği yazılamadı: \(error)")
            return CihazUyarisi(
                baslik: "Terminal açılamadı", aciklama: "Geçici dosya yazılamadı. Diskte yer olduğundan emin ol.")
        }
        return await disariCik(komut, { await sistem.ac(betik, uygulama: uygulama) })
            ? nil : CihazUyarisi(baslik: "Terminal açılamadı", aciklama: "Yeniden dene.")
    }

    private func uyar(
        _ cihaz: TailnetCihazi, _ baslik: String, _ aciklama: String? = nil, _ dugme: CihazUyarisi.Dugme? = nil
    ) {
        durum.cihazEki = .uyari(cihazID: cihaz.id, CihazUyarisi(baslik: baslik, aciklama: aciklama, dugme: dugme))
    }

    // MARK: Kullanıcı adı

    /// Uzaktaki hesabın adı: cihaz için yazılmış olan, yoksa bu Mac'teki.
    func kullaniciAdi(_ cihaz: TailnetCihazi) -> String {
        ayarlar.kullaniciAdi(cihazID: cihaz.id) ?? macKullanicisi
    }

    var varsayilanKullaniciAdi: String { macKullanicisi }

    /// Boş metin bu Mac'teki ada döner. Geçersiz ad saklanmaz, alan açık kalır.
    func kullaniciAdiniKaydet(_ metin: String, _ cihaz: TailnetCihazi) {
        let ad = metin.trimmingCharacters(in: .whitespacesAndNewlines)
        if ad.isEmpty {
            ayarlar.kullaniciAdiniYaz(nil, cihazID: cihaz.id)
        } else if let gecerli = KullaniciAdi(ad) {
            ayarlar.kullaniciAdiniYaz(gecerli, cihazID: cihaz.id)
        } else {
            durum.cihazEki = .kullaniciAdi(
                cihazID: cihaz.id,
                hata: "Küçük harf (a–z) ya da alt çizgiyle başlar; harf, rakam, nokta, tire ve alt çizgi içerir. En çok 32 karakter.")
            return
        }
        durum.cihazEki = nil
    }

    // MARK: Tailscale ve tarayıcı

    var tailscaleKurulu: Bool { tailscaleYolu != nil }

    func tailscaleiAc() async {
        await disariCik(.tailscale) { await sistem.ac(tailscaleYolu ?? Self.tailscaleIndirme) }
    }

    func onaySayfasiniAc(_ adres: URL) async {
        if await disariCik(.onaySayfasi, { await sistem.ac(adres) }) { durum.onaySayfasiAcildi() }
    }

    /// Yalnızca ayarın ya da sayfanın yerini açar; ayarı kullanıcı değiştirir.
    func yap(_ eylem: KurulumEylemi) async {
        switch eylem.tur {
        case .tailscaleAc:
            await tailscaleiAc()
        case .adres(let adres):
            let acildi = await sistem.ac(adres)
            // Ayar sayfalarının adresleri belgelenmemiş, sürümle değişebilir.
            if !acildi, adres.scheme == KurulumEylemi.sistemAyarlari.scheme {
                _ = await sistem.ac(KurulumEylemi.sistemAyarlari)
            }
        }
    }

    /// Lisans metnini gösterir. Uzantısının varsayılan uygulaması sorulmaz: `.md` ya bir geliştirme
    /// aracına gider ya da hiç açılmaz. TextEdit her Mac'te vardır.
    func metniGoster(_ dosya: URL) async {
        guard let uygulama = sistem.uygulamaYolu(paketKimligi: "com.apple.TextEdit") else {
            _ = await sistem.ac(dosya)
            return
        }
        _ = await sistem.ac(dosya, uygulama: uygulama)
    }

    /// Kayıtları kullanıcının seçtiği yere tek dosya olarak yazar ve göndermesi kolay olsun diye Finder'da gösterir.
    /// - Returns: Satırda yazacak sonuç; kullanıcı vazgeçtiyse `nil`.
    func kayitlariKaydet(simdi: Date = .now) async -> String? {
        guard let yer = await sistem.kaydedilecekYer(KayitAktarimi.dosyaAdi(simdi)) else { return nil }
        let ozet = durum.kayitOzeti(simdi: simdi), kayitlar = kayitlar
        var bilinen = KayitGizleyici.Bilinen(macAdi: durum.macAdi, kullanici: macKullanicisi)
        bilinen.cihazlar = (durum.cihazListesi.cihazlar ?? []).map { ($0.ad, $0.id) } + durum.bagliListesi.map { ($0.ad, $0.id) }
        do {
            // Bir haftanın kaydı megabaytları bulabilir; pencere o sırada donmasın.
            try await Task.detached { [bilinen] in
                try Data(kayitlar.metin(ozet: ozet, gizlenecek: bilinen).utf8).write(to: yer, options: .atomic)
            }.value
        } catch {
            Kayit.uygulama.error("Kayıtlar kaydedilemedi: \(error)")
            return "Kaydedilemedi. Başka bir klasör seçip yeniden dene."
        }
        sistem.finderdaGoster(yer)
        return "Kaydedildi. Göndermeden önce açıp bakabilirsin."
    }

    func ac(_ adres: URL) async {
        await disariCik(.sayfa) { await sistem.ac(adres) }
    }

    /// Panelden başka uygulamaya giden her iş buradan geçer. Denetimler bitmiştir; panel, uygulamanın
    /// açılması beklenmeden kapanır, çünkü ilk açılış saniyeler sürebilir.
    /// - Returns: Açıldı mı.
    @discardableResult private func disariCik(_ komut: PanelKomutu, _ ac: () async -> Bool) async -> Bool {
        kapatici.komutVerildi(komut)
        return await ac()
    }

    private var tailscaleYolu: URL? {
        Self.tailscaleKimlikleri.lazy.compactMap { self.sistem.uygulamaYolu(paketKimligi: $0) }.first
    }
}
