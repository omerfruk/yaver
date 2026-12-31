// Ana ekranın aşağı çekerek yenilemesi.
import { test } from "node:test";
import assert from "node:assert/strict";
import { belgeKur } from "./sahte-dom.mjs";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { maclerimEkrani } = await import("../web/js/ekranlar/maclerim.js");

function kur(t, yenile) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { oge } = maclerimEkrani({
    liste: () => [], yenile, cevrimici: () => true, sayfaninMaci: "ornek-mac.tail1234.ts.net",
    kapakVarMi: () => true, kapakAc() {}, sayfaYenile() {},
  });
  const kaydirici = oge.sinifla("kaydirici");
  return {
    kaydir(y) { kaydirici.scrollTop = y; kaydirici.olay("scroll"); },
    birak() { kaydirici.olay("touchend"); },
    async bitir() { t.mock.timers.tick(1000); await new Promise((c) => setImmediate(c)); },
    yenileniyor: () => oge.classList.contains("yenileniyor"),
    cekis: () => Number(oge.ozellikler.get("--cekis") ?? 0),
  };
}

test("çekip bırakınca gösterge yenileme bitince kaybolur", async (t) => {
  let sayi = 0;
  const e = kur(t, async () => { sayi += 1; });
  e.kaydir(-80);
  assert.equal(e.cekis(), 1);
  e.birak();
  assert.deepEqual([sayi, e.yenileniyor()], [1, true]);
  // Sayfa yerine yenileme sürerken döner; ondan sonra kaydırma olayı gelmez.
  e.kaydir(-30);
  e.kaydir(0);
  await e.bitir();
  assert.deepEqual([e.yenileniyor(), e.cekis()], [false, 0]);
});

test("eşiğe varmadan bırakmak yenilemez, gösterge parmakla birlikte söner", (t) => {
  let sayi = 0;
  const e = kur(t, async () => { sayi += 1; });
  e.kaydir(-40);
  assert.ok(e.cekis() > 0 && e.cekis() < 1);
  e.birak();
  e.kaydir(0);
  assert.deepEqual([sayi, e.yenileniyor(), e.cekis()], [0, false, 0]);
});
