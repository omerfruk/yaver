import Foundation
import os

/// İki yere yazar: sistem günlüğüne (`log stream --predicate 'subsystem == "com.omerfruk.yaver"'`) ve
/// kullanıcının dışa aktarabildiği günlük dosyasına (`KayitDosyasi`).
///
/// İleti içerikleri cihaz adı ve adres taşıyabildiği için sistem günlüğünde `<private>` görünürler; bu
/// bilerek seçildi. Dosyayı yalnızca kullanıcı okuyabilir, dışa aktarılırken adlar ve adresler gizlenir.
enum Kayit {
    static let servis = Kaydedici(kaynak: "servis")
    static let uygulama = Kaydedici(kaynak: "uygulama")

    /// Uygulama açılırken verilir. Testlerde boştur: kullanıcının kayıtlarına yazmasınlar.
    static var dosya: KayitDosyasi? {
        get { acikDosya.withLock { $0 } }
        set { acikDosya.withLock { $0 = newValue } }
    }
    private static let acikDosya = OSAllocatedUnfairLock<KayitDosyasi?>(initialState: nil)
}

struct Kaydedici: Sendable {
    private let kaynak: String
    private let sistem: Logger

    init(kaynak: String) {
        self.kaynak = kaynak
        sistem = Logger(subsystem: "com.omerfruk.yaver", category: kaynak)
    }

    func debug(_ metin: KayitMetni) { yaz(.debug, "ayrinti", metin) }
    func info(_ metin: KayitMetni) { yaz(.info, "bilgi", metin) }
    func notice(_ metin: KayitMetni) { yaz(.default, "bilgi", metin) }
    func warning(_ metin: KayitMetni) { yaz(.error, "uyari", metin) }
    func error(_ metin: KayitMetni) { yaz(.error, "hata", metin) }

    private func yaz(_ duzey: OSLogType, _ ad: String, _ metin: KayitMetni) {
        sistem.log(level: duzey, "\(metin.acik, privacy: .public)")
        Kayit.dosya?.yaz("kaynak=\(kaynak) duzey=\(ad) \(metin.tam)")
    }
}

/// `Logger`'ın kendi iletisi yalnızca sistem günlüğüne gidebilir, metni geri okunamaz.
struct KayitMetni: ExpressibleByStringInterpolation {
    enum Gizlilik { case `public` }

    struct StringInterpolation: StringInterpolationProtocol {
        fileprivate var tam = ""
        fileprivate var acik = ""

        init(literalCapacity: Int, interpolationCount: Int) {}

        mutating func appendLiteral(_ metin: String) {
            tam += metin
            acik += metin
        }

        mutating func appendInterpolation(_ deger: some Any) {
            tam += "\(deger)"
            acik += "<private>"
        }

        mutating func appendInterpolation(_ deger: some Any, privacy: Gizlilik) { appendLiteral("\(deger)") }
    }

    /// Dosyaya giden.
    let tam: String
    /// Sistem günlüğüne giden.
    let acik: String

    init(stringLiteral metin: String) { (tam, acik) = (metin, metin) }
    init(stringInterpolation parcalar: StringInterpolation) { (tam, acik) = (parcalar.tam, parcalar.acik) }
}

/// Uygulamanın günlük dosyası. Servisin dosyalarının yanında durur, onlar gibi 7 gün saklanır ve yalnızca
/// kullanıcıya açıktır. Servis yalnızca kendi adlandırdıklarını siler; bunların temizliği buradadır.
final class KayitDosyasi: Sendable {
    static let varsayilanKlasor = URL.libraryDirectory.appending(path: "Logs/Yaver")
    static let saklamaGunu = 7

    private let klasor: URL
    /// Bir dosya bunu aşınca `.1.log` olur, öncekinin yerine geçer: art arda çöken servis diski doldurmasın.
    private let enCok: Int
    private let kilit = NSLock()

    init(klasor: URL = varsayilanKlasor, enCok: Int = 1 << 20) {
        self.klasor = klasor
        self.enCok = enCok
    }

    /// Yazmayı bekler: uygulama çökse ya da hemen kapansa da son satır dosyadadır.
    func yaz(_ metin: String, simdi: Date = .now) {
        let satir = "zaman=\(Self.zaman(simdi)) \(metin.replacingOccurrences(of: "\n", with: "\\n"))\n"
        kilit.withLock {
            let yol = klasor.appending(path: "uygulama-\(Self.gun(simdi)).log")
            if !FileManager.default.fileExists(atPath: yol.path) {
                try? FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
                eskileriSil(simdi)
            }
            // Dosya baştan dar izinle açılır; yerine konmuş bir bağlantı izlenmez.
            let tanitici = open(yol.path, O_WRONLY | O_CREAT | O_APPEND | O_NOFOLLOW | O_CLOEXEC, 0o600)
            guard tanitici >= 0 else { return }
            let tutamac = FileHandle(fileDescriptor: tanitici, closeOnDealloc: true)
            try? tutamac.write(contentsOf: Data(satir.utf8))
            if let boy = try? tutamac.offset(), boy > enCok {
                _ = rename(yol.path, yol.deletingPathExtension().path + ".1.log")
            }
        }
    }

    private func eskileriSil(_ simdi: Date) {
        guard let sinir = Calendar.current.date(byAdding: .day, value: 1 - Self.saklamaGunu, to: simdi) else { return }
        // Tarih adın içindedir ve metin olarak sıralanır.
        let enEski = "uygulama-\(Self.gun(sinir))"
        for ad in (try? FileManager.default.contentsOfDirectory(atPath: klasor.path)) ?? []
        where ad.hasPrefix("uygulama-") && ad.hasSuffix(".log") && ad < enEski {
            try? FileManager.default.removeItem(at: klasor.appending(path: ad))
        }
    }

    /// Servisin yazdığı biçim; iki dosya yan yana okunabilsin.
    static func zaman(_ an: Date) -> String {
        an.formatted(Date.ISO8601FormatStyle(timeZone: .current).year().month().day().time(includingFractionalSeconds: false).timeZone(separator: .colon))
    }

    static func gun(_ an: Date) -> String {
        an.formatted(Date.ISO8601FormatStyle(timeZone: .current).year().month().day())
    }
}
