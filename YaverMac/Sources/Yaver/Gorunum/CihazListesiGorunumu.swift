import SwiftUI

/// Tailscale ağındaki öbür cihazlar ya da neden görünmedikleri.
struct CihazListesiGorunumu: View {
    /// Bundan çok kart paneli doldurur, aranan cihaz bulunmaz olur; hepsi satıra iner.
    static let enCokKart = 4

    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        if case .liste(let cihazlar) = durum.cihazBolumu {
            liste(cihazlar)
        } else if durum.cihazBolumu != .gizli {
            CihazGrubu { CihazListesiYerine(durum: durum, acici: acici) }
        }
    }

    /// Bağlanılabilen açık cihazlar karttır, gerisi altlarındaki grupta satırdır.
    static func ayir(
        _ cihazlar: [TailnetCihazi], enCok: Int = enCokKart, eylemler: (TailnetCihazi) -> [CihazEylemi]
    ) -> (kartlar: [TailnetCihazi], satirlar: [TailnetCihazi]) {
        func kartOlur(_ cihaz: TailnetCihazi) -> Bool { cihaz.acik && !eylemler(cihaz).isEmpty }
        let kartlar = cihazlar.filter(kartOlur)
        return kartlar.count > enCok ? ([], cihazlar) : (kartlar, cihazlar.filter { !kartOlur($0) })
    }

    @ViewBuilder private func liste(_ cihazlar: [TailnetCihazi]) -> some View {
        let (kartlar, satirlar) = Self.ayir(cihazlar, eylemler: acici.eylemler)
        // Panel açık kaldıkça "3 saat önce" eskimesin.
        TimelineView(.everyMinute) { an in
            if kartlar.isEmpty {
                CihazGrubu {
                    KayanListe(gosterilen: durum.cihazEki?.cihazID) { CihazSatirlari(cihazlar: satirlar, simdi: an.date, durum: durum, servis: servis, acici: acici) }
                }
            } else {
                KayanListe(gosterilen: durum.cihazEki?.cihazID) {
                    VStack(alignment: .leading, spacing: Olcu.yuzeyArasi) {
                        kartIzgarasi(kartlar, simdi: an.date)
                        if !satirlar.isEmpty {
                            CihazGrubu(baslik: "Diğer Cihazlar") { CihazSatirlari(cihazlar: satirlar, simdi: an.date, durum: durum, servis: servis, acici: acici) }
                        }
                    }
                    // Kaydırıcı kırpar; kartların gölgesine yer kalsın. Altta aralığın yarısı boş
                    // bırakılır ki kesilen kart alttaki yüzeye değmesin.
                    .padding(.horizontal, Olcu.panelKenari)
                    .padding(.vertical, Olcu.yuzeyArasi / 2)
                }
                .padding(.horizontal, -Olcu.panelKenari)
                .padding(.vertical, -Olcu.yuzeyArasi / 2)
            }
        }
        .animation(.smooth(duration: 0.2), value: durum.cihazEki)
        .animation(.smooth(duration: 0.3), value: cihazlar.map(\.id))
    }

    /// İkişer ikişer; tek kalan kart enine yayılır, yanında boşluk bırakmaz.
    private func kartIzgarasi(_ cihazlar: [TailnetCihazi], simdi: Date) -> some View {
        ForEach(Array(stride(from: 0, to: cihazlar.count, by: 2)), id: \.self) { bas in
            let sira = cihazlar[bas..<min(bas + 2, cihazlar.count)]
            VStack(spacing: Olcu.yuzeyArasi) {
                HStack(spacing: Olcu.yuzeyArasi) {
                    ForEach(sira) { cihaz in
                        CihazKarti(cihaz: cihaz, enine: sira.count == 1, simdi: simdi, durum: durum, acici: acici)
                            .id(cihaz.id)
                    }
                }
                CihazEkiYuzeyi(cihazlar: Array(sira), durum: durum, servis: servis, acici: acici)
            }
        }
    }
}

/// Listenin yerinde duran: okunuyor, cihaz yok ya da neden okunamadığı.
struct CihazListesiYerine: View {
    let durum: UygulamaDurumu
    let acici: CihazAcici

    var body: some View {
        switch durum.cihazBolumu {
        case .gizli, .liste:
            EmptyView()
        case .yukleniyor:
            HStack(spacing: 8) {
                ProgressView()
                    .controlSize(.small)
                    .frame(width: Olcu.satirCizimi)
                Text("Cihazlar okunuyor…").foregroundStyle(Renk.etiket2.renk)
            }
            .padding(.horizontal, Olcu.satirKenari)
            .frame(minHeight: Olcu.cihazSatiri)
        case .bos:
            VStack(alignment: .leading, spacing: 2) {
                Text("Başka cihaz yok")
                Text("Diğer cihazlarına Tailscale’i kurup aynı hesapla oturum açınca burada görünürler.")
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, Olcu.satirKenari)
            .padding(.bottom, 6)
        case .hata(let metin):
            UyariKutusu(simge: .agYok, renk: Renk.etiket2.renk, baslik: metin.baslik, aciklama: metin.aciklama) {
                Button(acici.tailscaleKurulu ? "Tailscale’i Aç" : "Tailscale’i İndir") {
                    Task { await acici.tailscaleiAc() }
                }
                .controlSize(.small)
            }
        }
    }
}

struct CihazSatirlari: View {
    let cihazlar: [TailnetCihazi]
    let simdi: Date
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(cihazlar) { cihaz in
                VStack(alignment: .leading, spacing: 0) {
                    CihazSatiri(cihaz: cihaz, simdi: simdi, durum: durum, acici: acici)
                    CihazEkiGorunumu(cihaz: cihaz, durum: durum, servis: servis, acici: acici).transition(.opacity)
                }
                .id(cihaz.id)
            }
        }
    }
}

/// Bir kart sırasının altında açılan ek, kendi yüzeyinde.
struct CihazEkiYuzeyi: View {
    let cihazlar: [TailnetCihazi]
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        ForEach(cihazlar.filter { $0.id == durum.cihazEki?.cihazID }) { cihaz in
            CihazEkiGorunumu(cihaz: cihaz, durum: durum, servis: servis, acici: acici)
                .environment(\.kutuZemini, false)
                .padding(.horizontal, Olcu.yuzeyPayi)
                .cam()
                .transition(.opacity)
        }
    }
}

/// Cihaz için açılan kullanıcı adı alanı, uyarı ya da o Mac'in ajanları.
private struct CihazEkiGorunumu: View {
    let cihaz: TailnetCihazi
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici

    var body: some View {
        switch durum.cihazEki {
        case .kullaniciAdi(cihaz.id, let hata):
            MetinKutusu(
                baslik: "Bu cihazdaki kullanıcı adın",
                aciklama: "Terminal bu adla bağlanır. Boşsa bu Mac’teki ad kullanılır.", hata: hata,
                etiket: "Kullanıcı adı", ornek: acici.varsayilanKullaniciAdi,
                metin: acici.ayarlar.kullaniciAdi(cihazID: cihaz.id) ?? "", eylem: "Kaydet",
                vazgec: { durum.cihazEki = nil }, onayla: { acici.kullaniciAdiniKaydet($0, cihaz) })
        case .uyari(cihaz.id, let uyari):
            UyariKutusu(
                simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: uyari.baslik, aciklama: uyari.aciklama,
                kapat: { durum.cihazEki = nil }
            ) {
                if let dugme = uyari.dugme {
                    Button(dugme.metin) { Task { await acici.ac(dugme.adres) } }.controlSize(.small)
                }
            }
            .padding(.vertical, 4)
        case .ajanlar(cihaz.id):
            AjanSatirlari(satirlar: durum.ajanlar(cihaz.id), macYaz: false, durum: durum, servis: servis, acici: acici)
                .padding(.vertical, Olcu.yuzeyPayi)
        default:
            EmptyView()
        }
    }
}

private struct CihazGrubu<Icerik: View>: View {
    var baslik = "Cihazlar"
    @ViewBuilder let icerik: Icerik

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            BolumBasligi(metin: baslik)
            icerik
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(Olcu.yuzeyPayi)
        .cam()
    }
}

/// Bağlanılabilen bir cihaz. İkisi yan yanayken dik, tek kalınca enine durur.
private struct CihazKarti: View {
    let cihaz: TailnetCihazi
    let enine: Bool
    let simdi: Date
    let durum: UygulamaDurumu
    let acici: CihazAcici

    var body: some View {
        Group {
            if enine {
                HStack(spacing: 12) {
                    resim(genislik: 104)
                    VStack(alignment: .leading, spacing: 8) {
                        kimlik
                        dugmeler
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 8) {
                    resim(genislik: 108).frame(maxWidth: .infinity).padding(.top, 6)
                    kimlik
                    dugmeler
                }
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity)
        .overlay(alignment: .topTrailing) {
            CihazSecenekleri(cihaz: cihaz, durum: durum, acici: acici).padding(6)
        }
        .cam(.kart)
        .contentShape(.rect)
        .onTapGesture { durum.ajanlariAcKapat(cihaz.id) }
        .contextMenu { CihazKomutlari(cihaz: cihaz, durum: durum, acici: acici) }
        .accessibilityElement(children: .contain)
    }

    /// Arkasındaki ışıkla cihaz camın içinde değil, önünde durur gibi görünür.
    private func resim(genislik: CGFloat) -> some View {
        CihazResmi(gorsel: cihaz.gorsel, genislik: genislik)
            .background {
                EllipticalGradient(
                    colors: [Renk.kartSahne.renk, Renk.kartSahne.renk.opacity(0)], center: .center,
                    startRadiusFraction: 0, endRadiusFraction: 0.5)
                    .padding(-14)
            }
    }

    private var kimlik: some View {
        AjanliKimlik(cihazID: cihaz.id, ad: cihaz.ad, durum: durum) {
            VStack(alignment: .leading, spacing: 2) {
                Text(cihaz.ad)
                    .fontWeight(.semibold)
                    .truncationMode(.middle)
                HStack(spacing: 5) {
                    DurumIsareti(tur: cihaz.acik ? .acik : .kapali)
                    Text(durum.ajanEkiyle(cihaz.durumMetni(simdi: simdi), cihaz.id))
                        .font(.subheadline)
                        .foregroundStyle(Renk.etiket2.renk)
                }
            }
            .lineLimit(1)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 2)
        .padding(.trailing, enine ? 24 : 0)
        .help(cihaz.dnsAdi.isEmpty ? cihaz.ad : cihaz.dnsAdi)
    }

    /// İlk eylem dolu ve yazılıdır. Enine kartta öbürüne de yazı sığar; dik kartta yalnızca simgesi durur.
    private var dugmeler: some View {
        let eylemler = acici.eylemler(cihaz)
        return HStack(spacing: 6) {
            ForEach(eylemler, id: \.self) { eylem in
                let ilk = eylem == eylemler.first
                let dugme = Button { acici.baslat(eylem, cihaz) } label: {
                    HStack(spacing: 5) {
                        Image(systemName: eylem.simge.rawValue).imageScale(.small)
                        if ilk || enine { Text(eylem.kisaBaslik) }
                    }
                }
                .disabled(!cihaz.acik)
                .help(cihaz.acik ? acici.ipucu(eylem, cihaz) : "Cihaz kapalı")
                .accessibilityLabel(eylem.sesliAd(cihaz))
                if ilk || enine {
                    dugme.buttonStyle(HapBicimi(tur: ilk ? .dolu : .acik, genis: true))
                } else {
                    dugme.buttonStyle(SatirDugmesiBicimi(genislik: 42))
                }
            }
        }
    }
}

private struct CihazSatiri: View {
    let cihaz: TailnetCihazi
    let simdi: Date
    let durum: UygulamaDurumu
    let acici: CihazAcici

    var body: some View {
        HStack(spacing: 6) {
            HStack(spacing: 8) {
                CihazResmi(gorsel: cihaz.gorsel, genislik: Olcu.satirCizimi, sonuk: !cihaz.acik)
                VStack(alignment: .leading, spacing: 1) {
                    Text(cihaz.ad)
                        .foregroundStyle((cihaz.acik ? Renk.etiket : .etiket2).renk)
                        .truncationMode(.middle)
                    HStack(spacing: 5) {
                        DurumIsareti(tur: cihaz.acik ? .acik : .kapali)
                        Text(durum.ajanEkiyle(cihaz.durumMetni(simdi: simdi), cihaz.id))
                            .font(.subheadline)
                            .foregroundStyle(Renk.etiket2.renk)
                    }
                }
                .lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
                .help(cihaz.dnsAdi.isEmpty ? cihaz.ad : cihaz.dnsAdi)
            }
            .accessibilityElement(children: .combine)
            ForEach(acici.eylemler(cihaz), id: \.self) { eylem in
                Button(acici.ipucu(eylem, cihaz), systemImage: eylem.simge.rawValue) { acici.baslat(eylem, cihaz) }
                    .buttonStyle(SatirDugmesiBicimi())
                    .disabled(!cihaz.acik)
                    .help(cihaz.acik ? acici.ipucu(eylem, cihaz) : "Cihaz kapalı")
                    .accessibilityLabel(eylem.sesliAd(cihaz))
            }
            CihazSecenekleri(cihaz: cihaz, durum: durum, acici: acici)
        }
        .padding(.leading, Olcu.satirKenari)
        .padding(.trailing, cihaz.kullaniciAdiVar ? 4 : Olcu.satirKenari)
        .frame(minHeight: Olcu.cihazSatiri)
        .contentShape(.rect)
        .contextMenu { CihazKomutlari(cihaz: cihaz, durum: durum, acici: acici) }
    }
}

/// Kartın adı ve durumu. O Mac'te ajan varsa düğmedir: altında ajanlarını açar. Yoksa düz yazıdır.
struct AjanliKimlik<Icerik: View>: View {
    let cihazID: String
    let ad: String
    let durum: UygulamaDurumu
    @ViewBuilder let icerik: Icerik

    private var acik: Bool { durum.cihazEki == .ajanlar(cihazID: cihazID) }

    var body: some View {
        if durum.ajanlar(cihazID).isEmpty {
            icerik.accessibilityElement(children: .combine)
        } else {
            Button { durum.ajanlariAcKapat(cihazID) } label: {
                HStack(spacing: 6) {
                    icerik
                    Image(systemName: Simge.asagi.rawValue)
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Renk.etiket2.renk)
                        .rotationEffect(.degrees(acik ? 180 : 0))
                }
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("\(ad), ajanları \(acik ? "gizle" : "göster")")
        }
    }
}

/// Sağdaki "…" menüsü; yalnızca kullanıcı adı sorulabilen cihazda durur.
struct CihazSecenekleri: View {
    let cihaz: TailnetCihazi
    let durum: UygulamaDurumu
    let acici: CihazAcici

    var body: some View {
        if cihaz.kullaniciAdiVar {
            Menu("\(cihaz.ad), seçenekler", systemImage: Simge.dahaFazla.rawValue) {
                CihazKomutlari(cihaz: cihaz, durum: durum, acici: acici)
            }
            .menuStyle(.button)
            .menuIndicator(.hidden)
            .buttonStyle(SimgeDugmesiBicimi(genislik: 24))
            .fixedSize()
            .help("Seçenekler")
        }
    }
}

struct CihazKomutlari: View {
    let cihaz: TailnetCihazi
    let durum: UygulamaDurumu
    let acici: CihazAcici

    var body: some View {
        ForEach(acici.eylemler(cihaz), id: \.self) { eylem in
            Button(eylem.baslik) { acici.baslat(eylem, cihaz) }.disabled(!cihaz.acik)
        }
        if !durum.ajanlar(cihaz.id).isEmpty {
            Divider()
            Button("Ajanlar") { durum.ajanlariAcKapat(cihaz.id) }
        }
        if cihaz.kullaniciAdiVar {
            Divider()
            Button("Kullanıcı Adı…") { durum.cihazEki = .kullaniciAdi(cihazID: cihaz.id, hata: nil) }
        }
    }
}

private extension TailnetCihazi {
    /// Ad ekrana girerken de kullanılır, ama ekranı olan her cihazın terminali de vardır.
    var kullaniciAdiVar: Bool { eylemler.contains(.terminal) }
}

extension CihazEylemi {
    func sesliAd(_ cihaz: TailnetCihazi) -> String {
        "\(cihaz.ad), \(ipucu.prefix(1).lowercased(with: Locale(identifier: "tr_TR")) + ipucu.dropFirst())"
    }
}

extension CihazAcici {
    func ipucu(_ eylem: CihazEylemi, _ cihaz: TailnetCihazi) -> String {
        switch eylem {
        case .terminal: "\(eylem.ipucu) (\(kullaniciAdi(cihaz)))"
        case .yansitma: "\(eylem.ipucu). Yalnızca yakındaki iPhone’una bağlanır."
        case .ekran, .uzakMasaustu: eylem.ipucu
        }
    }

    func baslat(_ eylem: CihazEylemi, _ cihaz: TailnetCihazi) { Task { await yap(eylem, cihaz) } }
}
