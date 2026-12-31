# Güvenlik

Yaver, Tailscale'de **senin hesabınla açık olan her cihaza** Mac'inde **tam
yetki** verir: ekranını görür, terminalinde komut çalıştırır, panonu okur ve yazar, `İndirilenler/Yaver`
klasörüne dosya koyar ve oradan alır. Bu belge neye güvendiğini, neye karşı
koruduğunu ve neye karşı korumadığını anlatır.

Yaver bağımsız bir güvenlik denetiminden geçmedi. Aşağıdakiler kodda ve
denemelerde doğrulananlardır; fazlası vaat edilmez.

## Neye güveniyor?

- **Tailscale.** Mac'ine yalnızca kendi Tailscale ağından (tailnet) ulaşılır.
  Şifrelemeyi, sertifikayı ve "bu istek kimden geldi" bilgisini Tailscale
  verir. Yaver ayrıca kod ya da parola sormaz: Tailscale hesabın ele geçerse
  Mac'in de ele geçmiş olur. Hesabında iki adımlı doğrulamayı aç, kullanmadığın
  cihazları Tailscale'den çıkar.
- **macOS Ekran Paylaşımı.** Uzak ekrana girişi macOS denetler. Girişi telefon
  değil Mac'teki Yaver servisi yapar: telefon kullanıcı adını ve parolayı
  bağlantının ilk iletisinde yollar, servis Ekran Paylaşma'ya girer. Parola
  telefona geri gönderilmez, kayda yazılmaz.
- **macOS Anahtar Zinciri.** Giriş sayfasında "Bu Mac'te hatırla" açıksa (açık
  gelir) Mac'in kabul ettiği kullanıcı adı ve parola Mac'inin Anahtar
  Zinciri'nde saklanır; iCloud'a eşitlenmez. Oraya yalnızca Yaver uygulaması
  erişir; servis parolayı her bağlantıda uygulamadan ister, giriş bitince
  bellekten siler, diske yazmaz. Telefonda parola saklanmaz; ancak sen istersen
  iOS'un parola yöneticisi saklar.
- **Mac'in kendisi.** Mac'inde senin hesabınla çalışan her program zaten her
  şeyini okuyabilir; Yaver buna karşı bir şey yapmaz.
- **Telefonundaki tarayıcı.** Mac'lerinin adı, kartlarındaki resim ve
  tercihlerin tarayıcının o siteye ayırdığı depoda durur. Orada anahtar ya da
  parola yoktur.

## Nasıl koruyor?

Her istek sırayla şunlardan geçer; biri tutmazsa istek reddedilir:

1. Servis yalnızca `127.0.0.1` dinler. Dışarıya tek yol `tailscale serve`'dür;
   Funnel (genel internet) üzerinden gelen istek reddedilir.
2. İsteği yapan Tailscale hesabı, Mac'in sahibi olan hesap olmalıdır. Aynı
   ağdaki başka bir kullanıcı ya da paylaşılan bir cihaz arayüzü bile göremez.
3. İstek, o hesabın ağdaki cihazlarından birinin adresinden gelmelidir. Adresi
   Tailscale yazar; telefonun söylediğine bakılmaz.
4. İstek Yaver'in kendi arayüzünden, o arayüz de senin cihazlarından birinden
   gelmelidir. Telefonunda açtığın başka bir web sitesi, ağındaki başka birinin
   makinesindeki bir sayfa bile olsa, Mac'ine istek atamaz.
5. Ekran, terminal ve dosya indirme için 30 saniyelik, tek kullanımlık bilet
   gerekir. Bilet yalnızca verildiği cihazda geçer; dosya bileti yalnızca istenen
   dosyayı indirir.
6. Kayıtlı parolayla uzak ekrana yalnızca yukarıdakilerin hepsinden geçen
   telefon girer. Kayıtlı parola Mac'e bir kez denenir; Mac kabul etmezse ya da
   yanıt vermezse kayıt silinir ve telefon parolayı yeniden sorar.

Kod ajanlarının listesi (başlık, proje, son mesaj) Orca'nın kendi komut satırı
aracından ve tmux'tan okunur, aynı denetimlerden geçen isteğe verilir. Telefonda da
Mac'te de saklanmaz ve kayda yazılmaz. Başka bir Mac'in ajanlarını o Mac'in Yaver'i
verir; istek Tailscale ağından çıkmaz. Yaver ajana kendiliğinden yazmaz; Orca'yı ona
geçirir ya da terminalini açar.

Açık terminallerin listesinde program ve klasör adı, uygulaması ve son hareketi
durur; Claude Code çalışıyorsa konuşmanın adı da. Liste için terminaldeki yazı
okunmaz, komutun argümanları (içlerinde parola olabilir) listeye ve kayda girmez.
Doğru sekmeyi bulmak için o programın ortamından yalnızca iTerm'in ya da Orca'nın
sekme kimliği alınır.

iTerm ve Orca sekmesine dokununca o sekmenin ekranı okunur ve yazdıkların ona iletilir;
yalnızca ekran açıkken, yalnızca o sekme için. İstek kabuk açan istekle aynı
denetimlerden geçer ve onunla aynı yetkidedir. Ekrandaki yazı ve yazdıkların saklanmaz,
kayda girmez. iTerm'e kendi API'siyle, bu Mac'in içindeki bir dosya soketinden
bağlanılır; bunun için macOS her Mac'te izin sorar. O izin Yaver'e iTerm'in bütün
sekmelerini açar, Sistem Ayarları > Gizlilik ve Güvenlik > Otomasyon'dan geri alınır.
Orca'ya yazılan, onun komut satırı aracına argüman olarak verilir: o anda bu Mac'te
çalışan başka bir program süreç listesinde görebilir. Orca sekmesine parola yazma.

Ayrıca: Mac'e gönderilen dosyalar yalnızca `İndirilenler/Yaver` klasörüne
yazılır ve var olan bir dosyanın üstüne yazılmaz. İndirilen dosya tarayıcıda
açılmaz, indirilir. Kayıtta (`~/Library/Logs/Yaver`) kimin, ne zaman, ne tür
bağlantı açtığı, aktarılan bayt sayısı ve kayıtlı parolayla girişin başarılı
olup olmadığı durur; tuşlar, komutlar, pano metni, dosya adı ve içeriği, bilet,
tailnet adresi, Mac kullanıcı adı ve parolası yazılmaz. Yaver dışarıya veri
yollamaz; dışarıya giden tek istek, uygulamanın GitHub'a yaptığı sürüm
denetimidir. Sen "Güncelle"ye basınca yeni paket de oradan iner. Yaver
kendiliğinden kurmaz; inen paketin özetini GitHub'ın verdiğiyle karşılaştırır,
tutmuyorsa kurmaz. Bu, indirmenin bozulmasına karşı korur, projenin GitHub
hesabını ele geçirene karşı korumaz: paketler Apple imzası taşımaz.

## Neye karşı korumuyor?

Bunlar bilinen ve kabul edilmiş risklerdir:

- **Kilidi açık telefon ve hesabındaki öbür cihazlar.** Tailscale'de senin
  hesabınla açık bir cihazı ele geçiren, sen o cihazı Tailscale'den çıkarana dek
  Mac'ine senin gibi bağlanır; kod ya da onay sorulmaz. Yalnızca telefonun değil,
  o hesapla açık her bilgisayar ve sunucu böyledir. Parolayı Mac'te
  hatırlattıysan uzak ekran için de sorulmaz. Bunu istemiyorsan giriş sayfasında
  "Bu Mac'te hatırla"yı kapat ya da Mac'te Yaver'in Ayarlar sayfasından kaydı
  unuttur. Kayıtlı parolanın kendisi telefona hiç gitmez; cihazı ele geçiren onu
  öğrenemez, yalnızca kullandırabilir.
- **Mac'inde 5900 kapısını dinleyen başka bir program.** Servis, giriş
  bilgisini bu Mac'in Ekran Paylaşma kapısına (127.0.0.1:5900) yollar ve orada
  gerçekten macOS'un dinlediğini doğrulayamaz. Ekran Paylaşma kapalıyken
  Mac'indeki başka bir program o kapıyı dinlerse, telefon ekrana bağlanmaya
  çalıştığında kullanıcı adını ve parolayı öğrenebilir.
- **Mac'indeki başka kullanıcılar ve programlar.** Mac'te çalışan herhangi bir
  program servise yerelden bağlanıp Tailscale'in eklediği kimlik bilgisini
  taklit edebilir; o zaman terminalin, dosyaların ve panon ona da açılır. Senin
  hesabınla çalışan bir program bunları zaten yapabilir; asıl fark, Mac'teki
  başka bir kullanıcının ve kısıtlanmış (sandbox) bir uygulamanın da bu yolu
  kullanabilmesidir. Mac'ini paylaşıyorsan uzaktan erişimi gerekmedikçe kapalı
  tut. Senin hesabınla çalışan bir program ayrıca Anahtar Zinciri'ndeki kaydı
  isteyebilir; macOS o programa izin verip vermeyeceğini sana sorar.
- **Arayüzü sunan Mac.** Telefonun arayüzü bir Mac'inden yükler ve öbür
  Mac'lerine o sayfadan bağlanır. O Mac ele geçerse öbür Mac'ler de tehlikededir.
- **Yoğun istek.** Ağındaki bir cihaz servisi istek yağmuruna tutup
  yavaşlatabilir. Bağlantı sayısına sınır yoktur.
- **Terminalde gördüklerin.** Terminale basılan metin güvenilmez olabilir
  (bir dosyanın içeriği, uzak bir sunucunun çıktısı). Oradaki bir bağlantıya
  dokunmadan önce adresine bak.
- **Açık kalan oturumlar.** Bağlantıyı kesmek telefonun başlattığı oturumu
  bitirmez: tmux oturumları ve içlerinde çalışan komutlar Mac'te yaşamayı
  sürdürür.

## Telefonun kaybolursa

Sırayla:

1. [Tailscale yönetim sayfasında](https://login.tailscale.com/admin/machines) o
   telefonu ağdan çıkar. Ağda olmayan telefon hiçbir Mac'ine ulaşamaz. Bunu
   herhangi bir tarayıcıdan yapabilirsin; Mac'in başında olman gerekmez.
2. Mac'in başındaysan panelde "Uzaktan erişim"i kapat: açık bütün ekran ve
   terminal bağlantıları ile süren dosya aktarımları o anda kesilir. Telefon
   ağdan çıkınca yeniden açabilirsin.
3. Menüde **Oturumlar**'a bak; tanımadığın ya da gereksiz oturumları
   **Bitir**. Bağlantı kesilince oturumlar kendiliğinden kapanmaz.
4. Telefon kilitsiz kaybolduysa: `İndirilenler/Yaver` klasörüne ve kayda
   (`~/Library/Logs/Yaver`) bak; o telefonun son bağlantıları ve kayıtlı
   parolayla ekrana girip girmediği (`kayitli-giris-basarili`) orada yazar.
   Kuşkun varsa Mac parolanı ve terminalde kullandığın anahtarları değiştir.
5. Mac parolan Mac'inin Anahtar Zinciri'nde kayıtlıysa telefonda durmaz;
   ağdan çıkan telefon onu kullanamaz, ayrıca silmen gerekmez. Yine de unutturmak
   istersen Yaver'in Ayarlar sayfasında **Uzak ekran girişi**'nin yanındaki
   **Unut**'a tıkla. Parolanı değiştirirsen eski kayıt ilk denemede kendiliğinden
   silinir.
6. Parolayı telefonda iOS'un parola yöneticisine de kaydettiysen iCloud Anahtar
   Zinciri'nden sil.

Emin değilsen **Uzaktan erişim** anahtarını kapalı bırak: kapı kapalıyken hiçbir
cihaz bağlanamaz.

## Açık bildirmek

Bir güvenlik açığı bulduysan lütfen herkese açık bir kayıt (issue) açma.
GitHub'da bu deponun **Security** sekmesinden **Report a vulnerability** ile
özel bildirim gönder. Nasıl yeniden üretildiğini ve hangi sürümde gördüğünü
yaz. Bu, gönüllü yürütülen bir projedir; yanıt süresi için söz verilemez.
