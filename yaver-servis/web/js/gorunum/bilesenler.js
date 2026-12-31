// Birden çok ekranın kullandığı küçük parçalar.

import { oge, ikon, gosterge } from "./dom.js";

export function ustCubuk({ baslik, geri, geriEtiketi, sag = [] }) {
  return oge("header", { sinif: "ust-cubuk" },
    oge("div", {}, geri && yuvarlakDugme({ simge: "geri", etiket: geriEtiketi ?? "Geri", bas: geri })),
    // Büyük başlık zaten okunur; küçüğü ekran okuyucuya ikinci kez söylenmez.
    oge("div", { sinif: "kucuk-baslik", "aria-hidden": "true" }, baslik),
    oge("div", {}, sag));
}

export function yuvarlakDugme({ simge, etiket, bas, cam = true }) {
  return oge("button", {
    type: "button", sinif: `dugme-yuvarlak${cam ? " cam" : ""}`, "aria-label": etiket, olaylar: { click: bas },
  }, ikon(simge));
}

export function dugme({ metin, simge, tur = "", bas }) {
  return oge("button", { type: "button", sinif: `dugme ${tur}`.trim(), olaylar: { click: bas } },
    simge && ikon(simge, "ikon-kucuk"), oge("span", {}, metin));
}

export function grup(satirlar, etiket) {
  return oge("ul", { sinif: "grup", role: "list", "aria-label": etiket }, satirlar.map((s) => oge("li", {}, s)));
}

export function satir({ simge, on, ad, alt, son, bas }) {
  const icerik = [
    on ?? (simge && oge("span", { sinif: "satir-ikon" }, ikon(simge))),
    oge("span", { sinif: "satir-govde" },
      oge("span", { sinif: "satir-ad", role: "presentation" }, ad),
      alt && oge("div", { sinif: "satir-alt" }, alt)),
    son,
  ];
  const sinif = `satir${alt ? " satir-iki" : ""}`;
  return bas
    ? oge("button", { type: "button", sinif, olaylar: { click: bas } }, icerik)
    : oge("div", { sinif }, icerik);
}

export const satirOku = () => ikon("ileri", "satir-ok");

// Durum hiçbir zaman yalnızca renkle anlatılmaz: işaretlerin biçimi de ayrıdır.
const ISARETLER = {
  acik: () => oge("span", { sinif: "isaret isaret-dolu" }),
  bagli: () => oge("span", { sinif: "isaret isaret-bagli" }),
  bekliyor: () => gosterge(),
  yeniden: () => oge("span", { sinif: "isaret isaret-nabiz" }),
  yavas: () => oge("span", { sinif: "isaret isaret-yavas" }),
  kapali: () => oge("span", { sinif: "isaret isaret-bos" }),
  dikkat: () => ikon("uyari", "ikon-dikkat"),
  koptu: () => ikon("uyari", "ikon-hata"),
};

export function rozet(isaret, metin) {
  return oge("div", { sinif: `rozet rozet-${isaret}` }, ISARETLER[isaret](), oge("span", {}, metin));
}

// `kart`: yazı doğrudan zeminde duracaksa (itilen ekran, oturum listesi) kendi cam kartını taşır;
// zaten bir yüzeyin içindeyse (kopma iletisi) taşımaz, cam içinde cam olmaz.
export function bosDurum({ simge, baslik, metin, eylem, kart = false }) {
  return oge("div", { sinif: `bos-durum${kart ? " cam-kart" : ""}` }, ikon(simge, "ikon-buyuk"), oge("h2", {}, baslik), oge("p", {}, metin), eylem);
}
