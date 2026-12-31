import Foundation
import Testing
@testable import Yaver

/// Uyuyanlar ancak saat elle ilerletilince uyanır; testler gerçek zaman beklemez.
@MainActor
final class SahteSaat {
    private var uyuyanlar: [CheckedContinuation<Void, Never>] = []
    private(set) var sureler: [Duration] = []

    func uyu(_ sure: Duration) async {
        sureler.append(sure)
        await withCheckedContinuation { uyuyanlar.append($0) }
    }

    /// Uyuyanı bekler, uyandırır ve sonucunun işlenmesine izin verir.
    func ilerlet() async {
        for _ in 0..<1000 where uyuyanlar.isEmpty { await Task.yield() }
        let uyananlar = uyuyanlar
        uyuyanlar = []
        uyananlar.forEach { $0.resume() }
        for _ in 0..<20 { await Task.yield() }
    }
}

@MainActor
struct YoklamaTests {
    private let saat = SahteSaat()

    private func yoklama() -> Yoklama {
        Yoklama(aralik: .seconds(10), uyku: { [saat] in await saat.uyu($0) })
    }

    @Test func panelAcikkenAraliklaKapaliykenHic() async {
        let yoklama = yoklama()
        var istek = 0
        yoklama.basla(halaAcik: { true }, iste: { istek += 1 }, bitti: {})
        #expect(istek == 1, "ilki beklemeden gider")
        yoklama.basla(halaAcik: { true }, iste: { istek += 100 }, bitti: {})
        await saat.ilerlet()
        await saat.ilerlet()
        #expect(istek == 3)
        #expect(saat.sureler.allSatisfy { $0 == .seconds(10) })

        yoklama.dur()
        #expect(!yoklama.acik)
        await saat.ilerlet()
        await saat.ilerlet()
        #expect(istek == 3)

        yoklama.basla(halaAcik: { true }, iste: { istek += 1 }, bitti: {})
        #expect(istek == 4)
        yoklama.dur()
        await saat.ilerlet()
    }

    /// Kapanma bildirimi kaçarsa yoklama ilk turda kendini durdurur.
    @Test func gorunmeyenPaneldeKendiligindenDurur() async {
        let yoklama = yoklama()
        var acik = true, istek = 0, bitti = false
        yoklama.basla(halaAcik: { acik }, iste: { istek += 1 }, bitti: {
            bitti = true
            yoklama.dur()
        })
        acik = false
        await saat.ilerlet()
        #expect(istek == 1)
        #expect(bitti)
        #expect(!yoklama.acik)
    }
}
