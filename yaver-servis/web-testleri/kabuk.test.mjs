// Service worker'ın sayfa tarafı: inen yeni sürüme ne zaman geçilir, ne zaman geçilmez.
import { test } from "node:test";
import assert from "node:assert/strict";
import { SahteSaklama } from "./sahte-dom.mjs";
import { kabukBagla } from "../web/js/cekirdek/kabuk.js";

// `yanit`: "tazele" sorusuna verilecek yanıt; `undefined` ise hiç yanıtlanmaz (Mac'e ulaşılamıyor).
function sahteSw(yanit) {
  const sw = {
    yanit, sorulan: 0, dinleyenler: [],
    addEventListener(tur, f) { sw.dinleyenler.push(f); },
    bildir() { sw.dinleyenler.forEach((f) => f({ data: { tip: "yeni-surum" } })); },
    controller: { postMessage(ileti, [kapi]) { sw.sorulan += 1; if (sw.yanit !== undefined) kapi.postMessage({ yeni: sw.yanit }); } },
  };
  return sw;
}

function kur(sw, oturum = new SahteSaklama()) {
  const o = { yenileme: 0, oturum };
  o.kabuk = kabukBagla(sw, { oturum, yenile: () => { o.yenileme += 1; } });
  return o;
}

test("açılışta yeni sürüm inmişse sayfa yenilenir; değişmemişse ve service worker yoksa açılış sürer", async () => {
  const yeni = kur(sahteSw(true));
  assert.equal(await yeni.kabuk.acilistaGec(1000), true);
  assert.equal(yeni.yenileme, 1);

  const ayni = kur(sahteSw(false));
  assert.equal(await ayni.kabuk.acilistaGec(1000), false);
  assert.deepEqual([ayni.yenileme, ayni.kabuk.yeniSurumHazir], [0, false]);

  // İlk açılışta sayfayı henüz service worker yönetmez.
  const sw = sahteSw(true);
  sw.controller = null;
  const ilk = kur(sw);
  assert.equal(await ilk.kabuk.acilistaGec(1000), false);
  assert.equal(await kur(undefined).kabuk.acilistaGec(1000), false);
  assert.equal(ilk.yenileme, 0);
});

test("Mac yanıt vermezse açılış verilen süreden uzun beklemez; sürüm sonra inerse hazır sayılır", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const sw = sahteSw(undefined);
  const o = kur(sw);
  let sonuc = null;
  o.kabuk.acilistaGec(1000).then((s) => { sonuc = s; });
  const tik = () => new Promise((s) => setImmediate(s));
  t.mock.timers.tick(999);
  await tik();
  assert.equal(sonuc, null, "süre dolmadan beklenir");
  t.mock.timers.tick(1);
  await tik();
  assert.deepEqual([sonuc, o.yenileme, sw.sorulan], [false, 0, 1]);

  sw.bildir();
  assert.equal(o.kabuk.yeniSurumHazir, true);
  assert.equal(o.kabuk.gec(), true);
  assert.equal(o.yenileme, 1);
  // Yanıtsız soru kendi süresinde bırakılır; açık kalan kanal süreci bekletmesin.
  t.mock.timers.tick(10_000);
  await tik();
});

test("kendiliğinden geçiş art arda yinelenmez; sürüm oturunca yeniden geçilebilir", async () => {
  const oturum = new SahteSaklama();
  assert.equal(await kur(sahteSw(true), oturum).kabuk.acilistaGec(1000), true);

  // Yenilenen sayfa: service worker yine "yeni sürüm var" diyor.
  const sw = sahteSw(true);
  const ikinci = kur(sw, oturum);
  assert.equal(await ikinci.kabuk.acilistaGec(1000), false);
  sw.bildir();
  assert.equal(ikinci.kabuk.gec(), false);
  assert.equal(ikinci.yenileme, 0, "sayfa durmadan yenilenmez");

  sw.yanit = false;
  await ikinci.kabuk.tazele();
  sw.yanit = true;
  await ikinci.kabuk.tazele();
  assert.equal(ikinci.kabuk.gec(), true);
  assert.equal(ikinci.yenileme, 1);
});

test("hazır sürüm yokken ve oturum deposu yokken geçiş", async () => {
  const o = { yenileme: 0 };
  const sw = sahteSw(false);
  const kabuk = kabukBagla(sw, { yenile: () => { o.yenileme += 1; } });
  assert.equal(kabuk.gec(), false, "inmiş sürüm yok");
  sw.bildir();
  assert.equal(kabuk.gec(), true, "depo yoksa işaretsiz geçilir");
  assert.equal(o.yenileme, 1);
});
