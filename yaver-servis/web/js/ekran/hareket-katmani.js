// Görüntünün üstündeki saydam katman: parmakları yakalar, hareket tanıyıcıya verir. Görüntünün
// dışındaki boşluğu da kaplar; dik tutuşta başparmak orada gezinir. noVNC'nin kendi dokunma
// yorumu bunun altında kalır, hiç çalışmaz.

import { oge } from "../gorunum/dom.js";
import { hareketTaniyiciKur } from "../cekirdek/hareket.js";

export function hareketKatmaniKur({ kutu, olay }) {
  const taniyici = hareketTaniyiciKur(olay);
  const katman = oge("div", { sinif: "uzak-katman" });
  let kose = { left: 0, top: 0 };

  const parmaklar = (o) => [...o.targetTouches].map((p) => ({ id: p.identifier, x: p.clientX - kose.left, y: p.clientY - kose.top }));
  const dinle = (tur, is) => katman.addEventListener(tur, (o) => {
    // Durdurulmazsa iOS aynı dokunuştan fare olayı üretir, sayfayı yakınlaştırır ya da büyüteç açar.
    if (o.cancelable) o.preventDefault();
    is(o);
  }, { passive: false });

  dinle("touchstart", (o) => {
    if (taniyici.hal === "bos") kose = kutu.getBoundingClientRect();
    taniyici.dokunuldu(parmaklar(o), o.timeStamp);
  });
  dinle("touchmove", (o) => taniyici.oynadi(parmaklar(o), o.timeStamp));
  dinle("touchend", (o) => taniyici.kalkti(parmaklar(o), o.timeStamp));
  dinle("touchcancel", () => taniyici.iptal());
  katman.addEventListener("contextmenu", (o) => o.preventDefault());
  kutu.append(katman);

  return { iptal: () => taniyici.iptal() };
}
