import Foundation
import Testing
@testable import Yaver

struct SatirBolucuTests {
    private func metinler(_ satirlar: [Data]) -> [String] {
        satirlar.map { String(decoding: $0, as: UTF8.self) }
    }

    @Test func birOkumadaBirdenCokSatir() {
        var bolucu = SatirBolucu()
        #expect(metinler(bolucu.ekle(Data("bir\niki\nüç\n".utf8))) == ["bir", "iki", "üç"])
    }

    @Test func yarimSatirTamamlanincaVerilir() {
        var bolucu = SatirBolucu()
        #expect(bolucu.ekle(Data("ya".utf8)).isEmpty)
        #expect(bolucu.ekle(Data("rım".utf8)).isEmpty)
        #expect(metinler(bolucu.ekle(Data("\nson".utf8))) == ["yarım"])
        #expect(metinler(bolucu.ekle(Data("raki\n".utf8))) == ["sonraki"])
    }

    @Test func baytBaytGelenTurkceHarfBozulmaz() {
        var bolucu = SatirBolucu()
        let satirlar = Data("ığüşöç İ\n".utf8).flatMap { bolucu.ekle(Data([$0])) }
        #expect(metinler(satirlar) == ["ığüşöç İ"])
    }

    @Test func bosSatirlarAtlanir() {
        var bolucu = SatirBolucu()
        #expect(metinler(bolucu.ekle(Data("\n\nbir\n\n".utf8))) == ["bir"])
    }
}
