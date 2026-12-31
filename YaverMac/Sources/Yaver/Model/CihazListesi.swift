import Foundation

/// Tailnet listesinin durumu. Son liste, yenisi gelene dek saklanır ki panel boş açılmasın.
struct CihazListesi: Equatable, Sendable {
    /// Bu süre içinde yanıtlanmayan istek kaybolmuş sayılır ve yinelenir.
    static let istekOmru: TimeInterval = 30

    /// Sıralı, bu Mac hariç. Liste hiç gelmediyse `nil`.
    private(set) var cihazlar: [TailnetCihazi]?
    /// Son istek neden yanıtlanamadı. Cihazların durumu bilinmediği için o sürede eski
    /// liste gösterilmez, ama silinmez.
    private(set) var hata: String?
    private var istekAni: Date?

    var istekBekliyor: Bool { istekAni != nil }

    /// - Returns: Yeni istek yollanmalı mı. Yavaş yanıt veren Tailscale'e üst üste sorulmaz.
    mutating func iste(simdi: Date) -> Bool {
        if let istekAni, abs(simdi.timeIntervalSince(istekAni)) < Self.istekOmru { return false }
        istekAni = simdi
        return true
    }

    mutating func geldi(_ yeni: [TailnetCihazi]) {
        cihazlar = TailnetCihazi.sirala(yeni)
        hata = nil
        istekAni = nil
    }

    mutating func hataGeldi(_ mesaj: String) {
        hata = mesaj
        istekAni = nil
    }

    /// Cihazlar servise değil ağa aittir; servis yeniden başlarken liste yerinde kalır.
    mutating func servisKapandi() {
        istekAni = nil
    }
}

/// Panelde cihazların yerinde ne durduğu.
enum CihazBolumu: Equatable {
    case gizli
    case yukleniyor
    case liste([TailnetCihazi])
    case bos
    case hata(HataMetni)
}

/// Servisin hataları "ne oldu. ne yapmalı." kalıbındadır; ilk cümle başlık olur.
struct HataMetni: Equatable {
    let baslik: String
    let aciklama: String?

    init(_ metin: String) {
        guard let ayirici = metin.range(of: ". ") else {
            baslik = metin.hasSuffix(".") ? String(metin.dropLast()) : metin
            aciklama = nil
            return
        }
        baslik = String(metin[..<ayirici.lowerBound])
        aciklama = String(metin[ayirici.upperBound...])
    }
}

/// Bir cihaz satırının altında açılan ek; aynı anda yalnızca biri açıktır.
enum CihazEki: Equatable {
    case kullaniciAdi(cihazID: String, hata: String?)
    case uyari(cihazID: String, CihazUyarisi)
    /// O Mac'te açık olan ajanlar.
    case ajanlar(cihazID: String)

    var cihazID: String {
        switch self {
        case .kullaniciAdi(let id, _), .uyari(let id, _), .ajanlar(let id): id
        }
    }
}

struct CihazUyarisi: Equatable {
    struct Dugme: Equatable {
        let metin: String
        let adres: URL
    }

    let baslik: String
    var aciklama: String?
    var dugme: Dugme?
}
