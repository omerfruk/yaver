import Foundation
import Testing
@testable import Yaver

struct KurulumIletisiTests {
    private func coz(_ maddeler: String) throws -> [KurulumMaddesi] {
        guard case .kurulum(let liste) = try GelenIleti(satir: Data(#"{"tip":"kurulum","maddeler":\#(maddeler)}"#.utf8))
        else { throw CocoaError(.coderInvalidValue) }
        return liste
    }

    private func madde(_ alanlar: String) throws -> KurulumMaddesi {
        try #require(coz(#"[{"id":"x","baslik":"B",\#(alanlar)}]"#).first)
    }

    @Test func servisinGercekSatiri() throws {
        let maddeler = KurulumOrnegi.httpsKapali.maddeler
        #expect(maddeler.map(\.id) == ["tailscale", "tailscale-giris", "https", "ekran-paylasma", "uzaktan-oturum", "tmux"])
        #expect(maddeler.map(\.zorunlu) == [true, true, true, false, false, false])
        #expect(maddeler.map(\.durum) == [.tamam, .tamam, .eksik, .istegeBagli, .istegeBagli, .istegeBagli])
        #expect(maddeler[2].baslik == "HTTPS kapalı")
        #expect(maddeler[2].aciklama.hasPrefix("Telefonun bu Mac’e yalnızca HTTPS ile bağlanır."))
        #expect(maddeler[2].eylem?.baslik == "DNS Sayfasını Aç")
        #expect(maddeler[2].eylem?.tur == .adres(try #require(URL(string: "https://login.tailscale.com/admin/dns"))))
        #expect(maddeler[3].eylem?.tur
            == .adres(try #require(URL(string: "x-apple.systempreferences:com.apple.Sharing-Settings.extension"))))
        #expect(maddeler[0].eylem == nil)
        #expect(maddeler[5].eylem == nil)
        #expect(KurulumOrnegi.kapali.maddeler[1].eylem?.tur == .tailscaleAc)
    }

    @Test(arguments: [
        (#""durum":"tamam""#, KurulumMaddesi.Durum.tamam), (#""durum":"eksik""#, .eksik),
        (#""durum":"istegeBagli""#, .istegeBagli), (#""durum":"bilinmiyor""#, .bilinmiyor),
        (#""durum":"yarinki""#, .bilinmiyor), (#""durum":null"#, .bilinmiyor), (#""durum":3"#, .bilinmiyor), (#""y":1"#, .bilinmiyor),
    ])
    func durumlar(alan: String, beklenen: KurulumMaddesi.Durum) throws {
        #expect(try madde(alan).durum == beklenen)
    }

    @Test func eksikVeFazlaAlanCokertmez() throws {
        let yalin = try madde(#""durum":"tamam","zorunlu":true,"yeni":{"a":[1]}"#)
        #expect(yalin == KurulumMaddesi(id: "x", baslik: "B", durum: .tamam, zorunlu: true))
        // Zorunluluğu söylenmeyen madde, isteğe bağlı olduğu bilinmedikçe zorunludur.
        #expect(try madde(#""durum":"tamam""#).zorunlu)
        #expect(try madde(#""durum":"yarinki","zorunlu":null"#).zorunlu)
        #expect(try !madde(#""durum":"istegeBagli""#).zorunlu)
        #expect(try coz("null").isEmpty)
    }

    /// Okunamayan zorunlu madde sessizce düşseydi kurulum bitmiş görünürdü.
    @Test(arguments: [#"[{"baslik":"B"}]"#, #"[{"id":"x"}]"#, #"["tmux"]"#, #"[{"id":"a","baslik":"A"},null]"#])
    func okunamayanMaddeListeyiReddettirir(maddeler: String) {
        #expect(throws: (any Error).self) { try coz(maddeler) }
    }

    @Test(arguments: [
        #"{"tur":"yarinki","baslik":"Aç"}"#, #"{"tur":"adres","baslik":"Aç"}"#, #"{"tur":"adres","baslik":"","adres":"https://a.test"}"#,
        #"{"tur":"adres","baslik":"Aç","adres":"file:///Applications"}"#, #"{"baslik":"Aç"}"#, #"{"tur":"tailscale-ac"}"#, "null", "7",
    ])
    func taninmayanEylemDugmesizdir(eylem: String) throws {
        let madde = try madde(#""durum":"eksik","aciklama":"A","eylem":\#(eylem)"#)
        #expect(madde.eylem == nil)
        #expect(madde.durum == .eksik && madde.aciklama == "A")
    }

    @Test(arguments: [
        "https://tailscale.com/download", "HTTPS://tailscale.com", "x-apple.systempreferences:",
        "x-apple.systempreferences:com.apple.Sharing-Settings.extension",
    ])
    func izinliAdres(metin: String) { #expect(KurulumEylemi.dogrula(metin)?.absoluteString == metin) }

    @Test(arguments: [
        "http://tailscale.com", "file:///Applications/Calculator.app", "javascript:alert(1)", "ornek://ac", "vnc://ornek-mac",
        "x-apple.systempreferences.sahte:x", "https:", "https:///yol", "https://tailscale.com@ornek.test", "https://a.test/ b",
        "tailscale.com", "//tailscale.com", " https://tailscale.com", "",
    ])
    func izinsizAdres(metin: String) { #expect(KurulumEylemi.dogrula(metin) == nil) }

    @Test func hazirKarari() {
        func m(_ durum: KurulumMaddesi.Durum, _ zorunlu: Bool) -> KurulumMaddesi {
            KurulumMaddesi(id: UUID().uuidString, baslik: "", durum: durum, zorunlu: zorunlu)
        }
        #expect(![KurulumMaddesi]().hazir)
        #expect(![m(.tamam, false)].hazir)
        #expect([m(.tamam, true), m(.istegeBagli, false), m(.bilinmiyor, false)].hazir)
        #expect(![m(.tamam, true), m(.eksik, true)].hazir)
        #expect(![m(.tamam, true), m(.bilinmiyor, true)].hazir)
        let hazirlar = KurulumOrnegi.allCases.filter(\.maddeler.hazir)
        #expect(hazirlar == [.tamam, .ekranKapali, .oturumKapali, .tmuxYok, .istegeBagli])
    }
}

@MainActor
struct KurulumDurumuTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let an = Date(timeIntervalSince1970: 1_799_143_200)

    private func erisim(_ asama: ErisimAsamasi = .kapali) {
        durum.isle(.durum(ErisimDurumu(erisim: asama != .kapali, asama: asama)))
    }

    private func gelsin(_ ornek: KurulumOrnegi) { durum.isle(.kurulum(ornek.maddeler)) }

    private var yanitsiz: Bool {
        if case .hata(let metin, false) = durum.kurulumBolumu { metin.baslik.contains("yanıt vermiyor") } else { false }
    }

    @Test func yanitGelmezseSoylenirGelinceDuzelir() {
        erisim()
        #expect(durum.kurulumIstendi(simdi: an))
        #expect(!durum.kurulumIstendi(simdi: an + 2), "yanıt beklenirken üst üste sorulmaz")
        #expect(durum.kurulumBolumu == .yukleniyor)
        #expect(durum.kurulumIstendi(simdi: an + KurulumDenetimi.sabir), "kaybolmuş sayılan istek yinelenir")
        #expect(yanitsiz)
        #expect(!durum.kurulumHazir)
        gelsin(.tamam)
        #expect(durum.kurulumBolumu == .liste(KurulumOrnegi.tamam.maddeler))
        #expect(durum.kurulumHazir)

        // Eski liste yerinde kalır, ama yanıt kesilirse doğruymuş gibi durmaz.
        #expect(durum.kurulumIstendi(simdi: an + 20))
        #expect(durum.kurulumHazir)
        _ = durum.kurulumIstendi(simdi: an + 20 + KurulumDenetimi.sabir)
        #expect(yanitsiz)
        #expect(!durum.kurulumHazir)
    }

    /// Hiç açılmayan servise soru gidemez; bekleyiş yine de biter.
    @Test func acilmayanServisDeYanitsizdir() {
        #expect(!durum.kurulumIstendi(simdi: an))
        #expect(durum.kurulumBolumu == .yukleniyor)
        #expect(!durum.kurulumIstendi(simdi: an + KurulumDenetimi.sabir))
        #expect(yanitsiz)
        durum.kurulumSayfasiKapandi()
        #expect(!durum.kurulumIstendi(simdi: an + 60))
        #expect(durum.kurulumBolumu == .yukleniyor, "pencere yeniden açılınca beklemek baştan başlar")

        durum.servis = .baslatilamadi(neden: "Servis bulunamadı. Yeniden kur.")
        #expect(durum.kurulumBolumu == .hata(HataMetni("Servis bulunamadı. Yeniden kur."), yenidenDenenir: true))
    }

    @Test func bosListeYanitSayilmaz() {
        erisim()
        _ = durum.kurulumIstendi(simdi: an)
        durum.isle(.kurulum([]))
        #expect(durum.kurulumBolumu == .yukleniyor)
        #expect(durum.kurulumIstendi(simdi: an + 2), "yeniden sorulur")
        _ = durum.kurulumIstendi(simdi: an + KurulumDenetimi.sabir)
        #expect(yanitsiz)
    }

    @Test func denetimHatasiPencerededir() {
        erisim()
        gelsin(.tamam)
        durum.isle(.hata(mesaj: "Denetim yapılamadı. Yeniden dene.", istek: "kurulumDenetle"))
        #expect(durum.kurulumBolumu == .hata(HataMetni("Denetim yapılamadı. Yeniden dene."), yenidenDenenir: false))
        #expect(durum.sonHata == nil, "panelde ikinci kez yazmaz")
        gelsin(.tamam)
        #expect(durum.kurulumHazir)
    }

    /// Servis yeniden başlarken liste kaybolup geri gelmez; yeni servise hemen sorulabilir.
    @Test func servisYenidenBaslarkenListeKalir() {
        erisim()
        gelsin(.kapali)
        #expect(durum.kurulumIstendi(simdi: an))
        durum.servisKapandi()
        durum.servis = .yenidenBaslatiliyor(deneme: 1, enCok: 5)
        #expect(durum.kurulumBolumu == .liste(KurulumOrnegi.kapali.maddeler))
        #expect(!durum.kurulumUyarisi, "servis yokken asıl sorun odur")
        erisim()
        #expect(durum.kurulumIstendi(simdi: an + 1))
        #expect(durum.kurulumUyarisi)
    }

    @Test func maddeninKimligiDurumlaDegismez() {
        let once = KurulumOrnegi.kuruluDegil.maddeler, sonra = KurulumOrnegi.tamam.maddeler
        #expect(once.map(\.id) == sonra.map(\.id))
        #expect(once[0].baslik != sonra[0].baslik)
        #expect(once[0].durum == .eksik && sonra[0].durum == .tamam)
    }

    @Test(arguments: KurulumOrnegi.allCases)
    func panelUyarisiYalnizcaZorunluEksikte(ornek: KurulumOrnegi) {
        erisim()
        #expect(!durum.kurulumUyarisi)
        #expect(durum.menuSimgesi == .kapali)
        gelsin(ornek)
        let beklenen = [.kuruluDegil, .kapali, .girisYok, .etiketli, .httpsKapali].contains(ornek)
        #expect(durum.kurulumUyarisi == beklenen)
        #expect(durum.menuSimgesi == (beklenen ? .yapilacakVar(neden: "kurulum tamamlanmadı") : .kapali))
    }

    /// Denetlenemeyen madde eksik sayılmaz.
    @Test func bilinmeyenZorunluUyarmaz() {
        erisim()
        durum.isle(.kurulum([KurulumMaddesi(id: "tailscale", baslik: "", durum: .bilinmiyor, zorunlu: true)]))
        #expect(!durum.kurulumUyarisi)
    }

    /// Pencere kapalıyken denetim yoktur; giderilen eksik uzaktan erişimin açılmasından anlaşılır.
    @Test func erisimAcilincaUyariKalkarGeriGelmez() {
        erisim(.hata)
        gelsin(.kapali)
        #expect(durum.kurulumUyarisi)
        #expect(durum.menuSimgesi == .yapilacakVar(neden: "uzaktan erişim açılamadı"))
        erisim(.acik)
        #expect(!durum.kurulumUyarisi)
        #expect(durum.menuSimgesi == .acik)
        erisim(.kapali)
        #expect(!durum.kurulumUyarisi)
        gelsin(.kapali)
        #expect(durum.kurulumUyarisi)
    }

    @Test func baslikVeNotDurumuSoyler() {
        #expect(durum.karsilama(ilkKez: true).baslik == "Yaver’e hoş geldin")
        #expect(durum.karsilama(ilkKez: false).baslik == "Bu Mac denetleniyor")
        #expect(durum.kurulumNotu == nil)
        erisim()
        gelsin(.kuruluDegil)
        #expect(durum.karsilama(ilkKez: true).baslik == "Yaver’e hoş geldin")
        #expect(durum.karsilama(ilkKez: false).baslik == "Kurulum tamamlanmadı")
        #expect(durum.kurulumNotu == "Bitirmek için 3 adım kaldı.")
        gelsin(.istegeBagli)
        #expect(durum.karsilama(ilkKez: true).baslik == "Yaver hazır")
        #expect(durum.karsilama(ilkKez: true).aciklama.contains("Telefonda Aç"))
        #expect(durum.kurulumNotu == "İsteğe bağlı olanları sonra da tamamlayabilirsin.")
        gelsin(.tamam)
        #expect(durum.kurulumNotu == nil)
    }
}
