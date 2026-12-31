import SwiftUI

/// Bu Mac'teki tmux oturumları. Ana panelde yalnızca cihaz listesi kaydığı için burada birkaç
/// oturum durur; çoksa hepsi alt ekrandadır.
struct OturumlarBolumu: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    /// Oturumların kendi sayfası: hepsi görünür, sayfanın başlığı zaten vardır.
    var tamSayfa = false
    /// Ana pencerede yüzey, yanındakiyle aynı boya ve pencerenin altına kadar uzar.
    var doldur = false
    let tumunuAc: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if !tamSayfa { BolumBasligi(metin: "Oturumlar") }
            switch durum.oturumBolumu {
            case .gizli:
                EmptyView()
            case .yukleniyor:
                YeniOturumSatiri(durum: durum, servis: servis)
            case .tmuxYok:
                YeniOturumSatiri(durum: durum, servis: servis)
                TmuxYokKutusu().padding(.top, 4)
            case .hata(let metin):
                UyariKutusu(simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: metin.baslik, aciklama: metin.aciklama) { EmptyView() }
                    .padding(.vertical, 4)
                YeniOturumSatiri(durum: durum, servis: servis)
            case .liste(let oturumlar):
                let gorunenler = tamSayfa ? oturumlar : Self.gorunenler(oturumlar, dar: dar, adYaziliyor: adYaziliyor)
                OturumUyarisi(durum: durum)
                OturumSatirlari(oturumlar: gorunenler, durum: durum, servis: servis, acici: acici, genis: tamSayfa)
                if gorunenler.count < oturumlar.count {
                    Button(action: tumunuAc) {
                        KomutSatiri(simge: .liste, metin: "Tüm Oturumlar", sayi: oturumlar.count, altEkranAcar: true)
                    }
                    .buttonStyle(SatirBicimi())
                }
                YeniOturumSatiri(durum: durum, servis: servis)
            }
        }
        .frame(maxHeight: doldur ? .infinity : nil, alignment: .top)
        .padding(Olcu.yuzeyPayi)
        .cam()
        .animation(.smooth(duration: 0.2), value: durum.oturumEki)
    }

    /// Üstteki bölümler uzamışken buradakiler azalır; yoksa panel küçük ekrana sığmaz.
    private var dar: Bool { durum.sonHata != nil || durum.bagliCihazlar.count > 2 }

    private var adYaziliyor: Bool {
        if case .adVer = durum.oturumEki { true } else { false }
    }

    static func gorunenler(_ oturumlar: [Oturum], dar: Bool = false, adYaziliyor: Bool = false) -> [Oturum] {
        if dar { return Array(oturumlar.prefix(adYaziliyor ? 0 : 2)) }
        // Bir fazlası da sığdırılır: tek oturumu gizleyen satır, gizlediği kadar yer tutar.
        return oturumlar.count > 4 ? Array(oturumlar.prefix(3)) : oturumlar
    }
}

/// Bütün oturumların alt ekranı.
struct OturumlarEkrani: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    private var oturumlar: [Oturum] {
        if case .liste(let oturumlar) = durum.oturumBolumu { oturumlar } else { [] }
    }

    private var gosterilen: String? {
        switch durum.oturumEki {
        case .bitirmeOnayi(let ad), .yeniAd(let ad, _): ad.metin
        default: nil
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            AltEkranBasligi(metin: "Oturumlar", ipucu: "Geri dön") { durum.oturumlarAcik = false }
                .padding(.bottom, Olcu.yuzeyArasi)
            VStack(alignment: .leading, spacing: 0) {
                HataSeridi(durum: durum).padding(.bottom, 4)
                OturumUyarisi(durum: durum)
                if oturumlar.isEmpty {
                    Text("Açık oturum yok.")
                        .foregroundStyle(Renk.etiket2.renk)
                        .padding(.horizontal, Olcu.satirKenari)
                        .frame(minHeight: 32)
                } else {
                    KayanListe(gosterilen: gosterilen) {
                        OturumSatirlari(oturumlar: oturumlar, durum: durum, servis: servis, acici: acici)
                    }
                }
                YeniOturumSatiri(durum: durum, servis: servis)
            }
            .padding(Olcu.yuzeyPayi)
            .cam()
        }
        .padding(Olcu.panelKenari)
        .animation(.smooth(duration: 0.2), value: durum.oturumEki)
    }
}

private struct OturumUyarisi: View {
    let durum: UygulamaDurumu

    var body: some View {
        if case .uyari(let uyari) = durum.oturumEki {
            UyariKutusu(
                simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: uyari.baslik, aciklama: uyari.aciklama,
                kapat: { durum.oturumEki = nil }
            ) { EmptyView() }
            .padding(.vertical, 4)
            .transition(.opacity)
        }
    }
}

private struct OturumSatirlari: View {
    let oturumlar: [Oturum]
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    var genis = false

    var body: some View {
        // Panel açık kaldıkça "12 dk" ilerlesin.
        TimelineView(.everyMinute) { an in
            VStack(alignment: .leading, spacing: 0) {
                ForEach(oturumlar) { oturum in
                    Group {
                        if durum.oturumEki == .bitirmeOnayi(oturum.ad) {
                            OnayKutusu(
                                soru: "“\(oturum.id)” bitirilsin mi?",
                                sonuc: "Oturumda çalışan işler durur. Bu geri alınamaz.", eylem: "Bitir",
                                vazgec: { durum.oturumEki = nil }, onayla: { servis.oturumuBitir(oturum) })
                        } else if case .yeniAd(oturum.ad, let hata) = durum.oturumEki {
                            MetinKutusu(
                                baslik: "“\(oturum.id)” için yeni ad", aciklama: "Telefonda bu adla görünür. Oturumda çalışan işler sürer.", hata: hata,
                                etiket: "Oturumun yeni adı", ornek: "derleme", metin: oturum.id, eylem: "Değiştir",
                                suruyor: durum.adlandirilan != nil, vazgec: { durum.oturumEki = nil },
                                onayla: { servis.oturumuAdlandir(oturum, yazilan: $0) })
                        } else {
                            OturumSatiri(
                                oturum: oturum, simdi: an.date, bitiriliyor: durum.bitirilenler[oturum.ad] != nil, genis: genis,
                                ac: { Task { await acici.oturumuAc(oturum.id) } },
                                adVer: { durum.oturumEki = .yeniAd(oturum.ad, hata: nil) },
                                bitirmeyiSor: { durum.oturumEki = .bitirmeOnayi(oturum.ad) })
                        }
                    }
                    .transition(.opacity)
                    .id(oturum.id)
                }
            }
        }
        .animation(.smooth(duration: 0.3), value: oturumlar.map(\.id))
    }
}

private struct OturumSatiri: View {
    let oturum: Oturum
    let simdi: Date
    let bitiriliyor: Bool
    /// Panelde satır dardır; "Ad Ver…" orada yalnızca sağ tık menüsündedir.
    let genis: Bool
    let ac: () -> Void
    let adVer: () -> Void
    let bitirmeyiSor: () -> Void

    var body: some View {
        Button(action: ac) {
            HStack(spacing: 8) {
                SimgeKutusu(simge: .terminal)
                VStack(alignment: .leading, spacing: 1) {
                    Text(oturum.id)
                        .truncationMode(.middle)
                    HStack(spacing: 4) {
                        if oturum.bagli > 0, !bitiriliyor { DurumIsareti(tur: .acik) }
                        Text(bitiriliyor ? "Bitiriliyor…" : oturum.ayrinti(simdi: simdi))
                            .font(.subheadline)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                }
                .lineLimit(1)
                Spacer(minLength: 0)
                // Üstteki düğmenin yeri: yazı onun altına girmesin.
                if oturum.bizim { sag.hidden() }
            }
            .frame(minHeight: Olcu.cihazSatiri - 8)
        }
        .buttonStyle(SatirBicimi())
        .disabled(bitiriliyor)
        .help(oturum.tamami(simdi: simdi))
        .accessibilityHint("Terminalde açar")
        // Satırın düğmesinin içine konan ikinci bir düğme basılamaz.
        .overlay(alignment: .trailing) {
            if oturum.bizim { sag.padding(.trailing, Olcu.satirKenari).accessibilitySortPriority(-1) }
        }
        // VoiceOver önce oturumu, sonra düğmesini okusun.
        .accessibilityElement(children: .contain)
        // Kalabalık panelde yalnızca cihaz listesi daralır, bu satırlar ezilmez.
        .fixedSize(horizontal: false, vertical: true)
        .contextMenu {
            Button("Terminalde Aç", action: ac)
            if oturum.bizim {
                Divider()
                Button("Ad Ver…", action: adVer)
                Button("Bitir…", role: .destructive, action: bitirmeyiSor)
            }
        }
    }

    @ViewBuilder private var sag: some View {
        if bitiriliyor {
            ProgressView().controlSize(.small)
        } else {
            HStack(spacing: 8) {
                if genis {
                    Button("Ad Ver…", action: adVer)
                        .help("Oturumun adını değiştir")
                        .accessibilityLabel("\(oturum.id), ad ver")
                }
                Button("Bitir", action: bitirmeyiSor)
                    .help("Oturumu ve içindeki işleri kapat")
                    .accessibilityLabel("\(oturum.id), bitir")
            }
            .controlSize(.small)
            .fixedSize()
        }
    }
}

/// Tek tıkla adsız oturum açar; ad vermek isteyen sağdaki düğmeyi kullanır.
private struct YeniOturumSatiri: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi

    private var aciliyor: Bool { durum.acilanOturum != nil }

    private var aciklama: String? {
        guard case .liste(let oturumlar) = durum.oturumBolumu, oturumlar.isEmpty, !aciliyor else { return nil }
        return "Mac’te başlat, telefondan sürdür."
    }

    @ViewBuilder private var sag: some View {
        if aciliyor {
            ProgressView().controlSize(.small)
        } else {
            Button("Ad Ver…") { durum.oturumEki = .adVer(hata: nil) }
                .controlSize(.small)
                .fixedSize()
                .disabled(!durum.oturumAcilabilir)
                .help("Oturumu kendi verdiğin adla aç")
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button { servis.oturumAc() } label: {
                HStack(spacing: 8) {
                    KomutSatiri(simge: .ekle, metin: aciliyor ? "Oturum açılıyor…" : "Yeni Oturum", aciklama: aciklama)
                    // Üstteki düğmenin yeri: dar yüzeyde açıklama onun altına girmesin, alt satıra insin.
                    sag.hidden()
                }
                .fixedSize(horizontal: false, vertical: true)
            }
            .buttonStyle(SatirBicimi())
            .disabled(!durum.oturumAcilabilir)
            .overlay(alignment: .trailing) {
                sag
                    .padding(.trailing, Olcu.satirKenari)
                    .accessibilitySortPriority(-1)
            }
            .accessibilityElement(children: .contain)
            if case .adVer(let hata) = durum.oturumEki {
                MetinKutusu(
                    baslik: "Oturumun adı", aciklama: "Telefonda bu adla görünür. Boşsa ad kendiliğinden verilir.",
                    hata: hata, etiket: "Oturum adı", ornek: "derleme", eylem: "Aç", suruyor: aciliyor,
                    vazgec: { durum.oturumEki = nil }, onayla: servis.oturumAc(yazilan:))
                .transition(.opacity)
            }
        }
    }
}

/// İsteğe bağlı bir eksik: uyarı rengi taşımaz.
private struct TmuxYokKutusu: View {
    private static let komut = "brew install tmux"

    var body: some View {
        UyariKutusu(
            simge: .eksik, renk: Renk.etiket2.renk, baslik: "tmux kurulu değil",
            aciklama: "Telefondan kaldığın yerden devam etmek için gerekir."
        ) {
            HStack(spacing: 8) {
                Text(Self.komut)
                    .font(.subheadline.monospaced())
                    .textSelection(.enabled)
                KopyalaDugmesi(metin: Self.komut, etiket: "Kurulum komutunu kopyala")
            }
        }
    }
}
