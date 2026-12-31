import AppKit
import SwiftUI

/// Kurulum penceresinin zemini. Manzara, renk ve cam uygulamanın kendi kodudur
/// (`YaverMac/Sources/Yaver/Gorunum`); burada yalnızca dizilirler.
///
/// Hep açık görünümdedir: Finder zemin resminin üstünde dosya adını sistem koyuyken de siyah
/// yazar, koyu manzarada adlar okunmazdı.
struct Zemin: View {
    var body: some View {
        ZStack(alignment: .topLeading) {
            manzara
            ForEach(Duzen.kartlar.indices, id: \.self) { sira in
                let kart = Duzen.kartlar[sira]
                Color.clear
                    .frame(width: kart.width, height: kart.height)
                    .cam(.kart)
                    .background { buzluManzara(kart) }
                    .offset(x: kart.minX, y: kart.minY)
            }
            Text("Yaver’i Uygulamalar’a Sürükle")
                .font(.system(size: 26, weight: .bold))
                .foregroundStyle(Renk.etiket.renk)
                .fixedSize()
                .position(Duzen.baslikOrtasi)
            Ok()
                .stroke(Renk.etiket.renk, style: StrokeStyle(lineWidth: 3.5, lineCap: .round, lineJoin: .round))
                .frame(width: 30, height: 22)
                .position(Duzen.okOrtasi)
        }
        .frame(width: Duzen.resim.width, height: Duzen.resim.height)
        .environment(\.eskiGorunum, true)  // sistemin camı ekran dışında çizilemez
        .environment(\.colorScheme, .light)
    }

    private var manzara: some View { Manzara().frame(width: Duzen.resim.width, height: Duzen.resim.height) }

    /// Telefondaki kart camının süzgeci. Resim durağan olduğu için bulanıklık bir kez, gerçekten çizilir.
    private func buzluManzara(_ kart: CGRect) -> some View {
        manzara
            .compositingGroup()  // yoksa her tepe ayrı ayrı bulanıklaşır, aralarına gri sızar
            .blur(radius: 22, opaque: true)
            .saturation(1.6)
            .offset(x: -kart.minX, y: -kart.minY)
            .frame(width: kart.width, height: kart.height, alignment: .topLeading)
            .clipShape(RoundedRectangle(cornerRadius: Olcu.koseYuzey, style: .continuous))
    }

    private struct Ok: Shape {
        func path(in alan: CGRect) -> Path {
            Path { yol in
                yol.move(to: CGPoint(x: alan.minX, y: alan.midY))
                yol.addLine(to: CGPoint(x: alan.maxX, y: alan.midY))
                yol.move(to: CGPoint(x: alan.maxX - alan.height / 2, y: alan.minY))
                yol.addLine(to: CGPoint(x: alan.maxX, y: alan.midY))
                yol.addLine(to: CGPoint(x: alan.maxX - alan.height / 2, y: alan.maxY))
            }
        }
    }

    /// 1x ve 2x aynı dosyada: Finder ekrana uyanı seçer. Tek boy olsaydı Retina'da bulanık çıkardı.
    @MainActor static func tiff() throws -> Data {
        // Renkler görünüme göre çözülür; derleyen Mac'in koyu olması resmi değiştirmesin.
        NSApplication.shared.appearance = NSAppearance(named: .aqua)
        let katlar = try [1.0, 2.0].map { olcek in
            let cizer = ImageRenderer(content: Zemin())
            cizer.scale = olcek
            cizer.isOpaque = true
            guard let goruntu = cizer.cgImage else { throw Hata("zemin çizilemedi (\(olcek)x)") }
            let kat = NSBitmapImageRep(cgImage: goruntu)
            kat.size = Duzen.resim
            return kat
        }
        guard let veri = NSBitmapImageRep.representationOfImageReps(
            in: katlar, using: .tiff, properties: [.compressionMethod: NSBitmapImageRep.TIFFCompression.lzw.rawValue])
        else { throw Hata("zemin TIFF'e çevrilemedi") }
        return veri
    }
}
