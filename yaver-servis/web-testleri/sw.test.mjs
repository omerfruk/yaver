// Service worker: hangi istek önbellekten gelir, hangisi asla; sürüm nasıl değişir.
import { test } from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { istekSinifi, bagliDosyalar, kabukKur } from "../web/js/sw/onbellek.js";

const KOK = "https://ornek-mac.tail1234.ts.net:7443";
const sinif = (yol, ek = {}) => istekSinifi({ yontem: "GET", adres: yol.startsWith("http") || yol.startsWith("wss") ? yol : KOK + yol, kip: "cors", ...ek }, KOK);

test("API, WebSocket ve başka kaynak service worker'dan hiç geçmez", () => {
  for (const yol of ["/api/kimlik", "/api/cihazlar", "/api/dosyalar/rapor.pdf", "/api/x.js", "/api", "/ws/ekran?bilet=x", "/ws", "/ws/a.js",
    "https://studyo.tail1234.ts.net:7443/api/kimlik", "https://studyo.tail1234.ts.net:7443/js/uygulama.js", "https://ornek-mac.tail1234.ts.net/js/uygulama.js",
    "wss://ornek-mac.tail1234.ts.net:7443/ws/ekran", "/sw.js", "/bilinmeyen", "/_sahte?x=1", "/a%2f..%2fapi/x.js", "bozuk"]) {
    assert.equal(sinif(yol), "karisma", yol);
  }
  assert.equal(sinif("/js/uygulama.js", { yontem: "POST" }), "karisma");
  assert.equal(sinif("/js/uygulama.js", { yontem: "HEAD" }), "karisma");
  assert.equal(sinif("/ucuncu-taraf/x.wasm", { menzil: true }), "karisma");
});

test("sayfa ve aynı kaynaklı durağan dosyalar önbellektendir, üçüncü taraf klasörü dahil", () => {
  for (const yol of ["/", "/?kip=anaekran", "/index.html"]) assert.equal(sinif(yol, { kip: "navigate" }), "kabuk", yol);
  assert.equal(sinif("/baska", { kip: "navigate" }), "karisma");
  assert.equal(sinif("/js/uygulama.js", { kip: "navigate" }), "karisma", "dosyanın kendisine gidilirse karışılmaz");
  for (const yol of ["/js/uygulama.js", "/stil/temel.css", "/ikonlar.svg", "/ikon-180.png", "/uygulama.webmanifest", "/ucuncu-taraf/noVNC-1.7/core/rfb.js", "/apiler.js"]) {
    assert.equal(sinif(yol), "dosya", yol);
  }
});

test("bağlı dosyalar: etiketler, statik içe aktarmalar ve tam yazılmış yollar", () => {
  assert.deepEqual(bagliDosyalar("/", '<a href="/api/kimlik"></a><link href="//kotu.example.com/x.js"><link href="https://kotu.example.com/x.js"><script src="/a.js"></script><link rel="x" href="/b.css">'), ["/a.js", "/b.css"]);
  const js = `import { a } from "./a.js";
import {
  b,
} from "../b.js";
import "./yan.js";import"/tam.js"
export { c } from './c.js';
const g = () => import("./sonradan.js");
export const d = "./d.js";
yukle("/ikonlar.svg"); kaydet("/sw.js"); istek("/api/kimlik");
import x from "paket";`;
  assert.deepEqual(bagliDosyalar("/js/ic/ana.js", js).sort(), ["/ikonlar.svg", "/js/b.js", "/js/ic/a.js", "/js/ic/c.js", "/js/ic/yan.js", "/tam.js"]);
  assert.deepEqual(bagliDosyalar("/stil/a.css", 'import "./b.js"'), []);
  assert.deepEqual(bagliDosyalar("/logolar.json", '["claude.svg","codex.tek.svg"]\n'), ["/logolar/claude.svg", "/logolar/codex.tek.svg"]);
  assert.deepEqual(bagliDosyalar("/logolar.json", "[]"), []);
  // Bir dosya `/api` altındaki bir yolu dosya gibi anarsa o da kuruluma girmez.
  assert.deepEqual(bagliDosyalar("/", '<img src="/api/dosyalar/a.png"><script src="/ws/x.js"></script><script src="/sw.js"></script>'), []);
  assert.deepEqual(bagliDosyalar("/js/a.js", 'import "/api/x.js"; const g = "/api/pano.json";'), []);
});

test("çekirdek, gerçek arayüzde index.html'den izlenerek bulunur; elle liste yoktur", async () => {
  const WEB = new URL("../web", import.meta.url).href;
  const onbellekler = new SahteOnbellekler();
  const getir = async (yol) => new Response(readFileSync(new URL(WEB + (yol === "/" ? "/index.html" : yol))));
  await kabukKur({ onbellekler, getir, kok: KOK }).tazele();
  const saklanan = [...onbellekler.hepsi.get("yaver-kabuk-1").kayit.keys()];
  for (const d of ["/", "/js/uygulama.js", "/js/ekranlar/maclerim.js", "/js/gorunum/dom.js", "/stil/belirtecler.css", "/stil/kapak.css", "/ikonlar.svg", "/logolar.json", "/ikon.svg", "/ikon-180.png", "/uygulama.webmanifest"]) assert.ok(saklanan.includes(d), d);
  assert.deepEqual(saklanan.filter((d) => /ucuncu-taraf|^\/js\/sw|^\/sw|^\/api/.test(d)), [], "büyük dosyalar kuruluma girmez");
});

test("üçüncü taraf modüllerin istediği her dosya alınmıştır", () => {
  // Olmayan bir dosya yalnızca o özelliği bozmaz: service worker onu her açılışta "değişti"
  // sayar ve durmadan yeni sürüm bildirir.
  const WEB = fileURLToPath(new URL("../web", import.meta.url));
  const moduller = readdirSync(`${WEB}/ucuncu-taraf`, { recursive: true }).filter((d) => /\.m?js$/.test(d)).map((d) => `/ucuncu-taraf/${d}`);
  assert.ok(moduller.includes("/ucuncu-taraf/novnc/core/rfb.js") && moduller.includes("/ucuncu-taraf/xterm/lib/xterm.mjs"));
  for (const m of moduller) {
    assert.equal(sinif(m), "dosya", m);
    for (const d of bagliDosyalar(m, readFileSync(WEB + m, "utf8"))) assert.ok(existsSync(WEB + d), `${m} → ${d}`);
  }
});

// ---- önbellek düzeni ----

class SahteOnbellek {
  constructor() { this.kayit = new Map(); }
  async match(yol) { return this.kayit.get(yol)?.clone(); }
  async put(yol, yanit) { if (this.dolu) throw new Error("kota"); this.kayit.set(yol, yanit); }
  async keys() { return [...this.kayit.keys()].map((y) => ({ url: KOK + y })); }
}
class SahteOnbellekler {
  constructor() { this.hepsi = new Map(); }
  async open(ad) { if (!this.hepsi.has(ad)) this.hepsi.set(ad, Object.assign(new SahteOnbellek(), { dolu: this.dolu })); return this.hepsi.get(ad); }
  async delete(ad) { return this.hepsi.delete(ad); }
  async keys() { return [...this.hepsi.keys()]; }
  get kabuklar() { return [...this.hepsi.keys()].filter((a) => a.startsWith("yaver-kabuk-")); }
}

function kur() {
  const o = { dosyalar: { "/": '<link href="/a.css"><script src="/a.js"></script>', "/a.css": "css1", "/a.js": "js1", "/tembel.js": "tembel1" }, istekler: [], ag: true, bildirim: 0, durum: {} };
  const onbellekler = new SahteOnbellekler();
  const getir = async (istek, { headers = {} } = {}) => {
    const yol = new URL(istek.url ?? istek, KOK).pathname;
    if (!o.ag) throw new TypeError("ağ yok");
    const icerik = o.dosyalar[yol];
    if (o.durum[yol] || icerik === undefined) { o.istekler.push([yol, 403]); return new Response("{}", { status: o.durum[yol] ?? 403 }); }
    const ETag = `"${createHash("md5").update(icerik).digest("hex")}"`;
    const ayni = headers["If-None-Match"] === ETag;
    o.istekler.push([yol, ayni ? 304 : 200]);
    return new Response(ayni ? null : icerik, { status: ayni ? 304 : 200, headers: { ETag } });
  };
  const kabuk = kabukKur({ onbellekler, getir, kok: KOK, bildir: () => { o.bildirim += 1; } });
  const ver = async (yol) => (yol === "/" ? kabuk.kabuguVer({ url: KOK + yol }) : kabuk.dosyaVer({ url: KOK + yol })).then((y) => y.text());
  return { o, kabuk, ver, onbellekler };
}

test("kurulum çekirdeği indirir; sonra ağ yokken her şey açılır", async () => {
  const { o, kabuk, ver } = kur();
  await kabuk.tazele();
  assert.deepEqual(o.istekler.map(([y]) => y).sort(), ["/", "/a.css", "/a.js"], "sonradan yüklenen dosya kurulumda indirilmez");
  assert.equal(o.bildirim, 0, "ilk kurulum güncelleme değildir");
  assert.equal(await ver("/tembel.js"), "tembel1");
  o.ag = false;
  assert.match(await ver("/"), /a\.js/);
  assert.deepEqual([await ver("/a.js"), await ver("/a.css"), await ver("/tembel.js")], ["js1", "css1", "tembel1"], "ilk kullanımdan sonra o da saklıdır");
  await assert.rejects(ver("/hic-istenmemis.js"));
  await assert.rejects(kabuk.tazele());
  assert.equal(await ver("/a.js"), "js1", "yarıda kalan tazeleme eskiyi bozmaz");
});

test("değişmeyen arayüz yalnızca 304 alır, önbellek yenilenmez", async () => {
  const { o, kabuk, ver, onbellekler } = kur();
  await kabuk.tazele();
  await ver("/tembel.js");
  o.istekler.length = 0;
  const once = onbellekler.kabuklar;
  assert.equal(await kabuk.tazele(), false);
  assert.deepEqual(o.istekler.sort(), [["/", 304], ["/a.css", 304], ["/a.js", 304], ["/tembel.js", 304]]);
  assert.deepEqual(onbellekler.kabuklar, once);
});

test("yeni sürüm bütün olarak, ancak sayfa yeniden açılınca devreye girer; eskisi silinir", async () => {
  const { o, kabuk, ver, onbellekler } = kur();
  await kabuk.tazele(); await ver("/tembel.js");
  Object.assign(o.dosyalar, { "/a.js": "js2", "/tembel.js": "tembel2" });
  assert.equal(await kabuk.tazele(), true);
  assert.equal(o.bildirim, 1);
  assert.deepEqual([await ver("/a.js"), await ver("/tembel.js")], ["js1", "tembel1"], "açık sayfa başladığı sürümde kalır");
  assert.equal(onbellekler.kabuklar.length, 2);
  await ver("/");
  assert.deepEqual([await ver("/a.js"), await ver("/tembel.js"), await ver("/a.css")], ["js2", "tembel2", "css1"]);
  assert.equal(onbellekler.kabuklar.length, 1, "eski sürüm temizlenir");
  assert.equal(await kabuk.tazele(), false);

  // Sonradan açılan modülün yeni sürümü yeni bir dosya istiyorsa o da birlikte gelir.
  Object.assign(o.dosyalar, { "/tembel.js": 'import "./yeni-parca.js"', "/yeni-parca.js": "p" });
  assert.equal(await kabuk.tazele(), true);
  await ver("/"); o.ag = false;
  assert.equal(await ver("/yeni-parca.js"), "p");
});

test("yarım gelen yeni sürüm kullanılmaz: ret, hata ve dolu depo", async () => {
  const { o, kabuk, ver, onbellekler } = kur();
  await kabuk.tazele();
  o.dosyalar["/"] = '<script src="/a.js"></script><script src="/yok.js"></script>';
  o.dosyalar["/a.js"] = "js2";
  await assert.rejects(kabuk.tazele());
  assert.deepEqual([onbellekler.kabuklar.length, await ver("/a.js")], [1, "js1"]);
  o.dosyalar["/yok.js"] = "var";
  onbellekler.dolu = true;
  await assert.rejects(kabuk.tazele());
  assert.equal(onbellekler.kabuklar.length, 1, "yarım önbellek geride kalmaz");
  onbellekler.dolu = false;
  // Erişim kapalıyken servis sayfa yerine 403 verir; o yanıt sayfanın yerine saklanmaz.
  o.durum["/"] = 403;
  await assert.rejects(kabuk.tazele());
  assert.match(await ver("/"), /a\.css/);
  o.durum = {};
  assert.equal(await kabuk.tazele(), true);
});

test("sunucudan kalkan sonradan yüklenmiş dosya yeni sürüme taşınmaz; hata yanıtı saklanmaz", async () => {
  const { o, kabuk, ver, onbellekler } = kur();
  await kabuk.tazele(); await ver("/tembel.js");
  assert.equal(await ver("/olmayan.js"), "{}");
  delete o.dosyalar["/tembel.js"];
  assert.equal(await kabuk.tazele(), true);
  await ver("/");
  const [ad] = onbellekler.kabuklar;
  assert.deepEqual([...onbellekler.hepsi.get(ad).kayit.keys()].sort(), ["/", "/a.css", "/a.js"]);
});

test("aynı anda istenen tazelemeler tek iştir", async () => {
  const { o, kabuk } = kur();
  await Promise.all([kabuk.tazele(), kabuk.tazele(), kabuk.tazele()]);
  assert.equal(o.istekler.length, 3);
});

// ---- sw.js'in kendisi ----

// sw.js tarayıcının verdiği genel adlarla çalışır; burada sahteleriyle yüklenir. Kök yoldan
// yaptığı içe aktarma, dosyanın diskteki yerine çevrilir.
async function swYukle(t, getir) {
  const onbellekler = new SahteOnbellekler();
  const dinleyenler = new Map();
  const genel = {
    caches: onbellekler, fetch: getir, location: { origin: KOK }, skipWaiting() {},
    clients: { claim: async () => {}, matchAll: async () => [] },
    addEventListener: (tur, f) => dinleyenler.set(tur, f),
  };
  const eski = Object.fromEntries(Object.keys(genel).map((ad) => [ad, Object.getOwnPropertyDescriptor(globalThis, ad)]));
  for (const [ad, value] of Object.entries(genel)) Object.defineProperty(globalThis, ad, { value, configurable: true, writable: true });
  t.after(() => { for (const [ad, tanim] of Object.entries(eski)) { if (tanim) Object.defineProperty(globalThis, ad, tanim); else delete globalThis[ad]; } });
  const kaynak = readFileSync(new URL("../web/sw.js", import.meta.url), "utf8");
  const yerli = kaynak.replace('"/js/sw/onbellek.js"', JSON.stringify(new URL("../web/js/sw/onbellek.js", import.meta.url).href));
  assert.notEqual(yerli, kaynak);
  await import(`data:text/javascript,${encodeURIComponent(yerli)}`);
  // Bir `fetch` olayı: yanıtlanan söz ve arkada beklenen işler döner.
  const iste = async (yol, { method = "GET", mode = "cors", headers = {} } = {}) => {
    const olay = { request: { method, url: yol.startsWith("http") ? yol : KOK + yol, mode, headers: new Headers(headers) }, yanit: null, isler: [] };
    olay.respondWith = (soz) => { olay.yanit = soz; };
    olay.waitUntil = (soz) => olay.isler.push(soz);
    dinleyenler.get("fetch")(olay);
    await Promise.all(olay.isler);
    return olay.yanit;
  };
  return { onbellekler, iste, dinleyenler };
}

test("sw.js API isteklerine karışmaz; yanıtları hiçbir önbelleğe girmez", async (t) => {
  const agaGiden = [];
  const dosyalar = { "/": '<script src="/a.js"></script>', "/a.js": 'fetch("/api/kimlik")' };
  const { onbellekler, iste } = await swYukle(t, async (istek) => {
    const yol = new URL(istek.url ?? istek, KOK).pathname;
    agaGiden.push(yol);
    return dosyalar[yol] === undefined ? new Response('{"ad":"gizli"}', { status: 200 }) : new Response(dosyalar[yol]);
  });
  assert.equal(await (await iste("/", { mode: "navigate" })).text(), dosyalar["/"]);
  assert.equal(await (await iste("/a.js")).text(), dosyalar["/a.js"]);

  for (const yol of ["/api/kimlik", "/api/cihazlar", "/api/pano", "/api/dosyalar", "/api/dosyalar/rapor.pdf", "/api/bilet.json", "/ws/ekran?bilet=x"]) {
    assert.equal(await iste(yol), null, `${yol}: yanıtı service worker vermez`);
  }
  assert.equal(await iste("/api/bilet", { method: "POST" }), null);
  assert.equal(await iste("https://studyo.tail1234.ts.net:7443/api/kimlik"), null, "öbür Mac'in API'si");

  assert.deepEqual(agaGiden.filter((y) => /^\/(api|ws)/.test(y)), [], "service worker API'yi kendisi de istemez");
  const saklanan = [];
  for (const [ad, onbellek] of onbellekler.hepsi) for (const [yol, yanit] of onbellek.kayit) saklanan.push([ad, yol, await yanit.clone().text()]);
  assert.deepEqual(saklanan.map(([, yol]) => yol).filter((y) => y !== "/_durum").sort(), ["/", "/a.js"]);
  assert.doesNotMatch(JSON.stringify(saklanan), /gizli/);
});
