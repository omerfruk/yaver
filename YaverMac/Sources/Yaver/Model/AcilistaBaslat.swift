import Foundation
import Observation
import ServiceManagement

/// "Açılışta başlat" anahtarı. Konumu hiçbir yerde saklanmaz, hep sistemden okunur: kullanıcı
/// aynı ayarı Sistem Ayarları'ndan da değiştirebilir.
@MainActor
@Observable
final class AcilistaBaslat {
    /// `SMAppServiceErrorDomain` sabiti macOS 15 ister; değeri budur.
    nonisolated static let hataAlani = "SMAppServiceErrorDomain"

    private(set) var durum: GirisOgesiDurumu
    private var hata: HataMetni?
    @ObservationIgnored private let oge: any GirisOgesi

    init(oge: any GirisOgesi = MacGirisOgesi()) {
        self.oge = oge
        durum = oge.durum
    }

    /// Onay beklerken de kapalıdır: uygulama o hâlde açılışta başlamaz.
    var acik: Bool { durum == .acik }

    /// Anahtarın altında gösterilen neden; her şey yolundaysa `nil`.
    var sorun: HataMetni? {
        durum == .onayGerekli
            ? HataMetni("Sistem Ayarları’nda izin gerekiyor. Oturum Açma Öğeleri’nde Yaver’i aç.") : hata
    }

    /// Ayarlar her görünür olduğunda çağrılır; kullanıcı izni o sırada vermiş olabilir.
    func yenile() {
        let yeni = oge.durum
        guard yeni != durum else { return }
        durum = yeni
        hata = nil
    }

    func degistir(_ istenen: Bool) {
        var sonuc: (any Error)?
        do {
            if istenen { try oge.kaydet() } else { try oge.kaldir() }
        } catch {
            Kayit.uygulama.error("Açılışta başlatma değiştirilemedi: \(error)")
            sonuc = error
        }
        durum = oge.durum
        // Hata dönse de istenen olduysa ("zaten kayıtlı") söylenecek bir şey yoktur.
        hata = acik == istenen
            ? nil : Self.hataMetni(sonuc, istenen: istenen, uygulamalarKlasorunde: oge.uygulamalarKlasorunde)
    }

    func sistemAyariniAc() { oge.sistemAyariniAc() }

    nonisolated static func hataMetni(_ hata: (any Error)?, istenen: Bool, uygulamalarKlasorunde: Bool) -> HataMetni {
        guard istenen else {
            return HataMetni("Açılışta başlatma kapatılamadı. Oturum Açma Öğeleri’nden Yaver’i kaldır.")
        }
        let kod = (hata as NSError?).flatMap { $0.domain == Self.hataAlani ? $0.code : nil }
        if kod == kSMErrorLaunchDeniedByUser {
            return HataMetni("Sistem Ayarları’nda izin gerekiyor. Oturum Açma Öğeleri’nde Yaver’i aç.")
        }
        // İndirilenler'den ya da derleme klasöründen açılan uygulama kaydedilemeyebilir.
        if !uygulamalarKlasorunde {
            return HataMetni("Açılışta başlatma ayarlanamadı. Yaver’i Uygulamalar klasörüne taşıyıp yeniden dene.")
        }
        if kod == kSMErrorInvalidSignature {
            return HataMetni("Açılışta başlatma ayarlanamadı. Uygulamanın imzası geçersiz; Yaver’i yeniden kur.")
        }
        return HataMetni("Açılışta başlatma ayarlanamadı. Yeniden dene; olmazsa Yaver’i Oturum Açma Öğeleri’ne ekle.")
    }
}
