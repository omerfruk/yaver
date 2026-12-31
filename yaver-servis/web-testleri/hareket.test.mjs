// Parmak hareketlerinin tanınması ve fareye çevrilmesi. Saat sahtedir, tarayıcı yoktur.
import { test } from "node:test";
import assert from "node:assert/strict";
import { hareketTaniyiciKur } from "../web/js/cekirdek/hareket.js";
import { ekranYorumcusuKur, ivme } from "../web/js/cekirdek/ekran-yorumcusu.js";
import { izle, kisitla, kistir, olcekSinirlari, sigdir } from "../web/js/cekirdek/ekran-yerlesimi.js";

const yakin = (a, b, pay = 0.01) => assert.ok(Math.abs(a - b) <= pay, `${a} ≠ ${b}`);

// `parmak([[x, y], …], ms)`: ms sonra ekrandaki parmaklar bunlardır. Sayı artarsa değmiş,
// azalırsa kalkmış, aynıysa kaymıştır. Numarası null olan parmak kalkmıştır.
function parmakKur(t, olay) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const taniyici = hareketTaniyiciKur(olay);
  let an = 1000, once = 0;
  return {
    taniyici,
    bekle(ms) { an += ms; t.mock.timers.tick(ms); },
    parmak(yerler, ms = 16) {
      this.bekle(ms);
      const p = yerler.flatMap((y, id) => (y ? [{ id, x: y[0], y: y[1] }] : []));
      taniyici[p.length > once ? "dokunuldu" : p.length < once ? "kalkti" : "oynadi"](p, an);
      once = p.length;
    },
  };
}

function tani(t) {
  const olaylar = [];
  const p = parmakKur(t, (ad, veri) => olaylar.push([ad, veri]));
  return { ...p, olaylar, adlar: () => olaylar.map(([ad]) => ad).filter((ad) => ad !== "degdi") };
}

test("kısa dokunuş tıktır; parmağın titremesi tıklamayı bozmaz", (t) => {
  const s = tani(t);
  s.parmak([[100, 200]]); s.parmak([[106, 204]], 60); s.parmak([], 40);
  assert.deepEqual(s.olaylar.map(([ad]) => ad), ["degdi", "dokun"]);
  const { parmak, x, y } = s.olaylar[1][1];
  assert.deepEqual([parmak, x, y], [1, 100, 200], "ilk değdiği yer");
});

test("hızlı kayan parmak ve yavaş ama bilerek kayan parmak tıklamaz", (t) => {
  const s = tani(t);
  s.parmak([[100, 200]]); s.parmak([[112, 200]]); s.parmak([[130, 200]]); s.parmak([]);
  assert.deepEqual(s.adlar(), ["kay"]);
  assert.deepEqual([s.olaylar[1][1].dx, s.olaylar[1][1].dy], [18, 0], "eşiğe kadarki yol imleci zıplatmaz");
  s.olaylar.length = 0;
  s.parmak([[100, 200]]); s.parmak([[106, 200]], 200); s.parmak([[108, 200]]); s.parmak([]);
  assert.deepEqual(s.adlar(), ["kay"], "küçük hedefe nişan alan yavaş hareket");
  s.olaylar.length = 0;
  s.parmak([[100, 200]]); s.parmak([], 320);
  assert.deepEqual(s.adlar(), [], "tık için geç, basılı tutma için erken");
});

test("basılı tutma 450 ms'de başlar, kayınca sürükler, kalkınca bırakır; tık üretmez", (t) => {
  const s = tani(t);
  s.parmak([[100, 200]]); s.bekle(449);
  assert.deepEqual(s.adlar(), []);
  s.bekle(1);
  assert.deepEqual(s.adlar(), ["basili"]);
  s.parmak([[103, 200]]); s.parmak([[103, 200], [300, 300]]); s.parmak([[110, 200], [300, 300]]);
  s.parmak([[110, 200], null]);
  assert.deepEqual(s.adlar(), ["basili", "basiliKay", "basiliKay"], "araya giren parmak sürüklemeyi bozmaz");
  s.parmak([]);
  assert.deepEqual(s.adlar().at(-1), "basiliBitti");
  // Kayan parmak durup beklese de basılı sayılmaz.
  s.olaylar.length = 0;
  s.parmak([[0, 0]]); s.parmak([[20, 0]]); s.bekle(1000); s.parmak([]);
  assert.deepEqual(s.adlar(), []);
});

test("iki parmak: kısa dokunuş sağ tık, birlikte kayma tekerlek, açılma kıstırmadır", (t) => {
  const s = tani(t);
  s.parmak([[100, 200]]); s.parmak([[100, 200], [160, 200]], 40); s.parmak([[100, 200], null], 60); s.parmak([], 30);
  assert.deepEqual(s.adlar(), ["dokun"]);
  assert.deepEqual([s.olaylar[1][1].parmak, s.olaylar[1][1].x], [2, 130], "iki parmağın ortası");

  s.olaylar.length = 0;
  s.parmak([[100, 200], [160, 200]]); s.parmak([[101, 188], [161, 188]]); s.parmak([[103, 178], [163, 178]]); s.parmak([[103, 178], null]); s.parmak([[150, 300], null]); s.parmak([]);
  assert.deepEqual(s.adlar(), ["teker", "tekerBitti"], "kalan tek parmak bir şey yapmaz");
  assert.deepEqual([s.olaylar[1][1].dx, s.olaylar[1][1].dy], [0, -10], "dikeye kilitlenir");
  assert.ok(s.olaylar[2][1].hizY < -0.2 && s.olaylar[2][1].hizX === 0);

  s.olaylar.length = 0;
  s.parmak([[100, 200], [200, 200]]); s.parmak([[90, 200], [210, 200]]); s.parmak([[60, 210], [240, 210]]); s.parmak([]);
  assert.deepEqual(s.adlar(), ["kistir", "kistirBitti"]);
  const { oran, odak, simdi } = s.olaylar[1][1];
  yakin(oran, 180 / 120); assert.deepEqual([odak, simdi], [{ x: 150, y: 200 }, { x: 150, y: 210 }]);
});

test("durup kalkan iki parmak savurmaz; üçüncü parmak ve sistemin kesmesi hareketi bitirir", (t) => {
  const s = tani(t);
  s.parmak([[100, 200], [160, 200]]); s.parmak([[100, 180], [160, 180]]); s.parmak([[100, 150], [160, 150]]); s.parmak([], 100);
  assert.deepEqual([s.olaylar.at(-1)[1].hizX, s.olaylar.at(-1)[1].hizY], [0, 0]);
  s.olaylar.length = 0;
  s.parmak([[100, 200], [200, 200]]); s.parmak([[80, 200], [220, 200]]); s.parmak([[80, 200], [220, 200], [300, 300]]); s.parmak([]);
  assert.deepEqual(s.adlar(), ["kistirBitti"]);
  s.olaylar.length = 0;
  s.parmak([[100, 200]]); s.bekle(450); s.taniyici.iptal();
  assert.deepEqual(s.adlar(), ["basili", "basiliBitti"], "sol düğme basılı kalmaz");
  assert.equal(s.taniyici.hal, "bos");
});

// ---- fareye çevirme ----

const UZAK = { en: 2560, boy: 1600 };
const ALAN = { en: 393, boy: 852, ust: 113, alt: 72, sol: 0, sag: 0, orta: 0.38 };

function yorumla(t, kip, { yer = sigdir(ALAN, UZAK) } = {}) {
  const o = { giden: [], imlec: null, birakilan: 0, belirtilen: 0 };
  const goruntu = {
    uzak: UZAK, yer,
    get yakin() { return UZAK.en * this.yer.olcek > ALAN.en + 1; },
    uzakNokta(x, y) { return { x: (x - this.yer.x) / this.yer.olcek, y: (y - this.yer.y) / this.yer.olcek }; },
    tasi(y) { this.yer = kisitla(ALAN, UZAK, y); },
    izle(n) { if (this.yakin) this.yer = izle(ALAN, UZAK, this.yer, n); },
    kistir(bas, v) { this.yer = kistir(ALAN, UZAK, bas, v, olcekSinirlari(ALAN, UZAK, 1 / 3)); },
    birak() { o.birakilan += 1; },
    imlecYaz(n, gorunur) { o.imlec = n; o.gorunur = gorunur; },
    imleciBelirt() { o.belirtilen += 1; },
  };
  const girdi = {
    fare: (n, d) => o.giden.push([d, Math.round(n.x), Math.round(n.y)]),
    teker: (n, x, y) => o.giden.push(["teker", x, y, Math.round(n.x), Math.round(n.y)]),
  };
  const yorumcu = ekranYorumcusuKur({ goruntu, girdi, kip });
  const p = parmakKur(t, yorumcu.olay);
  return Object.assign(o, p, { yorumcu, goruntu, parmak: p.parmak, bekle: p.bekle, dokun(x, y) { this.parmak([[x, y]]); this.parmak([], 50); } });
}

test("izleme dörtgeni: dokunulan yer değil imlecin yeri tıklanır; iki parmak sağ tıktır", (t) => {
  const s = yorumla(t, "dortgen");
  s.dokun(30, 800);
  assert.deepEqual(s.giden, [[0, 1280, 800], [1, 1280, 800], [0, 1280, 800]], "önce imleç gider, sonra basılıp bırakılır");
  s.giden.length = 0;
  s.parmak([[100, 700], [160, 700]]); s.parmak([], 60);
  assert.deepEqual(s.giden.map(([d]) => d), [0, 2, 0]);
  assert.equal(s.belirtilen, 2, "her değişte imleç göze gösterilir");
  assert.equal(s.gorunur, true);
});

test("izleme dörtgeni: yavaş parmak ince, hızlı parmak uzun gider; imleç ekrandan çıkmaz", (t) => {
  assert.ok(ivme(0) < 0.6 && ivme(0.1) === ivme(0) && ivme(3) > 2 && ivme(0.6) > ivme(0.3));
  const git = (ms) => {
    const s = yorumla(t, "dortgen");
    s.parmak([[100, 700]]); s.parmak([[111, 700]]);
    for (let i = 1; i <= 5; i++) s.parmak([[111 + 8 * i, 700]], ms);
    t.mock.timers.reset();
    return s.imlec.x - 1280;
  };
  const yavas = git(100), hizli = git(4);
  yakin(yavas, (40 * 0.5) / (393 / 2560), 1);
  assert.ok(hizli > 3 * yavas, `${hizli} / ${yavas}`);
  const s = yorumla(t, "dortgen");
  s.parmak([[10, 700]]);
  for (const x of [30, 200, 380, 390]) s.parmak([[x, 700]], 8);
  assert.equal(s.imlec.x, 2559);
  assert.ok(s.giden.every(([d]) => d === 0), "kaydırırken düğme basılmaz");
});

test("izleme dörtgeni: basılı tutup sürükleme pencere taşır", (t) => {
  const s = yorumla(t, "dortgen");
  s.parmak([[100, 700]]); s.bekle(450);
  assert.deepEqual(s.giden, [[0, 1280, 800], [1, 1280, 800]]);
  s.parmak([[120, 700]]); s.parmak([[140, 710]]); s.parmak([]);
  const son = s.giden.at(-1);
  assert.deepEqual(s.giden.slice(2).map(([d]) => d), [1, 1, 0]);
  assert.ok(son[1] > 1280 && son[2] > 800);
  assert.deepEqual(s.giden.at(-2).slice(1), son.slice(1), "bırakıldığı yerde bırakılır");
});

test("yakınken imleç kenara varınca görüntü arkasından gelir", (t) => {
  const s = yorumla(t, "dortgen", { yer: { olcek: 0.5, x: -400, y: 100 } });
  s.parmak([[10, 700]]);
  for (const x of [30, 120, 260, 380]) s.parmak([[x, 700]], 8);
  const ekranda = s.imlec.x * s.goruntu.yer.olcek + s.goruntu.yer.x;
  assert.ok(ekranda >= 0 && ekranda <= 393, `imleç görünür: ${ekranda}`);
  assert.ok(s.goruntu.yer.x < -400);
});

test("doğrudan: dokunulan yere tıklar; boşluğa dokunmak tıklamaz", (t) => {
  const s = yorumla(t, "dogrudan");
  const { olcek, y } = s.goruntu.yer;
  s.dokun(393 / 4, y + 400 * olcek);
  assert.deepEqual(s.giden, [[0, 640, 400], [1, 640, 400], [0, 640, 400]]);
  assert.equal(s.gorunur, false, "ok çizilmez");
  s.giden.length = 0;
  s.dokun(200, 800);
  assert.deepEqual(s.giden, []);
});

test("doğrudan: art arda iki dokunuş aynı noktaya gider; uzaktaki ya da geciken ayrı tıktır", (t) => {
  const s = yorumla(t, "dogrudan");
  const { y } = s.goruntu.yer;
  const tiklar = () => s.giden.filter(([d]) => d === 1).map((g) => g.slice(1).join());
  s.dokun(100, y + 50); s.dokun(108, y + 56);
  assert.equal(new Set(tiklar()).size, 1, "Mac çift tık sayar");
  s.dokun(160, y + 50);
  assert.equal(new Set(tiklar()).size, 2);
  s.bekle(600); s.dokun(166, y + 50);
  assert.equal(new Set(tiklar()).size, 3);
});

test("doğrudan: basılı tutulan yer sürüklenir; tek parmak yakınken gezdirir, değilken imleci taşır", (t) => {
  const s = yorumla(t, "dogrudan");
  const { olcek, y } = s.goruntu.yer;
  s.parmak([[100, y + 50]]); s.bekle(450); s.parmak([[140, y + 80]]); s.parmak([]);
  const uzakta = (x, dy) => [Math.round(x / olcek), Math.round(dy / olcek)];
  assert.deepEqual(s.giden, [[0, ...uzakta(100, 50)], [1, ...uzakta(100, 50)], [1, ...uzakta(140, 80)], [0, ...uzakta(140, 80)]]);

  s.giden.length = 0;
  s.goruntu.yer = { olcek: 0.5, x: -400, y: 50 };
  s.parmak([[200, 400]]); s.parmak([[215, 400]]); s.parmak([[245, 420]]); s.parmak([]);
  assert.deepEqual([s.goruntu.yer.x, s.goruntu.yer.y, s.giden], [-370, 70, []]);
});

test("iki parmakla kaydırma: içerik parmakla gider, adımlar birikir, bırakınca sönerek sürer", (t) => {
  const s = yorumla(t, "dortgen");
  const kaydir = (dy, ms) => { s.parmak([[100, 600], [160, 600]]); s.parmak([[100, 600 + Math.sign(dy) * 10], [160, 600 + Math.sign(dy) * 10]], ms); s.parmak([[100, 600 + dy], [160, 600 + dy]], ms); };
  kaydir(80, 100); s.parmak([], 100);
  assert.deepEqual(s.giden, Array(3).fill(["teker", 0, -1, 1280, 800]), "parmak aşağı: tekerlek yukarı");
  s.bekle(2000);
  assert.equal(s.giden.length, 3, "durup bırakılınca savrulmaz");

  s.giden.length = 0;
  kaydir(-90, 16); s.parmak([]);
  const birakirken = s.giden.length;
  s.bekle(100);
  const ilk = s.giden.length;
  s.bekle(5000);
  assert.ok(birakirken < ilk && ilk < s.giden.length && s.giden.length < 80, `${birakirken} ${ilk} ${s.giden.length}`);
  assert.ok(s.giden.every((g) => g[2] === 1));

  kaydir(-90, 16); s.parmak([]); s.bekle(50);
  s.parmak([[10, 10]]);
  const durunca = s.giden.length;
  s.bekle(400);
  assert.equal(s.giden.length, durunca, "dokununca durur");
});

test("doğrudan kipte boşlukta kaydırmak kenardaki Dock'u değil son dokunulan yeri kaydırır", (t) => {
  const s = yorumla(t, "dogrudan");
  s.dokun(100, s.goruntu.yer.y + 50);
  const [, x, y] = s.giden.at(-1);
  s.giden.length = 0;
  s.parmak([[100, 700], [160, 700]]); s.parmak([[100, 688], [160, 688]]); s.parmak([[100, 660], [160, 660]]); s.parmak([], 100);
  assert.deepEqual(s.giden[0].slice(3), [x, y]);
});

test("kıstırma fare göndermez, bitince yerine oturur; bağlantı kapanınca basılı düğme bırakılır", (t) => {
  const s = yorumla(t, "dortgen");
  const once = s.goruntu.yer.olcek;
  s.parmak([[150, 400], [250, 400]]); s.parmak([[130, 400], [270, 400]]); s.parmak([[60, 400], [340, 400]]);
  yakin(s.goruntu.yer.olcek, once * 2, 0.001);
  s.parmak([]);
  assert.deepEqual([s.giden, s.birakilan], [[], 1]);
  s.parmak([[100, 700]]); s.bekle(450);
  s.yorumcu.birak();
  assert.equal(s.giden.at(-1)[0], 0);
});

test("görüntü gelmeden yapılan hareket bir şey yapmaz", (t) => {
  const s = yorumla(t, "dortgen", { yer: null });
  s.dokun(100, 100); s.parmak([[100, 700]]); s.bekle(450); s.parmak([]);
  assert.deepEqual([s.giden, s.imlec], [[], null]);
});

// ---- yakınlaştırmanın geometrisi ----

test("kıstırma: parmakların altındaki uzak nokta parmaklarla gider", () => {
  const bas = { olcek: 0.5, x: -300, y: 0 };
  const odak = { x: 200, y: 400 }, simdi = { x: 220, y: 380 };
  const y = kistir(ALAN, UZAK, bas, { oran: 1.3, odak, simdi }, { az: 0.15, cok: 0.7 });
  yakin((odak.x - bas.x) / bas.olcek, (simdi.x - y.x) / y.olcek);
  yakin((odak.y - bas.y) / bas.olcek, (simdi.y - y.y) / y.olcek);
});

test("kıstırma: sınırın dışına dirençle çıkılır; 4 kat, Gerçek Boyut daha büyükse o kadar", () => {
  const s = olcekSinirlari(ALAN, UZAK, 1 / 3);
  yakin(s.cok, (4 * 393) / 2560);
  yakin(olcekSinirlari(ALAN, { en: 6016, boy: 3384 }, 1 / 3).cok, 1 / 3);
  const bas = sigdir(ALAN, UZAK), orta = { x: 200, y: 400 };
  const buyuk = kistir(ALAN, UZAK, bas, { oran: 10, odak: orta, simdi: orta }, s);
  assert.ok(buyuk.olcek > s.cok && buyuk.olcek < s.cok * 1.5);
  const kucuk = kistir(ALAN, UZAK, bas, { oran: 0.3, odak: orta, simdi: orta }, s);
  assert.ok(kucuk.olcek < s.az && kucuk.olcek > s.az * 0.6);
  const itilen = kistir(ALAN, UZAK, bas, { oran: 1, odak: orta, simdi: { x: 300, y: 400 } }, s);
  assert.ok(itilen.x > 0 && itilen.x < 40, "sığan görüntü yana az esner");
});

test("izle: imleç denetimlerin altında kalmaz, görünüyorsa görüntü kıpırdamaz", () => {
  const yer = { olcek: 0.5, x: -400, y: 100 };
  assert.deepEqual(izle(ALAN, UZAK, yer, { x: 1200, y: 800 }), yer);
  const ust = izle(ALAN, UZAK, yer, { x: 1200, y: 0 });
  yakin(ust.y, ALAN.ust, 0.01);
  const alt = izle(ALAN, UZAK, yer, { x: 1200, y: 1599 });
  assert.ok(1599 * alt.olcek + alt.y <= ALAN.boy - ALAN.alt);
});
