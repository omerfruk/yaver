import SwiftUI

/// Menü çubuğu simgesine tıklanınca açılan panel: ana panel ya da onun üstüne kayan alt ekran.
struct AnaGorunum: View {
    /// Panelin ekranın altına değmemesi için bırakılan pay; menü çubuğu dahildir.
    static let ekranPayi: CGFloat = 80

    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let surumDenetimi: SurumDenetimi
    let kapatici: PanelKapatici
    /// Ana pencereyi o sayfada açar.
    let pencereAc: (PencereSayfasi) -> Void
    /// Panelin açıldığı ekrana göre değişir; o bilinene dek en küçük Mac ekranı (800 pt) varsayılır.
    @State private var enCokYukseklik: CGFloat = 800 - Self.ekranPayi
    @Environment(\.accessibilityReduceMotion) private var hareketAz
    @Environment(\.dismiss) private var paneliKapat

    var body: some View {
        PanelYerlesimi(enCok: enCokYukseklik) {
            ZStack(alignment: .top) {
                if durum.oturumlarAcik {
                    OturumlarEkrani(durum: durum, servis: servis, acici: acici)
                        .transition(gecis(.trailing))
                } else {
                    AnaPanel(
                        durum: durum, servis: servis, acici: acici, surumDenetimi: surumDenetimi,
                        pencereAc: ac)
                        .transition(gecis(.leading))
                }
            }
        }
        .frame(width: Olcu.panelGenisligi)
        .fixedSize(horizontal: false, vertical: true)
        .clipped()
        .manzaraZemini()
        .animation(.smooth(duration: 0.3), value: durum.oturumlarAcik)
        .background {
            PanelGozcusu(
                kapatici: kapatici, sistemleKapat: { paneliKapat() },
                acildi: { gozcu in
                    if let ekran = gozcu.window?.screen { enCokYukseklik = ekran.frame.height - Self.ekranPayi }
                    servis.panelAcildi { [weak gozcu] in gozcu?.denetle() ?? false }
                },
                kapandi: servis.panelKapandi)
        }
    }

    /// Panel önce kapanır ki odak pencerede kalsın.
    private func ac(_ sayfa: PencereSayfasi) {
        kapatici.komutVerildi(sayfa == .ayarlar ? .ayarlar : sayfa == .kurulum ? .kurulum : .pencere)
        pencereAc(sayfa)
    }

    private func gecis(_ kenar: Edge) -> AnyTransition {
        hareketAz ? .opacity : .move(edge: kenar).combined(with: .opacity)
    }
}

private struct AnaPanel: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let surumDenetimi: SurumDenetimi
    let pencereAc: (PencereSayfasi) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: Olcu.yuzeyArasi) {
            DurumBolumu(durum: durum, servis: servis, acici: acici, kurulumuDenetle: { pencereAc(.kurulum) })
            if durum.cihazBolumu != .gizli { CihazListesiGorunumu(durum: durum, servis: servis, acici: acici) }
            AjanlarBolumu(durum: durum, servis: servis, acici: acici) { pencereAc(.ajanlar) }
            if durum.oturumBolumu != .gizli {
                OturumlarBolumu(durum: durum, servis: servis, acici: acici) { durum.oturumlarAcik = true }
            }
            // Hata ya da yarım bir iş varken bekler: önce o görülsün, panel de küçük ekrana sığsın.
            if let haber = surumDenetimi.haber, durum.sonHata == nil, durum.oturumEki == nil {
                YeniSurumSatiri(surum: haber.surum, denetim: surumDenetimi)
            }
            AltCubuk(pencereAc: pencereAc)
        }
        .padding(Olcu.panelKenari)
        .animation(.smooth(duration: 0.2), value: durum.bagliCihazlar.map(\.id))
    }
}

/// Panelin komutları: telefondaki alt çubuk gibi yan yana, simge ve altında adı.
private struct AltCubuk: View {
    let pencereAc: (PencereSayfasi) -> Void

    var body: some View {
        HStack(spacing: 4) {
            komut(.pencere, "Yaver’i Aç", tamAdi: "Yaver’i Aç", ipucu: "Ana pencereyi aç") { pencereAc(.cihazlar) }
                .buttonStyle(CubukDugmesiBicimi(dolu: true))
            Group {
                komut(.ayarlar, "Ayarlar", tamAdi: "Ayarlar…", ipucu: "Ayarlar (⌘,)") { pencereAc(.ayarlar) }
                    .keyboardShortcut(.ayarlar)
                komut(.cikis, "Çık", tamAdi: "Yaver’den Çık", ipucu: "Yaver’den çık (⌘Q)") { NSApp.terminate(nil) }
                    .keyboardShortcut("q")
            }
            .buttonStyle(CubukDugmesiBicimi())
        }
        .padding(Olcu.yuzeyPayi)
        .cam()
    }

    private func komut(
        _ simge: Simge, _ ad: String, tamAdi: String, ipucu: String, _ yap: @escaping () -> Void
    ) -> some View {
        Button(action: yap) {
            VStack(spacing: 3) {
                Image(systemName: simge.rawValue)
                    .font(.system(size: 15, weight: .medium))
                    .frame(height: 18)
                Text(ad).font(.subheadline.weight(.medium)).lineLimit(1)
            }
        }
        .help(ipucu)
        .accessibilityLabel(tamAdi)
    }
}

/// Alt ve yan çubuğun bölmesi. Dolu olan panelde asıl komut, ana pencerede açık sayfadır.
struct CubukDugmesiBicimi: ButtonStyle {
    var dolu = false

    func makeBody(configuration: Configuration) -> some View {
        Bolme(configuration: configuration, dolu: dolu)
    }

    private struct Bolme: View {
        let configuration: Configuration
        let dolu: Bool
        @State private var uzerinde = false
        @Environment(\.isEnabled) private var etkin

        var body: some View {
            configuration.label
                .foregroundStyle(!etkin ? AnyShapeStyle(Renk.etiket3.renk) : dolu ? AnyShapeStyle(.white) : AnyShapeStyle(.primary))
                .frame(maxWidth: .infinity, minHeight: 48)
                .background { zemin }
                .contentShape(sekil)
                .onHover { uzerinde = $0 }
                .animation(.smooth(duration: 0.15), value: uzerinde)
        }

        private var sekil: RoundedRectangle { RoundedRectangle(cornerRadius: Olcu.koseSatir, style: .continuous) }

        @ViewBuilder private var zemin: some View {
            if !etkin {
                sekil.fill(Renk.dolgu3.renk)
            } else if dolu {
                sekil.fill(Renk.vurgu.renk)
                    .overlay { sekil.fill(.white.opacity(configuration.isPressed ? 0.2 : uzerinde ? 0.1 : 0)) }
                    .shadow(color: Renk.vurguGolge.renk, radius: 5, y: 3)
            } else {
                sekil.fill(.primary.opacity(configuration.isPressed ? 0.12 : uzerinde ? 0.07 : 0))
            }
        }
    }
}

/// Haberdir, yapılacak iş değil: komutların üstünde tek satır durur, menü çubuğu simgesini değiştirmez.
private struct YeniSurumSatiri: View {
    let surum: Surum
    let denetim: SurumDenetimi

    private var suruyor: Bool { denetim.guncelleme?.suruyor == true }
    private var hata: String? { if case .hata(let mesaj) = denetim.guncelleme { mesaj } else { nil } }

    var body: some View {
        HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 1) {
                Text(suruyor ? denetim.guncellemeMetni : "Yaver \(surum.metin) çıktı")
                    .lineLimit(1)
                if let hata {
                    Text(hata)
                        .font(.subheadline)
                        .foregroundStyle(Renk.etiket2.renk)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Group {
                if suruyor {
                    ProgressView()
                } else {
                    Button("Sonra", action: denetim.sonra)
                    Button(hata == nil ? "Güncelle" : "Yeniden Dene") { Task { await denetim.guncelle() } }
                        .help("İndirir, kurar ve Yaver’i yeniden açar")
                }
            }
            .controlSize(.small)
        }
        .padding(.leading, Olcu.yuzeyPayi + Olcu.satirKenari)
        .padding(.trailing, 10)
        .padding(.vertical, 8)
        .cam()
    }
}

struct KomutSatiri: View {
    let simge: Simge
    let metin: String
    var aciklama: String?
    var sayi: Int?
    var altEkranAcar = false
    @Environment(\.isEnabled) private var etkin

    var body: some View {
        HStack(spacing: 8) {
            SimgeKutusu(simge: simge)
            VStack(alignment: .leading, spacing: 1) {
                Text(metin)
                    .foregroundStyle((etkin ? Renk.etiket : .etiket3).renk)
                if let aciklama {
                    Text(aciklama)
                        .font(.subheadline)
                        .foregroundStyle(Renk.etiket2.renk)
                }
            }
            Spacer(minLength: 0)
            if let sayi {
                Text(sayi, format: .number)
                    .foregroundStyle(Renk.etiket2.renk)
                    .monospacedDigit()
            }
            if altEkranAcar {
                Image(systemName: Simge.ileri.rawValue)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Renk.etiket3.renk)
                    .accessibilityHidden(true)
            }
        }
    }
}
