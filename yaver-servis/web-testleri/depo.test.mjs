import { test } from "node:test";
import assert from "node:assert/strict";
import { depoKur, dnsAdiDuzelt } from "../web/js/cekirdek/depo.js";
import { SahteSaklama } from "./sahte-dom.mjs";

const OFIS = "ornek-mac.tail1234.ts.net";
const EV = "ev-mac.tail1234.ts.net";

test("her Mac'in kaydı ayrı ve sürümlü durur; biri silinince öbürüne dokunulmaz", () => {
  const saklama = new SahteSaklama();
  const depo = depoKur(saklama);
  depo.macYaz(OFIS, { ad: "Örnek Mac" });
  depo.macYaz(EV, { ad: "Ev" });

  assert.deepEqual([...saklama.icerik.keys()].sort(), [`yaver.mac.${EV}`, `yaver.mac.${OFIS}`]);
  assert.equal(JSON.parse(saklama.getItem(`yaver.mac.${OFIS}`)).surum, 1);
  assert.deepEqual(depo.macler().map((m) => m.ad), ["Ev", "Örnek Mac"]);

  depo.macSil(OFIS);
  assert.equal(depo.macOku(OFIS), null);
  assert.equal(depo.macOku(EV).ad, "Ev");
});

test("güncelleme verilmeyen alanları korur", () => {
  const depo = depoKur(new SahteSaklama());
  depo.macYaz(OFIS, { ad: "Eski", ozellikler: { ekran: true } });
  depo.macYaz(OFIS, { ad: "Yeni", sonGorulme: 5 });
  const kayit = depo.macOku(OFIS);
  assert.deepEqual([kayit.ad, kayit.sonGorulme, kayit.ozellikler], ["Yeni", 5, { ekran: true }]);
});

test("kod istenen sürümden kalan kayıt durur, içindeki anahtar açılışta telefondan silinir", () => {
  const saklama = new SahteSaklama();
  const eski = { surum: 1, anahtar: "gizli-anahtar", cihazId: "c1", ad: "Örnek Mac", sonGorulme: 5, ozellikler: { ekran: true }, tercihler: { ekranKullanici: "ornek" } };
  saklama.setItem(`yaver.mac.${OFIS}`, JSON.stringify(eski));
  saklama.setItem(`yaver.mac.${EV}`, "{bozuk");
  const depo = depoKur(saklama);
  assert.deepEqual(JSON.parse(saklama.getItem(`yaver.mac.${OFIS}`)), { surum: 1, ad: "Örnek Mac", sonGorulme: 5, ozellikler: { ekran: true }, tercihler: { ekranKullanici: "ornek" } });
  assert.deepEqual([depo.macOku(OFIS).ad, depo.tercihOku(OFIS, "ekranKullanici")], ["Örnek Mac", "ornek"]);
  assert.equal(saklama.getItem(`yaver.mac.${EV}`), "{bozuk", "okunamayan kayıt açılışı durdurmaz");

  let yazim = 0;
  saklama.setItem = () => { yazim += 1; };
  depoKur(saklama);
  assert.equal(yazim, 0, "temiz kayıt yeniden yazılmaz");
});

test("tercih Mac başına hatırlanır; listede olmayan ad ve alan saklamaya hiç ulaşmaz", () => {
  const saklama = new SahteSaklama();
  const depo = depoKur(saklama);
  assert.equal(depo.tercihOku(OFIS, "ekranKullanici"), null);
  depo.tercihYaz(OFIS, "ekranKullanici", "ornek");
  assert.equal(saklama.length, 0, "yanıt vermemiş Mac'e kayıt açılmaz");
  depo.macYaz(OFIS, { ad: "Ofis" });
  depo.macYaz(EV, { ad: "Ev" });
  depo.tercihYaz(OFIS, "ekranKullanici", "ornek");
  depo.macYaz(OFIS, { ad: "Yeni" });
  assert.deepEqual([depo.tercihOku(OFIS, "ekranKullanici"), depo.tercihOku(EV, "ekranKullanici")], ["ornek", null]);

  for (const [ad, deger] of [["ekranParola", "gizli"], ["parola", "gizli"], ["ekranKullanici", ""], ["ekranKullanici", { ad: "ornek" }], ["ekranHatirla", "gizli"], ["ekranHatirla", 1]]) {
    assert.throws(() => depo.tercihYaz(OFIS, ad, deger), TypeError, ad);
  }
  depo.macYaz(OFIS, { parola: "gizli", anahtar: "gizli", tercihler: { ekranKullanici: "ornek", parola: "gizli" } });
  assert.doesNotMatch([...saklama.icerik.values()].join(), /gizli/);
  depo.macSil(OFIS);
  depo.macYaz(OFIS, { ad: "Yeni" });
  assert.equal(depo.tercihOku(OFIS, "ekranKullanici"), null, "unutulan Mac'in tercihi de gider");
});

test("bozuk ya da tanınmayan sürümlü kayıt okunmaz", () => {
  const saklama = new SahteSaklama();
  const depo = depoKur(saklama);
  for (const metin of ["{", "null", "[]", '{"surum":2,"ad":"a"}', "{}"]) {
    saklama.setItem(`yaver.mac.${OFIS}`, metin);
    assert.equal(depo.macOku(OFIS), null, metin);
  }
});

test("Mac'in resmi kaydıyla yaşar: unutulunca silinir, kaydı olmayanınki yazılmaz, bozuğu okunmaz", () => {
  const saklama = new SahteSaklama();
  const depo = depoKur(saklama);
  const [IMZA, RESIM] = ["0123456789abcdef", "data:image/png;base64,iVBORw0KGgo="];
  assert.equal(depo.gorselYaz(OFIS, IMZA, RESIM), false, "kaydı olmayan Mac");
  depo.macYaz(OFIS, { ad: "Ofis" });
  assert.equal(depo.gorselYaz(OFIS, IMZA, RESIM), true);
  assert.deepEqual(depo.gorselOku(OFIS), { imza: IMZA, adres: RESIM });
  assert.deepEqual(depoKur(saklama).gorselOku(OFIS), { imza: IMZA, adres: RESIM }, "yeniden açılınca da durur");
  assert.deepEqual(depo.macler().map((m) => m.dnsAdi), [OFIS], "resim kaydı Mac sayılmaz");

  // Kartın <img>'sine yalnızca gömülü PNG girer.
  for (const adres of ["https://ornek.com/x.png", "data:image/svg+xml;base64,PHN2Zz4=", "data:text/html,x", `${RESIM}" onerror="x`, 7, null]) {
    assert.equal(depo.gorselYaz(OFIS, IMZA, adres), false, String(adres));
    saklama.setItem(`yaver.gorsel.${EV}`, JSON.stringify({ imza: IMZA, adres }));
    assert.equal(depoKur(saklama).gorselOku(EV), null, String(adres));
  }
  assert.equal(depo.gorselYaz(OFIS, "<b>", RESIM), false);

  depo.macSil(OFIS);
  assert.equal(depo.gorselOku(OFIS), null);
  assert.equal(saklama.getItem(`yaver.gorsel.${OFIS}`), null);
});

test("saklama kapalıyken oturum boyunca bellekte tutulur", () => {
  const kapali = { get length() { throw new Error(); }, getItem() { throw new Error(); }, setItem() { throw new Error(); }, removeItem() { throw new Error(); } };
  for (const saklama of [kapali, null]) {
    const depo = depoKur(saklama);
    depo.macYaz(OFIS, { ad: "Ofis" });
    assert.equal(depo.macler().length, 1);
    depo.macSil(OFIS);
    assert.equal(depo.macler().length, 0);
  }
});

test("DNS adı düzeltilir, ad olamayacak metin reddedilir", () => {
  assert.equal(dnsAdiDuzelt("Ornek-Mac.Tail1234.ts.net."), OFIS);
  for (const kotu of ["", null, "a b", "../x", "ad:7443", "-ad"]) assert.equal(dnsAdiDuzelt(kotu), null, String(kotu));
});

test("telefonun seçimleri saklanır; bozuk kayıt boş sayılır, Mac'lerin kayıtlarına karışmaz", () => {
  const saklama = new SahteSaklama();
  const depo = depoKur(saklama);
  assert.equal(depo.ayarOku("terminalYazi"), null);
  depo.ayarYaz("terminalYazi", 15);
  assert.deepEqual([depoKur(saklama).ayarOku("terminalYazi"), depo.macler()], [15, []]);
  for (const [ad, deger] of [["baska", 15], ["terminalYazi", 9], ["terminalYazi", 21], ["terminalYazi", "15"], ["terminalYazi", 12.5]]) assert.throws(() => depo.ayarYaz(ad, deger), TypeError, `${ad}=${deger}`);
  for (const bozuk of ["{", "null", "5", '{"terminalYazi":"15"}', '{"terminalYazi":99}']) { saklama.setItem("yaver.ayar", bozuk); assert.equal(depo.ayarOku("terminalYazi"), null, bozuk); }
});
