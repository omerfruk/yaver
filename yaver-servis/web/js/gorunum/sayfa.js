// Alttan açılan sayfa. Tarayıcının <dialog>'u odağı ve arkadaki içeriğin
// kapatılmasını sağlar; sürükleme ve kapanış hareketi burada.

import { oge } from "./dom.js";
import { yuvarlakDugme } from "./bilesenler.js";
import { kenarSeridi, ustSeridiTazele } from "./sahne.js";

const KAPANIS_HIZI = 0.5;   // px/ms
const KAPANIS_ORANI = 0.3;
let acikSayfa = null;

// `kok`: sayfanın konduğu öğe (koyu bir kapaktan açılan sayfa onun içine konur).
//   dolu()   doğruysa kullanıcı bir şey yazmıştır: perdeye değen parmak onu götürmez
export function sayfaAc({ baslik, icerik, kapaninca, kok = document.body, dolu = () => false }) {
  acikSayfa?.kapat();

  const govde = oge("div", { sinif: "sayfa-icerik" }, icerik);
  const ust = oge("div", { sinif: "sayfa-ust" },
    oge("div", { sinif: "sayfa-tutamac" }),
    oge("div", { sinif: "sayfa-baslik-satiri" },
      yuvarlakDugme({ simge: "kapat", etiket: "Kapat", cam: false, bas: () => kapat() }),
      // Odak ilk düğmeye değil başlığa gider: okuyucu önce ne açıldığını söyler.
      oge("h2", { sinif: "sayfa-baslik", id: "sayfa-basligi", tabindex: "-1", autofocus: true }, baslik)));
  const perde = oge("div", { sinif: "perde", olaylar: { click: () => (dolu() ? geriYayla() : kapat()) } });
  // Kapak listenin üstüne açılır; sayfanın altında görünen en son ekrandır. Koyu bir kapağın
  // sayfası da koyudur (menüsü gibi).
  const alttaki = [...document.querySelectorAll(".ekran")].at(-1);
  // Perde ekranın dışındaki durum çubuğunu karartamaz; şeritler onun rengini bildirir.
  const seritler = [kenarSeridi("ust", alttaki?.dataset.zemin), kenarSeridi("alt", alttaki?.dataset.zemin)];
  const panel = oge("div", { sinif: "sayfa cam-yogun" }, ust, govde);
  const katman = oge("dialog", { sinif: `katman${alttaki?.classList.contains("koyu-alan") ? " koyu-alan" : ""}`, "aria-labelledby": "sayfa-basligi" }, perde, seritler, panel);
  kok.append(katman);
  katman.showModal();
  katman.getBoundingClientRect();
  katman.classList.add("acik");

  function geriYayla() {
    panel.style.setProperty("--suruk", "10px");
    setTimeout(() => panel.style.setProperty("--suruk", "0px"), 120);
  }

  let kapaniyor = false;
  // Kapanış CSS'e bırakılmaz: Safari kapanan <dialog>'u en üst katmanda tutmaz.
  function kapat() {
    if (kapaniyor) return;
    kapaniyor = true;
    if (acikSayfa === denetim) acikSayfa = null;
    kapaninca?.();
    seritler.forEach((s) => s.remove());
    katman.classList.remove("acik", "surukleniyor");
    const bitir = () => {
      clearTimeout(yedek);
      katman.close();
      katman.remove();
      ustSeridiTazele();
    };
    const yedek = setTimeout(bitir, 800);
    panel.addEventListener("transitionend", (o) => { if (o.target === panel && o.propertyName === "transform") bitir(); });
  }

  katman.addEventListener("cancel", (o) => { o.preventDefault(); kapat(); });
  suruklenebilir(ust, panel, katman, kapat);

  const denetim = { kapat };
  acikSayfa = denetim;
  return denetim;
}

export function sayfayiKapat() { acikSayfa?.kapat(); }
export const sayfaAcikMi = () => acikSayfa !== null;

function suruklenebilir(tutamak, panel, katman, kapat) {
  let basla = null;
  tutamak.addEventListener("pointerdown", (o) => {
    if (!o.isPrimary || o.target.closest("button")) return;
    basla = { y: o.clientY, son: o.clientY, an: o.timeStamp, hiz: 0 };
    tutamak.setPointerCapture(o.pointerId);
    katman.classList.add("surukleniyor");
  });
  tutamak.addEventListener("pointermove", (o) => {
    if (!basla) return;
    const sure = o.timeStamp - basla.an;
    if (sure > 0) basla.hiz = (o.clientY - basla.son) / sure;
    basla.son = o.clientY; basla.an = o.timeStamp;
    panel.style.setProperty("--suruk", `${direnc(o.clientY - basla.y)}px`);
  });
  const birak = (o) => {
    if (!basla) return;
    const yol = o.clientY - basla.y;
    // Parmak durup sonra kalktıysa son hareketin hızı sayılmaz.
    const hiz = o.timeStamp - basla.an < 80 ? basla.hiz : 0;
    basla = null;
    katman.classList.remove("surukleniyor");
    if (o.type === "pointerup" && (hiz > KAPANIS_HIZI || yol > panel.offsetHeight * KAPANIS_ORANI)) kapat();
    else panel.style.setProperty("--suruk", "0px");
  };
  tutamak.addEventListener("pointerup", birak);
  tutamak.addEventListener("pointercancel", birak);
}

// Aşağı 1:1 izlenir, yukarı çekince lastik gibi direnir.
export function direnc(yol) { return yol >= 0 ? yol : -(Math.abs(yol) ** 0.7); }
