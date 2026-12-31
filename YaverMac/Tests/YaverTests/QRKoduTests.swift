import CoreImage
import Testing
@testable import Yaver

struct QRKoduTests {
    static func oku(_ resim: CGImage) -> String? {
        let okuyucu = CIDetector(
            ofType: CIDetectorTypeQRCode, context: nil, options: [CIDetectorAccuracy: CIDetectorAccuracyHigh])
        return (okuyucu?.features(in: CIImage(cgImage: resim)).first as? CIQRCodeFeature)?.messageString
    }

    @Test(arguments: [
        "https://ornek-mac.tail1234.ts.net:7443/",
        "https://ornek-cok-uzun-adli-bir-masaustu-bilgisayari-mac-studio.tail1234.ts.net:7443/",
    ], [226, 452])
    func geriOkunur(adres: String, kenar: Int) throws {
        let resim = try #require(QRKodu.olustur(adres, kenar: kenar))
        #expect(resim.width == kenar && resim.height == kenar)
        #expect(Self.oku(resim) == adres)
    }

    /// Sessiz bölge ve tam piksele oturan kareler: ara ton yok, çevrede en az dört karelik beyaz var.
    @Test func keskinVeSessizBolgeli() throws {
        let kenar = 452
        let resim = try #require(QRKodu.olustur("https://ornek-mac.tail1234.ts.net:7443/", kenar: kenar))
        let veri = try #require(resim.dataProvider?.data as Data?)
        let satirlar = (0..<kenar).map { y in (0..<kenar).map { veri[y * resim.bytesPerRow + $0] } }
        #expect(Set(satirlar.joined()) == [0, 255])

        let ilk = try #require(satirlar.firstIndex { $0.contains(0) })
        let son = try #require(satirlar.lastIndex { $0.contains(0) })
        // Sol üst köşedeki hedef işareti yedi karedir.
        let isaret = satirlar[ilk].drop { $0 != 0 }.prefix { $0 == 0 }.count
        #expect(isaret % 7 == 0)
        let kareBoyu = isaret / 7
        #expect((son - ilk + 1) % kareBoyu == 0)
        #expect(min(ilk, kenar - 1 - son) >= 4 * kareBoyu)

        // Hedef işareti sağ altta olmaz. CIDetector ayna görüntüsünü de okur, her kamera okumaz.
        #expect(satirlar[ilk].reversed().drop { $0 != 0 }.prefix { $0 == 0 }.count == isaret)
        #expect(satirlar[son].drop { $0 != 0 }.prefix { $0 == 0 }.count == isaret)
        #expect(satirlar[son].reversed().drop { $0 != 0 }.prefix { $0 == 0 }.count != isaret)
    }

    @Test func sigmayanBoydaGoruntuYok() {
        #expect(QRKodu.olustur("https://ornek-mac.tail1234.ts.net:7443/", kenar: 20) == nil)
    }
}
