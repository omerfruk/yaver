// Anahtarlı liste: öğeler verilen sıraya getirilir, yerinde duranlara dokunulmaz. Yeri
// değişenler eski yerlerinden yenisine kayar; liste zıplamaz.

// Betikle oynatılan hareketler CSS'teki "hareketi azalt" kuralına uymaz; onu kendileri sorar.
export const hareketAz = () => typeof matchMedia === "function" && matchMedia("(prefers-reduced-motion: reduce)").matches;
export const egri = () => getComputedStyle(document.documentElement).getPropertyValue("--egri").trim() || "ease";

export function cocuklariEsitle(kap, istenen) {
  const kalacak = new Set(istenen);
  for (const c of [...kap.children]) if (!kalacak.has(c)) c.remove();
  istenen.forEach((o, i) => {
    const yerindeki = kap.children[i];
    if (yerindeki !== o) kap.insertBefore(o, yerindeki ?? null);
  });
}

// `ogeler()` izlenecek öğeleri verir; `degistir()` düzeni değiştirir.
export function kaydirarakDegistir(ogeler, degistir) {
  // Gizli öğenin yeri 0 okunur; ilk kez görünen bölüm ekranın tepesinden uçarak gelirdi.
  const once = new Map(ogeler().filter((o) => !o.hidden).map((o) => [o, o.getBoundingClientRect().top]));
  degistir();
  if (hareketAz()) return;
  for (const o of ogeler()) {
    const eski = once.get(o);
    if (eski === undefined || typeof o.animate !== "function") continue;
    const fark = eski - o.getBoundingClientRect().top;
    if (Math.abs(fark) < 1) continue;
    o.animate([{ transform: `translateY(${fark}px)` }, { transform: "none" }],
      { duration: 300, easing: egri() });
  }
}
