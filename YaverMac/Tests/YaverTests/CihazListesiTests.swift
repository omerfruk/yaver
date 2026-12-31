import AppKit
import Foundation
import Testing
@testable import Yaver

@MainActor
struct CihazListesiTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let mini = TailnetCihazi(id: "1", ad: "ev-mini", dnsAdi: "ev-mini.tail1234.ts.net", tur: .mac, acik: true)
    private let bu = TailnetCihazi(id: "0", ad: "ornek-mac", tur: .mac, acik: true, buCihaz: true)
    private static let kapali = "Tailscale kapalı. Menü çubuğundan Tailscale’i aç."

    private func erisim(_ asama: ErisimAsamasi, bagliSayisi: Int = 0, onay: String? = nil) {
        durum.isle(.durum(ErisimDurumu(
            erisim: asama != .kapali, asama: asama, adres: asama == .acik ? "https://ornek-mac.tail1234.ts.net:7443" : "",
            serveOnayAdresi: onay, bagliSayisi: bagliSayisi)))
    }

    // MARK: Bölümün hâli

    @Test func bolumListeyiIzler() {
        #expect(durum.cihazBolumu == .gizli)
        erisim(.kapali)
        #expect(durum.cihazBolumu == .yukleniyor)
        durum.isle(.cihazlar([bu]))
        #expect(durum.cihazBolumu == .bos)
        durum.isle(.cihazlar([bu, mini]))
        #expect(durum.cihazBolumu == .liste([mini]))
        durum.servis = .baslatilamadi(neden: "yok")
        #expect(durum.cihazBolumu == .gizli)
    }

    /// Panel açılınca boş ekran değil, bir önceki liste görünmeli.
    @Test func yeniListeyeKadarEskisiDurur() {
        erisim(.acik)
        durum.isle(.cihazlar([mini]))
        durum.panelKapandi()
        #expect(durum.cihazlarIstendi())
        #expect(durum.cihazBolumu == .liste([mini]))
        durum.servisKapandi()
        durum.servis = .yenidenBaslatiliyor(deneme: 1, enCok: 5)
        #expect(durum.cihazBolumu == .liste([mini]))
    }

    @Test func okunamayanListeninYerineNedenYazar() {
        erisim(.kapali)
        durum.isle(.cihazlar([mini]))
        #expect(durum.cihazlarIstendi())
        durum.isle(.hata(mesaj: Self.kapali))
        #expect(durum.cihazBolumu == .hata(HataMetni(Self.kapali)))
        #expect(durum.sonHata == nil)
        #expect(durum.cihazlarIstendi())
        #expect(durum.cihazBolumu == .hata(HataMetni(Self.kapali)))
        durum.isle(.cihazlar([mini]))
        #expect(durum.cihazBolumu == .liste([mini]))
    }

    @Test func hataMetniIlkCumledenBolunur() {
        let metin = HataMetni(Self.kapali)
        #expect(metin.baslik == "Tailscale kapalı")
        #expect(metin.aciklama == "Menü çubuğundan Tailscale’i aç.")
        #expect(HataMetni("Olmadı.").baslik == "Olmadı")
        #expect(HataMetni("Olmadı").aciklama == nil)
    }

    // MARK: İstek

    @Test func istekUstUsteYollanmaz() {
        let an = Date(timeIntervalSince1970: 1_799_143_200)
        #expect(!durum.cihazlarIstendi(simdi: an), "servis hazır değil")
        erisim(.acik)
        #expect(durum.cihazlarIstendi(simdi: an))
        #expect(!durum.cihazlarIstendi(simdi: an + 29))
        // Yanıtı kaybolan istek listeyi sonsuza dek dondurmasın.
        #expect(durum.cihazlarIstendi(simdi: an + 30))
        durum.isle(.cihazlar([]))
        #expect(durum.cihazlarIstendi(simdi: an + 31))
        durum.servisKapandi()
        erisim(.acik)
        #expect(durum.cihazlarIstendi(simdi: an + 32))
    }

    @Test func listeGorunmezkenIstenmez() {
        erisim(.acik)
        durum.oturumlarAcik = true
        #expect(!durum.cihazlarIstendi())
        durum.oturumlarAcik = false
        #expect(durum.cihazlarIstendi())
    }

    // MARK: Hatanın sahibi

    @Test func istekYokkenGelenHataListeninDegildir() {
        erisim(.acik)
        durum.isle(.cihazlar([mini]))
        durum.isle(.hata(mesaj: "Seçimin diske yazılamadı."))
        #expect(durum.sonHata == "Seçimin diske yazılamadı.")
        #expect(durum.cihazBolumu == .liste([mini]))
    }

    /// Liste beklenirken kullanıcının başlattığı iş reddedilirse ekran bekler durumda takılmamalı.
    @Test func kullanicininIsiListedenOnceGelir() {
        func dene(_ baslat: () -> Void, _ bitti: () -> Bool, _ ad: Comment) {
            erisim(.acik)
            durum.isle(.bagliCihazlar([BagliCihaz(id: "a1", ad: "Örnek iPhone")]))
            durum.isle(.cihazlar([mini]))
            #expect(durum.cihazlarIstendi())
            baslat()
            durum.isle(.hata(mesaj: "olmadı"))
            #expect(bitti(), ad)
            #expect(durum.sonHata == "olmadı", ad)
            #expect(durum.cihazBolumu == .liste([mini]), ad)
        }
        dene({ durum.erisimIstendi(false) }, { durum.istenenErisim == nil }, "erişim")
        dene({ durum.kesmeIstendi("a1") }, { durum.kesilenler.isEmpty }, "kesme")
    }

    /// Servis önce `durum:hata`, hemen ardından nedenini yollar; liste bekleniyor olsa da neden erişimindir.
    @Test func erisimHatasininNedeniListeyeYazilmaz() {
        erisim(.acik)
        durum.isle(.cihazlar([mini]))
        #expect(durum.cihazlarIstendi())
        erisim(.hata)
        durum.isle(.hata(mesaj: "Tailscale ağında HTTPS kapalı."))
        #expect(durum.sonHata == "Tailscale ağında HTTPS kapalı.")
        #expect(durum.cihazBolumu == .liste([mini]))
        #expect(!durum.erisimHatasiCihazlarda)
        durum.isle(.cihazlar([mini]))
        #expect(durum.sonHata == "Tailscale ağında HTTPS kapalı.")
    }

    @Test func ayniNedenIkiKezYazilmaz() {
        erisim(.hata)
        durum.isle(.hata(mesaj: Self.kapali))
        #expect(!durum.erisimHatasiCihazlarda)
        #expect(durum.cihazlarIstendi())
        durum.isle(.hata(mesaj: Self.kapali))
        #expect(durum.erisimHatasiCihazlarda)
        durum.isle(.cihazlar([mini]))
        #expect(!durum.erisimHatasiCihazlarda)
    }

    @Test func servisIstegiSoylerseTahminEdilmez() throws {
        let ileti = try GelenIleti(satir: Data(#"{"tip":"hata","mesaj":"x","istek":"cihazlariIste"}"#.utf8))
        #expect(ileti == .hata(mesaj: "x", istek: "cihazlariIste"))
        erisim(.acik)
        durum.kesmeIstendi("a1")
        durum.isle(ileti)
        #expect(durum.kesilenler == ["a1"])
        #expect(durum.sonHata == nil)
        #expect(durum.cihazListesi.hata == "x")
        durum.isle(.hata(mesaj: "z", istek: "baglantilariKes"))
        #expect(durum.kesilenler.isEmpty)
        #expect(durum.sonHata == "z")
    }

    // MARK: Onay

    @Test func onaySayfasiAcilincaBeklenirVeOnaylaBiter() {
        erisim(.onayGerekli, onay: "https://login.tailscale.com/a")
        #expect(!durum.onayBekleniyor)
        durum.onaySayfasiAcildi()
        // Servis beş saniyede bir yeniden dener ve aynı durumu yineler.
        erisim(.onayGerekli, onay: "https://login.tailscale.com/a")
        #expect(durum.onayBekleniyor)
        // İkinci onayın sayfası henüz açılmadı.
        erisim(.onayGerekli, onay: "https://login.tailscale.com/b")
        #expect(!durum.onayBekleniyor)
        durum.onaySayfasiAcildi()
        erisim(.acik)
        #expect(!durum.onayBekleniyor)
        erisim(.onayGerekli, onay: "https://login.tailscale.com/b")
        durum.onaySayfasiAcildi()
        durum.servisKapandi()
        #expect(!durum.onayBekleniyor)
    }

    // MARK: Bağlantı göstergesi

    @Test func kimBagliysaOGorunur() throws {
        erisim(.acik)
        durum.isle(.bagliCihazlar([]))
        #expect(durum.bagliCihazlar.isEmpty)
        #expect(durum.menuSimgesi == .acik)

        erisim(.acik, bagliSayisi: 1)
        #expect(durum.bagliCihazlar.map(\.ad) == ["Bir cihaz bağlı"])
        #expect(durum.menuSimgesi.erisilebilirlikEtiketi == "Yaver, bir cihaz bağlı")

        durum.isle(.bagliCihazlar([BagliCihaz(id: "a1", ad: "Örnek iPhone", tur: .iOS)]))
        #expect(durum.bagliCihazlar.map(\.id) == ["a1"])
        #expect(durum.menuSimgesi == .bagli(kim: "Örnek iPhone"))
        #expect(durum.menuSimgesi.cizim == .bagli)
        #expect(durum.menuSimgesi.erisilebilirlikEtiketi == "Yaver, Örnek iPhone bağlı")

        durum.isle(.bagliCihazlar([BagliCihaz(id: "a1", ad: "Örnek iPhone"), BagliCihaz(id: "b2", ad: "ofis-mac", tur: .mac)]))
        #expect(durum.menuSimgesi == .bagli(kim: "2 cihaz"))
        erisim(.kapali, bagliSayisi: 1)
        #expect(durum.bagliCihazlar.isEmpty)
    }

    @Test func kesmeServisinYanitinaKadarSurer() {
        erisim(.acik, bagliSayisi: 2)
        let bagli = [BagliCihaz(id: "a1", ad: "A"), BagliCihaz(id: "b2", ad: "B")]
        durum.isle(.bagliCihazlar(bagli))
        durum.kesmeIstendi("a1")
        durum.isle(.bagliCihazlar(bagli))
        #expect(durum.kesilenler == ["a1"])
        durum.isle(.bagliCihazlar([bagli[1]]))
        #expect(durum.kesilenler.isEmpty)

        durum.kesmeIstendi(nil)
        #expect(durum.kesilenler == [BagliCihaz.bilinmeyen.id])
        erisim(.acik, bagliSayisi: 0)
        #expect(durum.kesilenler.isEmpty)
    }

    @Test func baglantiTuruGelirseOkunur() throws {
        let satir = #"""
            {"tip":"bagliCihazlar","cihazlar":[{"id":"a1","ad":"A","baglantilar":[
            {"tur":"terminal","baslangic":"2027-01-05T09:58:00Z"},{"tur":"ekran","baslangic":"2027-01-05T08:55:00Z"},{"tur":"yarinki"}]},
            {"id":"b2","ad":"B"},{"id":"c3","ad":"C","baglantilar":7}]}
            """#
        guard case .bagliCihazlar(let liste) = try GelenIleti(satir: Data(satir.utf8)) else { return }
        let simdi = Date(timeIntervalSince1970: 1_799_143_200)
        #expect(liste.map { $0.baglantiMetni(simdi: simdi) } == ["Ekran, Terminal · 1 saat 5 dk", "Şimdi bağlı", "Şimdi bağlı"])
        let yeni = BagliCihaz(id: "d", ad: "D", baglantilar: [.init(tur: "ekran", baslangic: simdi - 30)])
        #expect(yeni.baglantiMetni(simdi: simdi) == "Ekran")
        #expect(yeni.baglantiMetni(simdi: simdi + 90) == "Ekran · 2 dk")
    }

    // MARK: Panel

    @Test func kapananPanelBastanAcilir() {
        erisim(.acik)
        durum.isle(.cihazlar([mini]))
        durum.cihazEki = .kullaniciAdi(cihazID: "1", hata: nil)
        durum.oturumlarAcik = true
        durum.oturumEki = .adVer(hata: nil)
        durum.panelKapandi()
        #expect(durum.cihazEki == nil)
        #expect(!durum.oturumlarAcik)
        #expect(durum.oturumEki == nil)

        durum.cihazEki = .kullaniciAdi(cihazID: "1", hata: nil)
        durum.isle(.cihazlar([mini]))
        #expect(durum.cihazEki != nil)
        durum.isle(.cihazlar([]))
        #expect(durum.cihazEki == nil)
    }

    @Test func uzunListeYarimSatirlaBiter() {
        #expect(ListeYerlesimi.yukseklik(tamami: 132, yer: 500) == 132)
        #expect(ListeYerlesimi.yukseklik(tamami: 132, yer: .infinity) == 132)
        #expect(ListeYerlesimi.yukseklik(tamami: 211.3, yer: 211.2) == 211.3, "yuvarlama farkı")
        #expect(ListeYerlesimi.yukseklik(tamami: 880, yer: 300) == 6.5 * 44)
        #expect(ListeYerlesimi.yukseklik(tamami: 880, yer: 0) == 1.5 * 44)
    }

    /// Gerçek pencere açılmaz; pencerenin bildirdiği hâller taklit edilir. Kapanma iki yoldan
    /// da tek başına görülmeli.
    @Test(arguments: [true, false])
    func gozcuPanelinAcilipKapandiginiGorur(kvo: Bool) {
        final class SahtePencere: NSWindow {
            var acik = false
            override var isVisible: Bool { acik }
        }
        let pencere = SahtePencere(
            contentRect: .init(x: 0, y: 0, width: 9, height: 9), styleMask: .borderless, backing: .buffered, defer: true)
        pencere.isReleasedWhenClosed = false
        let gozcu = GozcuGorunumu()
        var olaylar: [Bool] = []
        gozcu.degisti = { olaylar.append($0) }
        pencere.contentView = gozcu
        func gecis(_ acik: Bool, _ bildirim: Notification.Name) {
            if kvo { pencere.willChangeValue(for: \.isVisible) }
            pencere.acik = acik
            if kvo { pencere.didChangeValue(for: \.isVisible) } else {
                NotificationCenter.default.post(name: bildirim, object: pencere)
            }
        }
        gecis(true, NSWindow.didBecomeKeyNotification)
        gecis(true, NSWindow.didChangeOcclusionStateNotification)
        #expect(olaylar == [true])
        gecis(false, NSWindow.didChangeOcclusionStateNotification)
        #expect(olaylar == [true, false])
        gecis(true, NSWindow.didBecomeKeyNotification)
        #expect(olaylar == [true, false, true])
        // Hiç bildirilmeyen kapanmayı yoklamanın sorusu yakalar.
        pencere.acik = false
        #expect(!gozcu.denetle())
        gecis(true, NSWindow.didBecomeKeyNotification)
        #expect(olaylar == [true, false, true, false, true])
    }
}
