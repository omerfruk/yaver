// Bir Mac'in alt ekranı (Dosyalar, Pano): sistem görünümünde, büyük başlıklı, geri düğmeli.
// Çatı hemen çizilir, özelliğin dosyası arkadan yüklenir; geçiş boş ekrana oynamaz.

import { oge, gosterge } from "./dom.js";
import { ustCubuk, bosDurum, dugme } from "./bilesenler.js";
import { ekran } from "./sahne.js";
import { stilYukle } from "./kapak.js";

// Özelliğin dosyasının dışa verdikleri ekranlar/kayit.js'te yazar.
//   geriEtiketi   geri düğmesinin okunan adı; ekran kapaktan açıldıysa dönülen yer liste değildir
export function itilenEkran({ baslik, yukle, baglam, geri, geriEtiketi = "Geri, Mac’lerim" }) {
  const cubuk = oge("div", { sinif: "cubuk-sag" });
  const govde = oge("div", { sinif: "itilen-govde" });
  const cati = ekran({
    cubuk: ustCubuk({ baslik, geri, geriEtiketi, sag: [cubuk] }),
    icerik: oge("main", { sinif: "icerik" }, oge("h1", { sinif: "buyuk-baslik" }, baslik), govde),
  });
  let ozellik = null;
  let kapali = false;

  async function baslat() {
    govde.replaceChildren(oge("div", { sinif: "itilen-bekleme" }, gosterge()));
    try {
      const modul = await yukle();
      await Promise.all((modul.stiller ?? []).map(stilYukle));
      if (kapali) return;
      govde.replaceChildren();
      ozellik = modul.ekranBaslat({ ...baglam, govde, cubuk });
    } catch {
      // Dosya hiç indirilmemişken sayfanın geldiği Mac kapalıysa buraya düşer.
      if (!kapali) {
        govde.replaceChildren(bosDurum({
          kart: true, simge: "hata", baslik: "Açılamadı", metin: "Gerekli dosyalar yüklenemedi. Bağlantını denetle, yeniden dene.",
          eylem: dugme({ metin: "Yeniden Dene", tur: "dugme-soluk", bas: baslat }),
        }));
      }
    }
  }

  return { ...cati, acildi: baslat, kapandi() { kapali = true; ozellik?.kapandi?.(); } };
}
