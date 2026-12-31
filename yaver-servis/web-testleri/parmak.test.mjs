// Terminaldeki parmak hareketleri, kaydırmanın adımları ve seçim hesabı.
import { test } from "node:test";
import assert from "node:assert/strict";
import { dokunmaKur } from "../web/js/cekirdek/dokunma.js";
import { kaydiriciKur } from "../web/js/cekirdek/kaydirma.js";
import { secimCapasi, secimUzat, sozcukBul } from "../web/js/cekirdek/secim.js";

function taniyici(t) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const o = { olan: [], secimde: false, kayiyor: false };
  const yaz = (ad) => (...a) => { o.olan.push([ad, ...a]); };
  const d = dokunmaKur({
    secimdeMi: () => o.secimde, serbestMi: () => o.serbest, dokundu: () => o.kayiyor, surukle: yaz("surukle"), birak: (h) => o.olan.push(["birak", Math.round(h * 100) / 100]),
    uzunBas: (n) => o.olan.push(["uzun", n.x]), secimiTasi: (n, ilk) => o.olan.push(["tasi", n.x, ilk]), secimiBirak: yaz("secimiBirak"), kistir: (oran, ilk) => o.olan.push(["kistir", oran, ilk]),
  });
  return { o, d, n: (x, y = 100) => ({ x, y }) };
}

test("dokunuş tarayıcıya kalır, dikey sürükleme kaydırır ve hızla bırakılır", (t) => {
  const { o, d, n } = taniyici(t);
  d.basla([n(50)], 0); d.tasi([n(53, 104)], 10);
  assert.equal(d.bitir([], 20), false, "tıklama terminale gider: odak, tmux'a tıklama");
  assert.deepEqual(o.olan, []);

  d.basla([n(50, 100)], 0); d.tasi([n(50, 110)], 20); d.tasi([n(52, 140)], 40);
  assert.equal(d.bitir([], 50), true, "kaydırma bir de tıklama üretmez");
  assert.deepEqual(o.olan.splice(0), [["surukle", 10, 0], ["surukle", 30, 2], ["birak", 0.8]]);
  t.mock.timers.tick(1000);
  assert.deepEqual(o.olan, [], "kaydırırken basılı tutma sayılmaz");

  d.basla([n(50, 100)], 0); d.tasi([n(50, 140)], 20); d.bitir([], 400);
  assert.deepEqual(o.olan.splice(0).at(-1), ["birak", 0], "durup kalkan parmak savurmaz");
  d.basla([n(50, 100)], 0); d.tasi([n(90, 105)], 20); d.tasi([n(90, 200)], 40);
  assert.deepEqual([d.bitir([], 50), o.olan], [true, []], "yana giden hareketin karşılığı yok");
});

test("içerik yana da taşıyorsa parmak her yöne kaydırır", (t) => {
  const { o, d, n } = taniyici(t);
  o.serbest = true;
  d.basla([n(50, 100)], 0); d.tasi([n(90, 105)], 20); d.tasi([n(95, 125)], 40);
  assert.equal(d.bitir([], 400), true);
  assert.deepEqual(o.olan.slice(0, 2), [["surukle", 5, 40], ["surukle", 20, 5]]);
});

test("basılı tutunca seçim başlar ve parmağı izler; sonra sürüklemek ucu taşır, dokunmak bırakır", (t) => {
  const { o, d, n } = taniyici(t);
  d.basla([n(50)], 0); t.mock.timers.tick(500);
  d.tasi([n(80)], 600);
  assert.equal(d.bitir([], 700), true);
  assert.deepEqual(o.olan.splice(0), [["uzun", 50], ["tasi", 80, false]]);
  o.secimde = true;
  d.basla([n(80)], 0); d.tasi([n(84)], 5); d.tasi([n(95)], 10); d.bitir([], 20);
  assert.deepEqual(o.olan.splice(0), [["tasi", 80, true], ["tasi", 95, false]]);
  d.basla([n(10)], 0);
  assert.equal(d.bitir([], 20), true);
  assert.deepEqual(o.olan, [["secimiBirak"]]);
});

test("iki parmak kıstırır; biri kalkınca kalanı kaydırma sayılmaz. Kaymayı durduran dokunuş başka iş yapmaz", (t) => {
  const { o, d, n } = taniyici(t);
  d.basla([n(100)], 0); d.basla([n(100), n(200)], 10);
  d.tasi([n(50), n(250)], 20);
  d.bitir([n(50)], 30); d.tasi([n(50, 300)], 40);
  assert.equal(d.bitir([], 50), true);
  t.mock.timers.tick(1000);
  assert.deepEqual(o.olan.splice(0), [["kistir", 1, true], ["kistir", 2, false]]);
  o.kayiyor = true;
  d.basla([n(50)], 0); t.mock.timers.tick(1000);
  assert.deepEqual([d.bitir([], 1100), o.olan], [true, []]);
});

test("kaydırma: yol adıma bölünür, artan saklanır; savrulan söner ve dokununca durur", () => {
  const adimlar = [];
  let sira = [];
  const k = kaydiriciKur({ adimBoyu: (yon) => (yon > 0 ? 20 : 10), adim: (n) => adimlar.push(n), kare: (is) => sira.push(is), kareIptal: () => { sira = []; } });
  k.surukle(15); k.surukle(15); k.surukle(35);
  assert.deepEqual(adimlar.splice(0), [1, 2]);
  assert.equal(k.dur(), false);
  k.surukle(-25);
  assert.deepEqual(adimlar.splice(0), [-2]);
  k.dur();
  k.savur(1);
  let an = 0;
  while (sira.length && an < 10_000) { const is = sira.shift(); is(an); an += 16; }
  const toplam = adimlar.splice(0).reduce((a, b) => a + b, 0);
  assert.ok(toplam >= 22 && toplam <= 25, `1 px/ms, 500 ms'de söner: ${toplam * 20} px`);
  assert.ok(an < 2000, `${an} ms`);
  k.savur(0.01);
  assert.equal(sira.length, 0, "yavaş bırakılan kaymaz");
  k.savur(3); sira.shift()(0);
  assert.deepEqual([k.dur(), sira.length, k.dur()], [true, 0, false]);
});

test("sözcük: boşluk, tırnak ve ayraçta durur; iki sütunluk harf bölünmez", () => {
  const bul = (metin, x) => { const h = [...metin].flatMap((c) => (c === "漢" ? [c, null] : [c === "." ? "" : c])); const { bas, son } = sozcukBul(h, x); return [bas, son]; };
  assert.deepEqual(bul('echo "http://a?b=1"', 8), [6, 17]);
  assert.deepEqual(bul("ls -la", 0), [0, 1]);
  assert.deepEqual(bul("ls -la", 2), [2, 2], "boşlukta tek hücre");
  assert.deepEqual(bul("a漢b c", 2), [0, 3]);
  assert.deepEqual(bul("ab..", 3), [3, 3], "yazılmamış hücre");
});

test("seçim iki yöne uzar; sonradan sürüklenince parmağa yakın uç oynar", () => {
  const capa = { bas: 10, son: 14 };
  assert.deepEqual([secimUzat(capa, 30), secimUzat(capa, 3), secimUzat(capa, 12)], [{ bas: 10, son: 30 }, { bas: 3, son: 14 }, capa]);
  assert.deepEqual([secimCapasi({ bas: 10, son: 40 }, 38), secimCapasi({ bas: 10, son: 40 }, 5)], [{ bas: 10, son: 10 }, { bas: 40, son: 40 }]);
});
