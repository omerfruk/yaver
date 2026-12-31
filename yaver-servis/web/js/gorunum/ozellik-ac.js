// Bir Mac'in Ekran, Terminal, Dosyalar ve Pano'sunu açar; açılamıyorsa nedenini ve ne yapılacağını
// anlatan sayfayı gösterir. Kart ve Mac ayrıntısı aynı yanıtı verir.

import { oge } from "./dom.js";
import { dugme } from "./bilesenler.js";
import { sayfaAc, sayfayiKapat } from "./sayfa.js";
import { ozellikDurumu } from "../cekirdek/durum.js";
import { neZaman } from "../cekirdek/zaman.js";

//   ekraniVarMi(ozellik)   bu sürümde o özelliğin ekranı var mı
export function ozellikAciciKur({ ekraniVarMi, kapakAc, yenile }) {
  function kullanilamiyor(mac) {
    bilgiSayfasi(mac.ad, kullanilamamaMetni(mac), dugme({
      metin: "Yeniden Dene", tur: "dugme-birincil", bas: () => { sayfayiKapat(); yenile(); },
    }));
  }
  const durum = (mac, ozellik) => ozellikDurumu(mac, ozellik, ekraniVarMi(ozellik));
  return {
    durum,
    kullanilamiyor,
    ac(mac, ozellik) {
      const d = durum(mac, ozellik);
      if (d === "acilir") return kapakAc(mac, ozellik);
      if (d === "mac-kapali") return kullanilamiyor(mac);
      return bilgiSayfasi(...OZELLIK_KAPALI[d][ozellik]);
    },
  };
}

export function bilgiSayfasi(baslik, paragraflar, ...ek) {
  sayfaAc({ baslik, icerik: [...paragraflar.map((p) => oge("p", { sinif: "sayfa-metin" }, p)), ...ek] });
}

function kullanilamamaMetni(mac) {
  const gorulme = mac.sonGorulme ? ` Son görülme: ${neZaman(mac.sonGorulme)}.` : "";
  switch (mac.durum) {
    case "cevrimdisi":
      return ["Telefonun çevrimdışı. Bağlanınca bu Mac’in durumu kendiliğinden yenilenir."];
    case "izin-yok":
      return ["Bu Mac bu telefona izin vermiyor. İki cihazda da aynı Tailscale hesabının açık olduğundan emin ol."];
    case "kapali":
      return [`“${mac.ad}” kapalı ya da uyuyor.${gorulme}`, "Mac’ini aç ya da uyandır; hazır olunca burada kendiliğinden açılır."];
    case "yanit-vermiyor":
      return mac.taninan
        ? [`“${mac.ad}” açık ama Yaver yanıt vermiyor.`, "Mac’inde menü çubuğundan Yaver’i aç, Uzaktan erişim’in açık olduğundan emin ol."]
        : [`“${mac.ad}” açık ama Yaver yanıt vermiyor: kurulu değil ya da uzaktan erişim kapalı.`,
          "Kurulu değilse bu Mac’e Yaver’i kur. Kuruluysa menü çubuğundan aç, Uzaktan erişim’i aç. Hazır olunca burada kendiliğinden açılır."];
    default:
      return [`“${mac.ad}” yanıt vermiyor.${gorulme}`, "Açık ve uyanık olduğundan, telefonunda da Tailscale’in açık olduğundan emin ol."];
  }
}

// Dosyalar ve Pano sunulmuyorsa hiç gösterilmez; burada yalnızca kartta hep duran ikisi vardır.
const OZELLIK_KAPALI = {
  "ozellik-kapali": {
    ekran: ["Ekran Paylaşma kapalı", ["Bu Mac’te Sistem Ayarları > Genel > Paylaşma’dan aç. Açılınca buradaki düğme kendiliğinden etkinleşir."]],
    terminal: ["Terminal kapalı", ["Bu Mac’teki Yaver terminal sunmuyor. Güncel olduğundan emin ol."]],
  },
  "ekrani-yok": {
    ekran: ["Ekran henüz hazır değil", ["Telefonundaki Yaver bu Mac’in ekranını henüz gösteremiyor. Yaver güncellenince burada açılacak."]],
    terminal: ["Terminal henüz hazır değil", ["Telefonundaki Yaver terminali henüz açamıyor. Yaver güncellenince burada açılacak."]],
  },
};
