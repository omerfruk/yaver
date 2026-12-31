import SwiftUI

/// Ana pencerenin ilk sayfası: bu Mac ve bağlanılabilen cihazlar eşit boylu kartlarda, altlarında
/// öbür cihazlar ve oturumlar.
struct CihazlarSayfasi: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let gezinme: Gezinme
    @State private var en: CGFloat = Olcu.pencereBoyu.width - Olcu.yanCubuk - 3 * Olcu.pencereKenari

    private enum Kart: Identifiable {
        case buMac
        case cihaz(TailnetCihazi)

        var id: String {
            switch self {
            case .buMac: ""
            case .cihaz(let cihaz): cihaz.id
            }
        }
    }

    private var cihazlar: (kartlar: [TailnetCihazi], satirlar: [TailnetCihazi]) {
        guard case .liste(let hepsi) = durum.cihazBolumu else { return ([], []) }
        return CihazListesiGorunumu.ayir(hepsi, enCok: .max, eylemler: acici.eylemler)
    }

    var body: some View {
        let (kartlar, satirlar) = cihazlar
        let siralar = Self.dagit([.buMac] + kartlar.map(Kart.cihaz), enCok: Self.sigan(en: en))
        Sayfa(baslik: "Cihazlar") {
            if durum.uyariVar {
                VStack(alignment: .leading, spacing: Olcu.yuzeyPayi) {
                    DurumUyarilari(durum: durum, servis: servis, acici: acici) { gezinme.sayfa = .kurulum }
                }
                .environment(\.kutuZemini, false)
                .padding(.horizontal, Olcu.yuzeyPayi)
                .cam()
            }
            // Sayfa açık kaldıkça "3 saat önce" eskimesin.
            TimelineView(.everyMinute) { an in
                VStack(spacing: Olcu.pencereKenari) {
                    ForEach(siralar.indices, id: \.self) { sira(siralar[$0], simdi: an.date) }
                }
            }
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { en = $0 }
            .animation(.smooth(duration: 0.2), value: durum.cihazEki)
            if !durum.bagliCihazlar.isEmpty {
                SayfaGrubu(baslik: "Şu An Bağlı") { BagliCihazlar(durum: durum, servis: servis) }
            }
            altYuzeyler(satirlar, ustSira: siralar.last?.count ?? 1)
        }
    }

    // MARK: Kartlar

    /// Bir sıraya sığan kart sayısı.
    static func sigan(en: CGFloat) -> Int {
        max(1, Int((en + Olcu.pencereKenari) / (Olcu.pencereKarti + Olcu.pencereKenari)))
    }

    /// Kartları sıralara dengeli böler: sonda tek başına kalan kart ya da boş bir yer olmaz.
    static func dagit<Oge>(_ ogeler: [Oge], enCok: Int) -> [[Oge]] {
        guard !ogeler.isEmpty else { return [] }
        let siraSayisi = (ogeler.count + enCok - 1) / enCok
        let (az, fazla) = ogeler.count.quotientAndRemainder(dividingBy: siraSayisi)
        var bas = 0
        return (0..<siraSayisi).map { sira in
            let son = bas + az + (sira < fazla ? 1 : 0)
            defer { bas = son }
            return Array(ogeler[bas..<son])
        }
    }

    @ViewBuilder private func sira(_ kartlar: [Kart], simdi: Date) -> some View {
        HStack(spacing: Olcu.pencereKenari) {
            ForEach(kartlar) { kart in
                switch kart {
                case .buMac: buMac(enine: kartlar.count == 1)
                case .cihaz(let cihaz): self.cihaz(cihaz, enine: kartlar.count == 1, simdi: simdi)
                }
            }
        }
        if kartlar.first?.id == Kart.buMac.id, durum.cihazEki == .ajanlar(cihazID: AjanSatiri.buMac) {
            AjanSatirlari(satirlar: durum.ajanlar(AjanSatiri.buMac), macYaz: false, durum: durum, servis: servis, acici: acici)
                .padding(Olcu.yuzeyPayi)
                .cam()
                .transition(.opacity)
        }
        CihazEkiYuzeyi(
            cihazlar: kartlar.compactMap { if case .cihaz(let cihaz) = $0 { cihaz } else { nil } }, durum: durum, servis: servis,
            acici: acici)
    }

    private func buMac(enine: Bool) -> some View {
        PanoKarti(
            gorsel: .buMac(ad: durum.macAdi), ad: durum.macAdi, isaret: durum.erisimIsareti,
            durum: durum.ajanEkiyle(durum.durumMetni, AjanSatiri.buMac), enine: enine, cihazID: AjanSatiri.buMac, uygulama: durum
        ) {
            ErisimAnahtari(durum: durum, servis: servis)
        } dugmeler: {
            TelefondaAcDugmesi(durum: durum)
        }
    }

    private func cihaz(_ cihaz: TailnetCihazi, enine: Bool, simdi: Date) -> some View {
        let eylemler = acici.eylemler(cihaz)
        return PanoKarti(
            gorsel: cihaz.gorsel, ad: cihaz.ad, ipucu: cihaz.dnsAdi, isaret: cihaz.acik ? .acik : .kapali,
            durum: durum.ajanEkiyle(cihaz.durumMetni(simdi: simdi), cihaz.id), enine: enine, cihazID: cihaz.id, uygulama: durum
        ) {
            CihazSecenekleri(cihaz: cihaz, durum: durum, acici: acici)
        } dugmeler: {
            ForEach(eylemler, id: \.self) { eylem in
                Button { acici.baslat(eylem, cihaz) } label: {
                    Label(eylem.kisaBaslik, systemImage: eylem.simge.rawValue)
                }
                .buttonStyle(HapBicimi(tur: eylem == eylemler.first ? .dolu : .acik, genis: true))
                .help(acici.ipucu(eylem, cihaz))
                .accessibilityLabel(eylem.sesliAd(cihaz))
            }
        }
        .contextMenu { CihazKomutlari(cihaz: cihaz, durum: durum, acici: acici) }
    }

    // MARK: Alt yüzeyler

    /// Yan yana ve aynı boydadırlar, pencerenin altına kadar uzarlar. Aralarındaki boşluk üstteki
    /// kart sırasının bir aralığıyla aynı hizadadır.
    @ViewBuilder private func altYuzeyler(_ satirlar: [TailnetCihazi], ustSira: Int) -> some View {
        let cihazVar = switch durum.cihazBolumu {
        case .gizli: false
        case .liste: !satirlar.isEmpty
        case .yukleniyor, .bos, .hata: true
        }
        let oturumVar = durum.oturumBolumu != .gizli
        HStack(alignment: .top, spacing: Olcu.pencereKenari) {
            if cihazVar {
                SayfaGrubu(baslik: cihazlar.kartlar.isEmpty ? "Cihazlar" : "Diğer Cihazlar", doldur: true) {
                    if satirlar.isEmpty {
                        CihazListesiYerine(durum: durum, acici: acici)
                    } else {
                        TimelineView(.everyMinute) { an in
                            CihazSatirlari(cihazlar: satirlar, simdi: an.date, durum: durum, servis: servis, acici: acici)
                        }
                    }
                }
                .frame(width: oturumVar ? Self.solEn(en: en, ustSira: ustSira) : nil)
            }
            if oturumVar {
                OturumlarBolumu(durum: durum, servis: servis, acici: acici, doldur: true) { gezinme.sayfa = .oturumlar }
            }
        }
        .frame(maxHeight: .infinity)
    }

    /// Üstteki sıranın kartlarından yarısının (tekse fazlasının) kapladığı en.
    static func solEn(en: CGFloat, ustSira: Int) -> CGFloat {
        let sutun = max(2, ustSira), sol = CGFloat((sutun + 1) / 2)
        let kart = (en - CGFloat(sutun - 1) * Olcu.pencereKenari) / CGFloat(sutun)
        return sol * kart + (sol - 1) * Olcu.pencereKenari
    }
}

/// Ana penceredeki kart. Her bölümünün boyu sabittir: adı ne kadar uzun olursa olsun yan yana
/// kartların resmi, yazısı ve düğmeleri aynı çizgide durur.
private struct PanoKarti<Sag: View, Dugmeler: View>: View {
    let gorsel: CihazGorseli
    let ad: String
    var ipucu = ""
    let isaret: DurumIsareti.Tur
    let durum: String
    /// Sırada tek başınadır: resim solda durur.
    let enine: Bool
    /// Karta tıklayınca altında açılacak ajanların Mac'i.
    let cihazID: String
    let uygulama: UygulamaDurumu
    @ViewBuilder let sag: Sag
    @ViewBuilder let dugmeler: Dugmeler

    var body: some View {
        Group {
            if enine {
                HStack(spacing: 24) {
                    resim
                    VStack(spacing: 14) { yazilar }
                }
                .padding(.trailing, 10)
            } else {
                VStack(spacing: 10) {
                    resim.frame(maxWidth: .infinity)
                    yazilar
                }
            }
        }
        .padding(14)
        .frame(maxWidth: .infinity)
        .cam(.kart)
        .contentShape(.rect)
        .onTapGesture { uygulama.ajanlariAcKapat(cihazID) }
        .accessibilityElement(children: .contain)
    }

    private var resim: some View {
        CihazResmi(gorsel: gorsel, genislik: 180, sonuk: isaret != .acik)
            .background {
                EllipticalGradient(
                    colors: [Renk.kartSahne.renk, Renk.kartSahne.renk.opacity(0)], center: .center,
                    startRadiusFraction: 0, endRadiusFraction: 0.5)
                    .padding(-14)
            }
    }

    @ViewBuilder private var yazilar: some View {
        HStack(spacing: 10) {
            AjanliKimlik(cihazID: cihazID, ad: ad, durum: uygulama) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(ad)
                        .font(.system(size: 14, weight: .semibold))
                        .truncationMode(.middle)
                    HStack(spacing: 5) {
                        DurumIsareti(tur: isaret)
                        Text(durum)
                            .font(.subheadline)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                }
                .lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .help(ipucu.isEmpty ? ad : "\(ad)\n\(ipucu)")
            sag
        }
        .frame(height: 36)
        HStack(spacing: 8) { dugmeler }.frame(height: 28)
    }
}
