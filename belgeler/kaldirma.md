[← Yaver](../README.md)

# Kaldırma

1. Menü çubuğundan **Yaver'den Çık**. Yaver kapanırken Tailscale'de açtığı kapıyı
   (7443) kendisi kapatır; Tailscale'deki başka hiçbir ayarına dokunmaz.
   Uygulama beklenmedik biçimde kapandıysa kapı açık kalmış olabilir
   (`tailscale serve status` gösterir). Yaver kalanı bir sonraki açılışında
   kendisi temizler; kaldırmadan önce bir kez açıp menüden çıkman yeter.
2. "Açılışta başlat" açıksa Ayarlar'dan kapat (ya da Sistem Ayarları > Genel >
   Oturum Açma Öğeleri'nden kaldır).
3. `/Applications/Yaver.app` dosyasını Çöp Sepeti'ne at. Homebrew ile kurduysan
   `brew uninstall --cask yaver`; `--zap` eklersen 4. adımı da yapar.
4. Verileri sil:

   ```sh
   rm -rf ~/Library/Application\ Support/Yaver   # ayarlar
   rm -rf ~/Library/Logs/Yaver                   # kayıtlar
   defaults delete com.omerfruk.yaver            # uygulama tercihleri
   ```

5. `~/Downloads/Yaver` klasöründe telefonundan gönderdiğin dosyalar durur. İçine
   bakıp gerekmiyorsa sil.
6. Telefonda ana ekrandaki Yaver'i sil.

Tailscale, Ekran Paylaşma, Uzaktan Oturum Açma ve tmux Yaver'e ait değildir;
kaldırma onlara dokunmaz. Artık gerekmiyorlarsa kendin kapatırsın.
