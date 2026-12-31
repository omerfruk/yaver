import Foundation

/// Servisin bildirdiği onay adresini tarayıcıya vermeden önce süzer.
///
/// Adres başka bir programın çıktısından ayıklanır; beklenmedik bir çıktı kullanıcıyı
/// yabancı bir siteye götürmemeli.
enum OnayAdresi {
    static func dogrula(_ metin: String?) -> URL? {
        guard let metin,
              // Geçersiz karakterleri kaçırarak onarmak, tarayıcıyla farklı yorumlanan
              // bir adresi geçerli gösterebilir (ör. ters bölü çizgisi).
              let parcalar = URLComponents(string: metin, encodingInvalidCharacters: false),
              parcalar.scheme?.lowercased() == "https",
              parcalar.user == nil, parcalar.password == nil,
              parcalar.port == nil || parcalar.port == 443,
              let alan = parcalar.host?.lowercased(),
              alan == "tailscale.com" || alan.hasSuffix(".tailscale.com")
        else { return nil }
        return parcalar.url
    }
}
