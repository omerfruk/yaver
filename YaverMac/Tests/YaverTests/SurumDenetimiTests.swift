import Foundation
import Testing
@testable import Yaver

/// Elle ilerletilen saat. Bekleyenler, süreleri dolunca uyanır.
final class IleriAlinanSaat: Saat, @unchecked Sendable {
    private let kilit = NSLock()
    private var an = Date(timeIntervalSince1970: 1_800_000_000)
    private var bekleyenler: [(an: Date, devam: CheckedContinuation<Void, Never>)] = []

    var simdi: Date { kilit.withLock { an } }
    var bekleyenVar: Bool { kilit.withLock { !bekleyenler.isEmpty } }

    func bekle(_ sure: Duration) async throws {
        await withCheckedContinuation { devam in
            kilit.withLock { bekleyenler.append((an + TimeInterval(sure.components.seconds), devam)) }
        }
        try Task.checkCancellation()
    }

    func ilerlet(_ saniye: TimeInterval) {
        let uyananlar = kilit.withLock {
            an += saniye
            let dolan = bekleyenler.filter { $0.an <= an }
            bekleyenler.removeAll { $0.an <= an }
            return dolan
        }
        for uyanan in uyananlar { uyanan.devam.resume() }
    }
}

final class SahteSurumKaynagi: SurumKaynagi, @unchecked Sendable {
    private let kilit = NSLock()
    private var yanit: SurumYaniti
    private var gelenler: [String?] = []

    init(_ yanit: SurumYaniti = .yayinYok) { self.yanit = yanit }

    /// Her soruyla gelen `ETag`.
    var sorular: [String?] { kilit.withLock { gelenler } }
    func ver(_ yeni: SurumYaniti) { kilit.withLock { yanit = yeni } }

    func sor(surum: Surum, etiket: String?, hemen: Bool) async -> SurumYaniti {
        kilit.withLock {
            gelenler.append(etiket)
            return yanit
        }
    }

    static func yayin(_ surum: String, etiket: String? = nil, paketli: Bool = true) -> SurumYaniti {
        let paket = SurumPaketi(
            adres: "https://github.com/omerfruk/yaver/releases/download/v\(surum)/Yaver-\(surum).dmg", boy: 1000,
            ozet: "sha256:" + String(repeating: "a", count: 64), etiketAdi: "v\(surum)", surum: Surum(surum)!)!
        return .yayin(
            Yayin(
                surum: Surum(surum)!, adres: SurumAdresi("https://github.com/omerfruk/yaver/releases/tag/v\(surum)")!,
                paket: paketli ? paket : nil), etiket: etiket)
    }
}

/// Hiçbir şey indirmez, uygulamayı kapatmaz. `asamalar` bitince `hata` verilir; `bekle` açıkken
/// akış `birak` çağrılana dek sürer.
final class SahteKurucu: GuncellemeKurucu, @unchecked Sendable {
    private let kilit = NSLock()
    private let hata: GuncellemeHatasi?
    private let bekle: Bool
    private var devam: AsyncThrowingStream<GuncellemeAsamasi, any Error>.Continuation?
    private var isler: [String] = []

    init(hata: GuncellemeHatasi? = nil, bekle: Bool = false) {
        self.hata = hata
        self.bekle = bekle
    }

    var yapilanlar: [String] { kilit.withLock { isler } }

    func kur(_ paket: SurumPaketi, surum: Surum) -> AsyncThrowingStream<GuncellemeAsamasi, any Error> {
        AsyncThrowingStream { akis in
            kilit.withLock {
                isler.append("kur \(surum.metin)")
                devam = akis
            }
            akis.yield(.indiriliyor(40))
            if !bekle { birak() }
        }
    }

    func birak() { kilit.withLock { devam }?.finish(throwing: hata) }

    @MainActor func yenidenAc() { kilit.withLock { isler.append("yeniden aç") } }
}

extension SurumDenetimi {
    /// Görünümler için: ağa çıkmaz, son yayını önceden bilir.
    static func ornek(
        _ son: String?, simdiki: String? = "0.2.0", ayarlar: Ayarlar, kaynak: SahteSurumKaynagi = SahteSurumKaynagi(), kurucu: SahteKurucu = SahteKurucu()
    ) -> SurumDenetimi {
        if let son, case .yayin(let yayin, let etiket) = SahteSurumKaynagi.yayin(son) {
            ayarlar.sonYayin = KayitliYayin(yayin: yayin, etiket: etiket)
        }
        return SurumDenetimi(
            ayarlar: ayarlar, surum: simdiki.flatMap(Surum.init), kaynak: kaynak, kurucu: kurucu, saat: IleriAlinanSaat())
    }
}

@MainActor
struct SurumDenetimiTests {
    private let depo = BellekDeposu()
    private let saat = IleriAlinanSaat()
    private let kaynak = SahteSurumKaynagi()
    private let gun: TimeInterval = 24 * 3600

    private func denetim(_ surum: String? = "0.2.0", kurucu: SahteKurucu = SahteKurucu()) -> SurumDenetimi {
        SurumDenetimi(ayarlar: Ayarlar(depo: depo), surum: surum.flatMap(Surum.init), kaynak: kaynak, kurucu: kurucu, saat: saat)
    }

    // MARK: Elle güncelleme

    /// Kullanıcı istediyse günün denetimi, kapalı anahtar ve yayımlanmamış derleme engel değildir.
    @Test(arguments: ["0.2.0", "0.0.0-g1a2b3c4", nil])
    func isteninceHemenSorulurVeKurulur(surum: String?) async {
        depo.set(false, forKey: "yeniSurumleriDenetle")
        depo.set(saat.simdi, forKey: "sonSurumDenetimi")
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0", etiket: "\"a\""))
        let kurucu = SahteKurucu()
        let denetim = denetim(surum, kurucu: kurucu)
        #expect(denetim.guncellemeDugmesi == "Denetle ve Güncelle")
        await denetim.guncelle()
        #expect(kaynak.sorular == [nil], "ETag yollanırsa paketin adresi gelmez")
        #expect(kurucu.yapilanlar == ["kur 0.3.0", "yeniden aç"])
    }

    @Test(arguments: [("0.3.0", GuncellemeDurumu.guncel), ("0.4.0-beta.1", .guncel), ("0.3.0+5.g1a2b3c4", .guncel)])
    func yenisiYoksaKurulmaz(surum: String, sonuc: GuncellemeDurumu) async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let kurucu = SahteKurucu()
        let denetim = denetim(surum, kurucu: kurucu)
        await denetim.guncelle()
        #expect(denetim.guncelleme == sonuc)
        #expect(kurucu.yapilanlar.isEmpty)
        await denetim.denetle()
        #expect(kaynak.sorular.count == 1, "elle denetim günün denetimi yerine geçer")
    }

    @Test func surerkenIkinciIsBaslamaz() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let kurucu = SahteKurucu(bekle: true)
        let denetim = denetim(kurucu: kurucu)
        let ilk = Task { await denetim.guncelle() }
        for _ in 0..<500 where denetim.guncelleme != .indiriliyor(40) { try? await Task.sleep(for: .milliseconds(1)) }
        #expect(denetim.guncellemeMetni == "İndiriliyor, %40")
        await denetim.guncelle()
        saat.ilerlet(2 * gun)
        await denetim.denetle()
        #expect(kaynak.sorular.count == 1)
        kurucu.birak()
        await ilk.value
        #expect(kurucu.yapilanlar == ["kur 0.3.0", "yeniden aç"])
    }

    /// Kurulamazsa çalışan sürüm açık kalır, nedeni yazar ve elle indirme yolu görünür.
    @Test func kurulamazsaNedeniYazar() async {
        let kurucu = SahteKurucu(hata: GuncellemeHatasi(mesaj: "İnen dosya GitHub’dakiyle aynı değil."))
        let denetim = denetim(kurucu: kurucu)
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        await denetim.guncelle()
        #expect(kurucu.yapilanlar == ["kur 0.3.0"])
        #expect(denetim.guncellemeMetni == "İnen dosya GitHub’dakiyle aynı değil.")
        #expect(denetim.guncellemeDugmesi == "Yeniden Dene")
        #expect(denetim.elleIndirme?.url.lastPathComponent == "v0.3.0")

        kaynak.ver(SahteSurumKaynagi.yayin("0.3.1", paketli: false))
        await denetim.guncelle()
        #expect(kurucu.yapilanlar.count == 1, "paketi olmayan yayın kurulmaz")
        #expect(denetim.elleIndirme?.url.lastPathComponent == "v0.3.1")

        kaynak.ver(.basarisiz(neden: "HTTP 403"))
        await denetim.guncelle()
        #expect(denetim.guncellemeMetni.hasPrefix("GitHub’a ulaşılamadı."))
        kaynak.ver(.yayinYok)
        await denetim.guncelle()
        #expect(denetim.guncelleme == .yayinYok)
        #expect(denetim.elleIndirme == nil)
        // Eski sonuç ertesi günün denetimini örtmez.
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        saat.ilerlet(gun)
        await denetim.denetle()
        #expect(denetim.guncelleme == nil)
        #expect(denetim.guncellemeDugmesi == "Güncelle")
    }

    // MARK: Ne zaman sorulur

    @Test func gundeEnCokBirKezSorulur() async {
        let ilk = denetim()
        await ilk.denetle()
        await ilk.denetle()
        #expect(kaynak.sorular.count == 1)
        saat.ilerlet(gun - 60)
        await ilk.denetle()
        // Yeniden açılan uygulama da son isteğin zamanını bilir.
        await denetim().denetle()
        #expect(kaynak.sorular.count == 1, "23 sa 59 dk")
        saat.ilerlet(60)
        await denetim().denetle()
        #expect(kaynak.sorular.count == 2, "24 saat")
        await ilk.denetle()
        #expect(kaynak.sorular.count == 2)
    }

    /// Uygulama açık kaldıkça süre kendiliğinden dolar.
    @Test func acikKaldikcaHerGunSorulur() async {
        let denetim = denetim()
        denetim.basla()
        denetim.basla()
        await uyusun()
        #expect(kaynak.sorular.isEmpty, "açılışta hemen sorulmaz")
        saat.ilerlet(60)
        await uyusun()
        #expect(kaynak.sorular.count == 1)
        for _ in 0..<23 {
            saat.ilerlet(3600)
            await uyusun()
        }
        #expect(kaynak.sorular.count == 1)
        saat.ilerlet(3600)
        await uyusun()
        #expect(kaynak.sorular.count == 2)
        for _ in 0..<48 {
            saat.ilerlet(3600)
            await uyusun()
        }
        #expect(kaynak.sorular.count == 4)
    }

    @Test func kapaliykenHicSorulmaz() async {
        depo.set(false, forKey: "yeniSurumleriDenetle")
        let denetim = denetim()
        #expect(!denetim.acik)
        denetim.basla()
        await uyusun()
        for _ in 0..<50 {
            saat.ilerlet(3600)
            await uyusun()
        }
        await denetim.denetle()
        #expect(kaynak.sorular.isEmpty)
        #expect(denetim.bilgi == .kapali)

        // Açılınca bir saat beklenmez; kapatıp açmak da ikinci bir istek doğurmaz.
        denetim.acik = true
        await uyusun()
        #expect(kaynak.sorular.count == 1)
        denetim.acik = false
        denetim.acik = true
        await uyusun()
        #expect(kaynak.sorular.count == 1)
        #expect(depo.object(forKey: "yeniSurumleriDenetle") as? Bool == true)
    }

    @Test(arguments: ["0.0.0-g1a2b3c4", "0.0.0-gelistirme", "gelistirme", nil])
    func gelistirmeDerlemesiSormaz(surum: String?) async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let denetim = denetim(surum)
        denetim.basla()
        await uyusun()
        saat.ilerlet(3 * gun)
        await uyusun()
        await denetim.denetle()
        #expect(kaynak.sorular.isEmpty)
        #expect(denetim.bilgi == .gelistirme)
        #expect(denetim.haber == nil)
    }

    /// Yanıtsız kalan istek de günün isteğidir; hata gösterilmez, eldeki bilgi silinmez.
    @Test func basarisizDenetimYarinaKalir() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let denetim = denetim()
        await denetim.denetle()
        let once = denetim.bilgi
        kaynak.ver(.basarisiz(neden: "HTTP 403"))
        saat.ilerlet(gun)
        await denetim.denetle()
        saat.ilerlet(gun - 1)
        await denetim.denetle()
        #expect(kaynak.sorular.count == 2)
        #expect(denetim.bilgi == once)
        saat.ilerlet(1)
        await denetim.denetle()
        #expect(kaynak.sorular.count == 3)
    }

    @Test func geriAlinanSaatDenetimiDurdurmaz() async {
        saat.ilerlet(400 * gun)
        await denetim().denetle()
        saat.ilerlet(-400 * gun)
        await denetim().denetle()
        #expect(kaynak.sorular.count == 2)
        // Küçük düzeltme ikinci istek sayılmaz.
        saat.ilerlet(-5)
        await denetim().denetle()
        #expect(kaynak.sorular.count == 2)
    }

    // MARK: Ne bildirilir

    @Test(arguments: [
        ("0.2.0", "0.3.0", true), ("0.2.0", "0.10.0", true), ("0.3.0-beta.1", "0.3.0", true), ("0.3.0", "0.3.0", false),
        ("0.10.0", "0.9.0", false), ("0.3.0+5.g1a2b3c4", "0.3.0", false), ("0.4.0-beta.1", "0.3.0", false),
    ])
    func yalnizcaDahaYeniBildirilir(simdiki: String, son: String, yeni: Bool) async {
        kaynak.ver(SahteSurumKaynagi.yayin(son))
        let denetim = denetim(simdiki)
        #expect(denetim.bilgi == .bilinmiyor)
        await denetim.denetle()
        #expect(denetim.haber?.surum.metin == (yeni ? son : nil))
        #expect((denetim.bilgi == .guncel) == !yeni)
    }

    @Test func etiketSaklanirVeDegismeyenYayinDurur() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0", etiket: "\"a\""))
        await denetim().denetle()
        kaynak.ver(.degismedi)
        saat.ilerlet(gun)
        let sonraki = denetim()
        #expect(sonraki.haber?.surum.metin == "0.3.0", "yeniden açılınca ağ beklenmez")
        await sonraki.denetle()
        #expect(kaynak.sorular == [nil, "\"a\""])
        #expect(sonraki.haber?.surum.metin == "0.3.0")

        // Etiketsiz yanıt eskisini de unutturur.
        kaynak.ver(SahteSurumKaynagi.yayin("0.4.0"))
        saat.ilerlet(gun)
        await sonraki.denetle()
        saat.ilerlet(gun)
        await sonraki.denetle()
        #expect(kaynak.sorular == [nil, "\"a\"", "\"a\"", nil])
        #expect(sonraki.haber?.surum.metin == "0.4.0")
    }

    @Test func geriCekilenYayinArtikBildirilmez() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0", etiket: "\"a\""))
        let denetim = denetim()
        await denetim.denetle()
        kaynak.ver(.yayinYok)
        saat.ilerlet(gun)
        await denetim.denetle()
        #expect(denetim.haber == nil)
        #expect(denetim.bilgi == .bilinmiyor)
        #expect(depo.object(forKey: "sonYayin") == nil)
    }

    @Test func guncellenenUygulamadaHaberKalkar() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        await denetim().denetle()
        let yeni = denetim("0.3.0")
        #expect(yeni.haber == nil)
        #expect(yeni.bilgi == .guncel)
    }

    @Test func sonraYalnizcaOSurumuGizler() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let denetim = denetim()
        await denetim.denetle()
        denetim.sonra()
        #expect(denetim.haber == nil)
        #expect(self.denetim().haber == nil, "yeniden açılınca da gizli")
        guard case .yeni = denetim.bilgi else {
            Issue.record("Hakkında yine de söylemeli: \(denetim.bilgi)")
            return
        }
        // Gösterilen bir haber yokken basılan "Sonra" bir şey gizlemez.
        denetim.sonra()
        saat.ilerlet(gun)
        await denetim.denetle()
        #expect(denetim.haber == nil)
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.1"))
        saat.ilerlet(gun)
        await denetim.denetle()
        #expect(denetim.haber?.surum.metin == "0.3.1")
    }

    @Test func kapatincaHaberDeKalkar() async {
        kaynak.ver(SahteSurumKaynagi.yayin("0.3.0"))
        let denetim = denetim()
        await denetim.denetle()
        denetim.acik = false
        #expect(denetim.haber == nil)
    }

    /// Ayar dosyasındaki adres de tarayıcıya denetlenmeden verilmez. Adlar elle yazılıdır:
    /// yayımlanan ad değişirse kullanıcının seçimi kaybolur.
    @Test func depodakiYayinYenidenDenetlenir() {
        let adres = "https://github.com/omerfruk/yaver/releases/tag/v0.3.0"
        depo.set(["surum": "0.3.0", "adres": adres], forKey: "sonYayin")
        #expect(denetim().haber?.adres.url.absoluteString == adres)
        depo.set("0.3.0", forKey: "gizlenenSurum")
        #expect(denetim().haber == nil)
        depo.set("0.2.9", forKey: "gizlenenSurum")
        for bozuk in [["surum": "0.3.0", "adres": "https://ornek.test/"], ["surum": "yeni", "adres": adres], ["surum": "0.3.0"], [:]] {
            depo.set(bozuk, forKey: "sonYayin")
            #expect(denetim().haber == nil)
            #expect(denetim().bilgi == .bilinmiyor)
        }
        depo.set("dün", forKey: "sonSurumDenetimi")
        #expect(Ayarlar(depo: depo).sonSurumDenetimi == nil)
    }

    @Test func surumPakettenOkunur() {
        #expect(UygulamaSurumu.oku(["YaverSurum": "0.3.0-beta.1", "CFBundleShortVersionString": "0.3.0"]) == Surum("0.3.0-beta.1"))
        #expect(UygulamaSurumu.oku(["CFBundleShortVersionString": "0.1.0"]) == nil, "geliştirme paketi")
        #expect(UygulamaSurumu.oku(nil) == nil)
        #expect(UygulamaSurumu.metin(["YaverSurum": "0.3.0-beta.1", "CFBundleShortVersionString": "0.3.0"]) == "0.3.0-beta.1")
    }

    /// Uyanan döngü isteğini bitirip yeniden beklemeye geçsin.
    private func uyusun() async {
        for _ in 0..<20 { await Task.yield() }
        for _ in 0..<200 where !saat.bekleyenVar { try? await Task.sleep(for: .milliseconds(1)) }
        for _ in 0..<20 { await Task.yield() }
    }
}
