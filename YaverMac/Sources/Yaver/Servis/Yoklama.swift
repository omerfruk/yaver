/// Ekrandaki bir görünümü aralıkla tazeler: panelde ve ana pencerede cihaz ve oturum listeleri,
/// Kurulum sayfasında kurulum denetimi. Görünüm kapalıyken hiçbir istek gitmez: her istek başka
/// süreçler başlatır ve boşuna pil harcar.
@MainActor
final class Yoklama {
    private let aralik: Duration
    private let uyku: @Sendable (Duration) async throws -> Void
    private var dongu: Task<Void, Never>?

    init(
        aralik: Duration,
        uyku: @escaping @Sendable (Duration) async throws -> Void = { try await Task.sleep(for: $0) }
    ) {
        self.aralik = aralik
        self.uyku = uyku
    }

    var acik: Bool { dongu != nil }

    /// - Parameters:
    ///   - halaAcik: Her istekten önce sorulur. Kapanma bildirimi kaçsa da yoklama sürmez.
    ///   - iste: İlki hemen, sonrakiler aralıkla çağrılır.
    ///   - bitti: `halaAcik` yanlış dönünce çağrılır.
    func basla(halaAcik: @escaping () -> Bool, iste: @escaping () -> Void, bitti: @escaping () -> Void) {
        guard dongu == nil else { return }
        dongu = Task { [aralik, uyku] in
            while true {
                try? await uyku(aralik)
                if Task.isCancelled { return }
                guard halaAcik() else { break }
                iste()
            }
            bitti()
        }
        iste()
    }

    func dur() {
        dongu?.cancel()
        dongu = nil
    }
}
