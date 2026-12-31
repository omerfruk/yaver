/// Kullanılan bütün SF Symbol adları burada durur.
///
/// Geçersiz ad hata vermez, boş çizilir. Menü çubuğunun kendi görüntüleri `MenuCizimi`'ndedir.
/// Testler bu listenin her üyesini denetler; koda elle ad yazılırsa denetim onu göremez.
enum Simge: String, CaseIterable {
    // Düğmeler. `ekran` menü çubuğu görüntüsünün de yedeğidir.
    case ekran = "display"
    case terminal
    case pencere = "macwindow"
    case cihazlar = "square.grid.2x2"
    // Apple ürünü simgeleri yalnızca o ürünü gösterebilir; telefon arayüzü iPhone içindir.
    case telefon = "iphone.gen3"

    // Denetimler
    case ekle = "plus"
    case qr = "qrcode"
    case cikis = "power"
    case geri = "chevron.left"
    case ileri = "chevron.right"
    case kapat = "xmark"
    case dahaFazla = "ellipsis"
    case ayarlar = "gearshape"
    case secili = "checkmark"
    case liste = "list.bullet"
    case ajanlar = "text.bubble"
    case asagi = "chevron.down"
    case denetim = "checklist"

    // Durum
    case uyari = "exclamationmark.triangle.fill"
    case onay = "lock.shield"
    case eklendi = "checkmark.circle.fill"
    case agYok = "network.slash"
    case ajanSorusu = "questionmark.bubble"
    case eksik = "minus.circle.fill"
    case bilinmiyor = "questionmark.circle"
}
