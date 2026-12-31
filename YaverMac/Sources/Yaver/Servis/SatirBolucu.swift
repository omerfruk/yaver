import Foundation

/// Borudan gelen parçaları tam satırlara böler.
///
/// Bir okuma yarım satır ya da birden çok satır getirebilir. Birleştirme bayt
/// düzeyinde yapılır; metne çevrilseydi iki okumaya bölünen `ş` gibi harfler bozulurdu.
struct SatirBolucu {
    private var kalan = Data()

    /// Tamamlanan satırları döndürür; sondaki yarım satırı sonraki parçaya saklar.
    mutating func ekle(_ parca: Data) -> [Data] {
        kalan.append(parca)
        var satirlar = kalan.split(separator: 0x0A, omittingEmptySubsequences: false)
        // Dilim, bütün tamponu bellekte tutar; kopyası alınır.
        kalan = Data(satirlar.removeLast())
        return satirlar.filter { !$0.isEmpty }
    }
}
