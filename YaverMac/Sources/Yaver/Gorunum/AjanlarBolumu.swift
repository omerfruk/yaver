import SwiftUI

/// Paneldeki ajanlar: en önemlileri, gerisi ana penceredeki sayfada. Ajan yoksa bölüm de yoktur.
struct AjanlarBolumu: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let tumunuAc: () -> Void

    var body: some View {
        let hepsi = durum.ajanlar
        if !hepsi.isEmpty {
            let gorunenler = Self.gorunenler(hepsi, dar: dar)
            VStack(alignment: .leading, spacing: 0) {
                // Tek kalan "Tüm Ajanlar" satırı bölümün adını zaten söyler; başlığa küçük ekranda yer yoktur.
                if !gorunenler.isEmpty { BolumBasligi(metin: "Ajanlar") }
                AjanSatirlari(satirlar: gorunenler, durum: durum, servis: servis, acici: acici)
                if gorunenler.count < hepsi.count {
                    Button(action: tumunuAc) {
                        KomutSatiri(simge: .liste, metin: "Tüm Ajanlar", sayi: hepsi.count, altEkranAcar: true)
                    }
                    .buttonStyle(SatirBicimi())
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(Olcu.yuzeyPayi)
            .cam()
        }
    }

    /// Üstteki bölümler uzamışken panel küçük ekrana sığmaz. Bir kartın altında o Mac'in ajanları
    /// açıkken de aynı satırlar burada yinelenmez.
    private var dar: Bool {
        if case .ajanlar = durum.cihazEki { return true }
        return durum.sonHata != nil || durum.bagliCihazlar.count > 2
    }

    /// Darken yalnızca "Tüm Ajanlar" kalır.
    static func gorunenler(_ satirlar: [AjanSatiri], dar: Bool = false) -> [AjanSatiri] {
        if dar { return [] }
        // Bir fazlası da sığdırılır: tek ajanı gizleyen satır, gizlediği kadar yer tutar.
        return satirlar.count > 3 ? Array(satirlar.prefix(2)) : satirlar
    }
}

struct AjanSatirlari: View {
    let satirlar: [AjanSatiri]
    /// Hangi Mac'te olduğu yazılsın mı; o Mac'in kendi kartının altında gereksizdir.
    var macYaz = true
    /// Duruma göre gruplu listede durum başlıktadır.
    var durumYaz = true
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        // Liste açık kaldıkça "12 dk" ilerlesin.
        TimelineView(.everyMinute) { an in
            VStack(alignment: .leading, spacing: 0) {
                ForEach(satirlar) { satir in
                    VStack(alignment: .leading, spacing: 0) {
                        AjanSatiriGorunumu(
                            satir: satir, macYaz: macYaz, durumYaz: durumYaz, simdi: an.date,
                            aciliyor: durum.gosterilenAjan?.satirID == satir.id
                        ) { Task { await acici.ajaniAc(satir, goster: servis.ajaniGoster) } }
                        if let uyari = durum.ajanUyarisi, uyari.satirID == satir.id {
                            UyariKutusu(
                                simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: uyari.uyari.baslik, aciklama: uyari.uyari.aciklama,
                                kapat: { durum.ajanUyarisi = nil }
                            ) { EmptyView() }
                            .padding(.vertical, 4)
                            .transition(.opacity)
                        }
                    }
                }
            }
        }
        .animation(.smooth(duration: 0.3), value: satirlar.map(\.id))
        .animation(.smooth(duration: 0.2), value: durum.ajanUyarisi)
    }
}

private struct AjanSatiriGorunumu: View {
    let satir: AjanSatiri
    let macYaz: Bool
    let durumYaz: Bool
    let simdi: Date
    let aciliyor: Bool
    let ac: () -> Void

    private var ajan: Ajan { satir.ajan }

    /// Durumdan sonra gelenler: "yaver · Ofis Mac’i".
    private var ayrinti: String {
        satir.ayrinti ?? [ajan.proje, macYaz ? satir.macAdi : ""].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    var body: some View {
        Button(action: ac) {
            HStack(spacing: 8) {
                // Ajan olmayan terminalin programı yoktur; satırı oturumlarınki gibidir.
                if satir.ayrinti != nil, ajan.program.isEmpty { SimgeKutusu(simge: .terminal) } else { AjanKarosu(ajan: ajan) }
                VStack(alignment: .leading, spacing: 1) {
                    Text(ajan.baslik)
                    HStack(spacing: 0) {
                        if durumYaz {
                            Text(ajan.durum.metin)
                                .fontWeight(.semibold)
                                .foregroundStyle(ajan.durum.yazi.renk)
                                .layoutPriority(1)
                        }
                        Text(durumYaz && !ayrinti.isEmpty ? " · " + ayrinti : ayrinti)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                    .font(.subheadline)
                }
                .lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
                if aciliyor {
                    ProgressView().controlSize(.small)
                } else if let sure = ajan.sure(simdi: simdi) {
                    Text(sure)
                        .font(.subheadline)
                        .monospacedDigit()
                        .foregroundStyle(Renk.etiket2.renk)
                }
            }
            .frame(minHeight: Olcu.cihazSatiri - 8)
        }
        .buttonStyle(SatirBicimi())
        .disabled(aciliyor)
        .help(satir.tamami)
        .accessibilityLabel([ajan.baslik, ajan.programAdi, satir.ayrinti == nil ? ajan.durum.metin : "", ayrinti].filter { !$0.isEmpty }.joined(separator: ", "))
        .accessibilityHint(satir.acma)
        // Kalabalık panelde yalnızca cihaz listesi daralır, bu satırlar ezilmez.
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// Bütün Mac'lerdeki ajanlar, duruma göre gruplu.
struct AjanlarSayfasi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        let hepsi = durum.ajanlar
        Sayfa(baslik: "Ajanlar", hata: durum) {
            if hepsi.isEmpty {
                SayfaGrubu(doldur: true) {
                    SayfaSatiri(ad: "Açık ajan yok", aciklama: "Orca’da ya da terminalde bir ajan başlatınca burada görünür. Yaver açık olan öbür Mac’lerindekiler de gelir.") { EmptyView() }
                }
            }
            ForEach(Ajan.Durum.allCases, id: \.self) { grup in
                let satirlar = hepsi.filter { $0.ajan.durum == grup }
                if !satirlar.isEmpty {
                    SayfaGrubu(baslik: grup.metin, dipnot: grup == .bitti ? "Bitenler bir gün sonra listeden kalkar." : nil) {
                        AjanSatirlari(satirlar: satirlar, durumYaz: false, durum: durum, servis: servis, acici: acici)
                    }
                }
            }
        }
    }
}
