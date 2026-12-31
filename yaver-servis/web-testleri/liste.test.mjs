// Mac'lerim listesi: saklı liste, yoklama, liste kaynağı ve sıra.
import { test } from "node:test";
import assert from "node:assert/strict";
import { macListesiKur } from "../web/js/cekirdek/mac-listesi.js";
import { listeKaynagiKur } from "../web/js/cekirdek/liste-kaynagi.js";
import { yoklayiciKur } from "../web/js/cekirdek/yoklayici.js";
import { depoKur } from "../web/js/cekirdek/depo.js";
import { istemciKur, ZAMAN_ASIMI } from "../web/js/cekirdek/istemci.js";
import { macAdresi } from "../web/js/cekirdek/adres.js";
import { SahteSaklama } from "./sahte-dom.mjs";

const T = "tail1234.ts.net";
const [OFIS, EV, STUDYO, YEDEK] = ["ofis", "ev", "studyo", "yedek"].map((a) => `${a}.${T}`);
const SAYFA = { hostname: OFIS, port: "7443" };
const kimlik = (ad, ek = {}) => ({ ad, surum: "1", api: 1, ozellikler: { ekran: true }, ...ek });
const yanitsiz = { hata: { kod: "zaman-asimi" } };
const cihaz = (dnsAdi, ad, acik = true, ek = {}) => ({ id: dnsAdi, ad, dnsAdi, isletimSistemi: "macOS", acik, buCihaz: false, ...ek });
const tik = () => new Promise((t) => setImmediate(t));

function kur({ saklama = new SahteSaklama(), macler = { [OFIS]: "Ofis" }, saat = { an: 1_800_000_000_000 }, ag = { var: true }, sayfaninMaci } = {}) {
  const depo = depoKur(saklama);
  for (const [dnsAdi, ad] of Object.entries(macler)) depo.macYaz(dnsAdi, { ad });
  const liste = macListesiKur({
    depo, sayfaninMaci, beklenenApi: 1, gidilebilir: (ad) => macAdresi(ad, SAYFA) !== null, cevrimici: () => ag.var, simdi: () => saat.an,
  });
  const mac = (dnsAdi) => liste.hedefler().find((m) => m.dnsAdi === dnsAdi);
  return {
    depo, liste, saklama, saat, ag, mac,
    isle: (dnsAdi, yanit) => liste.isle(mac(dnsAdi), yanit),
    ozet: () => liste.liste().map((m) => `${m.ad}:${m.yer}:${m.durum}`),
  };
}

test("saklı liste ilk çizimde, durumu bilinmiyor diye gelir", () => {
  const ilk = kur({ macler: { [OFIS]: "Ofis", [STUDYO]: "Stüdyo" } });
  ilk.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(STUDYO, "studyo", false, { sonGorulme: "2026-12-28T10:00:00Z" }), cihaz(YEDEK, "Yedek")]);
  ilk.isle(OFIS, { kimlik: kimlik("Ofis") });
  ilk.isle(YEDEK, yanitsiz);
  assert.deepEqual(ilk.ozet(), ["Ofis:kart:acik", "Stüdyo:kart:kapali", "Yedek:satir:yanit-vermiyor"], "kart ekran açıkken satıra inmez");

  const sonra = kur({ saklama: ilk.saklama, macler: {} });
  assert.deepEqual(sonra.ozet(), ["Ofis:kart:denetleniyor", "Stüdyo:satir:denetleniyor", "Yedek:satir:denetleniyor"]);
  assert.equal(sonra.liste.liste()[1].sonGorulme, Date.UTC(2026, 11, 28, 10));
});

test("saklı listedeki yabancı adres ne gösterilir ne yoklanır; bozuk kayıt açılışı durdurmaz", () => {
  for (const metin of ["{", '{"surum":2,"macler":[]}', '{"surum":1,"macler":{}}', '{"surum":1,"macler":[null,{"dnsAdi":"kotu.example.com","ad":"X","yer":"kart"}]}']) {
    const saklama = new SahteSaklama();
    saklama.setItem("yaver.liste", metin);
    const { ozet, liste } = kur({ saklama });
    assert.deepEqual(ozet(), ["Ofis:kart:denetleniyor"], metin);
    assert.deepEqual(liste.hedefler().map((m) => m.dnsAdi), [OFIS]);
  }
});

test("yoklama sonuçları geldikçe öğeler yerinde güncellenir, sıra değişmez", () => {
  const k = kur({ macler: { [OFIS]: "Ofis", [EV]: "Ev", [STUDYO]: "Stüdyo" } });
  const adlar = () => k.liste.liste().map((m) => m.ad);
  assert.deepEqual(adlar(), ["Ev", "Ofis", "Stüdyo"], "ada göre");
  k.isle(STUDYO, { kimlik: kimlik("Stüdyo") });
  assert.deepEqual(adlar(), ["Ev", "Ofis", "Stüdyo"], "önce yanıtlayan öne geçmez");
  k.isle(EV, yanitsiz);
  k.isle(OFIS, { kimlik: kimlik("Ofis") });
  assert.deepEqual(k.ozet(), ["Ev:kart:ulasilamiyor", "Ofis:kart:acik", "Stüdyo:kart:acik"]);
  k.liste.cihazlarGeldi([cihaz(EV, "ev", false), cihaz(OFIS, "ofis"), cihaz(STUDYO, "studyo"), cihaz(YEDEK, "Ada")]);
  assert.deepEqual(k.ozet(), ["Ev:kart:kapali", "Ofis:kart:acik", "Stüdyo:kart:acik", "Ada:satir:denetleniyor"], "yeni gelen arkaya eklenir");

  k.liste.yenidenDenetle();
  assert.deepEqual(k.ozet().filter((m) => m.includes(":kart:")), ["Ofis:kart:acik", "Stüdyo:kart:acik"], "açık olan denetim sırasında titremez");
  k.isle(YEDEK, { kimlik: kimlik("Ada") });
  assert.deepEqual(k.ozet(), ["Ada:kart:acik", "Ev:satir:kapali", "Ofis:kart:acik", "Stüdyo:kart:acik"], "yenileyince yerler ve sıra baştan kurulur");
});

test("açılan Mac satırdan karta çıkar ve kartların sonuna eklenir", () => {
  const ilk = kur({ macler: { [EV]: "Ev", [OFIS]: "Ofis" } });
  ilk.liste.cihazlarGeldi([cihaz(EV, "ev", false), cihaz(OFIS, "ofis")]);
  ilk.isle(OFIS, { kimlik: kimlik("Ofis") }); ilk.liste.liste();
  const k = kur({ saklama: ilk.saklama, macler: {} });
  assert.deepEqual(k.ozet(), ["Ev:satir:denetleniyor", "Ofis:kart:denetleniyor"]);
  k.isle(EV, { kimlik: kimlik("Ev") });
  const kartlar = k.liste.liste().filter((m) => m.yer === "kart").map((m) => m.ad);
  assert.deepEqual(kartlar, ["Ofis", "Ev"], "var olan kart yerinden oynamaz");
});

test("az önce açık olan Mac'in tek yanıtsız yoklaması kararsızdır, ikincisi durumu değiştirir", () => {
  const k = kur();
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis")]);
  assert.equal(k.isle(OFIS, { kimlik: kimlik("Ofis") }), "acik");
  assert.equal(k.isle(OFIS, yanitsiz), "denetleniyor");
  assert.equal(k.isle(OFIS, yanitsiz), "yanit-vermiyor");
  assert.equal(k.isle(OFIS, yanitsiz), "yanit-vermiyor");
  assert.equal(k.isle(OFIS, { kimlik: kimlik("Ofis") }), "acik");
  assert.equal(kur().isle(OFIS, yanitsiz), "ulasilamiyor", "ilk yoklama kararsız sayılmaz: 3 sn yeter");
});

test("bayat cihaz listesinden sonuç çıkarılmaz", () => {
  const k = kur();
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis", false)]);
  k.isle(OFIS, yanitsiz);
  assert.equal(k.liste.liste()[0].durum, "kapali");
  k.saat.an += 60_000;
  assert.equal(k.liste.liste()[0].durum, "ulasilamiyor");
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis", true)]);
  assert.equal(k.liste.liste()[0].durum, "yanit-vermiyor");
  k.liste.cihazlarGelmedi();
  assert.equal(k.liste.liste()[0].durum, "ulasilamiyor", "listeyi veren kalmadıysa Mac'in açık olduğu da bilinmez");
});

test("telefon çevrimdışıyken hiçbir Mac açık görünmez; dönünce yeniden denetlenir", () => {
  const k = kur();
  k.isle(OFIS, { kimlik: kimlik("Ofis") });
  k.ag.var = false;
  assert.deepEqual(k.ozet(), ["Ofis:kart:cevrimdisi"]);
  k.ag.var = true;
  k.saat.an += 5000;
  k.liste.eskiyenleriUnut(k.saat.an);
  assert.deepEqual(k.ozet(), ["Ofis:kart:denetleniyor"]);
  k.isle(OFIS, { kimlik: kimlik("Ofis") });
  k.liste.eskiyenleriUnut(k.saat.an);
  assert.deepEqual(k.ozet(), ["Ofis:kart:acik"], "o andan sonra yanıtlayan unutulmaz");
});

test("yanıt veren Mac kendiliğinden tanınır: kaydı açılır, kart olur, kapanınca da tanınır kalır", () => {
  const k = kur();
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev"), cihaz(YEDEK, "yedek")]);
  k.isle(EV, yanitsiz);
  const bul = (dnsAdi) => { const m = k.liste.liste().find((x) => x.dnsAdi === dnsAdi); return [m.ad, m.yer, m.durum, m.taninan]; };
  assert.deepEqual([bul(EV), k.depo.macOku(EV)], [["ev", "satir", "yanit-vermiyor", false], null]);

  assert.equal(k.isle(EV, { kimlik: kimlik("Ev Mac’i") }), "acik");
  assert.deepEqual(bul(EV), ["Ev Mac’i", "kart", "acik", true]);
  const kayit = k.depo.macOku(EV);
  assert.deepEqual([kayit.ad, kayit.ozellikler, kayit.sonGorulme], ["Ev Mac’i", { ekran: true }, k.saat.an]);
  k.depo.tercihYaz(EV, "ekranKullanici", "ornek");
  k.isle(EV, yanitsiz); k.isle(EV, yanitsiz);
  assert.deepEqual(bul(EV), ["Ev Mac’i", "kart", "yanit-vermiyor", true]);
  assert.equal(k.depo.tercihOku(EV, "ekranKullanici"), "ornek");
});

test("sürümü uymayan Mac karttır ama kaydı açılmaz; güncellenince tanınır", () => {
  const k = kur();
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev"), cihaz(YEDEK, "yedek")]);
  k.isle(EV, { kimlik: kimlik("Ev", { api: 0 }) });
  k.isle(YEDEK, { kimlik: kimlik("Yedek", { api: 2 }) });
  assert.deepEqual(k.ozet().slice(1), ["Ev:kart:mac-eski", "Yedek:kart:sayfa-eski"]);
  assert.deepEqual([k.depo.macOku(EV), k.depo.macOku(YEDEK)], [null, null]);
  k.isle(EV, { kimlik: kimlik("Ev") });
  assert.equal(k.depo.macOku(EV).ad, "Ev");
});

test("ilk açılışta sayfanın geldiği Mac hemen karttır; saklı listesi olan telefonda yeri değişmez", () => {
  const k = kur({ macler: {}, sayfaninMaci: OFIS });
  assert.deepEqual(k.ozet(), ["ofis:kart:denetleniyor"]);
  assert.deepEqual([k.liste.hedefler(), k.depo.macler()], [[{ dnsAdi: OFIS }], []]);
  k.isle(OFIS, { kimlik: kimlik("Ofis Mac’i") });
  assert.deepEqual(k.ozet(), ["Ofis Mac’i:kart:acik"]);

  const sonra = kur({ saklama: k.saklama, macler: {}, sayfaninMaci: OFIS });
  assert.deepEqual(sonra.ozet(), ["Ofis Mac’i:kart:denetleniyor"]);
  const saklama = new SahteSaklama();
  saklama.setItem("yaver.liste", JSON.stringify({ surum: 1, macler: [{ dnsAdi: OFIS, ad: "Ofis", yer: "satir" }] }));
  assert.deepEqual(kur({ saklama, macler: {}, sayfaninMaci: OFIS }).ozet(), ["Ofis:satir:denetleniyor"]);
});

test("Tailscale'den çıkan Mac unutulur; yanıt veren ya da daha denetlenmeyen unutulmaz", () => {
  const k = kur({ macler: { [OFIS]: "Ofis", [EV]: "Ev", [STUDYO]: "Stüdyo" } });
  k.depo.gorselYaz(EV, "0123456789abcdef", "data:image/png;base64,iVBORw0KGgo=");
  const adlar = () => k.liste.liste().map((m) => m.dnsAdi);
  k.isle(OFIS, { kimlik: kimlik("Ofis") });
  k.isle(STUDYO, { kimlik: kimlik("Stüdyo") });
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis")]);
  assert.deepEqual(adlar(), [EV, OFIS, STUDYO], "listede yok diye hemen silinmez");

  k.isle(EV, yanitsiz);
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis")]);
  assert.deepEqual(adlar(), [OFIS, STUDYO], "listede yok ve yanıt vermiyor");
  assert.deepEqual([...k.saklama.icerik.keys()].filter((a) => a.endsWith(EV)), [], "kaydı ve resmi de gider");
  assert.ok(!k.saklama.getItem("yaver.liste").includes(EV), "sıradaki açılışta geri gelmez");
  assert.ok(k.depo.macOku(STUDYO), "çalışan Mac eksik listeyle silinmez");

  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev")]);
  k.isle(EV, { kimlik: kimlik("Ev") });
  assert.ok(k.depo.macOku(EV), "geri gelen Mac yeniden tanınır");

  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev", false)]);
  k.isle(EV, yanitsiz); k.isle(EV, yanitsiz);
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev", false)]);
  assert.ok(k.depo.macOku(EV), "kapalı Mac listededir, unutulmaz");
});

test("hiç yanıt vermemiş Mac listeden çıkınca gider; değişmeyen yoklama saklamaya yazmaz", () => {
  const k = kur({ macler: { [OFIS]: "Ofis", [EV]: "Ev" } });
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis"), cihaz(EV, "ev"), cihaz(YEDEK, "yedek")]);
  assert.equal(k.liste.liste().length, 3);
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis")]);
  assert.deepEqual(k.liste.liste().map((m) => m.dnsAdi), [EV, OFIS]);

  k.isle(OFIS, { kimlik: kimlik("Yeni Ad") }); k.liste.liste();
  assert.equal(k.depo.macOku(OFIS).ad, "Yeni Ad");
  let yazim = 0;
  const asil = k.saklama.setItem.bind(k.saklama);
  k.saklama.setItem = (...a) => { yazim += 1; asil(...a); };
  for (let i = 0; i < 5; i++) { k.saat.an += 3000; k.isle(OFIS, { kimlik: kimlik("Yeni Ad") }); k.liste.liste(); }
  assert.equal(yazim, 0);
});

test("yoklayıcı: Mac'ler birbirini beklemez, süren isteğin üstüne yenisi atılmaz", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let gorunur = true;
  const sorulan = [], coz = {};
  const y = yoklayiciKur({
    macler: () => [{ dnsAdi: "hizli" }, { dnsAdi: "olu" }], gorunurMu: () => gorunur, aralik: (m) => (m.dnsAdi === "hizli" ? 3000 : 10_000),
    sor: ({ dnsAdi }) => { sorulan.push(dnsAdi); return new Promise((c) => { coz[dnsAdi] = c; }); },
    sonuc: () => "acik",
  });
  y.baslat(); y.simdi();
  assert.deepEqual(sorulan, ["hizli", "olu"]);
  coz.hizli(kimlik("a")); await tik();
  t.mock.timers.tick(3000); await tik();
  assert.deepEqual(sorulan, ["hizli", "olu", "hizli"], "yanıtsız Mac öbürünü geciktirmez");
  gorunur = false; coz.hizli(kimlik("a")); coz.olu(kimlik("b")); await tik();
  t.mock.timers.tick(60_000); await tik();
  assert.equal(sorulan.length, 3, "arka planda sorulmaz");
  gorunur = true; y.simdi();
  assert.equal(sorulan.length, 5, "öne gelince beklemeden sorulur");
  y.durdur(); coz.hizli(kimlik("a")); coz.olu(kimlik("b")); await tik();
  t.mock.timers.tick(60_000); await tik();
  assert.equal(sorulan.length, 5);
});

test("yoklayıcı: kararsız sonuç beklemeden yeniden sorulur; listeye giren Mac sırasını beklemez", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const sorulan = [];
  let macler = [{ dnsAdi: "a" }], karar = "denetleniyor";
  const y = yoklayiciKur({ macler: () => macler, gorunurMu: () => true, sor: async (m) => { sorulan.push(m.dnsAdi); throw new Error(); }, sonuc: () => karar });
  y.baslat(); await tik();
  karar = "kapali";
  t.mock.timers.tick(0); await tik();
  assert.deepEqual(sorulan, ["a", "a"]);
  macler = [...macler, { dnsAdi: "b" }];
  y.yenileriSor(); await tik();
  assert.deepEqual(sorulan, ["a", "a", "b"]);
  y.durdur();
});

test("yanıtsız Mac 3 saniyede sonuca bağlanır (gerçek istemci, sahte saat)", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const k = kur();
  k.liste.cihazlarGeldi([cihaz(OFIS, "ofis")]);
  const getir = (_, { signal }) => new Promise((_, red) => signal.addEventListener("abort", () => red(new DOMException("", "AbortError"))));
  const y = yoklayiciKur({ macler: () => k.liste.hedefler(), gorunurMu: () => true, sor: () => istemciKur({ getir }).kimlik(), sonuc: (m, yanit) => k.liste.isle(m, yanit) });
  y.baslat(); await tik();
  t.mock.timers.tick(ZAMAN_ASIMI - 1); await tik();
  assert.equal(k.liste.liste()[0].durum, "denetleniyor");
  t.mock.timers.tick(1); await tik(); await tik();
  assert.equal(k.liste.liste()[0].durum, "yanit-vermiyor");
  y.durdur();
});

function kaynakKur(yanitlar, macler = [OFIS, EV, STUDYO]) {
  const olay = { sorulan: [], gelen: [], gelmeyen: 0 };
  const kaynak = listeKaynagiKur({
    macler: () => macler.map((dnsAdi) => ({ dnsAdi })), gorunurMu: () => true, aralik: 15_000,
    sor: async ({ dnsAdi }) => { olay.sorulan.push(dnsAdi); const y = yanitlar[dnsAdi]; if (!y) throw new Error("kapalı"); return y; },
    geldi: (c) => olay.gelen.push(c), gelmedi: () => { olay.gelmeyen += 1; },
  });
  return { kaynak, olay };
}

test("liste: kaynak Mac kapanınca öbür Mac'lerden alınır", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const yanitlar = { [OFIS]: ["ofisten"], [EV]: ["evden"] };
  const { kaynak, olay } = kaynakKur(yanitlar);
  await kaynak.baslat();
  assert.deepEqual([olay.sorulan.length, olay.gelen], [3, [["ofisten"]]]);
  await kaynak.simdi();
  assert.deepEqual(olay.sorulan.slice(3), [OFIS], "yanıt veren kaynak varken öbürlerine sorulmaz");
  delete yanitlar[OFIS];
  await kaynak.simdi();
  assert.deepEqual(olay.sorulan.slice(4), [OFIS, EV, STUDYO]);
  assert.deepEqual(olay.gelen.at(-1), ["evden"]);
  await kaynak.simdi();
  assert.deepEqual(olay.sorulan.slice(7), [EV], "yeni kaynak hatırlanır");
  assert.equal(olay.gelmeyen, 0);
  kaynak.durdur();
});

test("liste: hiçbiri yanıt vermezse söylenir, sonra yeniden denenir; durunca susar", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const yanitlar = {};
  const { kaynak, olay } = kaynakKur(yanitlar, [OFIS, EV]);
  await kaynak.baslat();
  assert.deepEqual([olay.gelen.length, olay.gelmeyen], [0, 1]);
  yanitlar[EV] = ["evden"];
  t.mock.timers.tick(15_000); await tik();
  assert.deepEqual(olay.gelen, [["evden"]]);
  kaynak.durdur();
  t.mock.timers.tick(60_000); await tik();
  assert.equal(olay.gelen.length, 1);
});
