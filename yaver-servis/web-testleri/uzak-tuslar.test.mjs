// Telefonda yazılanın uzak Mac'e giden tuşları ve sistem klavyesinin olayları.
import { test } from "node:test";
import assert from "node:assert/strict";
import { belgeKur, Oge } from "./sahte-dom.mjs";
import { ekranOrtamiKur } from "./sahte-rfb.mjs";
import { disKlavyeTusu, harfKodu, uzakTuslarKur } from "../web/js/cekirdek/uzak-tuslar.js";

globalThis.document = belgeKur();
ekranOrtamiKur();
const { uzakKlavyeKur } = await import("../web/js/ekran/klavye.js");

const AD = { 0xffe3: "⌃", 0xffe7: "⌥", 0xffe1: "⇧", 0xffe9: "⌘", 0xff09: "⇥", 0xff0d: "↵", 0xff08: "⌫", 0xff1b: "esc", 0xff51: "←" };
// Giden tuşlar okunur biçimde: "⌘↓ c ⌘↑"; basılıp bırakılan tuş tek yazılır.
function kur() {
  const o = { giden: [], an: 0 };
  o.tuslar = uzakTuslarKur({ tus: (kod, basili) => o.giden.push([kod, basili]), simdi: () => o.an });
  o.al = () => {
    const parcalar = [];
    for (let i = 0; i < o.giden.length; i++) {
      const [kod, basili] = o.giden[i], sonraki = o.giden[i + 1];
      const ad = AD[kod] ?? String.fromCodePoint(kod > 0x01000000 ? kod - 0x01000000 : kod);
      if (basili && sonraki?.[0] === kod && !sonraki[1]) { parcalar.push(ad); i += 1; } else parcalar.push(ad + (basili ? "↓" : "↑"));
    }
    o.giden.length = 0;
    return parcalar.join(" ");
  };
  return o;
}

test("karakterler: Latin-1 kendi kodu, gerisi Unicode; Türkçe harflerin hepsi gider", () => {
  assert.deepEqual([..."aA5@ çöüÇÖÜ"].map(harfKodu), [0x61, 0x41, 0x35, 0x40, 0x20, 0xe7, 0xf6, 0xfc, 0xc7, 0xd6, 0xdc]);
  assert.deepEqual([..."ğıİşĞŞ€₺"].map(harfKodu), [0x0100011f, 0x01000131, 0x01000130, 0x0100015f, 0x0100011e, 0x0100015e, 0x010020ac, 0x010020ba]);
  assert.deepEqual([harfKodu("\n"), harfKodu("\r"), harfKodu("\t")], [0xff0d, 0xff0d, 0xff09]);
  assert.deepEqual([..."“”‘’"].map(harfKodu), [0x22, 0x22, 0x27, 0x27], "akıllı tırnak düzelir");
  for (const kotu of ["🙂", "\x00", "\x7f", "\x9f"]) assert.equal(harfKodu(kotu), null);
  const o = kur();
  o.tuslar.yaz("çğıİöşü 🙂!");
  assert.equal(o.al(), "ç ğ ı İ ö ş ü   !");
});

test("bir kezlik değiştirici Mac'te basılı durur, ilk tuşla gider; kilitli olan kalır", () => {
  const o = kur(), d = o.tuslar.degistiriciler;
  d.dokun("komut");
  assert.equal(o.al(), "⌘↓");
  o.tuslar.yaz("cd");
  assert.equal(o.al(), "c ⌘↑ d");
  d.dokun("komut"); d.dokun("komut"); o.al();
  o.tuslar.bas("tab"); o.tuslar.bas("tab");
  assert.equal(o.al(), "⇥ ⇥", "⌘ bırakılmaz: uygulamalar arasında gezilir");
  d.dokun("komut");
  assert.equal(o.al(), "⌘↑");
  d.dokun("secenek"); d.dokun("ust"); o.al();
  o.tuslar.bas("sol");
  assert.equal(o.al(), "← ⌥↑ ⇧↑");
  d.dokun("ust"); o.al(); o.tuslar.tiklandi();
  assert.equal(o.al(), "⇧↑", "tıklama da harcar");
});

test("⇧ büyük harf yollar (i → İ), ⌘ ve ⌃ harfin tuşunu ister (ı, I, İ → i)", () => {
  const o = kur(), d = o.tuslar.degistiriciler;
  const ile = (ad, metin) => { d.dokun(ad); o.al(); o.tuslar.yaz(metin); return o.al().split(" ")[0]; };
  assert.deepEqual([ile("ust", "i"), ile("ust", "ı"), ile("ust", "ş"), ile("ust", "ß"), ile("ust", "5")], ["İ", "I", "Ş", "ß", "5"]);
  assert.deepEqual([ile("komut", "ı"), ile("komut", "İ"), ile("kontrol", "I"), ile("komut", "Z")], ["i", "i", "i", "z"]);
});

test("hazır kısayol: basılı olmayan değiştirici basılıp bırakılır, basılı olana dokunulmaz", () => {
  const o = kur();
  o.tuslar.kisayol(["komut"], "c");
  assert.equal(o.al(), "⌘↓ c ⌘↑");
  o.tuslar.kisayol(["komut"], "tab"); o.tuslar.kisayol(["komut"], "bosluk");
  assert.equal(o.al(), "⌘↓ ⇥ ⌘↑ ⌘↓   ⌘↑");
  o.tuslar.degistiriciler.dokun("ust"); o.al();
  o.tuslar.kisayol(["ust", "komut"], "Z");
  assert.equal(o.al(), "⌘↓ z ⌘↑ ⇧↑");
  o.tuslar.kisayol(["komut"], "🙂");
  assert.equal(o.al(), "");
});

test("kopunca basılı kalan değiştirici yeni bağlantıda bırakılır, hâli sıfırlanır", () => {
  const o = kur(), d = o.tuslar.degistiriciler;
  d.dokun("komut"); d.dokun("komut"); o.al();
  o.tuslar.koptu(); o.tuslar.koptu();
  assert.deepEqual([o.al(), d.hal("komut")], ["", "kapali"], "giden bağlantı yok");
  o.tuslar.baglandi(); o.tuslar.baglandi();
  assert.equal(o.al(), "⌘↑");
  o.tuslar.yaz("c");
  assert.equal(o.al(), "c");
});

test("dış klavye: özel tuşlar ve ⌘/⌃ kısayolları tuş, gerisi metindir", () => {
  const t = (key, ek = {}) => disKlavyeTusu({ key, ...ek });
  assert.deepEqual(t("ArrowLeft", { altKey: true, shiftKey: true }), { ekler: ["secenek", "ust"], ne: "sol" });
  assert.deepEqual(t("c", { metaKey: true }), { ekler: ["komut"], ne: "c" });
  assert.deepEqual([t("Escape").ne, t("F5").ne, t("Backspace").ne], ["esc", "f5", "sil"]);
  for (const k of [t("a"), t("Å", { altKey: true }), t("Meta", { metaKey: true }), t("Shift", { shiftKey: true }), t("F13"), t("Unidentified")]) assert.equal(k, null);
});

function klavye() {
  document.activeElement = null;
  const o = { ...kur(), haller: [] };
  const kap = new Oge("div");
  o.k = uzakKlavyeKur({ kap, tuslar: o.tuslar, degisti: (acik) => o.haller.push(acik) });
  o.alan = kap.bul((x) => x.etiket === "textarea");
  o.olay = (tur, ek) => {
    let durdu = false;
    o.alan.olay(tur, { ...ek, preventDefault: () => { durdu = true; } });
    return durdu;
  };
  o.k.ac();
  return o;
}

test("sistem klavyesi: iOS'un yardımları kapalı, yazılan alanda birikmez ve hemen gider", () => {
  const o = klavye();
  const oku = (ad) => o.alan.getAttribute(ad);
  assert.deepEqual(["autocapitalize", "autocorrect", "autocomplete", "spellcheck", "writingsuggestions"].map(oku), ["none", "off", "off", "false", "false"]);
  assert.equal(oku("name"), null);
  const dolgu = o.alan.value;
  for (const data of ["ş", "İ", " ", " "]) assert.ok(o.olay("beforeinput", { inputType: "insertText", data }));
  assert.equal(o.al(), "ş İ    ");
  assert.equal(o.alan.value, dolgu);
  assert.ok(o.olay("beforeinput", { inputType: "insertLineBreak" }));
  assert.ok(o.olay("beforeinput", { inputType: "deleteContentBackward" }));
  assert.ok(o.olay("beforeinput", { inputType: "deleteWordBackward" }));
  assert.equal(o.al(), "↵ ⌫ ⌥↓ ⌫ ⌥↑");
  for (const inputType of ["insertReplacementText", "insertFromPaste", "historyUndo"]) assert.ok(o.olay("beforeinput", { inputType, data: "düzeltme" }));
  assert.equal(o.al(), "", "düzeltme ve pano Mac'e gitmez");
});

test("tuş olayı durdurulur, ikinci kez yazılmaz; birleşen harf bir kez gider", () => {
  const o = klavye();
  assert.ok(o.olay("keydown", { key: "Backspace" }));
  assert.ok(o.olay("keydown", { key: "v", metaKey: true }), "telefonun panosu yapıştırılmaz");
  assert.equal(o.olay("keydown", { key: "a" }), false);
  assert.equal(o.olay("keydown", { key: "Enter", isComposing: true }), false);
  assert.equal(o.al(), "⌫ ⌘↓ v ⌘↑");

  assert.equal(o.olay("beforeinput", { inputType: "insertCompositionText", data: "´", isComposing: true }), false);
  o.alan.value += "é";
  o.olay("input", { isComposing: true });
  assert.equal(o.al(), "");
  o.olay("input", {}); o.olay("compositionend", { data: "é" });
  assert.equal(o.al(), "é", "iki olay gelse de");
  o.alan.value = "";
  o.olay("input", {});
  assert.equal(o.al(), "⌫", "durdurulamayan silme");
});

test("klavye kapanınca basılı değiştirici bırakılır, alanda metin kalmaz", () => {
  const o = klavye();
  o.tuslar.degistiriciler.dokun("komut"); o.tuslar.degistiriciler.dokun("komut"); o.al();
  o.k.kapat();
  assert.deepEqual([o.al(), o.alan.value, o.haller, o.k.acikMi()], ["⌘↑", "", [true, false], false]);
});
