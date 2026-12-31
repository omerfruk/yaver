import AppKit
import Testing
@testable import Yaver

/// Güncelleme bitince Yaver gerçekten kapanır ve yenisi açılır.
///
/// Kapanış AppKit'in kendi bekleme döngüsünde olur; sahtesi, takılan bir kapanışı göstermez. Bu yüzden
/// gerçek bir uygulama ayrı süreçte kapanır. Açılacak "yeni sürüm", `touch`'ın yazdığı dosyadır.
struct YenidenAcmaTests {
    /// Çocuk süreç yakaladığı değeri alamaz; ikisi de yeri testin süreç kimliğinden bulur.
    fileprivate static func iz(_ test: Int32) -> URL {
        FileManager.default.temporaryDirectory.appending(path: "yaver-yeniden-\(test)")
    }

    @Test func guncellemedenSonraKapanipAcilir() async throws {
        let iz = Self.iz(getpid())
        defer { try? FileManager.default.removeItem(at: iz) }
        await #expect(processExitsWith: .success) {
            // Ana kuyruktaki bir işin içinden açılsaydı uygulama o kuyruğu hiç boşaltamazdı.
            CFRunLoopPerformBlock(CFRunLoopGetMain(), CFRunLoopMode.commonModes.rawValue) {
                MainActor.assumeIsolated {
                    let temsilci = KapanisTemsilcisi()
                    NSApplication.shared.setActivationPolicy(.prohibited)
                    NSApp.delegate = temsilci
                    withExtendedLifetime(temsilci) { NSApp.run() }
                }
            }
            CFRunLoopWakeUp(CFRunLoopGetMain())
            // Kapanan uygulama süreci kendisi bitirir; buraya ancak takılırsa gelinir.
            try await Task.sleep(for: .seconds(15))
            exit(EXIT_FAILURE)
        }
        for _ in 0..<500 where !FileManager.default.fileExists(atPath: iz.path) { try await Task.sleep(for: .milliseconds(20)) }
        #expect(FileManager.default.fileExists(atPath: iz.path), "yeni sürüm açılmadı")
    }
}

@MainActor
private final class KapanisTemsilcisi: NSObject, NSApplicationDelegate {
    private let servis = ServisYoneticisi(durum: UygulamaDurumu(macAdi: "Örnek Mac"))

    func applicationDidFinishLaunching(_ notification: Notification) {
        // `SurumDenetimi.guncelle` da bir görevin içindedir.
        Task { PaketKurucu(hedef: YenidenAcmaTests.iz(getppid()), acan: "/usr/bin/touch").yenidenAc() }
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        Task {
            await servis.kapat()
            sender.reply(toApplicationShouldTerminate: true)
        }
        return .terminateLater
    }
}
