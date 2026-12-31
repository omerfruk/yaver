import AppKit
import SwiftUI
import Testing
@testable import Yaver

/// Pencere gerçekten kurulur ama hiç ekrana gelmez.
@MainActor
struct AnaPencereTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let depo = BellekDeposu()
    private let ayarlar: Ayarlar
    private let sistem = SahteSistem()

    private final class Sayac {
        var acilan: [NSWindow] = []
        var dock: [Bool] = []
    }
    private let sayac = Sayac()
    private let ana: AnaPencere
    private let acici: CihazAcici

    init() {
        _ = NSApplication.shared
        ayarlar = Ayarlar(depo: depo)
        durum.isle(.durum(ErisimDurumu(erisim: false)))
        acici = CihazAcici(durum: durum, sistem: sistem, ayarlar: ayarlar, macKullanicisi: "ornek")
        ana = AnaPencere(
            durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici, acilis: AcilistaBaslat(oge: SahteGirisOgesi()),
            surumDenetimi: .ornek(nil, ayarlar: ayarlar), kayitAdi: nil, oneGetir: { [sayac] in sayac.acilan.append($0) },
            docktaGoster: { [sayac] in sayac.dock.append($0) })
    }

    private func gelsin(_ ornek: KurulumOrnegi) { durum.isle(.kurulum(ornek.maddeler)) }

    private func ogeler(bitti: @escaping () -> Void = {}) throws -> [Cizim.Oge] {
        let kok = NSHostingView(rootView: KurulumSayfasi(
            durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici, bitti: bitti)
            .frame(width: 700, height: 700))
        Cizim.yerlestir(kok)
        return Cizim.ogeler(kok)
    }

    private func bas(_ etiket: String, _ ogeler: [Cizim.Oge]) throws {
        try #require(ogeler.first { $0.etiket == etiket }, "\(etiket) yok: \(ogeler.map(\.etiket))").bas()
    }

    // MARK: Pencere

    /// Görünüm yeni durumu bir sonraki turda çizer.
    private func yerlessin(_ pencere: NSWindow) async {
        for _ in 0..<3 {
            pencere.layoutIfNeeded()
            await withCheckedContinuation { devam in DispatchQueue.main.async { devam.resume() } }
        }
    }

    private func pencereOgeleri() async throws -> [Cizim.Oge] {
        let pencere = try #require(ana.pencere)
        await yerlessin(pencere)
        return Cizim.ogeler(try #require(pencere.contentView))
    }

    @Test func ilkAcilistaKurulumSayfasiGelir() async throws {
        ana.ilkAcilistaGoster()
        #expect(sayac.acilan.count == 1)
        #expect(ana.gezinme.sayfa == .kurulum)
        gelsin(.kuruluDegil)
        try #require(ana.pencere).close()
        #expect(ana.pencere == nil)
        #expect(!ayarlar.kurulumTamamlandi, "eksik kapatılan yine gelir")

        ana.ilkAcilistaGoster()
        #expect(sayac.acilan.count == 2)
        gelsin(.istegeBagli)
        try bas("Bitti", await pencereOgeleri())
        #expect(ana.pencere != nil, "pencere kapanmaz, Cihazlar'a geçer")
        #expect(ana.gezinme.sayfa == .cihazlar)
        #expect(ayarlar.kurulumTamamlandi, "isteğe bağlı eksik engellemez")
        #expect(ayarlar.kurulumTamamlandi == depo.bool(forKey: "kurulumTamamlandi"))
        ana.goster(.kurulum)
        gelsin(.istegeBagli)
        #expect(try await !pencereOgeleri().contains { $0.etiket == "Bitti" }, "bitirene yeniden sorulmaz")
        ana.pencere?.close()

        ana.ilkAcilistaGoster()
        #expect(ana.pencere == nil)
    }

    /// Eksiği olmayan kurulum, "Bitti"ye basılmadan bırakılsa da bitmiştir.
    @Test func tamamKurulumKapatincaDaBiter() throws {
        ana.ilkAcilistaGoster()
        gelsin(.tamam)
        try #require(ana.pencere).close()
        #expect(ayarlar.kurulumTamamlandi)
    }

    @Test func acikPencereYenidenKurulmaz() throws {
        ana.goster()
        ana.goster(.ayarlar)
        #expect(ana.gezinme.sayfa == .ayarlar)
        ana.goster()
        #expect(ana.gezinme.sayfa == .ayarlar, "sayfa söylenmezse kaldığı yerde durur")
        #expect(sayac.acilan.count == 3)
        #expect(Set(sayac.acilan.map(ObjectIdentifier.init)).count == 1)
        let pencere = try #require(ana.pencere)
        #expect(!pencere.isVisible)
        #expect(pencere.styleMask.isSuperset(of: [.closable, .miniaturizable, .resizable]))
        #expect(!pencere.title.isEmpty)
        #expect(pencere.collectionBehavior.contains(.moveToActiveSpace))
        #expect(pencere.contentMinSize == Olcu.enKucukPencere)
        pencere.close()
    }

    /// Penceresi kapalıyken Yaver yalnızca menü çubuğundadır.
    @Test func docktaYalnizcaPencereAcikkenDurur() throws {
        #expect(sayac.dock.isEmpty)
        ana.goster()
        ana.goster(.ayarlar)
        #expect(sayac.dock == [true])
        try #require(ana.pencere).close()
        #expect(sayac.dock == [true, false])
    }

    @Test func kurulumYalnizcaKendiSayfasindaDenetlenir() throws {
        ana.goster(.cihazlar)
        #expect(durum.kurulum == KurulumDenetimi())
        ana.gezinme.sayfa = .kurulum
        #expect(!durum.kurulumIstendi(), "istek zaten gitti")
        #expect(durum.kurulum != KurulumDenetimi())
        ana.gezinme.sayfa = .oturumlar
        #expect(durum.kurulum == KurulumDenetimi())
        ana.gezinme.sayfa = .kurulum
        try #require(ana.pencere).close()
        #expect(durum.kurulum == KurulumDenetimi())
        // Kapanan pencerenin geç bildirimi yoklamayı yeniden başlatmaz.
        ana.windowDidBecomeKey(Notification(name: NSWindow.didBecomeKeyNotification))
        #expect(durum.kurulum == KurulumDenetimi())
    }

    @Test func ikiSaniyedeBirYenilenir() { #expect(ServisYoneticisi.kurulumAraligi == .seconds(2)) }

    /// Yan çubuktaki her düğme kendi sayfasını açar; yarım kalan form arkada kalmaz.
    @Test func yanCubukSayfaDegistirir() async throws {
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: [])))
        ana.goster(.cihazlar)
        for sayfa in PencereSayfasi.allCases.reversed() {
            durum.oturumEki = .adVer(hata: nil)
            let dugme = try #require(await pencereOgeleri().first { $0.etiket == sayfa.baslik && $0.rol == "AXButton" }, "\(sayfa)")
            dugme.bas()
            #expect(ana.gezinme.sayfa == sayfa)
            #expect(durum.oturumEki == nil)
            #expect(try await pencereOgeleri().contains { $0.etiket == sayfa.baslik && $0.rol == "AXHeading" }, "\(sayfa)")
        }
        ana.pencere?.close()
    }

    @Test func pencereKapanincaUygulamaKapanmaz() {
        #expect(!UygulamaTemsilcisi().applicationShouldTerminateAfterLastWindowClosed(NSApplication.shared))
    }

    // MARK: İçerik
    // Erişilebilirlik ağacı kurmak pahalıdır; bir ağaca birden çok soru sorulur.

    private let paylasma = "x-apple.systempreferences:com.apple.Sharing-Settings.extension"

    private func acilan(_ dugme: String, _ ogeler: [Cizim.Oge]) async throws -> SahteSistem.Is? {
        let once = sistem.isler.count
        try bas(dugme, ogeler)
        for _ in 0..<100 where sistem.isler.count == once { await Task.yield() }
        #expect(sistem.isler.count == once + 1, "\(dugme)")
        return sistem.isler.last
    }

    @Test func eksikVarkenSatirlarDugmelerVeBitti() async throws {
        var bitti = 0
        gelsin(.httpsKapali)
        let eksik = try ogeler { bitti += 1 }
        let etiketler = eksik.map(\.etiket)
        // Satır, durumunu renge bakmadan da söyler.
        for baslangic in ["Tamam, Tailscale kurulu", "Eksik, HTTPS kapalı", "İsteğe bağlı, Ekran Paylaşma kapalı", "İsteğe bağlı, tmux yok"] {
            #expect(etiketler.contains { $0.hasPrefix(baslangic) }, "\(baslangic): \(etiketler)")
        }
        #expect(!etiketler.contains { $0.contains("Tailscale kurulu") && !$0.hasPrefix("Tamam") }, "tamam satırında düğme yok")
        #expect(try await acilan("DNS Sayfasını Aç, HTTPS kapalı", eksik) == .adres("https://login.tailscale.com/admin/dns"))
        #expect(try await acilan("Ayarı Aç, Uzaktan Oturum Açma kapalı", eksik) == .adres(paylasma))
        try bas("Bitti", eksik)
        #expect(bitti == 0)

        gelsin(.istegeBagli)
        try bas("Bitti", ogeler { bitti += 1 })
        #expect(bitti == 1)
    }

    @Test func tailscaleYokkenBilinmeyenlerAyridir() async throws {
        gelsin(.kuruluDegil)
        let ogeler = try ogeler()
        #expect(ogeler.contains { $0.etiket.hasPrefix("Bilinmiyor, HTTPS denetlenemedi") })
        #expect(try await acilan("Tailscale’i İndir, Tailscale kurulu değil", ogeler) == .adres("https://tailscale.com/download"))

        let simgeler = KurulumMaddesi.Durum.allCases.map(\.simge)
        #expect(Set(simgeler).count == simgeler.count, "her durumun biçimi ayrı")
        #expect(KurulumMaddesi.Durum.istegeBagli.renk != KurulumMaddesi.Durum.eksik.renk)
    }

    @Test func yanitGelmeyincePencereSoyler() throws {
        _ = durum.kurulumIstendi(simdi: .now - KurulumDenetimi.sabir)
        _ = durum.kurulumIstendi()
        let etiketler = try ogeler().map(\.etiket)
        #expect(etiketler.contains { $0.contains("yanıt vermiyor") }, "\(etiketler)")
        #expect(!etiketler.contains("Bu Mac denetleniyor…"))
    }

    @Test func tailscaleAcKuruluUygulamayiAcar() async throws {
        sistem.kurulular = ["io.tailscale.ipn.macos"]
        await acici.yap(try #require(KurulumOrnegi.etiketli.maddeler[1].eylem))
        guard case .adres(let yol) = sistem.isler.last else { Issue.record("açılmadı"); return }
        #expect(yol.contains("/Applications/io.tailscale.ipn.macos.app"))
    }

    @Test func acilamayanAyarSayfasiGenelAyarlaraDuser() async throws {
        sistem.acilir = false
        await acici.yap(try #require(KurulumEylemi(tur: "adres", baslik: "Ayarı Aç", adres: paylasma)))
        #expect(sistem.isler == [.adres(paylasma), .adres("x-apple.systempreferences:")])
        await acici.yap(try #require(KurulumEylemi(tur: "adres", baslik: "İndir", adres: "https://tailscale.com/download")))
        #expect(sistem.isler.count == 3, "web sayfasının yedeği Sistem Ayarları değildir")
        sistem.acilir = true
        await acici.yap(try #require(KurulumEylemi(tur: "adres", baslik: "Ayarı Aç", adres: paylasma)))
        #expect(sistem.isler.count == 4)
    }
}
