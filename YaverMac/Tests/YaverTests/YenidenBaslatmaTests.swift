import Testing
@testable import Yaver

struct YenidenBaslatmaTests {
    @Test func beklemeArtarVeBesteBiter() {
        var kural = YenidenBaslatma()
        let kararlar = (0..<6).map { _ in kural.kapandi(saglamCalisma: .zero) }
        #expect(kararlar == [
            .bekle(.milliseconds(500), deneme: 1), .bekle(.seconds(1), deneme: 2), .bekle(.seconds(2), deneme: 3),
            .bekle(.seconds(4), deneme: 4), .bekle(.seconds(8), deneme: 5), .vazgec,
        ])
    }

    @Test func sorunsuzCalismaSayaciSifirlar() {
        var kural = YenidenBaslatma()
        for _ in 0..<5 { _ = kural.kapandi(saglamCalisma: .seconds(59)) }
        #expect(kural.kapandi(saglamCalisma: .seconds(60)) == .bekle(.milliseconds(500), deneme: 1))
    }
}
