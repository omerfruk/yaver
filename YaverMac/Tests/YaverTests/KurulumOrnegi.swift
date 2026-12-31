import Foundation
@testable import Yaver

/// Servisin `internal/denetim/maddeler.go` ile ürettiği gerçek maddeler. Yerleşim uzun ve gerçek
/// metinlerle denenir, çözme de aynı satırlardan geçer.
enum KurulumOrnegi: String, CaseIterable {
    case tamam, kuruluDegil, kapali, girisYok, etiketli, httpsKapali, ekranKapali, oturumKapali, tmuxYok, istegeBagli

    var maddeler: [KurulumMaddesi] {
        guard case .kurulum(let maddeler) = try! GelenIleti(satir: Data(satir.utf8)) else { return [] }
        return maddeler
    }

    /// Servisin yolladığı satır.
    var satir: String { #"{"tip":"kurulum","maddeler":["# + ogeler.joined(separator: ",") + "]}" }

    private var ogeler: [String] {
        switch self {
        case .tamam: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsAcikMaddesi, Self.ekranAcikMaddesi, Self.oturumAcikMaddesi, Self.tmuxVarMaddesi]
        case .kuruluDegil: [Self.kuruluDegilMaddesi, Self.onceKurMaddesi, Self.httpsOnceKurMaddesi, Self.ekranKapaliMaddesi, Self.oturumKapaliMaddesi, Self.tmuxYokMaddesi]
        case .kapali: [Self.kuruluMaddesi, Self.tailscaleKapaliMaddesi, Self.httpsOnceBaglanMaddesi, Self.ekranAcikMaddesi, Self.oturumAcikMaddesi, Self.tmuxVarMaddesi]
        case .girisYok: [Self.kuruluMaddesi, Self.girisYokMaddesi, Self.httpsOnceBaglanMaddesi, Self.ekranKapaliMaddesi, Self.oturumAcikMaddesi, Self.tmuxVarMaddesi]
        case .etiketli: [Self.kuruluMaddesi, Self.etiketliMaddesi, Self.httpsAcikMaddesi, Self.ekranAcikMaddesi, Self.oturumAcikMaddesi, Self.tmuxVarMaddesi]
        case .httpsKapali: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsKapaliMaddesi, Self.ekranKapaliMaddesi, Self.oturumKapaliMaddesi, Self.tmuxYokMaddesi]
        case .ekranKapali: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsAcikMaddesi, Self.ekranKapaliMaddesi, Self.oturumAcikMaddesi, Self.tmuxVarMaddesi]
        case .oturumKapali: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsAcikMaddesi, Self.ekranAcikMaddesi, Self.oturumKapaliMaddesi, Self.tmuxVarMaddesi]
        case .tmuxYok: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsAcikMaddesi, Self.ekranAcikMaddesi, Self.oturumAcikMaddesi, Self.tmuxYokMaddesi]
        case .istegeBagli: [Self.kuruluMaddesi, Self.bagliMaddesi, Self.httpsAcikMaddesi, Self.ekranKapaliMaddesi, Self.oturumKapaliMaddesi, Self.tmuxYokMaddesi]
        }
    }

    private static let kuruluMaddesi = #"""
        {"id":"tailscale","baslik":"Tailscale kurulu","durum":"tamam","aciklama":"Telefonun bu Mac’e Tailscale ağından ulaşır.","zorunlu":true}
        """#
    private static let bagliMaddesi = #"""
        {"id":"tailscale-giris","baslik":"Tailscale açık","durum":"tamam","aciklama":"Bu Mac, Tailscale ağına senin hesabınla bağlı.","zorunlu":true}
        """#
    private static let httpsAcikMaddesi = #"""
        {"id":"https","baslik":"HTTPS açık","durum":"tamam","aciklama":"Telefonun bu Mac’e yalnızca HTTPS ile bağlanır.","zorunlu":true}
        """#
    private static let ekranAcikMaddesi = #"""
        {"id":"ekran-paylasma","baslik":"Ekran Paylaşma açık","durum":"tamam","aciklama":"Mac’inin ekranını telefonundan görebilirsin.","zorunlu":false}
        """#
    private static let oturumAcikMaddesi = #"""
        {"id":"uzaktan-oturum","baslik":"Uzaktan Oturum Açma açık","durum":"tamam","aciklama":"Bu Mac’in terminalini başka bir Mac’ten açabilirsin.","zorunlu":false}
        """#
    private static let tmuxVarMaddesi = #"""
        {"id":"tmux","baslik":"tmux kurulu","durum":"tamam","aciklama":"Terminalde kaldığın yerden devam edebilirsin.","zorunlu":false}
        """#
    private static let kuruluDegilMaddesi = #"""
        {"id":"tailscale","baslik":"Tailscale kurulu değil","durum":"eksik","aciklama":"Telefonun bu Mac’e Tailscale ağından ulaşır. İndirip kur, sonra oturum aç.","eylem":{"tur":"adres","baslik":"Tailscale’i İndir","adres":"https://tailscale.com/download"},"zorunlu":true}
        """#
    private static let onceKurMaddesi = #"""
        {"id":"tailscale-giris","baslik":"Tailscale oturumu denetlenemedi","durum":"bilinmiyor","aciklama":"Önce Tailscale’i kur.","zorunlu":true}
        """#
    private static let httpsOnceKurMaddesi = #"""
        {"id":"https","baslik":"HTTPS denetlenemedi","durum":"bilinmiyor","aciklama":"Önce Tailscale’i kur.","zorunlu":true}
        """#
    private static let ekranKapaliMaddesi = #"""
        {"id":"ekran-paylasma","baslik":"Ekran Paylaşma kapalı","durum":"istegeBagli","aciklama":"Mac’inin ekranını telefonundan görmek için gerekir. Sistem Ayarları > Genel > Paylaşma’dan aç.","eylem":{"tur":"adres","baslik":"Ayarı Aç","adres":"x-apple.systempreferences:com.apple.Sharing-Settings.extension"},"zorunlu":false}
        """#
    private static let oturumKapaliMaddesi = #"""
        {"id":"uzaktan-oturum","baslik":"Uzaktan Oturum Açma kapalı","durum":"istegeBagli","aciklama":"Yalnızca başka bir Mac’ten bu Mac’in terminalini açmak için gerekir, telefondaki terminal için gerekmez. Sistem Ayarları > Genel > Paylaşma’dan aç.","eylem":{"tur":"adres","baslik":"Ayarı Aç","adres":"x-apple.systempreferences:com.apple.Sharing-Settings.extension"},"zorunlu":false}
        """#
    private static let tmuxYokMaddesi = #"""
        {"id":"tmux","baslik":"tmux yok","durum":"istegeBagli","aciklama":"Terminal yine açılır ama kaldığın yerden devam edemezsin. Kurmak için Terminal’de “brew install tmux” yaz.","zorunlu":false}
        """#
    private static let tailscaleKapaliMaddesi = #"""
        {"id":"tailscale-giris","baslik":"Tailscale kapalı","durum":"eksik","aciklama":"Kapalıyken telefonun bu Mac’e ulaşamaz. Tailscale’i açıp bağlan.","eylem":{"tur":"tailscale-ac","baslik":"Tailscale’i Aç"},"zorunlu":true}
        """#
    private static let httpsOnceBaglanMaddesi = #"""
        {"id":"https","baslik":"HTTPS denetlenemedi","durum":"bilinmiyor","aciklama":"Önce Tailscale’i açıp bağlan.","zorunlu":true}
        """#
    private static let girisYokMaddesi = #"""
        {"id":"tailscale-giris","baslik":"Tailscale’de oturum açık değil","durum":"eksik","aciklama":"Yaver yalnızca senin Tailscale hesabındaki cihazları kabul eder. Telefonundakiyle aynı hesapla oturum aç.","eylem":{"tur":"tailscale-ac","baslik":"Tailscale’i Aç"},"zorunlu":true}
        """#
    private static let etiketliMaddesi = #"""
        {"id":"tailscale-giris","baslik":"Bu Mac Tailscale’de bir etikete bağlı","durum":"eksik","aciklama":"Etiketli Mac’in sahibi belli olmadığı için uzaktan erişim açılamaz. Tailscale’de oturumu kapatıp kendi hesabınla yeniden aç; etiket kalkar.","eylem":{"tur":"tailscale-ac","baslik":"Tailscale’i Aç"},"zorunlu":true}
        """#
    private static let httpsKapaliMaddesi = #"""
        {"id":"https","baslik":"HTTPS kapalı","durum":"eksik","aciklama":"Telefonun bu Mac’e yalnızca HTTPS ile bağlanır. Tailscale’in DNS sayfasında “HTTPS Certificates” altındaki “Enable HTTPS”e tıkla. Sertifika alınınca Mac’inin Tailscale’deki adı herkese açık bir kayda geçer.","eylem":{"tur":"adres","baslik":"DNS Sayfasını Aç","adres":"https://login.tailscale.com/admin/dns"},"zorunlu":true}
        """#
}
