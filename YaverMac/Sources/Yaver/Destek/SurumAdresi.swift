import Foundation

/// Bu projenin GitHub'daki bir sürüm sayfası.
///
/// Adres ağdan gelir ve tarayıcıda açılır; başka hiçbir yere götürmemeli.
struct SurumAdresi: Equatable, Sendable {
    let url: URL

    init?(_ metin: String) {
        guard let parcalar = URLComponents(string: metin, encodingInvalidCharacters: false),
              parcalar.scheme == "https", parcalar.host == "github.com",
              parcalar.user == nil, parcalar.password == nil, parcalar.port == nil,
              parcalar.query == nil, parcalar.fragment == nil,
              // Kaçışlı yola bakılır ve "%" kabul edilmez: "..%2f" tarayıcıda başka depoya çıkabilir.
              parcalar.percentEncodedPath.wholeMatch(of: /\/omerfruk\/yaver\/releases\/tag\/[0-9A-Za-z][0-9A-Za-z._-]*/) != nil,
              let url = parcalar.url
        else { return nil }
        self.url = url
    }
}
