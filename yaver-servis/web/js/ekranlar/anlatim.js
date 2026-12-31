// Safari'de ilk açılış: ana ekrana ekleme anlatılır.

import { oge, ikon } from "../gorunum/dom.js";
import { grup, satir } from "../gorunum/bilesenler.js";
import { ekran } from "../gorunum/sahne.js";

// Paylaş menüsünün içi: adlar iOS'un Türkçesindeki düğme adlarıdır.
const DAHA_FAZLA = { ad: "Daha Fazla’ya dokun", alt: "Alt sıranın sonundaki aşağı ok", simge: "asagi" };
const ANA_EKRANA_EKLE = { ad: "Ana Ekrana Ekle’yi seç", simge: "ana-ekrana-ekle" };
const PAYLAS = { ad: "Paylaş’a dokun", simge: "paylas" };
const SON = { ad: "Ekle’ye dokun, Yaver’i oradan aç" };

// Safari 27'de Paylaş adres çubuğunun solundaki menüdedir, 26'da sağdaki üç noktada,
// daha eskisinde doğrudan araç çubuğunda.
export function eklemeAdimlari(safariSurumu) {
  if (safariSurumu >= 27) {
    return [{ ad: "Sayfa menüsüne dokun", alt: "Adres çubuğunun solundaki simge", simge: "sayfa-menusu" }, PAYLAS, DAHA_FAZLA, ANA_EKRANA_EKLE, SON];
  }
  if (safariSurumu === 26) {
    return [{ ad: "Daha Fazla’ya dokun", alt: "Adres çubuğunun sağındaki üç nokta", simge: "fazla" }, PAYLAS, { ...ANA_EKRANA_EKLE, alt: "Yoksa önce Daha Fazla’ya dokun" }, SON];
  }
  const nerede = safariSurumu ? "Ekranın altındaki araç çubuğunda" : "Tarayıcının adres çubuğunda ya da menüsünde";
  return [{ ...PAYLAS, alt: nerede }, { ...ANA_EKRANA_EKLE, alt: "Listeyi aşağı kaydırınca görünür" }, SON];
}

export function anlatimEkrani({ ortam, tarayicidaSurdur }) {
  const safari = ortam.safariSurumu !== null;
  const satirlar = eklemeAdimlari(ortam.safariSurumu).map(({ ad, alt, simge }, i) => satir({
    on: oge("span", { sinif: "adim-no", "aria-hidden": "true" }, i + 1),
    ad,
    alt,
    son: oge("span", { sinif: "adim-simge" }, simge
      ? ikon(simge)
      : oge("img", { src: "/ikon.svg", alt: "", width: 28, height: 28 })),
  }));

  return ekran({
    icerik: oge("main", { sinif: "icerik karsilama" },
      oge("img", { sinif: "uygulama-ikonu karsilama-gorsel", src: "/ikon.svg", alt: "", width: 88, height: 88 }),
      oge("h1", {}, "Yaver’i ana ekranına ekle"),
      oge("p", { sinif: "karsilama-metin" }, "Uygulama gibi açılır, telefonunda kendi simgesi olur."),
      oge("div", { sinif: "adimlar" },
        grup(satirlar, "Adımlar"),
        ortam.safariSurumu >= 26 && oge("p", { sinif: "dip-not" }, "Ekranın altında araç çubuğu görüyorsan Paylaş doğrudan oradadır.")),
      oge("div", { sinif: "karsilama-alt" },
        oge("button", { type: "button", sinif: "dugme dugme-yalin", olaylar: { click: tarayicidaSurdur } },
          safari ? "Safari’de devam et" : "Tarayıcıda devam et"))),
  });
}
