import AppKit
import SwiftUI

enum Olcu {
    static let panelGenisligi: CGFloat = 360
    /// Panelin kenarından cam yüzeylere.
    static let panelKenari: CGFloat = 10
    /// Cam yüzeylerin arası.
    static let yuzeyArasi: CGFloat = 8
    static let koseYuzey: CGFloat = 20
    /// Yüzeyin kenarından satır zeminine ve kutuya. Köşeler eşmerkezlidir: 20 − 6.
    static let yuzeyPayi: CGFloat = 6
    static let koseSatir: CGFloat = 14
    static let koseKutu: CGFloat = 14
    /// Satır zemininin kenarından yazıya; başlık ve kutular da aynı hizada başlar.
    static let satirKenari: CGFloat = 8
    /// Satır simgeleri farklı genişlikte; yazılar alt alta aynı hizada başlasın diye sabit.
    static let simgeGenisligi: CGFloat = 20
    /// Satırın başındaki cihaz çizimi ya da simge kutusu.
    static let satirCizimi: CGFloat = 36
    /// İki satır yazılı cihaz satırı.
    static let cihazSatiri: CGFloat = 44

    // Ana pencere
    static let pencereBoyu = CGSize(width: 1020, height: 680)
    static let enKucukPencere = CGSize(width: 880, height: 560)
    static let pencereKenari: CGFloat = 16
    static let sayfaBasligi: CGFloat = 32
    /// Yan çubuk ve sayfanın ilk yüzeyi aynı çizgide başlar; başlık üstlerinde, pencere
    /// düğmelerinin hizasındadır.
    static let pencereUstu = pencereKenari * 2 + sayfaBasligi
    static let yanCubuk: CGFloat = 88
    /// Ana penceredeki kartın en küçük eni; bir sıraya kaç kart sığdığı buna göre bulunur. "Ekran" ve
    /// "Terminal" düğmeleri yan yana kesilmeden sığar.
    static let pencereKarti: CGFloat = 256
}

extension KeyboardShortcut {
    /// Her uygulamada ⌘, olan kısayol. Yerelleştirme kapatılmazsa Türkçe klavyede ⌘Ö'ye kayar.
    static let ayarlar = KeyboardShortcut(",", modifiers: .command, localization: .custom)
}

extension EnvironmentValues {
    /// macOS 26+ görünümü yerine 14–15 görünümünü çizer. Yeni sistemde geliştirirken
    /// eski yolun da görülebilmesi ve denetlenebilmesi içindir; uygulama açmaz.
    @Entry var eskiGorunum = false
    /// Tek başına bir cam yüzeyi dolduran kutu, çerçeve içinde çerçeve olmasın diye zeminsizdir.
    @Entry var kutuZemini = true
}

extension Color {
    /// Sistem turuncusu dolgu için yapılmıştır; açık zeminde yazı olarak okunmaz.
    static let dikkatYazisi = Color(nsColor: NSColor(name: nil) { gorunum in
        gorunum.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
            ? NSColor(srgbRed: 1, green: 0x92 / 255, blue: 0x30 / 255, alpha: 1)
            : NSColor(srgbRed: 0xB3 / 255, green: 0x4A / 255, blue: 0, alpha: 1)
    })

    /// Koyu camda sistem kırmızısı pembeye açılır ve üstündeki beyaz yazı kaybolur.
    static let yikiciDolgu = Color(.sRGB, red: 0xD7 / 255, green: 0, blue: 0x15 / 255)
}

struct BolumBasligi: View {
    let metin: String

    var body: some View {
        Text(metin)
            .font(.subheadline.weight(.semibold))
            .foregroundStyle(Renk.etiket2.renk)
            .padding(.horizontal, Olcu.satirKenari)
            .padding(.vertical, 4)
            .accessibilityAddTraits(.isHeader)
    }
}

/// Satırın başındaki simge; cihaz çizimiyle aynı yeri kaplar.
struct SimgeKutusu: View {
    let simge: Simge
    @Environment(\.isEnabled) private var etkin

    var body: some View {
        Image(systemName: simge.rawValue)
            .font(.system(size: 12, weight: .medium))
            .foregroundStyle((etkin ? Renk.etiket : .etiket3).renk)
            .frame(width: 28, height: 28)
            .background(Renk.dolgu3.renk, in: .rect(cornerRadius: 9, style: .continuous))
            .frame(width: Olcu.satirCizimi)
            .accessibilityHidden(true)
    }
}

/// Panelin içinde sağdan kayan alt ekranın başlığı. Doğrudan göğün üstünde durur.
struct AltEkranBasligi: View {
    let metin: String
    let ipucu: String
    let geri: () -> Void

    var body: some View {
        HStack(spacing: 10) {
            Button("Geri", systemImage: Simge.geri.rawValue, action: geri)
                .buttonStyle(SatirDugmesiBicimi())
                .help(ipucu)
            Text(metin)
                .font(.title3.weight(.semibold))
                .accessibilityAddTraits(.isHeader)
        }
        .padding(.horizontal, 4)
        .frame(minHeight: 32)
    }
}

/// Sistem panellerindeki gibi, üzerine gelince yalnızca zemini değişen satır.
struct SatirBicimi: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        Satir(configuration: configuration)
    }

    private struct Satir: View {
        let configuration: Configuration
        @State private var uzerinde = false
        @Environment(\.isEnabled) private var etkin

        var body: some View {
            configuration.label
                .padding(.horizontal, Olcu.satirKenari)
                .padding(.vertical, 4)
                .frame(maxWidth: .infinity, minHeight: 32, alignment: .leading)
                .background(.primary.opacity(zemin), in: .rect(cornerRadius: Olcu.koseSatir))
                .contentShape(.rect)
                .onHover { uzerinde = $0 }
                .animation(.smooth(duration: 0.15), value: uzerinde)
        }

        private var zemin: Double {
            guard etkin else { return 0 }
            return configuration.isPressed ? 0.12 : uzerinde ? 0.07 : 0
        }
    }
}

/// Yuvarlak simge düğmesi. Yeri belli olsun diye zemini hep görünür; cihaz kapalıyken
/// yalnızca soluk simge kalır.
struct SatirDugmesiBicimi: ButtonStyle {
    var genislik: CGFloat = 28

    func makeBody(configuration: Configuration) -> some View {
        Dugme(configuration: configuration, genislik: genislik)
    }

    private struct Dugme: View {
        let configuration: Configuration
        let genislik: CGFloat
        @State private var uzerinde = false
        @Environment(\.isEnabled) private var etkin

        var body: some View {
            configuration.label
                .labelStyle(.iconOnly)
                .fontWeight(.medium)
                .foregroundStyle((etkin ? Renk.etiket : .etiket3).renk)
                .frame(width: genislik, height: 28)
                .background { if etkin { AcikDolgu(sekil: Capsule()) } }
                .overlay { Capsule().fill(Renk.etiket.renk.opacity(etkin && uzerinde ? 0.1 : 0)).allowsHitTesting(false) }
                .opacity(configuration.isPressed ? 0.75 : 1)
                .contentShape(.capsule)
                .onHover { uzerinde = $0 }
                .animation(.smooth(duration: 0.15), value: uzerinde)
        }
    }
}

/// Zeminsiz simge düğmesi (seçenekler).
struct SimgeDugmesiBicimi: ButtonStyle {
    var genislik: CGFloat = 28

    func makeBody(configuration: Configuration) -> some View {
        Dugme(configuration: configuration, genislik: genislik)
    }

    private struct Dugme: View {
        let configuration: Configuration
        let genislik: CGFloat
        @State private var uzerinde = false

        var body: some View {
            configuration.label
                .labelStyle(.iconOnly)
                .foregroundStyle(Renk.etiket2.renk)
                .frame(width: genislik, height: 28)
                .background(.primary.opacity(configuration.isPressed ? 0.12 : uzerinde ? 0.07 : 0), in: .capsule)
                .contentShape(.capsule)
                .onHover { uzerinde = $0 }
                .animation(.smooth(duration: 0.15), value: uzerinde)
        }
    }
}

/// Yapılacak bir iş ya da hata: simge, ne olduğu, ne yapılacağı ve düğmesi.
struct UyariKutusu<Dugmeler: View>: View {
    let simge: Simge
    let renk: Color
    let baslik: String
    var aciklama: String?
    /// Simgenin yerinde dönen gösterge: kullanıcının değil, Yaver'in beklediği iş.
    var suruyor = false
    var kapat: (() -> Void)?
    @ViewBuilder var dugmeler: Dugmeler

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: simge.rawValue)
                .foregroundStyle(renk)
                .opacity(suruyor ? 0 : 1)
                .overlay { if suruyor { ProgressView().controlSize(.small) } }
                .frame(width: Olcu.simgeGenisligi)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(baslik)
                    if let aciklama {
                        Text(aciklama)
                            .font(.subheadline)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                }
                .lineLimit(8)
                .fixedSize(horizontal: false, vertical: true)
                dugmeler
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let kapat {
                Button("Kapat", systemImage: Simge.kapat.rawValue, action: kapat)
                    .labelStyle(.iconOnly)
                    .imageScale(.small)
                    .buttonStyle(.borderless)
            }
        }
        .kutu()
    }
}

extension View {
    /// Cam yüzeyin içindeki kutu: ikinci bir cam katmanı değil, düz ve soluk bir dolgudur.
    func kutu() -> some View {
        padding(.horizontal, Olcu.satirKenari)
            .padding(.vertical, 10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .modifier(KutuZemini())
    }
}

private struct KutuZemini: ViewModifier {
    @Environment(\.eskiGorunum) private var eskiGorunum
    @Environment(\.kutuZemini) private var zeminli

    @ViewBuilder func body(content: Content) -> some View {
        if zeminli { zemin(content) } else { content }
    }

    @ViewBuilder private func zemin(_ content: Content) -> some View {
        // `compiler` denetimi, macOS 26 SDK'sı olmayan Xcode'da da derlensin diye.
        #if compiler(>=6.2)
        if #available(macOS 26, *), !eskiGorunum {
            content.background(
                .primary.opacity(0.06),
                in: ConcentricRectangle(corners: .concentric(minimum: .fixed(Olcu.koseKutu)), isUniform: true))
        } else {
            eskiZemin(content)
        }
        #else
        eskiZemin(content)
        #endif
    }

    private func eskiZemin(_ content: Content) -> some View {
        content.background(.primary.opacity(0.06), in: .rect(cornerRadius: Olcu.koseKutu))
    }
}
