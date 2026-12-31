import Foundation
import Testing
@testable import Yaver

/// Uyum testlerinin konuştuğu gerçek servis: Go'nun test ikilisi. `main()` ile aynı kodu koşar;
/// yalnızca Tailscale'i, Ekran Paylaşma'sı ve panosu sahtedir. Asıl ikili kullanılamaz, çünkü
/// Tailscale'i sabit yollarda arar ve geliştiricinin gerçek tailnet'inde kapı açardı.
enum UyumServisi {
    static let ikili = ProcessInfo.processInfo.environment["YAVER_UYUM_SERVISI"].map { URL(filePath: $0) }
    static let tmux = ["/opt/homebrew/bin/tmux", "/usr/local/bin/tmux"].first(where: FileManager.default.isExecutableFile)
}

/// Bir testin geçici klasörü, sahte tailnet'i ve yalıtılmış tmux sunucusu. Servis, kullanıcının ev
/// klasörünü, gerçek Tailscale'ini ve tmux oturumlarını görmez.
final class UyumOrtami {
    static let sahip = "kullanici@example.com"
    static let dns = "ornek-mac.tail1234.ts.net"
    /// Servis cihazı Tailscale'deki adresinden tanır.
    static let telefonIP = "100.64.0.3"
    /// Tailnet'te hiçbir cihazın olmayan adres.
    static let yabanciIP = "100.64.0.99"

    let klasor: URL
    /// Uygulamanın servis diye çalıştıracağı dosya. Uygulama servise bayrak vermez; onları bu ekler.
    let servis: URL
    let disKapi: Int
    let tmux: String?
    private let soket: String
    private let gozcu = Process()
    private let gozcuGirdisi = Pipe()

    /// - Parameters:
    ///   - gelistirme: Kapalıyken servis, uygulamanın açtığı gibi çalışır ve stdin kapanınca kapanır.
    ///   - tmuxlu: tmux kurulu değilse yok sayılır; o durumda tmux'suz davranış sınanır.
    ///   - sahteEkran: Servis, giriş yapılabilen sahte bir Ekran Paylaşma'ya bağlanır (hesabı `SahteEkran`'da).
    init(gelistirme: Bool, tmuxlu: Bool, onayAdresi: String? = nil, calisiyor: Bool = true, sahteEkran: Bool = false) throws {
        let ikili = try #require(UyumServisi.ikili)
        klasor = FileManager.default.temporaryDirectory.appending(path: "yaver-uyum-\(UUID().uuidString.prefix(8))")
        for alt in ["ev", "veri", "dosyalar", "serve", "gecici"] {
            try FileManager.default.createDirectory(at: klasor.appending(path: alt), withIntermediateDirectories: true)
        }
        disKapi = gelistirme ? 7456 : 7443
        servis = klasor.appending(path: "servis")
        soket = "yaver-uyum-\(klasor.lastPathComponent.suffix(8))"
        let gercekTmux = tmuxlu && gelistirme ? UyumServisi.tmux : nil
        tmux = gercekTmux == nil ? nil : klasor.appending(path: "tmux").path

        try Self.durum(calisiyor: calisiyor).write(to: klasor.appending(path: "serve/durum.json"), atomically: true, encoding: .utf8)
        if let onayAdresi {
            try onayAdresi.write(to: klasor.appending(path: "serve/onay"), atomically: true, encoding: .utf8)
        }
        if let gercekTmux {
            // Soketi unutan bir çağrı kullanıcının kendi sunucusuna gidemesin, hata versin.
            try betik("tmux", """
                [ "$1 $2 $3 $4" = "-L \(soket) -f /dev/null" ] || { echo "tmux yalıtılmamış: $*" >&2; exit 97; }
                exec '\(gercekTmux)' "$@"
                """)
        }
        var bayraklar = ["--veri", klasor.appending(path: "veri").path, "--port", "7767"]
        if gelistirme {
            bayraklar += ["--gelistirme", "--dis-kapi", "\(disKapi)", "--dosya-kok", klasor.appending(path: "dosyalar").path]
            if tmux != nil { bayraklar += ["--tmux-soket", soket] }
        }
        // Saat dilimi UTC değildir: yerel saatle yazılan bir zaman belli olsun.
        let ortam = [
            "HOME": klasor.appending(path: "ev").path, "TMPDIR": klasor.appending(path: "gecici").path,
            "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "LANG": "en_US.UTF-8", "SHELL": "/bin/sh", "TZ": "Europe/Istanbul",
            "YAVER_TEST_IKILI": "1", "YAVER_TEST_TAILSCALE": klasor.appending(path: "serve").path,
            "YAVER_TEST_TMUX": tmux ?? "", "YAVER_TEST_EKRAN": sahteEkran ? "sahte" : "", "GORACE": "atexit_sleep_ms=0",
        ].map { "'\($0)=\($1)'" }.joined(separator: " ")
        try betik("servis", """
            echo $$ >> '\(klasor.path)/surecler'
            exec env -i \(ortam) '\(ikili.path)' \(bayraklar.map { "'\($0)'" }.joined(separator: " "))
            """)

        // Test nasıl biterse bitsin (çökse de) arkada servis ve tmux sunucusu kalmasın.
        try betik("gozcu", """
            read -r son
            for p in $(cat '\(klasor.path)/surecler' 2>/dev/null); do
              case "$(ps -o command= -p "$p")" in '\(ikili.path)'*) kill "$p";; esac
            done
            \(gercekTmux.map { "'\($0)' -L '\(soket)' kill-server 2>/dev/null; rm -f \"/tmp/tmux-$(id -u)/\(soket)\"" } ?? "")
            rm -rf '\(klasor.path)'
            """)
        gozcu.executableURL = klasor.appending(path: "gozcu")
        gozcu.standardInput = gozcuGirdisi
        gozcu.standardOutput = FileHandle.nullDevice
        gozcu.standardError = FileHandle.nullDevice
        try gozcu.run()
    }

    deinit { try? gozcuGirdisi.fileHandleForWriting.close() }

    /// Kullanıcının terminalde kendi yazdığı bir tmux komutu gibi.
    func tmuxCalistir(_ argumanlar: String...) throws {
        let komut = Process()
        komut.executableURL = URL(filePath: try #require(tmux))
        komut.arguments = ["-L", soket, "-f", "/dev/null"] + argumanlar
        try komut.run()
        komut.waitUntilExit()
        #expect(komut.terminationStatus == 0, "tmux \(argumanlar)")
    }

    private func betik(_ ad: String, _ icerik: String) throws {
        let yol = klasor.appending(path: ad)
        try "#!/bin/sh\n\(icerik)\n".write(to: yol, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o700], ofItemAtPath: yol.path)
    }

    /// Açılan sahte `tailscale serve`'ün yönlendirdiği yerel kapı; gerçeği de bunu bilir.
    var yerelKapi: UInt16? {
        let serve = klasor.appending(path: "serve")
        let dosyalar = (try? FileManager.default.contentsOfDirectory(atPath: serve.path)) ?? []
        return dosyalar.filter { Int($0) != nil }
            .compactMap { try? String(contentsOf: serve.appending(path: $0), encoding: .utf8) }
            .compactMap { UInt16($0.split(separator: ":").last ?? "") }.first
    }

    private static func durum(calisiyor: Bool) -> String {
        """
        {"BackendState":"\(calisiyor ? "Running" : "Stopped")",
         "Self":{"ID":"nMac","DNSName":"\(dns).","TailscaleIPs":["100.64.0.1"],"OS":"macOS","UserID":1,"Online":true},
         "Peer":{"a":{"ID":"nLinux","DNSName":"ornek-linux.tail1234.ts.net.","TailscaleIPs":["100.64.0.2"],"OS":"linux","UserID":1,"Online":true},
                 "b":{"ID":"nTel","HostName":"Örnek Telefon","TailscaleIPs":["\(telefonIP)","fd7a:115c:a1e0::3"],"OS":"iOS","UserID":1,"LastSeen":"2026-12-20T09:08:07.5Z"}},
         "User":{"1":{"ID":1,"LoginName":"\(sahip)"}},"MagicDNSSuffix":"tail1234.ts.net","CertDomains":["\(dns)"]}
        """
    }
}

/// Servisin test ikilisindeki sahte Ekran Paylaşma'nın kabul ettiği tek hesap
/// (yaver-servis/internal/ekran/sahterfb).
enum SahteEkran {
    static let kullanici = "mac-kullanicisi"
    static let parola = "çok-Gizli:Parola 7"
    static let giris = EkranGirisi(kullanici: kullanici, parola: Data(parola.utf8))
}

/// Telefonun yerine geçer: `tailscale serve`'ün eklediği başlıklarla servise bağlanır. `URLSession`
/// `Host` başlığını değiştirtmediği için istek elle yazılır.
struct SahteTelefon: Sendable {
    let kapi: UInt16
    let disKapi: Int

    struct Hata: Error { let neden: String }

    /// JSON gövdeli POST; yanıtın gövdesi döner.
    func iste(
        _ yol: String, _ govde: [String: String], kimden: String = UyumOrtami.telefonIP, yontem: String = "POST"
    ) async throws -> (kod: Int, govde: [String: String]) {
        let veri = try JSONEncoder().encode(govde)
        let yanit = try await arkada {
            let soket = try ac("\(yontem) \(yol)", ["Content-Type": "application/json", "Content-Length": "\(veri.count)", "Connection": "close"], kimden, veri)
            defer { try? soket.close() }
            return try soket.readToEnd() ?? Data()
        }
        let parcalar = String(decoding: yanit, as: UTF8.self).components(separatedBy: "\r\n\r\n")
        // Gövdesiz yanıt (204) boş nesne sayılır.
        let metin = parcalar.dropFirst().first.flatMap { $0.isEmpty ? nil : $0 } ?? "{}"
        let nesne = try JSONSerialization.jsonObject(with: Data(metin.utf8)) as? [String: Any]
        return (Int(parcalar[0].split(separator: " ")[1]) ?? 0, (nesne ?? [:]).compactMapValues { $0 as? String })
    }

    /// Gövdesiz GET; yanıtın gövdesi ham gelir.
    func al(_ yol: String, kimden: String = UyumOrtami.telefonIP) async throws -> (kod: Int, govde: Data) {
        let yanit = try await arkada {
            let soket = try ac("GET \(yol)", ["Connection": "close"], kimden, Data())
            defer { try? soket.close() }
            return try soket.readToEnd() ?? Data()
        }
        let sinir = try yanit.range(of: Data("\r\n\r\n".utf8)) ?? { throw Hata(neden: "yanıt yarım") }()
        let bas = String(decoding: yanit[..<sinir.lowerBound], as: UTF8.self)
        return (Int(bas.split(separator: " ")[1]) ?? 0, Data(yanit[sinir.upperBound...]))
    }

    /// Terminal bağlantısı açar. Dönen soket açık kaldıkça telefon bağlıdır.
    func terminaleBaglan(oturum: String) async throws -> FileHandle {
        let bilet = try await iste("/api/bilet", ["tur": "terminal"]).govde["bilet"] ?? ""
        return try await arkada {
            let soket = try ac(
                "GET /ws/terminal?bilet=\(bilet)&oturum=\(oturum)",
                ["Upgrade": "websocket", "Connection": "Upgrade", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "MDEyMzQ1Njc4OWFiY2RlZg=="],
                UyumOrtami.telefonIP, Data())
            guard let ilk = try soket.read(upToCount: 12), String(decoding: ilk, as: UTF8.self) == "HTTP/1.1 101" else {
                throw Hata(neden: "terminal bağlantısı kurulamadı")
            }
            return soket
        }
    }

    enum EkranSonucu: Equatable, Sendable {
        /// Köprü Mac'e girdi ve telefona RFB selamını yolladı.
        case acildi
        /// Köprü bu kodla kapattı.
        case kapandi(Int)
    }

    /// Ekran bileti alır; `giris` biletle gelen "kayitli" ya da "sor"dur.
    func ekranBileti() async throws -> (bilet: String, giris: String) {
        let yanit = try await iste("/api/bilet", ["tur": "ekran"]).govde
        return (yanit["bilet"] ?? "", yanit["giris"] ?? "")
    }

    /// Uzak ekrana bağlanır ve giriş iletisini yollar; köprünün ilk yanıtını döndürür.
    /// - Parameter giris: Formdan yazılan hesap; `nil` ise Mac'teki kayıtlı giriş istenir.
    func ekranaGir(giris: EkranGirisi?, hatirla: Bool = true) async throws -> EkranSonucu {
        let bilet = try await ekranBileti().bilet
        var ileti: [String: Any] = ["tip": "giris", "kayitli": true]
        if let giris {
            ileti = ["tip": "giris", "kullanici": giris.kullanici, "parola": giris.parola.base64EncodedString(), "hatirla": hatirla]
        }
        let govde = try JSONSerialization.data(withJSONObject: ileti)
        return try await arkada {
            let soket = try ac(
                "GET /ws/ekran?bilet=\(bilet)",
                ["Upgrade": "websocket", "Connection": "Upgrade", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "MDEyMzQ1Njc4OWFiY2RlZg=="],
                UyumOrtami.telefonIP, Data())
            defer { try? soket.close() }
            func oku(_ adet: Int) throws -> Data {
                var veri = Data()
                while veri.count < adet {
                    guard let parca = try soket.read(upToCount: adet - veri.count), !parca.isEmpty else { throw Hata(neden: "ekran bağlantısı yarıda kesildi") }
                    veri += parca
                }
                return veri
            }
            // Yükseltme yanıtının başlıkları boş satırla biter.
            var bas = Data()
            while !bas.suffix(4).elementsEqual(Data("\r\n\r\n".utf8)) { bas += try oku(1) }
            guard String(decoding: bas.prefix(12), as: UTF8.self) == "HTTP/1.1 101" else { throw Hata(neden: "ekran bağlantısı kurulamadı") }

            // Tek parçalı, maskeli metin çerçevesi: tarayıcının yolladığı gibi.
            let maske: [UInt8] = [0x11, 0x22, 0x33, 0x44]
            guard govde.count <= 0xffff else { throw Hata(neden: "giriş iletisi çok uzun") }
            var cerceve = Data([0x81])
            cerceve += govde.count < 126 ? Data([0x80 | UInt8(govde.count)]) : Data([0x80 | 126, UInt8(govde.count >> 8), UInt8(govde.count & 0xff)])
            cerceve += Data(maske) + Data(govde.enumerated().map { $1 ^ maske[$0 % 4] })
            try soket.write(contentsOf: cerceve)

            // Servisin çerçeveleri maskesizdir ve burada hep 126 bayttan kısadır.
            while true {
                let baslik = try oku(2)
                let icerik = try oku(Int(baslik[1] & 0x7f))
                switch baslik[0] & 0x0f {
                case 0x2: return String(decoding: icerik, as: UTF8.self) == "RFB 003.008\n" ? .acildi : .kapandi(0)
                case 0x8: return .kapandi(icerik.count >= 2 ? Int(icerik[0]) << 8 | Int(icerik[1]) : 0)
                default: continue  // yoklama
                }
            }
        }
    }

    private func ac(_ satir: String, _ basliklar: [String: String], _ kimden: String, _ govde: Data) throws -> FileHandle {
        let tanitici = socket(AF_INET, SOCK_STREAM, 0)
        var adres = sockaddr_in()
        adres.sin_family = sa_family_t(AF_INET)
        adres.sin_port = kapi.bigEndian
        adres.sin_addr.s_addr = inet_addr("127.0.0.1")
        let sonuc = withUnsafePointer(to: &adres) {
            $0.withMemoryRebound(to: sockaddr.self, capacity: 1) { connect(tanitici, $0, socklen_t(MemoryLayout<sockaddr_in>.size)) }
        }
        let soket = FileHandle(fileDescriptor: tanitici, closeOnDealloc: true)
        guard sonuc == 0 else { throw Hata(neden: "servise bağlanılamadı: \(errno)") }
        let konak = "\(UyumOrtami.dns):\(disKapi)"
        let hepsi = basliklar.merging([
            "Host": konak, "X-Forwarded-Host": konak, "Origin": "https://\(konak)", "Tailscale-User-Login": UyumOrtami.sahip,
            "X-Forwarded-For": kimden,
        ]) { $1 }
        let bas = "\(satir) HTTP/1.1\r\n" + hepsi.map { "\($0): \($1)\r\n" }.joined() + "\r\n"
        try soket.write(contentsOf: Data(bas.utf8) + govde)
        return soket
    }

    /// Bekleyen okuma ana iş parçacığını tutmasın.
    private func arkada<T: Sendable>(_ is_: @escaping @Sendable () throws -> T) async throws -> T {
        try await withCheckedThrowingContinuation { devam in
            DispatchQueue.global().async { devam.resume(with: Result(catching: is_)) }
        }
    }
}

/// Koşul tutana dek bekler. Sınır cömerttir: yüklü koşucuda süreç açmak saniyeler sürer.
@MainActor @discardableResult
func uyumdaBekle<T>(_ ne: String, _ kosul: () throws -> T?) async throws -> T {
    let sonAn = ContinuousClock.now + .seconds(60)
    while ContinuousClock.now < sonAn {
        if let deger = try kosul() { return deger }
        try await Task.sleep(for: .milliseconds(5))
    }
    throw SahteTelefon.Hata(neden: "zaman doldu: \(ne)")
}
