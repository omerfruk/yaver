// Olmuş bitmiş bir işi söyleyen kısa şerit. Eylem isteyen hata burada gösterilmez.

import { oge, ikon } from "./dom.js";

const SURE = 2500;
let acik = null;

export function bildir(metin, simge = "onay", sure = SURE) {
  acik?.();
  const serit = oge("div", { sinif: "bildirim cam", role: "status" }, ikon(simge, "ikon-kucuk"));
  // Açık bir sayfa tarayıcının en üst katmanındadır; şerit onun dışında kalırsa görünmez. Kapağın
  // içindeki şerit de kapak gibi koyudur. Üstüne alt ekran açılmış kapak (`inert`) sayılmaz:
  // şerit onun içinde, ekranın altında kalırdı.
  const sonuncu = (secici) => [...document.querySelectorAll(secici)].at(-1);
  (sonuncu("dialog[open]") ?? sonuncu(".kapak:not(.kapak-gidiyor):not([inert])") ?? document.body).append(serit);
  // Metin sonradan eklenir: ekran okuyucu yalnızca değişen canlı bölgeyi okur.
  serit.append(oge("span", {}, metin));
  serit.getBoundingClientRect();
  serit.classList.add("acik");

  const sayac = setTimeout(kapat, sure);
  function kapat() {
    clearTimeout(sayac);
    if (acik === kapat) acik = null;
    serit.classList.remove("acik");
    setTimeout(() => serit.remove(), 350);
  }
  acik = kapat;
}
