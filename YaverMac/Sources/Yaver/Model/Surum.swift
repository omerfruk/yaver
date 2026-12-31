/// Anlamsal sürüm (semver.org): "0.3.0", "v0.3.0", "0.3.0-beta.1".
struct Surum: Equatable, Sendable {
    let ana: Int
    let alt: Int
    let yama: Int
    /// "-beta.1" için `["beta", "1"]`; kararlı sürümde boştur.
    let onSurum: [String]

    init?(_ metin: String) {
        // Baştaki "v" git etiketinden gelir. "+" sonrası derleme bilgisidir, sıralamaya girmez.
        let bicim = /v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?/
        guard let parca = metin.wholeMatch(of: bicim)?.output,
              let ana = Int(parca.1), let alt = Int(parca.2), let yama = Int(parca.3)
        else { return nil }
        let onSurum = parca.4?.split(separator: ".", omittingEmptySubsequences: false).map(String.init) ?? []
        guard !onSurum.contains("") else { return nil }
        self.ana = ana
        self.alt = alt
        self.yama = yama
        self.onSurum = onSurum
    }

    var kararli: Bool { onSurum.isEmpty }
    /// Etiketsiz derlemeler "0.0.0-g1a2b3c4" adını alır; onlardan yeni sürüm hep vardır.
    var gelistirme: Bool { ana == 0 && alt == 0 && yama == 0 }

    /// Derleme bilgisi olmadan: "0.3.0-beta.1".
    var metin: String {
        "\(ana).\(alt).\(yama)" + (kararli ? "" : "-" + onSurum.joined(separator: "."))
    }
}

extension Surum: Comparable {
    static func < (sol: Surum, sag: Surum) -> Bool {
        let solSayi = [sol.ana, sol.alt, sol.yama], sagSayi = [sag.ana, sag.alt, sag.yama]
        if solSayi != sagSayi { return solSayi.lexicographicallyPrecedes(sagSayi) }
        // Ön sürüm, aynı sayılı kararlı sürümden önce çıkar.
        if sol.kararli || sag.kararli { return !sol.kararli && sag.kararli }
        return sol.onSurum.lexicographicallyPrecedes(sag.onSurum, by: parcaOnce)
    }

    /// Sayılar sayı olarak karşılaştırılır ("beta.2" < "beta.10") ve harfli parçadan öncedir.
    private static func parcaOnce(_ sol: String, _ sag: String) -> Bool {
        switch (Int(sol), Int(sag)) {
        case (let sol?, let sag?): sol < sag
        case (_?, nil): true
        case (nil, _?): false
        case (nil, nil): sol < sag
        }
    }
}
