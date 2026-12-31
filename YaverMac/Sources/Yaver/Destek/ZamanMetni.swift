import Foundation

/// Arayüzdeki zaman metinleri. Arayüz yalnızca Türkçe olduğu için sistemin dilinden
/// bağımsızdır; saat, takvim ve şimdiki an testlerde verilebilir.
struct ZamanMetni {
    var takvim = Calendar.current

    /// Cümle içinde kullanılır: "Son bağlantı: dün 18.40".
    func goreli(_ an: Date, simdi: Date) -> String {
        // Servisin saniyesi yuvarlandığı için an birazcık ileride olabilir.
        let saniye = simdi.timeIntervalSince(an)
        if saniye < 60 { return "şimdi" }
        if saniye < 3600 { return "\(Int(saniye / 60)) dk önce" }
        if takvim.isDate(an, inSameDayAs: simdi) { return "\(Int(saniye / 3600)) saat önce" }
        if let dun = takvim.date(byAdding: .day, value: -1, to: simdi), takvim.isDate(an, inSameDayAs: dun) {
            let saat = takvim.dateComponents([.hour, .minute], from: an)
            return String(format: "dün %02d.%02d", saat.hour ?? 0, saat.minute ?? 0)
        }
        return tarih(an, simdi: simdi)
    }

    /// Tek başına duran satır: "3 saat önce görüldü". Eski tarih ayın adına göre ek
    /// isterdi ("Kasım’da", "Mart’ta"), bu yüzden cümlesi başkadır: "Son görülme: 18 Kasım".
    func goruldu(_ an: Date, simdi: Date) -> String {
        let zaman = goreli(an, simdi: simdi)
        if zaman == tarih(an, simdi: simdi) { return "Son görülme: " + zaman }
        let metin = zaman + " görüldü"
        return metin.prefix(1).uppercased(with: Locale(identifier: "tr_TR")) + metin.dropFirst()
    }

    /// Süren bir işin süresi: "12 dk", "2 saat 5 dk", "3 gün 4 saat". İlk dakikada söyleyecek
    /// bir şey yoktur.
    func sure(_ baslangic: Date, simdi: Date) -> String? {
        let dakika = Int(simdi.timeIntervalSince(baslangic) / 60), saat = dakika / 60
        guard dakika > 0 else { return nil }
        let parcalar = saat >= 24
            ? ["\(saat / 24) gün", saat % 24 > 0 ? "\(saat % 24) saat" : nil]
            : [saat > 0 ? "\(saat) saat" : nil, dakika % 60 > 0 ? "\(dakika % 60) dk" : nil]
        return parcalar.compactMap { $0 }.joined(separator: " ")
    }

    /// "12 Aralık", başka bir yıldaysa "12 Aralık 2025".
    func tarih(_ an: Date, simdi: Date) -> String {
        var bicim = Date.FormatStyle(
            locale: Locale(identifier: "tr_TR"), calendar: takvim, timeZone: takvim.timeZone
        ).day().month(.wide)
        if !takvim.isDate(an, equalTo: simdi, toGranularity: .year) { bicim = bicim.year() }
        return an.formatted(bicim)
    }
}
