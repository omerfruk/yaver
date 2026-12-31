import Foundation

/// Kullanıcının bir sorunu bildirirken geliştiriciye gönderebileceği tek metin dosyası: Mac'in ve Yaver'in
/// o anki hâli, ardından uygulamanın ve servisin bütün kayıtları. Dosyayı kullanıcı kaydeder ve gönderir;
/// Yaver hiçbir yere yollamaz.
struct KayitAktarimi: Sendable {
    var klasor = KayitDosyasi.varsayilanKlasor

    static func dosyaAdi(_ simdi: Date) -> String { "Yaver-kayitlari-\(KayitDosyasi.gun(simdi)).txt" }

    func metin(ozet: String, gizlenecek: KayitGizleyici.Bilinen) -> String {
        let dosyalar = kayitlar()
        let gizleyici = KayitGizleyici(gizlenecek, kayitlar: dosyalar.map(\.icerik))
        let govde = dosyalar.map { "== \($0.ad) ==\n\($0.icerik)" }
        return ([ozet] + (govde.isEmpty ? ["Kayıt dosyası yok.\n"] : govde)).map(gizleyici.gizle).joined(separator: "\n")
    }

    /// Eskiden yeniye. Yalnızca Yaver'in adlandırdığı dosyalar: klasöre konmuş başka bir şey gitmesin.
    private func kayitlar() -> [(ad: String, icerik: String)] {
        let adlar = (try? FileManager.default.contentsOfDirectory(atPath: klasor.path)) ?? []
        return adlar.compactMap { ad -> (sira: String, ad: String)? in
            guard let parca = ad.wholeMatch(of: /(uygulama|yaver)-(\d{4}-\d\d-\d\d)(\.1)?\.log/) else { return nil }
            // Aynı günün ".1" dosyası öbüründen eskidir.
            return ("\(parca.2) \(parca.1) \(parca.3 == nil ? 1 : 0)", ad)
        }
        .sorted { $0.sira < $1.sira }
        .compactMap { dosya in
            (try? Data(contentsOf: klasor.appending(path: dosya.ad))).map { (dosya.ad, String(decoding: $0, as: UTF8.self)) }
        }
    }
}

/// Kişiyi ve ağını ele veren her şeyi örter. Cihazların yerine numara gelir: hangi olayın hangi cihazda
/// olduğu yine izlenebilsin.
struct KayitGizleyici {
    /// Uygulamanın o an bildikleri. Eski cihazlarınki kayıtların kendisinden bulunur.
    struct Bilinen: Sendable {
        var macAdi = ""
        var kullanici = NSUserName()
        var tamAd = NSFullUserName()
        var cihazlar: [(ad: String, id: String)] = []
    }

    private let takma: [String: String]
    private let adlar: NSRegularExpression?

    init(_ bilinen: Bilinen, kayitlar: [String]) {
        var takma: [String: String] = [:]
        var sayi = 0
        func ekle(_ ad: String, _ id: String) {
            let parcalar = [id, ad].filter { !$0.isEmpty }.map { $0.lowercased() }
            guard !parcalar.isEmpty else { return }
            let yerine = parcalar.lazy.compactMap { takma[$0] }.first ?? {
                sayi += 1
                return "cihaz-\(sayi)"
            }()
            for parca in parcalar where takma[parca] == nil { takma[parca] = yerine }
        }
        if !bilinen.macAdi.isEmpty { takma[bilinen.macAdi.lowercased()] = "bu-mac" }
        for cihaz in bilinen.cihazlar { ekle(cihaz.ad, cihaz.id) }
        for kayit in kayitlar {
            for satir in kayit.matches(of: /\ cihaz=(?:"((?:\\.|[^"\\])*)"|(\S+))(?: cihazId=(\S+))?/) {
                ekle(String(satir.1 ?? satir.2 ?? ""), String(satir.3 ?? ""))
            }
        }
        for kisi in [bilinen.kullanici, bilinen.tamAd] where !kisi.isEmpty { takma[kisi.lowercased()] = takma[kisi.lowercased()] ?? "[kullanıcı]" }
        self.takma = takma
        // Uzun ad önce denenir: "ofis" "ofis-mac"in içinden yenmesin. Sözcüğün parçası olan ad sayılmaz.
        let secenekler = takma.keys.sorted { ($0.count, $0) > ($1.count, $1) }.map(NSRegularExpression.escapedPattern).joined(separator: "|")
        adlar = secenekler.isEmpty ? nil : try? NSRegularExpression(
            pattern: #"(?<![\p{L}\p{N}_-])(?:"# + secenekler + #")(?![\p{L}\p{N}_-])"#, options: [.caseInsensitive])
    }

    func gizle(_ metin: String) -> String {
        var metin = metin
        // Onay sayfasının adresi, açana Tailscale hesabında işlem yaptırır.
        metin.replace(/(https:\/\/login\.tailscale\.com\/)[^\s"\\]+/) { "\($0.1)[gizli]" }
        metin.replace(/[\w.+%-]+@[\w-]+(?:\.[\w-]+)+/, with: "[e-posta]")
        metin.replace(/(?:[\w-]+\.)+ts\.net/.ignoresCase(), with: "[adres].ts.net")
        metin.replace(/\/Users\/[^\/\s"\\]+/, with: "~")
        metin.replace(/\d{1,3}(?:\.\d{1,3}){3}/) { Self.yerel($0.output) ? String($0.output) : "[ip]" }
        // Saatler de iki noktalıdır; adres olup olmadığına sistem karar verir.
        metin.replace(/[0-9A-Fa-f]*:[0-9A-Fa-f:]+/) { aday in
            var adres = in6_addr()
            let gecerli = inet_pton(AF_INET6, String(aday.output), &adres) == 1
            return gecerli && !Self.yerel(aday.output) ? "[ip]" : String(aday.output)
        }
        // Oturuma kullanıcı ad verebilir; servisin kendi verdikleri bir şey söylemez.
        metin.replace(/( (?:oturum|yeni)=)(?:"(?:\\.|[^"\\])*"|\S+)/) { alan in
            alan.output.0.contains(/=oturum-\d+$/) ? String(alan.output.0) : "\(alan.output.1)[ad]"
        }
        return adlariDegistir(metin)
    }

    private static func yerel(_ adres: Substring) -> Bool { adres.hasPrefix("127.") || adres == "0.0.0.0" || adres == "::1" || adres == "::" }

    private func adlariDegistir(_ metin: String) -> String {
        guard let adlar else { return metin }
        let tam = metin as NSString
        var sonuc = "", konum = 0
        for bulunan in adlar.matches(in: metin, range: NSRange(location: 0, length: tam.length)) {
            sonuc += tam.substring(with: NSRange(location: konum, length: bulunan.range.location - konum))
            sonuc += takma[tam.substring(with: bulunan.range).lowercased()] ?? "[ad]"
            konum = NSMaxRange(bulunan.range)
        }
        return sonuc + tam.substring(from: konum)
    }
}

extension UygulamaDurumu {
    /// Dışa aktarılan kayıtların başı: geliştiricinin yoksa tek tek soracağı şeyler.
    func kayitOzeti(simdi: Date = .now, bilgi: [String: Any]? = Bundle.main.infoDictionary) -> String {
        let cihazlar = cihazListesi.cihazlar
        let satirlar: [(ad: String, deger: String?)] = [
            ("Alındı", KayitDosyasi.zaman(simdi)),
            ("Yaver", "\(UygulamaSurumu.metin(bilgi)), servis \(erisim.surum ?? "bilinmiyor")"),
            ("Yer", Bundle.main.bundlePath),
            ("Mac", "\(BuMac.model ?? "bilinmiyor"), macOS \(ProcessInfo.processInfo.operatingSystemVersionString)"),
            ("Servis", "\(servis)"),
            ("Uzaktan erişim", "istenen \(erisim.erisim ? "açık" : "kapalı"), durum \(erisim.asama.rawValue), bağlı \(erisim.bagliSayisi)"),
            ("Kurulum", kurulum.maddeler?.map { "\($0.id) \($0.durum.rawValue)" }.joined(separator: ", ")),
            ("Cihazlar", cihazlar.map { "\($0.count), açık \($0.count(where: \.acik))" }),
            ("Son hata", sonHata ?? cihazListesi.hata),
        ]
        return "Yaver kayıtları\nCihaz adları, adresler ve kullanıcı adı gizlendi. Aynı numara hep aynı cihazdır.\n\n"
            + satirlar.compactMap { satir in satir.deger.map { "\(satir.ad): \($0)\n" } }.joined()
    }
}
