import AppKit
import Foundation
import SwiftUI
import Testing
@testable import Yaver

struct AjanIletisiTests {
    private func coz(_ metin: String) throws -> GelenIleti { try GelenIleti(satir: Data(metin.utf8)) }

    @Test func tamListe() throws {
        let satir = #"""
            {"tip":"ajanlar","macler":[
            {"cihaz":"nBu","buMac":true,"ajanlar":[{"id":"orca-a:b","kaynak":"orca","ajan":"claude","durum":"bekliyor","baslik":"Giriş","proje":"yaver","dal":"main","mesaj":"Alayım mı?","zaman":"2027-01-05T10:00:00Z"}]},
            {"cihaz":"nEv","buMac":false,"ajanlar":[{"id":"terminal-derleme","kaynak":"terminal","ajan":"codex","durum":"acik","baslik":"derleme","oturum":"derleme"}]},
            {"cihaz":"nBos","buMac":false,"ajanlar":null}]}
            """#
        #expect(try coz(satir) == .ajanlar([
            MacAjanlari(cihaz: "nBu", buMac: true, ajanlar: [
                Ajan(id: "orca-a:b", program: "claude", durum: .bekliyor, baslik: "Giriş", proje: "yaver", mesaj: "Alayım mı?", zaman: Date(timeIntervalSince1970: 1_799_143_200)),
            ]),
            MacAjanlari(cihaz: "nEv", ajanlar: [
                Ajan(id: "terminal-derleme", program: "codex", yer: .terminal(try #require(OturumAdi("derleme"))), durum: .acik, baslik: "derleme"),
            ]),
            MacAjanlari(cihaz: "nBos", ajanlar: []),
        ]))
        #expect(try coz(#"{"tip":"ajanlar","macler":null}"#) == .ajanlar([]))
        #expect(try coz(#"{"tip":"ajanGosterildi","id":"orca-a"}"#) == .ajanGosterildi(cihaz: "", id: "orca-a"))
        #expect(try coz(#"{"tip":"ajanGosterildi","cihaz":"nEv","id":"orca-a","burada":true}"#) == .ajanGosterildi(cihaz: "nEv", id: "orca-a", burada: true))
    }

    /// Tanınmayan satır düşer, listenin gerisi kalır.
    @Test func bozukSatirlar() throws {
        let bozuklar = [
            #"{"kaynak":"orca","durum":"bitti"}"#, #"{"id":"a","kaynak":"orca","durum":"yeni"}"#, #"{"id":"a","kaynak":"baska","durum":"bitti"}"#,
            #"{"id":"a","kaynak":"terminal","durum":"acik"}"#, #"{"id":"a","kaynak":"terminal","durum":"acik","oturum":"a;id"}"#, "7",
        ].joined(separator: ",")
        let ileti = try coz(#"{"tip":"ajanlar","macler":[{"cihaz":"n","ajanlar":[\#(bozuklar),{"id":"b","kaynak":"orca","durum":"bitti","zaman":"dün"}]}]}"#)
        #expect(ileti == .ajanlar([MacAjanlari(cihaz: "n", ajanlar: [Ajan(id: "b", durum: .bitti, baslik: "Ajan")])]))
    }

    @Test func gidenler() throws {
        #expect(try String(decoding: GidenIleti.ajanGoster(cihaz: "nEv", id: "orca-a").satir(), as: UTF8.self) == #"{"cihaz":"nEv","id":"orca-a","tip":"ajanGoster"}"# + "\n")
        #expect(try String(decoding: GidenIleti.ajanGoster(cihaz: nil, id: "orca-a").satir(), as: UTF8.self) == #"{"id":"orca-a","tip":"ajanGoster"}"# + "\n")
    }

    /// Telefon da aynı adı ve harfi gösterir: beklenenler web-testleri/ajanlar.test.mjs'tekilerdir.
    @Test(arguments: [
        ("claude", "Claude", "Cl"), ("codex", "Codex", "Cx"), ("antigravity", "Antigravity", "Ag"), ("gemini", "Gemini", "Ge"), ("opencode", "OpenCode", "Op"),
        ("copilot", "Copilot", "Co"), ("qwen-code", "Qwen Code", "Qw"), ("iflow", "Iflow", "If"), ("-", "", "Aj"), ("", "", "Aj"),
    ])
    func programinAdiVeHarfi(program: String, ad: String, harf: String) {
        let ajan = Ajan(id: "a", program: program, baslik: "a")
        #expect([ajan.programAdi, ajan.programHarfi] == [ad, harf])
    }

    private func logoKlasoru() throws -> URL {
        let klasor = FileManager.default.temporaryDirectory.appending(path: "yaver-logo-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
        let kare = #"<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><rect width="24" height="24" fill="red"/></svg>"#
        for ad in ["claude.svg", "codex.tek.svg", "Yabancı.svg", "OKU.md"] { try Data(kare.utf8).write(to: klasor.appending(path: ad)) }
        try Data("bozuk".utf8).write(to: klasor.appending(path: "gemini.png"))
        return klasor
    }

    @Test @MainActor func logolarKlasordenOkunur() throws {
        let klasor = try logoKlasoru()
        defer { try? FileManager.default.removeItem(at: klasor) }
        #expect(ProgramLogolari.oku(klasor).mapValues(\.isTemplate) == ["claude": false, "codex": true])
        #expect(ProgramLogolari.oku(klasor.appending(path: "yok")).isEmpty)
        #expect(ProgramLogolari.oku(nil).isEmpty)
    }

    /// Renkli logo kendi renginde, tek renkli logo yazının renginde çizilir; işaret ikisinde de durur.
    @Test(arguments: [("claude", true, false), ("codex", false, false), ("aider", false, true)]) @MainActor
    func karodaLogoYaDaHarfDurur(program: String, kirmizi: Bool, harf: Bool) throws {
        let klasor = try logoKlasoru()
        defer { try? FileManager.default.removeItem(at: klasor) }
        let karo = AjanKarosu(ajan: Ajan(id: "a", program: program, durum: .bitti, baslik: "a"))
            .environment(\.programLogolari, ProgramLogolari.oku(klasor)).frame(width: 36, height: 36).background(.white)
        let resim = try Cizim.ciz(NSHostingView(rootView: karo), .aqua, ad: "karo-\(program)")
        func renk(_ x: Double, _ y: Double) throws -> NSColor {
            try #require(resim.colorAt(x: Int(x / 36 * Double(resim.pixelsWide)), y: Int(y / 36 * Double(resim.pixelsHigh)))?.usingColorSpace(.sRGB))
        }
        let sol = try renk(9, 18)
        #expect((sol.redComponent > 0.8 && sol.greenComponent < 0.4) == kirmizi, "\(sol)")
        // Harfin karosu açıktır; logo o noktayı doldurur.
        #expect((sol.brightnessComponent > 0.6 && !kirmizi) == harf, "\(sol)")
        let isaret = try renk(24.5, 29)
        #expect(isaret.greenComponent > isaret.redComponent + 0.15, "\(isaret)")
    }

    @Test func ipucuProgramiSoyler() {
        let satir = AjanSatiri(ajan: Ajan(id: "a", program: "codex", baslik: "Giriş", mesaj: "Alayım mı?"), cihazID: AjanSatiri.buMac, macAdi: "a")
        #expect(satir.tamami == "Giriş\nCodex\nAlayım mı?\nOrca’da açmak için tıkla.")
    }

    @Test func sureKisadir() {
        let simdi = Date(timeIntervalSince1970: 1_799_143_200)
        func sure(_ durum: Ajan.Durum, _ dakika: Double) -> String? {
            Ajan(id: "a", durum: durum, baslik: "a", zaman: simdi - dakika * 60).sure(simdi: simdi)
        }
        #expect([sure(.bekliyor, 0), sure(.bitti, -3), sure(.calisiyor, 0), sure(.acik, 0)] == ["şimdi", "şimdi", nil, nil])
        #expect([sure(.calisiyor, 12), sure(.bitti, 61), sure(.bekliyor, 23 * 60), sure(.bekliyor, 49 * 60)] == ["12 dk", "1 sa", "23 sa", "2 gün"])
        #expect(Ajan(id: "a", baslik: "a").sure(simdi: simdi) == nil)
    }

    /// Çalışanın ve terminaldekinin zamanı durmadan değişir; satır, basılırken yerinden oynamamalı.
    @Test(arguments: [(Ajan.Durum.bekliyor, "21"), (.bitti, "21"), (.calisiyor, "12"), (.acik, "12")])
    func siraHareketleOynamaz(durum: Ajan.Durum, sonra: String) {
        let an = Date(timeIntervalSince1970: 1_799_143_200)
        func sira(_ bir: TimeInterval, _ iki: TimeInterval) -> String {
            AjanSatiri.sirala([("1", bir), ("2", iki)].map { kimlik, once in
                AjanSatiri(ajan: Ajan(id: kimlik, durum: durum, baslik: "a", zaman: an - once), cihazID: "n", macAdi: "a")
            }).map(\.ajan.id).joined()
        }
        #expect(sira(60, 300) == "12")
        #expect(sira(300, 60) == sonra)
    }
}

@MainActor
struct AjanDurumuTests {
    private static let ev = TailnetCihazi(id: "nEv", ad: "Ev Mac’i", dnsAdi: "ev.tail1234.ts.net", tur: .mac, acik: true)
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let ayarlar = Ayarlar(depo: BellekDeposu())
    private let sistem = SahteSistem()
    private let kapatici = PanelKapatici()
    private let acici: CihazAcici
    private let servis: ServisYoneticisi

    init() {
        acici = CihazAcici(durum: durum, sistem: sistem, ayarlar: ayarlar, kapatici: kapatici, macKullanicisi: "ornek")
        servis = ServisYoneticisi(durum: durum)
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik)))
        durum.isle(.cihazlar([Self.ev]))
    }

    private func ajanlar(burada: [Ajan] = [], evde: [Ajan] = []) {
        durum.isle(.ajanlar([MacAjanlari(cihaz: "nBu", buMac: true, ajanlar: burada), MacAjanlari(cihaz: "nEv", ajanlar: evde)]))
    }

    @Test func siraVeMacAdi() {
        let an = Date.now
        ajanlar(
            burada: [Ajan(id: "bitti", durum: .bitti, baslik: "a", zaman: an), Ajan(id: "eski", baslik: "a", zaman: an - 60)],
            evde: [Ajan(id: "yeni", baslik: "a", zaman: an), Ajan(id: "bekliyor", durum: .bekliyor, baslik: "a")])
        #expect(durum.ajanlar.map(\.ajan.id) == ["bekliyor", "eski", "yeni", "bitti"])
        #expect(durum.ajanlar.map(\.macAdi) == ["Ev Mac’i", "Örnek Mac", "Ev Mac’i", "Örnek Mac"])
        #expect(durum.ajanEkiyle("Açık", "nEv") == "Açık · 2 ajan")
        #expect(durum.ajanEkiyle("Açık", AjanSatiri.buMac) == "Açık · 1 ajan", "biten sayılmaz")
        #expect(durum.ajanEkiyle("Açık", "baska") == "Açık")
    }

    @Test func kapananMacinAjanlariGorunmez() {
        ajanlar(burada: [Ajan(id: "a", baslik: "a")], evde: [Ajan(id: "b", baslik: "b")])
        var kapali = Self.ev
        kapali.acik = false
        durum.isle(.cihazlar([kapali]))
        #expect(durum.ajanlar.map(\.ajan.id) == ["a"])
        durum.isle(.hata(mesaj: "Tailscale kapalı.", istek: "cihazlariIste"))
        #expect(durum.ajanlar.map(\.ajan.id) == ["a"], "Tailscale kapalıyken de bu Mac'inkiler durur")
        durum.servisKapandi()
        #expect(durum.ajanlar.isEmpty)
    }

    @Test func istekYigilmaz() {
        let an = Date.now
        #expect(durum.ajanlarIstendi(simdi: an))
        #expect(!durum.ajanlarIstendi(simdi: an + 1))
        ajanlar()
        #expect(durum.ajanlarIstendi(simdi: an + 2))
        durum.isle(.hata(mesaj: "Bilinmeyen ileti tipi.", istek: "ajanlariIste"))
        #expect(durum.sonHata == nil && durum.ajanlarIstendi(simdi: an + 3), "okunamayan ajan listesi panelde hata olmaz")
    }

    @Test func karttakiAjanlarAcilipKapanir() {
        ajanlar(burada: [Ajan(id: "a", baslik: "a")], evde: [Ajan(id: "b", baslik: "b")])
        durum.ajanlariAcKapat("nEv")
        #expect(durum.cihazEki == .ajanlar(cihazID: "nEv"))
        durum.ajanlariAcKapat(AjanSatiri.buMac)
        durum.isle(.cihazlar([Self.ev]))
        #expect(durum.cihazEki == .ajanlar(cihazID: AjanSatiri.buMac), "bu Mac cihaz listesinde yoktur, yine de açık kalır")
        durum.ajanlariAcKapat(AjanSatiri.buMac)
        #expect(durum.cihazEki == nil)
        durum.ajanlariAcKapat("nEv")
        ajanlar()
        #expect(durum.cihazEki == nil, "son ajanı kapanınca boş yüzey kalmaz")
        durum.ajanlariAcKapat("nEv")
        #expect(durum.cihazEki == nil, "ajanı olmayan kart bir şey açmaz")
    }

    @Test func terminaldekiAjanKendiOturumundaAcilir() async throws {
        let yer = Ajan.Yer.terminal(try #require(OturumAdi("derleme")))
        durum.isle(.oturumlar(OturumlarIletisi(tmuxYolu: "/opt/homebrew/bin/tmux")))
        ajanlar(burada: [Ajan(id: "a", yer: yer, durum: .acik, baslik: "a")], evde: [Ajan(id: "b", yer: yer, durum: .acik, baslik: "b")])
        for satir in durum.ajanlar.sorted(by: { $0.ajan.id < $1.ajan.id }) {
            await acici.ajaniAc(satir) { _ in Issue.record("Orca'ya sorulmamalı") }
        }
        #expect(sistem.yazilanlar.count == 2)
        #expect(sistem.yazilanlar.first?.contains("'/opt/homebrew/bin/tmux' -u attach-session -t '=derleme'") == true)
        #expect(sistem.yazilanlar.last == TerminalBetigi.icerik(
            kullanici: try #require(KullaniciAdi("ornek")), makine: try #require(AnaMakineAdi("ev.tail1234.ts.net")), oturum: try #require(OturumAdi("derleme"))))
    }

    @Test func orcadakiAjanOnceGosterilirSonraEkraniAcilir() async throws {
        var kapanma = 0
        kapatici.kapat = { kapanma += 1 }
        ajanlar(burada: [Ajan(id: "a", baslik: "a")], evde: [Ajan(id: "b", baslik: "b")])
        let (burada, evde) = (try #require(durum.ajanlar(AjanSatiri.buMac).first), try #require(durum.ajanlar("nEv").first))
        await acici.ajaniAc(evde, goster: servis.ajaniGoster)
        #expect(durum.gosterilenAjan?.satirID == evde.id)
        #expect(sistem.isler.isEmpty && kapanma == 0, "yanıt gelmeden ekran açılmaz")
        durum.isle(.ajanGosterildi(cihaz: "nEv", id: "b"))
        await acici.ajanGosterildi("nEv")
        #expect(durum.gosterilenAjan == nil)
        #expect(sistem.isler == [.adres("vnc://ornek@ev.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0")] && kapanma == 1)

        await acici.ajaniAc(burada, goster: servis.ajaniGoster)
        await acici.ajanGosterildi(AjanSatiri.buMac)
        #expect(sistem.isler.count == 1 && kapanma == 2, "bu Mac'te Orca zaten öndedir, panel çekilir")
    }

    /// Orca'lar eşliyse öbür Mac'teki ajan bu Mac'in Orca'sında açılır; ekranını açmaya gerek kalmaz.
    @Test func buMacinOrcasindaAcilanAjaninEkraniAcilmaz() async throws {
        var kapanma = 0
        kapatici.kapat = { kapanma += 1 }
        ajanlar(evde: [Ajan(id: "b", baslik: "b")])
        #expect(durum.gosterenMac(cihaz: "nEv", id: "b", burada: true) == nil, "beklenmeyen yanıt bir şey açmaz")
        let evde = try #require(durum.ajanlar.first)
        await acici.ajaniAc(evde, goster: servis.ajaniGoster)
        #expect(durum.gosterenMac(cihaz: "nEv", id: "b", burada: false) == "nEv")
        #expect(durum.gosterenMac(cihaz: "nEv", id: "c", burada: true) == nil)
        #expect(durum.gosterenMac(cihaz: "", id: "b", burada: true) == nil)
        await acici.ajanGosterildi(try #require(durum.gosterenMac(cihaz: "nEv", id: "b", burada: true)))
        durum.isle(.ajanGosterildi(cihaz: "nEv", id: "b", burada: true))
        #expect(sistem.isler.isEmpty && kapanma == 1 && durum.gosterilenAjan == nil)
    }

    @Test func gosterilemeyenAjaninNedeniSatirindaYazar() throws {
        ajanlar(burada: [Ajan(id: "a", baslik: "a")])
        let satir = try #require(durum.ajanlar.first)
        servis.ajaniGoster(satir)
        durum.isle(.hata(mesaj: "Orca kapalı. O Mac’te Orca’yı aç, sonra yeniden dene.", istek: "ajanGoster"))
        #expect(durum.ajanUyarisi == AjanUyarisi(satirID: satir.id, uyari: CihazUyarisi(baslik: "Orca kapalı", aciklama: "O Mac’te Orca’yı aç, sonra yeniden dene.")))
        #expect(durum.gosterilenAjan == nil && durum.sonHata == nil)
        durum.isle(.hata(mesaj: "Geç kaldı.", istek: "ajanGoster"))
        #expect(durum.ajanUyarisi?.uyari.baslik == "Orca kapalı", "sahibi olmayan yanıt yeni uyarı açmaz")
        durum.panelKapandi()
        #expect(durum.ajanUyarisi == nil)

        durum.ajanGostermeIstendi(satir.id, simdi: .now - GosterilenAjan.sabir - 1)
        ajanlar(burada: [Ajan(id: "a", baslik: "a")])
        #expect(durum.gosterilenAjan == nil, "yanıtsız kalan istek satırı kilitlemez")
    }

    @Test func panelBirkaciniGosterir() {
        let satirlar = (0..<5).map { AjanSatiri(ajan: Ajan(id: "\($0)", baslik: "a"), cihazID: "n", macAdi: "a") }
        #expect(AjanlarBolumu.gorunenler(satirlar).count == 2)
        #expect(AjanlarBolumu.gorunenler(Array(satirlar.prefix(3))).count == 3)
        #expect(AjanlarBolumu.gorunenler(satirlar, dar: true).isEmpty)
    }

    /// Kartın yazısı VoiceOver'da ajanları açan düğmedir.
    @Test func kartaBasincaAjanlariAcilir() throws {
        _ = NSApplication.shared
        ajanlar(evde: [Ajan(id: "b", program: "codex", durum: .bekliyor, baslik: "Giriş", proje: "yaver")])
        func panel() -> [Cizim.Oge] {
            let kok = NSHostingView(rootView: AnaGorunum(
                durum: durum, servis: servis, acici: acici, surumDenetimi: .ornek(nil, ayarlar: ayarlar), kapatici: kapatici, pencereAc: { _ in }))
            Cizim.yerlestir(kok)
            return Cizim.ogeler(kok)
        }
        let once = panel()
        #expect(once.filter { $0.etiket == "Giriş, Codex, Seni bekliyor, yaver · Ev Mac’i" && $0.rol == "AXButton" }.count == 1)
        try #require(once.first { $0.etiket == "Ev Mac’i, ajanları göster" }).bas()
        #expect(durum.cihazEki == .ajanlar(cihazID: "nEv"))
        let sonra = panel().map(\.etiket)
        #expect(sonra.contains("Giriş, Codex, Seni bekliyor, yaver"), "kendi kartının altında Mac'in adı yazmaz")
        #expect(sonra.filter { $0.hasPrefix("Giriş") }.count == 1, "aynı ajan genel bölümde yinelenmez: \(sonra)")
        #expect(sonra.contains { $0.hasPrefix("Tüm Ajanlar") })
    }
}
