import CoreGraphics
import CoreImage
import CoreImage.CIFilterBuiltins

/// Tam piksele oturan QR görüntüsü üretir.
enum QRKodu {
    /// Standardın istediği boş kenar, kare (modül) sayısı olarak.
    static let sessizBolge = 4

    /// Kenarı `kenar` piksel olan, sessiz bölgesi içinde beyaz zeminli görüntü.
    ///
    /// Her kare tam sayıda piksel kaplar. Hazır görüntüyü istenen boya germek kareleri
    /// ya bulanıklaştırır ya da kimini bir piksel kalın yapar.
    static func olustur(_ icerik: String, kenar: Int) -> CGImage? {
        guard let kareler = kareler(icerik) else { return nil }
        let adet = kareler.count
        let kareBoyu = kenar / (adet + 2 * sessizBolge)
        guard kareBoyu > 0,
              let tuval = CGContext(
                data: nil, width: kenar, height: kenar, bitsPerComponent: 8, bytesPerRow: 0,
                space: CGColorSpaceCreateDeviceGray(), bitmapInfo: CGImageAlphaInfo.none.rawValue)
        else { return nil }

        tuval.setFillColor(gray: 1, alpha: 1)
        tuval.fill(CGRect(x: 0, y: 0, width: kenar, height: kenar))
        tuval.setFillColor(gray: 0, alpha: 1)
        let bosluk = (kenar - adet * kareBoyu) / 2
        for (satir, kareSatiri) in kareler.enumerated() {
            for (sutun, dolu) in kareSatiri.enumerated() where dolu {
                // Tuvalin başlangıcı sol altta, karelerinki sol üstte.
                tuval.fill(CGRect(
                    x: bosluk + sutun * kareBoyu, y: kenar - bosluk - (satir + 1) * kareBoyu,
                    width: kareBoyu, height: kareBoyu))
            }
        }
        return tuval.makeImage()
    }

    /// Kodun kareleri, kenar boşluğu olmadan; `true` siyah.
    private static func kareler(_ icerik: String) -> [[Bool]]? {
        let suzgec = CIFilter.qrCodeGenerator()
        suzgec.message = Data(icerik.utf8)
        suzgec.correctionLevel = "M"
        guard let cikti = suzgec.outputImage else { return nil }

        let en = Int(cikti.extent.width), boy = Int(cikti.extent.height)
        var pikseller = [UInt8](repeating: 255, count: en * boy)
        CIContext(options: [.useSoftwareRenderer: true]).render(
            cikti, toBitmap: &pikseller, rowBytes: en, bounds: cikti.extent, format: .L8,
            colorSpace: CGColorSpaceCreateDeviceGray())
        let koyu = (0..<boy).map { satir in (0..<en).map { pikseller[satir * en + $0] < 128 } }

        // Üretilen görüntünün çevresindeki boşluk belgelenmemiş. Kodun üç köşesi her
        // zaman dolu olduğundan ilk ve son dolu satır gerçek sınırı verir.
        guard let ilk = koyu.firstIndex(where: { $0.contains(true) }),
              let son = koyu.lastIndex(where: { $0.contains(true) }), son < en
        else { return nil }
        return koyu[ilk...son].map { Array($0[ilk...son]) }
    }
}
