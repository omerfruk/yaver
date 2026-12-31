import AppKit
import SwiftUI
import Testing
@testable import Yaver

@Suite(.serialized)
@MainActor
struct SayfaGorunumuTests {
    enum Ornek: String, CaseIterable {
        case cihazlar, ucKart, yansitmaYok, uzunAdlar, tekCihaz, cokCihaz, cihazYok, darPencere, genisPencere, bagli, kullaniciAdi, erisimHatasi, kurulumEksik
        case ajanlar, ajanYok, kartinAjanlari, buMacinAjanlari
        case oturumlar, oturumYok, oturumAdi, oturumYeniAd, acikTerminaller
        case kurulumYukleniyor, kurulumTamam, kurulumKarisik, kurulumYanitsiz, kurulumBaslatilamadi, kurulumSonra
        case ayarlar, girisKayitli, ayarlarAcik, ayarOnay, ayarHata, itermYok, yeniSurum, surumKapali

        var sayfa: PencereSayfasi {
            switch self {
            case .cihazlar, .ucKart, .yansitmaYok, .uzunAdlar, .tekCihaz, .cokCihaz, .cihazYok, .darPencere, .genisPencere, .bagli, .kullaniciAdi, .erisimHatasi, .kurulumEksik, .kartinAjanlari, .buMacinAjanlari: .cihazlar
            case .ajanlar, .ajanYok: .ajanlar
            case .oturumlar, .oturumYok, .oturumAdi, .oturumYeniAd, .acikTerminaller: .oturumlar
            case .kurulumYukleniyor, .kurulumTamam, .kurulumKarisik, .kurulumYanitsiz, .kurulumBaslatilamadi, .kurulumSonra: .kurulum
            case .ayarlar, .girisKayitli, .ayarlarAcik, .ayarOnay, .ayarHata, .itermYok, .yeniSurum, .surumKapali: .ayarlar
            }
        }
    }

    private static let cihazlar = [
        TailnetCihazi(id: "mini", ad: "ev-mac-mini", dnsAdi: "ev.tail1234.ts.net", tur: .mac, acik: true),
        TailnetCihazi(id: "studyo", ad: "Stüdyo", dnsAdi: "studyo.tail1234.ts.net", tur: .mac, acik: true),
        TailnetCihazi(id: "linux", ad: "ornek-linux", dnsAdi: "linux.tail1234.ts.net", tur: .linux, acik: true),
        TailnetCihazi(id: "tel", ad: "ornek-iphone", tur: .iOS, acik: true),
        TailnetCihazi(id: "uzun", ad: "şükrünün-üst-kattaki-çalışma-odasındaki-macbook-pro", tur: .mac, sonGorulme: .now - 3 * 3600),
    ]

    /// Her durumdan bir ajan, iki Mac'te; biri uzun adlı.
    private static let macAjanlari = [
        MacAjanlari(buMac: true, ajanlar: [
            Ajan(id: "1", program: "claude", durum: .calisiyor, baslik: "Ajan listesi", proje: "yaver", zaman: .now - 700),
            Ajan(id: "2", program: "codex", yer: .terminal(OturumAdi("derleme")!), durum: .acik, baslik: "derleme", proje: "takvim", zaman: .now - 2100),
            Ajan(id: "3", program: "antigravity", durum: .bitti, baslik: "Sürüm notları", proje: "yaver", zaman: .now - 5 * 3600),
        ]),
        MacAjanlari(cihaz: "mini", ajanlar: [
            Ajan(id: "4", program: "codex", durum: .bekliyor, baslik: "Giriş ekranı düzeltmesi", proje: "magaza", zaman: .now - 130),
            Ajan(id: "5", program: "opencode", durum: .calisiyor, baslik: "Testleri hızlandır, sonra uzun adları satıra sığacak biçimde kısalt", proje: "cok-uzun-adli-bir-proje", zaman: .now),
        ]),
    ]

    /// Bu Mac'te bir pencere; öbüründe her türden, düğmenin arkasında kalanlarla.
    private static let acikTerminaller = [
        MacAjanlari(buMac: true, pencereler: [Pencere(id: "pencere-1", program: "vim", klasor: "takvim", uygulama: "Terminal", zaman: .now - 700)]),
        MacAjanlari(cihaz: "mini", oturumlar: [Oturum(ad: OturumAdi("derleme")!, hareket: .now - 1500, bagli: 1)], pencereler: [
            Pencere(id: "pencere-2", program: "claude", ajan: "claude", durum: .bitti, baslik: "Giriş ekranı düzeltmesi", klasor: "magaza", zaman: .now - 130),
            Pencere(id: "pencere-3", program: "sunucu.js", klasor: "cok-uzun-adli-bir-proje", zaman: .now - 2500),
        ] + (4...9).map { Pencere(id: "pencere-\($0)", program: "zsh", kabuk: true, klasor: "proje-\($0)", zaman: .now - Double($0) * 3000) }),
    ]

    private static let uzunAd = "Şükrü’nün Üst Kattaki Çalışma Odasındaki Eski MacBook Pro 16 İnç (2019), Balkon Tarafı"

    private func gorunum(_ ornek: Ornek) -> some View {
        _ = NSApplication.shared
        let durum = UygulamaDurumu(macAdi: ornek == .uzunAdlar ? Self.uzunAd : "Örnek Mac")
        durum.isle(.durum(ErisimDurumu(
            erisim: true, asama: .acik, adres: "https://ornek-mac.tail1234.ts.net:7443", bagliSayisi: ornek == .bagli ? 1 : 0,
            surum: "0.1.0")))
        durum.isle(.cihazlar(Self.cihazlar))
        let oturumlar: [Oturum] = (0..<7).map { sira in
            let an = Date.now.addingTimeInterval(-Double(sira) * 9000 - 100)
            return Oturum(ad: OturumAdi("oturum-\(sira)")!, olusturma: an, bagli: sira == 0 ? 1 : 0, bizim: sira % 2 == 0)
        }
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: oturumlar)))
        durum.isle(.bagliCihazlar([BagliCihaz(id: "tel", ad: "ornek-iphone", tur: .iOS, baglantilar: [.init(tur: "ekran", baslangic: .now - 750)])]))
        let ayarlar = Ayarlar(depo: BellekDeposu())
        let oge = SahteGirisOgesi()
        let sistem = SahteSistem(
            kurulular: Set(["com.apple.Terminal", "com.googlecode.iterm2"] + (ornek == .yansitmaYok ? [] : ["com.apple.ScreenContinuity"])))
        sistem.yollar = [
            "com.apple.Terminal": "/System/Applications/Utilities/Terminal.app",
            "com.googlecode.iterm2": "/Applications/iTerm.app",
        ]
        let acilis = AcilistaBaslat(oge: oge)
        switch ornek {
        case .uzunAdlar:
            durum.isle(.cihazlar(Self.cihazlar.map {
                var uzun = $0
                uzun.ad = "\($0.ad)-\(Self.uzunAd.lowercased())"
                return uzun
            }))
            durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik, bagliSayisi: 1)))
            durum.isle(.bagliCihazlar([BagliCihaz(id: "1", ad: Self.uzunAd, tur: .mac)]))
        case .ucKart:
            durum.isle(.cihazlar(Self.cihazlar.filter { ["mini", "tel", "uzun"].contains($0.id) }))
            durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: [])))
        case .tekCihaz: durum.isle(.cihazlar(Array(Self.cihazlar.prefix(1))))
        case .cihazlar, .yansitmaYok, .darPencere, .genisPencere, .bagli, .oturumlar, .kurulumYukleniyor, .ayarlar, .yeniSurum: break
        case .cokCihaz:
            durum.isle(.cihazlar((1...14).map {
                TailnetCihazi(id: "\($0)", ad: "ornek-linux-\($0)", dnsAdi: "l\($0).tail1234.ts.net", tur: .linux, acik: $0 < 10)
            }))
        case .cihazYok: durum.isle(.cihazlar([]))
        case .ajanYok: break
        case .ajanlar, .kartinAjanlari, .buMacinAjanlari:
            durum.isle(.ajanlar(Self.macAjanlari))
            if ornek != .ajanlar { durum.ajanlariAcKapat(ornek == .kartinAjanlari ? "mini" : AjanSatiri.buMac) }
        case .kullaniciAdi: durum.cihazEki = .kullaniciAdi(cihazID: "studyo", hata: nil)
        case .erisimHatasi:
            durum.isle(.durum(ErisimDurumu(erisim: true, asama: .hata)))
            durum.isle(.hata(mesaj: "Uzaktan erişim açılamadı. Birazdan yeniden dene."))
        case .kurulumEksik:
            durum.isle(.durum(ErisimDurumu(erisim: false)))
            durum.isle(.kurulum(KurulumOrnegi.kapali.maddeler))
        case .oturumYok: durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: [])))
        case .oturumAdi: durum.oturumEki = .adVer(hata: OturumAdi.kusur("iş 1"))
        case .oturumYeniAd: durum.oturumEki = .yeniAd(OturumAdi("oturum-2")!, hata: nil)
        case .acikTerminaller:
            durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: Array(oturumlar.prefix(1)))))
            durum.isle(.ajanlar(Self.acikTerminaller))
        case .girisKayitli: durum.ekranGirisiDegisti("ornek")
        case .kurulumTamam: durum.isle(.kurulum(KurulumOrnegi.tamam.maddeler))
        case .kurulumKarisik: durum.isle(.kurulum(KurulumOrnegi.httpsKapali.maddeler))
        case .kurulumSonra:
            ayarlar.kurulumTamamlandi = true
            durum.isle(.kurulum(KurulumOrnegi.kapali.maddeler))
        case .kurulumYanitsiz:
            _ = durum.kurulumIstendi(simdi: .now - KurulumDenetimi.sabir)
            _ = durum.kurulumIstendi()
        case .kurulumBaslatilamadi:
            durum.servis = .baslatilamadi(neden: "Yaver’in arka plan servisi bulunamadı. Uygulamayı yeniden kur.")
        case .surumKapali: ayarlar.surumDenetimi = false
        case .ayarlarAcik:
            acilis.degistir(true)
            ayarlar.uyanikTut = true
            ayarlar.terminalUygulamasi = .iterm
        case .ayarOnay:
            oge.sonraki = .onayGerekli
            acilis.degistir(true)
        case .ayarHata:
            oge.hata = NSError(domain: AcilistaBaslat.hataAlani, code: 2)
            oge.uygulamalarKlasorunde = false
            acilis.degistir(true)
        case .itermYok:
            ayarlar.terminalUygulamasi = .iterm
            sistem.kurulular = ["com.apple.Terminal"]
        }
        let gezinme = Gezinme()
        gezinme.sayfa = ornek.sayfa
        let boy = boy(ornek)
        return AnaPencereGorunumu(
            durum: durum, servis: ServisYoneticisi(durum: durum),
            acici: CihazAcici(durum: durum, sistem: sistem, ayarlar: ayarlar, macKullanicisi: "ornek"), acilis: acilis,
            surumDenetimi: .ornek(ornek == .yeniSurum ? "0.3.0" : "0.2.0", simdiki: "0.2.0", ayarlar: ayarlar), gezinme: gezinme)
            .frame(width: boy.width, height: boy.height)
            // Sistemin camı ekran dışında çizilemez (bkz. `GorunumTests`).
            .environment(\.eskiGorunum, true)
    }

    private func boy(_ ornek: Ornek) -> CGSize {
        switch ornek {
        case .darPencere: Olcu.enKucukPencere
        case .genisPencere: CGSize(width: 1500, height: 900)
        default: Olcu.pencereBoyu
        }
    }

    /// Öbürleri aynı yüzeylerin başka hâlleridir; gözle bakmak için çizilir, süreyi uzatmasın.
    nonisolated private static let cizilecekler: [Ornek] = Cizim.klasor != nil
        ? Ornek.allCases : [.uzunAdlar, .kullaniciAdi, .oturumAdi, .girisKayitli, .kurulumKarisik, .kurulumYanitsiz, .ayarHata, .ajanlar, .acikTerminaller, .kartinAjanlari]

    @Test(arguments: cizilecekler, [NSAppearance.Name.aqua, .darkAqua])
    func cizilir(ornek: Ornek, gorunum: NSAppearance.Name) throws {
        try Cizim.ciz(NSHostingView(rootView: self.gorunum(ornek)), gorunum, ad: "sayfa-\(ornek.rawValue)")
    }

    @Test(arguments: [NSAppearance.Name.aqua, .darkAqua])
    func telefondaAcCizilir(gorunum: NSAppearance.Name) throws {
        let adres = try #require(URL(string: "https://ornek-mac.tail1234.ts.net:7443/"))
        let resim = try Cizim.ciz(NSHostingView(rootView: TelefondaAcGorunumu(adres: adres)), gorunum, ad: "telefonda-ac")
        #expect(resim.cgImage.flatMap(QRKoduTests.oku) == adres.absoluteString, "koyu görünümde de okunur")
    }

    private func ogeler(_ ornek: Ornek) throws -> (ogeler: [Cizim.Oge], pencere: CGRect) {
        let kok = NSHostingView(rootView: gorunum(ornek))
        Cizim.yerlestir(kok)
        return (Cizim.ogeler(kok), try #require(kok.window).frame)
    }

    /// Hiçbir öğe pencereden taşmaz.
    @Test(arguments: [Ornek.cihazlar, .ucKart, .uzunAdlar, .tekCihaz, .darPencere, .genisPencere, .yansitmaYok, .kurulumKarisik, .ayarlar, .girisKayitli, .ajanlar, .acikTerminaller, .kartinAjanlari])
    func yatayTasmaYok(ornek: Ornek) throws {
        let (ogeler, pencere) = try ogeler(ornek)
        let tasan = ogeler.filter { $0.cerceve.width > 0 && ($0.cerceve.minX < pencere.minX || $0.cerceve.maxX > pencere.maxX + 0.5) }
        #expect(tasan.isEmpty, "\(tasan.map(\.etiket))")
    }

    /// Fazlası düğmenin arkasındadır; öbür Mac'in satırı neyin nerede çalıştığını söyler.
    @Test func acikTerminallerMacMac() throws {
        let etiketler = try ogeler(.acikTerminaller).ogeler.map(\.etiket)
        for beklenen in ["Bu Mac’te açık terminaller", "vim, takvim · Terminal", "ev-mac-mini", "Giriş ekranı düzeltmesi, Claude, Claude · magaza · iTerm", "derleme, tmux · Şu an açık", "4 Tane Daha"] {
            #expect(etiketler.contains { $0.hasPrefix(beklenen) }, "\(beklenen) yok: \(etiketler)")
        }
        #expect(!etiketler.contains { $0.hasPrefix("proje-9") })
    }

    /// Yan yana kartların yazısı ve düğmeleri aynı çizgidedir; ad ne kadar uzun, pencere ne kadar
    /// dar olursa olsun.
    @Test(arguments: [Ornek.cihazlar, .yansitmaYok, .uzunAdlar, .tekCihaz, .bagli, .erisimHatasi, .genisPencere, .kartinAjanlari, .buMacinAjanlari])
    func kartlarAyniHizadadir(ornek: Ornek) throws {
        let (ogeler, _) = try ogeler(ornek)
        let telefondaAc = try #require(ogeler.first { $0.etiket == "Telefonda Aç…" }).cerceve
        let ekran = try #require(ogeler.first { $0.etiket.hasSuffix(", ekranı aç") }).cerceve
        #expect(abs(telefondaAc.minY - ekran.minY) < 0.5 && abs(telefondaAc.height - ekran.height) < 0.5, "\(telefondaAc), \(ekran)")
        let oturumlar = try #require(ogeler.first { $0.etiket == "Oturumlar" && $0.rol == "AXHeading" }).cerceve
        if let diger = ogeler.first(where: { $0.etiket == "Diğer Cihazlar" })?.cerceve {
            #expect(abs(diger.minY - oturumlar.minY) < 0.5, "\(diger), \(oturumlar)")
        }
    }

    /// Üç kartta Oturumlar yüzeyi daralır: açıklama "Ad Ver…" düğmesinin altına girmez, alt satıra iner.
    @Test func darYuzeydeAciklamaDugmeninAltinaGirmez() throws {
        func boy(_ ornek: Ornek) throws -> CGFloat {
            try #require(try ogeler(ornek).ogeler.first { $0.rol == "AXButton" && $0.etiket.hasPrefix("Yeni Oturum") }).cerceve.height
        }
        #expect(try boy(.ucKart) > boy(.oturumYok) + 8)
    }

    /// Uzun ad kartı büyütmez, yanındakini de itmez.
    @Test func uzunAdYerlesimiBozmaz() throws {
        func dugmeler(_ ornek: Ornek) throws -> [CGRect] {
            let (ogeler, pencere) = try ogeler(ornek)
            return ogeler.filter { $0.etiket == "Telefonda Aç…" || $0.etiket.contains(", ekranı aç") || $0.etiket.contains(", terminali aç") }
                .prefix(4).map { $0.cerceve.offsetBy(dx: -pencere.minX, dy: -pencere.minY) }
        }
        #expect(try dugmeler(.uzunAdlar) == dugmeler(.cihazlar))
    }

    /// Sayfa pencerenin sağ kenarına kadar uzanır; sağda boş bir sütun kalmaz.
    @Test(arguments: [
        (Ornek.kurulumKarisik, "Bitti"), (.yeniSurum, "Güncelle"), (.girisKayitli, "Uzak ekran girişini unut"),
        (.oturumlar, "oturum-0, bitir"),
    ])
    func sayfaSagKenaraUzanir(ornek: Ornek, sagdaki: String) throws {
        let (ogeler, pencere) = try ogeler(ornek)
        let dugme = try #require(ogeler.first { $0.etiket == sagdaki }, "\(ogeler.map(\.etiket))").cerceve
        let pay = Olcu.pencereKenari + Olcu.yuzeyPayi + Olcu.satirKenari
        #expect(abs(pencere.maxX - dugme.maxX - pay) < 1, "\(pencere.maxX - dugme.maxX)")
    }
}
