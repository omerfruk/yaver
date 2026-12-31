import Foundation
import Testing
@testable import Yaver

struct ZamanMetniTests {
    private static let takvim: Calendar = {
        var takvim = Calendar(identifier: .gregorian)
        takvim.timeZone = TimeZone(identifier: "Europe/Istanbul")!
        return takvim
    }()
    private let zaman = ZamanMetni(takvim: takvim)

    private static func an(_ metin: String) -> Date { GelenIleti.tarih(metin + "+03:00")! }

    @Test(arguments: [
        ("2027-01-05T14:00:05", "şimdi"),  // servisin saati bir iki saniye ileride
        ("2027-01-05T13:59:01", "şimdi"),
        ("2027-01-05T13:59:00", "1 dk önce"),
        ("2027-01-05T13:55:00", "5 dk önce"),
        ("2027-01-05T13:00:01", "59 dk önce"),
        ("2027-01-05T13:00:00", "1 saat önce"),
        ("2027-01-05T00:00:00", "14 saat önce"),
        ("2027-01-04T23:59:00", "dün 23.59"),
        ("2027-01-04T08:05:00", "dün 08.05"),
        ("2027-01-03T23:59:00", "3 Ocak"),
        ("2026-12-12T10:00:00", "12 Aralık 2026"),
    ])
    func goreli(an: String, beklenen: String) {
        #expect(zaman.goreli(Self.an(an), simdi: Self.an("2027-01-05T14:00:00")) == beklenen)
    }

    /// Gece yarısından hemen sonra "dün 23.50" yerine geçen süre daha açıktır.
    @Test func geceYarisi() {
        #expect(zaman.goreli(Self.an("2027-01-04T23:50:00"), simdi: Self.an("2027-01-05T00:10:00")) == "20 dk önce")
    }

    @Test func goruldu() {
        let simdi = Self.an("2027-01-05T14:00:00")
        #expect(zaman.goruldu(Self.an("2027-01-04T18:40:00"), simdi: simdi) == "Dün 18.40 görüldü")
        #expect(zaman.goruldu(simdi, simdi: simdi) == "Şimdi görüldü")
        #expect(zaman.goruldu(Self.an("2026-12-12T10:00:00"), simdi: simdi) == "Son görülme: 12 Aralık 2026")
    }
}
