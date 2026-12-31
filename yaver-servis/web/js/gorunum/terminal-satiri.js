// Açık terminallerin satırları. Yazılar aynıysa satırlar yeniden kurulmaz; basılan satır parmağın
// altından gitmez.

import { oge } from "./dom.js";
import { satir, satirOku } from "./bilesenler.js";
import { ajanKarosu } from "./ajan-satiri.js";
import { uzunBasisKur } from "./uzun-basis.js";
import { ajanSuresi } from "../cekirdek/ajanlar.js";

//   macYaz    alt yazı Mac'in adıyla başlasın mı; sonda dursa uzun satırda ilk kesilen o olurdu
//   sinir     bundan fazlası "N Tane Daha"nın arkasındadır
//   basili(satirOgesi, terminal)   basılı tutunca (yalnızca ad verilebilen oturumda)
export function terminalGrubu({ etiket, macYaz = false, sinir = Infinity, bas, basili }) {
  const kap = oge("ul", { sinif: "grup terminal-grubu", role: "list", "aria-label": etiket });
  let terminaller = [];
  let hepsi = false;
  let sonImza = "";

  function terminalSatiri(t) {
    const sure = ajanSuresi({ zaman: t.zaman, durum: null });
    const s = satir({
      ...(t.ajan ? { on: ajanKarosu({ program: t.ajan, durum: t.durum ?? "acik" }).oge } : { simge: "terminal" }),
      ad: t.ad, alt: [macYaz && t.mac.ad, t.alt].filter(Boolean).join(" · ") || null,
      son: [sure && oge("span", { sinif: "ajan-suresi" }, sure), satirOku()], bas: () => bas(t),
    });
    if (basili && t.adVerilir) uzunBasisKur(s, () => basili(s, t));
    return oge("li", {}, s);
  }

  function ciz() {
    // Tek satırı gizleyen düğme, gizlediği kadar yer tutar.
    const gorunen = hepsi || terminaller.length <= sinir + 1 ? terminaller : terminaller.slice(0, sinir);
    const kalan = terminaller.length - gorunen.length;
    const imza = JSON.stringify([kalan, gorunen.map((t) => [t.anahtar, t.ad, t.alt, t.mac.ad, t.durum, t.adVerilir, ajanSuresi({ zaman: t.zaman, durum: null })])]);
    if (imza === sonImza) return;
    sonImza = imza;
    kap.replaceChildren(...gorunen.map(terminalSatiri), ...(kalan ? [oge("li", {},
      oge("button", { type: "button", sinif: "satir satir-eylem", olaylar: { click: () => { hepsi = true; ciz(); } } }, `${kalan} Tane Daha`))] : []));
  }

  return { oge: kap, esitle(yeni) { terminaller = yeni; ciz(); } };
}
