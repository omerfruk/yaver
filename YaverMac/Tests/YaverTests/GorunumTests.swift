import AppKit
import SwiftUI
import Testing
@testable import Yaver

/// Sırayla çizilir: hepsi birden kuyruğa girince ana iş parçacığını bekleyen süreç testleri
/// sona kalır ve toplam süre uzar.
@Suite(.serialized)
@MainActor
struct GorunumTests {
    enum Ornek: String, CaseIterable {
        case baslatiliyor, baslatilamadi, kapali, hazirlaniyor, acik, onayGerekli, hata
        case kalabalikAd, oturumYukleniyor, oturumYok, oturumlar, cokOturum, tumOturumlar, tmuxYok, oturumHatasi
        case oturumAdi, oturumAdiHatali, oturumAciliyor, oturumUyarisi, bitirmeOnayi, bitiriliyor, tumundeBitirme, yeniAd, yeniAdHatali
        case cihazlar, birkacCihaz, iphoneKarti, uzunAdlar, cokCihaz, cihazYok, cihazYukleniyor, tailscaleKapali, windowsAppYok
        case kurulumEksik, kurulumVeOnay
        case bagli, bagliBilinmiyor, kullaniciAdi, kullaniciAdiHatali, kalabalik, onayBekleniyor
        case yeniSurum, yeniSurumKalabalik
        case ajanlar, birkacAjan, kartinAjanlari, ajanUyarisi, kalabalikAjan
    }

    private static let adres = "https://ornek-mac.tail1234.ts.net:7443"

    private static let uzunAd = "Şükrü’nün Üst Kattaki Çalışma Odasındaki Eski MacBook Pro 16 İnç (2019), Balkon Tarafı"

    private func durum(_ ornek: Ornek) -> UygulamaDurumu {
        let durum = UygulamaDurumu(macAdi: ornek == .uzunAdlar ? Self.uzunAd : "Örnek Mac")
        func erisim(_ asama: ErisimAsamasi) {
            durum.isle(.durum(ErisimDurumu(
                erisim: asama != .kapali, asama: asama, adres: asama == .acik ? Self.adres : "",
                serveOnayAdresi: asama == .onayGerekli ? "https://login.tailscale.com/f/serve" : nil)))
        }
        func oturumlar(_ liste: [Oturum]) {
            erisim(.acik)
            durum.isle(.cihazlar(Array(Self.cihazlar.prefix(3))))
            durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: liste)))
        }
        switch ornek {
        case .baslatiliyor: break
        case .baslatilamadi: durum.servis = .baslatilamadi(neden: "Yaver’in arka plan servisi bulunamadı.")
        case .kapali: erisim(.kapali)
        case .hazirlaniyor: erisim(.hazirlaniyor)
        case .acik: erisim(.acik)
        case .onayGerekli: erisim(.onayGerekli)
        case .hata:
            erisim(.hata)
            durum.isle(.hata(mesaj: "Tailscale kapalı. Tailscale’i açıp yeniden dene."))
        case .oturumYukleniyor: erisim(.acik)
        case .oturumYok: oturumlar([])
        case .oturumlar: oturumlar(Self.oturumlar)
        case .cokOturum, .tumOturumlar, .tumundeBitirme:
            oturumlar(Self.oturumlar + Self.fazlaOturumlar)
            durum.oturumlarAcik = ornek != .cokOturum
            if ornek == .tumundeBitirme { durum.oturumEki = .bitirmeOnayi(Self.fazlaOturumlar[1].ad) }
        case .tmuxYok:
            erisim(.acik)
            durum.isle(.oturumlar(OturumlarIletisi(tmux: false)))
        case .oturumHatasi:
            erisim(.acik)
            durum.isle(.hata(mesaj: "Oturumlar okunamadı. tmux yanıt vermiyor.", istek: "oturumlariIste"))
        case .oturumAdi, .oturumAdiHatali:
            oturumlar(Self.oturumlar)
            durum.oturumEki = .adVer(hata: ornek == .oturumAdi ? nil : OturumAdi.kusur("iş 1"))
        case .oturumAciliyor:
            oturumlar(Self.oturumlar)
            durum.oturumAcmaIstendi(nil)
        case .oturumUyarisi:
            oturumlar(Self.oturumlar)
            durum.oturumEki = .uyari(CihazUyarisi(baslik: "Terminal açılamadı", aciklama: "Yeniden dene."))
        case .yeniAd, .yeniAdHatali:
            oturumlar(Self.oturumlar)
            durum.oturumEki = .yeniAd(Self.oturumlar[0].ad, hata: ornek == .yeniAd ? nil : OturumAdi.kusur("iş 1"))
        case .bitirmeOnayi, .bitiriliyor:
            oturumlar(Self.oturumlar)
            if ornek == .bitiriliyor { durum.bitirmeIstendi(Self.oturumlar[0].ad) } else {
                durum.oturumEki = .bitirmeOnayi(Self.oturumlar[0].ad)
            }
        case .cihazlar:
            erisim(.acik)
            durum.isle(.cihazlar(Self.cihazlar))
        case .birkacCihaz, .iphoneKarti:
            erisim(.acik)
            durum.isle(.cihazlar(Self.birkacCihaz))
        case .uzunAdlar:
            // Yalnız birinin adı uzundur: hizayı bozan, yanındakiyle arasındaki farktır.
            erisim(.acik)
            durum.isle(.cihazlar(Self.birkacCihaz.map {
                var cihaz = $0
                if cihaz.id != "win" { cihaz.ad += " " + Self.uzunAd }
                return cihaz
            }))
        case .cokCihaz:
            erisim(.acik)
            durum.isle(.cihazlar((1...30).map {
                TailnetCihazi(id: "\($0)", ad: "ornek-linux-\($0)", dnsAdi: "l\($0).tail1234.ts.net", tur: .linux, acik: $0 < 20)
            }))
        case .cihazYok:
            erisim(.acik)
            durum.isle(.cihazlar([]))
        case .cihazYukleniyor: erisim(.acik)
        case .tailscaleKapali:
            _ = durum.cihazlarIstendi()
            erisim(.hata)
            durum.isle(.hata(mesaj: "Tailscale kapalı. Menü çubuğundan Tailscale’i aç."))
            _ = durum.cihazlarIstendi()
            durum.isle(.hata(mesaj: "Tailscale kapalı. Menü çubuğundan Tailscale’i aç."))
        case .kurulumEksik:
            erisim(.kapali)
            durum.isle(.kurulum(KurulumOrnegi.kuruluDegil.maddeler))
            durum.isle(.hata(mesaj: "Tailscale kurulu değil. İndirip kur.", istek: "cihazlariIste"))
        case .kurulumVeOnay:
            erisim(.onayGerekli)
            durum.isle(.cihazlar(Self.cihazlar))
            durum.isle(.kurulum(KurulumOrnegi.httpsKapali.maddeler))
        case .windowsAppYok:
            erisim(.acik)
            durum.isle(.cihazlar(Self.birkacCihaz))
            durum.cihazEki = .uyari(cihazID: "win", CihazUyarisi(
                baslik: "Windows App gerekiyor",
                aciklama: "Windows bilgisayarların ekranı Microsoft’un ücretsiz uygulamasıyla açılır.",
                dugme: .init(metin: "App Store’da Göster", adres: CihazAcici.windowsUygulamasi)))
        case .yeniSurum: oturumlar(Self.oturumlar)
        case .ajanlar, .birkacAjan, .kartinAjanlari, .ajanUyarisi:
            erisim(.acik)
            durum.isle(.cihazlar(Self.birkacCihaz))
            durum.isle(.ajanlar(ornek == .birkacAjan ? Array(Self.macAjanlari.suffix(1)) : Self.macAjanlari))
            if ornek == .kartinAjanlari { durum.ajanlariAcKapat("mini") }
            if ornek == .ajanUyarisi {
                durum.ajanGostermeIstendi("mini 4")
                durum.isle(.hata(mesaj: "Orca kapalı. O Mac’te Orca’yı aç, sonra yeniden dene.", istek: "ajanGoster"))
            }
        case .bagli, .bagliBilinmiyor, .kalabalik, .kalabalikAd, .yeniSurumKalabalik, .kalabalikAjan:
            durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik, adres: Self.adres, bagliSayisi: 2)))
            durum.isle(.cihazlar(Self.birkacCihaz))
            guard ornek != .bagliBilinmiyor else { break }
            durum.isle(.bagliCihazlar([
                BagliCihaz(id: "1", ad: "Örnek iPhone", tur: .iOS, baglantilar: [
                    .init(tur: "terminal", baslangic: .now - 100), .init(tur: "ekran", baslangic: .now - 750),
                ]),
                BagliCihaz(id: "2", ad: "Şükrü’nün Üst Kattaki Çalışma Odasındaki MacBook Pro’su", tur: .mac),
            ]))
            if ornek == .kalabalikAjan { durum.isle(.ajanlar(Self.macAjanlari)) }
            if ornek != .bagli {
                durum.isle(.oturumlar(OturumlarIletisi(oturumlar: Self.oturumlar + Self.fazlaOturumlar)))
                durum.isle(.cihazlar(Self.cihazlar + (1...12).map {
                    TailnetCihazi(id: "\($0)", ad: "sunucu-\($0)", dnsAdi: "s\($0).tail1234.ts.net", tur: .linux, acik: true)
                }))
                guard ornek != .yeniSurumKalabalik else { break }
                durum.isle(.hata(mesaj: "Seçimin diske yazılamadı. Yaver yeniden açılınca eski hâline dönebilir; diskte yer açıp yeniden dene."))
                durum.cihazEki = .kullaniciAdi(cihazID: "ofis", hata: nil)
                if ornek == .kalabalikAd { durum.oturumEki = .adVer(hata: "Yalnızca a–z, A–Z, rakam, tire ve alt çizgi kullanılabilir.") }
            }
        case .kullaniciAdi, .kullaniciAdiHatali:
            erisim(.acik)
            durum.isle(.cihazlar(Self.birkacCihaz))
            durum.cihazEki = .kullaniciAdi(cihazID: "mini", hata: nil)
        case .onayBekleniyor:
            erisim(.onayGerekli)
            durum.onaySayfasiAcildi()
        }
        return durum
    }

    /// Bütün türler, uzun ve Türkçe adlar, kapalılar.
    private static let cihazlar = [
        TailnetCihazi(id: "bu", ad: "ornek-mac", dnsAdi: "ornek-mac.tail1234.ts.net", tur: .mac, acik: true, buCihaz: true),
        TailnetCihazi(id: "mini", ad: "ev-mini", dnsAdi: "ev-mini.tail1234.ts.net", tur: .mac, acik: true),
        TailnetCihazi(id: "ofis", ad: "Ofis Mac’i", dnsAdi: "ofis.tail1234.ts.net", tur: .mac, acik: true),
        TailnetCihazi(id: "linux", ad: "ornek-linux", dnsAdi: "ornek-linux.tail1234.ts.net", tur: .linux, acik: true),
        TailnetCihazi(id: "win", ad: "ornek-windows", dnsAdi: "ornek-windows.tail1234.ts.net", tur: .windows, acik: true),
        TailnetCihazi(id: "tel", ad: "ornek-iphone", dnsAdi: "ornek-iphone.tail1234.ts.net", tur: .iOS, acik: true),
        TailnetCihazi(
            id: "uzun", ad: "şükrünün-üst-kattaki-çalışma-odasındaki-macbook-pro", dnsAdi: "uzun.tail1234.ts.net", tur: .mac,
            sonGorulme: .now - 3 * 3600),
        TailnetCihazi(id: "ipad", ad: "ornek-ipad", tur: .iOS, sonGorulme: .now - 40 * 86400),
        TailnetCihazi(id: "tv", ad: "salon", tur: .bilinmeyen),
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

    /// İki kart ve bir satır: küçük ekranda da kaymadan sığar.
    private static let birkacCihaz = cihazlar.filter { ["mini", "win", "tel"].contains($0.id) }

    /// Açık ve kapalı, bizim ve başkasının, uzun adlı.
    private static let oturumlar = [
        Oturum(ad: OturumAdi("derleme")!, olusturma: .now - 750, bagli: 1, telefonda: 1, bizim: true),
        Oturum(ad: OturumAdi("oturum-1")!, olusturma: .now - 3 * 3600, bizim: true),
        Oturum(ad: OturumAdi("uzun_adli_oturum_ornegi_12345678")!, olusturma: .now - 52 * 3600, pencere: 3),
    ]
    private static let fazlaOturumlar = (1...9).map {
        Oturum(ad: OturumAdi("arka-plan-\($0)")!, olusturma: .now - Double($0) * 90_000, bizim: $0 % 2 == 0)
    }

    @Test(arguments: Ornek.allCases, [NSAppearance.Name.aqua, .darkAqua])
    func cizilir(ornek: Ornek, gorunum: NSAppearance.Name) throws {
        try ciz(ornek, gorunum)
    }

    /// Saydamlık azaltılınca ve karşıtlık artırılınca manzara yazının arkasından geçmez: panelin
    /// yarısı tek renktir. Rengin kendisine bakılmaz, bağlı ekranın renk profili onu kaydırır.
    @Test(arguments: [NSAppearance.Name.aqua, .darkAqua])
    func istenirseYuzeylerOpaktir(gorunum: NSAppearance.Name) throws {
        func enYayginRenk(_ ad: String, saydamlikAz: Bool, karsitlik: ColorSchemeContrast) throws -> Double {
            let kok = NSHostingView(rootView: try panel(.birkacCihaz, eski: true).rootView
                .environment(\._accessibilityReduceTransparency, saydamlikAz)
                .environment(\._colorSchemeContrast, karsitlik))
            let resim = try Cizim.ciz(kok, gorunum, ad: ad)
            var sayilar: [[Int]: Int] = [:]
            for x in stride(from: 0, to: resim.pixelsWide, by: 9) {
                for y in stride(from: 0, to: resim.pixelsHigh, by: 9) {
                    guard let renk = resim.colorAt(x: x, y: y) else { continue }
                    let kanallar = [renk.redComponent, renk.greenComponent, renk.blueComponent]
                    sayilar[kanallar.map { Int(($0 * 255).rounded()) }, default: 0] += 1
                }
            }
            return Double(sayilar.values.max() ?? 0) / Double(max(1, sayilar.values.reduce(0, +)))
        }
        #expect(try enYayginRenk("cam", saydamlikAz: false, karsitlik: .standard) < 0.2)
        #expect(try enYayginRenk("saydamlik-az", saydamlikAz: true, karsitlik: .standard) > 0.4)
        #expect(try enYayginRenk("karsitlik", saydamlikAz: false, karsitlik: .increased) > 0.4)
    }

    /// Görünümden düşen bir bölüm hata vermez, yalnızca kaybolur; boydan anlaşılır.
    @Test(arguments: [
        (Ornek.cihazlar, Ornek.cihazYukleniyor), (.bagli, .birkacCihaz), (.kullaniciAdi, .birkacCihaz),
        (.windowsAppYok, .birkacCihaz),
        (.kurulumVeOnay, .onayGerekli), (.tailscaleKapali, .cihazYukleniyor), (.onayBekleniyor, .cihazYukleniyor),
        (.oturumYok, .cihazYukleniyor), (.oturumlar, .oturumYok), (.tmuxYok, .oturumYukleniyor),
        (.oturumAdi, .oturumlar), (.oturumUyarisi, .oturumlar), (.bitirmeOnayi, .oturumlar), (.yeniAd, .oturumlar), (.oturumHatasi, .oturumYukleniyor),
        (.yeniSurum, .oturumlar), (.birkacAjan, .birkacCihaz), (.kartinAjanlari, .birkacCihaz), (.ajanUyarisi, .ajanlar),
    ])
    func eklenenBolumGorunur(uzun: Ornek, kisa: Ornek) throws {
        #expect(try panel(uzun).fittingSize.height > panel(kisa).fittingSize.height + 20)
    }

    /// Yalnızca liste daralır: kalan her şey en küçük ekranda da tam boyundadır.
    @Test func uzunListePaneliEkranaSigdirir() throws {
        for ornek in [Ornek.cokCihaz, .kalabalik, .yeniSurumKalabalik, .kalabalikAjan] {
            let boy = try panel(ornek).fittingSize.height
            // Alt sınır: kalan yer boşa bırakılmaz, eksik en çok bir satır eder.
            #expect(boy <= 720 && boy > 720 - Olcu.cihazSatiri, "\(ornek): \(boy)")
        }
    }

    /// Uzun ad panelde de tek satırda kısalır: hiçbir düğme yerinden oynamaz, panel uzamaz.
    @Test func uzunAdPaneliBozmaz() throws {
        func dugmeler(_ ornek: Ornek) throws -> [CGRect] {
            let kok = try panel(ornek)
            Cizim.yerlestir(kok)
            let pencere = try #require(kok.window).frame
            return Cizim.ogeler(kok).filter { $0.rol == "AXButton" }.map { $0.cerceve.offsetBy(dx: -pencere.minX, dy: -pencere.minY) }
        }
        let uzun = try dugmeler(.uzunAdlar)
        #expect(try uzun == dugmeler(.birkacCihaz))
        #expect(uzun.count >= 8 && uzun.allSatisfy { $0.minX >= 0 && $0.maxX <= Olcu.panelGenisligi }, "\(uzun)")
        #expect(try panel(.uzunAdlar).fittingSize == panel(.birkacCihaz).fittingSize)
    }

    private func ogeler(_ ornek: Ornek) throws -> [Cizim.Oge] {
        let kok = try panel(ornek)
        Cizim.yerlestir(kok)
        return Cizim.ogeler(kok)
    }

    /// Rolü belirsiz öğenin değeri de boş gider: ekranda yazan, VoiceOver'da yoktur.
    @Test(arguments: [Ornek.bagli, .onayBekleniyor, .kullaniciAdi])
    func herOgeninRoluVardir(ornek: Ornek) throws {
        let belirsiz = try ogeler(ornek).filter { ["", "AXUnknown"].contains($0.rol) }.map(\.etiket)
        #expect(belirsiz.isEmpty, "\(belirsiz)")
    }

    @Test func yaziAlanininAdiVardir() throws {
        #expect(try ogeler(.kullaniciAdi).contains { $0.rol == "AXTextField" && $0.etiket == "Kullanıcı adı" })
        #expect(try ogeler(.oturumAdi).contains { $0.rol == "AXTextField" && $0.etiket == "Oturum adı" })
    }

    private func panel(_ ornek: Ornek, eski: Bool = false) throws -> NSHostingView<some View> {
        _ = NSApplication.shared
        let durum = durum(ornek)
        let acici = CihazAcici(
            durum: durum, sistem: SahteSistem(
                kurulular: Set(["io.tailscale.ipn.macsys"] + (ornek == .iphoneKarti ? ["com.apple.ScreenContinuity"] : []))), ayarlar: Ayarlar(depo: BellekDeposu()),
            macKullanicisi: "ornek")
        if ornek == .kullaniciAdiHatali {
            acici.kullaniciAdiniKaydet("Örnek Ad", TailnetCihazi(id: "mini", ad: "ev-mini"))
        }
        let surumDenetimi = SurumDenetimi.ornek(
            [.yeniSurum, .yeniSurumKalabalik].contains(ornek) ? "0.3.0" : nil, ayarlar: acici.ayarlar)
        return NSHostingView(
            rootView: AnaGorunum(
                durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici, surumDenetimi: surumDenetimi,
                kapatici: PanelKapatici(), pencereAc: { _ in })
                .environment(\.eskiGorunum, eski))
    }

    /// Sistemin camı ekran dışında çizilemez, üstelik kendinden önce çizileni siler; görüntü
    /// macOS 14–15 görünümüyle alınır. Camlı görünümü öğelere ve boya bakan testler kurar.
    private func ciz(_ ornek: Ornek, _ gorunum: NSAppearance.Name) throws {
        let kok = try panel(ornek, eski: true)
        try Cizim.ciz(kok, gorunum, ad: ornek.rawValue)
        #expect(kok.bounds.width == Olcu.panelGenisligi)
        // En küçük Mac ekranına (800 pt) menü çubuğuyla birlikte sığmalı.
        #expect(kok.bounds.height <= 720)
    }
}
