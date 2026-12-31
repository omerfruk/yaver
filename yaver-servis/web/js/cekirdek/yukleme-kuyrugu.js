// Mac'e gönderilen dosyaların sırası. Dosyalar tek tek gider: telefonun bağlantısı ikiye
// bölünmez, yarıda kalan tek bir dosya olur.
//
// Bir işin hâlleri: bekliyor → gidiyor → bitti (kısa süre görünür, sonra listeden çıkar)
//                                      ↘ kesildi (satır kalır; `yeniden` doğruysa baştan gönderilebilir)

import { adAyikla, AZAMI_BOYUT } from "./dosya.js";

export const BITIS_GOSTERIMI = 600;
// Yeniden denemek sonucu değiştirmez; düğme boşuna umut vermesin.
const YINELENMEZ = new Set(["cok-buyuk", "ad-gecersiz", "izin-yok"]);

//   yukle(ad, dosya, { ilerleme }) → { soz, kes }   (bkz. istemci.js, dosyaYukle)
// `dinle` ile bağlanan ekran: degisti() her hâl ve ilerleme değişiminde, bitti(sonuc) bir dosya
// Mac'e yazılınca çağrılır; sonuc servisin verdiği { ad, boyut, degisim } nesnesidir.
export function yuklemeKuyruguKur({ yukle, bekle = setTimeout }) {
  const isler = [];
  let sira = 0;
  let suren = null;
  let degisti = () => {};
  let bitti = () => {};

  function ilerlet() {
    if (suren) return;
    const is = isler.find((i) => i.hal === "bekliyor");
    if (!is) return;
    is.hal = "gidiyor";
    const { soz, kes } = yukle(is.ad, is.dosya, { ilerleme(giden) { is.giden = giden; degisti(); } });
    suren = { is, kes };
    soz.then((sonuc) => {
      // Aynı ad varsa servis "ad (2).uzanti" yapar; gösterilen odur.
      Object.assign(is, { hal: "bitti", ad: sonuc.ad, giden: is.boyut, dosya: null });
      bitti(sonuc);
      bekle(() => cikar(is), BITIS_GOSTERIMI);
    }, (hata) => {
      if (!isler.includes(is)) return;
      // `yarida`: bağlantı koptu ya da telefon uyudu; satır nedeni değil ne olduğunu yazar.
      Object.assign(is, { hal: "kesildi", mesaj: hata?.mesaj ?? "", yeniden: !YINELENMEZ.has(hata?.kod), yarida: hata?.kod === "yukleme-kesildi" });
    }).finally(() => {
      suren = null;
      ilerlet();
      degisti();
    });
  }

  function cikar(is) {
    const yer = isler.indexOf(is);
    if (yer < 0) return;
    isler.splice(yer, 1);
    degisti();
  }

  return {
    isler: () => isler,
    surenVarMi: () => isler.some((i) => i.hal === "gidiyor" || i.hal === "bekliyor"),
    // Kuyruk ekrandan uzun yaşar; açılan ekran kendini buraya bağlar.
    dinle(dinleyici) { degisti = dinleyici?.degisti ?? (() => {}); bitti = dinleyici?.bitti ?? (() => {}); },

    ekle(dosyalar) {
      for (const dosya of dosyalar) {
        const is = { id: ++sira, dosya, ad: adAyikla(dosya.name), boyut: dosya.size, giden: 0, hal: "bekliyor", mesaj: "", yeniden: false, yarida: false };
        if (dosya.size > AZAMI_BOYUT) Object.assign(is, { hal: "kesildi", mesaj: "Dosya 2 GB’tan büyük. Daha küçük bir dosya seç." });
        isler.push(is);
      }
      ilerlet();
      degisti();
    },

    // Giden dosyanın isteği kesilir; servis yarım dosyayı klasöre koymaz.
    vazgec(id) {
      const is = isler.find((i) => i.id === id);
      if (!is) return;
      cikar(is);
      if (suren?.is === is) suren.kes();
    },

    // Kaldığı yerden sürmez: servis yarım dosyayı tutmaz, baştan gider.
    yeniden(id) {
      const is = isler.find((i) => i.id === id);
      if (!is || is.hal !== "kesildi" || !is.yeniden) return;
      Object.assign(is, { hal: "bekliyor", giden: 0, mesaj: "", yarida: false });
      ilerlet();
      degisti();
    },
  };
}
