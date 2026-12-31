import Foundation
import Testing
@testable import Yaver

@MainActor
struct UygulamaDurumuTests {
    private let adres = "https://ornek-mac.tail1234.ts.net:7443"

    private func hazir(_ asama: ErisimAsamasi = .acik, erisim: Bool = true, bagliSayisi: Int = 0) -> UygulamaDurumu {
        let durum = UygulamaDurumu(macAdi: "Örnek Mac")
        durum.isle(.durum(ErisimDurumu(
            erisim: erisim, asama: asama, adres: asama == .acik ? adres : "", bagliSayisi: bagliSayisi)))
        return durum
    }

    @Test func anahtarYanitaKadarIstenenYerdeDurur() {
        let durum = UygulamaDurumu()
        durum.isle(.durum(ErisimDurumu(erisim: false)))
        #expect(durum.servisHazir)

        durum.erisimIstendi(true)
        #expect(durum.erisimAnahtari)
        #expect(durum.durumMetni == "Uzaktan erişim açılıyor…")
        #expect(durum.islemSuruyor)
        durum.isle(.durum(ErisimDurumu(erisim: true, adres: adres)))
        #expect(durum.erisimAnahtari)
        #expect(!durum.islemSuruyor)

        durum.erisimIstendi(false)
        durum.isle(.hata(mesaj: "kapatılamadı"))
        #expect(durum.erisimAnahtari)
        #expect(durum.sonHata == "kapatılamadı")
    }

    @Test func servisKapanincaEskiBilgiKalmaz() {
        let durum = hazir(bagliSayisi: 1)
        durum.isle(.bagliCihazlar([BagliCihaz(id: "a1", ad: "Örnek iPhone")]))
        durum.kesmeIstendi("a1")
        durum.servisKapandi()
        #expect(!durum.erisimAnahtari)
        #expect(durum.erisim.adres.isEmpty)
        #expect(durum.bagliListesi.isEmpty)
        #expect(durum.kesilenler.isEmpty)
    }

    /// Anahtarın yanındaki yazı, simge ve "Telefonda Aç…" aynı durumu söylemeli.
    @Test(arguments: [
        (ErisimAsamasi.kapali, "Uzaktan erişim kapalı", MenuSimgesi.kapali, false),
        (.hazirlaniyor, "Uzaktan erişim hazırlanıyor…", .kapali, true),
        (.acik, "Uzaktan erişim açık", .acik, false),
        (.onayGerekli, "Tailscale onayı bekleniyor", .yapilacakVar(neden: "Tailscale onayı bekliyor"), false),
        (.hata, "Uzaktan erişim açılamadı", .yapilacakVar(neden: "uzaktan erişim açılamadı"), false),
        (.bilinmeyen, "Uzaktan erişimin durumu bilinmiyor", .kapali, false),
    ])
    func asamaMetinleri(asama: ErisimAsamasi, metin: String, simge: MenuSimgesi, suruyor: Bool) {
        let durum = hazir(asama)
        #expect(durum.durumMetni == metin)
        #expect(durum.menuSimgesi == simge)
        #expect(durum.islemSuruyor == suruyor)
        #expect((durum.telefondaAcEngeli == nil) == (asama == .acik))
        #expect((durum.telefonAdresi != nil) == (asama == .acik))
    }

    @Test func servisHazirDegilkenTelefondaAcilamaz() {
        let durum = UygulamaDurumu(macAdi: "Örnek Mac")
        #expect(durum.telefondaAcEngeli != nil)
        #expect(durum.menuSimgesi == .kapali)
        durum.servis = .baslatilamadi(neden: "yok")
        #expect(durum.telefondaAcEngeli == "Yaver çalışmıyor.")
        #expect(durum.menuSimgesi == .yapilacakVar(neden: "çalışmıyor"))
    }

    @Test func bagliykenSimgeDegisir() {
        let durum = hazir(bagliSayisi: 2)
        #expect(durum.menuSimgesi == .bagli(kim: "bir cihaz"))
        #expect(durum.durumMetni == "Uzaktan erişim açık")
    }

    @Test func qrAdresiEgikCizgiyleBiter() {
        #expect(hazir().telefonAdresi?.absoluteString == adres + "/")
        for bozuk in ["", "http://ornek-mac.tail1234.ts.net:7443", "ornek-mac", "https://"] {
            let durum = hazir()
            durum.isle(.durum(ErisimDurumu(erisim: true, adres: bozuk)))
            #expect(durum.telefonAdresi == nil, "\(bozuk)")
            #expect(durum.telefondaAcEngeli != nil)
        }
    }

    /// Servis hatayı `durum`'dan önce de sonra da yollayabilir.
    @Test func duzelenErisiminHatasiSilinir() {
        let durum = hazir(.hazirlaniyor)
        durum.isle(.hata(mesaj: "Tailscale kapalı."))
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .hata)))
        #expect(durum.sonHata == "Tailscale kapalı.")
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik, adres: adres)))
        #expect(durum.sonHata == nil)
    }
}
