// Ortada duran onay penceresi. Yalnızca geri alınamayan işten önce açılır; bağlantıyı
// kapatmak gibi yinelenebilen işler sorulmaz.

import { oge } from "./dom.js";
import { dugme } from "./bilesenler.js";
import { kenarSeridi, ustSeridiTazele } from "./sahne.js";

const KAPANIS = 200;

// `bas`, onaylanınca çağrılır. Dışına dokunmak kapatmaz: soru yanıtsız kalmış sayılmasın.
export function uyariAc({ baslik, metin, eylem, bas, kok = document.body }) {
  const pencere = oge("div", { sinif: "uyari cam-yogun" },
    oge("h2", { sinif: "uyari-baslik", id: "uyari-basligi", tabindex: "-1", autofocus: true }, baslik),
    oge("p", { sinif: "uyari-metin", id: "uyari-metni" }, metin),
    oge("div", { sinif: "uyari-dugmeler" },
      dugme({ metin: "Vazgeç", bas: () => kapat() }),
      dugme({ metin: eylem, tur: "dugme-yikici", bas: () => { if (kapat()) bas(); } })));
  const zemin = (kok.closest?.(".ekran") ?? document.querySelector(".ekran"))?.dataset.zemin;
  const katman = oge("dialog", { sinif: "katman", role: "alertdialog", "aria-labelledby": "uyari-basligi", "aria-describedby": "uyari-metni" },
    oge("div", { sinif: "perde" }), kenarSeridi("ust", zemin), kenarSeridi("alt", zemin), pencere);
  kok.append(katman);
  katman.showModal();
  katman.getBoundingClientRect();
  katman.classList.add("acik");

  let kapaniyor = false;
  function kapat() {
    if (kapaniyor) return false;
    kapaniyor = true;
    katman.classList.remove("acik");
    setTimeout(() => { katman.close(); katman.remove(); ustSeridiTazele(); }, KAPANIS);
    return true;
  }
  katman.addEventListener("cancel", (o) => { o.preventDefault(); kapat(); });
  return { kapat };
}
