import Foundation

/// Kurulum penceresinin ölçüleri. Zemin resmi de Finder'a verilen konumlar da buradan okunur;
/// ayrı yazılsalardı simge kartın ortasından kayardı.
enum Duzen {
    static let uygulama = "Yaver.app"
    /// Kısayolun adını Finder çevirmez; Türkçe Mac'te de "Applications" yazardı.
    static let kisayol = "Uygulamalar"
    static let zeminKlasoru = ".zemin"
    static let zeminDosyasi = "zemin.tiff"

    static let icerik = CGSize(width: 640, height: 360)
    /// macOS 26 ve sonrasında 32, öncesinde 28'dir. Resim aradaki 4 noktayı da örtecek kadar uzundur.
    static let baslikCubugu: CGFloat = 32
    static let resim = CGSize(width: icerik.width, height: icerik.height + 8)

    static let kenar: CGFloat = 16
    static let kart: CGFloat = 268
    static let baslikOrtasi = CGPoint(x: icerik.width / 2, y: (icerik.height - kenar - kart) / 2)
    static let kartlar = [kenar, icerik.width - kenar - kart].map {
        CGRect(x: $0, y: icerik.height - kenar - kart, width: kart, height: kart)
    }
    static let okOrtasi = CGPoint(x: icerik.width / 2, y: simgeOrtasi(kartlar[0]).y)

    static let simge: CGFloat = 128
    static let yazi: CGFloat = 13
    /// Finder adı simgenin 18 nokta altına ortalar.
    private static let adUzakligi: CGFloat = 18

    /// Simge ve altındaki ad birlikte ortalanır; konum yalnızca simgenindir.
    static func simgeOrtasi(_ kart: CGRect) -> CGPoint {
        CGPoint(x: kart.midX, y: (kart.midY - (adUzakligi + yazi / 2) / 2).rounded())
    }

    /// Adın yazıldığı yer; en geniş ad ("Uygulamalar") buraya sığar.
    static func adAlani(_ kart: CGRect) -> CGRect {
        CGRect(x: kart.midX - 50, y: simgeOrtasi(kart).y + simge / 2 + adUzakligi - 9, width: 100, height: 18)
    }
}
