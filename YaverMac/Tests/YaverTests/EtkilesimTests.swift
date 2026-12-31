import AppKit
import SwiftUI
import Testing
@testable import Yaver

/// Görünümlerdeki düğmelere erişilebilirlik ağacından basar: doğru satırın doğru işi yaptığı,
/// basılmaması gerekenin basılmadığı görülür. Ekrana pencere gelmez, uygulama açılmaz.
@MainActor
struct EtkilesimTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let ayarlar = Ayarlar(depo: BellekDeposu())
    private let sistem = SahteSistem(kurulular: ["com.apple.Terminal", "com.googlecode.iterm2"])
    private let oge = SahteGirisOgesi()
    private let kayitlar = FileManager.default.temporaryDirectory.appending(path: "yaver-aktarim-\(UUID().uuidString)")
    private let surumDenetimi: SurumDenetimi
    private let kaynak = SahteSurumKaynagi(SahteSurumKaynagi.yayin("0.3.0"))
    private let kurucu = SahteKurucu(hata: GuncellemeHatasi(mesaj: "Paketin imzası bozuk."))

    init() {
        _ = NSApplication.shared
        surumDenetimi = .ornek("0.3.0", ayarlar: ayarlar, kaynak: kaynak, kurucu: kurucu)
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik)))
    }

    private var acici: CihazAcici {
        CihazAcici(
            durum: durum, sistem: sistem, ayarlar: ayarlar, macKullanicisi: "ornek", kayitlar: KayitAktarimi(klasor: kayitlar))
    }

    private func ogeler(_ gorunum: some View) throws -> [Cizim.Oge] {
        let kok = NSHostingView(rootView: gorunum)
        Cizim.yerlestir(kok)
        return Cizim.ogeler(kok)
    }

    private func panel(pencereAc: @escaping (PencereSayfasi) -> Void = { _ in }) throws -> [Cizim.Oge] {
        try ogeler(AnaGorunum(
            durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici, surumDenetimi: surumDenetimi,
            kapatici: PanelKapatici(), pencereAc: pencereAc))
    }

    private func ayar() throws -> [Cizim.Oge] { try ogeler(ayarlarSayfasi()) }

    private func ayarlarSayfasi(lisanslar: URL? = nil, servis: ServisYoneticisi? = nil) -> some View {
        AyarlarSayfasi(
            durum: durum, servis: servis ?? ServisYoneticisi(durum: durum), acici: acici, acilis: AcilistaBaslat(oge: oge), surumDenetimi: surumDenetimi, lisanslar: lisanslar)
            .frame(width: 700, height: 900)
    }

    private func bas(_ baslangic: String, _ ogeler: [Cizim.Oge]) throws {
        try #require(ogeler.first { $0.etiket.hasPrefix(baslangic) }, "\(baslangic) yok: \(ogeler.map(\.etiket))").bas()
    }

    private func liste(_ oturumlar: [Oturum]) {
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: oturumlar)))
    }

    private func oturum(_ ad: String, bizim: Bool = true) -> Oturum {
        Oturum(ad: OturumAdi(ad)!, olusturma: .now - Double(ad.count) * 60 - 30, bizim: bizim)
    }

    private func yazilar(_ gorunum: NSView) -> [String] {
        let kendisi = (gorunum as? NSButton)?.title ?? (gorunum as? NSTextField)?.stringValue
        return [kendisi].compactMap { $0 } + gorunum.subviews.flatMap(yazilar)
    }

    // MARK: Panel

    @Test func satiraBasincaOOturumAcilir() async throws {
        liste([oturum("bir"), oturum("ikinci")])
        try bas("ikinci, Arka", panel())
        for _ in 0..<100 where sistem.isler.isEmpty { await Task.yield() }
        #expect(sistem.yazilanlar.count == 1)
        #expect(sistem.yazilanlar.first?.contains("'=ikinci'") == true)
        #expect(durum.oturumEki == nil)
    }

    /// Uyarı yalnızca zorunlu bir eksik varken durur ve pencerenin Kurulum sayfasını açar.
    @Test func kurulumUyarisiPaneldenAcilir() throws {
        var acilan: [PencereSayfasi] = []
        durum.isle(.durum(ErisimDurumu(erisim: false)))
        durum.isle(.kurulum(KurulumOrnegi.istegeBagli.maddeler))
        #expect(try !panel().contains { $0.etiket == "Kurulumu tamamla" })
        durum.isle(.kurulum(KurulumOrnegi.kapali.maddeler))
        try bas("Kurulumu tamamla", panel { acilan.append($0) })
        #expect(acilan == [.kurulum])
    }

    /// Başkasının oturumunda "Bitir" soluk da durmaz, hiç yoktur.
    @Test func bitirYalnizcaBizimOturumdaVarVeOnaySorar() throws {
        liste([oturum("bizim"), oturum("yabanci", bizim: false)])
        let ilk = try panel()
        // Süre metni çıkarılır: panel dakika başlarında yenilendiği için bir dakika oynar.
        #expect(ilk.map { $0.etiket.replacing(/\ · \d+ dk/, with: "") }.filter { $0.contains("bizim") || $0.contains("yabanci") }
            == ["bizim, Arka planda", "bizim, bitir", "yabanci, Arka planda"])
        try bas("bizim, bitir", ilk)
        #expect(durum.oturumEki == .bitirmeOnayi(try #require(OturumAdi("bizim"))))
        #expect(durum.bitirilenler.isEmpty, "onaysız bitmez")
        let onay = try panel()
        #expect(!onay.contains { $0.etiket.hasPrefix("bizim, ") })
        try bas("Vazgeç", onay)
        #expect(durum.oturumEki == nil)
        #expect(durum.bitirilenler.isEmpty)
        try bas("bizim, bitir", panel())
        try bas("Bitir", panel())
        #expect(durum.bitirilenler.keys.map(\.metin) == ["bizim"])
        #expect(try !panel().contains { $0.etiket == "bizim, bitir" })
    }

    /// Panelde satır dardır, düğme orada yalnızca sağ tık menüsündedir. Başkasının oturumunda hiç yoktur.
    @Test func adVermeSayfadaDugmeAcilanAlanEskiAdlaGelir() throws {
        liste([oturum("bizim"), oturum("yabanci", bizim: false)])
        #expect(try !panel().contains { $0.etiket.hasSuffix(", ad ver") })
        func sayfa() throws -> [Cizim.Oge] {
            try ogeler(OturumlarSayfasi(durum: durum, servis: ServisYoneticisi(durum: durum), acici: acici).frame(width: 700, height: 500))
        }
        #expect(try sayfa().map(\.etiket).filter { $0.hasSuffix(", ad ver") } == ["bizim, ad ver"])
        try bas("bizim, ad ver", sayfa())
        let bizim = try #require(OturumAdi("bizim"))
        #expect(durum.oturumEki == .yeniAd(bizim, hata: nil))
        // Değişmeyen ad iş değildir, alan kapanır.
        try bas("Değiştir", sayfa())
        #expect(durum.oturumEki == nil)
        #expect(durum.adlandirilan == nil)
        durum.oturumEki = .yeniAd(bizim, hata: nil)
        try bas("Vazgeç", panel())
        #expect(durum.oturumEki == nil)
    }

    @Test func yeniOturumTekTiklaIstenir() throws {
        liste([])
        try bas("Ad Ver…", panel())
        #expect(durum.oturumEki == .adVer(hata: nil))
        durum.oturumEki = nil
        try bas("Yeni Oturum", panel())
        #expect(durum.acilanOturum != nil)
        #expect(durum.acilanOturum?.ad == nil)
        let bekleyen = try panel().map(\.etiket)
        #expect(bekleyen.contains("Oturum açılıyor…"))
        #expect(!bekleyen.contains("Ad Ver…"))
    }

    @Test func tmuxYokkenYeniOturumBasilmaz() throws {
        durum.isle(.oturumlar(OturumlarIletisi(tmux: false)))
        let ogeler = try panel()
        try bas("Yeni Oturum", ogeler)
        try bas("Ad Ver…", ogeler)
        #expect(durum.acilanOturum == nil)
        #expect(durum.oturumEki == nil)
        #expect(ogeler.contains { $0.etiket == "Kurulum komutunu kopyala" })
    }

    @Test func cokOturumAltEkrandaTamamlanir() throws {
        liste((1...6).map { oturum("o" + String(repeating: "x", count: $0)) })
        let ana = try panel()
        #expect(ana.count { $0.etiket.hasSuffix(", bitir") } == 3)
        #expect(ana.contains { $0.etiket == "Yaver’i Aç" })
        try bas("Tüm Oturumlar", ana)
        let alt = try panel()
        #expect(alt.count { $0.etiket.hasSuffix(", bitir") } == 6)
        #expect(!alt.contains { $0.etiket == "Yaver’i Aç" })
        try bas("Geri", alt)
        #expect(!durum.oturumlarAcik)
    }

    /// Yer azalınca yalnızca cihaz listesi daralır; oturum satırları ezilip üst üste binmez.
    @Test func kalabalikPaneldeOturumSatiriTamBoydadir() throws {
        durum.isle(.cihazlar((1...30).map { TailnetCihazi(id: "\($0)", ad: "c\($0)", tur: .linux, acik: true) }))
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik, bagliSayisi: 2)))
        durum.isle(.bagliCihazlar(["A", "B"].map { BagliCihaz(id: $0, ad: $0) }))
        liste((1...4).map { oturum("o" + String(repeating: "x", count: $0)) })
        let satirlar = try panel().filter { $0.etiket.contains(", Arka planda") }
        #expect(satirlar.map(\.boy) == Array(repeating: Olcu.cihazSatiri, count: 4))
    }

    /// "Güncelle" kurar, kurulamazsa nedeni yazar; "Sonra" panelden kaldırır, Hakkında'dan kaldırmaz.
    @Test func yeniSurumHaberi() async throws {
        let ilk = try panel()
        #expect(ilk.contains { $0.etiket == "Yaver 0.3.0 çıktı" })
        durum.isle(.hata(mesaj: "Seçimin diske yazılamadı."))
        #expect(try !panel().contains { $0.etiket == "Yaver 0.3.0 çıktı" }, "önce hata görülür")
        durum.sonHata = nil
        durum.oturumEki = .adVer(hata: nil)
        #expect(try !panel().contains { $0.etiket == "Yaver 0.3.0 çıktı" }, "yarım işin yerini almaz")
        durum.oturumEki = nil
        try bas("Güncelle", ilk)
        for _ in 0..<500 where surumDenetimi.guncelleme != .hata("Paketin imzası bozuk.") { try await Task.sleep(for: .milliseconds(1)) }
        #expect(kurucu.yapilanlar == ["kur 0.3.0"])
        let sonra = try panel()
        #expect(sonra.contains { $0.etiket == "Paketin imzası bozuk." } && sonra.contains { $0.etiket == "Yeniden Dene" })
        try bas("Sonra", sonra)
        #expect(ayarlar.gizlenenSurum == "0.3.0")
        #expect(try !panel().contains { $0.etiket.contains("0.3.0") })
        try bas("Sayfasını Aç", ayar())
        for _ in 0..<100 where sistem.isler.isEmpty { await Task.yield() }
        #expect(sistem.isler == [.adres("https://github.com/omerfruk/yaver/releases/tag/v0.3.0")])
    }

    // MARK: Ayarlar

    @Test func surumDenetimiKapatilir() throws {
        let kok = NSHostingView(rootView: ayarlarSayfasi())
        Cizim.yerlestir(kok)
        let anahtar = try #require(Cizim.anahtarlar(kok).last)
        #expect(anahtar.state == .on, "varsayılan açık")
        anahtar.performClick(nil)
        #expect(!ayarlar.surumDenetimi)
        #expect(try ayar().contains { $0.etiket == "Denetle ve Güncelle" }, "elle güncelleme anahtara bağlı değil")
    }

    /// Paketsiz çalışan ikilide dosya yoktur; hiçbir şey açmayan bir düğme de durmaz.
    @Test func lisanslarTextEditIleAcilir() async throws {
        let dugme = "Üçüncü taraf lisanslarını göster"
        #expect(try !ayar().contains { $0.etiket == dugme })
        let sayfa = ayarlarSayfasi(lisanslar: URL(filePath: "/ornek/UCUNCU-TARAF.md"))
        sistem.kurulular.insert("com.apple.TextEdit")
        let ogeler = try ogeler(sayfa)
        #expect(ogeler.contains { $0.etiket == "Üçüncü taraf lisansları" })
        try bas(dugme, ogeler)
        for _ in 0..<100 where sistem.isler.isEmpty { await Task.yield() }
        #expect(sistem.isler == [.dosya(ad: "UCUNCU-TARAF.md", uygulama: "com.apple.TextEdit")])
    }

    @Test func kayitlarTekDosyayaKaydedilir() async throws {
        defer { try? FileManager.default.removeItem(at: kayitlar) }
        try FileManager.default.createDirectory(at: kayitlar, withIntermediateDirectories: true)
        try Data("zaman=x olay=hata hata=\"ofis yok\"\n".utf8).write(to: kayitlar.appending(path: "yaver-2026-12-29.log"))
        durum.isle(.cihazlar([TailnetCihazi(id: "n1", ad: "ofis", tur: .mac, acik: true)]))
        #expect(await acici.kayitlariKaydet() == nil, "vazgeçilince bir şey yazılmaz")
        #expect(sistem.isler.isEmpty)

        sistem.kayitKlasoru = kayitlar
        try bas("Kayıtları kaydet", ayar())
        for _ in 0..<500 where sistem.isler.isEmpty { try await Task.sleep(for: .milliseconds(10)) }
        let ad = KayitAktarimi.dosyaAdi(.now)
        #expect(sistem.isler == [.finder(ad)])
        let metin = try String(contentsOf: kayitlar.appending(path: ad), encoding: .utf8)
        #expect(metin.hasPrefix("Yaver kayıtları\n") && metin.contains("hata=\"cihaz-1 yok\""), "\(metin)")
        #expect(await acici.kayitlariKaydet()?.hasPrefix("Kaydedildi.") == true)

        sistem.kayitKlasoru = kayitlar.appending(path: "yok")
        #expect(await acici.kayitlariKaydet()?.hasPrefix("Kaydedilemedi.") == true)
        #expect(sistem.isler.count == 2, "yazılamayan dosya gösterilmez")
    }

    @Test func terminalSecimiYazilir() throws {
        try bas("iTerm", ayar())
        #expect(ayarlar.terminalUygulamasi == .iterm)
        try bas("Terminal", ayar().filter { $0.etiket != "Terminal uygulaması" })
        #expect(ayarlar.terminalUygulamasi == .terminal)
        sistem.kurulular = ["com.apple.Terminal"]
        try bas("iTerm", ayar())
        #expect(ayarlar.terminalUygulamasi == .terminal, "kurulu olmayan seçilemez")
    }

    @Test func anahtarlarIsiniYapar() throws {
        let kok = NSHostingView(rootView: ayarlarSayfasi())
        Cizim.yerlestir(kok)
        let anahtarlar = Cizim.anahtarlar(kok)
        #expect(anahtarlar.map(\.state) == [.off, .off, .on], "sonuncusu sürüm denetimi")
        #expect(oge.isler.isEmpty, "sayfayı açmak kayıt yapmaz")
        anahtarlar[0].performClick(nil)
        #expect(oge.isler == ["kaydet"])
        #expect(!ayarlar.uyanikTut)
        anahtarlar[1].performClick(nil)
        #expect(ayarlar.uyanikTut)
        #expect(oge.isler == ["kaydet"])
        oge.durum = .onayGerekli
        try bas("Oturum Açma Öğeleri’ni Aç", ayar())
        #expect(oge.isler == ["kaydet", "ayar"])
    }

    /// "Unut" yalnızca kayıt varken durur ve kaydı siler.
    @Test func uzakEkranGirisiAyarlardanUnutulur() async throws {
        #expect(try !ayar().contains { $0.etiket == "Uzak ekran girişini unut" })
        let depo = BellekGirisDeposu()
        _ = depo.yaz(EkranGirisi(kullanici: "ornek", parola: Data("x".utf8)))
        durum.ekranGirisiDegisti("ornek")
        let ogeler = try ogeler(ayarlarSayfasi(servis: ServisYoneticisi(durum: durum, girisDeposu: depo)))
        #expect(ogeler.contains { $0.etiket.contains("Uzak ekran girişi") || $0.deger?.contains("Uzak ekran girişi") == true })
        try bas("Uzak ekran girişini unut", ogeler)
        for _ in 0..<500 where durum.ekranGirisKullanicisi != nil { try await Task.sleep(for: .milliseconds(5)) }
        #expect(durum.ekranGirisKullanicisi == nil)
        #expect(depo.icerik == nil)
    }

    /// Küçük pencerede yalnızca adres vardır: istenecek kod, beklenecek bir şey yoktur.
    @Test func telefondaAcAdresiGosterir() throws {
        let adres = try #require(URL(string: "https://ornek-mac.tail1234.ts.net:7443/"))
        let acik = try ogeler(TelefondaAcGorunumu(adres: adres))
        #expect(acik.contains { $0.etiket == "Telefonun açacağı adresin QR kodu" })
        #expect(acik.filter { $0.rol == "AXButton" }.map(\.etiket) == ["Adresi kopyala"])
        // Açıkken uzaktan erişim kapanırsa eski adres durmaz.
        let kapali = try ogeler(TelefondaAcGorunumu(adres: nil))
        #expect(!kapali.contains { $0.etiket == "Telefonun açacağı adresin QR kodu" || $0.rol == "AXButton" })
    }
}
