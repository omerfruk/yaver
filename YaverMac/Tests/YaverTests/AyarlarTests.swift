import Foundation
import ServiceManagement
import Testing
@testable import Yaver

@MainActor
struct AyarlarTests {
    private let depo = BellekDeposu()

    @Test func varsayilanlar() {
        let ayarlar = Ayarlar(depo: depo)
        #expect(ayarlar.terminalUygulamasi == .terminal)
        #expect(!ayarlar.uyanikTut)
    }

    /// Yayımlanan anahtar adı değişirse kullanıcının seçimi kaybolur; adlar bu yüzden burada
    /// elle yazılıdır.
    @Test func secimlerYenidenAcilincaDurur() {
        let ilk = Ayarlar(depo: depo)
        ilk.terminalUygulamasi = .iterm
        ilk.uyanikTut = true
        #expect(depo.string(forKey: "terminalUygulamasi") == "iterm")
        #expect(depo.object(forKey: "uzaktanErisimdeUyanikTut") as? Bool == true)

        let sonraki = Ayarlar(depo: depo)
        #expect(sonraki.terminalUygulamasi == .iterm)
        #expect(sonraki.uyanikTut)
        sonraki.uyanikTut = false
        #expect(!Ayarlar(depo: depo).uyanikTut)
    }

    @Test func bozukDegerVarsayilanaDoner() {
        depo.set("yarinki", forKey: "terminalUygulamasi")
        depo.set("evet", forKey: "uzaktanErisimdeUyanikTut")
        #expect(Ayarlar(depo: depo).terminalUygulamasi == .terminal)
        #expect(!Ayarlar(depo: depo).uyanikTut)
    }

    @Test func kuruluOlmayanTerminalKullanilmaz() {
        let sistem = SahteSistem(kurulular: ["com.apple.Terminal", "com.googlecode.iterm2"])
        let ayarlar = Ayarlar(depo: depo)
        ayarlar.terminalUygulamasi = .iterm
        let acici = CihazAcici(durum: UygulamaDurumu(), sistem: sistem, ayarlar: ayarlar)
        #expect(acici.kullanilanTerminal == .iterm)
        #expect(acici.kurulu(.iterm))
        sistem.kurulular = ["com.apple.Terminal"]
        #expect(acici.kullanilanTerminal == .terminal)
        #expect(!acici.kurulu(.iterm))
        // Seçim silinmez: uygulama yeniden kurulunca geri döner.
        #expect(ayarlar.terminalUygulamasi == .iterm)
    }

    @Test func surumMetni() {
        #expect(UygulamaSurumu.metin(["CFBundleShortVersionString": "0.1.0", "CFBundleVersion": "7"]) == "0.1.0 (7)")
        #expect(UygulamaSurumu.metin(["CFBundleShortVersionString": "0.1.0", "CFBundleVersion": "0.1.0"]) == "0.1.0")
        #expect(UygulamaSurumu.metin(["CFBundleShortVersionString": "0.1.0"]) == "0.1.0")
        #expect(UygulamaSurumu.metin(nil) == "Geliştirme")
    }
}

@MainActor
struct UyanikTutucuTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let ayarlar = Ayarlar(depo: BellekDeposu())
    private let al = "al Yaver: uzaktan erisim acik"

    private func erisim(_ asama: ErisimAsamasi) async {
        durum.isle(.durum(ErisimDurumu(erisim: asama != .kapali, asama: asama)))
        await islensin()
    }

    private func ayar(_ acik: Bool) async {
        ayarlar.uyanikTut = acik
        await islensin()
    }

    /// İzleme değişikliği bir sonraki turda işler.
    private func islensin() async { for _ in 0..<5 { await Task.yield() } }

    @Test func kararTablosu() {
        for ayar in [true, false] {
            for asama in [ErisimAsamasi.kapali, .hazirlaniyor, .acik, .onayGerekli, .hata, .bilinmeyen] {
                for prizde in [true, false] {
                    #expect(
                        UyanikTutucu.tutulmali(ayar: ayar, asama: asama, prizde: prizde) == (ayar && asama == .acik && prizde),
                        "\(ayar) \(asama) \(prizde)")
                }
            }
        }
    }

    @Test func beyanAdiPmsetteOkunur() {
        #expect(UyanikTutucu.beyanAdi.utf8.allSatisfy { $0 < 128 })
        #expect(UyanikTutucu.beyanAdi.hasPrefix("Yaver"))
    }

    /// Her koşul tek başına bozulup düzelir; her geçişte tam bir kez alınır ya da bırakılır.
    @Test func gecislerdeBirKezAlinirVeBirakilir() async {
        let guc = SahteGuc()
        let tutucu = UyanikTutucu(durum: durum, ayarlar: ayarlar, guc: guc)
        await erisim(.acik)
        tutucu.basla()
        #expect(guc.isler.isEmpty, "ayar varsayılan olarak kapalı")
        await ayar(true)
        #expect(guc.isler == [al])
        await erisim(.acik)
        durum.isle(.durum(ErisimDurumu(erisim: true, asama: .acik, bagliSayisi: 2)))
        await islensin()
        #expect(guc.isler == [al], "aynı koşulda yeniden alınmaz")

        await erisim(.kapali)
        #expect(guc.isler == [al, "bırak"])
        await erisim(.hazirlaniyor)
        #expect(guc.isler.count == 2)
        await erisim(.acik)
        #expect(guc.isler.count == 3)

        guc.prizde = false
        #expect(guc.isler == [al, "bırak", al, "bırak"], "pile geçince beklenmez")
        guc.prizde = false
        guc.prizde = true
        guc.prizde = true
        #expect(guc.isler.count == 5)

        await ayar(false)
        #expect(guc.isler == [al, "bırak", al, "bırak", al, "bırak"])
        #expect(guc.tutulan.isEmpty)
    }

    @Test func servisKapanincaBirakilir() async {
        let guc = SahteGuc()
        ayarlar.uyanikTut = true
        let tutucu = UyanikTutucu(durum: durum, ayarlar: ayarlar, guc: guc)
        await erisim(.acik)
        tutucu.basla()
        #expect(guc.tutulan.count == 1, "açılışta koşullar zaten sağlanmış olabilir")
        durum.servisKapandi()
        await islensin()
        #expect(guc.tutulan.isEmpty)
        await erisim(.acik)
        #expect(guc.tutulan.count == 1)
        // Servis kapandığı an, durumu henüz silinmemiş olsa da tutulmaz.
        durum.servis = .yenidenBaslatiliyor(deneme: 1, enCok: 5)
        await islensin()
        #expect(guc.tutulan.isEmpty)
    }

    @Test func cikistaBirakilirVeYenidenAlinmaz() async {
        let guc = SahteGuc()
        ayarlar.uyanikTut = true
        let tutucu = UyanikTutucu(durum: durum, ayarlar: ayarlar, guc: guc)
        await erisim(.acik)
        tutucu.basla()
        tutucu.kapat()
        #expect(guc.isler == [al, "bırak"])
        // Servis kapanırken gelen iletiler yeni beyan aldırmaz.
        await erisim(.kapali)
        await erisim(.acik)
        guc.prizde = false
        guc.prizde = true
        tutucu.kapat()
        #expect(guc.isler == [al, "bırak"])
    }

    @Test func alinamayanBeyanSonrakiDegisiklikteYenidenDenenir() async {
        let guc = SahteGuc()
        guc.beyanVerir = false
        ayarlar.uyanikTut = true
        let tutucu = UyanikTutucu(durum: durum, ayarlar: ayarlar, guc: guc)
        await erisim(.acik)
        tutucu.basla()
        await erisim(.kapali)
        #expect(guc.isler.isEmpty, "alınmayan bırakılmaz")
        guc.beyanVerir = true
        await erisim(.acik)
        #expect(guc.isler == [al])
    }
}

@MainActor
struct AcilistaBaslatTests {
    private func hata(_ kod: Int, alan: String = "SMAppServiceErrorDomain") -> NSError { NSError(domain: alan, code: kod) }

    @Test(arguments: [
        (SMAppService.Status.enabled, GirisOgesiDurumu.acik), (.notRegistered, .kapali), (.notFound, .kapali),
        (.requiresApproval, .onayGerekli),
    ])
    func sistemDurumuEslenir(sistem: SMAppService.Status, beklenen: GirisOgesiDurumu) {
        #expect(GirisOgesiDurumu(sistem) == beklenen)
    }

    @Test func hataAlaniSistemdekiyleAyni() {
        if #available(macOS 15, *) { #expect(AcilistaBaslat.hataAlani == SMAppServiceErrorDomain) }
    }

    @Test func anahtarSistemiIzler() {
        let oge = SahteGirisOgesi()
        let acilis = AcilistaBaslat(oge: oge)
        #expect(!acilis.acik)
        acilis.degistir(true)
        #expect(acilis.acik)
        #expect(acilis.sorun == nil)
        acilis.degistir(false)
        #expect(!acilis.acik)
        #expect(oge.isler == ["kaydet", "kaldır"])

        // Kullanıcı aynı ayarı Sistem Ayarları'ndan değiştirdi.
        oge.durum = .acik
        acilis.yenile()
        #expect(acilis.acik)
        #expect(oge.isler.count == 2, "okumak kaydetmez")
        #expect(AcilistaBaslat(oge: SahteGirisOgesi(.acik)).acik)
    }

    @Test func onayGerekirkenAnahtarKapaliNedeniYazili() {
        let oge = SahteGirisOgesi()
        oge.sonraki = .onayGerekli
        let acilis = AcilistaBaslat(oge: oge)
        acilis.degistir(true)
        #expect(!acilis.acik)
        #expect(acilis.sorun?.baslik == "Sistem Ayarları’nda izin gerekiyor")
        acilis.sistemAyariniAc()
        #expect(oge.isler == ["kaydet", "ayar"])
        oge.durum = .acik
        acilis.yenile()
        #expect(acilis.acik)
        #expect(acilis.sorun == nil)
    }

    @Test func basarisizKayitAnahtariGeriAlirVeNedeniniSoyler() {
        let oge = SahteGirisOgesi()
        oge.hata = hata(2)
        let acilis = AcilistaBaslat(oge: oge)
        acilis.degistir(true)
        #expect(!acilis.acik)
        #expect(acilis.sorun?.baslik == "Açılışta başlatma ayarlanamadı")
        // Durum değişmeden yapılan yenileme nedeni silmez.
        acilis.yenile()
        #expect(acilis.sorun != nil)
        oge.hata = nil
        acilis.degistir(true)
        #expect(acilis.sorun == nil)

        // Sistem hata vermeden de kaydetmeyebilir.
        let sessiz = SahteGirisOgesi()
        sessiz.sonraki = .kapali
        let ikinci = AcilistaBaslat(oge: sessiz)
        ikinci.degistir(true)
        #expect(ikinci.sorun != nil)
    }

    @Test func zatenKayitliysaHataSayilmaz() {
        let oge = SahteGirisOgesi()
        oge.sonraki = .acik
        oge.hata = hata(kSMErrorAlreadyRegistered)
        let acilis = AcilistaBaslat(oge: oge)
        acilis.degistir(true)
        #expect(acilis.acik)
        #expect(acilis.sorun == nil)
    }

    @Test(arguments: [
        (kSMErrorLaunchDeniedByUser, true, true, "Oturum Açma Öğeleri’nde Yaver’i aç."),
        (kSMErrorLaunchDeniedByUser, true, false, "Oturum Açma Öğeleri’nde Yaver’i aç."),
        (kSMErrorInternalFailure, true, false, "Yaver’i Uygulamalar klasörüne taşıyıp yeniden dene."),
        (kSMErrorInvalidSignature, true, true, "Uygulamanın imzası geçersiz; Yaver’i yeniden kur."),
        (kSMErrorInternalFailure, true, true, "Yeniden dene; olmazsa Yaver’i Oturum Açma Öğeleri’ne ekle."),
        (kSMErrorInternalFailure, false, true, "Oturum Açma Öğeleri’nden Yaver’i kaldır."),
    ])
    func hataMetinleri(kod: Int, istenen: Bool, uygulamalarda: Bool, aciklama: String) {
        let metin = AcilistaBaslat.hataMetni(hata(kod), istenen: istenen, uygulamalarKlasorunde: uygulamalarda)
        #expect(metin.aciklama == aciklama)
        #expect(!metin.baslik.isEmpty)
    }

    /// Başka bir alanın aynı sayısı izin sorunu sanılmaz.
    @Test func yabanciHataAlani() {
        let metin = AcilistaBaslat.hataMetni(hata(11, alan: NSPOSIXErrorDomain), istenen: true, uygulamalarKlasorunde: true)
        #expect(metin.baslik == "Açılışta başlatma ayarlanamadı")
    }
}
