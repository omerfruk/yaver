import AppKit
import Observation
import SwiftUI

/// Ana pencerenin sayfaları, yan çubuktaki sırayla.
enum PencereSayfasi: CaseIterable {
    case cihazlar, ajanlar, oturumlar, kurulum, ayarlar

    var baslik: String {
        switch self {
        case .cihazlar: "Cihazlar"
        case .ajanlar: "Ajanlar"
        case .oturumlar: "Oturumlar"
        case .kurulum: "Kurulum"
        case .ayarlar: "Ayarlar"
        }
    }

    var simge: Simge {
        switch self {
        case .cihazlar: .cihazlar
        case .ajanlar: .ajanlar
        case .oturumlar: .terminal
        case .kurulum: .denetim
        case .ayarlar: .ayarlar
        }
    }
}

/// Açık olan sayfa. Pencereyi yöneten de sayfadaki düğmeler de buradan değiştirir.
@MainActor
@Observable
final class Gezinme {
    var sayfa = PencereSayfasi.cihazlar {
        didSet { if sayfa != oldValue { degisti(oldValue, sayfa) } }
    }
    @ObservationIgnored var degisti: (_ eski: PencereSayfasi, _ yeni: PencereSayfasi) -> Void = { _, _ in }
}

/// Yaver'in tek penceresi: panelden, Dock'tan ve ilk açılışta (Kurulum sayfasında) açılır.
///
/// SwiftUI'nin `Window` sahnesi kullanılmaz: macOS 14'te açılıştaki kendiliğinden açılması
/// önlenemez ve uygulama temsilcisinden açılamaz.
@MainActor
final class AnaPencere: NSObject, NSWindowDelegate {
    let gezinme = Gezinme()
    private let durum: UygulamaDurumu
    private let servis: ServisYoneticisi
    private let acici: CihazAcici
    private let acilis: AcilistaBaslat
    private let surumDenetimi: SurumDenetimi
    private let kayitAdi: String?
    private let oneGetir: (NSWindow) -> Void
    private let docktaGoster: (Bool) -> Void
    /// Yalnızca açıkken vardır.
    private(set) var pencere: NSWindow?

    /// - Parameters:
    ///   - kayitAdi: Pencerenin yeri ve boyu bu adla hatırlanır.
    ///   - oneGetir: Testler pencereyi ekrana getirmeden denesin diye dışarıdan verilir.
    ///   - docktaGoster: Yaver yalnızca penceresi açıkken Dock'ta ve ⌘⇥ listesinde durur; yoksa
    ///     arkada kalan pencereye dönülemezdi.
    init(
        durum: UygulamaDurumu, servis: ServisYoneticisi, acici: CihazAcici, acilis: AcilistaBaslat,
        surumDenetimi: SurumDenetimi, kayitAdi: String? = "AnaPencere",
        oneGetir: @escaping (NSWindow) -> Void = { OnPlan.getir($0) },
        docktaGoster: @escaping (Bool) -> Void = { NSApp.setActivationPolicy($0 ? .regular : .accessory) }
    ) {
        self.durum = durum
        self.servis = servis
        self.acici = acici
        self.acilis = acilis
        self.surumDenetimi = surumDenetimi
        self.kayitAdi = kayitAdi
        self.oneGetir = oneGetir
        self.docktaGoster = docktaGoster
        super.init()
        gezinme.degisti = { [weak self] eski, yeni in self?.sayfaDegisti(eski, yeni) }
    }

    func ilkAcilistaGoster() {
        if !acici.ayarlar.kurulumTamamlandi { goster(.kurulum) }
    }

    /// - Parameter sayfa: Verilmezse pencere kaldığı sayfada öne gelir.
    func goster(_ sayfa: PencereSayfasi? = nil) {
        if let sayfa { gezinme.sayfa = sayfa }
        if pencere == nil {
            pencere = kur()
            docktaGoster(true)
        }
        guard let pencere else { return }
        tazele()
        oneGetir(pencere)
    }

    private func kur() -> NSWindow {
        let icerik = NSHostingView(rootView: AnaPencereGorunumu(
            durum: durum, servis: servis, acici: acici, acilis: acilis, surumDenetimi: surumDenetimi, gezinme: gezinme))
        icerik.sizingOptions = []
        icerik.safeAreaRegions = []
        // Boyu kullanıcı verir. Pencerenin içerik görünümü SwiftUI'nin kendisi olsaydı SwiftUI pencereyi
        // de boyutlardı: her geçişte başlık çubuğunun payını ekler, pencere durmadan uzar ve AppKit
        // sonunda uygulamayı düşürür. Düz bir kabın içindeyken karışmaz.
        let kap = NSView(frame: NSRect(origin: .zero, size: Olcu.pencereBoyu))
        icerik.frame = kap.bounds
        icerik.autoresizingMask = [.width, .height]
        kap.addSubview(icerik)
        let pencere = NSWindow(
            contentRect: kap.frame, styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
            backing: .buffered, defer: false)
        pencere.contentView = kap
        // Başlık çubuğunda yazmaz; Dock, Mission Control ve VoiceOver okur.
        pencere.title = "Yaver"
        pencere.titleVisibility = .hidden
        pencere.titlebarAppearsTransparent = true
        pencere.isMovableByWindowBackground = true
        pencere.contentMinSize = Olcu.enKucukPencere
        pencere.isReleasedWhenClosed = false
        // Kullanıcının o an bulunduğu masaüstünde açılsın.
        pencere.collectionBehavior.insert(.moveToActiveSpace)
        pencere.center()
        if let kayitAdi { pencere.setFrameAutosaveName(kayitAdi) }
        pencere.delegate = self
        return pencere
    }

    private var acik: Bool { pencere?.isVisible ?? false }
    private var ortulu: Bool { acik && pencere?.occlusionState.contains(.visible) != true }

    /// Açılınca ve öne her gelişinde: sayfada duran neyse yenisi hemen istenir.
    private func tazele() {
        guard pencere != nil else { return }
        servis.pencereAcildi(halaAcik: { [weak self] in self?.acik ?? false }, ortulu: { [weak self] in self?.ortulu ?? false })
        guard gezinme.sayfa == .kurulum else { return }
        servis.kurulumSayfasiAcildi(
            halaAcik: { [weak self] in self?.acik ?? false }, ortulu: { [weak self] in self?.ortulu ?? false })
    }

    private func sayfaDegisti(_ eski: PencereSayfasi, _ yeni: PencereSayfasi) {
        durum.sayfaBirakildi()
        if eski == .kurulum { kurulumuBirak() }
        if yeni == .kurulum { tazele() }
    }

    /// Eksik bırakılan kurulum bir sonraki açılışta yine gelir.
    private func kurulumuBirak() {
        if durum.kurulumHazir { acici.ayarlar.kurulumTamamlandi = true }
        servis.kurulumSayfasiKapandi()
    }

    func windowDidBecomeKey(_ notification: Notification) { tazele() }

    func windowDidChangeOcclusionState(_ notification: Notification) { if acik, !ortulu { tazele() } }

    func windowWillClose(_ notification: Notification) {
        if gezinme.sayfa == .kurulum { kurulumuBirak() }
        servis.pencereKapandi()
        durum.sayfaBirakildi()
        pencere = nil
        docktaGoster(false)
    }
}

/// Pencereyi öne getirir. Panel tıklaması uygulamayı etkinleştirmez; pencere öbür uygulamaların
/// arkasında açılırdı.
@MainActor
enum OnPlan {
    static func getir(_ pencere: NSWindow) {
        NSApp.activate()
        // Dock'a yeni giren uygulama etkinleşmeyi bir sonraki turda kabul eder.
        DispatchQueue.main.async {
            // Sistem yukarıdaki kibar isteği, o an etkin uygulama yol vermezse yok sayabilir.
            if !NSApp.isActive { NSApp.activate(ignoringOtherApps: true) }
            pencere.makeKeyAndOrderFront(nil)
            pencere.orderFrontRegardless()
        }
    }
}
