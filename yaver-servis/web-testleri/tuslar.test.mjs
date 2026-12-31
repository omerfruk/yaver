// Tuş çubuğu, değiştiriciler ve tuşların kabuğa giden karşılıkları.
import { test } from "node:test";
import assert from "node:assert/strict";
import { belgeKur } from "./sahte-dom.mjs";
import { Terminal } from "../web/ucuncu-taraf/xterm/lib/xterm.mjs";
import { ustSatir } from "../web/js/terminal/xterm-ekrani.js";
import { degistiricilerKur } from "../web/js/cekirdek/degistiriciler.js";
import { kontrolUygula, raporMu, tmuxKonumu, tusDizisi } from "../web/js/cekirdek/terminal-tuslari.js";

globalThis.document = belgeKur();
const { tusCubugu } = await import("../web/js/gorunum/tus-cubugu.js");

test("değiştirici: dokununca bir kez, çift dokununca kilitli, etkinken dokununca kapalı", () => {
  let an = 0, cizim = 0;
  const d = degistiricilerKur({ simdi: () => an, degisti: () => { cizim += 1; } });
  const hal = () => d.hal("kontrol");
  assert.equal(hal(), "kapali");
  d.dokun("kontrol");
  assert.equal(hal(), "bir-kez");
  assert.deepEqual([...d.harca()], ["kontrol"]);
  assert.deepEqual([hal(), [...d.harca()]], ["kapali", []], "yalnızca sonraki tuşla gider");
  d.dokun("kontrol"); an += 300; d.dokun("kontrol");
  assert.equal(hal(), "kilitli");
  assert.deepEqual([[...d.harca()], [...d.harca()], hal()], [["kontrol"], ["kontrol"], "kilitli"]);
  d.dokun("kontrol");
  assert.equal(hal(), "kapali");
  d.dokun("kontrol"); an += 301; d.dokun("kontrol");
  assert.equal(hal(), "kapali", "yavaş ikinci dokunuş kilitlemez, kapatır");
  d.dokun("a"); an += 1000; d.dokun("b"); d.dokun("b");
  assert.deepEqual([[...d.harca()].sort(), d.hal("a"), d.hal("b")], [["a", "b"], "kapali", "kilitli"]);
  const once = cizim; d.sifirla(); d.sifirla();
  assert.deepEqual([d.hal("b"), cizim], ["kapali", once + 1]);
});

test("tuşların dizileri", () => {
  assert.deepEqual(["esc", "tab", "sol", "asagi", "yukari", "sag"].map((t) => tusDizisi(t)), ["\x1b", "\t", "\x1b[D", "\x1b[B", "\x1b[A", "\x1b[C"]);
  assert.equal(tusDizisi("yukari", { uygulamaKipi: true }), "\x1bOA");
  assert.equal(tusDizisi("sag", { uygulamaKipi: true, kontrol: true }), "\x1b[1;5C");
  assert.throws(() => tusDizisi("f1"), RangeError);
});

test("⌃ ile basılan karakter; Türkçe klavyenin ı'sı da ⌃I'dır", () => {
  const tablo = { c: 3, C: 3, a: 1, z: 26, "ı": 9, i: 9, "İ": 9, " ": 0, "[": 27, "\\": 28, "]": 29, "/": 31, "-": 31, "_": 31, "|": 28, "~": 30, "?": 127, "\x7f": 8 };
  for (const [harf, kod] of Object.entries(tablo)) assert.equal(kontrolUygula(harf).charCodeAt(0), kod, harf);
  for (const harf of ["ş", "ğ", "5", "\r", "🙂", "ß"]) assert.equal(kontrolUygula(harf), harf);
});

test("xterm.js'in kendi yanıtları yazılmış sayılmaz", () => {
  for (const r of ["\x1b[<64;5;9M", "\x1b[<0;5;9m", "\x1b[M !!", "\x1b[I", "\x1b[O", "\x1b[?1;2c", "\x1b[>0;276;0c", "\x1b[?2026;2$y", "\x1b[12;40R", "\x1b[0n", "\x1b]11;rgb:0000/0000/0000\x1b\\", "\x1bP1$r0m\x1b\\"]) assert.equal(raporMu(r), true, JSON.stringify(r));
  for (const y of ["a", "ş", "\r", "\x03", "\x1b", "\x1b[A", "\x1bOA", "\x1b[1;5C", "\x1b[3~", "\x1bb"]) assert.equal(raporMu(y), false, JSON.stringify(y));
});

test("tmux'un geçmiş göstergesi yalnızca üst satırın ucunda ve renkliyse sayılır (gerçek xterm.js)", async () => {
  const oku = async (metin) => {
    const t = new Terminal({ cols: 30, rows: 4, allowProposedApi: true });
    await new Promise((coz) => t.write(metin, coz));
    return tmuxKonumu([ustSatir(t, 0), ustSatir(t, 1)]);
  };
  const uc = (yazi, renk = "\x1b[30;43m") => `\x1b[${30 - yazi.length + 1}G${renk}${yazi}\x1b[0m`;
  assert.equal(await oku(`214${uc("18:49 [75/291]")}`), 75);
  assert.equal(await oku(`${uc("[0/9]")}`), 0);
  assert.equal(await oku(`[sunucu] 0:zsh*\r\n${uc("[5/289]")}`), 5, "durum satırı üstteyken");
  assert.equal(await oku("[3/40] Paketler alınıyor"), null);
  assert.equal(await oku(uc("[3/40]", "")), null, "programın kendi yazısı");
  assert.equal(await oku(`\x1b[43m[3/40]\x1b[0m bitti`), null);
  assert.equal(await oku(`a\r\nb\r\n${uc("[3/40]")}`), null);
});

// ---- çubuk ----

function cubukKur() {
  const basilan = [];
  const degistiriciler = degistiricilerKur({ degisti: () => c.degistiricileriCiz() });
  const c = tusCubugu({
    etiket: "Tuşlar", degistiriciler, bas: (ad) => basilan.push(ad), sabit: { ad: "indir", metin: "v", etiket: "İndir" },
    gruplar: [[{ ad: "esc", metin: "esc", etiket: "Escape" }, { ad: "kontrol", metin: "⌃", etiket: "Control", degistirici: true }], [{ ad: "sol", metin: "←", etiket: "Sol ok", yinele: true }, { ad: "|", metin: "|", etiket: "Dik çizgi", tek: true }]],
  });
  const tus = (etiket) => c.oge.bul((o) => o.getAttribute("aria-label")?.startsWith(etiket));
  const bas = (t) => { t.olay("pointerdown", { clientX: 10, clientY: 10 }); t.olay("pointerup"); t.olay("click"); };
  return { c, basilan, tus, bas };
}

test("tuş çubuğu: dokunuş bir kez çalışır, değiştirici hâlini gösterir, klavyenin odağını almaz", () => {
  const { c, basilan, tus, bas } = cubukKur();
  assert.equal(c.oge.getAttribute("role"), "toolbar");
  bas(tus("Escape")); bas(tus("Dik")); bas(tus("İndir"));
  assert.deepEqual(basilan, ["esc", "|", "indir"]);
  const k = tus("Control");
  assert.equal(k.getAttribute("aria-pressed"), "false");
  bas(k);
  assert.deepEqual([k.getAttribute("aria-label"), k.getAttribute("aria-pressed"), k.classList.contains("tus-bir-kez")], ["Control, bir kez", "true", true]);
  bas(k);
  assert.deepEqual([k.getAttribute("aria-label"), k.classList.contains("tus-kilitli"), k.classList.contains("tus-bir-kez")], ["Control, kilitli", true, false]);
  assert.equal(basilan.length, 3, "değiştirici kendi başına tuş yollamaz");
  for (const tur of ["pointerdown", "mousedown"]) {
    let engellendi = false;
    c.oge.olay(tur, { preventDefault: () => { engellendi = true; } });
    assert.ok(engellendi, tur);
  }
  c.sabitGoster(false);
  assert.equal(c.oge.sinifla("tus-sabit").hidden, true);
  c.gruplariYaz([[{ metin: "13", metinMi: true }]]);
  assert.deepEqual([c.oge.sinifla("tuslar").textContent, tus("Escape")], ["13", null]);
});

test("oklar basılı tutulunca yinelenir; kaydırmaya dönen dokunuş tuş sayılmaz", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { basilan, tus } = cubukKur();
  const sol = tus("Sol");
  sol.olay("pointerdown", { clientX: 10, clientY: 10 });
  t.mock.timers.tick(399);
  assert.equal(basilan.length, 0);
  for (const ms of [1, 60, 60, 60]) t.mock.timers.tick(ms);
  assert.equal(basilan.length, 4);
  sol.olay("pointerup"); sol.olay("click");
  t.mock.timers.tick(1000);
  assert.equal(basilan.length, 4, "bırakınca durur, bir daha basılmaz");
  sol.olay("pointerdown", { clientX: 10, clientY: 10 });
  sol.olay("pointermove", { clientX: 19, clientY: 10 });
  t.mock.timers.tick(1000);
  sol.olay("pointerup"); sol.olay("click");
  assert.equal(basilan.length, 4);
  sol.olay("pointerdown", { clientX: 10, clientY: 10 }); sol.olay("pointerup"); sol.olay("click");
  assert.equal(basilan.length, 5);
});
