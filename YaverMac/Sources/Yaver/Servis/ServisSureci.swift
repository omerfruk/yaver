import Foundation

/// Çalışan tek bir `yaver-servis` sürecini ve borularını sarar.
///
/// Yeniden başlatmaya karar vermez, yalnızca olanı bildirir; o karar `ServisYoneticisi`nindir.
final class ServisSureci: Sendable {
    enum Olay: Sendable {
        case cikti(Data)
        case hataCiktisi(Data)
        case bitti(aciklama: String)
    }

    let olaylar: AsyncStream<Olay>
    private let surec = Process()
    private let girdi: FileHandle
    /// Servis stdin'i okumayı bırakırsa boru dolar ve yazma bloklanır; arayüz
    /// iş parçacığı bu yüzden boruya doğrudan yazmaz.
    private let yazmaKuyrugu = DispatchQueue(label: "com.omerfruk.yaver.servis-girdisi")

    var kimlik: Int32 { surec.processIdentifier }

    init(yol: URL) throws {
        let girdiBorusu = Pipe()
        let ciktiBorusu = Pipe()
        let hataBorusu = Pipe()
        let (olaylar, bildirim) = AsyncStream.makeStream(of: Olay.self)
        self.olaylar = olaylar
        girdi = girdiBorusu.fileHandleForWriting

        surec.executableURL = yol
        surec.standardInput = girdiBorusu
        surec.standardOutput = ciktiBorusu
        surec.standardError = hataBorusu

        // Ölmüş servise yazmak SIGPIPE ile uygulamayı da öldürür. SIG_IGN çocuk
        // sürece miras kalacağı için sinyal yalnızca bu boruda kapatılır.
        _ = fcntl(girdi.fileDescriptor, F_SETNOSIGPIPE, 1)

        let borular = DispatchGroup()
        Self.oku(ciktiBorusu, borular) { bildirim.yield(.cikti($0)) }
        Self.oku(hataBorusu, borular) { bildirim.yield(.hataCiktisi($0)) }

        surec.terminationHandler = { biten in
            // Servis çoğunlukla nedenini yazıp kapanır; son satırlar "bitti"den önce
            // işlensin. Süre sınırı, boruyu açık tutan bir torun süreç kalırsa diye var.
            _ = borular.wait(timeout: .now() + 0.5)
            let neden = biten.terminationReason == .uncaughtSignal ? "sinyal" : "çıkış kodu"
            bildirim.yield(.bitti(aciklama: "\(neden) \(biten.terminationStatus)"))
            bildirim.finish()
        }

        do {
            try surec.run()
        } catch {
            ciktiBorusu.fileHandleForReading.readabilityHandler = nil
            hataBorusu.fileHandleForReading.readabilityHandler = nil
            throw error
        }
    }

    private static func oku(_ boru: Pipe, _ grup: DispatchGroup, _ ilet: @escaping @Sendable (Data) -> Void) {
        grup.enter()
        boru.fileHandleForReading.readabilityHandler = { tutamac in
            let veri = tutamac.availableData
            if veri.isEmpty {
                tutamac.readabilityHandler = nil
                grup.leave()
            } else {
                ilet(veri)
            }
        }
    }

    func yaz(_ veri: Data) {
        yazmaKuyrugu.async { [girdi] in
            // Hata, servisin öldüğü anlamına gelir; onu `bitti` olayı zaten bildirir.
            try? girdi.write(contentsOf: veri)
        }
    }

    /// Servise kendini toplaması için süre tanır, uymazsa zorlar.
    func kapat() async {
        yazmaKuyrugu.async { [girdi] in try? girdi.close() }
        if await bittiMi(.seconds(2)) { return }
        Kayit.servis.warning("Servis stdin kapanınca durmadı, SIGTERM yollanıyor")
        surec.terminate()
        if await bittiMi(.seconds(1)) { return }
        kill(surec.processIdentifier, SIGKILL)
        _ = await bittiMi(.seconds(1))
    }

    private func bittiMi(_ sure: Duration) async -> Bool {
        let sonAn = ContinuousClock.now + sure
        while surec.isRunning {
            if ContinuousClock.now >= sonAn { return false }
            // Bekleme iptal edilse de döngü sürer: uygulama servisi kapatmadan çıkmamalı.
            try? await Task.sleep(for: .milliseconds(25))
        }
        return true
    }
}
