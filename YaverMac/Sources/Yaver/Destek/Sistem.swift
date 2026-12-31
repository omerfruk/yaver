import AppKit
import Security
import UniformTypeIdentifiers

/// Uygulamanın dışına çıkan bütün işler: başka uygulama ya da adres açmak ve terminal
/// betiği yazmak. Testler gerçek uygulama açmasın diye protokolün arkasındadır.
@MainActor
protocol Sistem {
    func uygulamaYolu(paketKimligi: String) -> URL?
    /// Adresi açacak uygulama; yoksa `nil`.
    func acacakUygulama(_ adres: URL) -> URL?
    /// Yolda çalıştırılabilir bir dosya var mı; klasör sayılmaz.
    func calistirilabilir(_ yol: String) -> Bool
    func ac(_ adres: URL) async -> Bool
    func ac(_ dosya: URL, uygulama: URL) async -> Bool
    func betikYaz(_ icerik: String) throws -> URL
    func eskiBetikleriTemizle()
    /// Ekran Paylaşma'nın bu makine için parolasını sakladığı hesapların adları, en yenisi başta.
    func ekranHesaplari(_ makine: String) async -> [String]
    /// Dosyanın kaydedileceği yeri kullanıcıya sorar; vazgeçerse `nil`.
    func kaydedilecekYer(_ ad: String) async -> URL?
    func finderdaGoster(_ dosya: URL)
}

struct MacSistemi: Sistem {
    private let betikler = BetikKlasoru()

    func uygulamaYolu(paketKimligi: String) -> URL? {
        NSWorkspace.shared.urlForApplication(withBundleIdentifier: paketKimligi)
    }

    func acacakUygulama(_ adres: URL) -> URL? {
        NSWorkspace.shared.urlForApplication(toOpen: adres)
    }

    func calistirilabilir(_ yol: String) -> Bool {
        var bilgi = stat()
        return stat(yol, &bilgi) == 0 && bilgi.st_mode & S_IFMT == S_IFREG && access(yol, X_OK) == 0
    }

    func ac(_ adres: URL) async -> Bool {
        do {
            _ = try await NSWorkspace.shared.open(adres, configuration: NSWorkspace.OpenConfiguration())
            return true
        } catch {
            Kayit.uygulama.error("Adres açılamadı: \(error)")
            return false
        }
    }

    func ac(_ dosya: URL, uygulama: URL) async -> Bool {
        do {
            _ = try await NSWorkspace.shared.open(
                [dosya], withApplicationAt: uygulama, configuration: NSWorkspace.OpenConfiguration())
            return true
        } catch {
            Kayit.uygulama.error("Terminal açılamadı: \(error)")
            return false
        }
    }

    func betikYaz(_ icerik: String) throws -> URL { try betikler.yaz(icerik) }
    func eskiBetikleriTemizle() { betikler.temizle() }

    func kaydedilecekYer(_ ad: String) async -> URL? {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = ad
        panel.allowedContentTypes = [.plainText]
        panel.directoryURL = .downloadsDirectory
        // `runModal` değil: ana kuyruktaki işler, servisin iletileri de, panel kapanana dek beklerdi.
        let yanit = if let pencere = NSApp.keyWindow { await panel.beginSheetModal(for: pencere) } else { await panel.begin() }
        return yanit == .OK ? panel.url : nil
    }

    func finderdaGoster(_ dosya: URL) { NSWorkspace.shared.activateFileViewerSelecting([dosya]) }

    /// Yalnızca kaydın öznitelikleri istenir. Parola istenseydi macOS kullanıcıya izin sorardı;
    /// gerek de yok, onu Ekran Paylaşma kendisi okur.
    func ekranHesaplari(_ makine: String) async -> [String] {
        await Task.detached {
            // Kayıt türü `vnc`'nin genel bir sabiti yoktur; aynı makinenin dosya paylaşma kaydı kapıyla ayrılır.
            let sorgu: [CFString: Any] = [
                kSecClass: kSecClassInternetPassword, kSecAttrServer: makine, kSecAttrPort: 5900,
                kSecMatchLimit: kSecMatchLimitAll, kSecReturnAttributes: true,
            ]
            var bulunan: CFTypeRef?
            let sonuc = SecItemCopyMatching(sorgu as CFDictionary, &bulunan)
            if sonuc != errSecSuccess, sonuc != errSecItemNotFound {
                Kayit.uygulama.error("Ekran Paylaşma hesabı aranamadı: \(sonuc)")
            }
            func tarih(_ kayit: [CFString: Any]) -> Date { kayit[kSecAttrModificationDate] as? Date ?? .distantPast }
            return (bulunan as? [[CFString: Any]] ?? [])
                .sorted { tarih($0) > tarih($1) }
                .compactMap { $0[kSecAttrAccount] as? String }
        }.value
    }
}
