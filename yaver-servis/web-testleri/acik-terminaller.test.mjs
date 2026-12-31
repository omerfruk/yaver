// Açık terminaller: tmux oturumlarıyla tmux dışındaki pencereler tek listede.
import { test } from "node:test";
import assert from "node:assert/strict";
import { belgeKur } from "./sahte-dom.mjs";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { acikTerminaller, pencereCoz, terminalDeposuKur } = await import("../web/js/cekirdek/acik-terminaller.js");
const { ajanCoz, ajanlariBirlestir } = await import("../web/js/cekirdek/ajanlar.js");
const { oturumCoz } = await import("../web/js/cekirdek/oturumlar.js");
const { terminalGrubu } = await import("../web/js/gorunum/terminal-satiri.js");
const { ajanSayfasi, pencereSayfasi } = await import("../web/js/gorunum/ajan-sayfasi.js");
const { oturumlarEkrani } = await import("../web/js/ekranlar/oturumlar.js");
const { maclerimEkrani } = await import("../web/js/ekranlar/maclerim.js");

const tik = () => new Promise((t) => setImmediate(t));
const once = (dakika) => new Date(Date.now() - dakika * 60_000).toISOString();
const mac = (ek = {}) => ({ dnsAdi: "ev.tail1234.ts.net", ad: "Ev Mac’i", durum: "acik", yer: "kart", taninan: true, ozellikler: { ekran: true, terminal: true }, ...ek });
const ofis = mac({ dnsAdi: "ofis.tail1234.ts.net", ad: "Ofis" });
const pencere = (no, ek = {}) => pencereCoz({ id: `pencere-ttys00${no}-${no}`, program: "vim", klasor: "yaver", uygulama: "iTerm", zaman: once(no), ...ek });
const dugmeler = (o) => o.hepsi((d) => d.etiket === "button");
const adlar = (o) => o.hepsi((d) => d.classList.contains("satir-ad")).map((d) => d.textContent);

test("servisin penceresi arayüzün biçimine iner; tanınmayan satır atılır", () => {
  assert.deepEqual(pencereCoz({ id: "pencere-ttys001-5", program: "zsh", kabuk: true, klasor: "~", uygulama: "iTerm", zaman: "2026-12-29T09:00:00Z", acilir: true }),
    { id: "pencere-ttys001-5", program: "zsh", kabuk: true, ajan: "", durum: null, baslik: "", klasor: "~", uygulama: "iTerm", zaman: Date.UTC(2026, 11, 29, 9), acilir: true });
  assert.deepEqual(pencereCoz({ id: "pencere-x", durum: "yeni" }), { id: "pencere-x", program: "", kabuk: false, ajan: "", durum: null, baslik: "", klasor: "", uygulama: "Terminal", zaman: null, acilir: false });
  for (const bozuk of [null, {}, { id: 7 }, { id: "orca-a" }, { id: "pencere-" }, { id: "pencere-../x" }]) assert.equal(pencereCoz(bozuk), null, JSON.stringify(bozuk));
});

test("satır ne çalıştığını söyler: ajanın konuşması, program ya da boş kabuğun klasörü", () => {
  const yazi = (ek) => { const [t] = acikTerminaller(mac(), { pencereler: [pencere(1, ek)] }); return [t.ad, t.alt]; };
  assert.deepEqual(yazi({ program: "claude", ajan: "claude", baslik: "Giriş hatası" }), ["Giriş hatası", "Claude · yaver · iTerm"]);
  assert.deepEqual(yazi({ program: "codex", ajan: "codex" }), ["Codex", "yaver · iTerm"]);
  assert.deepEqual(yazi({ program: "sunucu.js" }), ["sunucu.js", "yaver · iTerm"]);
  assert.deepEqual(yazi({ program: "zsh", kabuk: true }), ["yaver", "Kabuk · iTerm"]);
  assert.deepEqual(yazi({ program: "zsh", kabuk: true, klasor: "~" }), ["Ev klasörü", "Kabuk · iTerm"]);
  assert.deepEqual(yazi({ program: "zsh", kabuk: true, klasor: "" }), ["Kabuk", "iTerm"], "aynı söz iki kez yazılmaz");
  const [o] = acikTerminaller(mac(), { oturumlar: [oturumCoz({ ad: "derleme", bagli: 1, pencere: 2 })] });
  assert.deepEqual([o.ad, o.alt, o.oturum], ["derleme", "tmux · Şu an açık · 2 pencere", "derleme"]);
});

test("en son hareket eden başta; birlikte çalışan ikisi durmadan yer değiştirmez", () => {
  const sira = (a, b) => acikTerminaller(mac(), {
    oturumlar: [oturumCoz({ ad: "eski", olusturma: once(900), hareket: once(600) })], pencereler: [pencere(1, { zaman: once(a) }), pencere(2, { zaman: once(b) })],
  }).map((t) => t.kimlik);
  const saat = Date.now;
  Date.now = () => 1_798_560_300_000; // dilimin ortası
  try {
    assert.deepEqual([sira(1, 0), sira(0, 1)], [["pencere-ttys001-1", "pencere-ttys002-2", "eski"], ["pencere-ttys001-1", "pencere-ttys002-2", "eski"]]);
    assert.deepEqual(sira(90, 0), ["pencere-ttys002-2", "pencere-ttys001-1", "eski"]);
  } finally { Date.now = saat; }
  // Son hareketi bildirmeyen eski Yaver'de açılışı geçer.
  assert.equal(acikTerminaller(mac(), { oturumlar: [oturumCoz({ ad: "a", olusturma: "2026-12-29T09:00:00Z" })] })[0].zaman, Date.UTC(2026, 11, 29, 9));
});

test("depo: Mac'e göre ayrılır; yanıt vermeyenin ve terminali olmayanın yeri yoktur", () => {
  const depo = terminalDeposuKur();
  const liste = (...m) => depo.liste(m).map((g) => [g.mac.ad, g.terminaller.length]);
  assert.deepEqual(liste(mac(), ofis), []);
  depo.geldi(ofis.dnsAdi, { oturumlar: [], pencereler: [pencere(1), pencere(2)] });
  depo.geldi(mac().dnsAdi, { oturumlar: [], pencereler: [] });
  assert.deepEqual(liste(mac(), ofis), [["Ofis", 2]]);
  assert.deepEqual(liste({ ...ofis, durum: "ulasilamiyor" }), []);
});

test("fazlası düğmenin arkasında; değişmeyen liste yeniden kurulmaz", () => {
  const basilan = [];
  const g = terminalGrubu({ etiket: "Ofis", sinir: 5, bas: (t) => basilan.push(t.kimlik) });
  const liste = (n) => acikTerminaller(ofis, { pencereler: Array.from({ length: n }, (_, i) => pencere(i + 1)) });
  g.esitle(liste(6));
  assert.equal(g.oge.children.length, 6, "tek satırı gizleyen düğme olmaz");
  g.esitle(liste(8));
  assert.deepEqual([g.oge.children.length, g.oge.children.at(-1).textContent], [6, "3 Tane Daha"]);
  const [ilk] = g.oge.children;
  assert.equal(ilk.textContent, "vimyaver · iTerm1 dk");
  assert.deepEqual(ilk.sinifla("satir").children.map((o) => o.className || o.getAttribute("class")), ["satir-ikon", "satir-govde", "ajan-suresi", "ikon satir-ok"]);
  g.esitle(liste(8));
  assert.equal(g.oge.children[0], ilk);
  ilk.sinifla("satir").olay("click");
  assert.deepEqual(basilan, ["pencere-ttys001-1"]);
  dugmeler(g.oge).at(-1).olay("click");
  assert.equal(g.oge.children.length, 8);
  g.esitle(liste(9));
  assert.equal(g.oge.children.length, 9, "açılan liste yenilenince kapanmaz");
});

test("Oturumlar ekranı cihaz cihaz; adı değişen ve giden Mac", () => {
  let liste = [{ mac: mac(), terminaller: acikTerminaller(mac(), { pencereler: [pencere(1)] }) }, { mac: ofis, terminaller: acikTerminaller(ofis, { pencereler: [pencere(2)] }) }];
  const acilan = [];
  const e = oturumlarEkrani({ terminaller: () => liste, terminalAc: (t) => acilan.push([t.mac.ad, t.kimlik]), geri() {} });
  const basliklar = () => e.oge.hepsi((o) => o.etiket === "h2" && o.classList.contains("bolum-basligi")).map((o) => o.textContent);
  assert.deepEqual([basliklar(), e.oge.sinifla("bos-durum").hidden], [["Ev Mac’i", "Ofis"], true]);
  e.oge.hepsi((o) => o.classList.contains("satir")).at(-1).olay("click");
  assert.deepEqual(acilan, [["Ofis", "pencere-ttys002-2"]]);
  liste = [{ ...liste[1], mac: { ...ofis, ad: "Ofis Mac’i" } }];
  e.guncelle();
  assert.deepEqual(basliklar(), ["Ofis Mac’i"]);
  liste = [];
  e.guncelle();
  assert.deepEqual([basliklar(), e.oge.sinifla("bos-durum").hidden], [[], false]);
});

test("ana ekran: her Mac'ten son ikisi; üstte ajan olarak duran yinelenmez", () => {
  const acilan = [];
  let gruplar = [
    { mac: mac(), terminaller: acikTerminaller(mac(), { oturumlar: [oturumCoz({ ad: "derleme", hareket: once(0) })], pencereler: [1, 2, 3].map((no) => pencere(no, { program: `ev${no}` })) }) },
    { mac: ofis, terminaller: acikTerminaller(ofis, { pencereler: [pencere(4, { program: "claude", ajan: "claude" }), pencere(5, { program: "ofis5" })] }) },
  ];
  const ajanlar = ajanlariBirlestir([
    { mac: mac(), ajanlar: [ajanCoz({ id: "terminal-derleme", kaynak: "terminal", durum: "acik", oturum: "derleme" })] },
    { mac: ofis, ajanlar: [ajanCoz({ id: "pencere-ttys004-4", kaynak: "pencere", durum: "bitti", baslik: "Claude" })] },
  ]);
  const e = maclerimEkrani({
    liste: () => [mac(), ofis], ajanlar: () => ajanlar, terminaller: () => gruplar, terminalAc: (t) => acilan.push(t.ad), oturumlariAc: () => acilan.push("tumu"),
    yenile: async () => {}, cevrimici: () => true, sayfaninMaci: "ev.tail1234.ts.net", kapakVarMi: () => true, kapakAc() {}, sayfaYenile() {}, ajanAc() {}, ajanlariAc() {}, macAc() {},
  });
  const bolum = e.oge.sinifla("acik-terminaller");
  assert.deepEqual([bolum.hidden, adlar(bolum).sort()], [false, ["ev1", "ev2", "ofis5"]]);
  assert.match(bolum.textContent, /ofis5Ofis · yaver · iTerm/, "satır hangi Mac'te olduğunu söyler");
  bolum.sinifla("bolum-tumu").olay("click");
  bolum.sinifla("satir").olay("click");
  assert.equal(acilan[0], "tumu");
  assert.match(acilan[1], /^ev/);
  gruplar = [];
  e.guncelle();
  assert.equal(bolum.hidden, true);
});

test("pencere sayfası: ne olduğu, sonra Mac'te gösterilip ekranı açılır", async () => {
  const sayfa = () => document.body.children.at(-1);
  const sira = [];
  const [t] = acikTerminaller(ofis, { pencereler: [pencere(3, { program: "claude", ajan: "claude", baslik: "Giriş hatası" })] });
  pencereSayfasi({ terminal: t, goster: async () => { sira.push("goster"); }, ekranAc: () => sira.push("ekran") });
  assert.match(sayfa().textContent, /Giriş hatası.*MacOfisUygulamaiTermProgramClaudeKlasöryaverSon hareket3 dk önce.*Ekranda Aç.*O Mac’te iTerm öne gelir, sonra ekranı burada açılır\./s);
  dugmeler(sayfa()).at(-1).olay("click");
  await tik();
  assert.deepEqual(sira, ["goster", "ekran"]);

  pencereSayfasi({ terminal: { ...t, program: "", klasor: "", zaman: Date.now() }, goster: async () => {}, ekranAc: null });
  assert.match(sayfa().textContent, /Son hareketŞimdiMac’te GösterO Mac’te iTerm öne gelir\. Ekranı buradan açmak için o Mac’te Ekran Paylaşma’yı aç\./);
  assert.doesNotMatch(sayfa().textContent, /Program|Klasör|Ekranda Aç/);

  // Penceredeki ajanda Orca'nın sözü geçmez.
  const [a] = ajanlariBirlestir([{ mac: ofis, ajanlar: [ajanCoz({ id: "pencere-a", kaynak: "pencere", ajan: "claude", durum: "bekliyor", baslik: "X" })] }]);
  ajanSayfasi({ ajan: a, goster: async () => {}, ekranAc() {} });
  assert.match(sayfa().textContent, /O Mac’te ajanın penceresi öne gelir, sonra ekranı burada açılır\.$/);
  assert.doesNotMatch(sayfa().textContent, /Orca/);
});
