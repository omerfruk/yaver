/// Servis beklenmedik biçimde kapandığında ne yapılacağına karar verir.
struct YenidenBaslatma {
    enum Karar: Equatable {
        case bekle(Duration, deneme: Int)
        case vazgec
    }

    /// Her deneme bir öncekinden uzun bekler; dizinin boyu deneme hakkıdır.
    var beklemeler: [Duration] = [.milliseconds(500), .seconds(1), .seconds(2), .seconds(4), .seconds(8)]
    var saglamSure: Duration = .seconds(60)
    private(set) var deneme = 0

    var enCok: Int { beklemeler.count }

    init() {}

    init(beklemeler: [Duration], saglamSure: Duration) {
        self.beklemeler = beklemeler
        self.saglamSure = saglamSure
    }

    /// - Parameter saglamCalisma: Servisin hazır olduktan sonra ayakta kaldığı süre.
    ///   Hiç hazır olmadıysa sıfırdır; yoksa açılışta takılıp geç ölen servis sayacı
    ///   sıfırlar ve sonsuza dek yeniden başlatılırdı.
    mutating func kapandi(saglamCalisma: Duration) -> Karar {
        if saglamCalisma >= saglamSure { deneme = 0 }
        guard deneme < enCok else { return .vazgec }
        defer { deneme += 1 }
        return .bekle(beklemeler[deneme], deneme: deneme + 1)
    }

    mutating func sifirla() {
        deneme = 0
    }
}
