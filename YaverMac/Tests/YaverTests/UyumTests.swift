import Foundation
import Testing
@testable import Yaver

/// Servis derlenmeden, her koşuda: iki tarafın ileti listeleri aynı mı. Yalnız bir tarafa eklenen
/// ileti hiçbir akışta geçmeyebilir.
struct IletiListesiTests {
    private static let kaynak = URL(filePath: #filePath).deletingLastPathComponent()
        .appending(path: "../../../yaver-servis/internal/ileti/ileti.go")

    /// Yeni ileti eklenince `tip` derlenmez; o zaman buraya ve uyum testine de eklenir.
    private static let gidenler: [GidenIleti] = [
        .erisim(acik: true), .cihazlariIste, .kurulumDenetle,
        .baglantilariKes(id: nil), .oturumlariIste, .oturumAc(ad: nil), .oturumBitir(ad: OturumAdi("a")!),
        .oturumAdlandir(ad: OturumAdi("a")!, yeni: OturumAdi("b")!),
        .ajanlariIste, .ajanGoster(cihaz: nil, id: "a"),
        .ekranGirisi(kayitli: true), .ekranGirisiYaniti(istek: "1", giris: nil), .cihazGorseli(png: Data([1])),
    ]

    private static func tip(_ ileti: GidenIleti) throws -> String {
        switch ileti {
        case .erisim, .cihazlariIste, .kurulumDenetle, .baglantilariKes,
             .oturumlariIste, .oturumAc, .oturumBitir, .oturumAdlandir, .ajanlariIste, .ajanGoster, .ekranGirisi, .ekranGirisiYaniti, .cihazGorseli: break
        }
        let nesne = try JSONSerialization.jsonObject(with: ileti.satir()) as? [String: Any]
        return try #require(nesne?["tip"] as? String)
    }

    @Test func gidenIletilerAyni() throws {
        let kod = try String(contentsOf: Self.kaynak, encoding: .utf8)
        let servis = Set(kod.matches(of: /\n\tIstek\w+ +Istek = "(\w+)"/).map { String($0.1) })
        #expect(try Set(Self.gidenler.map(Self.tip)) == servis)
    }

    @Test func gelenIletilerinHepsiTaninir() throws {
        let kod = try String(contentsOf: Self.kaynak, encoding: .utf8)
        // Parola taşıyan ileti JSON kodlayıcısına verilmez, satırı elle kurulur; tipi orada yazar.
        let servis = Set(kod.matches(of: /Tip: +"(\w+)"/).map { String($0.1) } + kod.matches(of: /`\{"tip":"(\w+)"/).map { String($0.1) })
        #expect(servis.count >= 10 && servis.contains("ekranGirisiSakla"), "\(servis)")
        for tip in servis {
            // Alanı eksik olan tanınmış ileti çözülemez; tanınmayan ise `bilinmeyen` olur.
            let ileti = try? GelenIleti(satir: Data(#"{"tip":"\#(tip)"}"#.utf8))
            #expect(ileti != .bilinmeyen(tip: tip), "\(tip)")
        }
    }

    /// Servisin yolladığı adlar uygulamadakilerle aynı mı. Bazıları akışta zor görülür.
    @Test func sabitAdlarAyni() throws {
        let kod = try String(contentsOf: Self.kaynak, encoding: .utf8)
        let asamalar = kod.matches(of: /Asama\w+ +ErisimAsamasi = "(\w+)"/).map { String($0.1) }
        #expect(asamalar.count == 5 && asamalar.allSatisfy { ErisimAsamasi(rawValue: $0) != nil }, "\(asamalar)")
    }
}

/// Uygulama ile gerçek servis aynı dili konuşuyor mu. Öbür testlerde iki taraf da karşısındakini
/// taklit eder; bir alanın adı yalnız birinde değişirse hiçbiri bunu görmez.
///
/// Servisi `make test-swift` derler. Doğrudan `swift test` ile koşulunca bu takım atlanır.
@Suite(.enabled(if: UyumServisi.ikili != nil, "servis ikilisi yok; make test-swift ile koş"))
@MainActor
struct UyumTests {
    // MARK: Ham iletiler

    /// Servisle uygulamanın kendi borusu, satır bölücüsü ve çözücüsüyle konuşur; ham satırı da tutar.
    @MainActor
    private final class HamServis {
        let ortam: UyumOrtami
        let surec: ServisSureci
        private(set) var iletiler: [(ham: [String: Any], ileti: GelenIleti)] = []
        private(set) var bitis: String?
        private var okunan = 0

        init(_ ortam: UyumOrtami) throws {
            self.ortam = ortam
            surec = try ServisSureci(yol: ortam.servis)
            Task { [self, olaylar = surec.olaylar] in
                var bolucu = SatirBolucu()
                for await olay in olaylar {
                    switch olay {
                    case .cikti(let parca): bolucu.ekle(parca).forEach(isle)
                    case .hataCiktisi: break
                    case .bitti(let aciklama): bitis = aciklama
                    }
                }
            }
        }

        private func isle(_ satir: Data) {
            do {
                let ham = try #require(try JSONSerialization.jsonObject(with: satir) as? [String: Any])
                iletiler.append((ham, try GelenIleti(satir: satir)))
            } catch {
                Issue.record("Uygulama servisin satırını çözemedi: \(String(decoding: satir, as: UTF8.self)) (\(error))")
            }
        }

        func yolla(_ ileti: GidenIleti) throws { surec.yaz(try ileti.satir()) }
        func yolla(ham satir: String) { surec.yaz(Data((satir + "\n").utf8)) }

        /// Son beklenenden sonra gelen, koşula uyan ilk ileti; aradakiler atlanır.
        func bekle<T>(_ ne: String, _ sec: (GelenIleti) -> T?) async throws -> T {
            try await uyumdaBekle("\(ne); gelenler: \(iletiler.dropFirst(okunan).map(\.ham))") {
                for sira in okunan..<max(okunan, iletiler.count) {
                    if let deger = sec(iletiler[sira].ileti) {
                        okunan = sira + 1
                        return deger
                    }
                }
                return nil
            }
        }

        func durum(_ asama: ErisimAsamasi, bagli: Int = 0) async throws -> ErisimDurumu {
            try await bekle("durum \(asama), \(bagli) bağlı") {
                if case .durum(let d) = $0, d.asama == asama, d.bagliSayisi == bagli { d } else { nil }
            }
        }

        func baglilar(_ kosul: ([BagliCihaz]) -> Bool = { _ in true }) async throws -> [BagliCihaz] {
            try await bekle("bağlı cihazlar") { if case .bagliCihazlar(let l) = $0, kosul(l) { l } else { nil } }
        }

        func hata(_ istek: String?) async throws -> String {
            try await bekle("\(istek ?? "sahipsiz") hatası") {
                if case .hata(let mesaj, istek) = $0 { mesaj } else { nil }
            }
        }

        func oturumlar() async throws -> OturumlarIletisi {
            try await bekle("oturumlar") { if case .oturumlar(let o) = $0 { o } else { nil } }
        }

        func telefon() async throws -> SahteTelefon {
            SahteTelefon(kapi: try await uyumdaBekle("yerel kapı") { ortam.yerelKapi }, disKapi: ortam.disKapi)
        }
    }

    /// Uygulamadan giden her ileti en az bir kez yollanır, servisten gelen her ileti çözülür.
    /// tmux'lu tur yalnızca tmux kuruluysa farklıdır; tmux'suz tur her Mac'te koşar.
    @Test(arguments: [false, true]) func herIletiGidipGelir(tmuxlu: Bool) async throws {
        let ortam = try UyumOrtami(gelistirme: tmuxlu, tmuxlu: tmuxlu)
        let s = try HamServis(ortam)

        // Açılış: önce durum, sonra bağlı cihazlar; kurulum denetimi kendiliğinden gelir.
        let ilk = try await s.durum(.kapali)
        #expect(ilk == s.iletiler.first.flatMap { if case .durum(let d) = $0.ileti { d } else { nil } }, "ilk ileti durumdur")
        #expect(!ilk.erisim && ilk.surum?.isEmpty == false)
        #expect(try await s.baglilar().isEmpty)
        try s.yolla(.kurulumDenetle)
        let maddeler = try await s.bekle("kurulum") { if case .kurulum(let m) = $0 { m } else { nil } }
        #expect(maddeler.map(\.id) == ["tailscale", "tailscale-giris", "https", "ekran-paylasma", "uzaktan-oturum", "tmux"])
        #expect(maddeler.hazir)
        #expect(maddeler.first { $0.id == "ekran-paylasma" }?.eylem != nil)

        try s.yolla(.cihazlariIste)
        let cihazlar = try await s.bekle("cihazlar") { if case .cihazlar(let c) = $0 { c } else { nil } }
        #expect(cihazlar.map(\.tur) == [.mac, .linux, .iOS] && cihazlar.map(\.buCihaz) == [true, false, false])
        // DNS adı olmayan cihazda uygulama adı başka alandan çıkaramaz.
        #expect(cihazlar.last?.ad == "Örnek Telefon" && cihazlar.last?.sonGorulme != nil)

        try s.yolla(.erisim(acik: true))
        _ = try await s.durum(.hazirlaniyor)
        #expect(try await s.durum(.acik).adres == "https://\(UyumOrtami.dns):\(ortam.disKapi)")

        // Aynı Tailscale hesabındaki telefon hemen kullanır; ağda tanınmayan adres giremez.
        let telefon = try await s.telefon()
        #expect(try await telefon.al("/api/oturumlar").kod == 200)
        #expect(try await telefon.al("/api/oturumlar", kimden: UyumOrtami.yabanciIP).kod == 403)

        // Bu Mac'in resmi.
        func imza() async throws -> String? {
            let kimlik = try await telefon.al("/api/kimlik")
            return (try JSONSerialization.jsonObject(with: kimlik.govde) as? [String: Any])?["gorsel"] as? String
        }
        #expect(try await telefon.al("/api/gorsel").kod == 404)
        let resim = try #require(CihazGorseli.png(CihazCizimi.mini.goruntu))
        try s.yolla(.cihazGorseli(png: resim))
        for _ in 0..<500 where try await imza() == nil { try await Task.sleep(for: .milliseconds(5)) }
        #expect(try await imza()?.count == 16)
        #expect(try await telefon.al("/api/gorsel") == (200, resim))

        // Oturumlar.
        try s.yolla(.oturumAc(ad: OturumAdi("derleme")))
        if ortam.tmux != nil {
            #expect(try await s.oturumlar().oturumlar.map(\.id) == ["derleme"], "liste, açıldı iletisinden önce gelir")
            #expect(try await s.bekle("açıldı") { if case .oturumAcildi(let ad) = $0 { ad } else { nil } } == "derleme")
            try s.yolla(.oturumAc(ad: nil))
            #expect(try await s.bekle("açıldı") { if case .oturumAcildi(let ad) = $0 { ad } else { nil } } == "oturum-1")
            // Varsayılandan farklı olsun: varsayılana düşen alan belli olmazdı.
            try ortam.tmuxCalistir("new-window", "-d", "-t", "=derleme:")
        } else {
            #expect(try await s.hata("oturumAc").contains("tmux"))
        }

        // Telefon bağlanır, bağlantısı kesilir. Kimliği cihaz listesindekiyle aynıdır.
        let soket = try await telefon.terminaleBaglan(oturum: "derleme")
        _ = try await s.durum(.acik, bagli: 1)
        // Durumdan önce de sonra da gelebilir.
        let bagli = try await uyumdaBekle("bağlı telefon") {
            s.iletiler.lazy.compactMap { if case .bagliCihazlar(let l) = $0.ileti { l.first } else { nil } }.first
        }
        #expect(bagli.id == cihazlar.last?.id && bagli.ad == "Örnek Telefon" && bagli.tur == .iOS)
        let baglanti = try #require(bagli.baglantilar.first)
        #expect(baglanti.tur == "terminal" && baglanti.baslangic != nil)
        // Uyum servisinde Orca yoktur, geliştiricininkine dokunulmaz; bu Mac'in listesi boş gelir.
        try s.yolla(.ajanlariIste)
        let ajanlar = try await s.bekle("ajanlar") { if case .ajanlar(let l) = $0 { l } else { nil } }
        #expect(ajanlar.first?.buMac == true && ajanlar.first?.ajanlar.isEmpty == true, "\(ajanlar)")
        try s.yolla(.ajanGoster(cihaz: nil, id: "orca-a"))
        #expect(try await s.hata("ajanGoster").contains("Orca"))
        try s.yolla(.oturumlariIste)
        var liste = try await s.oturumlar()
        // Telefonun tmux istemcisi, bağlantısından biraz sonra bağlanır.
        for _ in 0..<500 where ortam.tmux != nil && liste.oturumlar.first(where: { $0.id == "derleme" })?.bagli == 0 {
            try s.yolla(.oturumlariIste)
            liste = try await s.oturumlar()
        }
        #expect(liste.tmux == (ortam.tmux != nil) && liste.tmuxYolu == ortam.tmux)
        if ortam.tmux != nil {
            let derleme = try #require(liste.oturumlar.first { $0.id == "derleme" })
            #expect(derleme.bizim && derleme.bagli == 1 && derleme.telefonda == 1 && derleme.pencere == 2 && derleme.olusturma != nil)
        }
        try s.yolla(.baglantilariKes(id: bagli.id))
        #expect(try await s.baglilar { $0.isEmpty }.isEmpty)
        try soket.close()
        try s.yolla(.baglantilariKes(id: nil))
        _ = try await s.durum(.acik)

        let yayin = try #require(OturumAdi("yayin"))
        try s.yolla(.oturumAdlandir(ad: try #require(OturumAdi("derleme")), yeni: yayin))
        if ortam.tmux != nil {
            #expect(try await s.oturumlar().oturumlar.map(\.id).sorted() == ["oturum-1", "yayin"])
        } else {
            #expect(try await !s.hata("oturumAdlandir").isEmpty)
        }
        try s.yolla(.oturumBitir(ad: yayin))
        if ortam.tmux != nil {
            #expect(try await s.oturumlar().oturumlar.map(\.id) == ["oturum-1"])
        } else {
            #expect(try await !s.hata("oturumBitir").isEmpty)
        }

        // Servis tanımadığı alana aldırmaz, tanımadığı iletiyi ve bozuk satırı söyler, düşmez.
        s.yolla(ham: #"{"tip":"cihazlariIste","yeniAlan":[1]}"#)
        _ = try await s.bekle("cihazlar") { if case .cihazlar = $0 { true } else { nil } }
        s.yolla(ham: #"{"tip":"yarininIletisi"}"#)
        #expect(try await s.hata("yarininIletisi") == "Bilinmeyen ileti tipi.", "uygulama eski servisi bu metinden tanır")
        s.yolla(ham: "{bozuk")
        #expect(try await !s.hata(nil).isEmpty)

        try s.yolla(.erisim(acik: false))
        #expect(try await !s.durum(.kapali).erisim)
        #expect(ortam.yerelKapi == nil, "Tailscale'in kapısı da kapandı")

        await s.surec.kapat()
        #expect(try await uyumdaBekle("kapanış") { s.bitis } == "çıkış kodu 0")
        sozlesmeyeUyar(s)
    }

    /// Kullanıcının gidermesi gereken iki durum: Tailscale onay istiyor, Tailscale kapalı.
    @Test func onayVeKapaliTailscale() async throws {
        let onay = "https://login.tailscale.com/f/serve?node=nOrnek"
        let s = try HamServis(UyumOrtami(gelistirme: false, tmuxlu: false, onayAdresi: onay))
        try s.yolla(.erisim(acik: true))
        let durum = try await s.durum(.onayGerekli)
        #expect(durum.erisim && durum.adres.isEmpty)
        #expect(OnayAdresi.dogrula(durum.serveOnayAdresi)?.absoluteString == onay)

        let k = try HamServis(UyumOrtami(gelistirme: false, tmuxlu: false, calisiyor: false))
        try k.yolla(.erisim(acik: true))
        _ = try await k.durum(.hata)
        #expect(try await k.hata("erisim").contains("Tailscale"))
        try k.yolla(.cihazlariIste)
        #expect(try await k.hata("cihazlariIste").contains("Tailscale"))
        try k.yolla(.kurulumDenetle)
        let giris = try await k.bekle("kapalı Tailscale") {
            if case .kurulum(let m) = $0 { m.first { $0.id == "tailscale-giris" && $0.durum == .eksik } } else { nil }
        }
        #expect(giris.eylem?.tur == .tailscaleAc && giris.zorunlu)

        await s.surec.kapat()
        await k.surec.kapat()
        sozlesmeyeUyar(s)
        sozlesmeyeUyar(k)
    }

    // MARK: Uzak ekran girişi

    /// Parolanın bütün yolu, gerçek servisle: telefonun formu → servisin Mac'e girişi → uygulamanın
    /// Anahtar Zinciri (sahte depo) → sonraki bağlantıda parolasız giriş → geçmeyince ve unutulunca silinme.
    @Test func uzakEkranGirisiAnahtarZincirindenGecer() async throws {
        let ortam = try UyumOrtami(gelistirme: true, tmuxlu: false, sahteEkran: true)
        let durum = UygulamaDurumu()
        let depo = BellekGirisDeposu()
        let servis = ServisYoneticisi(durum: durum, girisDeposu: depo, yoluBul: { ortam.servis })
        func olunca(_ ne: String, _ kosul: () -> Bool) async throws {
            try await uyumdaBekle("\(ne); depo: \(depo.islemler); hata: \(durum.sonHata ?? "yok")") { kosul() ? true : nil }
        }

        servis.baslat()
        try await olunca("açılış") { durum.servisHazir }
        servis.erisimiDegistir(true)
        try await olunca("erişim") { durum.erisim.asama == .acik }
        let telefon = SahteTelefon(kapi: try #require(ortam.yerelKapi), disKapi: ortam.disKapi)
        func kip() async throws -> String { try await telefon.ekranBileti().giris }
        // Uygulamanın "kayıt var/yok" bildirimi servise ayrı bir iletiyle, biraz sonra ulaşır.
        func kipOlunca(_ beklenen: String) async throws {
            let sonAn = ContinuousClock.now + .seconds(60)
            while try await kip() != beklenen {
                guard ContinuousClock.now < sonAn else { throw SahteTelefon.Hata(neden: "bilet \(beklenen) demedi") }
                try await Task.sleep(for: .milliseconds(5))
            }
        }

        // Kayıt yok: bilet "sor" der; yine de kayıtlı girişi isteyen telefon forma yollanır.
        #expect(try await kip() == "sor")
        #expect(try await telefon.ekranaGir(giris: nil) == .kapandi(4460))

        // Yanlış parola saklanmaz.
        let yanlis = EkranGirisi(kullanici: SahteEkran.kullanici, parola: Data("yanlis-parola".utf8))
        #expect(try await telefon.ekranaGir(giris: yanlis) == .kapandi(4461))
        // "Hatırla" kapalıyken doğru parola da saklanmaz.
        #expect(try await telefon.ekranaGir(giris: SahteEkran.giris, hatirla: false) == .acildi)
        #expect(try await kip() == "sor")
        #expect(depo.icerik == nil && !depo.islemler.contains { $0.hasPrefix("yaz") })

        // Doğru parola ve "hatırla": Mac kabul edince uygulama saklar, servis "kayıtlı" der.
        #expect(try await telefon.ekranaGir(giris: SahteEkran.giris) == .acildi)
        try await olunca("saklama") { depo.icerik == SahteEkran.giris && durum.ekranGirisKullanicisi == SahteEkran.kullanici }
        try await kipOlunca("kayitli")

        // Telefon parola yollamadan girer: servis bilgiyi uygulamadan ister.
        let okumaOncesi = depo.islemler.filter { $0 == "oku" }.count
        #expect(try await telefon.ekranaGir(giris: nil) == .acildi)
        #expect(depo.islemler.filter { $0 == "oku" }.count == okumaOncesi + 1)

        // Mac parolası değişti: kayıtlı olan bir kez denenir, geçmez, silinir.
        #expect(depo.yaz(EkranGirisi(kullanici: SahteEkran.kullanici, parola: Data("eski-parola".utf8))))
        #expect(try await telefon.ekranaGir(giris: nil) == .kapandi(4462))
        try await olunca("geçersiz kaydın silinmesi") { depo.icerik == nil && durum.ekranGirisKullanicisi == nil }
        #expect(try await kip() == "sor", "servis uygulamayı beklemeden kaydı kullanmaz kılar")
        #expect(try await telefon.ekranaGir(giris: nil) == .kapandi(4460))

        // Telefondan "Parolayı Unut".
        #expect(try await telefon.ekranaGir(giris: SahteEkran.giris) == .acildi)
        try await olunca("yeniden saklama") { depo.icerik == SahteEkran.giris }
        try await kipOlunca("kayitli")
        #expect(try await telefon.iste("/api/ekran-girisi", [:], yontem: "DELETE").kod == 204)
        #expect(try await kip() == "sor")
        try await olunca("telefondan unutma") { depo.icerik == nil && durum.ekranGirisKullanicisi == nil }
        // Ağda tanınmayan adres unutturamaz.
        #expect(try await telefon.iste("/api/ekran-girisi", [:], kimden: UyumOrtami.yabanciIP, yontem: "DELETE").kod == 403)

        // Mac'te Ayarlar'dan "Unut".
        #expect(try await telefon.ekranaGir(giris: SahteEkran.giris) == .acildi)
        try await olunca("üçüncü saklama") { durum.ekranGirisKullanicisi == SahteEkran.kullanici }
        servis.ekranGirisiniUnut()
        try await olunca("Ayarlar'dan unutma") { depo.icerik == nil && durum.ekranGirisKullanicisi == nil }
        try await kipOlunca("sor")

        await servis.kapat()
    }

    // MARK: Uygulama

    /// Panelin bekleyen işleri gerçek yanıtlarla kapanır: hiçbir istek ekranda asılı kalmaz.
    @Test func uygulamaGercekServisleCalisir() async throws {
        let ortam = try UyumOrtami(gelistirme: true, tmuxlu: true)
        let durum = UygulamaDurumu()
        let servis = ServisYoneticisi(durum: durum, yoluBul: { ortam.servis })
        var acilanlar: [String] = []
        servis.oturumAcildi = { acilanlar.append($0) }
        func olunca(_ ne: String, _ kosul: () -> Bool) async throws {
            try await uyumdaBekle("\(ne); hata: \(durum.sonHata ?? "yok")") { kosul() ? true : nil }
        }

        servis.baslat()
        servis.kurulumSayfasiAcildi()
        servis.panelAcildi()
        try await olunca("açılış") { durum.servisHazir }
        try await olunca("listeler") { durum.cihazListesi.cihazlar != nil && durum.oturumListesi.oturumlar != nil }
        try await olunca("kurulum") { durum.kurulumHazir }
        #expect(durum.cihazListesi.cihazlar?.map(\.id) == ["nLinux", "nTel"], "bu Mac listede durmaz")
        servis.kurulumSayfasiKapandi()

        servis.erisimiDegistir(true)
        try await olunca("erişim") { durum.erisim.asama == .acik && durum.istenenErisim == nil }
        #expect(durum.telefonAdresi?.absoluteString == "https://\(UyumOrtami.dns):\(ortam.disKapi)/")

        if ortam.tmux != nil {
            servis.oturumAc()
            try await olunca("adsız oturum") { acilanlar == ["oturum-1"] && durum.acilanOturum == nil }
            servis.oturumAc(yazilan: "derleme")
            try await olunca("adlı oturum") { acilanlar == ["oturum-1", "derleme"] && durum.acilanOturum == nil }
            #expect(durum.oturumEki == nil)
            servis.oturumuBitir(try #require(durum.oturumListesi.oturumlar?.first { $0.id == "oturum-1" }))
            try await olunca("bitirme") { durum.bitirilenler.isEmpty && durum.oturumListesi.oturumlar?.map(\.id) == ["derleme"] }
        } else {
            #expect(durum.oturumBolumu == .tmuxYok && !durum.oturumAcilabilir)
        }

        let telefon = SahteTelefon(kapi: try #require(ortam.yerelKapi), disKapi: ortam.disKapi)
        let soket = try await telefon.terminaleBaglan(oturum: "derleme")
        try await olunca("bağlantı") { durum.bagliCihazlar.first?.baglantilar.first?.tur == "terminal" }
        #expect(durum.bagliCihazlar.map(\.id) == ["nTel"])
        #expect(durum.menuSimgesi == .bagli(kim: "Örnek Telefon"))
        servis.baglantiyiKes("nTel")
        try await olunca("kesme") { durum.kesilenler.isEmpty && durum.bagliCihazlar.isEmpty }
        try soket.close()

        servis.erisimiDegistir(false)
        try await olunca("kapanma") { durum.erisim.asama == .kapali && durum.istenenErisim == nil }
        #expect(durum.sonHata == nil)
        servis.panelKapandi()
        await servis.kapat()
    }

    // MARK: Sözleşme

    /// Servisin yolladığı her satır, uygulamanın anladığından geri yazılınca aynı çıkmalı. Bir alanın
    /// adı ya da biçimi yalnız bir tarafta değişirse uygulama onu sessizce varsayılana düşürür;
    /// fark burada görülür.
    private func sozlesmeyeUyar(_ s: HamServis) {
        for (ham, ileti) in s.iletiler {
            let beklenen = Self.normal(ham) as NSDictionary, anlasilan = Self.tel(ileti) as NSDictionary
            #expect(beklenen == anlasilan, "servis: \(beklenen)\nuygulama: \(anlasilan)")
        }
    }

    /// Zamanlar saniyeye, işletim sistemi adı uygulamadaki türe çevrilir; gerisi olduğu gibi kalır.
    private static func normal(_ nesne: [String: Any]) -> [String: Any] {
        var yeni: [String: Any] = [:]
        for (ad, deger) in nesne {
            switch (ad, deger) {
            case (_, let ogeler as [[String: Any]]): yeni[ad] = ogeler.map(normal)
            case (_, let ic as [String: Any]): yeni[ad] = normal(ic)
            case ("isletimSistemi", let metin as String): yeni[ad] = "\(CihazTuru(isletimSistemi: metin))"
            case ("sonGorulme", let metin as String), ("olusturma", let metin as String), ("baslangic", let metin as String):
                #expect(metin.hasSuffix("Z"), "\(ad) UTC değil: \(metin)")
                yeni[ad] = GelenIleti.tarih(metin).map(saniye) ?? metin
            default: yeni[ad] = deger
            }
        }
        return yeni
    }

    nonisolated private static func saniye(_ an: Date) -> Int { Int(an.timeIntervalSince1970) }

    /// Uygulamanın anladığı, servisle konuştuğu adlarla. İsteğe bağlı alan boşsa
    /// yazılmaz.
    private static func tel(_ ileti: GelenIleti) -> [String: Any] {
        func nesne(_ alanlar: [String: Any?]) -> [String: Any] { alanlar.compactMapValues { $0 } }
        switch ileti {
        case .durum(let d):
            return nesne([
                "tip": "durum", "erisim": d.erisim, "erisimDurumu": d.bildirilenAsama?.rawValue, "adres": d.adres,
                "serveOnayAdresi": d.serveOnayAdresi, "bagliSayisi": d.bagliSayisi, "surum": d.surum,
            ])
        case .cihazlar(let cihazlar):
            return ["tip": "cihazlar", "cihazlar": cihazlar.map { c in nesne([
                "id": c.id, "ad": c.ad, "dnsAdi": c.dnsAdi, "isletimSistemi": "\(c.tur)", "acik": c.acik,
                "sonGorulme": c.sonGorulme.map(saniye), "buCihaz": c.buCihaz,
            ]) }]
        case .bagliCihazlar(let cihazlar):
            return ["tip": "bagliCihazlar", "cihazlar": cihazlar.map { c in nesne([
                "id": c.id, "ad": c.ad, "isletimSistemi": "\(c.tur)",
                "baglantilar": c.baglantilar.map { nesne(["tur": $0.tur, "baslangic": $0.baslangic.map(saniye)]) },
            ]) }]
        case .kurulum(let maddeler):
            return ["tip": "kurulum", "maddeler": maddeler.map { m in nesne([
                "id": m.id, "baslik": m.baslik, "durum": m.durum.rawValue, "aciklama": m.aciklama, "zorunlu": m.zorunlu,
                "eylem": m.eylem.map { e -> [String: Any] in
                    switch e.tur {
                    case .adres(let adres): ["tur": "adres", "baslik": e.baslik, "adres": adres.absoluteString]
                    case .tailscaleAc: ["tur": "tailscale-ac", "baslik": e.baslik]
                    }
                },
            ]) }]
        // Uyum servisinde ajan yoktur; satırların alanlarını `AjanIletisiTests` sınar.
        case .ajanlar(let macler):
            return ["tip": "ajanlar", "macler": macler.map { ["cihaz": $0.cihaz, "buMac": $0.buMac, "ajanlar": $0.ajanlar.map(\.id)] }]
        case .ajanGosterildi(let cihaz, let id, let burada):
            return ["tip": "ajanGosterildi", "cihaz": cihaz, "id": id, "burada": burada]
        case .oturumlar(let o):
            return nesne(["tip": "oturumlar", "tmux": o.tmux, "tmuxYolu": o.tmuxYolu, "oturumlar": o.oturumlar.map { o in nesne([
                "ad": o.id, "olusturma": o.olusturma.map(saniye), "bagli": o.bagli, "telefonda": o.telefonda,
                "bizim": o.bizim, "pencere": o.pencere,
            ]) }])
        case .oturumAcildi(let ad): return ["tip": "oturumAcildi", "ad": ad]
        case .hata(let mesaj, let istek): return nesne(["tip": "hata", "mesaj": mesaj, "istek": istek])
        case .ekranGirisiIste(let istek): return ["tip": "ekranGirisiIste", "istek": istek]
        case .ekranGirisiSakla(let giris):
            return ["tip": "ekranGirisiSakla", "kullanici": giris.kullanici, "parola": giris.parola.base64EncodedString()]
        case .ekranGirisiSil(let neden): return ["tip": "ekranGirisiSil", "neden": neden.rawValue]
        case .bilinmeyen(let tip): return ["uygulamanın tanımadığı ileti": tip]
        }
    }
}
