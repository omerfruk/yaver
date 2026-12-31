<p align="center">
  <img src="belgeler/gorsel/ikon.png" width="116" alt="Yaver simgesi">
</p>

<h1 align="center">Yaver</h1>

<p align="center">
  <b>Mac'lerin cebinde.</b><br>
  Evdeki, ofisteki, çantandaki Mac'in ekranı, terminali ve dosyaları<br>
  telefonunda ve öbür Mac'lerinde. Araya hiçbir sunucu girmez.
</p>

<p align="center">
  <b>Türkçe</b> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <a href="https://github.com/omerfruk/yaver/releases/latest"><img src="https://img.shields.io/github/v/release/omerfruk/yaver?style=flat-square&label=s%C3%BCr%C3%BCm&color=1870f0" alt="Son sürüm"></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-1870f0?style=flat-square" alt="macOS 14 ya da yenisi">
  <a href="LICENSE"><img src="https://img.shields.io/badge/lisans-MIT-1870f0?style=flat-square" alt="MIT lisansı"></a>
</p>

<p align="center">
  <a href="#kurulum"><b>Kurulum</b></a> ·
  <a href="#neler-yapar">Neler yapar</a> ·
  <a href="#güvenlik">Güvenlik</a> ·
  <a href="belgeler/kullanim.md">Kullanım</a> ·
  <a href="belgeler/sorun-giderme.md">Sorun giderme</a>
</p>

<p align="center">
  <img src="belgeler/gorsel/kapak.webp" alt="Mac'te Yaver penceresi ve önünde telefonda Mac'lerim ekranı">
</p>

- **Telefona uygulama kurmazsın.** QR kodunu okutursun, Safari'de açılır. İstersen ana ekrana ekler, uygulama gibi kullanırsın.
- **Yaver'e üye olmazsın.** Bağlantı yalnızca senin cihazların arasında, senin [Tailscale](https://tailscale.com) ağında kurulur.
- **Veri toplamaz.** Yaver'in kendiliğinden dışarıya yaptığı tek istek GitHub'a sorduğu sürüm denetimidir, onu da kapatabilirsin.

<p align="center">
  <img src="belgeler/gorsel/tanitim.webp" width="800" alt="Telefondan Claude Code'a onay verme ve Mac'in ekranına yazma">
</p>

## Kurulum

**1.** [Tailscale](https://tailscale.com/download)'i Mac'ine ve telefonuna kur, ikisinde de aynı hesapla gir. Tailscale'in
[yönetim sayfasında](https://login.tailscale.com/admin/dns) **Enable HTTPS**'e tıkla.

**2.** Yaver'i kur:

```sh
brew install --cask omerfruk/yaver/yaver
```

**3.** Yaver'i aç, **Cihazlar** sayfasında bu Mac'in anahtarını aç, **Telefonda Aç…**'a tıkla ve telefonunun kamerasını QR
koduna tut. Bu kadar.

<p align="center">
  <img src="belgeler/gorsel/kurulum.webp" alt="Mac'te Cihazlar sayfası: Telefonda Aç düğmesinin altında QR kodu">
</p>

<details>
<summary><b>Homebrew kullanmıyorum</b></summary>
<br>

1. [Son sürümün sayfasından](https://github.com/omerfruk/yaver/releases/latest) `Yaver-….dmg` dosyasını indir, aç ve
   Yaver'i Uygulamalar'a sürükle.
2. Yaver'i Uygulamalar'dan aç. Paket Apple'ın onayından (notarization) geçmediği için macOS ilk açılışı engeller:
   **Sistem Ayarları > Gizlilik ve Güvenlik**'te en alta in, Yaver'in yanındaki **Yine de Aç**'a tıkla. Bu bir kez gerekir.

Homebrew yolu bu engeli kendisi kaldırır: indirilen uygulamadan `com.apple.quarantine` işaretini siler. Dosyanın özeti
kurulumdan önce denetlenir.

</details>

<details>
<summary><b>İlk açılışta ne göreceğim?</b></summary>
<br>

- Yaver menü çubuğuna yerleşir ve penceresini **Kurulum** sayfasında açar. Eksik bir şey varsa nedeniyle yazar,
  yanındaki düğme ilgili ayara götürür. Yaptığın değişiklik sayfada kendiliğinden görünür.
- Tailscale bu Mac için onay isterse panelde "Tailscale'de bir onay gerekiyor" yazar. **Onay Sayfasını Aç**'a tıkla ve
  onayla; uzaktan erişim kendiliğinden açılır. İlk açılış yarım dakika sürebilir.
- Başka Mac'lerine de aynı adımlarla kurarsın; hepsi telefondaki listede kendiliğinden belirir.

</details>

<details>
<summary><b>Neler gerekiyor?</b></summary>
<br>

| Ne | Neden |
|---|---|
| macOS 14 ya da yenisi | Uygulamanın çalıştığı en düşük sürüm |
| Tailscale, Mac'te ve telefonda aynı hesapla | Telefon Mac'e yalnızca senin Tailscale ağından ulaşır |
| Tailscale'de HTTPS sertifikaları açık | Telefon Mac'e yalnızca HTTPS ile bağlanır |
| Ekran Paylaşma açık (isteğe bağlı) | Yalnızca Ekran özelliği için |
| Uzaktan Oturum Açma açık (isteğe bağlı) | Yalnızca başka bir Mac'ten bu Mac'in terminalini açmak için; telefondaki terminal için gerekmez |
| tmux (isteğe bağlı) | Terminalde kaldığın yerden devam etmek için: `brew install tmux` |

- HTTPS sertifikası alınınca Mac'inin Tailscale'deki adı herkese açık bir sertifika kaydına geçer.
- Tailscale'de bir kişiye değil bir etikete (tag) bağlı Mac'te uzaktan erişim açılmaz, çünkü Mac'in sahibi belli olmaz.
- Yaver bu ayarların hiçbirini kendisi açmaz; eksik olanı gösterir ve ilgili ayarın yerine götürür.

</details>

> Yaver yeni: Apple silicon Mac'lerde ve iPhone'da günlük kullanılıyor, macOS 14'te ve Intel Mac'te henüz denenmedi.

## Neler yapar

### Mac'inin ekranı, elinin altında

Dokun, kaydır, yakınlaştır, sürükle. Klavye ve ⌘ ⌥ ⌃ tuşları telefonda da var. Telefonu yan çevir,
Mac'in ekranı doldursun. Görüntüyü macOS'un kendi Ekran Paylaşma'sı sağlar.

<p align="center">
  <img src="belgeler/gorsel/ekran.webp" alt="Yan tutulan telefonda Mac'in ekranı ve araç çubuğu">
</p>

### Gerisi de yanında

<p align="center">
  <img src="belgeler/gorsel/telefon-terminal.webp" width="168" alt="Telefonda terminal ve ek tuş satırı">
  <img src="belgeler/gorsel/telefon-ajanlar.webp" width="168" alt="Telefonda kod ajanlarının listesi">
  <img src="belgeler/gorsel/telefon-oturumlar.webp" width="168" alt="Telefonda bütün Mac'lerde açık terminaller">
  <img src="belgeler/gorsel/telefon-dosyalar.webp" width="168" alt="Telefonda ortak klasördeki dosyalar">
</p>

- **Terminal:** Gerçek bir kabuk. tmux varsa bağlantı kopsa da iş Mac'te sürer, kaldığın yerden devam edersin.
- **Ajanlar:** Claude Code, Codex ve öbürleri tek listede: hangisi çalışıyor, hangisi seni bekliyor.
- **Oturumlar:** Hangi Mac'te hangi terminali açık bıraktın, içinde ne çalışıyor; hepsi bir arada.
- **Dosyalar ve Pano:** Telefonla Mac arasında 2 GB'a kadar dosya, bir dokunuşla da kopyaladığın metin.

### Mac'ten Mac'e

Menü çubuğundan öbür Mac'ini seç: ekranı macOS'un Ekran Paylaşma'sında, terminali kendi terminal uygulamanda açılır.
iPhone'un yakındaysa onun ekranı da Mac'ine gelir. O an hangi cihazın bağlı olduğunu görür, tek tıkla bağlantısını kesersin.

<p align="center">
  <img src="belgeler/gorsel/panel.webp" width="480" alt="Menü çubuğundan açılan Yaver paneli: cihazlar, ajanlar ve oturumlar">
</p>

Her özelliğin ayrıntısı ve sınırları [kullanım kılavuzunda](belgeler/kullanim.md).

## Güvenlik

Terminal, o Mac'te senin yetkinle çalışan bir kabuktur. Bu yüzden kapı dar tutulur:

- **İnternete açılmaz.** Servis yalnızca Mac'in kendisini (`127.0.0.1`) dinler; dışarıya tek yol senin Tailscale ağındır.
  Tailscale'in Funnel özelliğiyle gelen istek reddedilir.
- **Yalnızca senin hesabın.** Mac'in sahibiyle aynı Tailscale hesabında olmayan cihaz giremez. Ayrıca kod ya da onay
  sorulmaz: o hesapla açık her cihaz Mac'ine bağlanabilir.
- **Başka site senin adına istek yapamaz.** İstek Yaver'in kendi arayüzünden, o da senin cihazından gelmelidir.
- **Mac parolan telefonda durmaz.** İstersen yalnızca Mac'inin Anahtar Zinciri'nde saklanır, kayda geçmez.

Neye güvenildiği, telefonun kaybolursa ne yapacağın ve bir açığı nasıl bildireceğin [GUVENLIK.md](GUVENLIK.md) dosyasında.

## Belgeler

- [Kullanım](belgeler/kullanim.md): bütün özellikler, ayarlar, güncelleme
- [Sorun giderme](belgeler/sorun-giderme.md): gördüğün ileti ve ne yapacağın, sorun bildirme
- [Kaldırma](belgeler/kaldirma.md): Yaver'i ve verilerini silme
- [Geliştirme](belgeler/gelistirme.md): kaynaktan derleme, testler, klasörler
- [Güvenlik](GUVENLIK.md): neye güvenildiği ve açık bildirme

Kaynaktan kurmak istersen Xcode ve Go yeter; depoyu indirip `make kur` yaz.

## Lisans

[MIT](LICENSE). Yaver'le birlikte dağıtılan üçüncü taraf kitaplıklar ve lisansları
[UCUNCU-TARAF.md](UCUNCU-TARAF.md) dosyasında.

<sub>Görüntüler Yaver'in kendi ekranlarıdır; cihaz adları, dosyalar, uzaktaki masaüstü ve terminal içeriği örnektir.
Görünen program logoları ve cihaz resimleri sahiplerinin markasıdır; Yaver'in bu şirketlerle bağı yoktur.</sub>
