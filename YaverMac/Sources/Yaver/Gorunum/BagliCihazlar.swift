import SwiftUI

/// Bu Mac'e o an bağlı olanlar; kimse yoksa bölüm hiç çizilmez.
struct BagliCihazlar: View {
    let durum: UygulamaDurumu
    let servis: ServisYoneticisi

    var body: some View {
        // Panel açık kaldıkça "12 dk" ilerlesin.
        TimelineView(.everyMinute) { an in
            VStack(alignment: .leading, spacing: 0) {
                ForEach(durum.bagliCihazlar) { satir($0, simdi: an.date) }
            }
        }
    }

    private func satir(_ bagli: BagliCihaz, simdi: Date) -> some View {
        HStack(spacing: 8) {
            HStack(spacing: 8) {
                // Kim olduğu bilinmeyen bağlantı bir cihaza benzetilmez.
                if bagli.bilinen {
                    CihazResmi(gorsel: bagli.gorsel, genislik: Olcu.satirCizimi)
                } else {
                    DurumIsareti(tur: .acik).frame(width: Olcu.satirCizimi)
                }
                VStack(alignment: .leading, spacing: 1) {
                    Text(bagli.ad)
                        .truncationMode(.middle)
                        .help(bagli.ad)
                    if bagli.bilinen {
                        HStack(spacing: 5) {
                            DurumIsareti(tur: .acik)
                            Text(bagli.baglantiMetni(simdi: simdi))
                                .font(.subheadline)
                                .foregroundStyle(Renk.etiket2.renk)
                        }
                    }
                }
                .lineLimit(1)
                .frame(maxWidth: .infinity, alignment: .leading)
            }
            .accessibilityElement(children: .combine)
            if durum.kesilenler.contains(bagli.id) {
                ProgressView()
                    .controlSize(.small)
                    .accessibilityLabel("Bağlantı kesiliyor")
            } else {
                Button("Bağlantıyı Kes") { servis.baglantiyiKes(bagli.bilinen ? bagli.id : nil) }
                    .controlSize(.small)
                    .fixedSize()
                    .help("Bu bağlantıyı kapatır. Cihaz yeniden bağlanabilir.")
                    .accessibilityLabel(bagli.bilinen ? "\(bagli.ad), bağlantıyı kes" : "Bağlantıyı kes")
            }
        }
        .padding(.horizontal, Olcu.satirKenari)
        .frame(minHeight: Olcu.cihazSatiri)
    }
}
