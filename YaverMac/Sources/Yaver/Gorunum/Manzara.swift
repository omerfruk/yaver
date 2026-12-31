import SwiftUI

/// Panelin arkasındaki gök ve tepeler: cam ancak arkasında bir şey varsa cam görünür.
/// Çizim telefondakiyle aynıdır (`web/js/gorunum/manzara.js`).
struct Manzara: View {
    @Environment(\.colorSchemeContrast) private var karsitlik

    var body: some View {
        // Karşıtlık artırılınca zemin tek renge iner; yazının arkasından tepe geçmez.
        if karsitlik == .increased {
            Renk.manzara.renk
        } else {
            GeometryReader { alan in
                ZStack(alignment: .bottom) {
                    gok(alan.size)
                    ZStack {
                        ForEach(Tepe.hepsi.indices, id: \.self) { sira in
                            Tepe.hepsi[sira].fill(Tepe.renkler[sira].renk)
                        }
                    }
                    .frame(height: alan.size.height * 0.66)
                }
            }
            .accessibilityHidden(true)
        }
    }

    private func gok(_ boy: CGSize) -> some View {
        ZStack {
            // Telefondaki en koyu üst kenar burada yoktur: o, iOS'un durum çubuğuyla birleşmek içindir.
            LinearGradient(
                colors: [Renk.gok1.renk, Renk.gok2.renk, Renk.gok3.renk], startPoint: .top, endPoint: .bottom)
            EllipticalGradient(
                colors: [Renk.gokIsik.renk, Renk.gokIsik.renk.opacity(0)], center: .center,
                startRadiusFraction: 0, endRadiusFraction: 0.5)
                .frame(width: boy.width * 1.4, height: boy.height * 0.52)
                .position(x: boy.width * 0.28, y: boy.height * 0.34)
        }
    }
}

/// Bir tepe sırtı. Eğriler 400×600'lük kutuda yazılır ve kutuyla birlikte esner; yalnızca
/// yumuşak dalga oldukları için her en-boy oranında dalga kalırlar.
struct Tepe: Shape {
    /// Sol kenardaki yükseklik.
    let bas: CGFloat
    /// Her satır bir eğri: iki denetim noktası, ardından bitiş.
    let egriler: [[CGFloat]]

    static let renkler: [Renk] = [.tepe1, .tepe2, .tepe3, .tepe4]
    /// Uzaktan yakına.
    static let hepsi = [
        Tepe(bas: 150, egriler: [[46, 112, 96, 128, 150, 146], [214, 168, 262, 74, 322, 84], [356, 90, 382, 112, 400, 124]]),
        Tepe(bas: 262, egriler: [[40, 226, 92, 196, 150, 222], [206, 247, 238, 300, 298, 284], [340, 273, 372, 236, 400, 220]]),
        Tepe(bas: 372, egriler: [[56, 318, 118, 322, 176, 352], [240, 385, 300, 330, 352, 336], [374, 339, 390, 348, 400, 354]]),
        Tepe(bas: 486, egriler: [[70, 440, 150, 470, 226, 462], [296, 455, 346, 416, 400, 430]]),
    ]

    func path(in alan: CGRect) -> Path {
        func nokta(_ x: CGFloat, _ y: CGFloat) -> CGPoint {
            CGPoint(x: alan.minX + x / 400 * alan.width, y: alan.minY + y / 600 * alan.height)
        }
        return Path { yol in
            yol.move(to: nokta(0, bas))
            for e in egriler {
                yol.addCurve(to: nokta(e[4], e[5]), control1: nokta(e[0], e[1]), control2: nokta(e[2], e[3]))
            }
            yol.addLine(to: nokta(400, 600))
            yol.addLine(to: nokta(0, 600))
            yol.closeSubpath()
        }
    }
}
