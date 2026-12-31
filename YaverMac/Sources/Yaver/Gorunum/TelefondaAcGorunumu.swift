import SwiftUI

/// Bu Mac'in kartındaki "Telefonda Aç…": telefonun açacağı adresi gösterir.
struct TelefondaAcDugmesi: View {
    let durum: UygulamaDurumu
    @State private var acik = false

    var body: some View {
        Button { acik = true } label: {
            Label("Telefonda Aç…", systemImage: Simge.qr.rawValue)
        }
        .buttonStyle(HapBicimi(tur: .dolu, genis: true))
        .disabled(durum.telefondaAcEngeli != nil)
        .help(durum.telefondaAcEngeli ?? "Bu Mac’i telefonunda aç")
        .popover(isPresented: $acik, arrowEdge: .bottom) { TelefondaAcGorunumu(adres: durum.telefonAdresi) }
    }
}

/// QR süresizdir: gizli bir şey taşımaz, yalnızca bu Mac'in Tailscale adresidir.
struct TelefondaAcGorunumu: View {
    /// Tailscale adresi kısalmadan sığsın.
    private static let en: CGFloat = 272

    let adres: URL?

    var body: some View {
        VStack(spacing: 10) {
            Text("Telefonunun kamerasını QR koduna tut. Telefonda Tailscale aynı hesapla açık olsun.")
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
            QRKutusu(adres: adres)
            if let adres { AdresSatiri(adres: adres) }
        }
        .frame(width: Self.en)
        .padding(16)
    }
}

/// Koyu görünümde de beyaz zemin üstünde siyah: telefon kameraları ters renkli QR'ı okumayabilir.
struct QRKutusu: View {
    /// QR 174–182 pt, çevresinde en az dört karelik boşluk kalacak boy.
    static let kenar: CGFloat = 226

    let adres: URL?
    @Environment(\.displayScale) private var olcek

    var body: some View {
        ZStack {
            if let adres, let resim = QRKodu.olustur(adres.absoluteString, kenar: Int(Self.kenar * olcek)) {
                Image(resim, scale: olcek, label: Text("Telefonun açacağı adresin QR kodu"))
                    .interpolation(.none)
            } else {
                Color.primary.opacity(0.06)
                VStack(spacing: 6) {
                    Image(systemName: Simge.agYok.rawValue).imageScale(.large)
                    Text("Uzaktan erişim açık değil").font(.subheadline)
                }
                .foregroundStyle(Renk.etiket2.renk)
            }
        }
        .frame(width: Self.kenar, height: Self.kenar)
        .clipShape(.rect(cornerRadius: 14))
    }
}

/// Kamera okuyamazsa adres başka yolla telefona gönderilebilir.
private struct AdresSatiri: View {
    let adres: URL

    var body: some View {
        HStack(spacing: 8) {
            Text(gorunenAdres)
                .font(.subheadline)
                .foregroundStyle(Renk.etiket2.renk)
                .lineLimit(1)
                .truncationMode(.middle)
                .help(adres.absoluteString)
            KopyalaDugmesi(metin: adres.absoluteString, etiket: "Adresi kopyala")
        }
    }

    private var gorunenAdres: String {
        let kapi = adres.port.map { ":\($0)" } ?? ""
        return (adres.host ?? "") + kapi
    }
}
