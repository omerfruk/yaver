import Foundation
import Testing
@testable import Yaver

struct OturumAdiVeTmuxYoluTests {
    @Test(arguments: ["a", "oturum-1", "_x", "A_b-9", "1", "a-", String(repeating: "a", count: 32)])
    func gecerliAd(ad: String) {
        #expect(OturumAdi(ad)?.metin == ad)
        #expect(OturumAdi.kusur(ad) == nil)
    }

    @Test(arguments: [
        ("", "Bir ad yaz."), ("-x", "Ad tireyle başlayamaz."), ("-", "Ad tireyle başlayamaz."),
        ("a b", "Boşluk kullanılamaz. Yerine tire yaz."), ("a\n", "Boşluk kullanılamaz. Yerine tire yaz."),
        ("\na", "Boşluk kullanılamaz. Yerine tire yaz."), ("a\u{A0}b", "Boşluk kullanılamaz. Yerine tire yaz."),
        (String(repeating: "a", count: 33), "Ad en çok 32 karakter olabilir."),
    ])
    func gecersizAdinNedeni(ad: String, neden: String) {
        #expect(OturumAdi(ad) == nil)
        #expect(OturumAdi.kusur(ad) == neden)
    }

    @Test(arguments: [
        "a;id", "$(id)", "`id`", "a'b", "a\"b", "a:0", "a.0", "=a", "../a", "a/b", "derlemeş", "İş", "ı", "a\u{0}",
        "s\u{327}", "é", "𝐚", "a|b", "a&b", "a>b", "a*", "~", "%1", "@1", "$1",
    ])
    func yasakKarakter(ad: String) {
        #expect(OturumAdi(ad) == nil)
        #expect(OturumAdi.kusur(ad) == "Yalnızca a–z, A–Z, rakam, tire ve alt çizgi kullanılabilir.")
    }

    @Test(arguments: ["/opt/homebrew/bin/tmux", "/usr/local/bin/tmux", "/opt/homebrew/Cellar/tmux/3.5a_1/bin/tmux", "/tmux"])
    func gecerliYol(yol: String) {
        var sorulan: [String] = []
        #expect(TmuxYolu(yol) { sorulan.append($0); return true }?.metin == yol)
        #expect(sorulan == [yol])
        #expect(TmuxYolu(yol) { _ in false } == nil)
    }

    /// Dosya sisteminde öyle bir dosya olsa bile geçmez.
    @Test(arguments: [
        "", "tmux", "bin/tmux", "./tmux", "~/bin/tmux", "-/tmux", "/opt/../tmp/tmux", "/opt/a..b/tmux", "/opt/bir yer/tmux",
        "/opt/tmux;id", "/opt/$(id)/tmux", "/opt/`id`", "/opt/tmux\n", "/opt/'/tmux", "/opt/\"/tmux", "/çalışma/tmux",
        "/opt/tmux\u{0}", "/opt/a\\b", "/opt/$HOME/tmux", "/opt/*/tmux", "/opt/a&b", "/" + String(repeating: "a", count: 1024),
    ])
    func gecersizYol(yol: String) {
        #expect(TmuxYolu(yol) { _ in true } == nil)
    }

    @Test @MainActor func calistirilabilirlikDosyadanOkunur() throws {
        let sistem = MacSistemi()
        #expect(sistem.calistirilabilir("/bin/sh"))
        #expect(!sistem.calistirilabilir("/bin"), "klasör program değildir")
        #expect(!sistem.calistirilabilir("/etc/hosts"))
        #expect(!sistem.calistirilabilir("/yok/tmux"))
    }
}

struct OturumlarIletisiTests {
    private func coz(_ metin: String) throws -> GelenIleti { try GelenIleti(satir: Data(metin.utf8)) }
    private func ad(_ metin: String) throws -> OturumAdi { try #require(OturumAdi(metin)) }

    @Test func tamListe() throws {
        let satir = #"""
            {"tip":"oturumlar","tmux":true,"tmuxYolu":"/opt/homebrew/bin/tmux","oturumlar":[
            {"ad":"derleme","olusturma":"2027-01-05T10:00:00Z","bagli":2,"telefonda":1,"bizim":true,"pencere":3,"yeni":[1]}]}
            """#
        #expect(try coz(satir) == .oturumlar(OturumlarIletisi(tmux: true, tmuxYolu: "/opt/homebrew/bin/tmux", oturumlar: [
            Oturum(
                ad: try ad("derleme"), olusturma: Date(timeIntervalSince1970: 1_799_143_200), bagli: 2, telefonda: 1,
                bizim: true, pencere: 3),
        ])))
    }

    /// Bilinmeyen sahiplik "bizim" sayılmaz: yanlış alarm yalnızca bir düğme eksiltir, tersi
    /// kullanıcının işini öldürür. Adı açılamayacak oturum listeye girmez.
    @Test func eksikVeBozukAlanlar() throws {
        let satir = #"""
            {"tip":"oturumlar","tmuxYolu":"/t","oturumlar":[
            {"ad":"a"},{"ad":"b","olusturma":"dün","bagli":"iki","bizim":"evet","pencere":null,"telefonda":"x"},
            {"ad":"-kotu"},{"ad":"a;id"},{"bizim":true},7,null]}
            """#
        #expect(try coz(satir) == .oturumlar(OturumlarIletisi(
            tmuxYolu: "/t", oturumlar: [Oturum(ad: try ad("a")), Oturum(ad: try ad("b"))])))
    }

    @Test(arguments: [
        (#""tmux":false,"oturumlar":[]"#, OturumlarIletisi(tmux: false)),
        (#""tmux":false,"tmuxYolu":"","oturumlar":null"#, OturumlarIletisi(tmux: false)),
        (#""oturumlar":[]"#, OturumlarIletisi(tmux: false)),
        (#""tmuxYolu":"/t""#, OturumlarIletisi(tmux: true, tmuxYolu: "/t")),
    ])
    func tmuxVarMi(alanlar: String, beklenen: OturumlarIletisi) throws {
        #expect(try coz(#"{"tip":"oturumlar",\#(alanlar)}"#) == .oturumlar(beklenen))
    }

    @Test func acilanOturumVeServisSurumu() throws {
        #expect(try coz(#"{"tip":"oturumAcildi","ad":"oturum-1"}"#) == .oturumAcildi(ad: "oturum-1"))
        #expect(throws: (any Error).self) { try coz(#"{"tip":"oturumAcildi"}"#) }
        #expect(try coz(#"{"tip":"durum","erisim":false,"surum":"1.2.3"}"#) == .durum(ErisimDurumu(surum: "1.2.3")))
        #expect(try coz(#"{"tip":"durum","erisim":false,"surum":7}"#) == .durum(ErisimDurumu()))
    }

    @Test func gidenler() throws {
        for (ileti, beklenen) in [
            (GidenIleti.oturumlariIste, #"{"tip":"oturumlariIste"}"#),
            (.oturumAc(ad: nil), #"{"tip":"oturumAc"}"#),
            (.oturumAc(ad: try ad("derleme")), #"{"ad":"derleme","tip":"oturumAc"}"#),
            (.oturumBitir(ad: try ad("derleme")), #"{"ad":"derleme","tip":"oturumBitir"}"#),
            (.oturumAdlandir(ad: try ad("oturum-1"), yeni: try ad("derleme")), #"{"ad":"oturum-1","tip":"oturumAdlandir","yeni":"derleme"}"#),
        ] {
            #expect(String(decoding: try ileti.satir(), as: UTF8.self) == beklenen + "\n")
        }
    }
}

@MainActor
struct OturumDurumuTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let an = Date(timeIntervalSince1970: 1_799_143_200)
    private let tmux = "/opt/homebrew/bin/tmux"

    init() { durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik))) }

    private func oturum(_ ad: String, once: TimeInterval = 0, bagli: Int = 0, telefonda: Int? = nil, bizim: Bool = true) -> Oturum {
        Oturum(ad: OturumAdi(ad)!, olusturma: an - once, bagli: bagli, telefonda: telefonda, bizim: bizim)
    }

    private func liste(_ oturumlar: Oturum..., simdi: Date? = nil) {
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: tmux, oturumlar: oturumlar)), simdi: simdi ?? an)
    }

    private var uyari: CihazUyarisi? {
        if case .uyari(let uyari) = durum.oturumEki { uyari } else { nil }
    }

    // MARK: Liste

    @Test func acikOlanlarSonraYenilerUstte() {
        let sirali = Oturum.sirala([
            oturum("eski", once: 900), oturum("b", once: 60), oturum("a", once: 60), oturum("acik-eski", once: 9000, bagli: 1),
            Oturum(ad: OturumAdi("tarihsiz")!), oturum("acik-yeni", once: 10, bagli: 2),
        ])
        #expect(sirali.map(\.id) == ["acik-yeni", "acik-eski", "a", "b", "eski", "tarihsiz"])
    }

    @Test(arguments: [
        (0, nil, "Arka planda · 12 dk"), (0, 1, "Arka planda · 12 dk"), (1, nil, "Şu an açık · 12 dk"),
        (1, 0, "Mac’te açık · 12 dk"), (1, 1, "Telefonda açık · 12 dk"), (2, 1, "Telefonda ve Mac’te açık · 12 dk"),
    ] as [(Int, Int?, String)])
    func neredeAcik(bagli: Int, telefonda: Int?, beklenen: String) {
        #expect(oturum("a", once: 750, bagli: bagli, telefonda: telefonda).ayrinti(simdi: an) == beklenen)
    }

    @Test func suresiVeIpucu() {
        #expect(oturum("a", once: 20).ayrinti(simdi: an) == "Arka planda")
        #expect(oturum("a", once: 25 * 3600 + 120).ayrinti(simdi: an) == "Arka planda · 1 gün 1 saat")
        #expect(oturum("a", once: 48 * 3600 + 120).ayrinti(simdi: an) == "Arka planda · 2 gün")
        #expect(Oturum(ad: OturumAdi("a")!).ayrinti(simdi: an) == "Arka planda")
        var cok = oturum("a", once: 750)
        cok.pencere = 3
        #expect(cok.tamami(simdi: an) == "a\nAçılış: 12 dk önce\n3 pencere\nTerminalde açmak için tıkla.")
    }

    @Test func anaPaneldeBirkacOturumDurur() {
        let hepsi = (1...6).map { oturum("o\($0)") }
        #expect(OturumlarBolumu.gorunenler(Array(hepsi.prefix(4))).count == 4)
        #expect(OturumlarBolumu.gorunenler(Array(hepsi.prefix(5))).map(\.id) == ["o1", "o2", "o3"])
        #expect(OturumlarBolumu.gorunenler(Array(hepsi.prefix(3)), dar: true).map(\.id) == ["o1", "o2"])
        #expect(OturumlarBolumu.gorunenler(hepsi, dar: true, adYaziliyor: true).isEmpty)
    }

    @Test func bolumunHalleri() {
        #expect(durum.oturumBolumu == .yukleniyor)
        #expect(!durum.oturumAcilabilir)
        liste()
        #expect(durum.oturumBolumu == .liste([]))
        #expect(durum.oturumAcilabilir)
        durum.isle(.oturumlar(OturumlarIletisi(tmux: false)))
        #expect(durum.oturumBolumu == .tmuxYok)
        #expect(!durum.oturumAcilabilir)
        durum.isle(.hata(mesaj: "Oturumlar okunamadı. Yeniden dene.", istek: "oturumlariIste"))
        #expect(durum.oturumBolumu == .hata(HataMetni("Oturumlar okunamadı. Yeniden dene.")))
        #expect(durum.sonHata == nil)

        // Oturumlar servisle birlikte ölmez; liste kalır ama yenisi açılamaz.
        liste(oturum("a"))
        durum.servisKapandi()
        durum.servis = .yenidenBaslatiliyor(deneme: 1, enCok: 5)
        #expect(durum.oturumBolumu == .liste([oturum("a")]))
        #expect(!durum.oturumAcilabilir)
        durum.servis = .baslatilamadi(neden: "yok")
        #expect(durum.oturumBolumu == .gizli)
    }

    @Test func istekUstUsteGitmez() {
        #expect(durum.oturumlarIstendi(simdi: an))
        #expect(!durum.oturumlarIstendi(simdi: an + 10))
        #expect(durum.oturumlarIstendi(simdi: an + 30))
        liste()
        durum.oturumlarAcik = true
        #expect(durum.oturumlarIstendi(simdi: an + 32), "alt ekranda da görünür")
        durum.servis = .yenidenBaslatiliyor(deneme: 1, enCok: 5)
        #expect(!durum.oturumlarIstendi(simdi: an + 90), "servis yok")
    }

    // MARK: Hatalar

    /// Oturumlardan önceki servis her yoklamada "bilinmeyen ileti" der; bu ne hata şeridi
    /// olmalı ne de cihaz listesini gizlemeli.
    @Test func eskiServisteBolumSessizceGizlenir() {
        _ = durum.cihazlarIstendi(simdi: an)
        _ = durum.oturumlarIstendi(simdi: an)
        durum.isle(.hata(mesaj: "Bilinmeyen ileti tipi."))
        #expect(durum.oturumBolumu == .gizli)
        #expect(durum.sonHata == nil)
        #expect(durum.cihazListesi.hata == nil)
        #expect(durum.cihazListesi.istekBekliyor)
        #expect(!durum.oturumlarIstendi(simdi: an + 60))

        durum.servisKapandi()
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik)))
        #expect(durum.oturumBolumu == .yukleniyor)
        #expect(durum.oturumlarIstendi(simdi: an + 60), "yeni servise yeniden sorulur")
    }

    @Test func baskaIsinTanimadigiIletiOturumlariGizlemez() {
        _ = durum.oturumlarIstendi(simdi: an)
        durum.kesmeIstendi("t1")
        durum.isle(.hata(mesaj: "Bilinmeyen ileti tipi."))
        #expect(durum.oturumBolumu == .yukleniyor)
        #expect(durum.sonHata == "Bilinmeyen ileti tipi.")
        #expect(durum.kesilenler.isEmpty)
    }

    @Test func sahipsizHataBekleneninYeridir() {
        _ = durum.oturumlarIstendi(simdi: an)
        durum.isle(.hata(mesaj: "tmux yanıt vermiyor."))
        #expect(durum.oturumListesi.hata == "tmux yanıt vermiyor.")
        // İki liste birden bekleniyorsa cihazlarındır.
        _ = durum.oturumlarIstendi(simdi: an)
        _ = durum.cihazlarIstendi(simdi: an)
        durum.isle(.hata(mesaj: "Tailscale kapalı."))
        #expect(durum.cihazListesi.hata == "Tailscale kapalı.")
        // Kullanıcının işi önce gelir; sahipsiz hata bekleyişi de bitirir.
        durum.oturumAcmaIstendi(nil)
        durum.bitirmeIstendi(OturumAdi("a")!)
        durum.adlandirmaIstendi(OturumAdi("b")!)
        durum.isle(.hata(mesaj: "Olmadı."))
        #expect(durum.sonHata == "Olmadı.")
        #expect(durum.acilanOturum == nil)
        #expect(durum.bitirilenler.isEmpty)
        #expect(durum.adlandirilan == nil)
    }

    // MARK: Ad verme

    @Test func adListedeDegisinceAlanKapanir() throws {
        let a = try #require(OturumAdi("a"))
        liste(oturum("a"), oturum("b"))
        durum.oturumEki = .yeniAd(a, hata: nil)
        liste(oturum("a"), oturum("b"))
        #expect(durum.oturumEki == .yeniAd(a, hata: nil), "yoklama alanı kapatmaz")
        durum.adlandirmaIstendi(a, simdi: an)
        liste(oturum("a"), oturum("b"))
        #expect(durum.adlandirilan != nil, "istekten önce yola çıkmış liste")
        liste(oturum("derleme"), oturum("b"))
        #expect(durum.adlandirilan == nil)
        #expect(durum.oturumEki == nil)
    }

    @Test func degismeyenAdSoylenir() throws {
        let a = try #require(OturumAdi("a"))
        liste(oturum("a"))
        durum.adlandirmaIstendi(a, simdi: an)
        durum.isle(.hata(mesaj: "Bu adda bir oturum zaten var. Başka bir ad yaz.", istek: "oturumAdlandir"))
        #expect(durum.oturumEki == .yeniAd(a, hata: "Bu adda bir oturum zaten var. Başka bir ad yaz."))
        #expect(durum.adlandirilan == nil)
        #expect(durum.sonHata == nil)

        // Yanıtsız kalan istek alanı kilitli bırakmaz.
        durum.adlandirmaIstendi(a, simdi: an)
        liste(oturum("a"), simdi: an + 14)
        #expect(durum.adlandirilan != nil)
        liste(oturum("a"), simdi: an + 16)
        #expect(durum.adlandirilan == nil)
        #expect(durum.oturumEki == .yeniAd(a, hata: "Ad değiştirilemedi. Yeniden dene."))
        durum.adlandirmaIstendi(a)
        durum.servisKapandi()
        #expect(durum.adlandirilan == nil)
    }

    // MARK: Açma

    @Test func acmaHatasiYapildigiYerdeGorunur() {
        liste(oturum("a"))
        durum.oturumAcmaIstendi(nil)
        #expect(!durum.oturumAcilabilir)
        durum.isle(.hata(mesaj: "Oturum açılamadı. tmux başlamadı.", istek: "oturumAc"))
        #expect(uyari == CihazUyarisi(baslik: "Oturum açılamadı", aciklama: "tmux başlamadı."))
        #expect(durum.sonHata == nil)
        #expect(durum.oturumAcilabilir)

        // Ad verilmişse alan, yazılanla birlikte açık kalır.
        durum.oturumAcmaIstendi(OturumAdi("b"))
        #expect(durum.oturumEki == .adVer(hata: nil))
        durum.isle(.hata(mesaj: "Bu adda bir oturum zaten var.", istek: "oturumAc"))
        #expect(durum.oturumEki == .adVer(hata: "Bu adda bir oturum zaten var."))
        #expect(durum.acilanOturum == nil)
        durum.oturumAcmaIstendi(OturumAdi("c"))
        durum.isle(.oturumAcildi(ad: "c"))
        #expect(durum.oturumEki == nil)
        #expect(durum.acilanOturum == nil)
    }

    @Test func yanitsizAcmaAsiliKalmaz() {
        durum.oturumAcmaIstendi(nil, simdi: an)
        liste(simdi: an + 14)
        #expect(durum.acilanOturum != nil)
        liste(simdi: an + 16)
        #expect(durum.acilanOturum == nil)
        #expect(uyari?.baslik == "Oturum açılamadı")
    }

    // MARK: Bitirme

    @Test func bitirmeListedenDusunceBiter() throws {
        let a = try #require(OturumAdi("a"))
        liste(oturum("a"), oturum("b"))
        durum.oturumEki = .bitirmeOnayi(a)
        liste(oturum("a"), oturum("b"))
        #expect(durum.oturumEki == .bitirmeOnayi(a), "yoklama soruyu kapatmaz")
        durum.bitirmeIstendi(a)
        #expect(durum.oturumEki == nil)
        // Bu liste istekten önce yola çıkmış olabilir.
        liste(oturum("a"), oturum("b"))
        #expect(durum.bitirilenler[a] != nil)
        liste(oturum("b"))
        #expect(durum.bitirilenler.isEmpty)
        #expect(durum.oturumEki == nil)
    }

    @Test func bitmeyenOturumSoylenir() throws {
        let a = try #require(OturumAdi("a"))
        liste(oturum("a"))
        durum.bitirmeIstendi(a)
        liste(oturum("a"))
        liste(oturum("a"))
        #expect(durum.bitirilenler.isEmpty)
        #expect(uyari?.baslik == "“a” bitirilemedi")

        durum.bitirmeIstendi(a)
        durum.isle(.hata(mesaj: "Oturum bitirilemedi. Yeniden dene.", istek: "oturumBitir"))
        #expect(durum.bitirilenler.isEmpty)
        #expect(uyari == CihazUyarisi(baslik: "Oturum bitirilemedi", aciklama: "Yeniden dene."))
        #expect(durum.sonHata == nil)
    }

    @Test func kendiligindenBitenOturumunSorusuKapanir() throws {
        liste(oturum("a"))
        durum.oturumEki = .bitirmeOnayi(try #require(OturumAdi("a")))
        liste()
        #expect(durum.oturumEki == nil)
    }
}

/// Oturumun terminalde açılması; hiçbir uygulama açılmaz.
@MainActor
struct OturumAcmaTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let depo = BellekDeposu()
    private let tmux = "/opt/homebrew/bin/tmux"

    private func acici(_ sistem: SahteSistem) -> CihazAcici {
        CihazAcici(durum: durum, sistem: sistem, ayarlar: Ayarlar(depo: depo), macKullanicisi: "ornek")
    }

    private func yol(_ yol: String?) { durum.isle(.oturumlar(OturumlarIletisi(tmux: true, tmuxYolu: yol))) }

    private var uyari: CihazUyarisi? {
        if case .uyari(let uyari) = durum.oturumEki { uyari } else { nil }
    }

    @Test func betikTamOlarakBudur() async {
        let sistem = SahteSistem(kurulular: ["com.apple.Terminal", "com.googlecode.iterm2"])
        yol(tmux)
        await acici(sistem).oturumuAc("derleme-1")
        depo.set("iterm", forKey: "terminalUygulamasi")
        await acici(sistem).oturumuAc("derleme-1")
        let icerik = #"""
            #!/bin/sh
            rm -f -- "$0"
            exec '/opt/homebrew/bin/tmux' -u attach-session -t '=derleme-1'

            """#
        #expect(sistem.isler == ["com.apple.Terminal", "com.googlecode.iterm2"].map { .betik(icerik: icerik, uygulama: $0) })
        #expect(durum.oturumEki == nil)
    }

    @Test(arguments: ["", "-x", "a b", "a;id", "$(id)", "a\n", "iş", "../a", "=a", "a'b"])
    func kotuAdlaDosyaYazilmaz(ad: String) async {
        let sistem = SahteSistem()
        yol(tmux)
        await acici(sistem).oturumuAc(ad)
        #expect(sistem.yazilanlar.isEmpty)
        #expect(sistem.isler.isEmpty)
        #expect(uyari?.baslik == "Oturum açılamadı")
    }

    @Test(arguments: [nil, "", "tmux", "bin/tmux", "/opt/../tmp/tmux", "/opt/tmux;id", "/opt/$(id)", "/opt/a b", "/opt/tmux\n", "/yok/tmux"])
    func kotuYollaDosyaYazilmaz(kotu: String?) async {
        let sistem = SahteSistem()
        // Yalnızca sonuncusu dosya olmadığı için düşer; öbürleri var olsa da kullanılmaz.
        if let kotu, kotu != "/yok/tmux" { sistem.calistirilabilirler.insert(kotu) }
        yol(kotu)
        await acici(sistem).oturumuAc("derleme")
        #expect(sistem.yazilanlar.isEmpty)
        #expect(sistem.isler.isEmpty)
        #expect(uyari?.baslik == "tmux bulunamadı")
    }

    @Test func acilamazsaNedeniOturumlardaYazar() async {
        let sistem = SahteSistem()
        yol(tmux)
        sistem.acilir = false
        await acici(sistem).oturumuAc("a")
        #expect(uyari == CihazUyarisi(baslik: "Terminal açılamadı", aciklama: "Yeniden dene."))
        sistem.yazilir = false
        await acici(sistem).oturumuAc("a")
        #expect(uyari?.aciklama?.contains("Diskte yer") == true)
        #expect(durum.cihazEki == nil)
        // Düzelince eski uyarı kalmaz.
        sistem.yazilir = true
        sistem.acilir = true
        await acici(sistem).oturumuAc("a")
        #expect(durum.oturumEki == nil)
    }
}
