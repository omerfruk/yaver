// Ajanın programını tanıtan simge: programın kendi logosu, yoksa adının iki harfi.
// Logolar şirketlerin markası olduğu için Yaver'le gelmez; isteyen Mac'inde bir klasöre koyar, servis
// oradan sunar (belgeler/logolar.md). Buradaki logolar.json bu yüzden boştur.

import { oge } from "./dom.js";
import { programHarfi } from "../cekirdek/ajanlar.js";

const DOSYA = /^([a-z0-9-]+)(\.tek)?\.(?:svg|png)$/;
let logolar = new Map();

//   yol   dosya adlarının listesi: ["claude.svg", "codex.tek.svg"]
export async function logolariYukle(yol) {
  try {
    const eslesmeler = (await (await fetch(yol)).json()).map((d) => DOSYA.exec(d)).filter(Boolean);
    logolar = new Map(eslesmeler.map(([dosya, program, tek]) => [program, { adres: `/logolar/${dosya}`, tek: Boolean(tek) }]));
  } catch {
    // Harfler de programları ayırır.
  }
}

export function programSimgesi(program) {
  const logo = logolar.get(program);
  if (!logo) return oge("span", { sinif: "program-simgesi program-harf" }, programHarfi(program));
  return oge("span", { sinif: `program-simgesi${logo.tek ? " program-tek" : ""}` }, oge("img", { src: logo.adres, alt: "", draggable: "false" }));
}
