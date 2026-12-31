// Parmak hareketlerini anlatan sayfa: ilk bağlanışta bir kez kendiliğinden, sonra "•••"dan.

import { oge } from "../gorunum/dom.js";
import { dugme, grup, satir } from "../gorunum/bilesenler.js";
import { sayfaAc } from "../gorunum/sayfa.js";

const HAREKETLER = [
  ["parmak", "Dokun", "Tıklar. Art arda iki kez dokunmak çift tıklar."],
  ["sag-tik", "İki parmak", "Dokununca sağ tıklar, kaydırınca sayfayı kaydırır."],
  ["imlec", "Basılı tut, sonra sürükle", "Pencereyi taşır, yazıyı seçer."],
];

export function hareketSayfasi() {
  const sayfa = sayfaAc({
    baslik: "Hareketler",
    icerik: oge("div", { sinif: "hareketler" },
      grup(HAREKETLER.map(([simge, ad, alt]) => satir({ simge, ad, alt }))),
      oge("p", { sinif: "dip-not" }, "Yakınlaştırmak için iki parmağını aç."),
      dugme({ metin: "Bitti", tur: "dugme-birincil", bas: () => sayfa.kapat() })),
  });
  return sayfa;
}
