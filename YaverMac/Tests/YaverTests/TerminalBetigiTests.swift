import Foundation
import Testing
@testable import Yaver

/// Betikler gerçekten çalıştırılır, ama ssh ve tmux yerine argümanlarını yazan sahteler durur;
/// hiçbir yere bağlanılmaz.
final class TerminalBetigiTests {
    private let kok: URL
    private var klasor: BetikKlasoru { BetikKlasoru(yol: kok.appending(path: "betikler")) }
    private let icerik: String

    init() throws {
        kok = FileManager.default.temporaryDirectory.appending(path: "yaver-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: kok, withIntermediateDirectories: true)
        icerik = TerminalBetigi.icerik(
            kullanici: try #require(KullaniciAdi("ornek")),
            makine: try #require(AnaMakineAdi("ornek-mac.tail1234.ts.net")))
    }

    deinit { try? FileManager.default.removeItem(at: kok) }

    @Test func icerikTamOlarakBudur() {
        #expect(icerik == #"""
            #!/bin/sh
            rm -f -- "$0"
            exec /usr/bin/ssh -t -- 'ornek@ornek-mac.tail1234.ts.net' 'exec /bin/sh -c '\''for t in tmux /opt/homebrew/bin/tmux /usr/local/bin/tmux; do if command -v "$t" >/dev/null 2>&1; then exec "$t" -u new-session -A -s yaver; fi; done; exec "${SHELL:-/bin/sh}" -l'\'''

            """#)
    }

    @Test func sshUcArgumaniAynenAlirVeBetikKendiniSiler() throws {
        let ssh = try sahte("ssh")
        let dosya = try klasor.yaz(icerik.replacing("/usr/bin/ssh", with: ssh.path))
        #expect(try calistir(dosya.path) == [
            "ssh", "-t", "--", "ornek@ornek-mac.tail1234.ts.net", TerminalBetigi.uzakKomut,
        ])
        #expect(!FileManager.default.fileExists(atPath: dosya.path))
    }

    @Test func uzaktakiOturumaBaglanir() throws {
        _ = try sahte("tmux", yer: "opt/homebrew/bin")
        let komut = TerminalBetigi.uzakKomut(oturum: try #require(OturumAdi("derleme-1")))
        #expect(try uzakKomutuCalistir(komut) == ["tmux", "-u", "attach-session", "-t", "=derleme-1"])
    }

    /// Homebrew'un tmux'u oturumsuz ssh'ın yolunda yoktur.
    @Test(arguments: ["yol", "opt/homebrew/bin", "usr/local/bin"])
    func tmuxVarsaOturumAcilir(yer: String) throws {
        _ = try sahte("tmux", yer: yer)
        #expect(try uzakKomutuCalistir() == ["tmux", "-u", "new-session", "-A", "-s", "yaver"])
    }

    @Test func tmuxYoksaOturumKabuguAcilir() throws {
        #expect(try uzakKomutuCalistir() == ["kabuk", "-l"])
    }

    @Test func tirnakIceridenKapatilamaz() throws {
        for metin in ["a'b", "'; id; '", "$(id) `id` \"x\" \\", "satır\nsonu", ""] {
            let ssh = try sahte("ssh")
            #expect(try calistir("/bin/sh", "-c", "\(ssh.path) \(TerminalBetigi.tirnakla(metin))x") == ["ssh", metin + "x"])
        }
    }

    @Test func klasorVeDosyaYalnizcaKullaniciyaAcik() throws {
        let ilk = try klasor.yaz("a")
        #expect(try izin(klasor.yol) == 0o700)
        #expect(try izin(ilk) == 0o700)
        #expect(ilk.pathExtension == "command")
        // Gevşetilmiş klasör yeniden daraltılır.
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: klasor.yol.path)
        let ikinci = try klasor.yaz("b")
        #expect(try izin(klasor.yol) == 0o700)
        #expect(ilk != ikinci)
        #expect(try String(contentsOf: ikinci, encoding: .utf8) == "b")
    }

    @Test func klasorunYerindeBaglantiVarsaYazilmazVeSilinmez() throws {
        let baska = kok.appending(path: "baska")
        try FileManager.default.createDirectory(at: baska, withIntermediateDirectories: false)
        try "x".write(to: baska.appending(path: "dosya"), atomically: true, encoding: .utf8)
        try FileManager.default.createSymbolicLink(at: klasor.yol, withDestinationURL: baska)
        #expect(throws: POSIXError.self) { try klasor.yaz("a") }
        klasor.temizle()
        #expect(try FileManager.default.contentsOfDirectory(atPath: baska.path) == ["dosya"])
    }

    @Test func eskiBetiklerTemizlenir() throws {
        klasor.temizle()  // klasör henüz yok
        _ = try klasor.yaz("a")
        _ = try klasor.yaz("b")
        klasor.temizle()
        #expect(try FileManager.default.contentsOfDirectory(atPath: klasor.yol.path).isEmpty)
    }

    @Test func varsayilanKlasorKullanicininGeciciKlasorundedir() {
        #expect(BetikKlasoru().yol.path.hasPrefix(FileManager.default.temporaryDirectory.path))
    }

    // MARK: Yardımcılar

    /// Adını ve argümanlarını, aralarına sıfır baytı koyarak yazan program.
    private func sahte(_ ad: String, yer: String = "yol") throws -> URL {
        let dosya = kok.appending(path: "\(yer)/\(ad)")
        try FileManager.default.createDirectory(
            at: dosya.deletingLastPathComponent(), withIntermediateDirectories: true)
        try "#!/bin/sh\nprintf '%s\\0' \(ad) \"$@\"\n".write(to: dosya, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: dosya.path)
        return dosya
    }

    /// Gerçek `/opt/homebrew` ve `/usr/local` bu Mac'in tmux'unu başlatırdı; yerlerine deneme klasörü geçer.
    private func uzakKomutuCalistir(_ uzak: String = TerminalBetigi.uzakKomut) throws -> [String] {
        let kabuk = try sahte("kabuk", yer: "kabuk")
        let komut = uzak
            .replacing("/opt/homebrew/bin", with: kok.appending(path: "opt/homebrew/bin").path)
            .replacing("/usr/local/bin", with: kok.appending(path: "usr/local/bin").path)
        return try calistir(
            "/bin/sh", "-c", komut, ortam: ["PATH": kok.appending(path: "yol").path, "SHELL": kabuk.path])
    }

    private func calistir(_ komut: String..., ortam: [String: String]? = nil) throws -> [String] {
        let surec = Process()
        let cikti = Pipe()
        surec.executableURL = URL(filePath: komut[0])
        surec.arguments = Array(komut.dropFirst())
        if let ortam { surec.environment = ortam }
        surec.standardOutput = cikti
        try surec.run()
        let veri = try cikti.fileHandleForReading.readToEnd() ?? Data()
        surec.waitUntilExit()
        return veri.split(separator: 0, omittingEmptySubsequences: false).dropLast().map { String(decoding: $0, as: UTF8.self) }
    }

    private func izin(_ yol: URL) throws -> Int {
        try #require(FileManager.default.attributesOfItem(atPath: yol.path)[.posixPermissions] as? Int)
    }
}
