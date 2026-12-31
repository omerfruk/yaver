// Öğe üretmenin tek yolu. Metin her zaman metin düğümü olur; Mac'ten gelen bir ad
// hiçbir koşulda biçimleme diye yorumlanmaz.

const SVG = "http://www.w3.org/2000/svg";
const YASAK = /^(on|style$|innerhtml$|outerhtml$|srcdoc$)/i;

export function oge(etiket, ozellikler = {}, ...cocuklar) {
  const o = document.createElement(etiket);
  for (const [ad, deger] of Object.entries(ozellikler ?? {})) {
    if (deger === undefined || deger === null || deger === false) continue;
    if (ad === "sinif") o.className = deger;
    else if (ad === "olaylar") for (const [tur, islev] of Object.entries(deger)) o.addEventListener(tur, islev);
    else if (YASAK.test(ad)) throw new TypeError(`bu öznitelik yazılamaz: ${ad}`);
    else o.setAttribute(ad, deger === true ? "" : String(deger));
  }
  ekle(o, cocuklar);
  return o;
}

export function ekle(hedef, cocuklar) {
  for (const c of cocuklar.flat(Infinity)) {
    if (c === undefined || c === null || c === false) continue;
    hedef.append(typeof c === "object" ? c : document.createTextNode(String(c)));
  }
}

export function ikon(ad, sinif = "") {
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("class", `ikon ${sinif}`.trim());
  svg.setAttribute("aria-hidden", "true");
  const kullan = document.createElementNS(SVG, "use");
  kullan.setAttribute("href", `#${ad}`);
  svg.append(kullan);
  return svg;
}

// Cihaz çizimi: ikon değildir, rengini ve geçişlerini kendisi taşır (bkz. ikonlar.svg).
export function cizim(ad, sinif = "") {
  const svg = ikon(ad);
  svg.setAttribute("class", `cizim ${sinif}`.trim());
  return svg;
}

// Mac'in kendi resmi; çizimle aynı tuvaldedir, onun yerine geçer. Süstür, ekran okuyucu geçer.
export function resim(adres, bozuksa) {
  return oge("img", { sinif: "cizim", src: adres, alt: "", draggable: "false", decoding: "async", olaylar: { error: bozuksa } });
}

export function gosterge() {
  const g = ikon("gosterge", "gosterge kalir");
  g.removeAttribute("aria-hidden");
  g.setAttribute("role", "img");
  g.setAttribute("aria-label", "Yükleniyor");
  return g;
}

// Çizimler belgeye bir kez alınır. Dosyaya dışarıdan bağlanan her <use> kendi
// isteğini açar ve ikonlar ekrana sonradan düşer.
export async function ikonlariYukle(yol) {
  try {
    const metin = await (await fetch(yol)).text();
    const belge = new DOMParser().parseFromString(metin, "image/svg+xml");
    const depo = document.importNode(belge.documentElement, true);
    depo.setAttribute("class", "ikon-deposu");
    depo.setAttribute("aria-hidden", "true");
    document.body.prepend(depo);
  } catch {
    // İkonsuz arayüz de kullanılır: her düğmenin yazısı ya da etiketi vardır.
  }
}
