import Foundation

/// Bu Mac'teki bir tmux oturumu.
struct Oturum: Decodable, Equatable, Identifiable, Sendable {
    let ad: OturumAdi
    var olusturma: Date?
    /// Yalnızca öbür Mac'lerin oturumlarında bilinir.
    var hareket: Date?
    /// Oturumu o an gösteren istemci sayısı.
    var bagli = 0
    /// Bunların kaçı telefondan. Bilinmiyorsa nerede açık olduğu söylenmez.
    var telefonda: Int?
    /// Yaver'in açtığı oturum. Bildirilmezse bizim sayılmaz: başkasının oturumu bitirilmez.
    var bizim = false
    var pencere = 1

    var id: String { ad.metin }

    init(
        ad: OturumAdi, olusturma: Date? = nil, hareket: Date? = nil, bagli: Int = 0, telefonda: Int? = nil, bizim: Bool = false,
        pencere: Int = 1
    ) {
        self.ad = ad
        self.olusturma = olusturma
        self.hareket = hareket
        self.bagli = bagli
        self.telefonda = telefonda
        self.bizim = bizim
        self.pencere = pencere
    }

    private enum Anahtar: String, CodingKey { case ad, olusturma, hareket, bagli, telefonda, bizim, pencere }

    /// Yalnızca geçerli bir ad zorunludur; adı kurala uymayan oturum zaten açılamaz.
    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        guard let ad = OturumAdi(try kap.decode(String.self, forKey: .ad)) else {
            throw DecodingError.dataCorruptedError(forKey: .ad, in: kap, debugDescription: "Oturum adı geçersiz")
        }
        self.ad = ad
        olusturma = (try? kap.decodeIfPresent(String.self, forKey: .olusturma)).flatMap { GelenIleti.tarih($0) }
        hareket = (try? kap.decodeIfPresent(String.self, forKey: .hareket)).flatMap { GelenIleti.tarih($0) }
        bagli = (try? kap.decodeIfPresent(Int.self, forKey: .bagli)) ?? 0
        telefonda = try? kap.decodeIfPresent(Int.self, forKey: .telefonda)
        bizim = (try? kap.decodeIfPresent(Bool.self, forKey: .bizim)) ?? false
        pencere = (try? kap.decodeIfPresent(Int.self, forKey: .pencere)) ?? 1
    }

    /// Açık olanlar üstte, sonra en yenisi.
    static func sirala(_ oturumlar: [Oturum]) -> [Oturum] {
        oturumlar.sorted { sol, sag in
            if (sol.bagli > 0) != (sag.bagli > 0) { return sol.bagli > 0 }
            let (solAn, sagAn) = (sol.olusturma ?? .distantPast, sag.olusturma ?? .distantPast)
            return solAn == sagAn ? sol.id < sag.id : solAn > sagAn
        }
    }

    /// Satırın ikinci satırı: "Mac’te açık · 12 dk".
    func ayrinti(simdi: Date, zaman: ZamanMetni = ZamanMetni()) -> String {
        [yer, olusturma.flatMap { zaman.sure($0, simdi: simdi) }].compactMap { $0 }.joined(separator: " · ")
    }

    /// Satırın ipucu.
    func tamami(simdi: Date, zaman: ZamanMetni = ZamanMetni()) -> String {
        [
            id, olusturma.map { "Açılış: " + zaman.goreli($0, simdi: simdi) }, pencere > 1 ? "\(pencere) pencere" : nil,
            "Terminalde açmak için tıkla.",
        ].compactMap { $0 }.joined(separator: "\n")
    }

    private var yer: String {
        guard bagli > 0 else { return "Arka planda" }
        guard let telefonda else { return "Şu an açık" }
        if telefonda <= 0 { return "Mac’te açık" }
        return telefonda < bagli ? "Telefonda ve Mac’te açık" : "Telefonda açık"
    }
}

/// Servisin `oturumlar` iletisi.
struct OturumlarIletisi: Decodable, Equatable, Sendable {
    var tmux = true
    var tmuxYolu: String?
    var oturumlar: [Oturum] = []

    init(tmux: Bool = true, tmuxYolu: String? = nil, oturumlar: [Oturum] = []) {
        self.tmux = tmux
        self.tmuxYolu = tmuxYolu
        self.oturumlar = oturumlar
    }

    private enum Anahtar: String, CodingKey { case tmux, tmuxYolu, oturumlar }

    init(from decoder: any Decoder) throws {
        let kap = try decoder.container(keyedBy: Anahtar.self)
        let yol = (try? kap.decodeIfPresent(String.self, forKey: .tmuxYolu)) ?? ""
        tmuxYolu = yol.isEmpty ? nil : yol
        tmux = (try? kap.decodeIfPresent(Bool.self, forKey: .tmux)) ?? (tmuxYolu != nil)
        // Okunamayan tek oturum yüzünden bütün liste düşmesin.
        oturumlar = (try kap.decodeIfPresent([Gevsek<Oturum>].self, forKey: .oturumlar) ?? []).compactMap(\.deger)
    }
}

/// Oturum listesinin durumu. Cihaz listesi gibi, yenisi gelene dek sonuncusu saklanır.
struct OturumListesi: Equatable, Sendable {
    /// Liste hiç gelmediyse `nil`.
    private(set) var oturumlar: [Oturum]?
    private(set) var tmux = true
    /// Servisin söylediği yol; kullanılmadan önce `TmuxYolu` ile denetlenir.
    private(set) var tmuxYolu: String?
    private(set) var hata: String?
    /// Çalışan servis oturum iletilerini tanımayacak kadar eski.
    private(set) var desteklenmiyor = false
    private var istekAni: Date?

    var istekBekliyor: Bool { istekAni != nil }

    mutating func iste(simdi: Date) -> Bool {
        if desteklenmiyor { return false }
        if let istekAni, abs(simdi.timeIntervalSince(istekAni)) < CihazListesi.istekOmru { return false }
        istekAni = simdi
        return true
    }

    mutating func geldi(_ yeni: OturumlarIletisi) {
        oturumlar = Oturum.sirala(yeni.oturumlar)
        tmux = yeni.tmux
        tmuxYolu = yeni.tmuxYolu
        hata = nil
        istekAni = nil
    }

    mutating func hataGeldi(_ mesaj: String) {
        hata = mesaj
        istekAni = nil
    }

    mutating func istekTaninmadi() {
        desteklenmiyor = true
        istekAni = nil
    }

    /// Oturumlar tmux'a aittir, servisle birlikte kapanmaz; liste yerinde kalır. Yeni açılan
    /// servis başka sürüm olabilir, ona yeniden sorulur.
    mutating func servisKapandi() {
        desteklenmiyor = false
        istekAni = nil
    }
}

/// Panelde oturumların yerinde ne durduğu.
enum OturumBolumu: Equatable {
    case gizli
    case yukleniyor
    case tmuxYok
    case hata(HataMetni)
    case liste([Oturum])
}

/// Oturumlar bölümünde açılan ek; aynı anda yalnızca biri açıktır.
enum OturumEki: Equatable {
    case adVer(hata: String?)
    case bitirmeOnayi(OturumAdi)
    /// Var olan oturuma ad verilen alan.
    case yeniAd(OturumAdi, hata: String?)
    case uyari(CihazUyarisi)
}

/// Servise yollanan, listeye yansıması beklenen ad değişikliği.
struct Adlandirma: Equatable {
    let ad: OturumAdi
    let an: Date
}

/// Servisten açılması istenen, yanıtı beklenen oturum.
struct AcilanOturum: Equatable {
    /// Bu süre içinde yanıtlanmayan istek düşmüş sayılır; "açılıyor" yazısı asılı kalmasın.
    static let sabir: TimeInterval = 15

    /// Kullanıcı ad vermediyse `nil`.
    let ad: OturumAdi?
    let an: Date
}
