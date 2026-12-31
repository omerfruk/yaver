[← Yaver](../README.md)

# Sorun giderme

Önce Yaver penceresindeki **Kurulum** sayfasına bak; eksik olan orada nedeniyle yazar.

| Gördüğün | Ne yapmalı |
|---|---|
| "Tailscale kurulu değil", "Tailscale kapalı", "Tailscale'de oturum açık değil" | Tailscale'i kur, aç ve telefonundakiyle aynı hesapla oturum aç |
| "HTTPS kapalı" | Tailscale yönetim sayfasında DNS bölümünden HTTPS sertifikalarını aç, sonra **Yeniden Dene** |
| "Tailscale'de bir onay gerekiyor" | **Onay Sayfasını Aç**'a tıkla ve onayla |
| "Bu Mac Tailscale'de bir etikete bağlı" | Tailscale'de oturumu kapatıp kendi hesabınla yeniden aç |
| "7443 numaralı kapıyı başka bir Tailscale ayarı kullanıyor" | Yaver o ayara dokunmaz. Onu sen kapat, sonra **Yeniden Dene** |
| "Uzaktan erişim açılamadı" ya da "art arda kesildi" | Tailscale'in çalıştığını denetle; düzelmezse Tailscale'i kapatıp aç |
| "Yaver'in arka plan servisi yanıt vermiyor" | Birazdan düzelmezse Yaver'den çıkıp yeniden aç |
| Güncelleme "Kuruluyor"da kalıyor (0.1.0'daki bir hata) | Yaver'den çık. Yeni sürüm yerine konmuştur, birkaç saniyede kendiliğinden açılır |
| Telefonda "Mac'ine ulaşılamıyor" | Mac açık ve uyanık mı, telefonda Tailscale açık mı, Mac'te "Uzaktan erişim" açık mı |
| Telefonda "Bu Mac bu telefona izin vermiyor" | İki cihazda da aynı Tailscale hesabı açık olmalı |
| "Ekran Paylaşma kapalı" | Mac'inde Sistem Ayarları > Genel > Paylaşma'dan aç |
| Ekranda "Kullanıcı adı ya da parola yanlış" | Mac'inde oturum açarken kullandığın ad ve parolayı yaz |
| "Mac'inde kayıtlı parola artık geçmiyor" | Mac parolan değişmiş; yenisini yaz. Eski kayıt kendiliğinden silindi |
| "tmux kurulu değil" | Mac'indeki Terminal'de `brew install tmux` |
| "Bu oturumu Yaver açmadı" | Yaver yalnızca kendi açtığı oturumu bitirir; öbürünü açtığın terminalden kapat |
| "Mac'inde izin bekleniyor" | O Mac'in ekranında "Yaver, iTerm'i denetlemek istiyor" sorusunu onayla, sonra **Yeniden Dene** |
| "iTerm izni yok" | O Mac'te Sistem Ayarları > Gizlilik ve Güvenlik > Otomasyon'dan Yaver'in altındaki iTerm'i aç |
| "iTerm'in API'si kapalı" | O Mac'te iTerm > Settings > General > Magic'ten "Enable Python API"yi aç |
| "İndirilenler/Yaver klasörü açılamadı" | Mac'inde Yaver'e İndirilenler klasörü için izin verdiğini denetle |

Kayıtlar `~/Library/Logs/Yaver/` klasöründedir. Kayda bağlanan cihaz, bağlantının
türü, başlangıcı ve bitişi yazılır; tuşlar, komutlar, pano ve dosya içeriği
yazılmaz.

**Bir sorun bildirirken** Ayarlar > Hakkında > Kayıtlar'daki **Kaydet…** hepsini
tek bir metin dosyasında toplar; onu gönder. Cihaz ve oturum adları, adresler ve
kullanıcı adın dosyada gizlenir. Yaver dosyayı kendisi hiçbir yere yollamaz;
göndermeden önce açıp bakabilirsin.
