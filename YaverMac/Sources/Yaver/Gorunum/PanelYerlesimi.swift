import SwiftUI

/// Panelin boyu içeriği kadardır. İçerik en çok `enCok` boya göre ölçülür; sığmayacaksa
/// yalnızca kayan liste daralır.
struct PanelYerlesimi: Layout {
    let enCok: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        CGSize(width: Olcu.panelGenisligi, height: subviews.first?.sizeThatFits(oneri).height ?? 0)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        subviews.first?.place(at: bounds.origin, proposal: oneri)
    }

    private var oneri: ProposedViewSize { ProposedViewSize(width: Olcu.panelGenisligi, height: enCok) }
}

/// Kısa listede içeriği kadar, uzun listede kendine kalan yer kadar yer kaplayan liste.
struct KayanListe<Icerik: View>: View {
    /// Listede görünür kalması istenen satır; altında açılan ek ekranın dışında kalmasın.
    var gosterilen: String?
    @ViewBuilder let icerik: Icerik

    var body: some View {
        ListeYerlesimi {
            ScrollViewReader { kaydirici in
                ScrollView { icerik }
                    .scrollBounceBehavior(.basedOnSize)
                    .onChange(of: gosterilen) { _, id in
                        guard let id else { return }
                        // Ek, yerini bu değişiklikle birlikte alır; bir sonraki turda kaydırılır.
                        DispatchQueue.main.async { withAnimation(.smooth(duration: 0.2)) { kaydirici.scrollTo(id) } }
                    }
            }
        }
    }
}

struct ListeYerlesimi: Layout {
    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let genislik = proposal.width ?? Olcu.panelGenisligi
        let tamami = subviews.first?.sizeThatFits(ProposedViewSize(width: genislik, height: nil)).height ?? 0
        return CGSize(width: genislik, height: Self.yukseklik(tamami: tamami, yer: proposal.height ?? tamami))
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        subviews.first?.place(at: bounds.origin, proposal: ProposedViewSize(bounds.size))
    }

    /// Yarım görünen son satır, listenin sürdüğünü belli eder.
    static func yukseklik(tamami: CGFloat, yer: CGFloat) -> CGFloat {
        // Yazı boyları kesirlidir; tam sığan liste yuvarlama farkı yüzünden kısalmasın.
        guard tamami > yer + 0.5 else { return tamami }
        let satir = Olcu.cihazSatiri
        return min(tamami, max(1.5, (yer / satir - 0.5).rounded(.down) + 0.5) * satir)
    }
}
