// Ajan satırları. Liste birkaç saniyede bir yenilenir; satır bir kez kurulur, yerinde güncellenir:
// dönen gösterge baştan başlamaz, simge yeniden yüklenmez, basılan satır parmağın altından gitmez.

import { oge, ikon, gosterge } from "./dom.js";
import { satirOku } from "./bilesenler.js";
import { cocuklariEsitle } from "./yerlestir.js";
import { programSimgesi } from "./program-simgesi.js";
import { ajanSuresi, durumBilgisi, programAdi } from "../cekirdek/ajanlar.js";

const yaz = (o, metin) => { if (o.textContent !== metin) o.textContent = metin; };

// Programın simgesi, sağ alt köşesinde durumun işareti. Ekran okuyucu yalnızca programın adını
// okur: durum yazıyla da söylenir.
export function ajanKarosu(ilk) {
  const isaret = oge("span");
  const karo = oge("span", { sinif: "ajan-karosu", role: "img" });
  let son = {};
  function guncelle({ program, durum }) {
    if (program !== son.program) {
      karo.setAttribute("aria-label", programAdi(program) || "Ajan");
      karo.replaceChildren(programSimgesi(program), isaret);
    }
    if (durum !== son.durum) {
      const { simge } = durumBilgisi(durum);
      isaret.className = `durum-isareti isaret-${durum}`;
      isaret.replaceChildren(simge ? ikon(simge) : gosterge());
    }
    son = { program, durum };
  }
  guncelle(ilk);
  return { oge: karo, guncelle };
}

//   alt: ikinci satırda ne yazacağı ("durum", "proje", "mac"); boş olan atlanır
function ajanSatiri({ ajan: ilk, alt, bas }) {
  let ajan = ilk;
  const karo = ajanKarosu(ajan);
  const ad = oge("span", { sinif: "satir-ad" });
  const durumYazisi = oge("span");
  const kalan = oge("span");
  const sure = oge("span", { sinif: "ajan-suresi" });
  const satir = oge("button", { type: "button", sinif: "satir satir-iki", olaylar: { click: () => bas(ajan) } },
    karo.oge, oge("span", { sinif: "satir-govde" }, ad, oge("span", { sinif: "satir-alt" }, durumYazisi, kalan)), sure, satirOku());

  function guncelle(yeni) {
    ajan = yeni;
    karo.guncelle(ajan);
    durumYazisi.className = `ajan-durumu ajan-yazi-${ajan.durum}`;
    yaz(ad, ajan.baslik);
    yaz(durumYazisi, alt.includes("durum") ? durumBilgisi(ajan.durum).metin : "");
    const parcalar = [alt.includes("proje") && ajan.proje, alt.includes("mac") && ajan.mac.ad].filter(Boolean).join(" · ");
    yaz(kalan, alt.includes("durum") && parcalar ? ` · ${parcalar}` : parcalar);
    yaz(sure, ajanSuresi(ajan));
  }
  guncelle(ajan);
  return { oge: oge("li", {}, satir), guncelle };
}

export function ajanGrubu({ etiket, alt, bas }) {
  const kap = oge("ul", { sinif: "grup ajan-grubu", role: "list", "aria-label": etiket });
  const satirlar = new Map();
  return {
    oge: kap,
    esitle(ajanlar) {
      const kalan = new Set(ajanlar.map((a) => a.anahtar));
      for (const anahtar of [...satirlar.keys()]) if (!kalan.has(anahtar)) satirlar.delete(anahtar);
      for (const ajan of ajanlar) {
        const var_ = satirlar.get(ajan.anahtar);
        if (var_) var_.guncelle(ajan);
        else satirlar.set(ajan.anahtar, ajanSatiri({ ajan, alt, bas }));
      }
      cocuklariEsitle(kap, ajanlar.map((a) => satirlar.get(a.anahtar).oge));
    },
  };
}
