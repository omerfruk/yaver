import SwiftUI

/// Kurulum sayfası: Yaver'in ne yaptığı ve bu Mac'te neyin eksik olduğu. İlk açılışta pencere
/// burada açılır.
struct KurulumSayfasi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let bitti: () -> Void
    @Environment(\.accessibilityReduceMotion) private var hareketAz

    private var ilkKez: Bool { !acici.ayarlar.kurulumTamamlandi }

    var body: some View {
        Sayfa(baslik: "Kurulum") {
            baslik
            icerik
        }
        .animation(hareketAz ? nil : .smooth(duration: 0.35), value: durum.kurulumBolumu)
    }

    private var baslik: some View {
        let metin = durum.karsilama(ilkKez: ilkKez)
        return HStack(spacing: 16) {
            Image(nsImage: NSApplication.shared.applicationIconImage)
                .resizable()
                .frame(width: 64, height: 64)
                .overlay(alignment: .bottomTrailing) {
                    if durum.kurulumHazir {
                        Image(systemName: Simge.eklendi.rawValue)
                            .font(.title)
                            .symbolRenderingMode(.palette)
                            .foregroundStyle(.white, Renk.yesil.renk)
                            .transition(hareketAz ? .opacity : .scale(scale: 0.4).combined(with: .opacity))
                    }
                }
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 4) {
                Text(metin.baslik)
                    .font(.title2.weight(.semibold))
                    .contentTransition(.opacity)
                // İki satırlık yer hep ayrılır; cümle değişince liste kaymasın.
                Text(metin.aciklama)
                    .foregroundStyle(Renk.etiket2.renk)
                    .lineLimit(2, reservesSpace: true)
                    .contentTransition(.opacity)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
        }
        .padding(16)
        .cam(.kart)
    }

    @ViewBuilder private var icerik: some View {
        switch durum.kurulumBolumu {
        case .yukleniyor:
            HStack(spacing: 10) {
                ProgressView().controlSize(.small)
                Text(durum.servisHazir ? "Bu Mac denetleniyor…" : "Yaver başlatılıyor…")
                    .foregroundStyle(Renk.etiket2.renk)
            }
            .frame(maxWidth: .infinity, minHeight: 120, maxHeight: .infinity)
            .cam()
        case .liste(let maddeler):
            SayfaGrubu(doldur: true) {
                ForEach(maddeler) { madde in
                    MaddeSatiri(madde: madde) { eylem in Task { await acici.yap(eylem) } }
                }
                Spacer(minLength: 0)
                altSatir
            }
        case .hata(let metin, let yenidenDenenir):
            SayfaGrubu(doldur: true) {
                UyariKutusu(simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: metin.baslik, aciklama: metin.aciklama) {
                    if yenidenDenenir { Button("Yeniden Dene") { servis.baslat() }.controlSize(.small) }
                }
                .environment(\.kutuZemini, false)
            }
        }
    }

    /// Kurulumu bir kez bitirene "Bitti" gösterilmez; sayfa artık yalnızca denetimdir.
    @ViewBuilder private var altSatir: some View {
        if ilkKez || durum.kurulumNotu != nil {
            HStack(spacing: 12) {
                Text(durum.kurulumNotu ?? "")
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
                    .contentTransition(.opacity)
                    .frame(maxWidth: .infinity, alignment: .leading)
                if ilkKez {
                    Button(action: bitti) { Text("Bitti").frame(minWidth: 56) }
                        .buttonStyle(HapBicimi(tur: .dolu))
                        .keyboardShortcut(.defaultAction)
                        .disabled(!durum.kurulumHazir)
                }
            }
            .padding(.horizontal, Olcu.satirKenari)
            .padding(.vertical, 8)
        }
    }
}

private struct MaddeSatiri: View {
    let madde: KurulumMaddesi
    let yap: (KurulumEylemi) -> Void

    var body: some View {
        HStack(spacing: 12) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                Image(systemName: madde.durum.simge.rawValue)
                    .font(.title3)
                    .foregroundStyle(madde.durum.renk)
                    .contentTransition(.symbolEffect(.replace))
                    .frame(width: Olcu.simgeGenisligi)
                    .accessibilityLabel(madde.durum.etiket)
                VStack(alignment: .leading, spacing: 2) {
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        Text(madde.baslik)
                        if !madde.zorunlu, madde.durum != .tamam {
                            Text("İsteğe bağlı")
                                .font(.subheadline)
                                .foregroundStyle(Renk.etiket2.renk)
                                .accessibilityHidden(madde.durum == .istegeBagli)
                        }
                    }
                    if !madde.aciklama.isEmpty {
                        Text(madde.aciklama)
                            .font(.subheadline)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                }
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .accessibilityElement(children: .combine)
            if let eylem = madde.eylem {
                Button(eylem.baslik) { yap(eylem) }
                    .controlSize(.small)
                    .fixedSize()
                    // "Ayarı Aç" birden çok satırda durur.
                    .accessibilityLabel("\(eylem.baslik), \(madde.baslik)")
                    .transition(.opacity)
            }
        }
        .padding(.horizontal, Olcu.satirKenari)
        .padding(.vertical, 6)
        .frame(minHeight: Olcu.cihazSatiri)
    }
}

extension KurulumMaddesi.Durum {
    /// Her durumun biçimi de ayrıdır; renk tek başına bir şey söylemez.
    var simge: Simge {
        switch self {
        case .tamam: .eklendi
        case .eksik: .uyari
        case .istegeBagli: .eksik
        case .bilinmiyor: .bilinmiyor
        }
    }

    var renk: Color {
        switch self {
        case .tamam: Renk.yesil.renk
        case .eksik: Renk.turuncuYazi.renk
        case .istegeBagli, .bilinmiyor: Renk.etiket2.renk
        }
    }

    var etiket: String {
        switch self {
        case .tamam: "Tamam"
        case .eksik: "Eksik"
        case .istegeBagli: "İsteğe bağlı"
        case .bilinmiyor: "Bilinmiyor"
        }
    }
}
