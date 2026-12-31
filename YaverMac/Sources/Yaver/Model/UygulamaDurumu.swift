import Foundation
import Observation

/// `yaver-servis` sürecinin arayüzde gösterilen hâli.
enum ServisDurumu: Equatable {
    case baslatiliyor
    /// Süreç açıldığında değil, ilk `durum` iletisi geldiğinde geçerlidir.
    case calisiyor
    case yenidenBaslatiliyor(deneme: Int, enCok: Int)
    case baslatilamadi(neden: String)
}

/// Arayüzün tek veri kaynağı. Görünümler buradan okur, değişikliği
/// `ServisYoneticisi` üzerinden ister; böylece ekranda hep servisin söylediği durur.
@MainActor
@Observable
final class UygulamaDurumu {
    let macAdi: String
    var servis: ServisDurumu = .baslatiliyor
    private(set) var erisim = ErisimDurumu()
    private(set) var cihazListesi = CihazListesi()
    /// Bir cihaz satırının altında açık duran kullanıcı adı alanı ya da uyarı.
    var cihazEki: CihazEki?
    private(set) var oturumListesi = OturumListesi()
    /// Oturumlar bölümünde açık duran ad alanı, bitirme onayı ya da uyarı.
    var oturumEki: OturumEki?
    /// Panelde bütün oturumların alt ekranı açık.
    var oturumlarAcik = false {
        didSet { if oturumlarAcik != oldValue { oturumEki = nil } }
    }
    private(set) var acilanOturum: AcilanOturum?
    /// Servisin son ajan listesi. Ekranda duran `ajanlar`'dır.
    private(set) var macAjanlari: [MacAjanlari] = []
    private(set) var gosterilenAjan: GosterilenAjan?
    var ajanUyarisi: AjanUyarisi?
    @ObservationIgnored private var ajanIstegi: Date?
    /// Bitirilmesi istenen oturumlar ve o zamandan beri gelen, onları hâlâ içeren liste sayısı.
    private(set) var bitirilenler: [OturumAdi: Int] = [:]
    private(set) var adlandirilan: Adlandirma?
    /// Servisin bildirdiği bağlı cihazlar. Ekranda duran `bagliCihazlar`'dır.
    private(set) var bagliListesi: [BagliCihaz] = []
    private(set) var kurulum = KurulumDenetimi()
    /// Zorunlu bir maddenin eksik olduğu biliniyor. Pencere kapalıyken denetim yapılmaz; o sırada
    /// giderilen eksik, uzaktan erişimin açılmasından anlaşılır.
    private var kurulumEksik = false
    var sonHata: String?
    /// Anahtar Zinciri'nde uzak ekran girişi kayıtlı olan Mac kullanıcısı; kayıt yoksa `nil`.
    private(set) var ekranGirisKullanicisi: String?

    /// Kullanıcının seçtiği ama servisin henüz onaylamadığı konum. Anahtar,
    /// yanıt gelene kadar eski yerine geri sıçramasın diye tutulur.
    private(set) var istenenErisim: Bool?
    /// Bağlantısının kesilmesi istenen, servisin yeni durumu beklenen cihazlar.
    private(set) var kesilenler: Set<String> = []
    /// Onay sayfası açıldı; kullanıcı tarayıcıdan dönünce aynı düğmeyi yeniden görmesin.
    private(set) var onayBekleniyor = false

    /// Servis erişim hatasında önce durumu, hemen ardından nedenini yollar.
    @ObservationIgnored private var erisimNedeniBekleniyor = false

    init(macAdi: String = BuMac.ad) { self.macAdi = macAdi }

    var servisHazir: Bool { servis == .calisiyor }
    /// Panel ve menü çubuğu simgesi eksik kurulumu söylesin mi. Servis yokken asıl sorun odur.
    var kurulumUyarisi: Bool { servisHazir && kurulumEksik }
    var erisimAnahtari: Bool { istenenErisim ?? erisim.erisim }

    func ekranGirisiDegisti(_ kullanici: String?) {
        ekranGirisKullanicisi = kullanici
    }

    func erisimIstendi(_ acik: Bool) {
        istenenErisim = acik
        sonHata = nil
    }

    func onaySayfasiAcildi() {
        onayBekleniyor = true
    }

    /// - Parameter kim: Bağlı cihazın kimliği; kim olduğu bilinmiyorsa `nil`.
    func kesmeIstendi(_ kim: String?) {
        kesilenler.insert(kim ?? BagliCihaz.bilinmeyen.id)
        sonHata = nil
    }

    /// Liste yalnızca ekranda görünürken istenir.
    /// - Returns: İstek servise yollanmalı mı.
    func cihazlarIstendi(simdi: Date = .now) -> Bool {
        guard servisHazir, !oturumlarAcik else { return false }
        return cihazListesi.iste(simdi: simdi)
    }

    /// - Returns: İstek servise yollanmalı mı.
    func oturumlarIstendi(simdi: Date = .now) -> Bool {
        guard servisHazir else { return false }
        return oturumListesi.iste(simdi: simdi)
    }

    /// - Returns: İstek servise yollanmalı mı.
    func ajanlarIstendi(simdi: Date = .now) -> Bool {
        guard servisHazir else { return false }
        if let ajanIstegi, abs(simdi.timeIntervalSince(ajanIstegi)) < CihazListesi.istekOmru { return false }
        ajanIstegi = simdi
        return true
    }

    func ajanGostermeIstendi(_ satirID: String, simdi: Date = .now) {
        gosterilenAjan = GosterilenAjan(satirID: satirID, an: simdi)
        ajanUyarisi = nil
    }

    /// Yanıtı beklenen ajanı gösteren Mac; beklenmeyen yanıtta yoktur: durduk yerde ekran penceresi
    /// açılmamalı.
    func gosterenMac(cihaz: String, id: String, burada: Bool) -> String? {
        let kart = cihaz.isEmpty ? AjanSatiri.buMac : cihaz
        guard gosterilenAjan?.satirID == "\(kart) \(id)" else { return nil }
        return burada ? AjanSatiri.buMac : kart
    }

    func oturumAcmaIstendi(_ ad: OturumAdi?, simdi: Date = .now) {
        acilanOturum = AcilanOturum(ad: ad, an: simdi)
        // Ad alanı yanıta kadar kalır: ad doluysa kullanıcı onu yeniden yazmasın.
        oturumEki = ad == nil ? nil : .adVer(hata: nil)
        sonHata = nil
    }

    func oturumVar(_ ad: OturumAdi) -> Bool {
        oturumListesi.oturumlar?.contains { $0.ad == ad } ?? false
    }

    /// Kullanıcının beklemediği bir oturum durduk yerde terminal penceresi açmamalı.
    func oturumBekleniyor(_ ad: String) -> Bool {
        guard let acilanOturum else { return false }
        return acilanOturum.ad == nil || acilanOturum.ad?.metin == ad
    }

    func bitirmeIstendi(_ ad: OturumAdi) {
        oturumEki = nil
        bitirilenler[ad] = 0
        sonHata = nil
    }

    func adlandirmaIstendi(_ ad: OturumAdi, simdi: Date = .now) {
        adlandirilan = Adlandirma(ad: ad, an: simdi)
        // Alan yanıta kadar kalır: ad kullanılıyorsa kullanıcı onu yeniden yazmasın.
        oturumEki = .yeniAd(ad, hata: nil)
        sonHata = nil
    }

    /// Sistem panelleri gibi: yeniden açılınca baştan başlar.
    func panelKapandi() {
        cihazEki = nil
        ajanUyarisi = nil
        oturumEki = nil
        oturumlarAcik = false
    }

    /// Ana pencerede sayfa değişti ya da pencere kapandı: yarım kalan form ve onay arkada kalmaz.
    func sayfaBirakildi() {
        cihazEki = nil
        ajanUyarisi = nil
        oturumEki = nil
    }

    /// - Returns: İstek servise yollanmalı mı.
    func kurulumIstendi(simdi: Date = .now) -> Bool {
        kurulum.iste(servisHazir: servisHazir, simdi: simdi)
    }

    func kurulumSayfasiKapandi() {
        kurulum.birak()
    }

    func isle(_ ileti: GelenIleti, simdi: Date = .now) {
        switch ileti {
        case .durum(let yeni):
            erisimNedeniBekleniyor = yeni.asama == .hata && erisim.asama != .hata
            // Tailscale art arda iki ayrı onay isteyebilir (HTTPS, sonra Serve); ikincisinin
            // sayfası henüz açılmamıştır.
            if yeni.asama != .onayGerekli || yeni.serveOnayAdresi != erisim.serveOnayAdresi { onayBekleniyor = false }
            if yeni.bagliSayisi == 0 { kesilenler = [] }
            // Düzelen erişimin eski hatası panelde kalmasın.
            if erisim.asama == .hata, yeni.asama != .hata { sonHata = nil }
            servis = .calisiyor
            erisim = yeni
            istenenErisim = nil
            if yeni.asama == .acik { kurulumEksik = false }
        case .cihazlar(let liste):
            cihazListesi.geldi(liste)
            if let id = cihazEki?.cihazID, id != AjanSatiri.buMac, cihazListesi.cihazlar?.contains(where: { $0.id == id }) != true {
                cihazEki = nil
            }
        case .bagliCihazlar(let liste):
            bagliListesi = liste
            kesilenler.formIntersection(liste.map(\.id))
        case .kurulum(let maddeler):
            kurulum.geldi(maddeler)
            kurulumEksik = maddeler.contains { $0.zorunlu && $0.durum == .eksik }
        case .oturumlar(let yeni):
            oturumListesi.geldi(yeni)
            oturumlariIsle(simdi: simdi)
        case .oturumAcildi(let ad):
            guard oturumBekleniyor(ad) else { break }
            acilanOturum = nil
            if case .adVer = oturumEki { oturumEki = nil }
        case .ajanlar(let yeni):
            macAjanlari = yeni
            ajanIstegi = nil
            // Son ajanı da kapanan kartın altında boş bir yüzey kalmasın.
            if case .ajanlar(let id) = cihazEki, ajanlar(id).isEmpty { cihazEki = nil }
            if let gosterilenAjan, simdi.timeIntervalSince(gosterilenAjan.an) > GosterilenAjan.sabir { self.gosterilenAjan = nil }
        case .ajanGosterildi:
            gosterilenAjan = nil
        case .hata(let mesaj, let istek):
            if istek == "ajanGoster" {
                let metin = HataMetni(mesaj)
                if let gosterilenAjan {
                    ajanUyarisi = AjanUyarisi(satirID: gosterilenAjan.satirID, uyari: CihazUyarisi(baslik: metin.baslik, aciklama: metin.aciklama))
                }
                gosterilenAjan = nil
                return
            }
            // Ajan listesi yan bilgidir; okunamaması panelde hata olarak durmaz.
            if istek == "ajanlariIste" {
                ajanIstegi = nil
                return
            }
            if oturumunHatasi(mesaj, istek) { return }
            if istek == "kurulumDenetle" {
                kurulum.hataGeldi(mesaj)
                return
            }
            if listeninHatasi(istek) {
                // Liste istekleri birlikte gider; sahibi söylenmeyen hata cihazlarındır, çünkü
                // Tailscale kapanabilir, tmux'un listesi ise pek düşmez.
                if istek == nil, !cihazListesi.istekBekliyor {
                    oturumListesi.hataGeldi(mesaj)
                } else {
                    cihazListesi.hataGeldi(mesaj)
                }
                return
            }
            erisimNedeniBekleniyor = false
            sonHata = mesaj
            // İstek reddedilmiş olabilir; anahtar servisin bildirdiği yere döner.
            istenenErisim = nil
            kesilenler = []
            acilanOturum = nil
            bitirilenler = [:]
            adlandirilan = nil
        case .ekranGirisiIste, .ekranGirisiSakla, .ekranGirisiSil:
            // Anahtar Zinciri'ne `ServisYoneticisi` gider; sonucu `ekranGirisiDegisti` ile gelir.
            break
        case .bilinmeyen:
            break
        }
    }

    /// Servis hatanın hangi isteğe ait olduğunu söylemiyorsa: liste bekleniyorsa ve başka
    /// yanıt beklenmiyorsa listenindir. Kullanıcının başlattığı iş önce gelir, çünkü yanıtsız
    /// kalırsa ekranı bekler durumda takılır; liste ise birkaç saniye sonra yeniden istenir.
    private func listeninHatasi(_ istek: String?) -> Bool {
        if let istek { return istek == "cihazlariIste" }
        return (cihazListesi.istekBekliyor || oturumListesi.istekBekliyor) && !erisimNedeniBekleniyor
            && !kullaniciIsiSuruyor
    }

    /// Kullanıcının başlattığı, yanıtı beklenen bir iş var.
    private var kullaniciIsiSuruyor: Bool {
        istenenErisim != nil || !kesilenler.isEmpty || acilanOturum != nil || !bitirilenler.isEmpty
            || adlandirilan != nil
    }

    /// Oturum isteklerinin hatası kendi bölümünde, işin yapıldığı yerde gösterilir.
    /// - Returns: Hata işlendi mi.
    private func oturumunHatasi(_ mesaj: String, _ istek: String?) -> Bool {
        // Eski servis oturum iletilerini tanımaz ve her yoklamada bunu söylerdi.
        if mesaj == "Bilinmeyen ileti tipi.", oturumListesi.istekBekliyor,
           istek == "oturumlariIste" || istek == nil && !kullaniciIsiSuruyor {
            oturumListesi.istekTaninmadi()
            return true
        }
        switch istek {
        case "oturumlariIste":
            oturumListesi.hataGeldi(mesaj)
        case "oturumAc":
            let metin = HataMetni(mesaj)
            oturumEki = acilanOturum?.ad == nil
                ? .uyari(CihazUyarisi(baslik: metin.baslik, aciklama: metin.aciklama)) : .adVer(hata: mesaj)
            acilanOturum = nil
        case "oturumBitir":
            let metin = HataMetni(mesaj)
            oturumEki = .uyari(CihazUyarisi(baslik: metin.baslik, aciklama: metin.aciklama))
            bitirilenler = [:]
        case "oturumAdlandir":
            oturumEki = adlandirilan.map { .yeniAd($0.ad, hata: mesaj) }
            adlandirilan = nil
        default:
            return false
        }
        return true
    }

    /// Yeni listeyle kapanan bekleyişler.
    private func oturumlariIsle(simdi: Date) {
        let adlar = Set((oturumListesi.oturumlar ?? []).map(\.ad))
        switch oturumEki {
        case .bitirmeOnayi(let ad), .yeniAd(let ad, _): if !adlar.contains(ad) { oturumEki = nil }
        default: break
        }
        if let bekleyen = adlandirilan {
            if !adlar.contains(bekleyen.ad) {
                adlandirilan = nil
            } else if simdi.timeIntervalSince(bekleyen.an) > AcilanOturum.sabir {
                adlandirilan = nil
                oturumEki = .yeniAd(bekleyen.ad, hata: "Ad değiştirilemedi. Yeniden dene.")
            }
        }
        for (ad, sayi) in bitirilenler {
            if !adlar.contains(ad) {
                bitirilenler[ad] = nil
            } else if sayi == 0 {
                // İlk liste, istekten önce yola çıkmış olabilir.
                bitirilenler[ad] = 1
            } else {
                bitirilenler[ad] = nil
                oturumEki = .uyari(CihazUyarisi(baslik: "“\(ad.metin)” bitirilemedi", aciklama: "Yeniden dene."))
            }
        }
        if let acilan = acilanOturum, simdi.timeIntervalSince(acilan.an) > AcilanOturum.sabir {
            acilanOturum = nil
            oturumEki = .uyari(CihazUyarisi(baslik: "Oturum açılamadı", aciklama: "Yeniden dene."))
        }
    }

    /// Servis yokken eski adresi ya da listeyi göstermek, çalışmayan bir
    /// bağlantıyı açık gibi gösterir. Yeni servis hepsini yeniden yollar.
    func servisKapandi() {
        erisim = ErisimDurumu()
        istenenErisim = nil
        bagliListesi = []
        kesilenler = []
        onayBekleniyor = false
        erisimNedeniBekleniyor = false
        acilanOturum = nil
        bitirilenler = [:]
        adlandirilan = nil
        macAjanlari = []
        gosterilenAjan = nil
        ajanUyarisi = nil
        ajanIstegi = nil
        kurulum.servisKapandi()
        cihazListesi.servisKapandi()
        oturumListesi.servisKapandi()
    }
}
