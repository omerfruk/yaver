import AppKit
import SwiftUI
import Testing
@testable import Yaver

/// Ana pencere gerçek bir SwiftUI uygulamasında ekrana gelir, sayfaları ve satırları değişir.
///
/// SwiftUI, uygulaması kendisininse pencerenin boyuna da karışır; pencere durmadan uzayınca AppKit
/// uygulamayı düşürür. Bu ne ekrana gelmeyen pencerede ne de öbür testlerin sürecinde olur. Düşen
/// süreç bütün takımı götürmesin diye koşum ayrı süreçtedir. Pencere saydamdır ve odak almaz.
struct AnaPencereDongusuTests {
    @Test func swiftUIUygulamasindaPencereDurulur() async {
        await #expect(processExitsWith: .success) {
            // Ana kuyruktaki bir işin içinden açılsaydı uygulama o kuyruğu hiç boşaltamazdı.
            CFRunLoopPerformBlock(CFRunLoopGetMain(), CFRunLoopMode.commonModes.rawValue) {
                MainActor.assumeIsolated { KosumUygulamasi.main() }
            }
            CFRunLoopWakeUp(CFRunLoopGetMain())
            // Uygulama işi bitince süreci kendisi kapatır; buraya ancak takılırsa gelinir.
            try await Task.sleep(for: .seconds(60))
            exit(EXIT_FAILURE)
        }
    }
}

private struct KosumUygulamasi: App {
    @NSApplicationDelegateAdaptor(KosumTemsilcisi.self) private var temsilci
    var body: some Scene { Settings { EmptyView() } }
}

@MainActor
private final class KosumTemsilcisi: NSObject, NSApplicationDelegate {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private var ana: AnaPencere?

    func applicationWillFinishLaunching(_ notification: Notification) { NSApp.setActivationPolicy(.prohibited) }

    func applicationDidFinishLaunching(_ notification: Notification) {
        durum.isle(.durum(ErisimDurumu(erisim: false)))
        let acici = CihazAcici(durum: durum, sistem: SahteSistem(), ayarlar: Ayarlar(depo: BellekDeposu()))
        let ana = AnaPencere(
            durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici, acilis: AcilistaBaslat(oge: SahteGirisOgesi()),
            surumDenetimi: .ornek(nil, ayarlar: acici.ayarlar), kayitAdi: nil,
            oneGetir: { pencere in
                pencere.alphaValue = 0
                pencere.ignoresMouseEvents = true
                pencere.orderFrontRegardless()
            },
            docktaGoster: { _ in })
        self.ana = ana
        ana.goster(.kurulum)
        Task {
            guard let pencere = ana.pencere else { return bitir("pencere açılmadı") }
            let ilk = pencere.frame
            var boylar = [await durulan(pencere)]
            for maddeler in [KurulumOrnegi.tamam.maddeler, KurulumOrnegi.httpsKapali.maddeler] {
                durum.isle(.kurulum(maddeler))
                boylar.append(await durulan(pencere))
            }
            for sayfa in PencereSayfasi.allCases {
                ana.goster(sayfa)
                boylar.append(await durulan(pencere))
            }
            guard pencere.isVisible, pencere.frame == ilk, Set(boylar).count == 1 else { return bitir("boylar: \(boylar)") }
            exit(EXIT_SUCCESS)
        }
    }

    /// Boy ardışık on turda değişmeyince döner. Yavaş Mac'te tur uzar, sayısı değişmez; hiç
    /// durulmazsa koşum süre sınırında başarısız olur.
    private func durulan(_ pencere: NSWindow) async -> CGFloat {
        var son = pencere.frame.height, ayni = 0
        while ayni < 10 {
            try? await Task.sleep(for: .milliseconds(5))
            ayni = pencere.frame.height == son ? ayni + 1 : 0
            son = pencere.frame.height
        }
        return son
    }

    private func bitir(_ neden: String) {
        FileHandle.standardError.write(Data("pencere koşumu: \(neden)\n".utf8))
        exit(EXIT_FAILURE)
    }
}
