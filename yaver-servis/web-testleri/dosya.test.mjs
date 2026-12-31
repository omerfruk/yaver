// Ortak klasör: ad ve yazı kuralları, sahte servisin uçları, gönderme sırası ve Dosyalar ekranı.
// İstekler sahte servise gerçek HTTP ile gider; görünüm sahte belgede sınanır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { belgeKur, Oge, MetinDugumu } from "./sahte-dom.mjs";
import { runInNewContext } from "node:vm";
import { sahteSunucu, KOPRU, dosyaAdiGecerli } from "./sahte-sunucu.mjs";
import { sahteXhrKur } from "./sahte-xhr.mjs";
import { istemciKur } from "../web/js/cekirdek/istemci.js";
import { adAyikla, adBol, turIkonu, boyutYaz, ilerlemeYaz, degisimYaz, indirmeAdresi, AZAMI_BOYUT } from "../web/js/cekirdek/dosya.js";
import { yuklemeKuyruguKur, BITIS_GOSTERIMI } from "../web/js/cekirdek/yukleme-kuyrugu.js";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { ekranBaslat } = await import("../web/js/ekranlar/dosyalar.js");
const { cihazKarti } = await import("../web/js/gorunum/cihaz-karti.js");

// Bildirim şeridinin ve "Gönderildi" satırının sayaçları testler bittikten sonra süreci açık
// tutmasın. Testin kendi beklemesi asıl sayaçla yapılır.
const asilSayac = globalThis.setTimeout;
globalThis.setTimeout = (...a) => { const s = asilSayac(...a); s.unref(); return s; };

const SALDIRI = '<img src=x onerror="alert(1)">.txt';
const tik = async (n = 4) => { for (let i = 0; i < n; i++) await new Promise((t) => setImmediate(t)); };
async function olana(kosul, aciklama) {
  for (let i = 0; i < 400; i++) { const s = await kosul(); if (s) return s; await new Promise((t) => asilSayac(t, 5)); }
  return assert.fail(`olmadı: ${aciklama}`);
}
const dosya = (ad, icerik, tur = "") => new File([icerik], ad, { type: tur });
const metinle = (kok, metin) => kok.bul((o) => o.etiket === "button" && o.textContent === metin);

async function servis(t, senaryo = "") {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const ayarla = (s) => fetch(`${taban}/_sahte?${s}`);
  await ayarla(`ozellik=dosya,pano${senaryo && `&${senaryo}`}`);
  const xhrler = [];
  const xhrKur = sahteXhrKur(xhrler);
  const istemci = istemciKur({ taban });
  const yukle = (ad, d, secenekler = {}) => istemci.dosyaYukle(ad, d, { ...secenekler, xhrKur });
  return { taban, ayarla, istemci, yukle, xhrler };
}

// ---- saf kurallar ----

test("ad ayıklama: servisin reddedeceği her şey göndermeden önce temizlenir", () => {
  const ornekler = {
    "rapor.pdf": "rapor.pdf",
    "Fotoğraf 12 Aralık.heic": "Fotoğraf 12 Aralık.heic",
    ".gizli": "gizli",
    "...": "dosya",
    "": "dosya",
    "a/b\\c.txt": "a-b-c.txt",
    "rapor. ": "rapor",
    "  ad .txt  ": "ad.txt",
    "satır\nsonu\t.txt": "satırsonu.txt",
    "aile 👨\u200d👩\u200d👧.jpg": "aile 👨👩👧.jpg",
    "yön\u202egnp.exe": "yöngnp.exe",
    "yarım\ud83d.txt": "yarım.txt",
    "../../etc/passwd": "-.-etc-passwd",
  };
  for (const [ham, beklenen] of Object.entries(ornekler)) {
    assert.equal(adAyikla(ham), beklenen, JSON.stringify(ham));
    assert.ok(dosyaAdiGecerli(adAyikla(ham)), JSON.stringify(ham));
  }
  // Ayrışık yazılmış harf birleşir: aynı ad Mac'te iki ayrı dosya gibi durmasın.
  assert.equal(adAyikla("o\u0308rnek.txt"), "örnek.txt");
});

test("uzun ad 255 bayta iner: uzantı kalır, harf ortasından bölünmez", () => {
  const uzun = adAyikla(`${"ş".repeat(200)}.mov`);
  assert.equal(Buffer.byteLength(uzun), 254);
  assert.match(uzun, /^ş+\.mov$/);
  const emoji = adAyikla(`${"🎬".repeat(100)}.mp4`);
  assert.ok(Buffer.byteLength(emoji) <= 255 && emoji.isWellFormed() && emoji.endsWith(".mp4"));
  // Uzantı sayılmayacak kadar uzun bir kuyruk korunmaz.
  assert.equal(Buffer.byteLength(adAyikla(`a.${"x".repeat(300)}`)), 255);
  for (const ad of [uzun, emoji, adAyikla(`${"a ".repeat(200)}.txt`)]) assert.ok(dosyaAdiGecerli(ad), ad);
});

test("boyut ve ilerleme Türkçe yazılır", () => {
  assert.deepEqual([0, 512, 1200, 24_100_000, 999_960, 1_500_000_000, 2_000].map(boyutYaz), ["0 bayt", "512 bayt", "1,2 KB", "24,1 MB", "1 MB", "1,5 GB", "2 KB"]);
  assert.equal(boyutYaz(NaN), "");
  assert.equal(ilerlemeYaz(8_200_000, 24_100_000), "8,2 / 24,1 MB");
  assert.equal(ilerlemeYaz(0, 3_000_000), "0,0 / 3,0 MB");
  assert.equal(ilerlemeYaz(300, 900), "300 / 900 bayt");
  // Sayaç toplamı aşmaz: tarayıcı başlıkları da sayabilir.
  assert.equal(ilerlemeYaz(5_000_000, 3_000_000), "3,0 / 3,0 MB");
});

test("değişme zamanı: bugün, dün, bu yıl, geçen yıl", () => {
  const simdi = new Date(2026, 11, 28, 15, 0).getTime();
  const yaz = (...a) => degisimYaz(new Date(...a).toISOString(), simdi);
  assert.equal(yaz(2026, 11, 28, 14, 20), "bugün 14.20");
  assert.equal(yaz(2026, 11, 28, 0, 5), "bugün 00.05");
  assert.equal(yaz(2026, 11, 27, 18, 40), "dün 18.40");
  assert.equal(yaz(2026, 11, 12, 9, 0), "12 Aralık");
  assert.equal(yaz(2025, 2, 3, 9, 0), "3 Mart 2025");
  assert.equal(degisimYaz("bozuk", simdi), "");
});

test("uzun ad ortadan kırpılır, tür ikonu uzantıdan seçilir", () => {
  assert.deepEqual(adBol("kısa.txt"), ["kısa.txt", ""]);
  assert.deepEqual(adBol("tatil-videosu-uzun-ad.mov"), ["tatil-videosu-uzun", "-ad.mov"]);
  assert.deepEqual(adBol(`${"🎬".repeat(20)}.mov`).map((p) => Array.from(p).length), [17, 7]);
  assert.deepEqual(["a.HEIC", "b.mov", "c.tar.gz", "d.pdf", "uzantisiz"].map(turIkonu), ["gorsel", "video", "arsiv", "dosya", "dosya"]);
});

test("indirme adresi: ad ve bilet yüzde kodlanır", () => {
  assert.equal(indirmeAdresi("", "a b#?%&ç.txt", "x+/="), "/api/dosyalar/a%20b%23%3F%25%26%C3%A7.txt?bilet=x%2B%2F%3D");
  assert.equal(indirmeAdresi("https://ornek-mac.tail1234.ts.net:7443", "a.txt", "b"), "https://ornek-mac.tail1234.ts.net:7443/api/dosyalar/a.txt?bilet=b");
});

// ---- sahte servisin uçları ----

test("liste, yükleme ve indirme: içerik bozulmaz, aynı ad üstüne yazılmaz", async (t) => {
  const { taban, istemci, yukle, xhrler } = await servis(t);
  assert.deepEqual(await istemci.dosyalar(), []);
  const ad = "not & özet #1.txt";
  const ilerleme = [];
  const ilk = await yukle(ad, dosya(ad, "merhaba dünya 🌍", "text/plain"), { ilerleme: (g) => ilerleme.push(g) }).soz;
  assert.deepEqual([ilk.ad, ilk.boyut], [ad, 19]);
  assert.match(ilk.degisim, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ$/);
  assert.deepEqual(ilerleme, [19]);
  // Dosyanın kendi türü değil, servisin beklediği tür gider.
  assert.equal(xhrler[0].basliklar["Content-Type"], "application/octet-stream");
  assert.ok(xhrler[0].adres.endsWith(`/api/dosyalar?ad=${encodeURIComponent(ad)}`));
  assert.equal((await yukle(ad, dosya(ad, "ikinci")).soz).ad, "not & özet #1 (2).txt");
  assert.deepEqual((await istemci.dosyalar()).map((d) => [d.ad, d.boyut]), [["not & özet #1 (2).txt", 6], [ad, 19]]);

  const adres = await istemci.indirmeAdresiAl(ad);
  assert.ok(adres.startsWith(`${taban}/api/dosyalar/${encodeURIComponent(ad)}?bilet=`));
  // Tarayıcı bu adrese başlıksız gider.
  const yanit = await fetch(adres);
  assert.equal(yanit.status, 200);
  assert.match(yanit.headers.get("content-disposition"), /^attachment/);
  assert.equal(yanit.headers.get("content-type"), "application/octet-stream");
  assert.equal(await yanit.text(), "merhaba dünya 🌍");
});

test("bilet tek kullanımlıktır, ada bağlıdır ve gömülü istekte geçmez", async (t) => {
  const { taban, istemci, ayarla } = await servis(t, "dosyalar=a.txt:10,b.txt:10");
  const durum = async (adres, basliklar) => { const y = await fetch(adres, { headers: basliklar }); return [y.status, y.status === 200 ? null : (await y.json()).hata]; };
  const adres = await istemci.indirmeAdresiAl("a.txt");
  // Gömme isteği bileti harcamadan reddedilir.
  assert.deepEqual(await durum(adres, { "Sec-Fetch-Dest": "image" }), [403, "izin-yok"]);
  assert.deepEqual(await durum(adres), [200, null]);
  assert.deepEqual(await durum(adres), [403, "izin-yok"]);
  const baska = await istemci.indirmeAdresiAl("a.txt");
  assert.notEqual(baska, adres);
  assert.deepEqual(await durum(baska.replace("a.txt", "b.txt")), [403, "izin-yok"]);
  assert.deepEqual(await durum(`${taban}/api/dosyalar/a.txt`), [403, "izin-yok"]);

  await assert.rejects(istemci.indirmeAdresiAl("yok.txt"), (h) => h.kod === "dosya-yok" && h.durum === 404 && !h.mesaj.includes("yok.txt"));
  await assert.rejects(istemci.indirmeAdresiAl("../a.txt"), { kod: "ad-gecersiz" });
  await assert.rejects(istemci.biletAl("dosya"), { kod: "istek-gecersiz" });
  await ayarla("izin=0");
  await assert.rejects(istemci.dosyalar(), { kod: "izin-yok" });
});

test("hata senaryoları: klasör açılamıyor, disk dolu, ad ve tür geçersiz", async (t) => {
  const { taban, istemci, yukle, ayarla } = await servis(t, "dosyalar=a.txt");
  await ayarla("dosya-hata=klasor-acilamadi");
  await assert.rejects(istemci.dosyalar(), (h) => h.kod === "klasor-acilamadi" && h.durum === 503 && h.mesaj.includes("İndirilenler"));
  await assert.rejects(istemci.indirmeAdresiAl("a.txt"), { kod: "klasor-acilamadi" });
  await assert.rejects(yukle("b.txt", dosya("b.txt", "x")).soz, { kod: "klasor-acilamadi" });
  await ayarla("dosya-hata=disk-dolu");
  // Bu hata yalnızca yazarken çıkar; liste çalışır.
  assert.equal((await istemci.dosyalar()).length, 1);
  await assert.rejects(yukle("b.txt", dosya("b.txt", "x")).soz, (h) => h.kod === "disk-dolu" && h.durum === 507);
  await ayarla("dosya-hata=0");
  await assert.rejects(yukle(".gizli", dosya("x", "x")).soz, (h) => h.kod === "ad-gecersiz" && h.mesaj.includes("dosya adı"));
  const yanlisTur = await fetch(`${taban}/api/dosyalar?ad=c.txt`, { method: "POST", body: "x", headers: { "Content-Type": "text/plain" } });
  assert.deepEqual([yanlisTur.status, (await yanlisTur.json()).hata], [400, "istek-gecersiz"]);
  assert.deepEqual((await istemci.dosyalar()).map((d) => d.ad), ["a.txt"]);
});

test("vazgeçilen yükleme isteği keser; yarım dosya klasöre girmez", async (t) => {
  const { istemci, yukle, ayarla } = await servis(t, "yukleme-hizi=200000");
  const ilerleme = [];
  // İkinci parçanın ilerlemesi gelir gelmez kesilir: kalan parçalar yola çıkmamıştır, dosyanın
  // yarım kaldığı zamanlamaya bağlı değildir.
  const { soz, kes } = yukle("video.mov", dosya("video.mov", Buffer.alloc(512 * 1024)), { ilerleme(g) { ilerleme.push(g); if (ilerleme.length === 2) kes(); } });
  await assert.rejects(soz, { kod: "yukleme-kesildi" });
  assert.equal(ilerleme.length, 2);
  assert.ok(ilerleme.every((g, i) => g > (ilerleme[i - 1] ?? 0)), "ilerleme hep artar");
  await ayarla("yukleme-hizi=0");
  await new Promise((s) => asilSayac(s, 30));
  assert.deepEqual(await istemci.dosyalar(), []);
});

// ---- gönderme sırası ----

function sahteYukleyici() {
  const cagrilar = [];
  const yukle = (ad, d, { ilerleme }) => {
    const c = { ad, dosya: d, ilerleme, kesildi: false };
    c.soz = new Promise((coz, reddet) => Object.assign(c, { coz, reddet }));
    c.kes = () => { c.kesildi = true; c.reddet({ kod: "yukleme-kesildi", mesaj: "Gönderme yarıda kesildi. Yeniden dene." }); };
    cagrilar.push(c);
    return { soz: c.soz, kes: c.kes };
  };
  return { cagrilar, yukle };
}

test("dosyalar sırayla gider; biten satır kısa süre görünür, sonra listeden çıkar", async () => {
  const { cagrilar, yukle } = sahteYukleyici();
  const sayaclar = [];
  const kuyruk = yuklemeKuyruguKur({ yukle, bekle: (is, sure) => sayaclar.push([is, sure]) });
  const olaylar = [];
  kuyruk.dinle({ degisti: () => olaylar.push("degisti"), bitti: (s) => olaylar.push(`bitti ${s.ad}`) });
  kuyruk.ekle([dosya("a/b.txt", "12345"), dosya("ikinci.txt", "1")]);
  const haller = () => kuyruk.isler().map((i) => `${i.ad}:${i.hal}`);
  assert.deepEqual(haller(), ["a-b.txt:gidiyor", "ikinci.txt:bekliyor"]);
  assert.equal(cagrilar.length, 1, "ikincisi birincisi bitmeden yola çıkmaz");
  cagrilar[0].ilerleme(3);
  assert.equal(kuyruk.isler()[0].giden, 3);
  cagrilar[0].coz({ ad: "a-b (2).txt", boyut: 5, degisim: "" });
  await tik();
  // Servisin verdiği ad gösterilir.
  assert.deepEqual(haller(), ["a-b (2).txt:bitti", "ikinci.txt:gidiyor"]);
  assert.ok(olaylar.includes("bitti a-b (2).txt"));
  assert.equal(kuyruk.isler()[0].dosya, null, "biten dosya bellekte tutulmaz");
  assert.equal(sayaclar[0][1], BITIS_GOSTERIMI);
  sayaclar[0][0]();
  assert.deepEqual(haller(), ["ikinci.txt:gidiyor"]);
  assert.ok(kuyruk.surenVarMi());
  cagrilar[1].coz({ ad: "ikinci.txt", boyut: 1, degisim: "" });
  await tik();
  assert.equal(kuyruk.surenVarMi(), false);
});

test("vazgeçme: gideni keser ve sıradakine geçer, bekleyeni yola çıkarmaz", async () => {
  const { cagrilar, yukle } = sahteYukleyici();
  const kuyruk = yuklemeKuyruguKur({ yukle, bekle: () => {} });
  kuyruk.ekle([dosya("a", "1"), dosya("b", "1"), dosya("c", "1")]);
  const [a, b] = kuyruk.isler();
  kuyruk.vazgec(b.id);
  kuyruk.vazgec(a.id);
  assert.equal(cagrilar[0].kesildi, true);
  await tik();
  assert.deepEqual(kuyruk.isler().map((i) => `${i.ad}:${i.hal}`), ["c:gidiyor"]);
  assert.deepEqual(cagrilar.map((c) => c.ad), ["a", "c"]);
});

test("yarıda kalan satır durur ve baştan gönderilir; yinelemenin yararı yoksa düğme çıkmaz", async () => {
  const { cagrilar, yukle } = sahteYukleyici();
  const kuyruk = yuklemeKuyruguKur({ yukle, bekle: () => {} });
  kuyruk.ekle([dosya("a.mov", "12345"), dosya("b.mov", "1")]);
  cagrilar[0].ilerleme(4);
  cagrilar[0].reddet({ kod: "yukleme-kesildi", mesaj: "Gönderme yarıda kesildi. Yeniden dene." });
  await tik();
  const [a] = kuyruk.isler();
  assert.deepEqual([a.hal, a.yeniden, a.yarida], ["kesildi", true, true]);
  // Sıradaki beklemez.
  assert.equal(cagrilar[1].ad, "b.mov");
  kuyruk.yeniden(a.id);
  assert.deepEqual([a.hal, a.giden], ["bekliyor", 0]);
  cagrilar[1].reddet({ kod: "disk-dolu", mesaj: "Mac’inde yer kalmadı. Yer açıp yeniden dene." });
  await tik();
  assert.deepEqual(cagrilar.map((c) => c.ad), ["a.mov", "b.mov", "a.mov"]);
  assert.equal(cagrilar[2].dosya, cagrilar[0].dosya, "aynı dosya baştan gider");
  const b = kuyruk.isler()[1];
  assert.deepEqual([b.hal, b.yeniden, b.yarida, b.mesaj], ["kesildi", true, false, "Mac’inde yer kalmadı. Yer açıp yeniden dene."]);
  cagrilar[2].reddet({ kod: "ad-gecersiz", mesaj: "Bu dosya adı kullanılamaz." });
  await tik();
  assert.equal(a.yeniden, false);
  kuyruk.yeniden(a.id);
  assert.equal(cagrilar.length, 3);
});

test("2 GB'ı aşan dosya yola çıkmaz", () => {
  const { cagrilar, yukle } = sahteYukleyici();
  const kuyruk = yuklemeKuyruguKur({ yukle, bekle: () => {} });
  kuyruk.ekle([{ name: "dev.mov", size: AZAMI_BOYUT + 1 }, { name: "sinirda.mov", size: AZAMI_BOYUT }]);
  const [dev] = kuyruk.isler();
  assert.deepEqual([dev.hal, dev.yeniden, dev.mesaj], ["kesildi", false, "Dosya 2 GB’tan büyük. Daha küçük bir dosya seç."]);
  assert.deepEqual(cagrilar.map((c) => c.ad), ["sinirda.mov"]);
});

// ---- Dosyalar ekranı ----

async function ekranAc(t, senaryo, ek = {}) {
  const s = await servis(t, senaryo);
  const kok = new Oge("div");
  kok.className = "ekran";
  const govde = new Oge("div");
  const cubuk = new Oge("div");
  kok.append(cubuk, govde);
  document.body.append(kok);
  const indirilen = [];
  const istenen = [];
  const istemci = { ...s.istemci, async indirmeAdresiAl(ad) { istenen.push(ad); return s.istemci.indirmeAdresiAl(ad); } };
  const kuyruk = yuklemeKuyruguKur({ yukle: s.yukle, bekle: ek.bekle });
  const ekran = ekranBaslat({ govde, cubuk, mac: { ad: "Örnek Mac", dnsAdi: "ornek-mac.tail1234.ts.net" }, istemci, kuyruk, indir: (adres, ad) => indirilen.push({ adres, ad }) });
  t.after(() => { ekran.kapandi(); kok.remove(); });
  const satirlar = () => govde.hepsi((o) => o.classList.contains("dosya-satiri"));
  const yuklemeler = () => govde.hepsi((o) => o.classList.contains("yukleme"));
  const sec = (dosyalar) => { const alan = govde.hepsi((o) => o.etiket === "input").at(-1); alan.files = dosyalar; alan.olay("change"); return alan; };
  return { ...s, govde, cubuk, ekran, kuyruk, indirilen, istenen, satirlar, yuklemeler, sec };
}
const yazi = (satir, sinif) => satir.sinifla(sinif).textContent;

test("liste: ad metin olarak basılır, boyut ve zaman altında yazar", async (t) => {
  const e = await ekranAc(t, `dosyalar=${encodeURIComponent(SALDIRI)}:24100000:3,rapor.pdf:1200:200000`);
  assert.equal(e.govde.sinifla("itilen-bekleme")?.etiket, "div", "liste gelene dek gösterge");
  await olana(() => e.satirlar().length === 2, "liste geldi");
  const [ilk, ikinci] = e.satirlar();
  assert.equal(yazi(ilk, "dosya-ad"), SALDIRI);
  for (const parca of ilk.sinifla("dosya-ad").children) assert.ok(parca.dugumler.every((d) => d instanceof MetinDugumu));
  assert.equal(e.govde.bul((o) => o.etiket === "img"), null);
  assert.match(yazi(ilk, "satir-alt"), /^24,1 MB · (bugün|dün) \d\d\.\d\d$/);
  assert.match(yazi(ikinci, "satir-alt"), /^1,2 KB · \d+ \S+( \d{4})?$/);
  assert.equal(ilk.getAttribute("aria-label"), `${SALDIRI}, ${yazi(ilk, "satir-alt")}, indir`);
  assert.match(e.govde.sinifla("dip-not").textContent, /“Örnek Mac”.*İndirilenler > Yaver/);
  assert.equal(e.govde.sinifla("itilen-bekleme"), null);
});

test("boş klasör ve alınamayan liste yerinde anlatılır; Yeniden Dene listeyi getirir", async (t) => {
  const e = await ekranAc(t, "dosya-hata=klasor-acilamadi&dosyalar=a.txt");
  await olana(() => e.govde.sinifla("bos-durum"), "hata göründü");
  assert.match(e.govde.sinifla("bos-durum").textContent, /^Dosyalar alınamadı.*İndirilenler.*Yeniden Dene$/);
  assert.equal(e.satirlar().length, 0);
  await e.ayarla("dosya-hata=0");
  metinle(e.govde, "Yeniden Dene").olay("click");
  await olana(() => e.satirlar().length === 1, "liste geldi");
  assert.equal(e.govde.sinifla("bos-durum"), null);
  await e.ayarla("dosyalar=");
  e.cubuk.bul((o) => o.getAttribute("aria-label") === "Yenile").olay("click");
  await olana(() => e.govde.sinifla("bos-durum"), "boş durum");
  assert.match(e.govde.sinifla("bos-durum").textContent, /^Henüz dosya yok/);
  // Boş durumdaki düğme dosya seçiciyi açar.
  const seciciler = e.govde.hepsi((o) => o.etiket === "input");
  let acilan = 0;
  seciciler[1].click = () => { acilan += 1; };
  metinle(e.govde, "Dosya Seç").olay("click");
  assert.equal(acilan, 1);
  assert.deepEqual(seciciler.map((s) => [s.getAttribute("type"), s.getAttribute("accept"), s.getAttribute("multiple")]), [["file", "image/*,video/*", ""], ["file", null, ""]]);
});

test("indirme: her dokunuş yeni bilet alır, adres doğru kodlanır ve bir kez çalışır", async (t) => {
  const ad = "yıllık rapor #2 & ek?.pdf";
  const e = await ekranAc(t, `dosyalar=${encodeURIComponent(ad)}:10`);
  const [satir] = await olana(() => e.satirlar().length && e.satirlar(), "liste");
  satir.olay("click");
  // Bilet beklenirken ikinci dokunuş yeni istek açmaz.
  satir.olay("click");
  assert.equal(satir.sinifla("satir-son").children[0].getAttribute("role"), "img", "beklerken gösterge");
  await olana(() => e.indirilen.length === 1, "ilk indirme");
  satir.olay("click");
  await olana(() => e.indirilen.length === 2, "ikinci indirme");
  assert.deepEqual(e.istenen, [ad, ad]);
  const [ilk, ikinci] = e.indirilen;
  assert.equal(ilk.ad, ad);
  assert.notEqual(ilk.adres, ikinci.adres, "bilet yeniden kullanılmaz");
  for (const { adres } of e.indirilen) {
    assert.ok(adres.startsWith(`${e.taban}/api/dosyalar/${encodeURIComponent(ad)}?bilet=`), adres);
    assert.equal((await fetch(adres)).status, 200);
    assert.equal((await fetch(adres)).status, 403);
  }
});

test("indirilemeyen dosyanın nedeni satırında yazar; iletiye dosya adı girmez", async (t) => {
  const e = await ekranAc(t, "dosyalar=gizli-ad.txt:10");
  const [satir] = await olana(() => e.satirlar().length && e.satirlar(), "liste");
  await e.ayarla("dosyalar=");
  satir.olay("click");
  await olana(() => satir.sinifla("satir-hata"), "hata yazdı");
  assert.equal(yazi(satir, "satir-alt"), "Bu dosya artık yok. Listeyi yenile.");
  assert.equal(e.indirilen.length, 0);
  assert.equal(satir.sinifla("satir-son").children[0].getAttribute("role"), null, "gösterge kalktı");
});

test("gönderme: seçilen dosyalar sırayla gider, ilerleme görünür, bitince listeye girer", async (t) => {
  const sayaclar = [];
  const e = await ekranAc(t, "yukleme-hizi=400000", { bekle: (is) => sayaclar.push(is) });
  await olana(() => e.govde.sinifla("bos-durum"), "boş klasör");
  const alan = e.sec([dosya("../tatil.mov", Buffer.alloc(200 * 1024), "video/quicktime"), dosya("not.txt", "selam")]);
  assert.equal(alan.value, "", "aynı dosya yeniden seçilebilsin");
  assert.equal(e.govde.sinifla("bos-durum"), null);
  const [ilk, ikinci] = e.yuklemeler();
  assert.deepEqual([yazi(ilk, "dosya-ad"), ilk.dataset.hal, yazi(ikinci, "satir-alt")], ["-tatil.mov", "gidiyor", "Sırada"]);
  assert.match(e.govde.sinifla("dip-not").textContent, /açık tut/);
  const cizgi = ilk.sinifla("ilerleme");
  await olana(() => Number(cizgi.getAttribute("aria-valuenow")) > 0, "ilerleme");
  assert.equal(cizgi.getAttribute("role"), "progressbar");
  assert.match(yazi(ilk, "satir-alt"), /^\d+,\d \/ 204,8 KB$/);
  assert.ok(Number(cizgi.ozellikler.get("--ilerleme")) > 0);
  await e.ayarla("yukleme-hizi=0");
  await olana(() => sayaclar.length === 2, "ikisi de gitti");
  assert.deepEqual(e.yuklemeler().map((y) => [y.dataset.hal, yazi(y, "satir-alt")]), [["bitti", "Gönderildi"], ["bitti", "Gönderildi"]]);
  // "Gönderildi" satırı dururken aynı dosya listede ikinci kez görünmez.
  await tik(20);
  assert.equal(e.satirlar().length, 0);
  sayaclar.forEach((s) => s());
  await olana(() => e.satirlar().length === 2, "liste yenilendi");
  assert.deepEqual(e.satirlar().map((s) => yazi(s, "dosya-ad")), ["not.txt", "-tatil.mov"]);
  assert.equal(e.yuklemeler().length, 0);
  assert.equal(e.xhrler.length, 2);
});

test("gönderirken vazgeç: istek kesilir, satır kalkar, Mac'e dosya girmez", async (t) => {
  const e = await ekranAc(t, "yukleme-hizi=100000");
  e.sec([dosya("buyuk.mov", Buffer.alloc(300 * 1024))]);
  const [satir] = e.yuklemeler();
  const birak = satir.sinifla("yukleme-birak");
  // Vazgeç'e ilk parçanın ilerlemesi çizilir çizilmez dokunulur: kalan parçalar yola çıkmamıştır,
  // dosyanın yarım kaldığı zamanlamaya bağlı değildir.
  const [x] = e.xhrler;
  const ilerlet = x.upload.onprogress;
  let gorulen = null;
  x.upload.onprogress = (o) => {
    ilerlet(o);
    if (gorulen) return;
    gorulen = [Number(satir.sinifla("ilerleme").getAttribute("aria-valuenow")) > 0, birak.getAttribute("aria-label")];
    birak.olay("click");
  };
  await olana(() => gorulen, "ilerleme");
  assert.deepEqual(gorulen, [true, "Vazgeç"]);
  assert.equal(x.kesildi, true);
  await tik();
  assert.equal(e.yuklemeler().length, 0);
  await e.ayarla("yukleme-hizi=0");
  await new Promise((s) => asilSayac(s, 30));
  assert.deepEqual(await e.istemci.dosyalar(), []);
});

test("yarıda kalan gönderme satırda durur, Yeniden Gönder baştan yollar", async (t) => {
  const e = await ekranAc(t, "dosya-hata=disk-dolu");
  e.sec([dosya("a.txt", "12345")]);
  const [satir] = e.yuklemeler();
  await olana(() => satir.dataset.hal === "kesildi", "kesildi");
  assert.equal(yazi(satir, "satir-alt"), "Mac’inde yer kalmadı. Yer açıp yeniden dene.");
  assert.equal(satir.sinifla("ilerleme").hidden, true);
  assert.equal(satir.sinifla("yukleme-birak").getAttribute("aria-label"), "Listeden Kaldır");
  await e.ayarla("dosya-hata=0");
  metinle(satir, "Yeniden Gönder").olay("click");
  await olana(() => satir.dataset.hal === "bitti", "gitti");
  assert.deepEqual((await e.istemci.dosyalar()).map((d) => d.ad), ["a.txt"]);

  // Bağlantı koparsa neden değil ne olduğu yazar.
  await e.ayarla("yukleme-hizi=50000");
  e.sec([dosya("b.mov", Buffer.alloc(200 * 1024))]);
  const kopan = e.yuklemeler().at(-1);
  await olana(() => Number(kopan.sinifla("ilerleme").getAttribute("aria-valuenow")) > 0, "ilerleme");
  e.xhrler.at(-1).istek.destroy();
  e.xhrler.at(-1).onerror();
  await olana(() => kopan.dataset.hal === "kesildi", "koptu");
  assert.equal(yazi(kopan, "satir-alt"), "Yarıda kaldı");
  assert.ok(!metinle(kopan, "Yeniden Gönder").hidden);
});

test("kapanan ekran geç gelen yanıtla çizmez; kuyruk sürer ve yeni ekrana bağlanır", async (t) => {
  const e = await ekranAc(t, "dosyalar=a.txt&gecikme=30");
  e.ekran.kapandi();
  await new Promise((s) => asilSayac(s, 80));
  assert.equal(e.satirlar().length, 0);
  await e.ayarla("gecikme=0&yukleme-hizi=200000");
  // Ekran kapalıyken eklenen iş de sürer.
  e.kuyruk.ekle([dosya("b.txt", Buffer.alloc(100 * 1024))]);
  const govde = new Oge("div");
  const ikinci = ekranBaslat({ govde, cubuk: new Oge("div"), mac: { ad: "Örnek Mac", dnsAdi: "ornek-mac.tail1234.ts.net" }, istemci: e.istemci, kuyruk: e.kuyruk, indir() {} });
  t.after(() => ikinci.kapandi());
  assert.equal(govde.sinifla("yukleme").dataset.hal, "gidiyor");
  await e.ayarla("yukleme-hizi=0");
  await olana(() => govde.sinifla("yukleme")?.dataset.hal === "bitti", "bitti");
});

// ---- giriş ----

test("kartın menüsü: Mac'in sunmadığı özellik görünmez, hiçbiri yoksa düğme de yoktur", () => {
  const mac = { ad: "Örnek Mac", dnsAdi: "ornek-mac.tail1234.ts.net", durum: "acik", ozellikler: {} };
  let bolumler = [];
  const kart = cihazKarti({ mac, acilabilir: () => true, fazla: () => bolumler });
  const dugme = kart.oge.sinifla("kart-fazla");
  assert.equal(dugme.hidden, true);
  let acilan = null;
  bolumler = [[{ metin: "Pano", simge: "pano", bas: () => { acilan = "pano"; } }]];
  kart.guncelle(mac);
  assert.equal(dugme.hidden, false);
  assert.equal(dugme.getAttribute("aria-label"), "Daha Fazla, Örnek Mac");
  document.body.replaceChildren();
  dugme.olay("click");
  const satirlar = document.body.hepsi((o) => o.classList.contains("menu-satir"));
  assert.deepEqual(satirlar.map((s) => s.textContent), ["Pano"]);
  satirlar[0].olay("click");
  assert.equal(acilan, "pano");
});

test("köprü: öbür Mac'e giden yükleme ve indirme de sahte sunucuya çevrilir", () => {
  class Xhr { open(...a) { this.a = a; } }
  const dinleyiciler = [];
  const window = { fetch() {}, WebSocket: class {}, XMLHttpRequest: Xhr, document: { addEventListener: (tur, islev) => dinleyiciler.push(islev) } };
  runInNewContext(KOPRU, { window, URL, location: { href: "http://127.0.0.1:7750/", origin: "http://127.0.0.1:7750" } });
  const x = new Xhr();
  x.open("POST", "https://studyo.tail1234.ts.net:7443/api/dosyalar?ad=a%20b.txt");
  assert.deepEqual(x.a, ["POST", "/_mac/studyo/api/dosyalar?ad=a%20b.txt"]);
  x.open("POST", "/api/dosyalar?ad=a.txt");
  assert.deepEqual(x.a, ["POST", "/api/dosyalar?ad=a.txt"]);
  const bag = { href: "https://studyo.tail1234.ts.net:7443/api/dosyalar/a.txt?bilet=x" };
  dinleyiciler[0]({ target: { closest: () => bag } });
  assert.equal(bag.href, "/_mac/studyo/api/dosyalar/a.txt?bilet=x");
});
