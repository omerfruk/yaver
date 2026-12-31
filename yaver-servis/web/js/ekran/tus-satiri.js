// Klavye açıkken onun üstünde duran tuşlar (parça: gorunum/tus-cubugu.js).

import { tusCubugu } from "../gorunum/tus-cubugu.js";

const deg = (ad, metin, etiket) => ({ ad, metin, etiket, degistirici: true });
const ok = (ad, metin, etiket) => ({ ad, metin, etiket, yinele: true });
const TUSLAR = [
  [
    { ad: "esc", metin: "esc", etiket: "Escape" }, { ad: "tab", metin: "tab", etiket: "Tab" },
    deg("kontrol", "⌃", "Control"), deg("secenek", "⌥", "Option"), deg("ust", "⇧", "Shift"), deg("komut", "⌘", "Command"),
  ],
  [ok("sol", "←", "Sol ok"), ok("asagi", "↓", "Aşağı ok"), ok("yukari", "↑", "Yukarı ok"), ok("sag", "→", "Sağ ok")],
  [
    { ad: "kopyala", metin: "⌘C", etiket: "Kopyala, Command C" }, { ad: "yapistir", metin: "⌘V", etiket: "Yapıştır, Command V" },
    { ad: "uygulama", metin: "⌘⇥", etiket: "Uygulama değiştir, Command Tab" }, { ad: "spotlight", metin: "⌘␣", etiket: "Spotlight, Command boşluk" },
  ],
];
const KISAYOLLAR = { kopyala: "c", yapistir: "v", uygulama: "tab", spotlight: "bosluk" };

export function tusSatiriKur({ tuslar, klavyeyiKapat }) {
  return tusCubugu({
    etiket: "Mac tuşları", gruplar: TUSLAR, degistiriciler: tuslar.degistiriciler,
    sabit: { ad: "klavye-indir", simge: "klavye-indir", etiket: "Klavyeyi indir" },
    bas(ad) {
      if (ad === "klavye-indir") klavyeyiKapat();
      else if (KISAYOLLAR[ad]) tuslar.kisayol(["komut"], KISAYOLLAR[ad]);
      else tuslar.bas(ad);
    },
  });
}
