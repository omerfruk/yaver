// Pano: sahte servisin uçları ve Pano ekranı. Telefonun panosu yerine çağrıları sayan bir
// sahte kullanılır; ekranın ona yalnızca dokunuşla uzandığı buradan görülür.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { belgeKur, Oge, MetinDugumu } from "./sahte-dom.mjs";
import { sahteSunucu, PANO_SINIRI } from "./sahte-sunucu.mjs";
import { istemciKur } from "../web/js/cekirdek/istemci.js";

globalThis.document = belgeKur();
const { ekranBaslat } = await import("../web/js/ekranlar/pano.js");

// Bildirim şeridi 2,5 sn sonra kendini kaldırır; o sayaç, testler bittikten sonra süreci açık
// tutmasın. Testin kendi beklemesi asıl sayaçla yapılır.
const asilSayac = globalThis.setTimeout;
globalThis.setTimeout = (...a) => { const s = asilSayac(...a); s.unref(); return s; };

const METIN = "Çığ öğle şiiri 🌍👨‍👩‍👧\nikinci satır\t<b>kalın</b>";
async function olana(kosul, aciklama) {
  for (let i = 0; i < 400; i++) { const s = await kosul(); if (s) return s; await new Promise((t) => asilSayac(t, 5)); }
  return assert.fail(`olmadı: ${aciklama}`);
}
const tik = async (n = 6) => { for (let i = 0; i < n; i++) await new Promise((t) => setImmediate(t)); };

async function servis(t, senaryo = "") {
  const istekler = [];
  const sunucu = sahteSunucu({ gunluk: (yontem, yol) => istekler.push(`${yontem} ${yol}`) }).listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const ayarla = (s) => fetch(`${taban}/_sahte?${s}`);
  await ayarla(`ozellik=dosya,pano${senaryo && `&${senaryo}`}`);
  const panoIstekleri = () => istekler.filter((i) => i.endsWith("/api/pano"));
  return { taban, ayarla, panoIstekleri, istemci: istemciKur({ taban }) };
}

// Telefonun panosu. `izin` yanlışsa iOS'taki "Yapıştır" onayı reddedilmiş gibi davranır.
function sahtePano(metin = "", izin = true) {
  const p = {
    metin, izin, okuma: 0, yazma: 0,
    async readText() { p.okuma += 1; if (!p.izin) throw new DOMException("izin yok", "NotAllowedError"); return p.metin; },
    async writeText(yeni) { p.yazma += 1; if (!p.izin) throw new DOMException("izin yok", "NotAllowedError"); p.metin = yeni; },
  };
  return p;
}

async function ekranAc(t, { senaryo = "", pano = sahtePano() } = {}) {
  const s = await servis(t, senaryo);
  // Bildirim şeridi buraya düşer.
  document.body.replaceChildren();
  const govde = new Oge("div");
  document.body.append(govde);
  const ekran = ekranBaslat({ govde, mac: { ad: "Örnek Mac", dnsAdi: "ornek-mac.tail1234.ts.net" }, istemci: s.istemci, pano });
  t.after(() => ekran.kapandi());
  const dugme = (metin) => govde.bul((o) => o.etiket === "button" && o.textContent === metin);
  const kartlar = govde.hepsi((o) => o.classList.contains("pano-karti"));
  const bildirim = () => document.body.sinifla("bildirim")?.textContent ?? null;
  return { ...s, govde, ekran, pano, dugme, bildirim, gonderKarti: kartlar[0], alKarti: kartlar[1], alan: govde.bul((o) => o.etiket === "textarea"), kutu: govde.sinifla("pano-metin") };
}
const not = (kart) => { const n = kart.sinifla("pano-notu"); return n.hidden ? null : n.textContent; };

// ---- sahte servisin uçları ----

test("metin iki yönde bozulmadan gider: Türkçe harf, emoji, satır sonu", async (t) => {
  const { istemci, ayarla } = await servis(t);
  await assert.rejects(istemci.panoAl(), (h) => h.kod === "pano-bos" && h.durum === 409);
  assert.equal(await istemci.panoGonder(METIN), undefined);
  assert.equal(await istemci.panoAl(), METIN);
  await ayarla(`pano=${encodeURIComponent("Mac’ten gelen ğüşiöç")}`);
  assert.equal(await istemci.panoAl(), "Mac’ten gelen ğüşiöç");
});

test("hata senaryoları: boş metin, uzun metin, pano yok, metin olmayan içerik", async (t) => {
  const { taban, istemci, ayarla } = await servis(t);
  await assert.rejects(istemci.panoGonder(""), (h) => h.kod === "metin-bos" && h.durum === 400);
  await assert.rejects(istemci.panoGonder("a".repeat(PANO_SINIRI + 1)), (h) => h.kod === "cok-buyuk" && h.durum === 413 && h.mesaj.includes("1 MB"));
  await istemci.panoGonder("a".repeat(PANO_SINIRI));
  const json = await fetch(`${taban}/api/pano`, { method: "POST", body: "{}", headers: { "Content-Type": "application/json" } });
  assert.deepEqual([json.status, (await json.json()).hata], [400, "istek-gecersiz"]);
  await ayarla("pano-hata=metin-degil");
  await assert.rejects(istemci.panoAl(), { kod: "metin-degil", durum: 409 });
  await ayarla("pano-hata=pano-yok");
  await assert.rejects(istemci.panoAl(), { kod: "pano-yok", durum: 503 });
  await assert.rejects(istemci.panoGonder("x"), { kod: "pano-yok" });
  await ayarla("pano-hata=0&izin=0");
  await assert.rejects(istemci.panoAl(), { kod: "izin-yok" });
});

// ---- Pano ekranı ----

test("ekran açılınca hiçbir pano okunmaz, hiçbir istek gitmez, hiçbir şey saklanmaz", async (t) => {
  const saklananlar = [];
  Object.defineProperty(globalThis, "localStorage", { configurable: true, get() { saklananlar.push("okundu"); return { setItem() {}, getItem: () => null }; } });
  t.after(() => delete globalThis.localStorage);
  const e = await ekranAc(t, { senaryo: "pano=gizli", pano: sahtePano("parola123") });
  await tik(20);
  assert.deepEqual([e.pano.okuma, e.pano.yazma, e.panoIstekleri()], [0, 0, []]);
  assert.equal(e.alan.hidden, true);
  assert.equal(e.kutu.hidden, true);
  assert.match(e.govde.sinifla("dip-not").textContent, /“Örnek Mac”.*Pano kendiliğinden eşitlenmez, çünkü içinde parola olabilir\./);
  e.dugme("Gönder").olay("click");
  await olana(() => e.bildirim(), "gönderildi");
  e.dugme("Al").olay("click");
  await olana(() => !e.kutu.hidden, "alındı");
  assert.deepEqual(saklananlar, []);
});

test("Mac'e gönder: dokununca telefonun panosu bir kez okunur ve gider", async (t) => {
  const e = await ekranAc(t, { pano: sahtePano(METIN) });
  e.dugme("Gönder").olay("click");
  await olana(() => e.bildirim() === "Mac’ine gönderildi", "bildirim");
  assert.equal(e.pano.okuma, 1);
  assert.equal(await e.istemci.panoAl(), METIN);
  assert.equal(e.alan.hidden, true, "izin verilince alan açılmaz");
  assert.equal(e.dugme("Gönder").disabled, false);
});

test("izin reddedilirse alan açılır; elle yapıştırılan metin gider ve ekranda kalmaz", async (t) => {
  const e = await ekranAc(t, { pano: sahtePano("okunamaz", false) });
  e.dugme("Gönder").olay("click");
  await olana(() => !e.alan.hidden, "alan açıldı");
  assert.match(not(e.gonderKarti), /^Pano okunamadı\. Metni yukarıya yapıştır/);
  assert.equal(e.gonderKarti.sinifla("pano-hatasi"), null, "ret bir hata değildir");
  assert.deepEqual(e.panoIstekleri(), []);

  // Alan boşken gönderilmez, pano da yeniden sorulmaz.
  e.dugme("Gönder").olay("click");
  await tik();
  assert.equal(not(e.gonderKarti), "Gönderilecek metin yok. Önce bir şey yaz ya da yapıştır.");
  assert.deepEqual([e.pano.okuma, e.panoIstekleri()], [1, []]);

  e.alan.value = METIN;
  e.dugme("Gönder").olay("click");
  assert.equal(e.dugme("Gönderiliyor…").disabled, true);
  await olana(() => e.bildirim() === "Mac’ine gönderildi", "bildirim");
  assert.equal(await e.istemci.panoAl(), METIN);
  assert.deepEqual([e.alan.value, not(e.gonderKarti), e.pano.okuma], ["", null, 1]);
});

test("telefonun panosu boşsa ya da pano hiç yoksa alan açılır", async (t) => {
  const bos = await ekranAc(t, { pano: sahtePano("") });
  bos.dugme("Gönder").olay("click");
  await olana(() => !bos.alan.hidden, "alan açıldı");
  assert.match(not(bos.gonderKarti), /^Telefonunun panosunda metin yok/);
  assert.deepEqual(bos.panoIstekleri(), []);
  const yok = await ekranAc(t, { pano: null });
  yok.dugme("Gönder").olay("click");
  await olana(() => !yok.alan.hidden, "alan açıldı");
});

test("gönderilemeyen metnin nedeni kartta yazar; iletiye metin girmez, alan silinmez", async (t) => {
  const e = await ekranAc(t, { senaryo: "pano-hata=pano-yazilamadi", pano: sahtePano("", false) });
  e.dugme("Gönder").olay("click");
  await olana(() => !e.alan.hidden, "alan açıldı");
  e.alan.value = "gizli-metin";
  e.dugme("Gönder").olay("click");
  await olana(() => e.gonderKarti.sinifla("pano-hatasi"), "hata");
  assert.equal(not(e.gonderKarti), "Metin Mac’inin panosuna konamadı. Yeniden dene.");
  assert.equal(e.gonderKarti.sinifla("pano-hatasi").getAttribute("role"), "alert");
  assert.deepEqual([e.alan.value, e.bildirim()], ["gizli-metin", null]);
  // Sınırı aşan metin yola çıkmaz.
  const once = e.panoIstekleri().length;
  e.alan.value = "ş".repeat(PANO_SINIRI / 2 + 1);
  e.dugme("Gönder").olay("click");
  await tik();
  assert.equal(not(e.gonderKarti), "Metin çok uzun. En çok 1 MB metin gönderilebilir.");
  assert.equal(e.panoIstekleri().length, once);
});

test("Mac'ten al: metin kartta metin olarak görünür; telefonun panosuna yalnızca Kopyala ile yazılır", async (t) => {
  const saldiri = '<img src=x onerror="alert(1)">\n' + METIN;
  const e = await ekranAc(t, { senaryo: `pano=${encodeURIComponent(saldiri)}` });
  assert.equal(e.dugme("Kopyala").hidden, true);
  e.dugme("Al").olay("click");
  assert.equal(e.dugme("Alınıyor…").disabled, true);
  await olana(() => !e.kutu.hidden, "metin geldi");
  assert.equal(e.kutu.textContent, saldiri);
  assert.ok(e.kutu.dugumler.length === 1 && e.kutu.dugumler[0] instanceof MetinDugumu);
  assert.equal(e.govde.bul((o) => o.etiket === "img"), null);
  assert.ok(e.kutu.classList.contains("secilir"), "elle seçilip kopyalanabilir");
  await tik(20);
  assert.deepEqual([e.pano.yazma, e.pano.okuma], [0, 0], "kendiliğinden kopyalanmaz");

  e.dugme("Kopyala").olay("click");
  await olana(() => e.bildirim() === "Kopyalandı", "bildirim");
  assert.deepEqual([e.pano.yazma, e.pano.metin], [1, saldiri]);

  // Yazma izni yoksa metin yerinde kalır, elle seçilir.
  e.pano.izin = false;
  e.dugme("Kopyala").olay("click");
  await olana(() => e.bildirim() === "Kopyalanamadı, metni seçip kopyala", "bildirim");
  assert.equal(e.kutu.textContent, saldiri);
});

test("Mac'in panosu boşsa ya da okunamıyorsa neden kartta yazar; eski metin gösterilmez", async (t) => {
  const e = await ekranAc(t, { senaryo: "pano=ilk" });
  e.dugme("Al").olay("click");
  await olana(() => !e.kutu.hidden, "metin geldi");
  await e.ayarla("pano=");
  e.dugme("Al").olay("click");
  await olana(() => e.alKarti.sinifla("pano-hatasi"), "hata");
  assert.equal(not(e.alKarti), "Mac’inin panosunda metin yok. Mac’inde bir metin kopyalayıp yeniden dene.");
  assert.deepEqual([e.kutu.hidden, e.kutu.textContent, e.dugme("Kopyala").hidden], [true, "", true]);
  await e.ayarla("pano-hata=metin-degil");
  e.dugme("Al").olay("click");
  await olana(() => /düz metin değil/.test(not(e.alKarti) ?? ""), "metin değil");
  await e.ayarla("pano-hata=0&pano=yeni");
  e.dugme("Al").olay("click");
  await olana(() => e.kutu.textContent === "yeni", "yeni metin");
  assert.equal(not(e.alKarti), null);
});

test("ekran kapanınca alınan ve yazılan metin bırakılır", async (t) => {
  const e = await ekranAc(t, { senaryo: "pano=gizli", pano: sahtePano("", false) });
  e.dugme("Al").olay("click");
  await olana(() => !e.kutu.hidden, "metin geldi");
  e.dugme("Gönder").olay("click");
  await olana(() => !e.alan.hidden, "alan açıldı");
  e.alan.value = "yarım";
  e.ekran.kapandi();
  assert.deepEqual([e.kutu.textContent, e.alan.value], ["", ""]);
});
