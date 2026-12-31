import AppKit
import SwiftUI

/// Programların kendi logoları. Şirketlerin markası oldukları için uygulamayla gelmez; isteyen kendi
/// klasörüne koyar (belgeler/logolar.md). Telefona aynı klasörü servis sunar.
@MainActor
enum ProgramLogolari {
    /// Bir kez, açılışta okunur. Testler kullanıcının klasörüne bakmasın diye yalnızca pakette.
    static let kullanicinin = oku(
        Bundle.main.bundleURL.pathExtension == "app"
            ? URL.applicationSupportDirectory.appending(path: "Yaver/logolar") : nil)

    /// `claude.svg` renklidir; `codex.tek.svg` tek renklidir, yazının rengini alır (`isTemplate`).
    static func oku(_ klasor: URL?) -> [String: NSImage] {
        guard let klasor, let dosyalar = try? FileManager.default.contentsOfDirectory(at: klasor, includingPropertiesForKeys: nil) else { return [:] }
        var logolar: [String: NSImage] = [:]
        for dosya in dosyalar {
            guard let es = dosya.lastPathComponent.wholeMatch(of: /([a-z0-9-]+)(\.tek)?\.(?:svg|png)/),
                  let resim = NSImage(contentsOf: dosya) else { continue }
            resim.isTemplate = es.2 != nil
            logolar[String(es.1)] = resim
        }
        return logolar
    }
}

extension EnvironmentValues {
    /// Verilmezse kullanıcının klasöründekiler kullanılır.
    @Entry var programLogolari: [String: NSImage]?
}

/// Ajanın karosu: programın logosu, yoksa adının iki harfi; sağ alt köşesinde durumun işareti.
/// Durum satırda yazıyla da söylenir, programın adı satırın etiketindedir.
struct AjanKarosu: View {
    let ajan: Ajan
    @Environment(\.programLogolari) private var verilenler

    private static let kayma: CGFloat = 11

    var body: some View {
        simge
            .mask {
                // Zemin camdır, işaretin çevresine düz renk bir halka konamaz; simge oyulur.
                ZStack {
                    Rectangle().padding(-6)
                    Circle().frame(width: 17, height: 17).offset(x: Self.kayma, y: Self.kayma).blendMode(.destinationOut)
                }
                .compositingGroup()
            }
            .overlay { isaret.offset(x: Self.kayma, y: Self.kayma) }
            .frame(width: Olcu.satirCizimi)
            .accessibilityHidden(true)
    }

    @ViewBuilder private var simge: some View {
        if let logo = (verilenler ?? ProgramLogolari.kullanicinin)[ajan.program] {
            Image(nsImage: logo)
                .resizable()
                .aspectRatio(contentMode: .fit)
                .foregroundStyle(Renk.etiket.renk)
                .frame(width: 24, height: 24)
        } else {
            Text(ajan.programHarfi)
                .font(.system(size: 12.5, weight: .bold))
                .foregroundStyle(Renk.etiket.renk)
                .frame(width: 30, height: 30)
                .background(Renk.dolgu3.renk, in: .rect(cornerRadius: 9, style: .continuous))
        }
    }

    private var isaret: some View {
        Group {
            if let simge = ajan.durum.simge {
                Image(systemName: simge.rawValue)
                    .font(.system(size: 7.5, weight: .bold))
                    .foregroundStyle(ajan.durum == .acik ? .white : Renk.yuzey.renk)
            } else {
                DonenYay().frame(width: 8, height: 8)
            }
        }
        .frame(width: 14, height: 14)
        .background(ajan.durum.isaretZemini.renk, in: .circle)
    }
}

/// Sistemin göstergesi bu boyda, dolu mavinin üstünde seçilmez. Dönüşü Core Animation yapar: ajanlar
/// saatlerce çalışırken pencere açık kalabilir, SwiftUI her karede yeniden hesaplardı.
private struct DonenYay: NSViewRepresentable {
    func makeNSView(context: Context) -> NSView { Gorunum() }
    func updateNSView(_ gorunum: NSView, context: Context) {}

    private final class Gorunum: NSView {
        private let yay = CAShapeLayer()

        init() {
            super.init(frame: .zero)
            wantsLayer = true
            yay.fillColor = nil
            yay.strokeColor = NSColor.white.cgColor
            yay.lineWidth = 1.6
            yay.lineCap = .round
            layer?.addSublayer(yay)
        }

        @available(*, unavailable)
        required init?(coder: NSCoder) { nil }

        override func layout() {
            super.layout()
            CATransaction.begin()
            CATransaction.setDisableActions(true)
            yay.bounds = bounds
            yay.position = CGPoint(x: bounds.midX, y: bounds.midY)
            let yol = CGMutablePath()
            yol.addArc(
                center: yay.position, radius: (bounds.width - yay.lineWidth) / 2, startAngle: 0, endAngle: 1.4 * .pi, clockwise: false)
            yay.path = yol
            CATransaction.commit()
        }

        /// Pencereden çıkan katmanın hareketi durur; her girişte yeniden başlatılır.
        override func viewDidMoveToWindow() {
            super.viewDidMoveToWindow()
            guard window != nil else { return }
            let donus = CABasicAnimation(keyPath: "transform.rotation.z")
            donus.byValue = -2 * Double.pi
            donus.duration = 0.8
            donus.repeatCount = .infinity
            donus.isRemovedOnCompletion = false
            yay.add(donus, forKey: "donus")
        }
    }
}

extension Ajan.Durum {
    /// Çalışan ajanda simge yerine dönen gösterge durur.
    var simge: Simge? {
        switch self {
        case .bekliyor: .ajanSorusu
        case .calisiyor: nil
        case .acik: .terminal
        case .bitti: .secili
        }
    }

    var yazi: Renk {
        switch self {
        case .bekliyor: .turuncuYazi
        case .calisiyor, .acik: .vurguYazi
        case .bitti: .yesilYazi
        }
    }

    /// Soluk zemin bu boyda seçilmez; işaret dolu renktir.
    var isaretZemini: Renk {
        switch self {
        case .bekliyor: .turuncuYazi
        case .calisiyor, .acik: .vurgu
        case .bitti: .yesilYazi
        }
    }
}
