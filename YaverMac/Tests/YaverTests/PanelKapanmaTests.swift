import AppKit
import SwiftUI
import Testing
@testable import Yaver

/// Panelin hangi komuttan sonra kapandığı. Tablodaki her komut, paneldeki gerçek düğmesine basılarak
/// denenir; kapanma sayılır, pencere yoktur.
@MainActor
struct PanelKapanmaTests {
    private final class Sayac { var kapanma = 0, sayfalar: [PencereSayfasi] = [] }

    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let ayarlar = Ayarlar(depo: BellekDeposu())
    private let sistem = SahteSistem(
        kurulular: ["com.apple.Terminal", "com.apple.ScreenContinuity"], acilabilenler: ["vnc", "rdp"])
    private let kapatici = PanelKapatici()
    private let sayac = Sayac()
    private let acici: CihazAcici
    private let servis: ServisYoneticisi
    private let surumDenetimi: SurumDenetimi

    init() {
        _ = NSApplication.shared
        acici = CihazAcici(durum: durum, sistem: sistem, ayarlar: ayarlar, kapatici: kapatici, macKullanicisi: "ornek")
        servis = ServisYoneticisi(durum: durum)
        surumDenetimi = .ornek(
            "0.3.0", ayarlar: ayarlar, kaynak: SahteSurumKaynagi(SahteSurumKaynagi.yayin("0.3.0")),
            kurucu: SahteKurucu(hata: GuncellemeHatasi(mesaj: "Kurulamadı.")))
        servis.oturumAcildi = { [acici] ad in Task { await acici.oturumuAc(ad) } }
        servis.ajanGosterildi = { [acici] cihazID in Task { await acici.ajanGosterildi(cihazID) } }
        // Gerçek panel kapanınca da model böyle temizlenir.
        kapatici.kapat = { [sayac, durum] in
            sayac.kapanma += 1
            durum.panelKapandi()
        }
    }

    private func panel() -> NSView {
        let kok = NSHostingView(rootView: AnaGorunum(
            durum: durum, servis: servis, acici: acici, surumDenetimi: surumDenetimi, kapatici: kapatici,
            pencereAc: { [sayac] in sayac.sayfalar.append($0) }))
        Cizim.yerlestir(kok)
        return kok
    }

    private func acik(_ asama: ErisimAsamasi = .acik, bagli: Int = 0) {
        durum.isle(.durum(ErisimDurumu(
            erisim: true, asama: asama, adres: "https://ornek-mac.tail1234.ts.net:7443",
            serveOnayAdresi: asama == .onayGerekli ? "https://login.tailscale.com/f/serve" : nil, bagliSayisi: bagli)))
    }

    private static let mac = TailnetCihazi(id: "m", ad: "ev-mini", dnsAdi: "ev-mini.tail1234.ts.net", tur: .mac, acik: true)
    private static let windows = TailnetCihazi(id: "w", ad: "ofis-pc", dnsAdi: "ofis-pc.tail1234.ts.net", tur: .windows, acik: true)
    private static let telefon = TailnetCihazi(id: "t", ad: "ornek-iphone", tur: .iOS, acik: true)

    private func oturumlar(_ sayi: Int) {
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: (0..<sayi).map {
            Oturum(ad: OturumAdi("oturum-\($0)")!, olusturma: .now - 30, bizim: true)
        })))
    }

    /// Düğmeye basar ve komutun başlattığı işi bekler.
    private func bas(_ komut: PanelKomutu, _ etiket: String, _ ogeler: [Cizim.Oge], sonra: () -> Void = {}) async throws {
        let once = sayac.kapanma
        try #require(ogeler.first { $0.etiket.hasPrefix(etiket) }, "\(etiket) yok: \(ogeler.map(\.etiket))").bas()
        sonra()
        for _ in 0..<50 { await Task.yield() }
        #expect(sayac.kapanma - once == (komut.paneliKapatir ? 1 : 0), "\(etiket)")
    }

    @Test func disariGoturenKomutPaneliKapatir() async throws {
        acik()
        durum.isle(.cihazlar([Self.mac, Self.windows, Self.telefon]))
        oturumlar(2)
        let ana = Cizim.ogeler(panel())
        try await bas(.ayarlar, "Ayarlar…", ana)
        try await bas(.pencere, "Yaver’i Aç", ana)
        #expect(sayac.sayfalar == [.ayarlar, .cihazlar])
        #expect(sistem.isler.isEmpty)
        try await bas(.ekran, "ev-mini, ekranı aç", ana)
        try await bas(.terminal, "ev-mini, terminali aç", ana)
        try await bas(.uzakMasaustu, "ofis-pc, uzak", ana)
        try await bas(.yansitma, "ornek-iphone, iPhone Yansıtma’yı aç", ana)
        try await bas(.oturum, "oturum-0, Arka", ana)
        #expect(sistem.isler.count == 5, "her biri gerçekten bir şey açtı")
        // Yeni oturumun terminali ancak servis hazır deyince açılır; panel o zamana dek bekler.
        try await bas(.adVer, "Yeni Oturum", ana)
        #expect(durum.acilanOturum != nil)
        servis.oturumAcildi("yeni")
        for _ in 0..<50 { await Task.yield() }
        #expect(sayac.kapanma == 8)
        // Orca öne gelene dek panel durur: geçemezse nedeni satırda yazar.
        durum.isle(.ajanlar([MacAjanlari(buMac: true, ajanlar: [Ajan(id: "a", baslik: "Testler")])]))
        try #require(Cizim.ogeler(panel()).first { $0.etiket.hasPrefix("Testler, Çalışıyor") }).bas()
        for _ in 0..<50 { await Task.yield() }
        #expect(durum.gosterilenAjan != nil && sayac.kapanma == 8)
        servis.ajanGosterildi(AjanSatiri.buMac)
        for _ in 0..<50 { await Task.yield() }
        #expect(PanelKomutu.ajan.paneliKapatir && sayac.kapanma == 9)

        durum.isle(.hata(mesaj: "Tailscale kapalı.", istek: "cihazlariIste"))
        try await bas(.tailscale, "Tailscale’i İndir", Cizim.ogeler(panel()))
        acik(.onayGerekli)
        durum.isle(.kurulum(KurulumOrnegi.kapali.maddeler))
        let onay = Cizim.ogeler(panel())
        try await bas(.onaySayfasi, "Onay Sayfasını Aç", onay)
        try await bas(.kurulum, "Kurulumu tamamla", onay)
        #expect(sayac.sayfalar.last == .kurulum)
    }

    /// "Kullanıcı Adı…" denenmez, açılır menüdedir.
    @Test func paneldeBitenKomutKapatmaz() async throws {
        acik(bagli: 1)
        durum.isle(.bagliCihazlar([BagliCihaz(id: "1", ad: "Örnek iPhone", tur: .iOS)]))
        oturumlar(6)
        let kok = panel()
        let ana = Cizim.ogeler(kok)
        try await bas(.guncelle, "Güncelle", ana)
        try await bas(.surumuErtele, "Sonra", Cizim.ogeler(panel()))
        try await bas(.baglantiyiKes, "Örnek iPhone, bağlantıyı kes", ana)
        try await bas(.adVer, "Ad Ver…", ana)
        try await bas(.vazgec, "Vazgeç", Cizim.ogeler(panel()))
        try await bas(.bitir, "oturum-5, bitir", ana)
        try #require(Cizim.anahtarlar(kok).first).performClick(nil)
        #expect(durum.istenenErisim == false)
        try await bas(.tumOturumlar, "Tüm Oturumlar", ana)
        durum.oturumlarAcik = false
        durum.isle(.cihazlar([Self.mac]))
        durum.isle(.ajanlar([MacAjanlari(cihaz: "m", ajanlar: [Ajan(id: "a", baslik: "Testler")])]))
        try await bas(.cihazinAjanlari, "ev-mini, ajanları göster", Cizim.ogeler(panel()))
        durum.oturumlarAcik = true
        try await bas(.geri, "Geri", Cizim.ogeler(panel()))
        #expect(sayac.kapanma == 0)
    }

    /// Komut dışarı çıkamadıysa nedeni panelde yazar; panel kapansaydı görülmezdi.
    @Test func eksigiOlanKomutPaneliAcikBirakir() async {
        sistem.acilabilenler = []
        await acici.yap(.uzakMasaustu, Self.windows)
        #expect(durum.cihazEki?.cihazID == "w")
        await acici.yap(.ekran, TailnetCihazi(id: "a", ad: "adressiz", tur: .mac, acik: true))
        #expect(durum.cihazEki?.cihazID == "a")
        sistem.yazilir = false
        await acici.yap(.terminal, Self.mac)
        #expect(durum.cihazEki?.cihazID == "m")
        await acici.oturumuAc("oturum-1")
        #expect(durum.oturumEki != nil, "tmux yolu henüz bilinmiyor")
        #expect(sayac.kapanma == 0)
        #expect(sistem.isler.isEmpty)
    }

    /// Panel uygulamanın açılmasını beklemeden kapanır; açılamadıysa uyarı bir sonraki açılışa kalır.
    @Test func acilamayanUygulamaninUyarisiSilinmez() async {
        sistem.acilir = false
        await acici.yap(.ekran, Self.mac)
        #expect(sayac.kapanma == 1)
        #expect(durum.cihazEki == .uyari(
            cihazID: "m", CihazUyarisi(baslik: "Ekran Paylaşma açılamadı", aciklama: "Yeniden dene.")))
    }

    // MARK: Pencere
    // Bu testler araya başka test almaz ve pencereyi kapalı bırakır: öbürleri ekranda pencere
    // olmadığına bakar.

    private final class SahtePencere: NSWindow {
        var acik = true { didSet { NotificationCenter.default.post(name: NSWindow.didChangeOcclusionStateNotification, object: self) } }
        var gizleme = 0
        override var isVisible: Bool { acik }
        override func orderOut(_ sender: Any?) {
            gizleme += 1
            acik = false
        }
    }

    private func gozcu(_ olaylar: @escaping (Bool) -> Void) -> (GozcuGorunumu, SahtePencere) {
        let pencere = SahtePencere(
            contentRect: .init(x: 0, y: 0, width: 9, height: 9), styleMask: .borderless, backing: .buffered, defer: true)
        pencere.isReleasedWhenClosed = false
        let gozcu = GozcuGorunumu()
        gozcu.degisti = olaylar
        pencere.contentView = gozcu
        gozcu.denetle()
        return (gozcu, pencere)
    }

    /// Pencereyi sistem biraz sonra kaldırır; o ana dek gelen bildirim paneli yeniden açılmış saydırmaz.
    @Test func komutlaKapananPanelHemenKapanmisSayilir() {
        var olaylar: [Bool] = [], istek = 0, bekleyen: [() -> Void] = []
        let (gozcu, pencere) = gozcu { olaylar.append($0) }
        defer { pencere.acik = false }
        gozcu.paydanSonra = { bekleyen.append($0) }
        gozcu.sistemleKapat = { istek += 1 }
        gozcu.kapat()
        gozcu.kapat()
        #expect(istek == 1)
        #expect(olaylar == [true, false], "pencere dururken de kapanmış sayılır")
        NotificationCenter.default.post(name: NSWindow.didBecomeKeyNotification, object: pencere)
        #expect(!gozcu.denetle())
        #expect(olaylar == [true, false])
        pencere.acik = false
        pencere.acik = true
        #expect(olaylar == [true, false, true], "yeniden açılış görülür")
        bekleyen.forEach { $0() }
        #expect(pencere.gizleme == 0, "sistemin kapattığı, hemen yeniden açılan panel gizlenmez")
    }

    /// Pencere elle gizlenseydi menü çubuğuyla ayrışır, simgeye ilk tıklama boşa giderdi.
    @Test func sistemUymazsaPanelYenidenAcikSayilir() {
        var olaylar: [Bool] = [], bekleyen: [() -> Void] = []
        let (gozcu, pencere) = gozcu { olaylar.append($0) }
        defer { pencere.acik = false }
        gozcu.paydanSonra = { bekleyen.append($0) }
        gozcu.kapat()
        #expect(olaylar == [true, false])
        bekleyen.forEach { $0() }
        #expect(olaylar == [true, false, true])
        #expect(gozcu.denetle())
        #expect(pencere.gizleme == 0)
        pencere.acik = false
        gozcu.kapat()
        #expect(bekleyen.count == 1, "kapalı panel yeniden kapatılmaz")
    }
}
