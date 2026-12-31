import AppKit
import SwiftUI

/// Kendi cihaz çizimlerimiz: sistemde görseli olmayan cihaz (Linux, Windows) bununla gösterilir.
/// Tailscale cihazın modelini vermez; tür, işletim sisteminden ve cihazın adından sezilir
/// (telefondaki karşılığı `js/cekirdek/cihaz-turu.js`).
enum CihazCizimi: String, CaseIterable {
    case dizustu, masaustu, mini, studyo, telefon
    // Telefon arayüzü yalnızca Mac'leri gösterir; bu üçünün orada karşılığı yoktur.
    case sunucu, kasa, tablet

    /// Bir Mac'in çizimi. Sezilemeyen Mac bir modele benzetilmez: ekranlı yalın masaüstü.
    static func mac(ad: String, dnsAdi: String = "") -> CihazCizimi {
        let metin = sade(ad, dnsAdi)
        // Sıra önemlidir: "MacBook Pro" dizüstüdür, "Mac Pro" değildir.
        if metin.contains(/macbook|\bmb[pa]\b|\bair\b|laptop|notebook|dizustu|tasinabilir/) { return .dizustu }
        if metin.contains(/\bmini\b|mac ?mini/) { return .mini }
        if metin.contains(/studio|studyo|mac ?pro(?![a-z])/) { return .studyo }
        return .masaustu
    }

    /// Ağ adının yalnızca ilk parçası Mac'e aittir; gerisi tailnet'in adıdır.
    static func sade(_ ad: String, _ dnsAdi: String) -> String {
        sade(ad) + " " + sade(String(dnsAdi.prefix { $0 != "." }))
    }

    /// Yazım farkları sadeleşir: "Stüdyo" ile "studyo", "ev-macbook" ile "Ev MacBook" aynı okunur.
    private static func sade(_ metin: String) -> String {
        metin.lowercased(with: Locale(identifier: "tr_TR"))
            .replacing("ı", with: "i")
            .folding(options: .diacriticInsensitive, locale: nil)
            .replacing(/[-_.’']+/, with: " ")
    }

    /// Vektördür, her boyda keskindir. Renkleri kendindedir: cihaz açıkta da koyuda da aynı nesnedir.
    @MainActor var goruntu: NSImage {
        if let hazir = Self.hazirlar[self] { return hazir }
        let resim = NSImage(data: Data(svg.utf8)) ?? NSImage(size: Self.boy)
        resim.size = Self.boy
        Self.hazirlar[self] = resim
        return resim
    }

    static let boy = NSSize(width: 240, height: 160)
    /// Cihazların durduğu çizgi, tuvalin altından.
    static let zemin: CGFloat = 13

    /// Sistemden gelen resimdeki cihazın sığdırılacağı yer. Mini, MacBook kadar büyük durmasın.
    var govdeKutusu: NSSize {
        switch self {
        case .dizustu: NSSize(width: 214, height: 134)
        case .mini: NSSize(width: 150, height: 134)
        case .studyo: NSSize(width: 156, height: 134)
        case .masaustu, .telefon, .tablet, .sunucu, .kasa: NSSize(width: 200, height: 136)
        }
    }

    @MainActor private static var hazirlar: [CihazCizimi: NSImage] = [:]

    var svg: String {
        """
        <svg xmlns="http://www.w3.org/2000/svg" width="240" height="160" viewBox="0 0 240 160">
        <defs>
        \(Self.boyalar)
        </defs>
        \(govde)
        </svg>
        """
    }

    /// Hacim, üstten gelen ışıkla verilir: gövde yukarıdan aşağı koyulaşır, zemine gölge düşer.
    static let boyalar = """
        <linearGradient id="cz-govde" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#F2F5F9"/><stop offset="1" stop-color="#B4BCCA"/></linearGradient>
        <linearGradient id="cz-on" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#D2D8E2"/><stop offset="1" stop-color="#8F99AB"/></linearGradient>
        <linearGradient id="cz-ust" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FBFCFE"/><stop offset="1" stop-color="#CBD2DD"/></linearGradient>
        <linearGradient id="cz-cerceve" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1D2637"/><stop offset="1" stop-color="#0A0F1A"/></linearGradient>
        <linearGradient id="cz-duvar" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#D6EAFF"/><stop offset=".55" stop-color="#8FBDF5"/><stop offset="1" stop-color="#5C93E6"/></linearGradient>
        <linearGradient id="cz-yansima" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FFFFFF" stop-opacity=".30"/><stop offset="1" stop-color="#FFFFFF" stop-opacity="0"/></linearGradient>
        <radialGradient id="cz-golge"><stop offset="0" stop-color="#081A46" stop-opacity=".50"/><stop offset=".6" stop-color="#081A46" stop-opacity=".18"/><stop offset="1" stop-color="#081A46" stop-opacity="0"/></radialGradient>
        """

    /// Telefonda da duran çizimler `yaver-servis/web/ikonlar.svg` ile aynıdır; testler karşılaştırır.
    var govde: String {
        switch self {
        case .dizustu:
            """
            <ellipse cx="120" cy="149" rx="118" ry="10" fill="url(#cz-golge)"/>
            <rect x="45" y="5" width="150" height="107" rx="9.500" fill="url(#cz-govde)"/>
            <rect x="47" y="7" width="146" height="103" rx="7.500" fill="url(#cz-cerceve)"/>
            <path d="M52 18a6 6 0 0 1 6-6h124a6 6 0 0 1 6 6v86H52Z" fill="url(#cz-duvar)"/>
            <path d="M52 74c22-15 43-4 64 2s40-23 72-12v40H52Z" fill="#4C86E0"/>
            <path d="M52 89c30-13 54 2 81 0s36-13 55-9v24H52Z" fill="#2B62C8"/>
            <path d="M58 12h64L80 104H52V18a6 6 0 0 1 6-6Z" fill="url(#cz-yansima)"/>
            <path d="M50 112h140l1.500 3h-143Z" fill="#7A8495"/>
            <path d="M44 115h152l29 25H15Z" fill="url(#cz-ust)" stroke="#A9B2C1" stroke-width=".6"/>
            <path d="M57 118h126l13 11H44Z" fill="#273042"/>
            <path d="M53.500 121.600h133M49.200 125.300h141.600" fill="none" stroke="#4B566B" stroke-width=".8"/>
            <path d="M100 131.500h40l3.500 6.500h-47Z" fill="#CDD4DF"/>
            <path d="M15 140h210v2.500c0 3.200-3 5-7.500 5h-195c-4.500 0-7.500-1.800-7.500-5Z" fill="url(#cz-on)"/>
            <path d="M15 139.500h210v1.200H15Z" fill="#FFFFFF" opacity=".9"/>
            <path d="M104 140.700h32c0 2.200-1.600 3.300-4 3.300h-24c-2.400 0-4-1.100-4-3.300Z" fill="#8791A2"/>
            """
        case .masaustu:
            """
            <ellipse cx="120" cy="147" rx="82" ry="10" fill="url(#cz-golge)"/>
            <path d="M105 112h30l5 31h-40Z" fill="url(#cz-on)"/>
            <path d="M105 112h30l1.300 8h-32.600Z" fill="#0A1530" opacity=".22"/>
            <rect x="80" y="141" width="80" height="6.500" rx="3.250" fill="url(#cz-govde)"/>
            <rect x="34" y="6" width="172" height="112" rx="11" fill="url(#cz-govde)"/>
            <rect x="37" y="9" width="166" height="89" rx="8.500" fill="url(#cz-cerceve)"/>
            <path d="M41.500 19.500a6 6 0 0 1 6-6h145a6 6 0 0 1 6 6v74H41.500Z" fill="url(#cz-duvar)"/>
            <path d="M41.500 67c28-15 50-4 76 2s48-24 81-13v37.500h-157Z" fill="#4C86E0"/>
            <path d="M41.500 80c36-13 62 2 94 0s42-13 63-9v22.500h-157Z" fill="#2B62C8"/>
            <path d="M47.500 13.500h72L73 93.500H41.500v-74a6 6 0 0 1 6-6Z" fill="url(#cz-yansima)"/>
            <circle cx="120" cy="108" r="2.200" fill="#A8B1C0"/>
            """
        case .mini:
            """
            <g transform="translate(0 14)">
            <ellipse cx="120" cy="135" rx="84" ry="10" fill="url(#cz-golge)"/>
            <path d="M54 76h132v40c0 10-7 16-17 16H71c-10 0-17-6-17-16Z" fill="url(#cz-on)"/>
            <path d="M78 40h84c8 0 11 3 13 9l10 22c4 7 0 12-8 12H63c-8 0-12-5-8-12l10-22c2-6 5-9 13-9Z" fill="url(#cz-ust)" stroke="#A9B2C1" stroke-width=".7"/>
            <path d="M55.200 79c1.600 3.600 4.400 5 8.800 5h112c4.400 0 7.200-1.400 8.800-5" fill="none" stroke="#FFFFFF" stroke-width="1.400" stroke-linecap="round"/>
            <rect x="70" y="102" width="4.500" height="13" rx="2.250" fill="#4B5567"/><rect x="84" y="102" width="4.500" height="13" rx="2.250" fill="#4B5567"/>
            <circle cx="158" cy="108.500" r="1.800" fill="#FFFFFF"/><circle cx="169" cy="108.500" r="3" fill="#4B5567"/>
            <path d="M54 116c0 10 7 16 17 16h98c10 0 17-6 17-16v-5c0 10-7 15-17 15H71c-10 0-17-5-17-15Z" fill="#5E6879" opacity=".35"/>
            </g>
            """
        case .studyo:
            """
            <ellipse cx="120" cy="140" rx="100" ry="13" fill="url(#cz-golge)"/>
            <path d="M43 62h154v58c0 10-7 16-17 16H60c-10 0-17-6-17-16Z" fill="url(#cz-on)"/>
            <path d="M69 30h102c8 0 12 3 15 9l10 19c4 7 0 12-8 12H52c-8 0-12-5-8-12l10-19c3-6 7-9 15-9Z" fill="url(#cz-ust)" stroke="#A9B2C1" stroke-width=".7"/>
            <path d="M44.200 65c1.600 3.600 4.400 5 8.800 5h134c4.400 0 7.200-1.400 8.800-5" fill="none" stroke="#FFFFFF" stroke-width="1.400" stroke-linecap="round"/>
            <rect x="60" y="106" width="15" height="6" rx="3" fill="#6C7687"/>
            <rect x="81" y="106" width="15" height="6" rx="3" fill="#6C7687"/>
            <rect x="104" y="107.500" width="30" height="3" rx="1.500" fill="#6C7687"/>
            <path d="M43 120c0 10 7 16 17 16h120c10 0 17-6 17-16v-5c0 10-7 15-17 15H60c-10 0-17-5-17-15Z" fill="#5E6879" opacity=".35"/>
            <circle cx="180" cy="109" r="2" fill="#FFFFFF"/>
            """
        case .telefon:
            """
            <ellipse cx="120" cy="149" rx="46" ry="7" fill="url(#cz-golge)"/>
            <rect x="85" y="6" width="70" height="142" rx="17" fill="url(#cz-govde)"/>
            <rect x="87.500" y="8.500" width="65" height="137" rx="14.500" fill="url(#cz-cerceve)"/>
            <rect x="90.500" y="11.500" width="59" height="131" rx="11.500" fill="url(#cz-duvar)"/>
            <path d="M90.500 98c14-10 26-2 36 0s14-13 23-8v41a11.500 11.500 0 0 1-11.500 11.500h-36A11.500 11.500 0 0 1 90.500 131Z" fill="#4C86E0"/>
            <path d="M90.500 115c16-8 28 2 40 0s12-6 19-4v20a11.500 11.500 0 0 1-11.500 11.500h-36A11.500 11.500 0 0 1 90.500 131Z" fill="#2B62C8"/>
            <path d="M102 11.500h30L106 142.500h-4A11.500 11.500 0 0 1 90.500 131V23A11.500 11.500 0 0 1 102 11.500Z" fill="url(#cz-yansima)"/>
            <rect x="109" y="17" width="22" height="6.500" rx="3.250" fill="#0A0F1A"/>
            """
        case .sunucu:
            """
            <ellipse cx="120" cy="143" rx="96" ry="12" fill="url(#cz-golge)"/>
            <path d="M64 20h112c5 0 8 1.500 10.500 5l7.500 11H46l7.500-11c2.500-3.500 5.500-5 10.500-5Z" fill="url(#cz-ust)" stroke="#A9B2C1" stroke-width=".7"/>
            <rect x="46" y="34" width="148" height="108" rx="10" fill="url(#cz-govde)"/>
            <rect x="54" y="42" width="132" height="27" rx="5.500" fill="url(#cz-cerceve)"/>
            <rect x="54" y="74.500" width="132" height="27" rx="5.500" fill="url(#cz-cerceve)"/>
            <rect x="54" y="107" width="132" height="27" rx="5.500" fill="url(#cz-cerceve)"/>
            <path d="M64 52h54M64 59h54M64 84.500h54M64 91.500h54M64 117h54M64 124h54" fill="none" stroke="#4B566B" stroke-width="2.200" stroke-linecap="round"/>
            <circle cx="160" cy="55.500" r="3" fill="#5C93E6"/><circle cx="173" cy="55.500" r="3" fill="#30D158"/>
            <circle cx="160" cy="88" r="3" fill="#5C93E6"/><circle cx="173" cy="88" r="3" fill="#30D158"/>
            <circle cx="160" cy="120.500" r="3" fill="#5C93E6"/><circle cx="173" cy="120.500" r="3" fill="#30D158"/>
            """
        case .kasa:
            """
            <ellipse cx="122" cy="148" rx="70" ry="9" fill="url(#cz-golge)"/>
            <path d="M146 8l24 9c3 1.200 4.500 3.200 4.500 6.500v108c0 3.300-1.500 5.300-4.500 6.500l-24 9Z" fill="url(#cz-on)"/>
            <rect x="74" y="6" width="78" height="142" rx="11" fill="url(#cz-govde)"/>
            <rect x="80" y="12" width="66" height="130" rx="7.500" fill="url(#cz-cerceve)"/>
            <circle cx="113" cy="28" r="5.500" fill="none" stroke="#8FBDF5" stroke-width="2.400"/>
            <path d="M113 20.500v6" fill="none" stroke="#8FBDF5" stroke-width="2.400" stroke-linecap="round"/>
            <path d="M92 50h42M92 59h42M92 68h42M92 77h42M92 86h42M92 95h42M92 104h42M92 113h42M92 122h42" fill="none" stroke="#4B566B" stroke-width="3" stroke-linecap="round"/>
            <path d="M88 12h30L92 142h-4.500a7.500 7.500 0 0 1-7.500-7.500v-115A7.500 7.500 0 0 1 87.500 12Z" fill="url(#cz-yansima)"/>
            """
        case .tablet:
            """
            <ellipse cx="120" cy="147" rx="98" ry="9" fill="url(#cz-golge)"/>
            <rect x="24" y="12" width="192" height="134" rx="15" fill="url(#cz-govde)"/>
            <rect x="26.500" y="14.500" width="187" height="129" rx="12.500" fill="url(#cz-cerceve)"/>
            <rect x="33" y="21" width="174" height="116" rx="7" fill="url(#cz-duvar)"/>
            <path d="M33 88c30-17 56-5 86 2s54-26 88-13v53a7 7 0 0 1-7 7H40a7 7 0 0 1-7-7Z" fill="#4C86E0"/>
            <path d="M33 106c40-14 68 2 104 0s46-14 70-10v34a7 7 0 0 1-7 7H40a7 7 0 0 1-7-7Z" fill="#2B62C8"/>
            <path d="M40 21h84L70 137H40a7 7 0 0 1-7-7V28a7 7 0 0 1 7-7Z" fill="url(#cz-yansima)"/>
            """
        }
    }
}
