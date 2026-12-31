// Klavyenin üstünde duran, yatay kayan tuş çubuğu. Hangi tuşların olduğunu ve ne yaptıklarını
// bilmez; terminal ve uzak ekran kendi dizisini verir.
//
//   gruplar  [[tus, …], …]; aralarına ayırıcı girer. tus:
//     { ad, metin ya da simge, etiket }   etiket ekran okuyucuya söylenir
//     tek: true          tek karakterlik, dar ve eş genişlikli tuş
//     degistirici: true  ⌃ ⌥ ⇧ ⌘; hâlini `degistiriciler` tutar (cekirdek/degistiriciler.js)
//     yinele: true       basılı tutulunca yinelenir
//     metinMi: true      düğme değil, yalnızca yazı (örneğin seçili değer)
//   sabit    sağ uçta kaymadan duran tuş; sabitGoster(false) ile gizlenir
//   bas(ad)  tuşa basıldı. Tarayıcının tıklama olayı içinde çağrılır: panoya ancak orada erişilir.
//            Yinelenen basışlar bunun dışındadır.

import { oge, ikon } from "./dom.js";

const YINELEME_GECIKMESI = 400;
const YINELEME_ARASI = 60;
const OYNAMA = 8;
const HALLER = { kapali: ["", ""], "bir-kez": [" tus-bir-kez", ", bir kez"], kilitli: [" tus-kilitli", ", kilitli"] };

export function tusCubugu({ etiket, gruplar, sabit = null, bas, degistiriciler = null }) {
  const kaydirici = oge("div", { sinif: "tuslar" });
  const sabitYeri = oge("div", { sinif: "tus-sabit", hidden: !sabit }, sabit && tusKur(sabit));
  const cubuk = oge("div", { sinif: "tus-cubugu cam", role: "toolbar", "aria-label": etiket }, kaydirici, sabitYeri);
  let cizilenler = [];
  let sayac = null;

  // Odak yazı alanında kalır; kalmazsa her tuşta klavye kapanıp açılırdı.
  for (const tur of ["pointerdown", "mousedown"]) cubuk.addEventListener(tur, (o) => o.preventDefault());

  function tusKur(tus) {
    if (tus.metinMi) return oge("span", { sinif: "tus-metni", "aria-live": "polite" }, tus.metin);
    const dugme = oge("button", { type: "button", sinif: "tus", tabindex: "-1", "aria-label": tus.etiket ?? tus.metin },
      tus.simge ? ikon(tus.simge) : tus.metin);
    const temel = `tus${tus.tek ? " tus-tek" : ""}`;
    let baslangic = null;
    let yutulacak = false;    // yineleme başladıysa ya da parmak kaydıysa tıklama sayılmaz

    const birak = () => { clearTimeout(sayac); baslangic = null; dugme.classList.remove("basili"); };
    dugme.addEventListener("pointerdown", (o) => {
      baslangic = { x: o.clientX, y: o.clientY };
      yutulacak = false;
      dugme.classList.add("basili");
      if (!tus.yinele) return;
      const yinele = () => { yutulacak = true; bas(tus.ad); sayac = setTimeout(yinele, YINELEME_ARASI); };
      sayac = setTimeout(yinele, YINELEME_GECIKMESI);
    });
    dugme.addEventListener("pointermove", (o) => {
      if (!baslangic || Math.hypot(o.clientX - baslangic.x, o.clientY - baslangic.y) < OYNAMA) return;
      yutulacak = true;
      birak();
    });
    for (const tur of ["pointerup", "pointercancel", "pointerleave"]) dugme.addEventListener(tur, birak);
    dugme.addEventListener("click", () => {
      if (yutulacak) { yutulacak = false; return; }
      if (tus.degistirici) degistiriciler.dokun(tus.ad);
      else bas(tus.ad);
    });

    dugme.className = temel;
    if (tus.degistirici) {
      cizilenler.push(() => {
        const hal = degistiriciler.hal(tus.ad);
        const [sinif, ek] = HALLER[hal];
        dugme.className = temel + sinif;
        dugme.setAttribute("aria-pressed", String(hal !== "kapali"));
        dugme.setAttribute("aria-label", tus.etiket + ek);
      });
    }
    return dugme;
  }

  function gruplariYaz(yeni) {
    clearTimeout(sayac);
    cizilenler = [];
    kaydirici.replaceChildren(...yeni.flatMap((g, i) => [i > 0 && oge("span", { sinif: "tus-ayirici", "aria-hidden": "true" }), ...g.map(tusKur)]).filter(Boolean));
    kaydirici.scrollLeft = 0;
    degistiricileriCiz();
  }
  function degistiricileriCiz() { cizilenler.forEach((ciz) => ciz()); }
  gruplariYaz(gruplar);

  return {
    oge: cubuk,
    gruplariYaz,
    degistiricileriCiz,
    sabitGoster(goster) { sabitYeri.hidden = !goster; },
    birak() { clearTimeout(sayac); },
  };
}
