import Foundation
import Testing
@testable import Yaver

@MainActor
struct CihazAciciTests {
    private let durum = UygulamaDurumu(macAdi: "Örnek Mac")
    private let depo = BellekDeposu()

    private func acici(_ sistem: SahteSistem, kullanici: String = "ornek") -> CihazAcici {
        CihazAcici(durum: durum, sistem: sistem, ayarlar: Ayarlar(depo: depo), macKullanicisi: kullanici)
    }

    private func cihaz(_ tur: CihazTuru, dnsAdi: String = "ornek.tail1234.ts.net", acik: Bool = true) -> TailnetCihazi {
        TailnetCihazi(id: "c1", ad: "ornek", dnsAdi: dnsAdi, tur: tur, acik: acik)
    }

    private func betik(_ kullanici: String) throws -> String {
        TerminalBetigi.icerik(
            kullanici: try #require(KullaniciAdi(kullanici)), makine: try #require(AnaMakineAdi("ornek.tail1234.ts.net")))
    }

    private var uyari: CihazUyarisi? {
        if case .uyari("c1", let uyari) = durum.cihazEki { uyari } else { nil }
    }

    // MARK: Ekran ve uzak masaüstü

    @Test func ekranVncAdresiyleAcilir() async {
        let sistem = SahteSistem()
        await acici(sistem).yap(.ekran, cihaz(.mac))
        #expect(sistem.isler == [ekran("ornek@")])
        #expect(durum.cihazEki == nil)

        sistem.acilir = false
        await acici(sistem).yap(.ekran, cihaz(.mac))
        #expect(uyari?.baslik == "Ekran Paylaşma açılamadı")
    }

    private func ekran(_ hesap: String) -> SahteSistem.Is {
        .adres("vnc://\(hesap)ornek.tail1234.ts.net?quality=adaptive&numVirtualDisplays=0")
    }

    /// Kaydı olmayan adla açılırsa Ekran Paylaşma parolayı bildiği hâlde sorar.
    @Test func ekranParolasiKayitliHesaplaAcilir() async {
        let sistem = SahteSistem()
        sistem.hesaplar = ["ornek.tail1234.ts.net": ["yeni", "eski"], "baska.tail1234.ts.net": ["yabanci"]]
        await acici(sistem).yap(.ekran, cihaz(.mac))
        // Cihaz için yazılan adın da kaydı varsa o seçilir; yoksa kayıtlı olan öne geçer.
        acici(sistem).kullaniciAdiniKaydet("eski", cihaz(.mac))
        await acici(sistem).yap(.ekran, cihaz(.mac))
        acici(sistem).kullaniciAdiniKaydet("kayitsiz", cihaz(.mac))
        await acici(sistem).yap(.ekran, cihaz(.mac))
        // Hiç kayıt yoksa yazılan ad: Ekran Paylaşma parolayı bir kez sorar ve saklar.
        sistem.hesaplar = [:]
        await acici(sistem).yap(.ekran, cihaz(.mac))
        #expect(sistem.isler == [ekran("yeni@"), ekran("eski@"), ekran("yeni@"), ekran("kayitsiz@")])
    }

    /// Hesap adı Anahtar Zinciri'nden ya da ayar dosyasından gelir; adrese denetlenmeden girmez.
    @Test(arguments: ["Örnek Ad", "a:b", "a@baska.ts.net", "a/b", "a?x=1", ""])
    func kotuHesapAdiEkranAdresineGirmez(ad: String) async {
        let sistem = SahteSistem()
        sistem.hesaplar = ["ornek.tail1234.ts.net": [ad]]
        await acici(sistem).yap(.ekran, cihaz(.mac))
        await acici(sistem, kullanici: ad).yap(.ekran, cihaz(.mac))
        #expect(sistem.isler == [ekran("ornek@"), ekran("")])
    }

    @Test func uzakMasaustuRdpAdresiyleAcilir() async {
        let sistem = SahteSistem(acilabilenler: ["rdp"])
        await acici(sistem).yap(.uzakMasaustu, cihaz(.windows))
        #expect(sistem.isler == [.adres("rdp://full%20address=s:ornek.tail1234.ts.net")])
        #expect(durum.cihazEki == nil)
    }

    @Test func windowsAppYoksaAppStoreGosterilir() async throws {
        let sistem = SahteSistem()
        let acici = acici(sistem)
        await acici.yap(.uzakMasaustu, cihaz(.windows))
        #expect(sistem.isler.isEmpty)
        #expect(uyari?.baslik == "Windows App gerekiyor")
        await acici.ac(try #require(uyari?.dugme?.adres))
        #expect(sistem.isler == [.adres("https://apps.apple.com/app/windows-app/id1295203466")])
    }

    /// Tailscale'den geçmez: adresi olmayan iPhone'da da çalışır.
    @Test func iphoneYansitmaKuruluysaAcilir() async {
        let sistem = SahteSistem(kurulular: ["com.apple.ScreenContinuity"])
        let acici = acici(sistem)
        let telefon = cihaz(.iOS, dnsAdi: "")
        #expect(acici.eylemler(telefon) == [.yansitma])
        await acici.yap(.yansitma, telefon)
        #expect(sistem.isler == [.adres("file:///Applications/com.apple.ScreenContinuity.app/")] || sistem.isler == [.adres("file:///Applications/com.apple.ScreenContinuity.app")])
        #expect(durum.cihazEki == nil)
        sistem.acilir = false
        await acici.yap(.yansitma, telefon)
        #expect(uyari?.baslik == "iPhone Yansıtma açılamadı")
    }

    @Test func iphoneYansitmaYoksaSunulmaz() async {
        let sistem = SahteSistem()
        let acici = acici(sistem)
        #expect(acici.eylemler(cihaz(.iOS)).isEmpty)
        await acici.yap(.yansitma, cihaz(.iOS))
        #expect(sistem.isler.isEmpty && durum.cihazEki == nil)
    }

    // MARK: Terminal

    @Test func terminalBetigiSeciliUygulamaylaAcilir() async throws {
        let sistem = SahteSistem(kurulular: ["com.apple.Terminal", "com.googlecode.iterm2"])
        let acici = acici(sistem)
        await acici.yap(.terminal, cihaz(.linux))
        depo.set("iterm", forKey: "terminalUygulamasi")
        await acici.yap(.terminal, cihaz(.mac))
        depo.set("tanınmayan", forKey: "terminalUygulamasi")
        await acici.yap(.terminal, cihaz(.mac))
        // `iterm` seçiliyken silinirse Terminal'e düşülür.
        depo.set("iterm", forKey: "terminalUygulamasi")
        sistem.kurulular = ["com.apple.Terminal"]
        await acici.yap(.terminal, cihaz(.mac))

        let icerik = try betik("ornek")
        #expect(sistem.isler == ["com.apple.Terminal", "com.googlecode.iterm2", "com.apple.Terminal", "com.apple.Terminal"]
            .map { .betik(icerik: icerik, uygulama: $0) })
        #expect(durum.cihazEki == nil)
    }

    @Test(arguments: ["", "ornek", "-oProxyCommand=x.b", "a b.c", "a.b;id", "$(id).b", "a.b\nid", "şükrü.ts.net"])
    func kotuAdresleHicbirSeyAcilmaz(dnsAdi: String) async {
        let sistem = SahteSistem(acilabilenler: ["vnc", "rdp"])
        for (tur, eylem) in [(CihazTuru.mac, CihazEylemi.terminal), (.mac, .ekran), (.windows, .uzakMasaustu)] {
            durum.cihazEki = nil
            await acici(sistem).yap(eylem, cihaz(tur, dnsAdi: dnsAdi))
            #expect(uyari?.baslik == "“ornek” için geçerli bir adres yok")
        }
        #expect(sistem.isler.isEmpty)
        #expect(sistem.yazilanlar.isEmpty)
    }

    /// Kayıtlı ad da ayar dosyasından bozulmuş gelebilir; her açılışta yeniden denetlenir.
    @Test(arguments: ["-oProxyCommand=x", "a b", "Örnek", "a;id", ""])
    func kotuKullaniciAdiylaDosyaYazilmaz(ad: String) async {
        let sistem = SahteSistem()
        await acici(sistem, kullanici: ad).yap(.terminal, cihaz(.mac))
        depo.set(["c1": ad], forKey: "cihazKullaniciAdlari")
        await acici(sistem).yap(.terminal, cihaz(.mac))
        #expect(sistem.yazilanlar.isEmpty)
        #expect(sistem.isler.isEmpty)
        guard case .kullaniciAdi("c1", hata: .some) = durum.cihazEki else {
            Issue.record("kullanıcı adı sorulmadı: \(String(describing: durum.cihazEki))")
            return
        }
    }

    @Test func terminalAcilamazsaNedeniYazar() async {
        let sistem = SahteSistem()
        sistem.yazilir = false
        await acici(sistem).yap(.terminal, cihaz(.mac))
        #expect(uyari?.aciklama?.contains("Diskte yer") == true)
        #expect(sistem.isler.isEmpty)

        sistem.yazilir = true
        sistem.acilir = false
        await acici(sistem).yap(.terminal, cihaz(.mac))
        #expect(uyari == CihazUyarisi(baslik: "Terminal açılamadı", aciklama: "Yeniden dene."))

        sistem.kurulular = []
        await acici(sistem).yap(.terminal, cihaz(.mac))
        #expect(uyari?.baslik == "Terminal uygulaması bulunamadı")
    }

    @Test func kapaliCihazaVeOlmayanEylemeDokunulmaz() async {
        let sistem = SahteSistem(acilabilenler: ["vnc", "rdp"])
        await acici(sistem).yap(.ekran, cihaz(.mac, acik: false))
        await acici(sistem).yap(.ekran, cihaz(.linux))
        await acici(sistem).yap(.terminal, cihaz(.iOS))
        #expect(sistem.isler.isEmpty)
        #expect(durum.cihazEki == nil)
    }

    // MARK: Kullanıcı adı

    @Test func kullaniciAdiCihazaGoreSaklanir() async throws {
        let sistem = SahteSistem()
        let ilk = acici(sistem)
        #expect(ilk.kullaniciAdi(cihaz(.mac)) == "ornek")
        durum.cihazEki = .kullaniciAdi(cihazID: "c1", hata: nil)
        ilk.kullaniciAdiniKaydet(" baska.ad ", cihaz(.mac))
        #expect(durum.cihazEki == nil)

        // Uygulama yeniden açılmış gibi: aynı depo, yeni nesne.
        let sonraki = acici(sistem)
        #expect(sonraki.kullaniciAdi(cihaz(.mac)) == "baska.ad")
        #expect(sonraki.kullaniciAdi(TailnetCihazi(id: "c2", ad: "öbür")) == "ornek")
        await sonraki.yap(.terminal, cihaz(.mac))
        #expect(sistem.yazilanlar == [try betik("baska.ad")])

        sonraki.kullaniciAdiniKaydet("", cihaz(.mac))
        #expect(sonraki.kullaniciAdi(cihaz(.mac)) == "ornek")
    }

    @Test(arguments: ["-oProxyCommand=x", "a b", "a@b", "Örnek", "a;id"])
    func gecersizKullaniciAdiSaklanmaz(ad: String) {
        let acici = acici(SahteSistem())
        acici.kullaniciAdiniKaydet("eski", cihaz(.mac))
        acici.kullaniciAdiniKaydet(ad, cihaz(.mac))
        #expect(acici.kullaniciAdi(cihaz(.mac)) == "eski")
        guard case .kullaniciAdi("c1", hata: .some) = durum.cihazEki else {
            Issue.record("alan kapandı")
            return
        }
    }

    // MARK: Tailscale ve onay

    @Test(arguments: [
        (["io.tailscale.ipn.macsys"], "file:///Applications/io.tailscale.ipn.macsys.app"),
        (["io.tailscale.ipn.macos"], "file:///Applications/io.tailscale.ipn.macos.app"),
        ([], "https://tailscale.com/download"),
    ] as [(Set<String>, String)])
    func tailscaleAcilirYaDaIndirilir(kurulular: Set<String>, beklenen: String) async throws {
        let sistem = SahteSistem(kurulular: kurulular)
        #expect(acici(sistem).tailscaleKurulu == !kurulular.isEmpty)
        await acici(sistem).tailscaleiAc()
        guard case .adres(let adres) = try #require(sistem.isler.first) else { return }
        #expect(adres.hasPrefix(beklenen))
        #expect(sistem.isler.count == 1)
    }

    @Test func onaySayfasiAcilincaBeklenir() async throws {
        let adres = try #require(URL(string: "https://login.tailscale.com/f/serve"))
        let sistem = SahteSistem()
        sistem.acilir = false
        await acici(sistem).onaySayfasiniAc(adres)
        #expect(!durum.onayBekleniyor)
        sistem.acilir = true
        await acici(sistem).onaySayfasiniAc(adres)
        #expect(durum.onayBekleniyor)
    }

    @Test func eskiBetiklerIstenenZamandaTemizlenir() {
        let sistem = SahteSistem()
        acici(sistem).eskiBetikleriTemizle()
        #expect(sistem.temizlik == 1)
    }
}
