// Bir düğmeden açılan menü. Dışına dokunmak yalnızca menüyü kapatır, alttaki öğeye geçmez;
// sistemin menüleri de öyledir. Bu yüzden bütün ekranı kaplayan saydam bir <dialog>'un içindedir.

import { oge, ikon } from "./dom.js";

const KENAR = 8;

// bolumler: [[{ metin, simge, bas, yikici, secili }, …], …]; aralarına ayırıcı girer.
// `yanda`: menü düğmenin üstünde ya da altında değil yanında açılır (dikey duran çubuk).
export function menuAc(dugme, bolumler, { yanda = false } = {}) {
  const satirlar = bolumler.map((b) => b.filter(Boolean).map(({ metin, simge, bas, yikici, secili }) => oge("button", {
    type: "button", sinif: `menu-satir${yikici ? " menu-satir-yikici" : ""}`,
    role: secili === undefined ? "menuitem" : "menuitemradio",
    "aria-checked": secili === undefined ? undefined : String(secili),
    olaylar: { click: () => { kapat(); bas(); } },
  }, simge ? ikon(simge, "ikon-kucuk") : oge("span", { sinif: "ikon-kucuk" }), oge("span", { sinif: "menu-metin" }, metin), secili && ikon("onay", "ikon-kucuk"))));
  const panel = oge("div", { sinif: "menu cam-yogun", role: "menu", tabindex: "-1", autofocus: true }, satirlar.map((b) => oge("div", { sinif: "menu-bolum", role: "group" }, b)));
  const katman = oge("dialog", { sinif: "katman", olaylar: { click: (o) => { if (o.target === katman) kapat(); } } }, panel);

  // Düğmenin köşesinden, ekranın hangi yarısındaysa öbür yana doğru açılır; ortadaki
  // düğmenin menüsü de ortadadır.
  const yer = dugme.getBoundingClientRect();
  const kayma = yer.left + yer.width / 2 - innerWidth / 2;
  const ortada = yer.width > 0 && Math.abs(kayma) < KENAR;
  const sagda = kayma > 0;
  const altta = yer.top + yer.height / 2 > innerHeight / 2;
  if (yanda) {
    panel.style.setProperty(sagda ? "right" : "left", `${(sagda ? innerWidth - yer.left : yer.right) + KENAR}px`);
  } else if (ortada) panel.classList.add("menu-ortada");
  else panel.style.setProperty(sagda ? "right" : "left", `${Math.max(KENAR, sagda ? innerWidth - yer.right : yer.left)}px`);
  const dikey = altta ? innerHeight - (yanda ? yer.bottom : yer.top - KENAR) : (yanda ? yer.top : yer.bottom + KENAR);
  panel.style.setProperty(altta ? "bottom" : "top", `${dikey}px`);
  // Yatayda menü sığmayabilir; taşmaz, kendi içinde kayar.
  panel.style.setProperty("--menu-yeri", `${innerHeight - dikey - KENAR}px`);
  panel.style.setProperty("transform-origin", `${altta ? "bottom" : "top"} ${ortada ? "center" : sagda ? "right" : "left"}`);

  // Koyu bir kapaktan açılan menü de koyudur.
  (dugme.closest(".ekran") ?? document.body).append(katman);
  dugme.setAttribute("aria-expanded", "true");
  katman.showModal();
  katman.getBoundingClientRect();
  katman.classList.add("acik");

  let kapaniyor = false;
  function kapat() {
    if (kapaniyor) return;
    kapaniyor = true;
    dugme.removeAttribute("aria-expanded");
    katman.classList.remove("acik");
    setTimeout(() => { katman.close(); katman.remove(); }, 200);
  }
  katman.addEventListener("cancel", (o) => { o.preventDefault(); kapat(); });
  katman.addEventListener("keydown", (o) => {
    const adim = { ArrowDown: 1, ArrowUp: -1 }[o.key];
    if (!adim) return;
    o.preventDefault();
    const hepsi = satirlar.flat();
    hepsi[(hepsi.indexOf(document.activeElement) + adim + hepsi.length) % hepsi.length].focus();
  });
  return { kapat };
}
