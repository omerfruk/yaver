// Mac'e girişin durum makinesi. Girişi Mac'teki servis yapar: telefon bağlantının ilk
// iletisinde ya kayıtlı bilginin kullanılmasını ister ya da kullanıcının yazdığını yollar.
// Parola telefona hiçbir zaman geri gelmez ve telefonda saklanmaz.
//
// Yazılan parola yalnızca buradaki `bilgi` değişkenindedir. "Hatırla" açıksa Mac kabul edince
// o da silinir: sonraki bağlantılar Mac'teki kayıtla açılır. Kapalıysa kapak açık kaldıkça
// durur ki kopup dönerken yeniden sorulmasın; `unut()` (kapak kapandı, telefonun izni kalktı) siler.
//
//   bos         kimse bir şey sormadı
//   soruluyor   sayfa açık, kullanıcı yazıyor; bağlantı yok
//   bekliyor    kullanıcı gönderdi, yeni bağlantı kuruluyor
//   gonderildi  giriş iletisi gitti, Mac'in yanıtı bekleniyor
//   acik        Mac kabul etti

const PAROLA_YANLIS = "Parola yanlış. Mac’inde oturum açarken kullandığın parolayı yaz.";
// Mac hangisinin yanlış olduğunu söylemez. Ad daha önce kabul edilmediyse suç parolaya atılmaz.
const IKISINDEN_BIRI = "Kullanıcı adı ya da parola yanlış. Mac’inde oturum açarken kullandıklarını yaz.";
const KAYIT_GECMIYOR = "Mac’inde kayıtlı parola artık geçmiyor. Yeni parolanı yaz.";

// Servisin giriş kapanışları (internal/ekran, kapanis.go).
const GIRIS_GEREKLI = 4460, REDDEDILDI = 4461, KAYIT_GECERSIZ = 4462;

// Parola iletide UTF-8 baytlarının base64'ü olarak gider: servis onu silebildiği bir bayt
// dizisine çözer, düz metin olsaydı bellekte silinemeyen bir kopyası kalırdı.
function base64(metin) {
  let ikili = "";
  for (const bayt of new TextEncoder().encode(metin)) ikili += String.fromCharCode(bayt);
  return btoa(ikili);
}

//   adOku(), adYaz(ad)               bu Mac'te kabul edilen son kullanıcı adı
//   hatirlaOku(), hatirlaYaz(acik)   "Bu Mac'te hatırla" anahtarının son konumu
//   sor({ ad, hatirla, hata })       sayfayı açar; açıksa hatayı yazar
//   baglan()                         yeni bağlantı kurar
export function ekranGirisiKur({ adOku, adYaz, hatirlaOku, hatirlaYaz, sor, baglan }) {
  let hal = "bos";
  let bilgi = null;        // { ad, parola, hatirla }
  let kayitli = false;     // Mac'te kayıtlı giriş olduğu biliniyor

  function soruyaGec(ad, hata) {
    hal = "soruluyor";
    sor({ ad, hatirla: hatirlaOku() ?? true, hata });
  }

  return {
    get hal() { return hal; },
    get kayitli() { return kayitli; },

    // Yeni bağlantının ilk iletisi. `kip`, biletle gelen "kayitli" ya da "sor"dur. `null`
    // dönerse bağlantı açılmaz: sayfa sorar, kullanıcı gönderince yeniden bağlanılır.
    ilkIleti(kip) {
      kayitli = kip === "kayitli";
      if (bilgi) {
        hal = "gonderildi";
        return { tip: "giris", kullanici: bilgi.ad, parola: base64(bilgi.parola), hatirla: bilgi.hatirla };
      }
      if (kayitli) {
        hal = "gonderildi";
        return { tip: "giris", kayitli: true };
      }
      // Kullanıcı yazarken bağlantı yenilendiyse sayfasına dokunulmaz.
      if (hal !== "soruluyor") soruyaGec(adOku(), null);
      return null;
    },

    gonder(ad, parola, hatirla) {
      if (hal !== "soruluyor") return;
      bilgi = { ad: ad.trim(), parola, hatirla: hatirla !== false };
      hatirlaYaz(bilgi.hatirla);
      hal = "bekliyor";
      baglan();
    },

    kabul() {
      hal = "acik";
      if (!bilgi) return;
      adYaz(bilgi.ad);
      kayitli = bilgi.hatirla;
      // Mac sakladı; telefonun elinde durması için neden kalmadı.
      if (bilgi.hatirla) bilgi = null;
    },

    // Servis girişi kabul etmeyip kapattıysa sayfayı açar ve doğru döner; kapanış o zaman
    // kopma sayılmaz. Yanlış çıkan bilgi kendiliğinden ikinci kez denenmez.
    kapanisYutulur(kod) {
      if (hal !== "gonderildi") return false;
      if (kod === REDDEDILDI && bilgi) {
        const { ad } = bilgi;
        bilgi = null;
        soruyaGec(ad, ad === adOku() ? PAROLA_YANLIS : IKISINDEN_BIRI);
        return true;
      }
      if (bilgi || (kod !== KAYIT_GECERSIZ && kod !== GIRIS_GEREKLI)) return false;
      kayitli = false;
      soruyaGec(adOku(), kod === KAYIT_GECERSIZ ? KAYIT_GECMIYOR : null);
      return true;
    },

    // Kullanıcı Mac'teki kaydı sildirdi.
    kayitSilindi() { kayitli = false; },

    // Bağlantı durdu ve nedeni ekranda yazıyor. Kabul edilmiş ya da denenmemiş bilgi, "Yeniden
    // Dene"ye dokununca kullanılmak üzere kalır.
    birak() { hal = "bos"; },

    unut() { this.birak(); bilgi = null; },
  };
}
