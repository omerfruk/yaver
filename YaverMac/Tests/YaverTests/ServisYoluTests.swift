import Foundation
import Testing
@testable import Yaver

struct ServisYoluTests {
    private let ikili = URL(fileURLWithPath: "/ornek/Yaver.app/Contents/MacOS/Yaver")

    @Test func pakettekiServisBulunur() {
        let yol = ServisYolu.bul(ortam: [:], uygulamaIkilisi: ikili) { _ in true }
        #expect(yol?.path == "/ornek/Yaver.app/Contents/MacOS/yaver-servis")
    }

    @Test func ortamDegiskeniOnceGelir() {
        let ortam = ["YAVER_SERVIS_YOLU": "/ornek/sahte"]
        #expect(ServisYolu.bul(ortam: ortam, uygulamaIkilisi: ikili) { _ in true }?.path == "/ornek/sahte")
        // Verilen yol bozuksa paketteki servise sessizce düşülmez.
        #expect(ServisYolu.bul(ortam: ortam, uygulamaIkilisi: ikili) { $0.path != "/ornek/sahte" } == nil)
    }
}
