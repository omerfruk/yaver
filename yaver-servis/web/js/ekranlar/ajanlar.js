// Bütün Mac'lerdeki ajanlar, duruma göre gruplu.

import { oge } from "../gorunum/dom.js";
import { ustCubuk, bosDurum } from "../gorunum/bilesenler.js";
import { ajanGrubu } from "../gorunum/ajan-satiri.js";
import { ekran } from "../gorunum/sahne.js";
import { DURUMLAR } from "../cekirdek/ajanlar.js";

export function ajanlarEkrani({ ajanlar, ajanAc, geri }) {
  const gruplar = DURUMLAR.map(({ ad, metin }) => {
    const grup = ajanGrubu({ etiket: metin, alt: ["proje", "mac"], bas: ajanAc });
    return { ad, grup, oge: oge("section", { hidden: true }, oge("h2", { sinif: "bolum-basligi" }, metin), grup.oge) };
  });
  const bos = bosDurum({ kart: true, simge: "ajan-soru", baslik: "Açık ajan yok", metin: "Mac’lerinde Orca’da ya da terminalde bir ajan başlatınca burada görünür." });
  const not = oge("p", { sinif: "dip-not" }, "Bitenler bir gün sonra listeden kalkar.");

  const { oge: govde } = ekran({
    cubuk: ustCubuk({ baslik: "Ajanlar", geri, geriEtiketi: "Geri, Mac’lerim" }),
    icerik: oge("main", { sinif: "icerik ajanlar" }, oge("h1", { sinif: "buyuk-baslik" }, "Ajanlar"), bos, gruplar.map((g) => g.oge), not),
  });

  function guncelle() {
    const liste = ajanlar();
    for (const g of gruplar) {
      const satirlar = liste.filter((a) => a.durum === g.ad);
      g.grup.esitle(satirlar);
      g.oge.hidden = !satirlar.length;
    }
    bos.hidden = liste.length > 0;
    not.hidden = !liste.some((a) => a.durum === "bitti");
  }
  guncelle();
  return { oge: govde, guncelle };
}
