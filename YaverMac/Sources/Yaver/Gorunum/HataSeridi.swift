import SwiftUI

/// Kapatılabilir hata şeridi; hata hangi ekrandayken gelirse gelsin orada görünür.
struct HataSeridi: View {
    let durum: UygulamaDurumu

    var body: some View {
        if let hata = durum.sonHata {
            UyariKutusu(simge: .uyari, renk: Renk.turuncuYazi.renk, baslik: hata, kapat: { durum.sonHata = nil }) { EmptyView() }
        }
    }
}
