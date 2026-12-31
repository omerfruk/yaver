import AppKit
import SwiftUI

/// Telefondaki arayüzle ortak renkler. Değerlerin kaynağı `yaver-servis/web/stil/belirtecler.css`'tir;
/// her durumun adı oradaki belirtecin adıdır ve testler ikisini karşılaştırır.
enum Renk: String, CaseIterable {
    // Manzara
    case manzara = "--renk-manzara"
    case gok1 = "--gok-1"
    case gok2 = "--gok-2"
    case gok3 = "--gok-3"
    case gokIsik = "--gok-isik"
    case tepe1 = "--tepe-1"
    case tepe2 = "--tepe-2"
    case tepe3 = "--tepe-3"
    case tepe4 = "--tepe-4"

    // Yüzey ve yazı
    case yuzey = "--renk-yuzey"
    case etiket = "--renk-etiket"
    case etiket2 = "--renk-etiket-2"
    case etiket3 = "--renk-etiket-3"
    case dolgu3 = "--renk-dolgu-3"

    // Vurgu ve durum
    case vurgu = "--renk-vurgu"
    case vurguGolge = "--renk-vurgu-golge"
    case vurguYazi = "--renk-vurgu-yazi"
    case vurguSoluk = "--renk-vurgu-soluk"
    case yesil = "--renk-yesil"
    case yesilYazi = "--renk-yesil-yazi"
    case turuncu = "--renk-turuncu"
    case turuncuYazi = "--renk-turuncu-yazi"
    case kirmiziYazi = "--renk-kirmizi-yazi"

    // Cam
    case camGolge = "--cam-golge"
    case kartUst = "--cam-kart-ust"
    case kartDolgu = "--cam-kart-dolgu"
    case kartIsik = "--cam-kart-isik"
    case kartParlak = "--cam-kart-parlak"
    case kartParlakAlt = "--cam-kart-parlak-alt"
    case kartSahne = "--cam-kart-sahne"
    case kartGolge = "--cam-kart-golge"
    case hap = "--cam-hap"
    /// Yalnızca Mac'te: sistemin camı renksizdir, manzaranın mavisini griye çeker.
    case camTonu = "mac-cam-tonu"

    struct Boya: Equatable {
        let rgb: UInt32
        var opaklik = 1.0

        init(_ rgb: UInt32, _ opaklik: Double = 1) {
            self.rgb = rgb
            self.opaklik = opaklik
        }

        var nsColor: NSColor {
            func kanal(_ kayma: UInt32) -> CGFloat { CGFloat(rgb >> kayma & 0xFF) / 255 }
            return NSColor(srgbRed: kanal(16), green: kanal(8), blue: kanal(0), alpha: opaklik)
        }
    }

    var tonlar: (acik: Boya, koyu: Boya) {
        switch self {
        case .manzara: (Boya(0xB9D8FB), Boya(0x050A17))
        case .gok1: (Boya(0x9FC8F8), Boya(0x071329))
        case .gok2: (Boya(0x7FB1F2), Boya(0x0B1F47))
        case .gok3: (Boya(0x5F97EA), Boya(0x0E2A5E))
        case .gokIsik: (Boya(0xFFFFFF, 0.70), Boya(0x4078FF, 0.20))
        case .tepe1: (Boya(0xE4F0FE, 0.82), Boya(0x2C56AA, 0.50))
        case .tepe2: (Boya(0x7AAAF0), Boya(0x12306A))
        case .tepe3: (Boya(0x4C86E0), Boya(0x0D2452))
        case .tepe4: (Boya(0x2F68CF), Boya(0x09193B))
        case .yuzey: (Boya(0xFFFFFF), Boya(0x131B2E))
        case .etiket: (Boya(0x0A1830), Boya(0xFFFFFF))
        case .etiket2: (Boya(0x0F2347, 0.78), Boya(0xE6EDFF, 0.80))
        case .etiket3: (Boya(0x0F2347, 0.46), Boya(0xE6EDFF, 0.45))
        case .dolgu3: (Boya(0x284682, 0.11), Boya(0x96AFE6, 0.18))
        case .vurgu: (Boya(0x0A6AF0), Boya(0x1570EF))
        case .vurguGolge: (Boya(0x0A50C8, 0.32), Boya(0x001450, 0.50))
        case .vurguYazi: (Boya(0x0043A0), Boya(0xC6E3FF))
        case .vurguSoluk: (Boya(0x0A6AF0, 0.13), Boya(0x78AAFF, 0.16))
        case .yesil: (Boya(0x22B14C), Boya(0x30D158))
        case .yesilYazi: (Boya(0x006122), Boya(0x3DDC68))
        case .turuncu: (Boya(0xFF8D28), Boya(0xFF9230))
        case .turuncuYazi: (Boya(0x8A3600), Boya(0xFF9F47))
        case .kirmiziYazi: (Boya(0xA20010), Boya(0xFF7B7E))
        case .camGolge: (Boya(0x102C6E, 0.16), Boya(0x000000, 0.45))
        case .kartUst: (Boya(0xF0F7FF, 0.30), Boya(0xAFC8FF, 0.22))
        case .kartDolgu: (Boya(0xF0F7FF, 0.60), Boya(0x9BB8FF, 0.13))
        case .kartIsik: (Boya(0xFFFFFF, 0.46), Boya(0xFFFFFF, 0.07))
        case .kartParlak: (Boya(0xFFFFFF, 0.98), Boya(0xFFFFFF, 0.34))
        case .kartParlakAlt: (Boya(0xFFFFFF, 0.58), Boya(0xFFFFFF, 0.09))
        case .kartSahne: (Boya(0xFFFFFF, 0.60), Boya(0x78AAFF, 0.18))
        case .kartGolge: (Boya(0x0C2C7C, 0.34), Boya(0x000414, 0.50))
        case .hap: (Boya(0xFFFFFF, 0.80), Boya(0xFFFFFF, 0.16))
        case .camTonu: (Boya(0xBBD8FF, 0.35), Boya(0x0A2462, 0.88))
        }
    }

    var renk: Color {
        let (acik, koyu) = tonlar
        return Color(nsColor: NSColor(name: nil) { gorunum in
            (gorunum.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? koyu : acik).nsColor
        })
    }
}
