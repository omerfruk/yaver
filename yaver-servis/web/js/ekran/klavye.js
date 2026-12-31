// Sistem klavyesini uzak Mac'e bağlar. Yazılanlar görünmeyen bir alana gelir ve orada hiç
// birikmez: her giriş durdurulur, tuş olarak yollanır. iOS'un düzeltmesi, tahmini ve çift
// boşluğu bu yüzden çalışacak metin bulamaz.

import { oge } from "../gorunum/dom.js";
import { kaydirmadanOdakla } from "../gorunum/alan.js";
import { disKlavyeTusu } from "../cekirdek/uzak-tuslar.js";

// Alan boş olsaydı iOS silme tuşunu iletmezdi. Nokta, ardından gelen boşluğun "çift boşluk"
// sayılmasını ve otomatik büyük harfi de tetiklemez.
const DOLGU = ".";

const SILMELER = { deleteContentBackward: [[], "sil"], deleteContentForward: [[], "ileri-sil"], deleteWordBackward: [["secenek"], "sil"], deleteSoftLineBackward: [["komut"], "sil"] };

//   tuslar        cekirdek/uzak-tuslar.js
//   degisti(acik) klavye açıldı ya da kapandı
export function uzakKlavyeKur({ kap, tuslar, degisti }) {
  const alan = oge("textarea", {
    sinif: "uzak-klavye-alani", rows: "1", tabindex: "-1", "aria-label": "Mac’e yaz",
    autocapitalize: "none", autocorrect: "off", autocomplete: "off", spellcheck: "false", writingsuggestions: "false", enterkeyhint: "enter",
  });
  kap.append(alan);

  function bosalt() {
    alan.value = DOLGU;
    alan.setSelectionRange(DOLGU.length, DOLGU.length);
  }
  const vur = ({ ekler, ne }) => (ekler.length ? tuslar.kisayol(ekler, ne) : tuslar.bas(ne));

  alan.addEventListener("keydown", (o) => {
    if (o.isComposing || o.keyCode === 229) return;
    const tus = disKlavyeTusu(o);
    if (!tus) return;
    o.preventDefault();
    vur(tus);
  });

  alan.addEventListener("beforeinput", (o) => {
    // Birleştirilen harf (ölü tuş, Japonca) durdurulamaz; bitince `compositionend` ile gelir.
    if (o.isComposing || /Composition/.test(o.inputType)) return;
    o.preventDefault();
    if (o.inputType === "insertText") return void tuslar.yaz(o.data ?? "");
    if (o.inputType === "insertLineBreak" || o.inputType === "insertParagraph") return void tuslar.bas("enter");
    const silme = SILMELER[o.inputType];
    // Gerisi (düzeltme önerisi, yapıştırma, geri alma) yok sayılır: düzeltilecek metin
    // Mac'tedir, telefonun panosu da buradan Mac'e gitmez.
    if (silme) vur({ ekler: silme[0], ne: silme[1] });
  });
  // Durdurulamayan giriş alanda birikir; oradan bir kez alınır.
  function birikeniYolla() {
    const { value } = alan;
    bosalt();
    if (value.length < DOLGU.length) tuslar.bas("sil");
    else if (value.startsWith(DOLGU)) tuslar.yaz(value.slice(DOLGU.length));
  }
  alan.addEventListener("compositionend", birikeniYolla);
  alan.addEventListener("input", (o) => { if (!o.isComposing) birikeniYolla(); });
  alan.addEventListener("focus", () => { bosalt(); degisti(true); });
  alan.addEventListener("blur", () => {
    // Çubuk gizlenince basılı ⌘ görünmez; sonraki dokunuşa karışmasın.
    tuslar.sifirla();
    alan.value = "";
    degisti(false);
  });

  return {
    // iOS klavyeyi yalnızca bir dokunuşun içinde verilen odakla açar.
    ac: () => kaydirmadanOdakla(alan),
    kapat: () => alan.blur(),
    acikMi: () => document.activeElement === alan,
  };
}
