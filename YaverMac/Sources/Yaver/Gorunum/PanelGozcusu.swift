import AppKit
import SwiftUI

/// Panelin gerçekten ekranda olup olmadığını izler.
///
/// `onAppear` yetmez: menü çubuğu penceresi kapanınca yıkılmaz, yalnızca gizlenir;
/// görünüm kendini hâlâ ekranda sanır.
struct PanelGozcusu: NSViewRepresentable {
    let kapatici: PanelKapatici
    /// Panelin kapanmasını sistemden ister.
    let sistemleKapat: () -> Void
    let acildi: (GozcuGorunumu) -> Void
    let kapandi: () -> Void

    func makeNSView(context: Context) -> GozcuGorunumu {
        let gorunum = GozcuGorunumu()
        gorunum.degisti = { [weak gorunum] acik in
            guard let gorunum else { return }
            if acik {
                kapatici.kapat = { [weak gorunum] in gorunum?.kapat() }
                acildi(gorunum)
            } else {
                kapandi()
            }
        }
        return gorunum
    }

    func updateNSView(_ gorunum: GozcuGorunumu, context: Context) { gorunum.sistemleKapat = sistemleKapat }
}

final class GozcuGorunumu: NSView {
    var degisti: (Bool) -> Void = { _ in }
    var sistemleKapat: () -> Void = {}
    /// Sistemin isteğe uyması için tanınan süre geçince çağırır. Testler beklemesin diye değişebilir.
    var paydanSonra: (@escaping @MainActor () -> Void) -> Void = { kalan in
        DispatchQueue.main.asyncAfter(deadline: .now() + 1) { kalan() }
    }
    private var bildirilen = false
    /// Komut paneli kapattı, pencere henüz gitmedi.
    private var kapaniyor = false
    private var izleme: NSKeyValueObservation?

    private var ekranda: Bool { window?.isVisible ?? false }

    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        let merkez = NotificationCenter.default
        merkez.removeObserver(self)
        izleme = nil
        if let window {
            izleme = window.observe(\.isVisible) { [weak self] _, _ in
                MainActor.assumeIsolated { _ = self?.denetle() }
            }
            // `isVisible`'ın izlenebildiği belgelenmemiş; bir sürümde bildirmezse bunlar yetişir.
            for ad in [NSWindow.didBecomeKeyNotification, NSWindow.didChangeOcclusionStateNotification] {
                merkez.addObserver(self, selector: #selector(bildirimGeldi), name: ad, object: window)
            }
        }
        // Görünüm kurulurken model değiştirilmez.
        DispatchQueue.main.async { [weak self] in self?.denetle() }
    }

    @objc private func bildirimGeldi(_ bildirim: Notification) { denetle() }

    /// Yoklama da her turda sorar: kapanma bir şekilde kaçtıysa hem durur hem de bir sonraki
    /// açılış yeniden fark edilir.
    @discardableResult func denetle() -> Bool {
        if !ekranda { kapaniyor = false }
        let simdi = ekranda && !kapaniyor
        if simdi != bildirilen {
            bildirilen = simdi
            degisti(simdi)
        }
        return simdi
    }

    /// Bir komut paneli kapatır. Sistem pencereyi biraz sonra kaldırsa da panel hemen kapanmış
    /// sayılır: açılamayan uygulamanın uyarısı kapanışın temizliğinden sonra yazılır, silinmez ve
    /// panel yeniden açılınca görünür.
    func kapat() {
        guard ekranda, !kapaniyor else { return }
        kapaniyor = true
        // Pencere elle gizlenmez: sistem paneli hâlâ açık sanır, simgeye ilk tıklama boşa giderdi.
        sistemleKapat()
        denetle()
        // Sistem isteğe uymadıysa panel hâlâ ekrandadır ve yeniden açık sayılır; yoksa listeleri
        // tazelenmezdi. İsteğin panelde de geçerli olduğu yalnızca macOS 27'de doğrulandı.
        paydanSonra { [weak self] in
            guard let self, kapaniyor else { return }
            kapaniyor = false
            denetle()
        }
    }
}
