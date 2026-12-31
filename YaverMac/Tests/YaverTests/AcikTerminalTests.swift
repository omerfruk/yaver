import Foundation
import Testing
@testable import Yaver

@MainActor
struct AcikTerminalTests {
    private static let ev = TailnetCihazi(id: "nEv", ad: "Ev", dnsAdi: "ev.tail1234.ts.net", tur: .mac, acik: true)
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let sistem = SahteSistem()

    init() {
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik)))
        durum.isle(.cihazlar([Self.ev]))
    }

    /// Servisin yazdığı satır; tanınmayan öğe yalnızca kendisi düşer.
    @Test func servisinListesiOkunur() throws {
        let ileti = try GelenIleti(satir: Data("""
            {"tip":"ajanlar","macler":[{"cihaz":"nEv","buMac":false,"ajanlar":[{"id":"pencere-ttys001-5","kaynak":"pencere","ajan":"claude","durum":"bitti","baslik":"Giriş","pencere":"pencere-ttys001-5"}],\
            "oturumlar":[{"ad":"derleme","olusturma":"2026-12-29T09:00:00Z","hareket":"2026-12-29T10:00:00Z","bagli":1,"bizim":true,"pencere":2},{"ad":"bozuk ad"}],\
            "pencereler":[{"id":"pencere-ttys001-5","program":"claude","ajan":"claude","durum":"bitti","baslik":"Giriş","klasor":"yaver","uygulama":"iTerm","zaman":"2026-12-29T09:30:00Z","acilir":true},{"program":"kimliksiz"}]}]}
            """.utf8))
        guard case .ajanlar(let macler) = ileti, let mac = macler.first else { Issue.record("\(ileti)"); return }
        #expect(mac.ajanlar.map(\.yer) == [.pencere] && mac.ajanlar.first?.pencere?.metin == "pencere-ttys001-5")
        #expect(mac.oturumlar.map(\.id) == ["derleme"] && mac.oturumlar.first?.hareket == GelenIleti.tarih("2026-12-29T10:00:00Z"))
        #expect(mac.pencereler == [Pencere(
            id: "pencere-ttys001-5", program: "claude", ajan: "claude", durum: .bitti, baslik: "Giriş", klasor: "yaver", zaman: GelenIleti.tarih("2026-12-29T09:30:00Z"), acilir: true)])
        durum.isle(ileti)
        #expect(durum.acikTerminaller.first?.satirlar.map(\.ayrinti) == ["tmux · Şu an açık · 2 pencere", "Claude · yaver · iTerm"], "son hareket eden başta")
    }

    /// Telefondaki yazılarla aynıdır (web-testleri/acik-terminaller.test.mjs).
    @Test(arguments: [
        (Pencere(id: "a", program: "claude", ajan: "claude", baslik: "Giriş hatası", klasor: "yaver"), "Giriş hatası", "Claude · yaver · iTerm"),
        (Pencere(id: "a", program: "codex", ajan: "codex", klasor: "yaver"), "Codex", "yaver · iTerm"),
        (Pencere(id: "a", program: "sunucu.js", klasor: "yaver"), "sunucu.js", "yaver · iTerm"),
        (Pencere(id: "a", program: "zsh", kabuk: true, klasor: "yaver"), "yaver", "Kabuk · iTerm"),
        (Pencere(id: "a", program: "zsh", kabuk: true, klasor: "~"), "Ev klasörü", "Kabuk · iTerm"),
        (Pencere(id: "a", program: "zsh", kabuk: true), "Kabuk", "iTerm"),
    ])
    func yazilar(pencere: Pencere, ad: String, ayrinti: String) { #expect(pencere.yazilar == (ad, ayrinti)) }

    @Test func buMacinOturumlariYinelenmezKapaliMacGorunmez() throws {
        let oturum = Oturum(ad: try #require(OturumAdi("derleme")))
        durum.isle(.ajanlar([MacAjanlari(buMac: true, pencereler: [Pencere(id: "pencere-a", program: "vim")]), MacAjanlari(cihaz: "nEv", oturumlar: [oturum]), MacAjanlari(cihaz: "nYok", oturumlar: [oturum])]))
        #expect(durum.acikTerminaller.map(\.macAdi) == ["Örnek Mac", "Ev"])
        #expect(durum.ajanlar.isEmpty)
        var kapali = Self.ev
        kapali.acik = false
        durum.isle(.cihazlar([kapali]))
        durum.isle(.ajanlar([MacAjanlari(buMac: true), MacAjanlari(cihaz: "nEv", oturumlar: [oturum])]))
        #expect(durum.acikTerminaller.isEmpty, "terminali olmayan ve kapalı Mac'in yeri yoktur")
    }

    @Test func birlikteCalisanIkiSatirYerDegistirmez() {
        func sira(_ a: TimeInterval, _ b: TimeInterval) -> [String]? {
            let an = Date(timeIntervalSince1970: 1_798_560_300) // dilimin ortası
            return AcikTerminaller(cihazID: "n", macAdi: "", pencereler: [Pencere(id: "a", zaman: an - a), Pencere(id: "b", zaman: an - b)])?.satirlar.map(\.ajan.id)
        }
        #expect(sira(0, 5) == ["a", "b"] && sira(5, 0) == ["a", "b"])
        #expect(sira(5000, 0) == ["b", "a"])
    }

    /// İçini veren uygulamadaki (iTerm, Orca) terminal ekran paylaşılmadan burada açılır.
    @Test func oburMacinSekmesiTerminaldeAcilir() async throws {
        let sekme = Pencere(id: "pencere-ttys001-5", program: "vim", acilir: true)
        let orcada = Ajan(id: "orca-a", baslik: "Giriş", pencere: PencereKimligi("pencere-ttys002-6"))
        durum.isle(.ajanlar([MacAjanlari(buMac: true, pencereler: [sekme]), MacAjanlari(cihaz: "nEv", ajanlar: [orcada], pencereler: [sekme])]))
        let acici = CihazAcici(
            durum: durum, sistem: sistem, ayarlar: Ayarlar(depo: BellekDeposu()), macKullanicisi: "ornek", servisYolu: URL(filePath: "/Applications/Ya ver.app/yaver-servis"))
        let evde = try #require(durum.acikTerminaller.last?.satirlar.first)
        await acici.ajaniAc(evde) { _ in Issue.record("o Mac'te pencere öne getirilmemeli") }
        let betik = try #require(sistem.yazilanlar.last)
        #expect(betik.contains("'/Applications/Ya ver.app/yaver-servis' pencere 'ev.tail1234.ts.net' 'pencere-ttys001-5' && exit\n"))
        #expect(evde.acma == "Terminalde açar" && evde.tamami.contains("Terminalde açmak"))

        // Orca'lar eşliyse ajan bu Mac'in Orca'sında açılır; değilse terminali gelir.
        var sorulan = 0
        let ajan = try #require(durum.ajanlar.first)
        await acici.ajaniAc(ajan) { _ in sorulan += 1 }
        #expect(sorulan == 1 && sistem.yazilanlar.count == 1)
        await acici.ajanGosterildi("nEv")
        #expect(sistem.yazilanlar.count == 2 && sistem.yazilanlar.last?.contains("'pencere-ttys002-6'") == true)
        await acici.ajanGosterildi("nEv")
        #expect(sistem.yazilanlar.count == 2 && sistem.isler.last == .adres("vnc://ornek@ev.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0"), "eski satır yeni yanıta karışmaz")

        // Bu Mac'inki zaten buradadır; öne gelir.
        let burada = try #require(durum.acikTerminaller.first?.satirlar.first)
        await acici.ajaniAc(burada) { _ in sorulan += 1 }
        #expect(sorulan == 2 && burada.acma == "Penceresini öne getirir")
    }

    @Test(arguments: ["", "pencere-", "orca-a", "pencere-a b", "pencere-'; rm", "pencere-ğ", "pencere-" + String(repeating: "a", count: 200)])
    func kuralDisiKimlikBetigeGirmez(kimlik: String) { #expect(PencereKimligi(kimlik) == nil) }

    /// Öbür Mac'in oturumuna terminalden bağlanılır; içini vermeyen penceresi orada öne getirilir, sonra ekranı açılır.
    @Test func satirYerineGoreAcilir() async throws {
        let kapatici = PanelKapatici()
        let servis = ServisYoneticisi(durum: durum)
        let acici = CihazAcici(durum: durum, sistem: sistem, ayarlar: Ayarlar(depo: BellekDeposu()), kapatici: kapatici, macKullanicisi: "ornek")
        durum.isle(.ajanlar([MacAjanlari(cihaz: "nEv", oturumlar: [Oturum(ad: try #require(OturumAdi("derleme")), hareket: .now)], pencereler: [Pencere(id: "pencere-a", program: "vim")])]))
        let satirlar = try #require(durum.acikTerminaller.first).satirlar
        await acici.ajaniAc(satirlar[0], goster: servis.ajaniGoster)
        #expect(durum.gosterilenAjan == nil && sistem.yazilanlar.first?.contains("ornek@ev.tail1234.ts.net") == true && sistem.yazilanlar.first?.contains("derleme") == true)

        await acici.ajaniAc(satirlar[1], goster: servis.ajaniGoster)
        #expect(durum.gosterilenAjan?.satirID == satirlar[1].id && sistem.isler.count == 1, "yanıt gelmeden ekran açılmaz")
        #expect(durum.gosterenMac(cihaz: "nEv", id: "pencere-a", burada: false) == "nEv")
        await acici.ajanGosterildi("nEv")
        #expect(sistem.isler.last == .adres("vnc://ornek@ev.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0"))
    }
}
