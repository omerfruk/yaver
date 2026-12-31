// Uzak ekranın bütünü: kapak, bağlantı bekçisi, depo ve giriş sayfası gerçek; noVNC ve
// WebSocket sahte. Ağırlığı parolanın nereye gittiğindedir.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { belgeKur, Oge, SahteSaklama } from "./sahte-dom.mjs";
import { ekranOrtamiKur, gozculereHaberVer, kure, olcu, SahteRfb, SahteWs } from "./sahte-rfb.mjs";

ekranOrtamiKur();
kure("window", {});
kure("document", belgeKur());

const { kapakEkrani } = await import("../web/js/gorunum/kapak.js");
const { baglantiBekcisiKur } = await import("../web/js/cekirdek/baglanti-bekcisi.js");
const { depoKur } = await import("../web/js/cekirdek/depo.js");
const { girdiKur } = await import("../web/js/ekran/girdi.js");
const { goruntuKur } = await import("../web/js/ekran/goruntu.js");
const { novnc } = await import("../web/js/ekran/novnc.js");
const ekran = await import("../web/js/ekranlar/ekran.js");

const MAC = "ornek-mac.tail1234.ts.net";
const PAROLA = "çok-Gizli:Parola 7";
const tik = () => new Promise((t) => setImmediate(t));

// `giris`: biletle gelen kip. "sor"da kapak açılınca giriş sayfası çıkar ve bağlantı kurulmaz.
// Öbür özelliklerin testleri "hatırla" kapalı girer: kopunca telefon bellekteki parolayla döner,
// menüde "Parolayı Unut" çıkmaz. Hatırlamayı sınayanlar HATIRLA ile açar.
const HATIRLA = { tercihler: { hareketlerGoruldu: true } };
async function ac(t, { ozellikler = { ekran: true }, tercihler = { hareketlerGoruldu: true, ekranHatirla: false }, giris = "sor" } = {}) {
  // Bir test kapağı birden çok kez sıfırdan kurabilir.
  t.mock.timers.reset();
  t.mock.timers.enable({ apis: ["setTimeout"] });
  SahteWs.acilan = [];
  SahteRfb.hepsi = [];
  document.body.replaceChildren();
  document.activeElement = null;
  kure("WebSocket", SahteWs);
  novnc.RFB = SahteRfb;
  const saklama = new SahteSaklama();
  const o = { yazilan: [], haller: [], gecilen: [], altEkranlar: [], kapatilan: 0, sorulan: 0, kimlik: {}, bilet: 0, saklama, girisKipi: giris, unutulan: 0, unutHatasi: null };
  const asil = saklama.setItem.bind(saklama);
  saklama.setItem = (ad, deger) => { o.yazilan.push(`${ad}=${deger}`); asil(ad, deger); };
  o.konsol = [];
  for (const y of ["log", "info", "warn", "error", "debug"]) t.mock.method(console, y, (...a) => o.konsol.push(a.map(String).join(" ")));
  const depo = depoKur(saklama);
  depo.macYaz(MAC, { tercihler });
  o.depo = depo;
  o.kapakAc = async () => {
    const kapak = kapakEkrani({
      yukle: async () => ({ ...ekran, stiller: [], hazirla: undefined }),
      kapat: () => { o.kapatilan += 1; kapak.kapandi(); },
      baglam: {
        istemci: { async ekranGirisiniUnut() { o.unutulan += 1; if (o.unutHatasi) throw o.unutHatasi; } },
        mac: { ad: "Ofis Mac’i", dnsAdi: MAC, ozellikler }, gec: (ozellik) => o.gecilen.push(ozellik), altEkranAc: (ozellik) => o.altEkranlar.push(ozellik),
        tercih: { oku: (ad) => depo.tercihOku(MAC, ad), yaz: (ad, d) => depo.tercihYaz(MAC, ad, d), varMi: (ad) => depo.tercihVarMi(ad) },
        baglantiKur: (s) => (o.bekci = baglantiBekcisiKur({
          tur: "ekran", adresAl: async () => ({ adres: `wss://x/ws/ekran?bilet=${++o.bilet}`, giris: o.girisKipi }),
          kimlikSor: async () => { o.sorulan += 1; if (!o.kimlik) throw { kod: "izin-yok" }; return o.kimlik; }, ...s,
        })),
      },
    });
    o.kapak = kapak;
    kapak.acildi();
    await tik(); await tik();
    return kapak.oge;
  };
  let an = 0;
  o.gec = (ms) => { an += ms; t.mock.timers.tick(ms); };
  // Ekrana değen parmaklar: [[x, y], …]; boş dizi hepsinin kalktığıdır.
  o.parmak = (yerler, tur = yerler.length ? "touchstart" : "touchend") => {
    o.gec(16);
    o.kapak.oge.sinifla("uzak-katman").olay(tur, { cancelable: true, timeStamp: an, targetTouches: yerler.map(([clientX, clientY], identifier) => ({ identifier, clientX, clientY })) });
  };
  o.sayfa = () => document.body.sinifla("sayfa");
  o.ilerle = async (ms) => { t.mock.timers.tick(ms); await tik(); };
  o.gir = (ad, parola) => {
    const [a, p] = o.sayfa().hepsi((x) => x.etiket === "input");
    if (ad !== null) a.value = ad;
    p.value = parola;
    let durduruldu = false;
    o.sayfa().bul((x) => x.etiket === "form").olay("submit", { preventDefault() { durduruldu = true; } });
    assert.ok(durduruldu, "form tarayıcıya bırakılmaz");
  };
  o.ws = () => SahteWs.acilan.at(-1);
  // Son bağlantının giriş iletisi.
  o.ileti = () => JSON.parse(o.ws().gonderilen[0]);
  o.anahtar = () => o.sayfa().bul((x) => x.getAttribute("type") === "checkbox");
  // Giriş sayfasından girer: yeni bilet, bağlantı, giriş iletisi, görüntü.
  o.baglan = async () => { o.gir("ornek", PAROLA); await tik(); o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(0); };
  await o.kapakAc();
  return o;
}

const metinleri = (oge) => [oge, ...oge.hepsi(() => true)].flatMap((o) => [...o.oznitelik.values(), o.value ?? "", ...o.dugumler.map((d) => d.metin ?? "")]).join("\n");

test("giriş sayfası: iOS'un tanıdığı gerçek form; alan adı yok, hata alanla ilişkili; bağlantı açmadan sorar", async (t) => {
  const o = await ac(t);
  assert.deepEqual([SahteWs.acilan.length, o.bilet], [0, 1], "yazılacak bir şey yokken Mac'e bağlanılmaz");
  const form = o.sayfa().bul((x) => x.etiket === "form");
  const [ad, parola] = form.hepsi((x) => x.etiket === "input");
  const oku = (x, ...adlar) => adlar.map((a) => x.getAttribute(a));
  assert.deepEqual(oku(ad, "type", "autocomplete", "autocapitalize", "autocorrect", "spellcheck", "inputmode", "enterkeyhint"), ["text", "username", "none", "off", "false", "text", "next"]);
  assert.deepEqual(oku(parola, "type", "autocomplete", "autocapitalize", "autocorrect", "spellcheck", "enterkeyhint"), ["password", "current-password", "none", "off", "false", "go"]);
  for (const alan of form.hepsi((x) => x.etiket === "input")) {
    assert.equal(alan.getAttribute("name"), null, "gönderme durdurulamasa da istekte parola olmaz");
    assert.ok(form.bul((x) => x.etiket === "label" && x.getAttribute("for") === alan.getAttribute("id")).textContent);
  }
  assert.equal(form.getAttribute("method"), "post", "hiçbir koşulda adrese yazılmaz");
  assert.equal(form.getAttribute("action"), null);
  assert.equal(form.bul((x) => x.getAttribute("role") === "alert").getAttribute("id"), parola.getAttribute("aria-describedby"));
  assert.equal(form.bul((x) => x.getAttribute("type") === "submit").textContent, "Bağlan");
  assert.match(o.sayfa().textContent, /^Ofis Mac’i/);
  assert.equal(document.activeElement, ad);
  o.kapak.kapandi();
});

test("hatırla anahtarı: sistem anahtarı, açık gelir, parolanın nereye gideceğini söyler; konumu hatırlanır", async (t) => {
  const o = await ac(t, HATIRLA);
  const anahtar = o.anahtar();
  assert.deepEqual([anahtar.getAttribute("type"), anahtar.getAttribute("switch"), anahtar.checked], ["checkbox", "", true]);
  const satir = o.sayfa().bul((x) => x.etiket === "label" && x.getAttribute("for") === anahtar.getAttribute("id"));
  assert.equal(satir.textContent, "Bu Mac’te hatırla");
  assert.ok(satir.hepsi(() => true).includes(anahtar), "bütün satır anahtarın etiketidir");
  const notu = () => o.sayfa().bul((x) => x.getAttribute("id") === anahtar.getAttribute("aria-describedby")).textContent;
  assert.match(notu(), /^Parolan Mac’inin Anahtar Zinciri’nde saklanır, telefonda tutulmaz\./);
  anahtar.checked = false; anahtar.olay("change");
  assert.equal(notu(), "Parolan saklanmaz, her bağlanışta sorulur.");

  o.gir("ornek", "yanlis-parola"); await tik();
  o.ws().ac();
  assert.equal(o.ileti().hatirla, false);
  assert.equal(o.depo.tercihOku(MAC, "ekranHatirla"), false);
  // Yanlış parola yüzünden yeniden sorulurken kullanıcının seçtiği konum geri dönmez.
  o.ws().kapan(4461);
  assert.equal(o.anahtar().checked, false);
  o.kapak.kapandi(); await o.ilerle(1000);
  await o.kapakAc();
  assert.equal(o.anahtar().checked, false, "kapalı bırakan bir sonraki sefer de kapalı bulur");
  o.kapak.kapandi();
});

test("eksik alanla gönderilmez; görünür bırakılan parola gönderirken gizlenir; bekleme uzarsa söylenir", async (t) => {
  const o = await ac(t, HATIRLA);
  const [ad, parola] = o.sayfa().hepsi((x) => x.etiket === "input");
  o.gir("  ", "p"); assert.equal(document.activeElement, ad);
  o.gir("ornek", ""); assert.equal(document.activeElement, parola);
  await tik();
  assert.equal(SahteWs.acilan.length, 0);
  o.sayfa().sinifla("giris-goz").olay("click");
  assert.equal(parola.getAttribute("type"), "text");
  o.gir(" ornek ", PAROLA); await tik();
  assert.equal(parola.getAttribute("type"), "password");
  const dugme = o.sayfa().bul((x) => x.getAttribute("type") === "submit");
  assert.deepEqual([dugme.textContent, dugme.getAttribute("aria-busy")], ["Bağlanıyor…", "true"]);
  assert.deepEqual(o.ws().gonderilen, [], "bağlantı açılmadan ileti yollanmaz");
  o.ws().ac();
  // Giriş bilgisi bağlantının ilk ve tek metin iletisidir; parola baytların base64'üdür.
  assert.deepEqual(o.ws().gonderilen.map((i) => JSON.parse(i)), [{ tip: "giris", kullanici: "ornek", parola: Buffer.from(PAROLA).toString("base64"), hatirla: true }]);
  await o.ilerle(5000);
  assert.match(o.sayfa().textContent, /Mac’inden yanıt bekleniyor…/);
  assert.equal(SahteWs.acilan.length, 1);
  o.kapak.kapandi();
});

test("yanlış parola: neden yazar, alan temizlenir; kopma sayılmaz, yeni deneme yeni bilet alır", async (t) => {
  const o = await ac(t);
  o.gir("ornek", "yanlis-parola"); await tik();
  o.ws().ac();
  assert.deepEqual([o.ileti().kullanici, o.ileti().parola], ["ornek", Buffer.from("yanlis-parola").toString("base64")]);
  o.ws().kapan(4461); await o.ilerle(60_000);
  const [ad, parola] = o.sayfa().hepsi((x) => x.etiket === "input");
  assert.deepEqual([ad.value, parola.value, parola.getAttribute("aria-invalid"), document.activeElement], ["ornek", "", "true", parola]);
  assert.match(o.sayfa().sinifla("giris-hatasi").textContent, /^Kullanıcı adı ya da parola yanlış\./);
  assert.deepEqual([o.sorulan, SahteWs.acilan.length, o.kapak.oge.dataset.hal], [0, 1, "baglaniyor"], "kendiliğinden yeniden denenmez");
  o.gir(null, PAROLA); await tik();
  assert.equal(o.bilet, 3);
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  assert.equal(o.ileti().parola, Buffer.from(PAROLA).toString("base64"));
  assert.deepEqual([o.sayfa(), o.kapak.oge.dataset.hal], [null, "bagli"]);
  o.kapak.kapandi();
});

test("Mac'te kayıt varsa sayfa hiç açılmaz: telefon parolayı bilmeden bağlanır", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  assert.deepEqual([o.sayfa(), SahteWs.acilan.length], [null, 1]);
  o.ws().ac();
  assert.deepEqual(o.ws().gonderilen, ['{"tip":"giris","kayitli":true}']);
  SahteRfb.son.baglan(); await o.ilerle(800);
  assert.deepEqual([o.sayfa(), o.kapak.oge.dataset.hal], [null, "bagli"]);
  // Kopunca da sormadan döner.
  o.ws().kapan(1006); await tik(); await o.ilerle(0);
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  assert.deepEqual([o.sayfa(), SahteWs.acilan.length, o.ws().gonderilen], [null, 2, ['{"tip":"giris","kayitli":true}']]);
  o.kapak.kapandi();
});

test("kayıtlı parola geçmezse sayfa nedeniyle açılır; kayıt alınamazsa nedensiz açılır", async (t) => {
  for (const [kod, hata] of [[4462, /^Mac’inde kayıtlı parola artık geçmiyor\. Yeni parolanı yaz\.$/], [4460, /^$/]]) {
    const o = await ac(t, { ...HATIRLA, giris: "kayitli" });
    o.ws().ac();
    o.girisKipi = "sor";   // servis kaydı sildi; sıradaki bilet "sor" der
    o.ws().kapan(kod); await o.ilerle(60_000);
    assert.match(o.sayfa().sinifla("giris-hatasi").textContent, hata, String(kod));
    assert.deepEqual([o.sorulan, SahteWs.acilan.length, o.kapak.oge.dataset.hal], [0, 1, "baglaniyor"], "kopma sayılmaz, kendiliğinden denenmez");
    assert.equal(o.kapak.oge.sinifla("kapak-ileti").textContent, "", "kapakta kopma iletisi yazmaz");
    o.gir("ornek", PAROLA); await tik();
    o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
    assert.deepEqual([o.ileti().kayitli, o.ileti().hatirla, o.sayfa(), o.kapak.oge.dataset.hal], [undefined, true, null, "bagli"]);
    o.kapak.kapandi(); await o.ilerle(1000);
  }
});

test("parola yazılmaz: saklama, adres, konsol ve belgede iz kalmaz; noVNC'ye hiç verilmez", async (t) => {
  const o = await ac(t, HATIRLA);
  o.gir("ornek", "ilk-yanlis-Parola"); await tik();
  o.ws().ac(); o.ws().kapan(4461); await tik();
  o.gir("ornek", PAROLA); await tik();
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  // Mac sakladı: telefon parolayı bıraktı, kopunca kayıtlı girişi ister.
  o.girisKipi = "kayitli";
  o.ws().kapan(1006); await tik(); await o.ilerle(0);
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  assert.deepEqual(o.ws().gonderilen, ['{"tip":"giris","kayitli":true}'], "hatırlanan parola telefondan ikinci kez gitmez");
  o.kapak.kapandi(); await o.ilerle(1000);

  const gizli = /gizli|yanlis|parola 7/i;
  assert.ok(o.yazilan.length >= 2);
  for (const y of o.yazilan) assert.doesNotMatch(y, gizli, "saklamaya yazılan hiçbir değerde");
  assert.equal(o.depo.tercihOku(MAC, "ekranKullanici"), "ornek", "ad hatırlanır");
  for (const ws of SahteWs.acilan) assert.doesNotMatch(decodeURIComponent(ws.adres), gizli);
  assert.deepEqual(o.konsol.filter((s) => gizli.test(s)), []);
  assert.doesNotMatch(metinleri(document.body) + metinleri(document.documentElement) + metinleri(o.kapak.oge), gizli);
  for (const r of SahteRfb.hepsi) assert.deepEqual(Object.keys(r).filter((ad) => /bilgi|credential|parola|password/i.test(ad)), [], "noVNC giriş bilgisi almaz");
  // Parola yalnızca giriş iletisinde, kullanıcının gönderdiği bağlantılarda geçer.
  const b64 = Buffer.from(PAROLA).toString("base64");
  assert.deepEqual(SahteWs.acilan.map((ws) => ws.gonderilen.filter((i) => i.includes(b64)).length), [0, 1, 0]);
});

test("Mac parolayı saklayamadıysa (sıradaki bilet yine sor der) sayfa yeniden sorar; telefon elindekini denemez", async (t) => {
  const o = await ac(t, HATIRLA);
  await o.baglan();
  o.ws().kapan(1006); await tik(); await o.ilerle(1000);
  assert.equal(SahteWs.acilan.length, 1, "bırakılan parola yeniden yollanamaz");
  assert.deepEqual(o.sayfa().hepsi((x) => x.etiket === "input").slice(0, 2).map((x) => x.value), ["ornek", ""]);
  o.kapak.kapandi();
});

test("giriş ve klavye kodunda kalıcı saklama, çerez, adres ve konsol kullanılmaz; noVNC'ye giriş bilgisi verilmez", () => {
  const oku = (d) => readFileSync(new URL(`../web/js/${d}`, import.meta.url), "utf8");
  for (const d of ["cekirdek/ekran-girisi.js", "cekirdek/uzak-tuslar.js", "ekran/giris-sayfasi.js", "ekran/baglanti.js", "ekran/girdi.js", "ekran/klavye.js", "ekran/tus-satiri.js", "ekranlar/ekran.js"]) {
    assert.doesNotMatch(oku(d), /localStorage|sessionStorage|indexedDB|caches|cookie|console\.|history\.|location\.|fetch\(|navigator\.clipboard/, d);
    assert.doesNotMatch(oku(d), /sendCredentials|credentialsrequired|rfbCredentials/, d);
  }
});

test("hatırla kapalıyken: kopunca parola sorulmaz ve son kare kalır; kapak kapanıp açılınca ad dolu, parola yeniden sorulur", async (t) => {
  const o = await ac(t);
  await o.baglan();
  assert.equal(o.ileti().hatirla, false);
  const ilk = SahteRfb.son;
  ilk.ws.kapan(1006);
  const sonKare = o.kapak.oge.sinifla("uzak-son-kare");
  assert.deepEqual([sonKare.cizilen[0], sonKare.width, sonKare.height, sonKare.hidden], [ilk.tuval, 2048, 1280, false]);
  assert.deepEqual([ilk.tuval.width, ilk.tuval.height], [0, 0], "eski tuvalin belleği bırakılır");
  await tik(); await o.ilerle(0);
  assert.deepEqual([SahteWs.acilan.length, o.sorulan, o.kapak.oge.dataset.hal], [2, 1, "yeniden"]);
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  assert.deepEqual([o.sayfa(), o.kapak.oge.dataset.hal, o.ileti().parola], [null, "bagli", Buffer.from(PAROLA).toString("base64")]);

  o.kapak.kapandi(); await o.ilerle(1000);
  assert.equal(SahteRfb.son.kapatildi, 1);
  await o.kapakAc();
  assert.equal(SahteWs.acilan.length, 2, "kapanan kapağın parolası yoktur; yeniden sorulur");
  assert.deepEqual(o.sayfa().hepsi((x) => x.etiket === "input").slice(0, 2).map((x) => x.value), ["ornek", ""]);
  assert.equal(document.activeElement.getAttribute("type"), "password");
  o.kapak.kapandi();
});

test("4403, 4429, 4503 ve 4463 nedenini yazar, kendiliğinden bağlanmaz", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  for (const [kod, baslik] of [[4403, /^Bağlantı Mac’inden kesildi/], [4429, /^Bağlantı başka yerde açıldı/], [4503, /^Ekran Paylaşma kapalı.*Paylaşma’dan aç/], [4463, /^Giriş yapılamadı.*şu an kabul etmiyor/]]) {
    const once = SahteWs.acilan.length;
    o.ws().kapan(kod); await tik(); await o.ilerle(120_000);
    assert.equal(SahteWs.acilan.length, once, `${kod}: kendiliğinden bağlanılmaz`);
    const ileti = o.kapak.oge.sinifla("kapak-ileti");
    assert.match(ileti.textContent, baslik);
    ileti.sinifla("dugme").olay("click"); await tik();
    o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
    assert.equal(o.kapak.oge.dataset.hal, "bagli");
  }
  o.kapak.kapandi();
});

test("telefonun izni kalkınca parola unutulur; nedeni yazar ve durur", async (t) => {
  const o = await ac(t);
  await o.baglan();
  o.kimlik = null;
  o.ws().kapan(4401); await tik(); await o.ilerle(60_000);
  assert.match(o.kapak.oge.sinifla("kapak-ileti").textContent, /^İzin verilmiyor/);
  assert.equal(SahteWs.acilan.length, 1);
  o.bekci.yenidenDene(); await tik();
  assert.equal(SahteWs.acilan.length, 1, "bellekteki parola gitmiştir; bağlanılmaz, sorulur");
  assert.ok(o.sayfa());
  o.kapak.kapandi();
});

test("giriş sayfasını kapatan kapağı da kapatır; kapak kapanınca sayfa bir kez kapanır", async (t) => {
  const o = await ac(t);
  o.sayfa().bul((x) => x.getAttribute("aria-label") === "Kapat").olay("click");
  assert.equal(o.kapatilan, 1);
  await o.ilerle(1000);
  assert.equal(o.sayfa(), null);

  await o.kapakAc();
  o.kapak.kapandi(); await o.ilerle(1000);
  assert.deepEqual([o.kapatilan, o.sayfa()], [1, null], "geri ikinci kez gidilmez");
});

test("perdeye değen parmak yazılmış parolayı götürmez; kapağın sayfası koyudur", async (t) => {
  const o = await ac(t);
  o.kapak.kapandi(); await o.ilerle(1000);
  const liste = new Oge("div");
  liste.dataset.zemin = "manzara";
  document.querySelectorAll = (s) => (s === ".ekran" ? [liste, o.kapak.oge] : []);
  t.after(() => { document.querySelectorAll = () => []; });
  await o.kapakAc();
  const katman = document.body.sinifla("katman");
  assert.ok(katman.classList.contains("koyu-alan"));
  assert.deepEqual(katman.hepsi((x) => x.classList.contains("kenar-seridi")).map((x) => x.dataset.zemin), ["kapak", "kapak"]);
  o.sayfa().hepsi((x) => x.etiket === "input")[1].value = "yarım";
  katman.sinifla("perde").olay("click");
  assert.equal(o.kapatilan, 0);
  o.sayfa().hepsi((x) => x.etiket === "input")[1].value = "";
  katman.sinifla("perde").olay("click");
  assert.equal(o.kapatilan, 1);
});

test("açılmayan ya da girişe yanıt alamayan bağlantı ölü sayılır", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  await o.ilerle(20_000); await o.ilerle(0);
  assert.deepEqual([o.sorulan, SahteWs.acilan.length], [1, 2], "20 sn'de açılmayan bağlantı");
  // Açıldıktan sonra servisin giriş için beklediği süre tanınır.
  o.ws().ac();
  await o.ilerle(49_000);
  assert.equal(SahteWs.acilan.length, 2);
  await o.ilerle(1000); await o.ilerle(1000);
  assert.deepEqual([o.sorulan, SahteWs.acilan.length], [2, 3]);
  o.ws().ac(); SahteRfb.son.baglan(); await tik();
  assert.equal(o.kapak.oge.dataset.hal, "bagli");
  await o.ilerle(120_000);
  assert.equal(SahteWs.acilan.length, 3, "bağlanınca süre tutulmaz");
  // noVNC gelen veriyi çözemezse (WebSocket açık) durur, durmadan yeniden denemez.
  SahteRfb.son.bitti(); await tik(); await o.ilerle(60_000);
  assert.deepEqual([o.kapak.oge.dataset.hal, SahteWs.acilan.length], ["koptu", 3]);
  o.kapak.kapandi();
});

test("noVNC kurulamazsa kanal kapatılır, giriş iletisi yollanmaz ve neden yazılır", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  o.kapak.kapandi();
  novnc.RFB = class { constructor() { throw new Error("tuval yok"); } };
  await o.kapakAc();
  assert.equal(o.ws().kapatildi, 1);
  assert.equal(o.kapak.oge.dataset.hal, "koptu");
  assert.match(o.kapak.oge.sinifla("kapak-ileti").textContent, /^Bağlantı açılamadı/);
});

test("Parolayı Unut: yalnızca Mac'te kayıt varken çıkar, Mac'teki kaydı sildirir; açık bağlantı sürer", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(800);
  // Açılan her menü belgede kalır; yalnızca sonuncusuna bakılır.
  const sonMenu = (kapak) => { kapak.sinifla("hap").olay("click"); return kapak.hepsi((x) => x.classList.contains("menu")).at(-1).hepsi((x) => x.classList.contains("menu-satir")); };
  const unut = () => sonMenu(o.kapak.oge).find((d) => d.textContent === "Parolayı Unut");
  o.unutHatasi = { mesaj: "Mac’ine ulaşılamadı. Yeniden dene." };
  unut().olay("click"); await tik();
  // Bildirim, dokunulan menü belgeden kalkmadan gösterilmez; onunla birlikte kaybolurdu.
  assert.deepEqual([o.unutulan, document.body.sinifla("bildirim")], [1, null]);
  await o.ilerle(250);
  assert.equal(document.body.sinifla("bildirim").textContent, "Mac’ine ulaşılamadı. Yeniden dene.");
  o.unutHatasi = null;
  unut().olay("click"); await tik(); await o.ilerle(250);
  assert.equal(o.unutulan, 2, "silinemeyen kayıt için seçenek yerinde kalır");
  assert.equal(document.body.hepsi((x) => x.classList.contains("bildirim")).at(-1).textContent, "Mac’indeki kayıtlı parola silindi");
  assert.equal(unut(), undefined, "kayıt kalmayınca seçenek de kalmaz");
  assert.deepEqual([o.kapak.oge.dataset.hal, SahteWs.acilan.length, SahteRfb.son.kapatildi], ["bagli", 1, 0]);
  o.kapak.kapandi(); await o.ilerle(3000);

  // Hatırla açıkken formdan giren de unutturabilir; kapalıyken giren için seçenek yoktur.
  for (const [secenek, beklenen] of [[HATIRLA, true], [{}, false]]) {
    const p = await ac(t, secenek);
    await p.baglan();
    assert.equal(sonMenu(p.kapak.oge).some((d) => d.textContent === "Parolayı Unut"), beklenen);
    p.kapak.kapandi(); await p.ilerle(3000);
  }
});

test("görüntü sığar, Gerçek Boyut son dokunulan yeri açar; hap menüsünün komutları", async (t) => {
  const o = await ac(t);
  await o.baglan();
  const yuzey = o.kapak.oge.sinifla("uzak-yuzey");
  assert.equal(yuzey.ozellikler.get("width"), "393px");
  assert.equal(SahteRfb.son.scaleViewport, true);
  const menu = () => { o.kapak.oge.sinifla("hap").olay("click"); return o.kapak.oge.hepsi((x) => x.classList.contains("menu-satir")).slice(-3); };
  let satirlar = menu();
  assert.deepEqual(satirlar.map((s) => [s.textContent, s.getAttribute("aria-checked")]), [["Sığdır", "true"], ["Gerçek Boyut", "false"], ["Bağlantıyı Kes", null]]);
  // İmleç sağ üst köşeye götürülür.
  o.parmak([[50, 400]]); o.parmak([[70, 400]], "touchmove"); o.parmak([[300, 300]], "touchmove"); o.parmak([]);
  satirlar[1].olay("click"); await o.ilerle(300);
  assert.equal(parseFloat(yuzey.ozellikler.get("width")).toFixed(2), "853.33", "bir uzak piksel, telefonun bir pikseli");
  assert.equal(parseFloat(yuzey.ozellikler.get("transform").slice("translate(".length)).toFixed(2), (393 - 2560 / 3).toFixed(2), "imleç sağ kenardaydı");
  // Uzaktaki çözünürlük değişince yeniden sığdırılır.
  Object.assign(SahteRfb.son.tuval, { width: 1920, height: 1080 }); gozculereHaberVer();
  assert.equal(yuzey.ozellikler.get("width"), "393px");
  satirlar = menu();
  assert.equal(satirlar[0].getAttribute("aria-checked"), "true");
  satirlar[2].olay("click");
  assert.equal(o.kapatilan, 1);
});

function hapMenusu(o) {
  o.kapak.oge.sinifla("hap").olay("click");
  const katman = o.kapak.oge.hepsi((x) => x.classList.contains("katman")).at(-1);
  return { satirlar: katman.hepsi((x) => x.classList.contains("menu-satir")), bolumler: katman.hepsi((x) => x.classList.contains("menu-bolum")).map((b) => b.children.length) };
}

test("hap menüsü: Terminal, Dosyalar, Pano sırayla; alt ekran kapağı kapatmadan, bağlantıyı kesmeden açılır", async (t) => {
  const o = await ac(t, { ozellikler: { ekran: true, terminal: true, dosya: true, pano: true } });
  await o.baglan();
  let m = hapMenusu(o);
  assert.deepEqual(m.satirlar.map((s) => s.textContent), ["Terminal", "Dosyalar", "Pano", "Sığdır", "Gerçek Boyut", "Bağlantıyı Kes"]);
  assert.deepEqual(m.bolumler, [3, 2, 1]);
  m.satirlar[1].olay("click");
  m = hapMenusu(o);
  m.satirlar[2].olay("click");
  assert.deepEqual([o.altEkranlar, o.gecilen, o.kapatilan, SahteRfb.son.kapatildi], [["dosya", "pano"], [], 0, 0]);
  assert.equal(o.kapak.oge.dataset.hal, "bagli");
});

for (const [ad, ozellikler, satirlar, bolumler] of [
  ["yalnızca Pano", { ekran: true, pano: true }, ["Pano", "Sığdır", "Gerçek Boyut", "Bağlantıyı Kes"], [1, 2, 1]],
  ["yalnızca Dosyalar", { ekran: true, dosya: true, pano: false }, ["Dosyalar", "Sığdır", "Gerçek Boyut", "Bağlantıyı Kes"], [1, 2, 1]],
  ["hiçbiri: boş bölüm çizilmez", { ekran: true, dosya: false, pano: false }, ["Sığdır", "Gerçek Boyut", "Bağlantıyı Kes"], [2, 1]],
]) {
  test(`hap menüsü: Mac'in sunmadığı özellik çıkmaz (${ad})`, async (t) => {
    const o = await ac(t, { ozellikler });
    await o.baglan();
    const m = hapMenusu(o);
    assert.deepEqual([m.satirlar.map((s) => s.textContent), m.bolumler], [satirlar, bolumler]);
  });
}

test("büyük ekran küçültülmüş istenir; aradaki asıl boy görünmez, yeniden bağlanınca yakınlaştırma ve son kare durur", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  const en = () => o.kapak.oge.sinifla("uzak-yuzey").ozellikler.get("width");
  const sonKare = o.kapak.oge.sinifla("uzak-son-kare");
  o.ws().ac();
  SahteRfb.son.tanis(5120, 2880);
  assert.deepEqual(o.ws().gonderilen.slice(1).map((v) => v[0]), [0, 2, 8, 3]);
  assert.equal(en(), undefined, "asıl boydaki boş tuval yerleştirilmez");
  SahteRfb.son.boyGeldi(2560, 1440);
  assert.equal(en(), "393px");

  hapMenusu(o).satirlar.find((s) => s.textContent === "Gerçek Boyut").olay("click"); await o.ilerle(300);
  const yakin = en();
  assert.equal(parseFloat(yakin).toFixed(2), (5120 / 3).toFixed(2), "asıl ekranın bir pikseli telefonun bir pikselidir");
  o.ws().kapan(1006); await tik(); await o.ilerle(0);
  assert.equal(SahteWs.acilan.length, 2);
  o.ws().ac();
  SahteRfb.son.tanis(5120, 2880);
  assert.deepEqual([en(), sonKare.hidden], [yakin, false]);
  SahteRfb.son.boyGeldi(2560, 1440);
  assert.deepEqual([en(), sonKare.hidden], [yakin, false]);
});

test("Mac küçültmüyorsa ve bilgisayarda görüntü asıl boyuyla gelir", async (t) => {
  const o = await ac(t, { giris: "kayitli" });
  o.ws().ac();
  SahteRfb.son.tanis(5120, 2880);
  SahteRfb.son.kareIste();
  assert.equal(o.kapak.oge.sinifla("uzak-yuzey").ozellikler.get("width"), "393px");

  kure("matchMedia", () => ({ matches: true, addEventListener() {} }));
  t.after(() => { delete globalThis.matchMedia; });
  const b = await ac(t, { giris: "kayitli" });
  b.ws().ac();
  SahteRfb.son.tanis(5120, 2880);
  assert.deepEqual(b.ws().gonderilen.slice(1).map((v) => v[0]), [0, 2, 3]);
});

test("uzaktaki boy değişince imleç ekranda aynı yerde kalır", async (t) => {
  const o = await ac(t);
  await o.baglan();
  Object.assign(SahteRfb.son.tuval, { width: 1280, height: 800 }); gozculereHaberVer();
  o.parmak([[50, 700]]); o.gec(40); o.parmak([]);
  const { clientX, clientY } = SahteRfb.son.fare[0], olcek = 393 / 1280;
  assert.deepEqual([clientX / olcek, clientY / olcek].map(Math.floor), [640, 400]);
});

test("görüntü katmanı: kaydırma ve yakınlaştırma kısıtlanır, telefon dönünce korunur; noVNC'ye yalnızca boy değişince söylenir", () => {
  const kap = new Oge("div");
  const g = goruntuKur(kap);
  assert.equal(g.uzakNokta(10, 10), null);
  g.tasi({ olcek: 1, x: 0, y: 0 });
  const tuval = new Oge("canvas");
  Object.assign(tuval, { width: 2560, height: 1600 });
  g.hedef.append(tuval);
  let haber = 0;
  g.takip(() => { haber += 1; });
  gozculereHaberVer();
  assert.equal(g.tuval, tuval);
  const ilk = haber;
  g.tasi({ olcek: 0.5, x: -100, y: -50 });
  assert.deepEqual([g.yer, g.kip, haber], [{ olcek: 0.5, x: -100, y: 52 }, "serbest", ilk + 1]);
  g.tasi({ olcek: 0.5, x: 500, y: 0 });
  assert.deepEqual([g.yer.x, haber], [0, ilk + 1]);
  assert.deepEqual(g.uzakNokta(50, 102), { x: 100, y: 100 });
  g.yerlestir();
  assert.equal(g.yer.olcek, 0.5, "kullanıcının ölçeği ekran dönünce bozulmaz");
  g.kipSec("sigdir");
  assert.equal(g.yer.x, 0); assert.ok(g.yer.olcek < 0.2);
  g.kareSakla();
  assert.equal(g.tuval, null);
  g.kapat();
});

const fareIzi = (rfb) => rfb.fare.map((o) => [o.type, o.buttons, o.clientX, o.clientY].join(" "));

test("dokunuş noVNC'nin tuvaline kesirli noktayla gider ve ekranı örten yakalama öğesini açtırmaz", async (t) => {
  const o = await ac(t);
  await o.baglan();
  o.parmak([[50, 700]]); o.gec(40); o.parmak([]);
  const olcek = 393 / 2560, x = 1280.5 * olcek, y = 800.5 * olcek;
  assert.deepEqual(fareIzi(SahteRfb.son), [`mousemove 0 ${x} ${y}`, `mousedown 1 ${x} ${y}`, `mouseup 0 ${x} ${y}`]);
  assert.equal(SahteRfb.son.yakalama, "function");
  assert.equal(SahteRfb.son.tuval.setCapture, undefined, "tuvalde iz kalmaz: gerçek fare eskisi gibi çalışır");

  SahteRfb.son.fare = [];
  o.parmak([[100, 700], [160, 700]]); o.parmak([[100, 690], [160, 690]], "touchmove"); o.parmak([[100, 660], [160, 660]], "touchmove");
  assert.deepEqual(SahteRfb.son.fare.map((e) => [e.type, e.deltaY, e.deltaX]), [["wheel", 50, 0]]);
  o.parmak([], "touchcancel");

  // Basılıyken kapanan kapak ve kopan bağlantı hata vermez, düğme bırakılır.
  SahteRfb.son.fare = [];
  o.parmak([[50, 700]]); o.gec(450);
  o.kapak.kapandi();
  assert.deepEqual(SahteRfb.son.fare.map((e) => e.type), ["mousemove", "mousedown"], "bağlantı önce kapanır");
});

test("kip ve hareket sayfası: seçim o Mac'te hatırlanır, anlatım bütün Mac'lerde bir kez çıkar", async (t) => {
  const o = await ac(t, { tercihler: {} });
  await o.baglan(); await o.ilerle(1000);
  assert.match(o.sayfa().textContent, /^Hareketler.*Dokun.*İki parmak.*Basılı tut/);
  o.sayfa().bul((x) => x.classList.contains("dugme-birincil")).olay("click"); await o.ilerle(1000);
  const kipler = () => o.kapak.oge.hepsi((x) => x.getAttribute("role") === "radio").map((x) => [x.getAttribute("aria-label"), x.getAttribute("aria-checked")]);
  assert.deepEqual(kipler(), [["Doğrudan", "false"], ["İzleme dörtgeni", "true"]]);
  assert.equal(o.kapak.oge.sinifla("uzak-imlec-kabi").hidden, false);
  o.kapak.oge.bul((x) => x.getAttribute("aria-label") === "Doğrudan").olay("click");
  assert.equal(document.body.sinifla("bildirim").textContent, "Doğrudan: dokunduğun yere tıklar");
  assert.equal(o.kapak.oge.sinifla("uzak-imlec-kabi").hidden, true);
  o.kapak.kapandi(); await o.ilerle(1000);

  o.depo.macYaz("ev-mac.tail1234.ts.net", { ad: "Ev" });
  await o.kapakAc();
  await o.baglan(); await o.ilerle(1000);
  assert.equal(o.sayfa(), null, "ikinci kez anlatılmaz");
  assert.deepEqual(kipler(), [["Doğrudan", "true"], ["İzleme dörtgeni", "false"]]);
  assert.ok(o.depo.tercihVarMi("hareketlerGoruldu"));
  assert.equal(o.depo.tercihOku("ev-mac.tail1234.ts.net", "ekranKipi"), null);
  o.kapak.kapandi();
});

test("araçlar dokunulduktan 4 sn sonra küçülür; dokununca, kopunca ve karşıtlık isteyende açık durur", async (t) => {
  const o = await ac(t);
  await o.baglan();
  const kucuk = () => o.kapak.oge.classList.contains("araclar-kucuk");
  await o.ilerle(60_000);
  assert.equal(kucuk(), false, "ekrana dokunulmadan küçülmez");
  o.parmak([[50, 700]]); o.gec(2000); o.parmak([]); o.parmak([[50, 700]]); o.gec(1900); o.parmak([]);
  assert.equal(kucuk(), false);
  o.gec(100);
  assert.equal(kucuk(), true, "süre ilk dokunuştan sayılır");
  const topu = o.kapak.oge.sinifla("arac-topu");
  topu.olay("click");
  assert.equal(kucuk(), false);

  o.parmak([[50, 700]]); o.gec(4000); o.parmak([]);
  assert.equal(kucuk(), true);
  SahteRfb.son.ws.kapan(4403); await tik();
  assert.equal(kucuk(), false, "nedeni söyleyen hap görünür");
  o.kapak.oge.sinifla("kapak-ileti").sinifla("dugme").olay("click"); await tik();
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(0);
  kure("matchMedia", (s) => ({ matches: /contrast/.test(s) }));
  t.after(() => kure("matchMedia", undefined));
  o.parmak([[50, 700]]); o.gec(5000); o.parmak([]);
  assert.equal(kucuk(), false);
  o.kapak.kapandi();
});

test("küçük düğme en yakın köşeye oturur ve orada hatırlanır; sürüklemek açmaz", async (t) => {
  const o = await ac(t);
  await o.baglan();
  o.parmak([[50, 700]]); o.gec(4000); o.parmak([]);
  const topu = o.kapak.oge.sinifla("arac-topu");
  topu.setPointerCapture = () => {};
  assert.equal(topu.dataset.kose, "sag-alt");
  topu.olay("pointerdown", { isPrimary: true, clientX: 360, clientY: 800 });
  topu.olay("pointermove", { clientX: 200, clientY: 300 }); topu.olay("pointermove", { clientX: 60, clientY: 90 });
  topu.getBoundingClientRect = () => ({ left: 38, top: 70, width: 44, height: 44 });
  topu.olay("pointerup"); topu.olay("click");
  assert.deepEqual([topu.dataset.kose, o.depo.tercihOku(MAC, "ekranKosesi")], ["sol-ust", "sol-ust"]);
  assert.ok(o.kapak.oge.classList.contains("araclar-kucuk"));
  topu.olay("pointerdown", { isPrimary: true, clientX: 40, clientY: 80 }); topu.olay("pointermove", { clientX: 43, clientY: 82 }); topu.olay("pointerup"); topu.olay("click");
  assert.equal(o.kapak.oge.classList.contains("araclar-kucuk"), false, "titreyen dokunuş yine dokunuştur");
  o.kapak.kapandi();
});

test("tuş arayüzü: bağlıyken noVNC'ye gider, bağlantı yokken düşer", () => {
  const g = girdiKur({ goruntu: { tuval: null, yer: null } });
  g.tus(0xff0d); g.fare({ x: 1, y: 1 }, 1);
  const rfb = { sendKey: (...a) => { rfb.gelen = a; } };
  g.bagla(rfb); g.tus(0x63, "KeyC", true);
  assert.deepEqual(rfb.gelen, [0x63, "KeyC", true]);
  g.birak(); rfb.gelen = null; g.tus(0x63);
  assert.equal(rfb.gelen, null);
});

const TUS_ALANI = (o) => o.kapak.oge.sinifla("uzak-klavye-alani");
// Değiştiricinin etiketi hâlini de söyler: "Command, kilitli".
const arac = (o, etiket) => o.kapak.oge.bul((x) => [etiket, `${etiket}, bir kez`, `${etiket}, kilitli`].includes(x.getAttribute("aria-label")));
const dokunTus = (o, etiket) => { const t = arac(o, etiket); t.olay("pointerdown", { clientX: 1, clientY: 1 }); t.olay("pointerup"); t.olay("click"); };

test("klavye düğmesi alana odak verir; yazılan ve tuş satırı Mac'e gider, hiçbir yere yazılmaz", async (t) => {
  const o = await ac(t);
  await o.baglan(); await o.ilerle(1000);
  assert.equal(SahteRfb.son.focusOnClick, false, "tıklamak klavyeyi kapatmaz");
  arac(o, "Klavye").olay("click");
  assert.equal(document.activeElement, TUS_ALANI(o));
  assert.equal(o.kapak.oge.dataset.klavye, "");
  for (const data of ["ş", "7"]) TUS_ALANI(o).olay("beforeinput", { inputType: "insertText", data });
  dokunTus(o, "Escape"); dokunTus(o, "Kopyala, Command C");
  assert.deepEqual(SahteRfb.son.tuslar.map(([kod, , basili]) => [kod, basili]), [
    [0x0100015f, true], [0x0100015f, false], [0x37, true], [0x37, false], [0xff1b, true], [0xff1b, false],
    [0xffe9, true], [0x63, true], [0x63, false], [0xffe9, false],
  ]);
  // Yazmak tuş yollamaktan başka hiçbir iz bırakmaz: saklama, konsol ve belge aynı kalır.
  const izler = () => JSON.stringify([o.yazilan, o.konsol, metinleri(document.body), metinleri(document.documentElement), metinleri(o.kapak.oge)]);
  const once = izler(), giden = SahteRfb.son.tuslar.length;
  for (const data of "Yazdığım Parola#7") TUS_ALANI(o).olay("beforeinput", { inputType: "insertText", data });
  assert.equal(SahteRfb.son.tuslar.length, giden + 2 * 17);
  assert.equal(izler(), once);

  // Dokununca klavye açık kalır, araçlar arkada küçülmez.
  o.parmak([[50, 300]]); o.gec(5000); o.parmak([]);
  assert.equal(document.activeElement, TUS_ALANI(o));
  assert.equal(o.kapak.oge.classList.contains("araclar-kucuk"), false);
  dokunTus(o, "Klavyeyi indir");
  assert.deepEqual([document.activeElement, o.kapak.oge.dataset.klavye], [null, undefined]);
  SahteRfb.son.tuslar = [];
  arac(o, "Uygulama değiştir").olay("click");
  assert.deepEqual(SahteRfb.son.tuslar.map(([kod]) => kod), [0xffe9, 0xff09, 0xff09, 0xffe9]);
  o.kapak.kapandi();
});

test("basılı ⌘ ile tıklanır; kopunca hâli sıfırlanır, dönünce Mac'te bırakılır; durunca klavye iner", async (t) => {
  const o = await ac(t);
  await o.baglan(); await o.ilerle(1000);
  arac(o, "Klavye").olay("click");
  dokunTus(o, "Command");
  assert.match(arac(o, "Command").className, /tus-bir-kez/);
  o.parmak([[50, 300]]); o.gec(40); o.parmak([]);
  assert.deepEqual(SahteRfb.son.tuslar.map(([kod, , b]) => [kod, b]), [[0xffe9, true], [0xffe9, false]]);
  assert.equal(SahteRfb.son.fare.at(-1).type, "mouseup");
  dokunTus(o, "Command"); dokunTus(o, "Command");
  SahteRfb.son.ws.kapan(1006); await tik(); await o.ilerle(0);
  assert.equal(arac(o, "Command").getAttribute("aria-pressed"), "false");
  assert.equal(o.kapak.oge.dataset.klavye, "", "kısa kopmada klavye açık kalır");
  o.ws().ac(); SahteRfb.son.baglan(); await o.ilerle(0);
  assert.deepEqual(SahteRfb.son.tuslar.map(([kod, , b]) => [kod, b]), [[0xffe9, false]]);
  SahteRfb.son.ws.kapan(4403); await tik();
  assert.equal(o.kapak.oge.dataset.klavye, undefined);
  o.kapak.kapandi();
});

test("klavye açıkken görüntü kalan yere sığar; okunmayacak kadar küçülecekse boyu korunur, imleci izler", async (t) => {
  t.after(() => Object.assign(olcu, { en: 393, boy: 852, orta: "0.38", stil: {} }));
  const o = await ac(t);
  await o.baglan(); await o.ilerle(1000);
  const yuzey = o.kapak.oge.sinifla("uzak-yuzey");
  const boy = () => parseFloat(yuzey.ozellikler.get("width")), y = () => parseFloat(yuzey.ozellikler.get("transform").split(",")[1]);
  Object.assign(olcu, { orta: "0", stil: { paddingTop: "63px", paddingBottom: "437px" } });
  arac(o, "Klavye").olay("click");
  assert.deepEqual([boy(), y()], [393, 63], "dikte genişlik aynı, üste dayalı");
  TUS_ALANI(o).blur();

  Object.assign(olcu, { en: 852, boy: 393, orta: "0.5", stil: { paddingTop: "0px" } });
  gozculereHaberVer();
  const kapali = boy();
  Object.assign(olcu, { orta: "0", stil: { paddingTop: "4px", paddingBottom: "288px" } });
  arac(o, "Klavye").olay("click");
  assert.equal(boy(), kapali);
  // İmleç ekranın ortasındadır ve görünür.
  const imlecY = y() + 800.5 * (kapali / 2560);
  assert.ok(imlecY > 4 && imlecY < 105, `${imlecY}`);
  const once = y();
  o.parmak([[400, 50]]); o.parmak([[400, 62]], "touchmove"); o.parmak([[400, 100]], "touchmove"); o.parmak([]);
  assert.ok(y() < once, "imleç inince görüntü yukarı kayar");
  o.kapak.kapandi();
});
