import SwiftUI

extension EnvironmentValues {
    /// Kullanıcı saydamlığı azalttı ya da karşıtlığı artırdı: yüzeyler opaktır.
    var opakYuzey: Bool { accessibilityReduceTransparency || colorSchemeContrast == .increased }
}

/// Yüzeyin içindeki açık dolgu: hap, yuvarlak düğme, kod hanesi. Opak yüzey açık görünümde
/// beyazdır; beyaz hap onun üstünde kaybolurdu.
struct AcikDolgu<Sekil: Shape>: View {
    let sekil: Sekil
    @Environment(\.opakYuzey) private var opak

    var body: some View { sekil.fill((opak ? Renk.dolgu3 : .hap).renk) }
}

extension View {
    /// Panelin zemini üstünde duran cam yüzey. İçine ikinci bir cam konmaz; içteki kutu ve
    /// düğmeler düz dolgudur.
    func cam(_ kademe: CamYuzeyi.Kademe = .bolum) -> some View { modifier(CamYuzeyi(kademe: kademe)) }

    /// Panelin ve ana pencerenin kökü: manzara zemini, onun üstündeki yazı, vurgu ve düğme biçimi.
    func manzaraZemini() -> some View {
        foregroundStyle(Renk.etiket.renk)
            .tint(Renk.vurgu.renk)
            .buttonStyle(HapBicimi())
            // Menü penceresi, yazıları kendi malzemesine göre soldurur; burada zemin o malzeme değildir.
            .environment(\.backgroundMaterial, nil)
            .background { Manzara().ignoresSafeArea() }
    }
}

/// macOS 26 ve sonrasında sistemin camıdır; eskisinde telefondaki kart camının dolgusu ve ışığı
/// çizilir. İkisinin de kenarı, ışığı ve gölgesi aynıdır.
struct CamYuzeyi: ViewModifier {
    enum Kademe {
        /// Üst yarısı daha saydam: cihaz çiziminin arkasından manzara geçer.
        case kart
        /// Yazının yoğun olduğu grup.
        case bolum
    }

    let kademe: Kademe
    @Environment(\.eskiGorunum) private var eskiGorunum
    @Environment(\.opakYuzey) private var opak
    @Environment(\.colorSchemeContrast) private var karsitlik

    private static let sekil = RoundedRectangle(cornerRadius: Olcu.koseYuzey, style: .continuous)

    func body(content: Content) -> some View {
        zemin(content)
            .containerShape(Self.sekil)
            .overlay { kenar.allowsHitTesting(false) }
    }

    @ViewBuilder private func zemin(_ content: Content) -> some View {
        if opak {
            content.background(Renk.yuzey.renk, in: Self.sekil)
        } else {
            #if compiler(>=6.2)
            if #available(macOS 26, *), !eskiGorunum {
                // Cam içeriğe değil arkasına verilir: içeriğe verilince sistem yazıyı soldurur.
                content.background {
                    dolgu.background { Color.clear.glassEffect(.clear.tint(Renk.camTonu.renk), in: Self.sekil) }
                }
            } else {
                content.background { dolgu }
            }
            #else
            content.background { dolgu }
            #endif
        }
    }

    private var dolgu: some View {
        Self.sekil
            .fill(LinearGradient(
                stops: [
                    .init(color: (kademe == .kart ? Renk.kartUst : .kartDolgu).renk, location: 0),
                    .init(color: Renk.kartDolgu.renk, location: 0.5),
                ],
                startPoint: .top, endPoint: .bottom))
            .overlay {
                Self.sekil.fill(LinearGradient(
                    colors: [Renk.kartIsik.renk, Renk.kartIsik.renk.opacity(0)], startPoint: .top,
                    endPoint: UnitPoint(x: 0.5, y: 0.56)))
            }
            // Gölge yalnızca yüzeyin dışına düşer: yarı saydam dolgunun altından geçseydi camı kirletirdi.
            .background {
                Self.sekil
                    .fill(.black)
                    .shadow(color: Renk.kartGolge.renk, radius: 9, y: 6)
                    .mask {
                        Rectangle().padding(-40).overlay { Self.sekil.blendMode(.destinationOut) }.compositingGroup()
                    }
            }
    }

    /// Işık üstten gelir: kenar üstte daha parlaktır.
    @ViewBuilder private var kenar: some View {
        if opak {
            Self.sekil.strokeBorder(.primary.opacity(karsitlik == .increased ? 0.5 : 0.14), lineWidth: 1)
        } else {
            Self.sekil.strokeBorder(
                LinearGradient(
                    colors: [Renk.kartParlak.renk, Renk.kartParlakAlt.renk], startPoint: .top, endPoint: .bottom),
                lineWidth: 1)
        }
    }
}

/// Panelin düğmesi: tam kapsül. Yüzeyin içinde durduğu için cam değil, düz dolgudur.
struct HapBicimi: ButtonStyle {
    enum Tur {
        /// Karttaki asıl iş. Yüzey başına en çok bir tane durur.
        case dolu
        case acik
        case yikici
    }

    var tur = Tur.acik
    /// Bulunduğu yerin enini doldurur.
    var genis = false

    func makeBody(configuration: Configuration) -> some View {
        Hap(configuration: configuration, tur: tur, genis: genis)
    }

    private struct Hap: View {
        let configuration: Configuration
        let tur: Tur
        let genis: Bool
        @State private var uzerinde = false
        @Environment(\.isEnabled) private var etkin
        @Environment(\.controlSize) private var boy
        @Environment(\.colorSchemeContrast) private var karsitlik

        var body: some View {
            configuration.label
                .font(boy == .small ? .subheadline.weight(.medium) : .body.weight(.medium))
                .lineLimit(1)
                .foregroundStyle(yazi)
                .padding(.horizontal, boy == .small ? 10 : 12)
                .frame(maxWidth: genis ? .infinity : nil, minHeight: boy == .small ? 24 : 28)
                .background { zemin }
                .overlay {
                    // Açık hap açık görünümde zaten beyazdır; üstüne gelince koyulaşır.
                    Capsule()
                        .fill(tur == .acik ? Renk.etiket.renk : .white)
                        .opacity(etkin && uzerinde ? 0.1 : 0)
                        .allowsHitTesting(false)
                }
                .opacity(configuration.isPressed ? 0.75 : 1)
                .contentShape(.capsule)
                .onHover { uzerinde = $0 }
                .animation(.smooth(duration: 0.15), value: uzerinde)
        }

        private var yazi: AnyShapeStyle {
            guard etkin else { return AnyShapeStyle(Renk.etiket3.renk) }
            return tur == .acik ? AnyShapeStyle(.primary) : AnyShapeStyle(.white)
        }

        @ViewBuilder private var zemin: some View {
            if !etkin {
                Capsule().fill(Renk.dolgu3.renk)
            } else if tur == .acik {
                AcikDolgu(sekil: Capsule())
                    .overlay {
                        Capsule().strokeBorder(
                            .primary.opacity(karsitlik == .increased ? 0.5 : 0.08), lineWidth: karsitlik == .increased ? 1 : 0.5)
                    }
            } else {
                Capsule()
                    .fill(tur == .dolu ? Renk.vurgu.renk : .yikiciDolgu)
                    .overlay {
                        Capsule().strokeBorder(
                            LinearGradient(colors: [.white.opacity(0.35), .white.opacity(0)], startPoint: .top, endPoint: .center),
                            lineWidth: 1)
                    }
                    .shadow(color: tur == .dolu ? Renk.vurguGolge.renk : .clear, radius: 5, y: 3)
            }
        }
    }
}

/// Durumun işareti. Renk körü de ayırsın diye biçimleri farklıdır: dolu nokta, halka, üçgen.
struct DurumIsareti: View {
    enum Tur { case acik, kapali, dikkat, hata }

    let tur: Tur

    var body: some View {
        Group {
            switch tur {
            case .acik:
                Circle().fill(Renk.yesil.renk).frame(width: 7, height: 7)
            case .kapali:
                Circle().strokeBorder(Renk.etiket2.renk, lineWidth: 1.5).frame(width: 7, height: 7)
            case .dikkat, .hata:
                Image(systemName: Simge.uyari.rawValue)
                    .font(.system(size: 9))
                    .foregroundStyle((tur == .hata ? Renk.kirmiziYazi : .turuncuYazi).renk)
            }
        }
        .accessibilityHidden(true)
    }
}
