// Mac'in kendi resminin telefona inişi: ne zaman istenir, ne zaman istenmez.
import { test } from "node:test";
import assert from "node:assert/strict";
import { gorselAlicisiKur } from "../web/js/cekirdek/gorsel.js";
import { macListesiKur } from "../web/js/cekirdek/mac-listesi.js";
import { depoKur } from "../web/js/cekirdek/depo.js";
import { SahteSaklama } from "./sahte-dom.mjs";

const [OFIS, EV] = ["ofis.tail1234.ts.net", "ev.tail1234.ts.net"];
const [BIR, IKI] = ["1111111111111111", "2222222222222222"];
const RESIM = (ek) => `data:image/png;base64,iVBORw0KGgo${ek}`;

function kur() {
  const depo = depoKur(new SahteSaklama());
  for (const ad of [OFIS, EV]) depo.macYaz(ad, { ad });
  const d = { depo, istekler: [], cizim: 0, saat: 0, yanit: async () => RESIM("A") };
  d.alici = gorselAlicisiKur({ depo, simdi: () => d.saat, degisti: () => { d.cizim += 1; }, al: (ad) => { d.istekler.push(ad); return d.yanit(ad); } });
  return d;
}

test("resim imza değişince bir kez iner; aynı imzada yeniden istenmez", async () => {
  const d = kur();
  await d.alici.imzaGeldi(OFIS, BIR);
  await d.alici.imzaGeldi(OFIS, BIR);
  assert.deepEqual([d.istekler, d.cizim, d.depo.gorselOku(OFIS)], [[OFIS], 1, { imza: BIR, adres: RESIM("A") }]);
  d.yanit = async () => RESIM("B");
  await d.alici.imzaGeldi(OFIS, IKI);
  assert.deepEqual([d.istekler.length, d.cizim, d.depo.gorselOku(OFIS).adres], [2, 2, RESIM("B")]);
});

test("imza söylemeyen eski Yaver'den istenmez, eldeki resim kalır", async () => {
  const d = kur();
  await d.alici.imzaGeldi(OFIS, BIR);
  for (const imza of ["", undefined, null, "../x", 7]) await d.alici.imzaGeldi(OFIS, imza);
  assert.equal(d.istekler.length, 1);
  assert.equal(d.depo.gorselOku(OFIS).imza, BIR);
});

test("süren istek yinelenmez, Mac'ler birbirini beklemez", async () => {
  const d = kur();
  let coz;
  d.yanit = (ad) => (ad === OFIS ? new Promise((c) => { coz = c; }) : Promise.resolve(RESIM("A")));
  const ilk = d.alici.imzaGeldi(OFIS, BIR);
  await d.alici.imzaGeldi(OFIS, BIR);
  await d.alici.imzaGeldi(EV, BIR);
  assert.deepEqual(d.istekler, [OFIS, EV]);
  coz(RESIM("A"));
  await ilk;
  assert.equal(d.cizim, 2);
});

test("alınamayan resim her yoklamada değil dakikada bir denenir; yeni imza beklemez", async () => {
  const d = kur();
  d.yanit = async () => { throw new Error("ağ"); };
  await d.alici.imzaGeldi(OFIS, BIR);
  d.saat = 59_000;
  await d.alici.imzaGeldi(OFIS, BIR);
  assert.equal(d.istekler.length, 1);
  await d.alici.imzaGeldi(OFIS, IKI);
  assert.equal(d.istekler.length, 2);
  d.saat = 120_000;
  await d.alici.imzaGeldi(OFIS, IKI);
  assert.deepEqual([d.istekler.length, d.cizim], [3, 0]);
});

test("resim yoldayken unutulan Mac'inki saklanmaz", async () => {
  const d = kur();
  d.yanit = async () => { d.depo.macSil(OFIS); return RESIM("A"); };
  await d.alici.imzaGeldi(OFIS, BIR);
  assert.deepEqual([d.cizim, d.depo.gorselOku(OFIS)], [0, null]);
});

test("listedeki Mac saklı resmiyle gelir, Mac kapalıyken de", () => {
  const d = kur();
  d.depo.gorselYaz(OFIS, BIR, RESIM("A"));
  const liste = macListesiKur({ depo: d.depo, beklenenApi: 1, gidilebilir: () => true, cevrimici: () => false });
  const gorseller = () => Object.fromEntries(liste.liste().map((m) => [m.dnsAdi, m.gorsel]));
  assert.deepEqual(gorseller(), { [OFIS]: RESIM("A"), [EV]: null });
});
