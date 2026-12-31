import AppKit
import SwiftUI

/// Ayarlar sayfası.
struct AyarlarSayfasi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let acilis: AcilistaBaslat
    let surumDenetimi: SurumDenetimi
    /// Pakette durur; paketsiz çalışan ikilide yoktur.
    var lisanslar = Bundle.main.url(forResource: "UCUNCU-TARAF", withExtension: "md")

    var body: some View {
        Sayfa(baslik: "Ayarlar", hata: durum) {
            // İkisi yan yana ve aynı boydadır; uzun olan öbürünü de uzatır.
            HStack(alignment: .top, spacing: Olcu.pencereKenari) {
                GenelAyarlari(ayarlar: acici.ayarlar, acilis: acilis)
                TerminalAyarlari(ayarlar: acici.ayarlar, acici: acici)
            }
            .fixedSize(horizontal: false, vertical: true)
            UzakEkranGirisi(durum: durum, servis: servis)
            Hakkinda(servisSurumu: durum.erisim.surum, surumDenetimi: surumDenetimi, acici: acici, lisanslar: lisanslar)
        }
    }
}

private struct AyarAnahtari: View {
    let ad: String
    var aciklama: String?
    @Binding var acik: Bool

    var body: some View {
        Toggle(isOn: $acik) { SatirYazisi(ad: ad, aciklama: aciklama) }
            .toggleStyle(.switch)
            .controlSize(.small)
            .padding(.horizontal, Olcu.satirKenari)
            .padding(.vertical, 6)
            .frame(minHeight: Olcu.cihazSatiri)
    }
}

private struct GenelAyarlari: View {
    @Bindable var ayarlar: Ayarlar
    let acilis: AcilistaBaslat

    var body: some View {
        SayfaGrubu(baslik: "Genel", doldur: true) {
            AyarAnahtari(ad: "Açılışta başlat", acik: Binding(get: { acilis.acik }, set: { acilis.degistir($0) }))
            if let sorun = acilis.sorun {
                UyariKutusu(simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: sorun.baslik, aciklama: sorun.aciklama) {
                    Button("Oturum Açma Öğeleri’ni Aç…") { acilis.sistemAyariniAc() }.controlSize(.small)
                }
                .padding(.bottom, 4)
            }
            AyarAnahtari(
                ad: "Uzaktan erişim açıkken Mac’i uyanık tut", aciklama: "Yalnızca prizdeyken etki eder. Ekran yine kapanır.",
                acik: $ayarlar.uyanikTut)
        }
        .onAppear { acilis.yenile() }
        // Kullanıcı izni Sistem Ayarları'nda verip buraya döner.
        .onReceive(NotificationCenter.default.publisher(for: NSApplication.didBecomeActiveNotification)) { _ in
            acilis.yenile()
        }
    }
}

private struct UzakEkranGirisi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi

    var body: some View {
        SayfaGrubu(dipnot: EkranGirisMetni.aciklama(durum.ekranGirisKullanicisi)) {
            SayfaSatiri(ad: "Uzak ekran girişi", aciklama: EkranGirisMetni.durum(durum.ekranGirisKullanicisi)) {
                if durum.ekranGirisKullanicisi != nil {
                    Button("Unut") { servis.ekranGirisiniUnut() }
                        .accessibilityLabel("Uzak ekran girişini unut")
                }
            }
        }
    }
}

private struct TerminalAyarlari: View {
    let ayarlar: Ayarlar
    let acici: CihazAcici

    var body: some View {
        SayfaGrubu(
            baslik: "Terminal uygulaması", dipnot: "Cihazların terminali ve bu Mac’teki oturumlar bu uygulamada açılır.",
            doldur: true
        ) {
            ForEach(TerminalUygulamasi.allCases, id: \.self) { satir($0) }
        }
    }

    private func satir(_ uygulama: TerminalUygulamasi) -> some View {
        let yol = acici.terminalinYolu(uygulama)
        let secili = acici.kullanilanTerminal == uygulama
        return Button { ayarlar.terminalUygulamasi = uygulama } label: {
            HStack(spacing: 10) {
                Image(nsImage: yol.map { NSWorkspace.shared.icon(forFile: $0.path) } ?? NSWorkspace.shared.icon(for: .applicationBundle))
                    .resizable()
                    .frame(width: 28, height: 28)
                    .opacity(yol == nil ? 0.4 : 1)
                    .accessibilityHidden(true)
                Text(uygulama.ad)
                    .foregroundStyle((yol == nil ? Renk.etiket3 : .etiket).renk)
                Spacer(minLength: 0)
                if yol == nil {
                    Text("Kurulu değil").foregroundStyle(Renk.etiket2.renk)
                } else if secili {
                    Image(systemName: Simge.secili.rawValue)
                        .fontWeight(.semibold)
                        .accessibilityHidden(true)
                }
            }
            .frame(minHeight: Olcu.cihazSatiri - 8)
        }
        .buttonStyle(SatirBicimi())
        .disabled(yol == nil)
        .accessibilityAddTraits(secili ? .isSelected : [])
    }
}

private struct Hakkinda: View {
    let servisSurumu: String?
    @Bindable var surumDenetimi: SurumDenetimi
    let acici: CihazAcici
    let lisanslar: URL?
    @State private var kayitSonucu: String?
    @State private var kaydediliyor = false

    var body: some View {
        SayfaGrubu(baslik: "Hakkında", doldur: true) {
            deger("Sürüm", UygulamaSurumu.metin(Bundle.main.infoDictionary))
            if let servisSurumu { deger("Arka plan servisi", servisSurumu) }
            AyarAnahtari(
                ad: "Yeni sürümleri denetle", aciklama: "Günde bir kez GitHub’a sorulur, başka veri gitmez.",
                acik: $surumDenetimi.acik)
            guncelleme
            SayfaSatiri(ad: "Kayıtlar", aciklama: kayitSonucu ?? "Bir sorunu bildirirken bu dosyayı gönder. Cihaz adları ve adresler gizlenir.") {
                Button("Kaydet…") {
                    kaydediliyor = true
                    Task {
                        kayitSonucu = await acici.kayitlariKaydet() ?? kayitSonucu
                        kaydediliyor = false
                    }
                }
                .disabled(kaydediliyor)
                .accessibilityLabel("Kayıtları kaydet")
            }
            if let lisanslar {
                SayfaSatiri(ad: "Üçüncü taraf lisansları") {
                    Button("Göster") { Task { await acici.metniGoster(lisanslar) } }
                        .accessibilityLabel("Üçüncü taraf lisanslarını göster")
                }
            }
        }
    }

    private func deger(_ ad: String, _ deger: String) -> some View {
        SayfaSatiri(ad: ad) {
            Text(deger)
                .foregroundStyle(Renk.etiket2.renk)
                .textSelection(.enabled)
        }
        .accessibilityElement(children: .combine)
    }

    private var guncelleme: some View {
        SayfaSatiri(ad: "Güncelleme", aciklama: surumDenetimi.guncellemeMetni) {
            if surumDenetimi.guncelleme?.suruyor == true {
                ProgressView()
            } else {
                if let sayfa = surumDenetimi.elleIndirme {
                    Button("Sayfasını Aç") { Task { await acici.ac(sayfa.url) } }
                }
                Button(surumDenetimi.guncellemeDugmesi) { Task { await surumDenetimi.guncelle() } }
                    .help("Yeni sürüm varsa indirir, kurar ve Yaver’i yeniden açar")
            }
        }
    }
}

extension SurumDenetimi {
    /// Hakkında'daki "Güncelleme" satırının açıklaması.
    var guncellemeMetni: String {
        switch guncelleme {
        case .denetleniyor: return "Denetleniyor…"
        case .indiriliyor(let yuzde): return "İndiriliyor, %\(yuzde)"
        case .kuruluyor: return "Kuruluyor. Yaver birazdan yeniden açılır."
        case .guncel: return "Güncel, şimdi denetlendi."
        case .yayinYok: return "Henüz yayımlanmış bir sürüm yok."
        case .hata(let mesaj): return mesaj
        case nil: break
        }
        return switch bilgi {
        case .kapali: "Kendiliğinden denetlenmiyor."
        case .gelistirme: "Yayımlanmamış derleme, kendiliğinden denetlenmez."
        case .bilinmiyor: "Henüz denetlenmedi."
        case .guncel: "Güncel."
        case .yeni(let yayin): "\(yayin.surum.metin) çıktı. Kurulunca Yaver yeniden açılır, bağlı telefon birkaç saniye kopar."
        }
    }

    /// Düğme, denetlemekle kalmadığını söyler: yenisi varsa sormadan kurar.
    var guncellemeDugmesi: String {
        if case .hata = guncelleme { return "Yeniden Dene" }
        if case .yeni = bilgi { return "Güncelle" }
        return "Denetle ve Güncelle"
    }
}

enum UygulamaSurumu {
    /// Paketin sürümü. İki paketleme betiği de yazar; yayımlanmamış derlemede 0.0.0'dır.
    static func oku(_ bilgi: [String: Any]?) -> Surum? {
        (bilgi?["YaverSurum"] as? String).flatMap(Surum.init)
    }

    /// "0.3.0-beta.1"; geliştirme paketinde "0.1.0 (1)". Paketsiz çalışan ikilide bilgi yoktur.
    static func metin(_ bilgi: [String: Any]?) -> String {
        if let surum = bilgi?["YaverSurum"] as? String { return surum }
        guard let surum = bilgi?["CFBundleShortVersionString"] as? String else { return "Geliştirme" }
        guard let derleme = bilgi?["CFBundleVersion"] as? String, derleme != surum else { return surum }
        return "\(surum) (\(derleme))"
    }
}
