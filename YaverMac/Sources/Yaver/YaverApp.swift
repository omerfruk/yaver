import SwiftUI

@main
struct YaverApp: App {
    @NSApplicationDelegateAdaptor(UygulamaTemsilcisi.self) private var temsilci

    var body: some Scene {
        MenuBarExtra {
            AnaGorunum(
                durum: temsilci.durum, servis: temsilci.servis, acici: temsilci.acici,
                surumDenetimi: temsilci.surumDenetimi, kapatici: temsilci.kapatici,
                pencereAc: { temsilci.anaPencere.goster($0) })
        } label: {
            MenuCubuguSimgesi(durum: temsilci.durum)
        }
        .menuBarExtraStyle(.window)
        .commands {
            // Menü çubuğu uygulamasına sistem bu komutu koymaz; ⌘W pencereleri kapatmazdı.
            CommandGroup(replacing: .newItem) {
                Button("Kapat") { NSApp.keyWindow?.performClose(nil) }.keyboardShortcut("w")
            }
            CommandGroup(replacing: .appSettings) {
                Button("Ayarlar…") { temsilci.anaPencere.goster(.ayarlar) }.keyboardShortcut(.ayarlar)
            }
        }
    }
}

/// Servisin ömrünü uygulamanınkine bağlar. Görünümün `onAppear`'ı kullanılmaz:
/// menü penceresi ilk tıklamaya kadar hiç kurulmaz, servis ise hemen açılmalıdır.
@MainActor
final class UygulamaTemsilcisi: NSObject, NSApplicationDelegate {
    let durum = UygulamaDurumu()
    private(set) lazy var servis = ServisYoneticisi(durum: durum, girisDeposu: AnahtarZinciri())
    let ayarlar = Ayarlar()
    let acilis = AcilistaBaslat()
    let kapatici = PanelKapatici()
    private(set) lazy var acici = CihazAcici(durum: durum, ayarlar: ayarlar, kapatici: kapatici)
    private(set) lazy var anaPencere = AnaPencere(
        durum: durum, servis: servis, acici: acici, acilis: acilis, surumDenetimi: surumDenetimi)
    private(set) lazy var surumDenetimi = SurumDenetimi(ayarlar: ayarlar)
    private lazy var uyanikTutucu = UyanikTutucu(durum: durum, ayarlar: ayarlar)

    func applicationDidFinishLaunching(_ notification: Notification) {
        Kayit.dosya = KayitDosyasi()
        Kayit.uygulama.notice("Yaver açıldı: \(UygulamaSurumu.metin(Bundle.main.infoDictionary), privacy: .public)")
        acici.eskiBetikleriTemizle()
        servis.oturumAcildi = { [acici] ad in Task { await acici.oturumuAc(ad) } }
        servis.ajanGosterildi = { [acici] cihazID in Task { await acici.ajanGosterildi(cihazID) } }
        CihazGorselleri.ortak.izle(.buMac(ad: durum.macAdi)) { [servis] in servis.buMacGorseli = CihazGorseli.png($0) }
        servis.baslat()
        uyanikTutucu.basla()
        surumDenetimi.basla()
        anaPencere.ilkAcilistaGoster()
    }

    /// Dock simgesine ya da Uygulamalar klasöründeki Yaver'e tıklanınca.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        anaPencere.goster()
        return false
    }

    /// Ana pencere kapanınca Yaver menü çubuğunda çalışmayı sürdürür.
    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        Kayit.uygulama.notice("Yaver kapanıyor")
        uyanikTutucu.kapat()
        Task {
            await servis.kapat()
            Kayit.uygulama.notice("Yaver kapandı")
            sender.reply(toApplicationShouldTerminate: true)
        }
        return .terminateLater
    }
}
