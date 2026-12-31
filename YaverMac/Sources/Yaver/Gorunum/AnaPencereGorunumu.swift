import SwiftUI

/// Ana pencerenin içeriği: solda sayfa çubuğu, yanında açık sayfa.
struct AnaPencereGorunumu: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let acilis: AcilistaBaslat
    let surumDenetimi: SurumDenetimi
    let gezinme: Gezinme
    @Environment(\.accessibilityReduceMotion) private var hareketAz

    var body: some View {
        HStack(alignment: .top, spacing: 0) {
            YanCubuk(gezinme: gezinme, kurulumEksik: durum.kurulumUyarisi)
                .padding(.top, Olcu.pencereUstu)
                .padding([.leading, .bottom], Olcu.pencereKenari)
            sayfa
                .id(gezinme.sayfa)
                .transition(.opacity)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .manzaraZemini()
        .animation(hareketAz ? nil : .smooth(duration: 0.2), value: gezinme.sayfa)
    }

    @ViewBuilder private var sayfa: some View {
        switch gezinme.sayfa {
        case .cihazlar: CihazlarSayfasi(durum: durum, servis: servis, acici: acici, gezinme: gezinme)
        case .ajanlar: AjanlarSayfasi(durum: durum, servis: servis, acici: acici)
        case .oturumlar: OturumlarSayfasi(durum: durum, servis: servis, acici: acici)
        case .kurulum: KurulumSayfasi(durum: durum, servis: servis, acici: acici) { gezinme.sayfa = .cihazlar }
        case .ayarlar: AyarlarSayfasi(durum: durum, servis: servis, acici: acici, acilis: acilis, surumDenetimi: surumDenetimi)
        }
    }
}

private struct YanCubuk: View {
    let gezinme: Gezinme
    let kurulumEksik: Bool

    var body: some View {
        VStack(spacing: 4) {
            ForEach(Array(PencereSayfasi.allCases.enumerated()), id: \.element) { sira, sayfa in
                Button { gezinme.sayfa = sayfa } label: {
                    VStack(spacing: 3) {
                        Image(systemName: sayfa.simge.rawValue)
                            .font(.system(size: 16, weight: .medium))
                            .frame(height: 20)
                            .overlay(alignment: .topTrailing) {
                                if sayfa == .kurulum, kurulumEksik, sayfa != gezinme.sayfa {
                                    DurumIsareti(tur: .dikkat).offset(x: 9, y: -4)
                                }
                            }
                        Text(sayfa.baslik).font(.subheadline.weight(.medium)).lineLimit(1)
                    }
                }
                .buttonStyle(CubukDugmesiBicimi(dolu: sayfa == gezinme.sayfa))
                .keyboardShortcut(KeyEquivalent(Character("\(sira + 1)")))
                .help("\(sayfa.baslik) (⌘\(sira + 1))")
                .accessibilityLabel(sayfa == .kurulum && kurulumEksik ? "Kurulum, tamamlanmadı" : sayfa.baslik)
                .accessibilityAddTraits(sayfa == gezinme.sayfa ? .isSelected : [])
            }
        }
        .padding(Olcu.yuzeyPayi)
        .frame(width: Olcu.yanCubuk)
        .frame(maxHeight: .infinity, alignment: .top)
        .cam()
        .accessibilityElement(children: .contain)
        .accessibilityLabel("Sayfalar")
    }
}

/// Bir sayfanın iskeleti: göğün üstünde büyük başlık, altında cam yüzeyler. Sayfa pencerenin
/// kenarlarına kadar uzanır; sığmayınca bütün olarak kayar.
struct Sayfa<Icerik: View>: View {
    let baslik: String
    /// Başka sayfada başlayan işin hatası da burada görünsün.
    var hata: UygulamaDurumu?
    @ViewBuilder let icerik: Icerik

    var body: some View {
        GeometryReader { alan in
            ScrollView {
                VStack(alignment: .leading, spacing: Olcu.pencereKenari) {
                    Text(baslik)
                        .font(.system(size: 26, weight: .bold))
                        .lineLimit(1)
                        .frame(height: Olcu.sayfaBasligi)
                        .accessibilityAddTraits(.isHeader)
                    if let hata, hata.sonHata != nil {
                        HataSeridi(durum: hata)
                            .environment(\.kutuZemini, false)
                            .padding(.horizontal, Olcu.yuzeyPayi)
                            .cam()
                    }
                    icerik
                }
                // Uzayan yüzeyler (`doldur`) kalan yeri paylaşır.
                .frame(
                    maxWidth: .infinity, minHeight: max(0, alan.size.height - 2 * Olcu.pencereKenari), alignment: .topLeading)
                .padding(Olcu.pencereKenari)
            }
            .scrollBounceBehavior(.basedOnSize)
        }
    }
}

/// Sayfadaki bir grup: cam yüzey, isteğe bağlı başlık ve altında dip not.
struct SayfaGrubu<Icerik: View>: View {
    var baslik: String?
    var dipnot: String?
    /// Yüzey, yanındakiyle aynı boya ya da pencerenin altına kadar uzar; içindekiler üstte durur.
    var doldur = false
    @ViewBuilder let icerik: Icerik

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let baslik { BolumBasligi(metin: baslik) }
            icerik
            if let dipnot {
                Text(dipnot)
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
                    .fixedSize(horizontal: false, vertical: true)
                    .padding(.horizontal, Olcu.satirKenari)
                    .padding(.vertical, 6)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: doldur ? .infinity : nil, alignment: .topLeading)
        .padding(Olcu.yuzeyPayi)
        .cam()
    }
}

/// Solda ad ve açıklaması, sağda değeri ya da düğmesi.
struct SayfaSatiri<Son: View>: View {
    let ad: String
    var aciklama: String?
    @ViewBuilder let son: Son

    var body: some View {
        HStack(spacing: 10) {
            SatirYazisi(ad: ad, aciklama: aciklama)
            son.controlSize(.small)
        }
        .padding(.horizontal, Olcu.satirKenari)
        .padding(.vertical, 6)
        .frame(minHeight: Olcu.cihazSatiri)
    }
}

struct SatirYazisi: View {
    let ad: String
    var aciklama: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(ad)
            if let aciklama {
                Text(aciklama)
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

struct OturumlarSayfasi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        Sayfa(baslik: "Oturumlar", hata: durum) {
            if durum.oturumBolumu == .gizli {
                SayfaGrubu(doldur: true) { SayfaSatiri(ad: "Yaver başlayınca burada görünürler.") { EmptyView() } }
            } else {
                let acik = durum.acikTerminaller
                OturumlarBolumu(durum: durum, servis: servis, acici: acici, tamSayfa: true, doldur: acik.isEmpty) {}
                ForEach(acik) { mac in
                    AcikTerminalGrubu(mac: mac, doldur: mac.id == acik.last?.id, durum: durum, servis: servis, acici: acici)
                }
            }
        }
    }
}

/// Bir Mac'te açık duran terminaller: son hareket edenler, gerisi düğmenin arkasında.
private struct AcikTerminalGrubu: View {
    static let ondeki = 5

    let mac: AcikTerminaller
    let doldur: Bool
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    @State private var hepsi = false

    var body: some View {
        // Tek satırı gizleyen düğme, gizlediği kadar yer tutar.
        let gorunen = hepsi || mac.satirlar.count <= Self.ondeki + 1 ? mac.satirlar : Array(mac.satirlar.prefix(Self.ondeki))
        SayfaGrubu(baslik: mac.buradaMi ? "Bu Mac’te açık terminaller" : mac.macAdi, doldur: doldur) {
            AjanSatirlari(satirlar: gorunen, macYaz: false, durumYaz: false, durum: durum, servis: servis, acici: acici)
            if gorunen.count < mac.satirlar.count {
                Button { hepsi = true } label: { KomutSatiri(simge: .liste, metin: "\(mac.satirlar.count - gorunen.count) Tane Daha") }
                    .buttonStyle(SatirBicimi())
            }
        }
    }
}
