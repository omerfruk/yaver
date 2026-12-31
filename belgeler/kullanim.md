[← Yaver](../README.md)

# Kullanım

## Telefonunda açma

Telefonunda Tailscale, Mac'indekiyle aynı hesapla açık olsun; eşleştirme ya
da kod yoktur.

1. Mac'inde **Yaver'i Aç**'a tıkla, bu Mac'in kartında **Telefonda Aç…**'ı seç.
   (Uzaktan erişim açık olmalı.)
2. Telefonunun kamerasını QR koduna tut. Adres
   `https://ornek-mac.tail1234.ts.net:7443` biçimindedir; istersen kopyalayıp
   kendin de açabilirsin.
3. Açılan sayfa, Yaver'i ana ekrana eklemeni önerir ve adımları gösterir
   (Paylaş > Ana Ekrana Ekle). Eklersen uygulama gibi açılır. İstemezsen
   Safari'de devam edebilirsin.

Birden çok Mac'in varsa her birine Yaver'i kur. Telefondaki **Mac'lerim** listesi
Tailscale ağındaki öbür Mac'leri kendiliğinden gösterir.

## Günlük kullanım

- **Mac'te:** menü çubuğundaki panel günlük işler içindir. Alttaki **Yaver'i Aç**
  aynı işleri büyük pencerede gösterir: Cihazlar, Oturumlar, Kurulum ve
  Ayarlar. Pencereyi kapatınca Yaver menü çubuğunda çalışmayı sürdürür.
- **Telefonda:** Yaver'i aç, Mac'ini seç, **Ekran** ya da **Terminal**'e dokun.
  Dosyalar ve Pano, Mac'in kartındaki üç nokta menüsündedir.
- **Ekran ilk açılırken** Mac'indeki kullanıcı adını ve parolayı sorar; bunları
  macOS'un Ekran Paylaşma'sı ister. "Bu Mac'te hatırla" açıksa (açık gelir)
  parola Mac'inin Anahtar Zinciri'nde saklanır ve bir daha sorulmaz; telefonda
  tutulmaz. Kapatırsan her bağlanışta sorulur. Sonradan unutturmak için Mac'te
  Yaver'in **Ayarlar** sayfasındaki **Unut**, telefonda uzak ekranın menüsünden
  **Parolayı Unut**.
- **Mac uyursa** telefon ona ulaşamaz. Ayarlar'daki "Uzaktan erişim açıkken Mac'i
  uyanık tut" seçeneği yalnızca Mac prizdeyken etki eder; ekran yine kapanır.
- **Erişimi kesmek için** paneldeki "Uzaktan erişim" anahtarını kapat; açık
  bütün bağlantılar o anda kesilir. Tek bir cihazı "Şu An Bağlı" altındaki
  **Bağlantıyı Kes** keser, cihaz yeniden bağlanabilir. Kalıcı olarak çıkarmak
  için cihazı Tailscale'den kaldır.
- **Ayarlar:** açılışta başlatma, terminal uygulaması seçimi, uyanık tutma,
  sürüm denetimi. Sürüm denetimi günde bir kez GitHub'a sorar ve kapatılabilir;
  Yaver'in kendiliğinden dışarıya yaptığı tek istek budur.
- **Güncelleme:** Ayarlar > Hakkında'daki **Denetle ve Güncelle** hemen GitHub'a
  bakar; yeni sürüm varsa indirir, kurar ve Yaver'i yeniden açar. Bağlı telefon
  birkaç saniye kopar.
- **Ajanların logosu:** satırlarda Claude, Codex gibi programların logosu
  görünsün istersen [belgeler/logolar.md](logolar.md)'ye bak; logolar
  yokken adlarının iki harfi görünür.

## Telefonda neler var

Safari'de de, ana ekrana eklenmiş uygulamada da aynıdır.

- **Ekran:** Mac'inin ekranını görür ve kullanırsın. Dokunma, iki parmakla sağ
  tık ve kaydırma, basılı tutup sürükleme, yakınlaştırma; klavye ve ⌘, ⌥, ⌃
  gibi tuşlar için ayrı bir tuş çubuğu vardır. Görüntüyü macOS'un kendi Ekran
  Paylaşma'sı sağlar.
- **Terminal:** Mac'inde bir kabuk açar. Mac'te tmux kuruluysa oturumlar adlarıyla
  listelenir; bağlantı kopsa da oturum Mac'te sürer, sonra kaldığın yerden devam
  edersin. Oturuma basılı tutup ad verebilirsin. tmux yoksa terminal yine açılır ama kapatınca oturum biter.
- **Dosyalar:** Mac'indeki `İndirilenler/Yaver` klasörüne dosya gönderir, oradaki
  dosyaları telefonuna indirirsin. Bir dosya en çok 2 GB olabilir. Silme
  telefondan yapılmaz.
- **Pano:** Telefonda kopyaladığın metni Mac'ine gönderir, Mac'teki metni alırsın
  (en çok 1 MB, yalnızca düz metin). Pano kendiliğinden eşitlenmez; her seferinde
  sen istersin.
- **Ajanlar:** Mac'lerinde açık olan kod ajanlarını (Claude Code, Codex…) tek
  listede görürsün: hangisi çalışıyor, hangisi seni bekliyor, hangisi bitti.
  tmux'taki, iTerm'deki ve Orca'nın terminalindeki ajan terminalde açılır, öbürleri
  o Mac'in ekranında. Yaver ajana kendiliğinden bir şey yazmaz; yazan sensin.
- **Oturumlar:** Mac'lerinde açık kalan terminallerin hepsi, cihaz cihaz: tmux
  oturumları ve iTerm, Terminal gibi uygulamalarda açık sekmeler. Satırda içinde ne
  çalıştığı, klasörü ve son hareketi yazar. Dokununca terminalin kendisi açılır ve
  kaldığın yerden devam edersin. iTerm ve Orca sekmesi Mac'teki boyunda gelir;
  parmağınla sağa sola gezersin. Orca'nınki renksizdir. Terminal gibi içini
  vermeyen uygulamalardaki sekme o Mac'te öne getirilip ekranı açılır.

  **iTerm için o Mac'te bir kez:** iTerm > Settings > General > Magic'ten "Enable
  Python API"yi aç. İlk dokunuşunda macOS "Yaver, iTerm'i denetlemek istiyor" diye
  sorar, onayla. Yaver güncellenince macOS bunu yeniden sorabilir.

## Mac'te neler var

Menü çubuğundaki panelde ve ana pencerede:


- Uzaktan erişimi açıp kapatan anahtar, telefonunda açmak için QR kodu, o an
  bağlı olanlar ve bağlantılarını kesme.
- Tailscale ağındaki öbür cihazların listesi. Başka bir Mac'in ekranı macOS'un
  Ekran Paylaşma uygulamasıyla, terminali ise senin terminal uygulamanda `ssh`
  ile açılır. iPhone'un ekranı macOS'un iPhone Yansıtma uygulamasıyla açılır;
  yalnızca iPhone yakındayken çalışır. Bunlar Yaver'in kendi bağlantısı değildir; öbür Mac'te Ekran
  Paylaşma ve Uzaktan Oturum Açma açık olmalıdır. Ekran Paylaşma o Mac'in
  parolasını ilk bağlantıda sorar; "Parolayı anımsa" açıksa sonrakiler sormadan
  açılır.
- Bu Mac'teki tmux oturumları: açma, terminalde açma, ad verme, bitirme. Ana
  pencerenin Oturumlar sayfasında bütün Mac'lerindeki açık terminaller de vardır;
  öbür Mac'inki burada bir terminal penceresinde açılır.
- Bütün Mac'lerindeki kod ajanları. Bir cihazın kartına tıklayınca oradakiler,
  ajana tıklayınca Orca ya da terminal açılır.
