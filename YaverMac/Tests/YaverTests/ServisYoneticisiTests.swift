import Foundation
import Testing
@testable import Yaver

/// Gerçek alt süreçlerle dener; servis yerine küçük bir kabuk betiği çalışır.
@MainActor
final class ServisYoneticisiTests {
    private let klasor: URL
    private let durum = UygulamaDurumu()

    init() throws {
        klasor = FileManager.default.temporaryDirectory.appending(path: "yaver-test-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: klasor, withIntermediateDirectories: true)
    }

    deinit {
        try? FileManager.default.removeItem(at: klasor)
    }

    private var acilislar: [Int32] {
        let metin = (try? String(contentsOf: klasor.appending(path: "acilislar"), encoding: .utf8)) ?? ""
        return metin.split(separator: "\n").compactMap { Int32($0) }
    }

    private func yonetici(
        _ betik: String, beklemeler: [Duration] = Array(repeating: .milliseconds(10), count: 5),
        yoklama: Yoklama = Yoklama(aralik: .seconds(10)), pencereYoklamasi: Yoklama = Yoklama(aralik: .seconds(10)),
        kurulumYoklamasi: Yoklama = Yoklama(aralik: ServisYoneticisi.kurulumAraligi)
    ) throws -> ServisYoneticisi {
        let yol = klasor.appending(path: "servis")
        try "#!/bin/sh\necho $$ >> '\(klasor.path)/acilislar'\n\(betik)\n".write(to: yol, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: yol.path)
        return ServisYoneticisi(
            durum: durum, yenidenBaslatma: YenidenBaslatma(beklemeler: beklemeler, saglamSure: .seconds(60)),
            yoklama: yoklama, pencereYoklamasi: pencereYoklamasi, kurulumYoklamasi: kurulumYoklamasi, yoluBul: { yol })
    }

    private func bekle(_ aciklama: Comment, _ kosul: () -> Bool) async throws {
        // Üst sınır cömert: yüklü koşucuda art arda süreç açmak saniyeler sürüyor. Koşul tutunca
        // hemen dönüldüğü için geçen testler yavaşlamaz.
        let sonAn = ContinuousClock.now + .seconds(60)
        while !kosul() {
            guard ContinuousClock.now < sonAn else {
                Issue.record("Zaman doldu: \(aciklama)")
                return
            }
            try await Task.sleep(for: .milliseconds(10))
        }
    }

    private func yasiyor(_ kimlik: Int32) -> Bool { kill(kimlik, 0) == 0 }

    private static let hazir = #"echo '{"tip":"durum","erisim":false,"adres":"","bagliSayisi":0}'"#
    /// stdin kapanana dek bekler; `erisim` gelince yeni durumu yazar.
    private static let dinle = #"""
        while read -r satir; do
          case "$satir" in *'"acik":true'*) echo '{"tip":"durum","erisim":true,"adres":"https://ornek-mac.tail1234.ts.net:7443"}';; esac
        done
        """#

    @Test func iletilerIkiYondeDeGider() async throws {
        let servis = try yonetici(Self.hazir + "\n" + Self.dinle)
        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        servis.erisimiDegistir(true)
        try await bekle("erişim açık") { durum.erisim.erisim }
        #expect(durum.erisim.adres == "https://ornek-mac.tail1234.ts.net:7443")

        await servis.kapat()
        #expect(acilislar.count == 1)
        #expect(!yasiyor(acilislar[0]))
    }

    /// Bağlı cihaz listesi gelir, kesme isteği kimliğiyle gider; yeni liste bekleyişi bitirir.
    @Test func bagliCihazIletileri() async throws {
        let servis = try yonetici(Self.hazir + #"""

            while read -r satir; do
              echo "$satir" >> "$(dirname "$0")/gelenler"
              case "$satir" in
                *erisim*) echo '{"tip":"durum","erisim":true,"erisimDurumu":"acik","adres":"https://ornek-mac.tail1234.ts.net:7443","bagliSayisi":1}'
                  echo '{"tip":"bagliCihazlar","cihazlar":[{"id":"a1","ad":"ornek-iphone","isletimSistemi":"iOS","baglantilar":[{"tur":"ekran"}]}]}';;
                *baglantilariKes*) echo '{"tip":"bagliCihazlar","cihazlar":[]}'
                  echo '{"tip":"durum","erisim":true,"erisimDurumu":"acik","adres":"https://ornek-mac.tail1234.ts.net:7443"}';;
              esac
            done
            """#)
        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        servis.erisimiDegistir(true)
        try await bekle("bağlı") { durum.bagliCihazlar.map(\.id) == ["a1"] }
        servis.baglantiyiKes("a1")
        #expect(durum.kesilenler == ["a1"])
        try await bekle("kesildi") { durum.kesilenler.isEmpty && durum.erisim.bagliSayisi == 0 }
        #expect(durum.bagliCihazlar.isEmpty)
        await servis.kapat()

        let gelenler = try String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
        // Uygulama, servis hazır olunca uzak ekran girişinin kayıtlı olup olmadığını da söyler; o
        // ileti Anahtar Zinciri'ne bakıldıktan sonra gider ve sırası bu akıştan bağımsızdır.
        #expect(gelenler.split(separator: "\n").filter { !$0.contains("ekranGirisi") } == [
            #"{"acik":true,"tip":"erisim"}"#, #"{"id":"a1","tip":"baglantilariKes"}"#,
        ])
    }

    /// Liste yalnızca panel açıkken istenir; servis panel açıkken hazır olursa yoklama beklenmez.
    @Test func cihazlarYalnizcaPanelAcikkenIstenir() async throws {
        let saat = SahteSaat()
        let servis = try yonetici(
            Self.hazir + #"""

                while read -r satir; do
                  echo "$satir" >> "$(dirname "$0")/gelenler"
                  case "$satir" in
                    *cihazlariIste*) echo '{"tip":"cihazlar","cihazlar":[{"id":"1","ad":"ev-mini"}]}';;
                    *oturumlariIste*) echo '{"tip":"oturumlar","tmux":false}';;
                    *baglantilariKes*) echo '{"tip":"hata","mesaj":"Bilinmeyen ileti tipi."}';;
                    *erisim*) echo '{"tip":"durum","erisim":true,"erisimDurumu":"acik"}';;
                  esac
                done
                """#,
            yoklama: Yoklama(aralik: .seconds(10), uyku: { await saat.uyu($0) }))
        func gelenler() -> [Substring] {
            let metin = try? String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
            return (metin ?? "").split(separator: "\n")
        }
        func istekSayisi() -> Int {
            let sayilar = ["cihazlariIste", "oturumlariIste"].map { tip in gelenler().count { $0 == "{\"tip\":\"\(tip)\"}" } }
            // İki liste hep birlikte istenir; biri ayrı düşerse sayı hiçbir beklentiye uymaz.
            return sayilar[0] == sayilar[1] ? sayilar[0] : -1
        }
        func yanitlandi() -> Bool { !durum.cihazListesi.istekBekliyor && !durum.oturumListesi.istekBekliyor }

        servis.panelAcildi()
        servis.baslat()
        try await bekle("servis hazır olunca liste") { durum.cihazListesi.cihazlar?.count == 1 && yanitlandi() }
        #expect(istekSayisi() == 1)
        #expect(durum.oturumBolumu == .tmuxYok)
        await saat.ilerlet()
        try await bekle("aralıkla yenileme") { istekSayisi() == 2 && yanitlandi() }

        servis.panelKapandi()
        await saat.ilerlet()
        servis.erisimiDegistir(true)
        try await bekle("erişim") { durum.erisim.asama == .acik }
        // Aynı borudan sırayla geçen bu ileti, arada gizli bir istek gitmediğini gösterir.
        servis.baglantiyiKes("a1")
        #expect(durum.kesilenler == ["a1"])
        try await bekle("yanıt") { durum.sonHata == "Bilinmeyen ileti tipi." }
        #expect(durum.kesilenler.isEmpty)
        #expect(gelenler().last == #"{"id":"a1","tip":"baglantilariKes"}"#)
        #expect(istekSayisi() == 2)

        servis.panelAcildi()
        try await bekle("yeniden açılınca") { istekSayisi() == 3 && yanitlandi() }
        servis.panelKapandi()
        await servis.kapat()
        await saat.ilerlet()
    }

    /// Her denetim 22 numaralı kapıya bir bağlantı açar: yalnızca pencere açık ve görünürken gider.
    /// Servis resmi hatırlamaz: her açılışta ve resim değişince yeniden yollanır.
    @Test func buMacinResmiServiseYollanir() async throws {
        let servis = try yonetici(
            Self.hazir + #"""

                while read -r satir; do echo "$satir" >> "$(dirname "$0")/gelenler"; done
                """#)
        func gelenler() -> [String] {
            let metin = try? String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
            return (metin ?? "").split(separator: "\n").filter { $0.contains("cihazGorseli") }.map(String.init)
        }
        servis.buMacGorseli = Data([1])
        #expect(gelenler().isEmpty, "servis hazır olmadan gitmez")
        servis.baslat()
        try await bekle("ilk resim") { gelenler() == [#"{"png":"AQ==","tip":"cihazGorseli"}"#] }
        servis.buMacGorseli = Data([1])
        servis.buMacGorseli = Data([2])
        try await bekle("yeni resim") { gelenler().count == 2 }
        #expect(gelenler().last == #"{"png":"Ag==","tip":"cihazGorseli"}"#)
        await servis.kapat()
    }

    /// Pencere açıkken kapanan panel listeyi dondurmaz; örtülü pencere de boşuna sormaz.
    @Test func pencereListeleriPaneldenAyriTazeler() async throws {
        let saat = SahteSaat()
        let servis = try yonetici(
            Self.hazir + #"""

                while read -r satir; do
                  echo "$satir" >> "$(dirname "$0")/gelenler"
                  case "$satir" in *cihazlariIste*) echo '{"tip":"cihazlar","cihazlar":[]}'; echo '{"tip":"yanitlandi"}';; esac
                done
                """#,
            pencereYoklamasi: Yoklama(aralik: .seconds(10), uyku: { await saat.uyu($0) }))
        func istek() -> Int {
            let metin = try? String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
            return (metin ?? "").split(separator: "\n").count { $0.contains("cihazlariIste") }
        }
        func yanitlansin(_ sayi: Int) async throws {
            try await bekle("\(sayi). istek") { istek() == sayi && !durum.cihazListesi.istekBekliyor }
        }
        var acik = true, ortulu = false
        func ac() { servis.pencereAcildi(halaAcik: { acik }, ortulu: { ortulu }) }

        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        ac()
        try await yanitlansin(1)
        servis.panelAcildi()
        try await yanitlansin(2)
        servis.panelKapandi()
        await saat.ilerlet()
        try await yanitlansin(3)
        ortulu = true
        await saat.ilerlet()
        #expect(!durum.cihazListesi.istekBekliyor, "örtülüyken istek gitmez")
        ortulu = false
        ac()
        try await yanitlansin(4)
        acik = false
        await saat.ilerlet()
        #expect(!durum.cihazListesi.istekBekliyor)
        #expect(istek() == 4)
        await servis.kapat()
    }

    @Test func kurulumYalnizcaPencereAcikkenDenetlenir() async throws {
        let saat = SahteSaat()
        let servis = try yonetici(
            Self.hazir + #"""

                while read -r satir; do
                  echo "$satir" >> "$(dirname "$0")/gelenler"
                  case "$satir" in
                    *kurulumDenetle*) echo '{"tip":"kurulum","maddeler":[{"id":"tailscale","baslik":"Tailscale kurulu","durum":"tamam","zorunlu":true}]}'
                      echo '{"tip":"yanitlandi"}';;
                    *baglantilariKes*) echo '{"tip":"hata","mesaj":"son"}';;
                    *erisim*) echo '{"tip":"durum","erisim":true,"erisimDurumu":"acik"}';;
                  esac
                done
                """#,
            kurulumYoklamasi: Yoklama(aralik: ServisYoneticisi.kurulumAraligi, uyku: { await saat.uyu($0) }))
        func istek() -> Int {
            let metin = try? String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
            return (metin ?? "").split(separator: "\n").count { $0 == #"{"tip":"kurulumDenetle"}"# }
        }
        /// Aynı borudan sırayla geçen bu ileti, arada gizli bir istek gitmediğini gösterir.
        func boruBosalsin() async throws {
            durum.sonHata = nil
            servis.baglantiyiKes(nil)
            try await bekle("boru") { durum.sonHata == "son" }
        }
        var ortulu = false
        func ac() { servis.kurulumSayfasiAcildi(ortulu: { ortulu }) }

        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        servis.panelAcildi()
        try await boruBosalsin()
        #expect(istek() == 0, "panel denetletmez")
        servis.panelKapandi()

        ac()
        try await bekle("açılınca hemen") { istek() == 1 && durum.kurulumHazir }
        await saat.ilerlet()
        try await bekle("aralıkla") { istek() == 2 }
        #expect(saat.sureler.allSatisfy { $0 == .seconds(2) })
        try await boruBosalsin()
        ac()
        try await bekle("öne gelince beklemeden") { istek() == 3 }
        try await boruBosalsin()
        servis.erisimiDegistir(true)
        try await bekle("durum değişince beklemeden") { istek() == 4 }
        try await boruBosalsin()

        ortulu = true
        await saat.ilerlet()
        try await boruBosalsin()
        #expect(istek() == 4, "örtülü pencere denetletmez")
        ortulu = false

        servis.kurulumSayfasiKapandi()
        await saat.ilerlet()
        await saat.ilerlet()
        servis.erisimiDegistir(true)
        try await bekle("erişim yanıtı") { durum.istenenErisim == nil }
        try await boruBosalsin()
        #expect(istek() == 4, "kapalı pencere denetletmez")
        ac()
        try await bekle("yeniden açılınca") { istek() == 5 }
        servis.kurulumSayfasiKapandi()
        await servis.kapat()
        await saat.ilerlet()
    }

    /// Oturumu servis açar, terminali uygulama; istenmeden gelen "açıldı" pencere açmaz.
    @Test func oturumIletileri() async throws {
        // Yüklü koşucuda test on saniyeyi aşar; gerçek saatle panel listeyi bir kez daha isterdi.
        let saat = SahteSaat()
        let servis = try yonetici(Self.hazir + #"""

            echo '{"tip":"oturumAcildi","ad":"istenmeyen"}'
            while read -r satir; do
              echo "$satir" >> "$(dirname "$0")/gelenler"
              case "$satir" in
                *oturumlariIste*) echo '{"tip":"oturumlar","tmux":true,"tmuxYolu":"/t","oturumlar":[{"ad":"a","bizim":true},{"ad":"b"}]}';;
                *derleme*) echo '{"tip":"oturumAcildi","ad":"derleme"}';;
                *oturumAdlandir*) echo '{"tip":"oturumlar","tmux":true,"tmuxYolu":"/t","oturumlar":[{"ad":"yeni","bizim":true},{"ad":"b"}]}';;
                *oturumAc*) echo '{"tip":"oturumAcildi","ad":"oturum-1"}'; echo '{"tip":"oturumAcildi","ad":"oturum-1"}';;
                *oturumBitir*) echo '{"tip":"oturumlar","tmux":true,"tmuxYolu":"/t","oturumlar":[{"ad":"b"}]}';;
              esac
            done
            """#, yoklama: Yoklama(aralik: .seconds(10), uyku: { await saat.uyu($0) }))
        var acilanlar: [String] = []
        servis.oturumAcildi = { acilanlar.append($0) }
        servis.panelAcildi()
        servis.baslat()
        servis.oturumAc()  // liste gelmeden istek gitmez
        try await bekle("liste") { durum.oturumListesi.oturumlar?.count == 2 }
        servis.oturumAc()
        servis.oturumAc()  // yanıt beklenirken ikinci istek gitmez
        try await bekle("adsız oturum") { acilanlar == ["oturum-1"] }

        for (yazilan, hata) in [
            ("iş 1", "Boşluk kullanılamaz. Yerine tire yaz."), ("-x", "Ad tireyle başlayamaz."),
            (" a ", "Bu adda bir oturum zaten açık."),
        ] {
            servis.oturumAc(yazilan: yazilan)
            #expect(durum.oturumEki == .adVer(hata: hata))
            #expect(durum.acilanOturum == nil)
        }
        servis.oturumAc(yazilan: " derleme ")
        try await bekle("adlı oturum") { acilanlar.count == 2 }

        var oturumlar = try #require(durum.oturumListesi.oturumlar)
        servis.oturumuAdlandir(oturumlar[1], yazilan: "yeni")  // bizim değil: istek gitmez
        #expect(durum.adlandirilan == nil && durum.oturumEki == nil)
        for (yazilan, hata) in [("iş 1", "Boşluk kullanılamaz. Yerine tire yaz."), ("", "Bir ad yaz."), ("b", "Bu adda bir oturum zaten açık.")] {
            servis.oturumuAdlandir(oturumlar[0], yazilan: yazilan)
            #expect(durum.oturumEki == .yeniAd(oturumlar[0].ad, hata: hata))
            #expect(durum.adlandirilan == nil)
        }
        servis.oturumuAdlandir(oturumlar[0], yazilan: " yeni ")
        servis.oturumuAdlandir(oturumlar[0], yazilan: "baska")  // yanıt beklenirken ikinci istek gitmez
        try await bekle("yeni ad") { durum.oturumListesi.oturumlar?.map(\.id) == ["b", "yeni"] }
        #expect(durum.adlandirilan == nil && durum.oturumEki == nil)
        oturumlar = try #require(durum.oturumListesi.oturumlar).sorted { $0.bizim && !$1.bizim }
        servis.oturumuBitir(oturumlar[1])  // bizim değil: istek gitmez
        #expect(durum.bitirilenler.isEmpty)
        servis.oturumuBitir(oturumlar[0])
        #expect(durum.bitirilenler.count == 1)
        try await bekle("bitti") { durum.oturumListesi.oturumlar?.count == 1 }
        #expect(durum.bitirilenler.isEmpty)
        servis.oturumAc(yazilan: "  ")
        try await bekle("boş ad") { acilanlar.count == 3 }
        servis.panelKapandi()
        await servis.kapat()
        await saat.ilerlet()

        #expect(acilanlar == ["oturum-1", "derleme", "oturum-1"])
        let gelenler = try String(contentsOf: klasor.appending(path: "gelenler"), encoding: .utf8)
        #expect(gelenler.split(separator: "\n").filter { $0.contains("oturum") } == [
            #"{"tip":"oturumlariIste"}"#, #"{"tip":"oturumAc"}"#, #"{"ad":"derleme","tip":"oturumAc"}"#,
            #"{"ad":"a","tip":"oturumAdlandir","yeni":"yeni"}"#, #"{"ad":"yeni","tip":"oturumBitir"}"#, #"{"tip":"oturumAc"}"#,
        ])
    }

    @Test func bozukVeBilinmeyenSatirlarAtlanir() async throws {
        let servis = try yonetici(#"echo 'panic: {'; echo '{"tip":"yeni"}'; printf '{"tip":"du'; sleep 0.1; printf 'rum","erisim":true}\n'"# + "\n" + Self.dinle)
        servis.baslat()
        try await bekle("hazır") { durum.erisim.erisim }
        await servis.kapat()
        #expect(acilislar.count == 1)
    }

    @Test func oldurulenServisGeriGelir() async throws {
        let servis = try yonetici(Self.hazir + "\n" + Self.dinle)
        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        durum.isle(.bagliCihazlar([BagliCihaz(id: "a1", ad: "ornek-iphone")]))
        kill(acilislar[0], SIGKILL)
        try await bekle("yeni süreç") { acilislar.count == 2 && durum.servisHazir }
        #expect(acilislar[0] != acilislar[1])
        #expect(durum.bagliListesi.isEmpty, "eski sürecin bağlantıları onunla kapandı")
        await servis.kapat()
        #expect(!yasiyor(acilislar[1]))
    }

    @Test func surekliOlenServisBesDenemedenSonraBirakilir() async throws {
        let servis = try yonetici(#"echo '{"tip":"hata","mesaj":"port açılamadı"}'; exit 1"#)
        servis.baslat()
        try await bekle("vazgeçme") { if case .baslatilamadi = durum.servis { true } else { false } }
        #expect(acilislar.count == 6)
        // Kapanmadan hemen önce yazılan neden kaybolmamalı.
        #expect(durum.sonHata == "port açılamadı")

        servis.baslat()
        try await bekle("yeniden dene") { acilislar.count == 12 }
        await servis.kapat()
    }

    @Test func beklerkenKapatilincaYenidenAcilmaz() async throws {
        let servis = try yonetici("exit 1", beklemeler: [.seconds(30)])
        servis.baslat()
        try await bekle("bekleme") { durum.servis == .yenidenBaslatiliyor(deneme: 1, enCok: 1) }
        await servis.kapat()
        try await Task.sleep(for: .milliseconds(100))
        #expect(acilislar.count == 1)
    }

    /// stdin kapanınca durmayan ve SIGTERM'i yok sayan servis de geride kalmamalı.
    @Test func inatciServisZorlaKapatilir() async throws {
        let servis = try yonetici("trap '' TERM\n" + Self.hazir + "\nwhile :; do sleep 0.1; done")
        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        await servis.kapat()
        #expect(!yasiyor(acilislar[0]))
    }

    /// Okuyucusu kalmamış boruya yazmak SIGPIPE üretir; önlenmezse bu test bütün süreci düşürür.
    @Test func girdisiniKapatanServiseYazmakUygulamayiDusurmez() async throws {
        let servis = try yonetici("exec 0<&-\n" + Self.hazir + "\nwhile :; do sleep 0.1; done")
        servis.baslat()
        try await bekle("hazır") { durum.servisHazir }
        servis.erisimiDegistir(true)
        try await Task.sleep(for: .milliseconds(200))
        #expect(durum.servisHazir)
        await servis.kapat()
        #expect(!yasiyor(acilislar[0]))
    }

    @Test func ikiliYoksaAciklamaGosterilir() async throws {
        let servis = ServisYoneticisi(durum: durum, yoluBul: { nil })
        servis.baslat()
        try await bekle("durum") { if case .baslatilamadi = durum.servis { true } else { false } }
    }
}
