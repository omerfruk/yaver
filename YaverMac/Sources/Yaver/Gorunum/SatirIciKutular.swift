import AppKit
import SwiftUI

/// Satırın yerinde açılan onay. Menü panelinden açılan ayrı bir uyarı penceresi odağı alıp
/// paneli kapatır, bu yüzden soru panelin içinde sorulur.
struct OnayKutusu: View {
    let soru: String
    let sonuc: String
    let eylem: String
    let vazgec: () -> Void
    let onayla: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(soru)
                    .fontWeight(.semibold)
                    .lineLimit(2)
                Text(sonuc)
                    .font(.subheadline)
                    .foregroundStyle(Renk.etiket2.renk)
            }
            .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 8) {
                Spacer(minLength: 0)
                Button("Vazgeç", action: vazgec)
                    .keyboardShortcut(.cancelAction)
                Button(eylem, role: .destructive, action: onayla)
                    .buttonStyle(HapBicimi(tur: .yikici))
            }
            .controlSize(.small)
        }
        .kutu()
        .padding(.vertical, 4)
    }
}

/// Satırın altında açılan tek satırlık yazı alanı. Ayrı pencere odağı alıp paneli kapatırdı.
struct MetinKutusu: View {
    let baslik: String
    let aciklama: String
    /// Varsa açıklamanın yerine geçer.
    let hata: String?
    let etiket: String
    let ornek: String
    let eylem: String
    /// Yanıt beklenirken alan ve düğmeler durur, yazılan kaybolmaz.
    var suruyor = false
    let vazgec: () -> Void
    let onayla: (String) -> Void
    @State private var metin: String
    @FocusState private var odakta: Bool

    init(
        baslik: String, aciklama: String, hata: String?, etiket: String, ornek: String, metin: String = "",
        eylem: String, suruyor: Bool = false, vazgec: @escaping () -> Void, onayla: @escaping (String) -> Void
    ) {
        self.baslik = baslik
        self.aciklama = aciklama
        self.hata = hata
        self.etiket = etiket
        self.ornek = ornek
        self.eylem = eylem
        self.suruyor = suruyor
        self.vazgec = vazgec
        self.onayla = onayla
        _metin = State(initialValue: metin)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            VStack(alignment: .leading, spacing: 2) {
                Text(baslik)
                    .fontWeight(.semibold)
                Text(hata ?? aciklama)
                    .font(.subheadline)
                    .foregroundStyle(hata == nil ? AnyShapeStyle(Renk.etiket2.renk) : AnyShapeStyle(Color.dikkatYazisi))
            }
            .fixedSize(horizontal: false, vertical: true)
            HStack(spacing: 8) {
                TextField(etiket, text: $metin, prompt: Text(ornek))
                    .labelsHidden()
                    // Gizlenen etiket erişilebilirliğe de geçmez; VoiceOver yalnızca örneği okurdu.
                    .accessibilityLabel(etiket)
                    .textFieldStyle(.plain)
                    .padding(.horizontal, 10)
                    .frame(minHeight: 24)
                    .background(Renk.dolgu3.renk, in: .capsule)
                    .overlay {
                        Capsule().strokeBorder(
                            odakta ? Renk.vurgu.renk : Renk.etiket3.renk, lineWidth: odakta ? 1.5 : 0.5)
                    }
                    .autocorrectionDisabled()
                    .focused($odakta)
                    .onSubmit { onayla(metin) }
                Button("Vazgeç", action: vazgec)
                    .keyboardShortcut(.cancelAction)
                Button(eylem) { onayla(metin) }
                    .buttonStyle(HapBicimi(tur: .dolu))
            }
            .controlSize(.small)
            .disabled(suruyor)
        }
        .kutu()
        .padding(.vertical, 4)
        .onAppear { odakta = true }
    }
}

struct KopyalaDugmesi: View {
    let metin: String
    /// VoiceOver'ın "Kopyala" yerine okuduğu: ne kopyalanıyor.
    let etiket: String
    @State private var kopyalandi = false

    var body: some View {
        Button(kopyalandi ? "Kopyalandı" : "Kopyala") {
            NSPasteboard.general.clearContents()
            NSPasteboard.general.setString(metin, forType: .string)
            kopyalandi = true
        }
        .controlSize(.small)
        .fixedSize()
        .accessibilityLabel(kopyalandi ? "Kopyalandı" : etiket)
        .task(id: kopyalandi) {
            guard kopyalandi else { return }
            try? await Task.sleep(for: .seconds(2))
            kopyalandi = false
        }
    }
}
