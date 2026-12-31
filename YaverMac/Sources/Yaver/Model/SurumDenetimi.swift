import Foundation
import Observation

/// Zaman. Testler bir günü beklemesin diye protokolün arkasındadır.
protocol Saat: Sendable {
    var simdi: Date { get }
    func bekle(_ sure: Duration) async throws
}

struct SistemSaati: Saat {
    var simdi: Date { .now }
    func bekle(_ sure: Duration) async throws { try await Task.sleep(for: sure, tolerance: sure / 10) }
}

/// Son okunan yayın ve `ETag`'i. Birlikte saklanırlar: yayını bilinmeyen bir `ETag`'e gelen
/// "değişmedi" yanıtı hiçbir şey söylemez.
struct KayitliYayin: Equatable {
    let yayin: Yayin
    let etiket: String?

    init(yayin: Yayin, etiket: String?) {
        self.yayin = yayin
        self.etiket = etiket
    }

    /// Ayar dosyası elle değiştirilebilir; adres ve sürüm ağdan gelmiş gibi yeniden denetlenir.
    init?(depodaki: [String: Any]) {
        guard let surum = (depodaki["surum"] as? String).flatMap(Surum.init),
              let adres = (depodaki["adres"] as? String).flatMap(SurumAdresi.init)
        else { return nil }
        self.init(yayin: Yayin(surum: surum, adres: adres), etiket: depodaki["etiket"] as? String)
    }

    var depodaki: [String: Any] {
        var kayit = ["surum": yayin.surum.metin, "adres": yayin.adres.url.absoluteString]
        kayit["etiket"] = etiket
        return kayit
    }
}

/// Ayarlar > Hakkında'da yazan durum.
enum SurumBilgisi: Equatable {
    /// Etiketsiz derlemenin sürümü yoktur, karşılaştırılacak bir şey de.
    case gelistirme
    case kapali
    case bilinmiyor
    case guncel
    case yeni(Yayin)
}

/// Kullanıcının başlattığı güncellemenin neresinde olunduğu.
enum GuncellemeDurumu: Equatable {
    case denetleniyor
    /// Yüzde.
    case indiriliyor(Int)
    case kuruluyor
    // Sonuçlar
    case guncel
    case yayinYok
    case hata(String)

    var suruyor: Bool {
        switch self {
        case .denetleniyor, .indiriliyor, .kuruluyor: true
        case .guncel, .yayinYok, .hata: false
        }
    }
}

/// Günde en çok bir kez GitHub'dan son sürümü okur ve haber verir. Kendiliğinden indirmez ve kurmaz;
/// onu yalnızca kullanıcının bastığı düğme yapar (`guncelle`).
@MainActor
@Observable
final class SurumDenetimi {
    static let aralik: TimeInterval = 24 * 60 * 60
    /// Günün dolup dolmadığına bu sıklıkta bakılır. Bir gün boyu beklenseydi, arada değişen
    /// ayar ve saat o sürenin sonuna dek fark edilmezdi.
    static let yoklama: Duration = .seconds(60 * 60)
    /// Oturum açılırken ağ henüz bağlı olmayabilir.
    static let acilisPayi: Duration = .seconds(60)
    private static let ulasilamadi = "GitHub’a ulaşılamadı. İnternet bağlantını denetleyip yeniden dene."

    private let surum: Surum?
    private let ayarlar: Ayarlar
    private(set) var guncelleme: GuncellemeDurumu?
    @ObservationIgnored private let kaynak: any SurumKaynagi
    @ObservationIgnored private let kurucu: any GuncellemeKurucu
    @ObservationIgnored private let saat: any Saat
    @ObservationIgnored private var dongu: Task<Void, Never>?

    init(
        ayarlar: Ayarlar, surum: Surum? = UygulamaSurumu.oku(Bundle.main.infoDictionary),
        kaynak: any SurumKaynagi = GitHubSurumleri(), kurucu: any GuncellemeKurucu = PaketKurucu(),
        saat: any Saat = SistemSaati()
    ) {
        self.ayarlar = ayarlar
        self.surum = surum
        self.kaynak = kaynak
        self.kurucu = kurucu
        self.saat = saat
    }

    var bilgi: SurumBilgisi {
        guard let surum, !surum.gelistirme else { return .gelistirme }
        guard ayarlar.surumDenetimi else { return .kapali }
        guard let yayin = ayarlar.sonYayin?.yayin else { return .bilinmiyor }
        return yayin.surum > surum ? .yeni(yayin) : .guncel
    }

    /// Panelde haber verilecek yayın.
    var haber: Yayin? {
        guard case .yeni(let yayin) = bilgi, ayarlar.gizlenenSurum != yayin.surum.metin else { return nil }
        return yayin
    }

    /// "Yeni sürümleri denetle" anahtarı.
    var acik: Bool {
        get { ayarlar.surumDenetimi }
        set {
            ayarlar.surumDenetimi = newValue
            // Kapalıyken geçen gün dolmuş olabilir; kullanıcı sonucu bir saat beklemesin.
            if newValue { Task { await denetle() } }
        }
    }

    /// Haberi yalnızca bu sürüm için kaldırır; daha yenisi yine görünür.
    func sonra() {
        if let haber { ayarlar.gizlenenSurum = haber.surum.metin }
    }

    func basla() {
        guard dongu == nil else { return }
        dongu = Task { [weak self, saat] in
            var bekleme = Self.acilisPayi
            while (try? await saat.bekle(bekleme)) != nil, let self {
                await self.denetle()
                bekleme = Self.yoklama
            }
        }
    }

    func denetle() async {
        guard let surum, !surum.gelistirme, ayarlar.surumDenetimi, gunDoldu, guncelleme?.suruyor != true else { return }
        // Dünkü "Güncel" ya da hata, bugünün sonucunu örtmesin.
        guncelleme = nil
        // İstekten önce yazılır: yanıt gelmese ya da uygulama kapansa da bugün yeniden sorulmaz.
        ayarlar.sonSurumDenetimi = saat.simdi
        let yanit = await kaynak.sor(surum: surum, etiket: ayarlar.sonYayin?.etiket, hemen: false)
        switch yanit {
        case .yayin(let yayin, let etiket): ayarlar.sonYayin = KayitliYayin(yayin: yayin, etiket: etiket)
        case .yayinYok: ayarlar.sonYayin = nil
        case .degismedi: break
        // Kullanıcının yapabileceği bir şey yok; yarın yeniden denenir.
        case .basarisiz(let neden): Kayit.uygulama.info("Sürüm denetlenemedi: \(neden)")
        }
    }

    /// Şimdi sorar; yenisi varsa indirir, kurar ve Yaver'i yeniden açar. Günün denetiminden, anahtardan ve
    /// derlemenin yayımlanıp yayımlanmadığından bağımsızdır: kullanıcı kendisi istemiştir.
    func guncelle() async {
        guard guncelleme?.suruyor != true else { return }
        guncelleme = .denetleniyor
        ayarlar.sonSurumDenetimi = saat.simdi
        // Yayımlanmamış derlemenin sürümü yoktur; her yayın ondan yenidir.
        let simdiki = surum ?? Surum("0.0.0")!
        Kayit.uygulama.notice("Güncelleme istendi, kurulu \(simdiki.metin, privacy: .public)")
        // ETag yollanmaz: "değişmedi" yanıtında paketin adresi yoktur.
        switch await kaynak.sor(surum: simdiki, etiket: nil, hemen: true) {
        case .yayin(let yayin, let etiket):
            ayarlar.sonYayin = KayitliYayin(yayin: yayin, etiket: etiket)
            guard yayin.surum > simdiki else { return guncelleme = .guncel }
            await kur(yayin)
        case .yayinYok:
            ayarlar.sonYayin = nil
            guncelleme = .yayinYok
        case .degismedi:
            guncelleme = .hata(Self.ulasilamadi)
        case .basarisiz(let neden):
            Kayit.uygulama.error("Sürüm sorulamadı: \(neden)")
            guncelleme = .hata(Self.ulasilamadi)
        }
    }

    private func kur(_ yayin: Yayin) async {
        guard let paket = yayin.paket else {
            return guncelleme = .hata("Yaver \(yayin.surum.metin) çıktı ama kendiliğinden kurulamıyor. Sayfasından indir.")
        }
        do {
            for try await asama in kurucu.kur(paket, surum: yayin.surum) {
                guncelleme = switch asama {
                case .indiriliyor(let yuzde): .indiriliyor(yuzde)
                case .kuruluyor: .kuruluyor
                }
                if asama == .kuruluyor { Kayit.uygulama.notice("Güncelleme indi, kuruluyor: \(yayin.surum.metin, privacy: .public)") }
            }
        } catch {
            let neden = (error as? GuncellemeHatasi)?.mesaj ?? "Güncelleme kurulamadı. Yeniden dene."
            Kayit.uygulama.error("Güncelleme kurulamadı: \(error)")
            return guncelleme = .hata(neden)
        }
        Kayit.uygulama.notice("Güncelleme kuruldu, Yaver yeniden açılacak")
        kurucu.yenidenAc()
    }

    /// Kurulamayan yeni sürümün sayfası; kullanıcı elle indirebilsin.
    var elleIndirme: SurumAdresi? {
        guard case .hata = guncelleme, let yayin = ayarlar.sonYayin?.yayin, yayin.surum > surum ?? Surum("0.0.0")! else { return nil }
        return yayin.adres
    }

    private var gunDoldu: Bool {
        guard let son = ayarlar.sonSurumDenetimi else { return true }
        // Mutlak değer: saati ileride kalmış bir Mac'in saati düzelince denetim yıllarca durmasın.
        return abs(saat.simdi.timeIntervalSince(son)) >= Self.aralik
    }
}
