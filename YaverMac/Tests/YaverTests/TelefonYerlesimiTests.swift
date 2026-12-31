import AppKit
import Testing
import WebKit
@testable import Yaver

/// Telefon arayüzünün ana ekranı gerçek dosyalarıyla WebKit'te çizilir ve öğelerin yeri ölçülür.
///
/// Node testleri yerleşimi göremez: orada tarayıcı yoktur. Bu, iPhone'daki Safari'nin motorudur
/// ve sistemle gelir; ayrı bir bağımlılık istemez. Pencere ekrana gelmez, ağa çıkılmaz.
@Suite(.serialized)
@MainActor
struct TelefonYerlesimiTests {
    struct Mac: Encodable, Sendable {
        let ad: String
        var durum = "acik"
        var yer = "kart"
        var resimli = false
        var gorulme: Double?
    }

    struct Ekran: Sendable, CustomTestStringConvertible {
        let ad: String
        let boy: CGSize
        /// Kullanıcının yazı boyu; iPhone'da kök boy budur.
        var yazi = 17.0

        var testDescription: String { ad }
    }

    private nonisolated static let ekranlar = [
        Ekran(ad: "iPhone SE", boy: CGSize(width: 320, height: 568)),
        Ekran(ad: "iPhone", boy: CGSize(width: 393, height: 852)),
        Ekran(ad: "iPhone Pro Max", boy: CGSize(width: 440, height: 956)),
        Ekran(ad: "yatay", boy: CGSize(width: 852, height: 393)),
        Ekran(ad: "büyük yazı", boy: CGSize(width: 393, height: 852), yazi: 23),
        Ekran(ad: "en büyük yazı", boy: CGSize(width: 393, height: 852), yazi: 40),
    ]

    private nonisolated static let kisa = "Ev"
    private nonisolated static let uzun = "Şükrü’nün Üst Kattaki Çalışma Odasındaki Eski MacBook Pro 16 İnç (2019), Balkon Tarafı"
    /// Ağ adından gelen adda satırın bölüneceği boşluk yoktur.
    private nonisolated static let bosluksuz = "sukrunun_ust_kattaki_calisma_odasindaki_eski_macbook_pro_16_inc_2019_balkon"
    /// Servis adı 100 karakterde keser (bkz. istemci.js); en geniş harfle en kötü hâli.
    private nonisolated static let enUzun = String(repeating: "W", count: 100)

    struct Durum: Sendable, CustomTestStringConvertible {
        let ad: String
        let macler: [Mac]

        var testDescription: String { ad }
    }

    private nonisolated static let durumlar = [
        // Görülen hata: biri iki satır, öbürü tek; biri kapalı, biri açık.
        Durum(ad: "bir uzun, bir kısa", macler: [
            Mac(ad: "Ev Mac mini", durum: "kapali", resimli: true, gorulme: 60), Mac(ad: "Ömer’in MacBook Pro’su", resimli: true),
            Mac(ad: "Stüdyo", resimli: true),
        ]),
        Durum(ad: "çok uzun ve çok kısa", macler: [Mac(ad: uzun, resimli: true), Mac(ad: kisa), Mac(ad: kisa), Mac(ad: uzun)]),
        Durum(ad: "boşluksuz", macler: [Mac(ad: bosluksuz), Mac(ad: kisa, resimli: true), Mac(ad: kisa), Mac(ad: enUzun)]),
        Durum(ad: "durumları da uzun", macler: [
            Mac(ad: kisa, durum: "yanit-vermiyor"), Mac(ad: uzun), Mac(ad: enUzun, durum: "ulasilamiyor", gorulme: 11_000),
            Mac(ad: kisa, durum: "denetleniyor"), Mac(ad: kisa, durum: "mac-eski"), Mac(ad: uzun, durum: "kapali", gorulme: 400_000),
        ]),
        Durum(ad: "satırlar", macler: [
            Mac(ad: kisa), Mac(ad: uzun, durum: "yanit-vermiyor", yer: "satir"),
            Mac(ad: bosluksuz, durum: "kapali", yer: "satir", gorulme: 9000), Mac(ad: enUzun, durum: "yanit-vermiyor", yer: "satir"),
            Mac(ad: kisa, durum: "kapali", yer: "satir"),
        ]),
        Durum(ad: "tek Mac", macler: [Mac(ad: enUzun, resimli: true)]),
    ]

    private struct Kutu: Decodable {
        let x, y, en, boy: Double
        var sag: Double { x + en }
        var alt: Double { y + boy }
    }

    private struct Kart: Decodable {
        let kart, sahne, ad, durum: Kutu
        let dugmeler: [Kutu]
        let adSatiri: Double
    }

    private struct Olcum: Decodable {
        let en: Double
        let kaydirma: Double
        let kartlar: [Kart]
        let satirAdlari: [Double]
        /// Ekranın sağından taşan ya da kendi yazısını kırpmadan dışarı bırakan öğeler.
        let tasanlar: [String]
    }

    @Test(arguments: durumlar, ekranlar)
    func uzunAdHizayiBozmaz(durum: Durum, ekran: Ekran) async throws {
        let sayfa = try await Sayfa(ekran.boy, yazi: ekran.yazi)
        let olcum = try await sayfa.olc(durum.macler)
        try await sayfa.kaydet("tel-\(durum.ad)-\(ekran.ad)")

        #expect(olcum.kartlar.count == durum.macler.count { $0.yer == "kart" })
        #expect(olcum.tasanlar.isEmpty, "\(olcum.tasanlar)")
        #expect(olcum.kaydirma <= olcum.en, "sayfa yana kaymaz")

        for k in olcum.kartlar {
            #expect(k.adSatiri <= 2.1, "ad en çok iki satır: \(k.adSatiri)")
            #expect(k.sahne.alt <= k.ad.y + 0.5 && k.ad.alt <= k.durum.y + 0.5, "ad, resmin ve durumun üstüne binmez")
            #expect(k.dugmeler.allSatisfy { k.durum.alt <= $0.y + 0.5 && $0.alt <= k.kart.alt }, "durum düğmenin üstüne binmez")
        }
        #expect(olcum.satirAdlari.allSatisfy { $0 <= 2.1 }, "\(olcum.satirAdlari)")

        // Yan yana duran kartların her parçası aynı çizgidedir.
        for sira in Dictionary(grouping: olcum.kartlar, by: { ($0.kart.y * 2).rounded() }).values where sira.count > 1 {
            func ayni(_ ne: String, _ deger: (Kart) -> Double) {
                let degerler = sira.map(deger)
                #expect(degerler.max()! - degerler.min()! < 0.6, "\(ne): \(degerler)")
            }
            ayni("kartın altı") { $0.kart.alt }
            ayni("resim") { $0.sahne.y }
            ayni("ad") { $0.ad.y }
            ayni("durum") { $0.durum.y }
            for i in 0..<(sira.map(\.dugmeler.count).min() ?? 0) { ayni("düğme \(i + 1)") { $0.dugmeler[i].y } }
        }
    }

    /// Adı uzun olan Mac'in açtığı sayfalar da ekrana sığar.
    @Test(arguments: [ekranlar[0], ekranlar[1], ekranlar[4]], [uzun, bosluksuz, enUzun])
    func uzunAdliSayfaTasmaz(ekran: Ekran, ad: String) async throws {
        let sayfa = try await Sayfa(ekran.boy, yazi: ekran.yazi)
        for (sira, mac) in [Mac(ad: ad, durum: "kapali", yer: "satir", gorulme: 9000), Mac(ad: ad, durum: "yanit-vermiyor", yer: "satir")].enumerated() {
            _ = try await sayfa.olc([mac])
            // Kapalı Mac'in satırı kendi sayfasını, ajan satırı ajanınkini açar.
            let tasanlar = try await sayfa.sayfaAc("button.satir:has(.satir-cihaz)") + (try await sayfa.sayfaAc(".ajan-grubu button.satir"))
            try await sayfa.kaydet("tel-sayfa-\(sira)-\(ad.prefix(4))-\(ekran.ad)")
            #expect(tasanlar.isEmpty, "\(tasanlar)")
        }
    }

    /// Uzak ekranın ve terminalin üstündeki ad etiketi kapatma düğmesine binmez, ekrandan çıkmaz.
    @Test(arguments: [ekranlar[0], ekranlar[1], ekranlar[3], ekranlar[5]], [kisa, uzun, bosluksuz, enUzun])
    func kapaktakiAdSigar(ekran: Ekran, ad: String) async throws {
        let sayfa = try await Sayfa(ekran.boy, yazi: ekran.yazi)
        let (dugme, hap, tasanlar) = try await sayfa.kapakAc(ad)
        try await sayfa.kaydet("tel-kapak-\(ad.prefix(4))-\(ekran.ad)")
        #expect(tasanlar == [])
        #expect(dugme.sag <= hap.x && hap.sag <= ekran.boy.width, "\(dugme), \(hap)")
        #expect(abs(dugme.y + dugme.boy / 2 - hap.y - hap.boy / 2) < 1, "ikisi aynı çizgidedir")
    }

    // MARK: Koşum

    @MainActor
    private final class Sayfa {
        private let gorunum: WKWebView
        private let dosyalar = DosyaSunucusu()

        init(_ boy: CGSize, yazi: Double) async throws {
            let ayar = WKWebViewConfiguration()
            ayar.websiteDataStore = .nonPersistent()
            ayar.setURLSchemeHandler(dosyalar, forURLScheme: DosyaSunucusu.sema)
            gorunum = WKWebView(frame: CGRect(origin: .zero, size: boy), configuration: ayar)
            gorunum.load(URLRequest(url: URL(string: "\(DosyaSunucusu.sema)://web/yerlesim-testi")!))
            // Yalnızca asılı kalmayı önler. CI'da öbür görünüm testleri ana iş parçacığını meşgul eder,
            // ilk sayfa olağan koşuda da 35 sn'yi, yavaş koşucuda 50 sn'yi bulur.
            let sonAn = ContinuousClock.now + .seconds(180)
            while try await gorunum.evaluateJavaScript("window.hazir === true") as? Bool != true {
                guard ContinuousClock.now < sonAn else { throw Hata(neden: "sayfa açılmadı: \(dosyalar.bulunamayan)") }
                try await Task.sleep(for: .milliseconds(5))
            }
            // Resim sayfada <canvas> ile üretilmez: ekran kartı olmayan CI koşucusunda boş çıkar.
            let resim = try #require(CihazGorseli.png(CihazCizimi.mini.goruntu)).base64EncodedString()
            _ = try await cagir(
                "document.documentElement.style.fontSize = yazi + 'px'; window.resim = 'data:image/png;base64,' + resim",
                ["yazi": yazi, "resim": resim])
        }

        struct Hata: Error { let neden: String }

        private func cagir(_ betik: String, _ alanlar: [String: Any] = [:]) async throws -> Any? {
            try await gorunum.callAsyncJavaScript(betik, arguments: alanlar, contentWorld: .page)
        }

        private func coz<T: Decodable>(_ tur: T.Type, _ metin: Any?) throws -> T {
            try JSONDecoder().decode(tur, from: Data(try #require(metin as? String).utf8))
        }

        func olc(_ macler: [Mac]) async throws -> Olcum {
            let json = String(decoding: try JSONEncoder().encode(macler), as: UTF8.self)
            return try coz(Olcum.self, await cagir("return JSON.stringify(await window.olc(JSON.parse(macler)))", ["macler": json]))
        }

        /// Seçicinin bulduğu ilk satıra basar, açılan sayfada taşanları döndürür.
        func sayfaAc(_ secici: String) async throws -> [String] {
            try coz([String].self, await cagir("return JSON.stringify(await window.satiraBas(secici))", ["secici": secici]))
        }

        func kapakAc(_ ad: String) async throws -> (dugme: Kutu, hap: Kutu, tasanlar: [String]) {
            struct Kapak: Decodable { let dugme, hap: Kutu; let tasanlar: [String] }
            let k = try coz(Kapak.self, await cagir("return JSON.stringify(await window.kapakAc(ad))", ["ad": ad]))
            return (k.dugme, k.hap, k.tasanlar)
        }

        func kaydet(_ ad: String) async throws {
            guard let klasor = Cizim.klasor else { return }
            let resim = try await gorunum.takeSnapshot(configuration: nil)
            try resim.tiffRepresentation.flatMap(NSBitmapImageRep.init)?.representation(using: .png, properties: [:])?
                .write(to: URL(fileURLWithPath: klasor).appending(path: "\(ad).png"))
        }
    }

    /// `yaver-servis/web`'i sayfaya verir; ağ yoktur.
    private final class DosyaSunucusu: NSObject, WKURLSchemeHandler {
        static let sema = "yaver-test"
        private static let web = URL(filePath: #filePath).deletingLastPathComponent()
            .appending(path: "../../../yaver-servis/web").standardizedFileURL
        private static let turler = ["js": "text/javascript", "css": "text/css", "svg": "image/svg+xml", "png": "image/png"]
        private(set) var bulunamayan: [String] = []

        func webView(_ webView: WKWebView, start gorev: any WKURLSchemeTask) {
            guard let adres = gorev.request.url else { return }
            let ozel = adres.path() == "/yerlesim-testi"
            let veri = ozel ? Data(TelefonYerlesimiTests.html.utf8) : try? Data(contentsOf: Self.web.appending(path: adres.path()))
            if veri == nil { bulunamayan.append(adres.path()) }
            let tur = ozel ? "text/html" : Self.turler[adres.pathExtension] ?? "application/octet-stream"
            gorev.didReceive(HTTPURLResponse(
                url: adres, statusCode: veri == nil ? 404 : 200, httpVersion: nil,
                headerFields: ["Content-Type": "\(tur); charset=utf-8"])!)
            gorev.didReceive(veri ?? Data())
            gorev.didFinish()
        }

        func webView(_ webView: WKWebView, stop gorev: any WKURLSchemeTask) {}
    }

    /// index.html'in stil dosyalarıyla kurulan sayfa; ekranı uygulamanın kendi modülü çizer.
    private static let html = """
        <!doctype html><html lang="tr"><meta charset="utf-8">
        <link rel="stylesheet" href="/stil/belirtecler.css"><link rel="stylesheet" href="/stil/temel.css">
        <link rel="stylesheet" href="/stil/bilesenler.css"><link rel="stylesheet" href="/stil/ekranlar.css">
        <link rel="stylesheet" href="/stil/kapak.css">
        <style>*, ::before, ::after { animation: none !important; transition: none !important; }</style>
        <body><div id="uygulama"></div><script type="module">
        import { maclerimEkrani } from "/js/ekranlar/maclerim.js";
        import { sayfayiKapat } from "/js/gorunum/sayfa.js";
        import { ajanSayfasi } from "/js/gorunum/ajan-sayfasi.js";
        import { kapakSahnesi } from "/js/gorunum/kapak.js";
        import { ikonlariYukle } from "/js/gorunum/dom.js";

        const kare = () => new Promise((t) => setTimeout(t, 0));
        const kutu = (o) => { const k = o.getBoundingClientRect(); return { x: k.x, y: k.y, en: k.width, boy: k.height }; };
        const satirSayisi = (o) => o.getBoundingClientRect().height / parseFloat(getComputedStyle(o).lineHeight);

        // Görünen her öğe: ekrandan ya da onu saran karttan taşıyor mu, yazısı kutusuna sığıyor mu.
        function tasanlar(kok) {
          const bulunan = [];
          for (const o of kok.querySelectorAll("*")) {
            if (o.closest("svg") || !o.getClientRects().length) continue;
            // "…" ile kırpan satırın içindeki parça görünmeyen yerde uzar; ölçülecek olan satırın kendisidir.
            if (getComputedStyle(o.parentElement).textOverflow === "ellipsis") continue;
            const k = o.getBoundingClientRect(), s = getComputedStyle(o);
            const kap = o.parentElement?.closest(".kart, .satir, .sayfa")?.getBoundingClientRect();
            const ad = `${o.tagName}.${o.className}`;
            if (k.right > innerWidth + 0.5 || k.left < -0.5) bulunan.push(`${ad} ekrandan: ${k.left}–${k.right}`);
            else if (kap && (k.right > kap.right + 0.5 || k.left < kap.left - 0.5)) bulunan.push(`${ad} kabından: ${k.right} > ${kap.right}`);
            // Kutusu sığan öğenin yazısı dışarı akabilir; kırpılan yazı (…) taşmış sayılmaz.
            if (s.overflowX !== "visible") continue;
            for (const y of o.childNodes) {
              if (y.nodeType !== 3 || !y.data.trim()) continue;
              const aralik = document.createRange();
              aralik.selectNodeContents(y);
              const sag = aralik.getBoundingClientRect().right;
              if (sag > k.right + 1) bulunan.push(`${ad} yazısı: ${sag} > ${k.right}`);
            }
          }
          return bulunan;
        }

        window.olc = async (gelen) => {
          const macler = gelen.map((m, i) => ({
            dnsAdi: `mac-${i}.tail1234.ts.net`, ad: m.ad, durum: m.durum, yer: m.yer, taninan: m.yer === "kart", api: 2,
            sonGorulme: m.gorulme ? Date.now() - m.gorulme * 1000 : null, gorsel: m.resimli ? window.resim : null,
            ozellikler: { ekran: true, terminal: true, dosya: true, pano: true },
          }));
          const ekran = maclerimEkrani({
            liste: () => macler, yenile: async () => {}, cevrimici: () => true, sayfaninMaci: macler[0].dnsAdi,
            kapakVarMi: () => true, kapakAc() {}, sayfaYenile() {}, macAc() {}, ajanlariAc() {},
            ajanAc: (ajan) => ajanSayfasi({ ajan, goster: async () => {}, ekranAc() {} }),
            // Her Mac'te bir ajan: adı, projesi ve Mac'i ne kadar uzun olursa olsun satır taşmaz.
            ajanlar: () => macler.map((mac, i) => ({
              anahtar: String(i), id: String(i), mac, program: ["claude", "codex", "qwen-code"][i % 3], durum: ["bekliyor", "calisiyor", "bitti"][i % 3], baslik: `${mac.ad} ${mac.ad}`,
              proje: mac.ad, dal: mac.ad, mesaj: `${mac.ad} ${mac.ad}`, zaman: Date.now() - 26 * 3600_000, oturum: null,
            })),
          });
          sayfayiKapat();
          document.getElementById("uygulama").replaceChildren(ekran.oge);
          await Promise.all([...document.images].map((i) => i.decode()));
          await kare();
          return {
            en: innerWidth, kaydirma: document.querySelector(".kaydirici").scrollWidth, tasanlar: tasanlar(document.getElementById("uygulama")),
            kartlar: [...document.querySelectorAll(".kart")].map((k) => ({
              kart: kutu(k), sahne: kutu(k.querySelector(".kart-sahne")), ad: kutu(k.querySelector(".kart-ad")), durum: kutu(k.querySelector(".rozet")),
              dugmeler: [...k.querySelectorAll(".kart-eylemler .dugme, .kart-satir")].filter((d) => d.getClientRects().length).map(kutu),
              adSatiri: satirSayisi(k.querySelector(".kart-ad")),
            })),
            satirAdlari: [...document.querySelectorAll(".satir-cihaz ~ .satir-govde .satir-ad")].map(satirSayisi),
          };
        };
        window.satiraBas = async (secici) => {
          document.querySelector(secici).click();
          await kare();
          return tasanlar(document.querySelector("dialog[open]"));
        };
        window.kapakAc = async (ad) => {
          const sahne = kapakSahnesi({ ad, kapat() {} });
          document.getElementById("uygulama").replaceChildren(sahne.oge);
          sahne.hal("bagli");
          await kare();
          return { dugme: kutu(sahne.oge.querySelector(".kapak-ust > .dugme-yuvarlak")), hap: kutu(sahne.oge.querySelector(".hap")), tasanlar: tasanlar(sahne.oge) };
        };
        await ikonlariYukle("/ikonlar.svg");
        window.hazir = true;
        </script></body></html>
        """
}
