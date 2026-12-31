import Foundation

/// `yaver-servis` ikilisinin yerini bulur.
enum ServisYolu {
    static func bul(
        ortam: [String: String] = ProcessInfo.processInfo.environment,
        uygulamaIkilisi: URL? = Bundle.main.executableURL,
        calistirilabilir: (URL) -> Bool = { FileManager.default.isExecutableFile(atPath: $0.path) }
    ) -> URL? {
        // Yol elle verildiyse başkasına düşülmez: yanlış yazılmış bir yol sessizce
        // paketteki servisi çalıştırıp geliştiriciyi yanıltırdı.
        if let yol = ortam["YAVER_SERVIS_YOLU"], !yol.isEmpty {
            let url = URL(fileURLWithPath: yol)
            return calistirilabilir(url) ? url : nil
        }
        return adaylar(uygulamaIkilisi: uygulamaIkilisi).first(where: calistirilabilir)
    }

    private static func adaylar(uygulamaIkilisi: URL?) -> [URL] {
        var adaylar: [URL] = []
        if let uygulamaIkilisi {
            adaylar.append(uygulamaIkilisi.deletingLastPathComponent().appending(path: "yaver-servis"))
        }
        // `#filePath` derleyenin ev klasörünü ikiliye yazar; dağıtılan ikiliye girmesin.
        #if DEBUG
        let repo = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()  // Servis
            .deletingLastPathComponent()  // Yaver
            .deletingLastPathComponent()  // Sources
            .deletingLastPathComponent()  // YaverMac
            .deletingLastPathComponent()
        adaylar.append(repo.appending(path: "yaver-servis/yaver-servis"))
        #endif
        return adaylar
    }
}
