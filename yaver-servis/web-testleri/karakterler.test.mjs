// Karakter genişliği ve terminalin sıfırlanması, tarayıcısız çalışan gerçek xterm.js ile.
import { test } from "node:test";
import assert from "node:assert/strict";
import { GENISLIK_SAGLAYICI, karakterGenisligi, yaziSimgeleriKur } from "../web/js/cekirdek/karakterler.js";
import { SIFIRLA } from "../web/js/terminal/xterm-ekrani.js";
import { Terminal } from "../web/ucuncu-taraf/xterm/lib/xterm.mjs";

function terminal() {
  const t = new Terminal({ cols: 40, rows: 5, allowProposedApi: true });
  t.unicode.register(GENISLIK_SAGLAYICI);
  t.unicode.activeVersion = GENISLIK_SAGLAYICI.version;
  return {
    yaz: (veri) => new Promise((coz) => t.write(veri, coz)),
    get imlec() { return t.buffer.active.cursorX; },
    satir: (i) => t.buffer.active.getLine(i).translateToString(true),
  };
}
const bayt = (metin) => new TextEncoder().encode(metin);

// Değerler tmux 3.8'e yazdırılıp imlecin yeri okunarak alındı.
const TMUX = {
  "a": 1, "ğ": 1, "│": 1, "●": 1, "⏺": 1, "✻": 1, "❤": 1, "⚠": 1, "🇹": 1, "漢": 2, "한": 2, "🙂": 2, "✅": 2, "⭐": 2, "☝": 2,
  "⚠\ufe0f": 2, "⏺\ufe0e": 1, "e\u0301": 1, "漢\u0301": 2, "1\ufe0f\u20e3": 2, "👍🏽": 2, "🇹🇷": 2, "👨\u200d👩\u200d👧": 2, "❤\ufe0f\u200d🔥": 2,
};

test("xterm.js her karaktere tmux kadar yer ayırır; sonrası kaymaz", async () => {
  const t = terminal();
  for (const [metin, sutun] of Object.entries(TMUX)) {
    await t.yaz(`\r\x1b[K${metin}`);
    assert.equal(t.imlec, sutun, metin);
    await t.yaz("|");
    assert.deepEqual([t.imlec, t.satir(0)], [sutun + 1, `${metin}|`], metin);
  }
  assert.deepEqual([0x07, 0x7f, 0x200b].map(karakterGenisligi), [0, 0, 0]);
});

test("yazı simgeleri iOS'ta emojiye dönmesin diye işaretlenir; karakter bölünse de", () => {
  const cevir = (...parcalar) => { const f = yaziSimgeleriKur(); return Buffer.concat(parcalar.map((p) => Buffer.from(f(p)))).toString(); };
  const metin = "⏺ Yazıyor ⏸⏹ ✅ ⏩ ş";
  const beklenen = "⏺\ufe0e Yazıyor ⏸\ufe0e⏹\ufe0e ✅ ⏩ ş";
  const b = bayt(metin);
  for (let i = 0; i <= b.length; i++) assert.equal(cevir(b.subarray(0, i), b.subarray(i)), beklenen, String(i));
  assert.equal(cevir(...[...b].map((x) => Uint8Array.of(x))), beklenen, "bayt bayt");
  const sade = bayt("ls -la\r\n");
  assert.equal(yaziSimgeleriKur()(sade), sade, "eklenecek bir şey yoksa kopyalanmaz");
});

test("yarım kalmış harf ve kaçış dizisi, yeni bağlantının ilk çıktısını bozmaz", async () => {
  for (const [ad, yarim] of Object.entries({ harf: bayt("ş").subarray(0, 1), renk: bayt("\x1b[38;2;10"), baslik: bayt("\x1b]0;yarım başl"), dcs: bayt("\x1bPq#0") })) {
    const t = terminal();
    await t.yaz(bayt("eski görüntü\x1b[31m"));
    await t.yaz(yarim);
    await t.yaz(SIFIRLA);
    await t.yaz(bayt("yeni ş"));
    assert.deepEqual([t.satir(0), t.imlec], ["yeni ş", 6], ad);
  }
});
