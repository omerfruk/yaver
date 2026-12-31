import Foundation

/// Terminalde açılacak geçici `.command` dosyasının içeriği: uzak bir cihaz ya da bu
/// Mac'teki bir tmux oturumu.
///
/// `ssh://` bağlantısı kullanılmaz: başka bir uygulamaya atanmış olabilir ve uzak
/// komut taşıyamaz.
enum TerminalBetigi {
    /// Uzak cihazın oturum kabuğu fish ya da tcsh de olabilir; betik bu yüzden `sh`'a verilir.
    /// Oturumsuz ssh komutunun yolu kısadır, Homebrew'un klasörleri ayrıca aranır.
    static let uzakKomut = uzakKomut("new-session -A -s yaver", yoksa: #"exec "${SHELL:-/bin/sh}" -l"#)

    /// Var olan oturuma bağlanır; oturum bu arada bittiyse yenisi açılmaz, tmux söyler.
    static func uzakKomut(oturum: OturumAdi) -> String {
        uzakKomut(#"attach-session -t "=\#(oturum.metin)""#, yoksa: "echo tmux bulunamadi")
    }

    private static func uzakKomut(_ tmuxKomutu: String, yoksa: String) -> String {
        """
        exec /bin/sh -c 'for t in tmux /opt/homebrew/bin/tmux /usr/local/bin/tmux; do \
        if command -v "$t" >/dev/null 2>&1; then exec "$t" -u \(tmuxKomutu); fi; done; \
        \(yoksa)'
        """
    }

    /// Değişken parçalar yalnızca denetlenmiş türlerle gelir; tırnak ikinci güvencedir.
    /// `--`, hedefin hiçbir koşulda ssh seçeneği sanılmamasını sağlar.
    static func icerik(kullanici: KullaniciAdi, makine: AnaMakineAdi, oturum: OturumAdi? = nil) -> String {
        """
        #!/bin/sh
        rm -f -- "$0"
        exec /usr/bin/ssh -t -- \(tirnakla("\(kullanici.metin)@\(makine.metin)")) \(tirnakla(oturum.map { uzakKomut(oturum: $0) } ?? uzakKomut))

        """
    }

    /// Hedefin başındaki `=` tam eşleşme ister; onsuz tmux "is" yazılınca "is-2"ye de bağlanır.
    static func icerik(tmux: TmuxYolu, oturum: OturumAdi) -> String {
        """
        #!/bin/sh
        rm -f -- "$0"
        exec \(tirnakla(tmux.metin)) -u attach-session -t \(tirnakla("=" + oturum.metin))

        """
    }

    /// Öbür Mac'te başka bir uygulamada açık duran terminal: servisin kendisi, telefonun kullandığı uçtan
    /// bağlanır. Açılamazsa nedenini yazar; pencere onu okutmadan kapanmasın.
    static func icerik(servis: URL, makine: AnaMakineAdi, pencere: PencereKimligi) -> String {
        """
        #!/bin/sh
        rm -f -- "$0"
        \(tirnakla(servis.path)) pencere \(tirnakla(makine.metin)) \(tirnakla(pencere.metin)) && exit
        printf '\\nKapatmak için Enter’a bas. '
        read -r _

        """
    }

    static func tirnakla(_ metin: String) -> String {
        "'" + metin.replacing("'", with: #"'\''"#) + "'"
    }
}

/// Betiklerin yazıldığı, yalnızca bu kullanıcının girebildiği klasör.
struct BetikKlasoru: Sendable {
    var yol = FileManager.default.temporaryDirectory.appending(path: "com.omerfruk.yaver.terminal")

    func yaz(_ icerik: String) throws -> URL {
        if mkdir(yol.path, 0o700) != 0 {
            guard errno == EEXIST else { throw Self.hata() }
            // Aynı adla önceden bırakılmış bir bağlantı ya da yabancı klasör kullanılmaz.
            guard bizim else { throw POSIXError(.EPERM) }
            guard chmod(yol.path, 0o700) == 0 else { throw Self.hata() }
        }
        let dosya = yol.appending(path: "yaver-\(UUID().uuidString.lowercased()).command")
        // Dosya baştan dar izinle ve yalnızca yoksa açılır; sonradan daraltmak arada bir
        // an bırakırdı.
        let tanitici = open(dosya.path, O_WRONLY | O_CREAT | O_EXCL | O_NOFOLLOW | O_CLOEXEC, 0o700)
        guard tanitici >= 0 else { throw Self.hata() }
        let tutamac = FileHandle(fileDescriptor: tanitici, closeOnDealloc: true)
        do {
            try tutamac.write(contentsOf: Data(icerik.utf8))
            try tutamac.close()
        } catch {
            unlink(dosya.path)
            throw error
        }
        return dosya
    }

    /// Betik çalışınca kendini siler; terminal onu hiç çalıştırmadıysa dosya kalır.
    func temizle() {
        guard bizim else { return }
        let eskiler = (try? FileManager.default.contentsOfDirectory(at: yol, includingPropertiesForKeys: nil)) ?? []
        for dosya in eskiler { try? FileManager.default.removeItem(at: dosya) }
    }

    private var bizim: Bool {
        var bilgi = stat()
        return lstat(yol.path, &bilgi) == 0 && bilgi.st_mode & S_IFMT == S_IFDIR && bilgi.st_uid == getuid()
    }

    private static func hata() -> POSIXError { POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO) }
}
