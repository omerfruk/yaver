import Foundation

/// Servisi ayakta tutar ve arayüzle servis arasında ileti taşır.
@MainActor
final class ServisYoneticisi {
    /// Ayarı değiştirip pencereye dönen kullanıcı sonucu beklemeden görsün.
    static let kurulumAraligi: Duration = .seconds(2)

    private let durum: UygulamaDurumu
    private let yoluBul: () -> URL?
    private var yenidenBaslatma: YenidenBaslatma
    private var surec: ServisSureci?
    private var dongu: Task<Void, Never>?
    private var kapatildi = false
    private var sonYazilanHata: String?
    private let yoklama: Yoklama
    private let pencereYoklamasi: Yoklama
    private let kurulumYoklamasi: Yoklama
    private let girisDeposu: any GirisDeposu
    /// Anahtar Zinciri işleri sırayla ve arayüzü bekletmeden yürür: saklama bitmeden okuma başlamaz.
    private let girisKuyrugu = DispatchQueue(label: "com.omerfruk.yaver.giris-deposu")
    /// Bu Mac'in telefonda duracak resmi. Sistem gerçeğini geç yükleyebildiği için sonradan değişebilir.
    var buMacGorseli: Data? {
        didSet { if buMacGorseli != oldValue, durum.servisHazir { gorseliYolla() } }
    }
    /// İstenen oturum hazır olunca adıyla çağrılır.
    var oturumAcildi: (String) -> Void = { _ in }
    /// İstenen ajan Orca'da öne gelince bulunduğu Mac'in kimliğiyle çağrılır.
    var ajanGosterildi: (String) -> Void = { _ in }

    init(
        durum: UygulamaDurumu,
        yenidenBaslatma: YenidenBaslatma = YenidenBaslatma(),
        yoklama: Yoklama = Yoklama(aralik: .seconds(10)),
        pencereYoklamasi: Yoklama = Yoklama(aralik: .seconds(10)),
        kurulumYoklamasi: Yoklama = Yoklama(aralik: kurulumAraligi),
        girisDeposu: any GirisDeposu = KayitsizGirisDeposu(),
        yoluBul: @escaping () -> URL? = { ServisYolu.bul() }
    ) {
        self.durum = durum
        self.yenidenBaslatma = yenidenBaslatma
        self.yoklama = yoklama
        self.pencereYoklamasi = pencereYoklamasi
        self.kurulumYoklamasi = kurulumYoklamasi
        self.girisDeposu = girisDeposu
        self.yoluBul = yoluBul
    }

    /// Uygulama açılışında ve "Yeniden Dene" düğmesinde çağrılır.
    func baslat() {
        guard dongu == nil, !kapatildi else { return }
        yenidenBaslatma.sifirla()
        durum.servis = .baslatiliyor
        dongu = Task {
            await ayaktaTut()
            dongu = nil
        }
    }

    func erisimiDegistir(_ acik: Bool) {
        guard durum.servisHazir else { return }
        durum.erisimIstendi(acik)
        gonder(.erisim(acik: acik))
    }

    /// - Parameter id: Bağlı cihazın kimliği; `nil` bütün bağlantıları keser.
    func baglantiyiKes(_ id: String?) {
        guard durum.servisHazir else { return }
        durum.kesmeIstendi(id)
        gonder(.baglantilariKes(id: id))
    }

    /// - Parameter ad: Kullanıcının verdiği ad; `nil` ise servis verir.
    func oturumAc(_ ad: OturumAdi? = nil) {
        guard durum.oturumAcilabilir else { return }
        durum.oturumAcmaIstendi(ad)
        gonder(.oturumAc(ad: ad))
    }

    /// Ad alanına yazılan metinle açar. Kullanılamayan ad servise gitmez, alan nedeniyle açık kalır.
    func oturumAc(yazilan metin: String) {
        let ad = metin.trimmingCharacters(in: .whitespacesAndNewlines)
        if ad.isEmpty {
            oturumAc()
        } else if let gecerli = OturumAdi(ad), !durum.oturumVar(gecerli) {
            oturumAc(gecerli)
        } else {
            durum.oturumEki = .adVer(hata: OturumAdi.kusur(ad) ?? "Bu adda bir oturum zaten açık.")
        }
    }

    func oturumuBitir(_ oturum: Oturum) {
        guard durum.servisHazir, oturum.bizim else { return }
        durum.bitirmeIstendi(oturum.ad)
        gonder(.oturumBitir(ad: oturum.ad))
    }

    /// Alana yazılan metni oturuma ad verir. Kullanılamayan ad servise gitmez, alan nedeniyle açık kalır.
    func oturumuAdlandir(_ oturum: Oturum, yazilan metin: String) {
        guard durum.servisHazir, oturum.bizim, durum.adlandirilan == nil else { return }
        let yeni = metin.trimmingCharacters(in: .whitespacesAndNewlines)
        if yeni == oturum.id {
            durum.oturumEki = nil
        } else if let gecerli = OturumAdi(yeni), !durum.oturumVar(gecerli) {
            durum.adlandirmaIstendi(oturum.ad)
            gonder(.oturumAdlandir(ad: oturum.ad, yeni: gecerli))
        } else {
            durum.oturumEki = .yeniAd(oturum.ad, hata: OturumAdi.kusur(yeni) ?? "Bu adda bir oturum zaten açık.")
        }
    }

    func ajaniGoster(_ satir: AjanSatiri) {
        guard durum.servisHazir, durum.gosterilenAjan == nil else { return }
        durum.ajanGostermeIstendi(satir.id)
        gonder(.ajanGoster(cihaz: satir.buradaMi ? nil : satir.cihazID, id: satir.ajan.id))
    }

    /// Ayarlar'daki "Unut". Sonraki bağlantıda telefon adı ve parolayı yeniden sorar.
    func ekranGirisiniUnut() {
        depoda({ $0.sil() ? nil : $0.kullanici() }) { [weak self] kalan in self?.girisiBildir(kalan) }
    }

    /// Anahtar Zinciri'ndeki işi sırasıyla yapar, sonucu arayüzün iş parçacığına getirir.
    private func depoda<T: Sendable>(_ is_: @escaping @Sendable (any GirisDeposu) -> T, sonra: @escaping @MainActor (T) -> Void) {
        girisKuyrugu.async { [girisDeposu] in
            let sonuc = is_(girisDeposu)
            Task { @MainActor in sonra(sonuc) }
        }
    }

    /// Servis kaydın varlığını yalnızca buradan öğrenir; söylenmezse telefon hep parola sorar.
    private func girisiBildir(_ kullanici: String?) {
        durum.ekranGirisiDegisti(kullanici)
        gonder(.ekranGirisi(kayitli: kullanici != nil))
    }

    /// Parola kayda ve `durum`'a girmez: Anahtar Zinciri ile servis arasında yalnızca buradan geçer.
    private func girisIletisiniIsle(_ ileti: GelenIleti) {
        switch ileti {
        case .ekranGirisiIste(let istek):
            depoda({ $0.oku() }) { [weak self] giris in self?.gonder(.ekranGirisiYaniti(istek: istek, giris: giris)) }
        case .ekranGirisiSakla(let giris):
            depoda({ $0.yaz(giris) ? giris.kullanici : nil }) { [weak self] kullanici in self?.girisiBildir(kullanici) }
        case .ekranGirisiSil:
            // Silinemese de "kayıt yok" denir: geçmeyen parola bir daha denenmemelidir.
            depoda({ _ = $0.sil() }) { [weak self] in self?.girisiBildir(nil) }
        default:
            break
        }
    }

    /// Panel ekrana gelince: eski liste zaten görünür, yenisi hemen istenir.
    func panelAcildi(halaAcik: @escaping () -> Bool = { true }) {
        yoklama.basla(
            halaAcik: halaAcik, iste: { [weak self] in self?.listeleriIste() },
            bitti: { [weak self] in self?.panelKapandi() })
    }

    func panelKapandi() {
        yoklama.dur()
        durum.panelKapandi()
    }

    /// Ana pencere açılınca ve öne her gelişinde çağrılır; ikisinde de listeler hemen istenir.
    /// Panelden ayrı yoklanır: biri kapanınca öbürünün listesi donmasın.
    /// - Parameter ortulu: Pencere açık ama hiçbir yeri görünmüyor; günlerce arkada kalabilir.
    func pencereAcildi(halaAcik: @escaping () -> Bool, ortulu: @escaping () -> Bool) {
        guard !pencereYoklamasi.acik else { return listeleriIste() }
        pencereYoklamasi.basla(
            halaAcik: halaAcik, iste: { [weak self] in if !ortulu() { self?.listeleriIste() } },
            bitti: { [weak self] in self?.pencereKapandi() })
    }

    func pencereKapandi() { pencereYoklamasi.dur() }

    /// Kurulum sayfası açılınca ve pencere öne her gelişinde çağrılır; ikisinde de hemen denetler.
    /// - Parameter ortulu: O sürede denetlenmez, çünkü her denetim bir `sshd` başlatır.
    func kurulumSayfasiAcildi(halaAcik: @escaping () -> Bool = { true }, ortulu: @escaping () -> Bool = { false }) {
        guard !kurulumYoklamasi.acik else { return kurulumuDenetle() }
        kurulumYoklamasi.basla(
            halaAcik: halaAcik, iste: { [weak self] in if !ortulu() { self?.kurulumuDenetle() } },
            bitti: { [weak self] in self?.kurulumSayfasiKapandi() })
    }

    func kurulumSayfasiKapandi() {
        kurulumYoklamasi.dur()
        durum.kurulumSayfasiKapandi()
    }

    private func kurulumuDenetle() {
        if durum.kurulumIstendi() { gonder(.kurulumDenetle) }
    }

    private func gorseliYolla() {
        if let buMacGorseli { gonder(.cihazGorseli(png: buMacGorseli)) }
    }

    private func listeleriIste() {
        if durum.cihazlarIstendi() { gonder(.cihazlariIste) }
        if durum.oturumlarIstendi() { gonder(.oturumlariIste) }
        if durum.ajanlarIstendi() { gonder(.ajanlariIste) }
    }

    func gonder(_ ileti: GidenIleti) {
        guard let surec else { return }
        do {
            surec.yaz(try ileti.satir())
        } catch {
            Kayit.servis.error("İleti yazılamadı: \(error)")
        }
    }

    /// Uygulama çıkarken çağrılır; servis kapanana (ya da zorla kapatılana) dek döner.
    func kapat() async {
        kapatildi = true
        dongu?.cancel()
        await surec?.kapat()
    }

    private func ayaktaTut() async {
        while !kapatildi {
            guard let yol = yoluBul() else {
                Kayit.servis.error("yaver-servis bulunamadı")
                durum.servis = .baslatilamadi(
                    neden: "Yaver’in arka plan servisi bulunamadı. Uygulamayı yeniden kur.")
                return
            }
            let saglamCalisma = await birKezCalistir(yol)
            if kapatildi { return }
            durum.servisKapandi()

            switch yenidenBaslatma.kapandi(saglamCalisma: saglamCalisma) {
            case .bekle(let sure, let deneme):
                durum.servis = .yenidenBaslatiliyor(deneme: deneme, enCok: yenidenBaslatma.enCok)
                try? await Task.sleep(for: sure)
            case .vazgec:
                Kayit.servis.error("Yeniden başlatma hakkı bitti")
                durum.servis = .baslatilamadi(neden: "Yaver’in arka plan servisi art arda kapandı. Yeniden dene; düzelmezse uygulamayı yeniden kur.")
                return
            }
        }
    }

    /// Süreç bitene dek bekler. Hazır olduktan sonra ne kadar çalıştığını döndürür.
    private func birKezCalistir(_ yol: URL) async -> Duration {
        let surec: ServisSureci
        do {
            surec = try ServisSureci(yol: yol)
        } catch {
            Kayit.servis.error("Servis açılamadı: \(error)")
            return .zero
        }
        self.surec = surec
        defer { self.surec = nil }
        Kayit.servis.info("Servis açıldı, süreç \(surec.kimlik)")

        var cikti = SatirBolucu()
        var hataCiktisi = SatirBolucu()
        var hazirAni: ContinuousClock.Instant?

        for await olay in surec.olaylar {
            switch olay {
            case .cikti(let parca):
                for satir in cikti.ekle(parca) {
                    isle(satir)
                    if hazirAni == nil, durum.servisHazir { hazirAni = .now }
                }
            case .hataCiktisi(let parca):
                for satir in hataCiktisi.ekle(parca) {
                    Kayit.servis.debug("stderr: \(String(decoding: satir, as: UTF8.self))")
                }
            case .bitti(let aciklama):
                Kayit.servis.notice("Servis kapandı: \(aciklama, privacy: .public)")
            }
        }
        return hazirAni.map { .now - $0 } ?? .zero
    }

    /// Tek bir bozuk satır bağlantıyı düşürmez: kaydedilir, geçilir.
    private func isle(_ satir: Data) {
        do {
            let ileti = try GelenIleti(satir: satir)
            if case .bilinmeyen(let tip) = ileti {
                Kayit.servis.notice("Bilinmeyen ileti atlandı: \(tip, privacy: .public)")
            }
            if case .hata(let mesaj, let istek) = ileti, mesaj != sonYazilanHata {
                // Açık pencere listeleri birkaç saniyede bir ister; süren hata her seferinde yazılmasın.
                sonYazilanHata = mesaj
                Kayit.servis.error("Servis hata bildirdi (\(istek ?? "istek yok", privacy: .public)): \(mesaj)")
            }
            let onceki = (hazir: durum.servisHazir, asama: durum.erisim.asama)
            if case .oturumAcildi(let ad) = ileti, durum.oturumBekleniyor(ad) { oturumAcildi(ad) }
            if case .ajanGosterildi(let cihaz, let id, let burada) = ileti,
               let mac = durum.gosterenMac(cihaz: cihaz, id: id, burada: burada) { ajanGosterildi(mac) }
            durum.isle(ileti)
            girisIletisiniIsle(ileti)
            // Yeni açılan servis kaydı ve resmi bilmez; her açılışta yeniden söylenir.
            if !onceki.hazir, durum.servisHazir {
                gorseliYolla()
                depoda({ $0.kullanici() }) { [weak self] kullanici in self?.girisiBildir(kullanici) }
            }
            // Servis yeni geldiyse ya da Tailscale açılıp kapandıysa ekrandakiler de değişmiştir;
            // sıradaki yoklama beklenmez.
            if onceki != (durum.servisHazir, durum.erisim.asama) {
                if yoklama.acik || pencereYoklamasi.acik { listeleriIste() }
                if kurulumYoklamasi.acik { kurulumuDenetle() }
            }
        } catch {
            Kayit.servis.error("Bozuk satır atlandı (\(satir.count) bayt): \(error)")
        }
    }
}
