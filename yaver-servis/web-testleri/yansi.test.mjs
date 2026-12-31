// Yansıtılan terminal, gerçek xterm.js ile: boyunu servisin dizilimi verir, kutunun içinde gezilir.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { Terminal } from "../web/ucuncu-taraf/xterm/lib/xterm.mjs";
import { PENCERE_IZNI, yansiKur } from "../web/js/terminal/yansi.js";
import { hucreBoyu } from "../web/js/terminal/xterm-ekrani.js";
import { pencereOyna } from "./sahte-ws.mjs";

const SATIR = 10;

// Tarayıcının kutusu: kayma, içeriğin dışına çıkamaz.
function kutu(terminal, { en, boy }) {
  let x = 0, y = 0;
  const sinirla = (n, ust) => Math.max(0, Math.min(Math.max(0, ust), n));
  return {
    dataset: {}, clientHeight: boy, clientWidth: en,
    get scrollHeight() { return Math.max(this.clientHeight, terminal.rows * SATIR); },
    get scrollTop() { return y; }, set scrollTop(n) { y = sinirla(n, this.scrollHeight - this.clientHeight); },
    get scrollLeft() { return x; }, set scrollLeft(n) { x = sinirla(n, terminal.cols * 6 - en); },
  };
}

function kur({ en = 390, boy = 250, windowOptions = PENCERE_IZNI } = {}) {
  const terminal = new Terminal({ cols: 80, rows: 24, allowProposedApi: true, windowOptions });
  const yer = kutu(terminal, { en, boy });
  const o = { terminal, yer, degisen: 0 };
  o.yansi = yansiKur({ terminal, yer, hucre: () => ({ en: 6, boy: SATIR }), degisti: () => { o.degisen += 1; } });
  o.yaz = (veri) => new Promise((t) => terminal.write(veri, t));
  o.boy = () => [terminal.cols, terminal.rows];
  o.satir = (n) => terminal.buffer.active.getLine(terminal.buffer.active.viewportY + n)?.translateToString(true);
  return o;
}
function yansima(secenek) {
  let ilk = null;
  pencereOyna({ yaz(veri) { ilk ??= veri; } }, secenek);
  return ilk;
}

test("terminal Mac'teki pencerenin boyuna geçer, en alttaki satır görünür", async () => {
  const o = kur();
  o.yansi.yansit(true);
  await o.yaz(yansima());
  assert.deepEqual(o.boy(), [120, 40]);
  assert.deepEqual([o.satir(0).slice(0, 5), o.satir(38).slice(0, 5), o.satir(39)], [" 1 ya", "39 ya", "$ "], "satırlar üst üste binmez");
  assert.equal(o.yer.scrollTop, 40 * SATIR - 250);
  assert.equal(o.yansi.yukarida(), false);

  await o.yaz(yansima({ sutun: 100, satir: 50 }));
  assert.deepEqual([o.boy(), o.yer.scrollTop], [[100, 50], 50 * SATIR - 250], "pencere büyüyünce de altta kalınır");
});

test("izin verilmeyen xterm.js boyutu yok sayar: seçenek ekranda da verilmeli", async () => {
  const o = kur({ windowOptions: {} });
  o.yansi.yansit(true);
  await o.yaz(yansima());
  assert.deepEqual(o.boy(), [80, 24]);
  assert.match(readFileSync(new URL("../web/js/terminal/xterm-ekrani.js", import.meta.url), "utf8"), /windowOptions: PENCERE_IZNI,/);
});

test("tmux oturumunda ya da tanınmayan istekte boyut dışarıdan değişmez", async () => {
  const o = kur();
  await o.yaz(yansima());
  assert.deepEqual(o.boy(), [80, 24]);
  o.yansi.yansit(true);
  for (const dizi of ["\x1b[8;0;0t", "\x1b[8;40t", "\x1b[3;40;120t", "\x1b[14t"]) await o.yaz(dizi);
  assert.deepEqual(o.boy(), [80, 24]);
  await o.yaz("\x1b[8;9000;9000t");
  assert.deepEqual(o.boy(), [1000, 1000]);
});

test("parmak her yöne gezdirir; üstte geçmişe geçer, her hareket haber verilir", async () => {
  const o = kur();
  o.yansi.yansit(true);
  await o.yaz(yansima());
  await o.yaz(`\x1b[40;1H${"\n".repeat(5)}`);
  o.yansi.gezdir(-100, 0);
  assert.deepEqual([o.yer.scrollLeft, o.yansi.yukarida(), o.degisen], [100, false, 1]);
  o.yansi.gezdir(0, 60);
  assert.deepEqual([o.yer.scrollTop, o.yansi.yukarida(), o.degisen], [90, true, 2], "en alta inme düğmesi buna bakar");
  await o.yaz("\x1b[8;40;120t");
  assert.equal(o.yer.scrollTop, 90, "yukarıda okuyan kullanıcı aşağı atılmaz");

  o.yansi.gezdir(0, 90);
  o.yansi.gezdir(0, 25);
  assert.equal(o.terminal.buffer.active.viewportY, 3, "kutu bitti, iki satır geçmişe çıkıldı");
  o.yansi.gezdir(0, 5);
  assert.equal(o.terminal.buffer.active.viewportY, 2, "artan hareket bir satırı tamamladı");
  o.yansi.gezdir(0, -30);
  assert.deepEqual([o.terminal.buffer.active.viewportY, o.yer.scrollTop], [5, 0], "inerken önce geçmişten dönülür");
  o.yansi.alta();
  assert.deepEqual([o.yer.scrollTop, o.yansi.yukarida()], [150, false]);

  o.yansi.yansit(false);
  assert.deepEqual([o.yer.scrollTop, o.yer.scrollLeft, "yansi" in o.yer.dataset], [0, 0, false]);
});

test("yeni açılmış kabuk: yazı pencerenin üstündedir, telefon boş dibi değil onu gösterir", async () => {
  const o = kur();
  o.yansi.yansit(true);
  await o.yaz(yansima({ satir: 78, bos: true }));
  assert.deepEqual([o.boy(), o.yer.scrollTop, o.satir(0)], [[120, 78], 0, "$ "]);
  // Yazı aşağı indikçe izlenir.
  await o.yaz("\x1b[30;1Hson\x1b[30;4H");
  assert.equal(o.yer.scrollTop, 30 * SATIR - 250);
  // İmlecin altında kalan yazı da görünür: Claude'un giriş kutusunun altında ipucu satırı vardır.
  await o.yaz("\x1b[33;1Hipucu\x1b[30;4H");
  assert.equal(o.yer.scrollTop, 33 * SATIR - 250);
  // Klavye açılınca kutu kısalır.
  o.yer.clientHeight = 100;
  o.yansi.izle();
  assert.equal(o.yer.scrollTop, 33 * SATIR - 100);
  o.yansi.gezdir(0, 100);
  assert.equal(o.yansi.yukarida(), true);
  o.yansi.gezdir(0, -100);
  assert.equal(o.yansi.yukarida(), false, "boş dibe kadar inmek gerekmez");
});

test("harfin boyu, kapak açılırken büyüyen ekranda da doğru ölçülür", () => {
  const ekran = { offsetWidth: 720, offsetHeight: 780, getBoundingClientRect: () => ({ width: 691, height: 749 }) };
  assert.deepEqual(hucreBoyu({ cols: 120, rows: 78, element: { querySelector: () => ekran } }), { en: 6, boy: 10 });
});

test("yazarken imleç yana doğru da izlenir; yalnızca okuyanın ve parmakla gezenin yeri değişmez", async () => {
  const o = kur();
  o.yansi.yansit(true);
  await o.yaz(yansima());
  const imlec = (sutun) => o.yaz(`\x1b[40;${sutun + 1}H\x1b[?25h`);
  await imlec(100);
  assert.equal(o.yer.scrollLeft, 0, "yazmayan kullanıcı satırın başını okur");
  o.yansi.yazildi();
  await imlec(100);
  assert.equal(o.yer.scrollLeft, 104 * 6 - 390);
  await imlec(2);
  assert.equal(o.yer.scrollLeft, 0);
  o.yansi.gezdir(-50, 0);
  await imlec(110);
  assert.equal(o.yer.scrollLeft, 50);
  o.yansi.yazildi();
  await o.yaz("\x1b[?25l\x1b[40;118H");
  assert.equal(o.yer.scrollLeft, 50, "Orca'da imlecin yeri bilinmez");
});
