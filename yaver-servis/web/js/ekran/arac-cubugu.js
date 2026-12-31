// Uzak ekranın yüzen araç çubuğu: kip değiştirici, klavye, uygulama değiştirme ve "•••". Ekran kullanılırken üst denetimlerle
// birlikte tek küçük düğmeye iner; o düğme köşeden köşeye taşınır, çünkü altındaki Dock'a ya
// da menüye dokunmak gerekebilir. Hiçbir zaman tamamen kaybolmaz: geri çağıracak hareket yoktur.

import { ikon, oge } from "../gorunum/dom.js";
import { yuvarlakDugme } from "../gorunum/bilesenler.js";
import { menuAc } from "../gorunum/menu.js";
import { egri, hareketAz } from "../gorunum/yerlestir.js";

const KUCULME_GECIKMESI = 4000;
const TASIMA_PAYI = 8;
const KIPLER = [["dogrudan", "parmak", "Doğrudan"], ["dortgen", "imlec", "İzleme dörtgeni"]];

const uyar = (sorgu) => typeof matchMedia === "function" && matchMedia(sorgu).matches;
// Çubuğun dikey durduğu koşul; ekran.css'tekiyle aynıdır.
const YATAY = "(min-width: 540px) and (max-height: 500px)";

//   sahne                bkz. gorunum/kapak.js
//   kipDegisti(kip), menu(), klavyeAc(), uygulamaDegistir()
//   kose, koseDegisti    küçük düğmenin hatırlanan köşesi: "sol-ust" | "sag-ust" | "sol-alt" | "sag-alt"
export function aracCubuguKur({ sahne, kip, kipDegisti, menu, klavyeAc, uygulamaDegistir, kose, koseDegisti }) {
  let sayac = null;
  let tasima = null;
  let tasindi = false;

  const kipDugmeleri = KIPLER.map(([ad, simge, etiket]) => oge("button", {
    type: "button", role: "radio", sinif: "arac-dugme", "aria-label": etiket, olaylar: { click: () => kipSec(ad) },
  }, ikon(simge)));
  const degistirici = oge("div", { sinif: "kip-degistirici", role: "radiogroup", "aria-label": "Dokunma kipi" },
    oge("span", { sinif: "kip-baloncugu", "aria-hidden": "true" }), kipDugmeleri);
  const aracDugmesi = (simge, etiket, bas) => oge("button", { type: "button", sinif: "arac-dugme", "aria-label": etiket, olaylar: { click: bas } }, ikon(simge));
  const fazla = aracDugmesi("fazla", "Daha fazla", () => menuAc(fazla, menu(), { yanda: uyar(YATAY) }));
  const cubuk = oge("div", { sinif: "arac-cubugu cam", role: "toolbar", "aria-label": "Ekran araçları" }, degistirici,
    aracDugmesi("klavye", "Klavye", klavyeAc), aracDugmesi("komut-gecis", "Uygulama değiştir", uygulamaDegistir), fazla);
  const topu = yuvarlakDugme({ simge: "imlec", etiket: "Ekran araçlarını aç", bas: () => { if (!tasindi) ac(); } });
  topu.classList.add("arac-topu");
  topu.dataset.kose = kose;
  sahne.alt.append(cubuk);
  sahne.oge.append(topu);

  function kipiCiz() {
    degistirici.dataset.kip = kip;
    KIPLER.forEach(([ad], i) => {
      kipDugmeleri[i].setAttribute("aria-checked", String(ad === kip));
      // Radyo grubunda sekme tuşu yalnızca seçili olana uğrar, oklar geçirir.
      kipDugmeleri[i].setAttribute("tabindex", ad === kip ? "0" : "-1");
    });
    topu.replaceChildren(ikon(KIPLER.find(([ad]) => ad === kip)[1]));
  }

  function kipSec(yeni) {
    if (yeni === kip) return;
    kip = yeni;
    kipiCiz();
    kipDegisti(kip);
  }

  degistirici.addEventListener("keydown", (o) => {
    if (!["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(o.key)) return;
    o.preventDefault();
    kipSec(KIPLER.find(([ad]) => ad !== kip)[0]);
    kipDugmeleri[KIPLER.findIndex(([ad]) => ad === kip)].focus();
  });

  function ac() {
    clearTimeout(sayac);
    sayac = null;
    sahne.oge.classList.remove("araclar-kucuk");
  }

  function kucult() {
    sayac = null;
    // Karşıtlığı artıran kullanıcı küçük ve soluk bir düğmeyi aramasın.
    if (uyar("(prefers-contrast: more)") || sahne.oge.dataset.hal !== "bagli" || sahne.oge.dataset.klavye !== undefined || sahne.oge.querySelector("dialog[open]")) return;
    sahne.oge.classList.add("araclar-kucuk");
  }

  // ---- küçük düğmeyi taşıma ----

  topu.addEventListener("pointerdown", (o) => {
    if (!o.isPrimary) return;
    tasindi = false;
    tasima = { x: o.clientX, y: o.clientY, suruyor: false };
    topu.setPointerCapture(o.pointerId);
  });
  topu.addEventListener("pointermove", (o) => {
    if (!tasima) return;
    const dx = o.clientX - tasima.x, dy = o.clientY - tasima.y;
    if (!tasima.suruyor && Math.hypot(dx, dy) < TASIMA_PAYI) return;
    tasima.suruyor = true;
    topu.style.setProperty("transform", `translate(${dx}px, ${dy}px)`);
  });
  const birak = (o) => {
    // Sürüklemenin ardından gelen tıklama düğmeyi açmasın.
    tasindi = Boolean(tasima?.suruyor);
    tasima = null;
    if (!tasindi) return;
    const once = topu.getBoundingClientRect();
    topu.style.setProperty("transform", "none");
    if (o.type === "pointerup") {
      const yeni = `${once.left + once.width / 2 < innerWidth / 2 ? "sol" : "sag"}-${once.top + once.height / 2 < innerHeight / 2 ? "ust" : "alt"}`;
      if (yeni !== topu.dataset.kose) koseDegisti(yeni);
      topu.dataset.kose = yeni;
    }
    const son = topu.getBoundingClientRect();
    if (typeof topu.animate !== "function" || hareketAz()) return;
    topu.animate([{ transform: `translate(${once.left - son.left}px, ${once.top - son.top}px)` }, { transform: "none" }], { duration: 300, easing: egri() });
  };
  topu.addEventListener("pointerup", birak);
  topu.addEventListener("pointercancel", birak);

  kipiCiz();
  return {
    ac,
    // Uzaktaki ekrana dokunuldu.
    dokunuldu() { if (sayac === null && !sahne.oge.classList.contains("araclar-kucuk")) sayac = setTimeout(kucult, KUCULME_GECIKMESI); },
    kapat() { clearTimeout(sayac); },
  };
}
