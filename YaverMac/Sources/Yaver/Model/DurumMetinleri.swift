import Foundation

/// Durumdan türetilen metin ve kararlar. Görünümden ayrı durur ki her durumun
/// karşılığı ekran açılmadan denetlenebilsin.
extension UygulamaDurumu {
    /// Bu Mac'in adının altındaki satır.
    var durumMetni: String {
        switch servis {
        case .baslatiliyor: return "Başlatılıyor…"
        case .yenidenBaslatiliyor: return "Yeniden başlatılıyor…"
        case .baslatilamadi: return "Yaver çalışmıyor"
        case .calisiyor: break
        }
        // Yanıt beklenirken anahtar yeni yerindedir; yazı onunla çelişmesin.
        if let istenen = istenenErisim, istenen != erisim.erisim {
            return istenen ? "Uzaktan erişim açılıyor…" : "Uzaktan erişim kapatılıyor…"
        }
        switch erisim.asama {
        case .kapali: return "Uzaktan erişim kapalı"
        case .hazirlaniyor: return "Uzaktan erişim hazırlanıyor…"
        // Kimin bağlı olduğu hemen altındaki bölümde yazar.
        case .acik: return "Uzaktan erişim açık"
        case .onayGerekli: return "Tailscale onayı bekleniyor"
        case .hata: return "Uzaktan erişim açılamadı"
        case .bilinmeyen: return "Uzaktan erişimin durumu bilinmiyor"
        }
    }

    var islemSuruyor: Bool {
        switch servis {
        case .baslatiliyor, .yenidenBaslatiliyor: true
        case .baslatilamadi: false
        case .calisiyor: istenenErisim != nil || erisim.asama == .hazirlaniyor
        }
    }

    /// Telefonun açacağı adres; QR'a da bu yazılır. Erişim açık değilken adres gösterilmez.
    var telefonAdresi: URL? {
        guard servisHazir, erisim.asama == .acik,
              var parcalar = URLComponents(string: erisim.adres),
              parcalar.scheme == "https", parcalar.host?.isEmpty == false
        else { return nil }
        if parcalar.path.isEmpty { parcalar.path = "/" }
        return parcalar.url
    }

    /// "Telefonda Aç…" neden kullanılamıyor; kullanılabiliyorsa `nil`.
    var telefondaAcEngeli: String? {
        switch servis {
        case .baslatiliyor, .yenidenBaslatiliyor: return "Yaver başlayınca kullanılabilir."
        case .baslatilamadi: return "Yaver çalışmıyor."
        case .calisiyor: break
        }
        switch erisim.asama {
        case .kapali: return "Önce uzaktan erişimi aç."
        case .hazirlaniyor: return "Uzaktan erişim hazır olunca kullanılabilir."
        case .onayGerekli: return "Önce Tailscale onayını ver."
        case .hata, .bilinmeyen: return "Uzaktan erişim açık değil."
        case .acik: return telefonAdresi == nil ? "Bu Mac’in adresi henüz hazır değil." : nil
        }
    }

    /// O an bağlı olanlar. Bağlantı var ama kime ait olduğu bilinmiyorsa (liste gelmedi)
    /// tek adsız satır gösterilir: bağlantı hiçbir koşulda gizli kalmamalı.
    var bagliCihazlar: [BagliCihaz] {
        guard servisHazir, erisim.asama == .acik, erisim.bagliSayisi > 0 else { return [] }
        return bagliListesi.isEmpty ? [.bilinmeyen] : bagliListesi
    }

    private var baglilarinAdi: String {
        let baglilar = bagliCihazlar
        return baglilar.count == 1 ? baglilar[0].bilinen ? baglilar[0].ad : "bir cihaz" : "\(baglilar.count) cihaz"
    }

    var cihazBolumu: CihazBolumu {
        if case .baslatilamadi = servis { return .gizli }
        if let hata = cihazListesi.hata { return .hata(HataMetni(hata)) }
        guard let cihazlar = cihazListesi.cihazlar else { return servisHazir ? .yukleniyor : .gizli }
        return cihazlar.isEmpty ? .bos : .liste(cihazlar)
    }

    var oturumBolumu: OturumBolumu {
        if case .baslatilamadi = servis { return .gizli }
        if oturumListesi.desteklenmiyor { return .gizli }
        if let hata = oturumListesi.hata { return .hata(HataMetni(hata)) }
        guard let oturumlar = oturumListesi.oturumlar else { return servisHazir ? .yukleniyor : .gizli }
        return oturumListesi.tmux ? .liste(oturumlar) : .tmuxYok
    }

    /// Bütün Mac'lerdeki ajanlar, sıralı. Listede artık olmayan ya da kapanan Mac'inkiler düşer:
    /// eskimiş bir "seni bekliyor" kimseyi yanıltmasın.
    var ajanlar: [AjanSatiri] {
        guard servisHazir else { return [] }
        return AjanSatiri.sirala(macAjanlari.flatMap { mac -> [AjanSatiri] in
            if mac.buMac { return mac.ajanlar.map { AjanSatiri(ajan: $0, cihazID: AjanSatiri.buMac, macAdi: macAdi) } }
            guard let cihaz = cihazListesi.cihazlar?.first(where: { $0.id == mac.cihaz }), cihaz.acik else { return [] }
            return mac.ajanlar.map { AjanSatiri(ajan: $0, cihazID: cihaz.id, macAdi: cihaz.ad) }
        })
    }

    /// Bu Mac'in tmux dışındaki, öbür Mac'lerin bütün açık terminalleri; hiç yoksa Mac de yoktur.
    var acikTerminaller: [AcikTerminaller] {
        guard servisHazir else { return [] }
        return macAjanlari.compactMap { mac in
            if mac.buMac { return AcikTerminaller(cihazID: AjanSatiri.buMac, macAdi: macAdi, pencereler: mac.pencereler) }
            guard let cihaz = cihazListesi.cihazlar?.first(where: { $0.id == mac.cihaz }), cihaz.acik else { return nil }
            return AcikTerminaller(cihazID: cihaz.id, macAdi: cihaz.ad, oturumlar: mac.oturumlar, pencereler: mac.pencereler)
        }
    }

    /// - Parameter cihazID: Tailnet cihazının kimliği ya da `AjanSatiri.buMac`.
    func ajanlar(_ cihazID: String) -> [AjanSatiri] { ajanlar.filter { $0.cihazID == cihazID } }

    /// Kartın durumunun yanına yazılır: "Açık · 2 ajan". Biten sayılmaz.
    func ajanEkiyle(_ metin: String, _ cihazID: String) -> String {
        let suren = ajanlar(cihazID).count { $0.ajan.durum != .bitti }
        return suren > 0 ? "\(metin) · \(suren) ajan" : metin
    }

    /// Karta tıklayınca altında o Mac'in ajanları açılır, yeniden tıklayınca kapanır.
    func ajanlariAcKapat(_ cihazID: String) {
        if cihazEki == .ajanlar(cihazID: cihazID) {
            cihazEki = nil
        } else if !ajanlar(cihazID).isEmpty {
            cihazEki = .ajanlar(cihazID: cihazID)
        }
    }

    /// "Yeni Oturum" kullanılabilir mi. Liste okunamadıysa da denenebilir; nedeni servis söyler.
    var oturumAcilabilir: Bool {
        guard servisHazir, acilanOturum == nil else { return false }
        return switch oturumBolumu {
        case .liste, .hata: true
        case .gizli, .yukleniyor, .tmuxYok: false
        }
    }

    /// Tailscale kapalıyken hem erişim hem liste aynı nedeni bildirir. Neden bir kez,
    /// "Tailscale’i Aç" düğmesinin durduğu cihaz bölümünde yazılır; erişim zaten
    /// Tailscale gelince kendiliğinden açılır.
    var erisimHatasiCihazlarda: Bool {
        guard case .hata = cihazBolumu else { return false }
        return erisim.asama == .hata && sonHata == cihazListesi.hata
    }

    /// `DurumUyarilari` bir şey gösteriyor mu; boşsa ana pencerede ona ayrı yüzey açılmaz.
    var uyariVar: Bool {
        if kurulumUyarisi { return true }
        if case .baslatilamadi = servis { return true }
        if servisHazir, erisim.asama == .hata { return !erisimHatasiCihazlarda }
        return sonHata != nil || servisHazir && erisim.asama == .onayGerekli
    }

    var kurulumBolumu: KurulumBolumu {
        if case .baslatilamadi(let neden) = servis { return .hata(HataMetni(neden), yenidenDenenir: true) }
        if kurulum.yanitsiz {
            return .hata(
                HataMetni("Yaver’in arka plan servisi yanıt vermiyor. Birazdan düzelmezse Yaver’den çıkıp yeniden aç."),
                yenidenDenenir: false)
        }
        if let hata = kurulum.hata { return .hata(HataMetni(hata), yenidenDenenir: false) }
        return kurulum.maddeler.map { .liste($0) } ?? .yukleniyor
    }

    /// "Bitti" kullanılabilir mi. Eski listeye değil, o an ekranda duran listeye bakılır.
    var kurulumHazir: Bool {
        if case .liste(let maddeler) = kurulumBolumu { maddeler.hazir } else { false }
    }

    /// Kurulum sayfasının üstündeki başlık ve altındaki cümle.
    func karsilama(ilkKez: Bool) -> (baslik: String, aciklama: String) {
        if kurulumHazir {
            return ("Yaver hazır", "Bu Mac’i telefonunda açmak için Cihazlar sayfasında Telefonda Aç’a tıkla. Yaver menü çubuğunda da durur.")
        }
        if ilkKez {
            return ("Yaver’e hoş geldin", "Bu Mac’in ekranını ve terminalini telefonundan ya da başka bir Mac’ten kullanırsın. Önce birkaç şey gerekiyor.")
        }
        guard case .liste = kurulumBolumu else { return ("Bu Mac denetleniyor", "Yaver, çalışması için gerekenleri burada denetler.") }
        return ("Kurulum tamamlanmadı", "Eksikleri tamamla. Yaptığın değişiklik burada kendiliğinden görünür.")
    }

    /// "Bitti"nin yanındaki not: neden basılamadığı ya da kalan eksiğin beklediği.
    var kurulumNotu: String? {
        guard case .liste(let maddeler) = kurulumBolumu else { return nil }
        let kalan = maddeler.count { $0.zorunlu && $0.durum != .tamam }
        if kalan > 0 { return "Bitirmek için \(kalan) adım kaldı." }
        return maddeler.contains { $0.durum == .istegeBagli } ? "İsteğe bağlı olanları sonra da tamamlayabilirsin." : nil
    }

    var menuSimgesi: MenuSimgesi {
        if case .baslatilamadi = servis { return .yapilacakVar(neden: "çalışmıyor") }
        guard servisHazir else { return .kapali }
        switch erisim.asama {
        case .onayGerekli: return .yapilacakVar(neden: "Tailscale onayı bekliyor")
        case .hata: return .yapilacakVar(neden: "uzaktan erişim açılamadı")
        case .acik: return bagliCihazlar.isEmpty ? .acik : .bagli(kim: baglilarinAdi)
        case .kapali, .hazirlaniyor, .bilinmeyen:
            return kurulumUyarisi ? .yapilacakVar(neden: "kurulum tamamlanmadı") : .kapali
        }
    }
}

/// Menü çubuğu simgesinin durumu.
enum MenuSimgesi: Equatable {
    case acik, kapali
    case bagli(kim: String)
    case yapilacakVar(neden: String)

    var cizim: MenuCizimi {
        switch self {
        case .acik: .olagan
        case .kapali: .kapali
        case .bagli: .bagli
        case .yapilacakVar: .dikkat
        }
    }

    /// Kapalı hâl ayrıca eğik çizgilidir; yalnız soluk olsaydı etkin olmayan ekranınkine karışırdı.
    var opaklik: Double { self == .kapali ? 0.6 : 1 }

    var erisilebilirlikEtiketi: String {
        switch self {
        case .acik: "Yaver, uzaktan erişim açık"
        case .kapali: "Yaver, uzaktan erişim kapalı"
        case .bagli(let kim): "Yaver, \(kim) bağlı"
        case .yapilacakVar(let neden): "Yaver, \(neden)"
        }
    }
}

/// Menü çubuğundaki dört görüntü. Her biri `Resources/` içinde iki dosyadır: `<ad>-18.png` 1x,
/// `<ad>-36.png` 2x ekran için.
enum MenuCizimi: String, CaseIterable {
    case olagan = "menu-olagan"
    case bagli = "menu-bagli"
    case dikkat = "menu-dikkat"
    case kapali = "menu-kapali"
}
