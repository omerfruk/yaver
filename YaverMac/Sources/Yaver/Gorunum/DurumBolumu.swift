import SwiftUI

/// Panelin üst kartı: bu Mac, uzaktan erişimin durumu ve anahtarı, varsa yapılacak iş ve bağlı olanlar.
struct DurumBolumu: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let kurulumuDenetle: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: Olcu.yuzeyPayi) {
            HStack(spacing: 10) {
                CihazResmi(gorsel: .buMac(ad: durum.macAdi), genislik: 88, sonuk: durum.erisimIsareti != .acik)
                kimlik
                ErisimAnahtari(durum: durum, servis: servis)
            }
            .padding(.leading, 4)
            .padding(.trailing, Olcu.satirKenari)
            .padding(.vertical, 6)
            DurumUyarilari(durum: durum, servis: servis, acici: acici, kurulumuDenetle: kurulumuDenetle)
            if !durum.bagliCihazlar.isEmpty { BagliCihazlar(durum: durum, servis: servis) }
        }
        .padding(Olcu.yuzeyPayi)
        .cam(.kart)
    }

    private var kimlik: some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(durum.macAdi)
                .font(.title3.weight(.semibold))
                .lineLimit(1)
                .truncationMode(.middle)
                .minimumScaleFactor(0.85)
                .help(durum.macAdi)
            HStack(alignment: .firstTextBaseline, spacing: 5) {
                DurumIsareti(tur: durum.erisimIsareti)
                Text(durum.durumMetni)
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
            }
            if durum.servisHazir, durum.erisim.asama == .hazirlaniyor {
                Text("İlk açılışta yarım dakika sürebilir.")
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }
}

extension UygulamaDurumu {
    var erisimIsareti: DurumIsareti.Tur {
        if case .baslatilamadi = servis { return .hata }
        guard servisHazir else { return .kapali }
        return switch erisim.asama {
        case .acik: .acik
        case .onayGerekli: .dikkat
        case .hata: .hata
        case .kapali, .hazirlaniyor, .bilinmeyen: .kapali
        }
    }
}

struct ErisimAnahtari: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi

    var body: some View {
        HStack(spacing: 8) {
            if durum.islemSuruyor {
                ProgressView()
                    .controlSize(.small)
                    .accessibilityHidden(true)
            }
            Toggle("Uzaktan erişim", isOn: Binding(get: { durum.erisimAnahtari }, set: { servis.erisimiDegistir($0) }))
                .labelsHidden()
                .toggleStyle(.switch)
                .controlSize(.small)
                .disabled(!durum.servisHazir)
        }
        .fixedSize()
    }
}

/// Yapılacak iş ve hatalar. Hiçbiri yoksa yer kaplamaz (`UygulamaDurumu.uyariVar`).
struct DurumUyarilari: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi
    let acici: CihazAcici
    let kurulumuDenetle: () -> Void

    var body: some View {
        if durum.kurulumUyarisi { kurulumSatiri }
        kutu
    }

    private var kurulumSatiri: some View {
        HStack(spacing: 8) {
            Image(systemName: Simge.uyari.rawValue)
                .foregroundStyle(Renk.turuncuYazi.renk)
                .frame(width: Olcu.simgeGenisligi)
                .accessibilityHidden(true)
            Text("Kurulum tamamlanmadı")
            Spacer(minLength: 0)
            Button("Tamamla…", action: kurulumuDenetle)
                .controlSize(.small)
                .accessibilityLabel("Kurulumu tamamla")
        }
        .kutu()
    }

    /// Önce uzaktan erişimin durumu. Başka bir işin hatası onu gizlemez, altına eklenir.
    @ViewBuilder private var kutu: some View {
        if case .baslatilamadi(let neden) = durum.servis {
            UyariKutusu(simge: .uyari, renk: Renk.kirmiziYazi.renk, baslik: neden) {
                Button("Yeniden Dene") { servis.baslat() }.controlSize(.small)
            }
            HataSeridi(durum: durum)
        } else if durum.servisHazir, durum.erisim.asama == .hata {
            if !durum.erisimHatasiCihazlarda {
                UyariKutusu(
                    simge: .uyari, renk: Renk.kirmiziYazi.renk,
                    baslik: durum.sonHata ?? "Uzaktan erişim açılamadı. Tailscale’in açık olduğundan emin ol."
                ) {
                    Button("Yeniden Dene") { servis.erisimiDegistir(true) }.controlSize(.small)
                }
            }
        } else {
            if durum.servisHazir, durum.erisim.asama == .onayGerekli { onayKutusu }
            HataSeridi(durum: durum)
        }
    }

    @ViewBuilder private var onayKutusu: some View {
        let adres = OnayAdresi.dogrula(durum.erisim.serveOnayAdresi)
        if let adres, durum.onayBekleniyor {
            UyariKutusu(
                simge: .onay, renk: Renk.turuncuYazi.renk, baslik: "Onay bekleniyor…",
                aciklama: "Onayladıysan birkaç saniye içinde açılır.", suruyor: true
            ) {
                Button("Sayfayı Yeniden Aç") { Task { await acici.onaySayfasiniAc(adres) } }
                    .controlSize(.small)
            }
        } else {
            UyariKutusu(
                simge: .onay, renk: Renk.turuncuYazi.renk, baslik: "Tailscale’de bir onay gerekiyor",
                aciklama: adres != nil
                    ? "Güvenli bağlantıyı bu Mac için bir kez açman yeterli. Onaydan sonra uzaktan erişim kendiliğinden açılır."
                    : "Tailscale’in yönetim sayfasında HTTPS’i ve Serve’ü aç."
            ) {
                if let adres {
                    Button("Onay Sayfasını Aç") { Task { await acici.onaySayfasiniAc(adres) } }
                        .buttonStyle(HapBicimi(tur: .dolu))
                        .controlSize(.small)
                }
            }
        }
    }
}
