// Terminalin bağlantısı ve kapağı. Bağlantı sahte servise gerçek WebSocket ile kurulur;
// görünüm sahte belgede, xterm.js yerine baytları toplayan bir ekranla sınanır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { belgeKur, Oge, SahteGecmis, SahteSaklama } from "./sahte-dom.mjs";
import { depoKur } from "../web/js/cekirdek/depo.js";
import { sahteSunucu } from "./sahte-sunucu.mjs";
import { istemciKur } from "../web/js/cekirdek/istemci.js";
import { baglantiBekcisiKur } from "../web/js/cekirdek/baglanti-bekcisi.js";
import { kapanisYorumla } from "../web/js/cekirdek/kapanis.js";
import { boyutIletisi, durusYorumla, terminalBaglantisiKur } from "../web/js/cekirdek/terminal-baglantisi.js";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { kapakSahnesi } = await import("../web/js/gorunum/kapak.js");
const { terminalKapagi } = await import("../web/js/terminal/kapak.js");

const AsilSoket = globalThis.WebSocket;
const SURE = { timeout: 5000 };
const tik = async (n = 4) => { for (let i = 0; i < n; i++) await new Promise((t) => setImmediate(t)); };
async function olana(kosul, aciklama) {
  for (let i = 0; i < 400; i++) { const s = await kosul(); if (s) return s; await new Promise((t) => setTimeout(t, 5)); }
  return assert.fail(`olmadı: ${aciklama}`);
}

// ---- saf kararlar ----

test("boyut iletisi servisin biçimindedir; geçersiz boyut yollanmaz", () => {
  assert.equal(boyutIletisi({ sutun: 45, satir: 31 }), '{"tip":"boyut","sutun":45,"satir":31}');
  for (const b of [{ sutun: 0, satir: 5 }, { sutun: 5, satir: 1001 }, { sutun: 4.5, satir: 5 }, { sutun: NaN, satir: 5 }]) assert.equal(boyutIletisi(b), null);
});

test("durunca ne yazdığı ve düğmenin ne yaptığı", () => {
  const karar = (kod, durum) => { const d = durusYorumla(kapanisYorumla(kod, "terminal"), durum); return [d.neden, d.dugme, d.eylem]; };
  // tmux varken 1000 iki anlama gelir.
  assert.deepEqual(karar(1000, { ad: "is", oturumVar: true }), ["ayrildi", "Yeniden Bağlan", "yeniden"]);
  assert.deepEqual(karar(1000, { ad: "is", oturumVar: false }), ["oturum-bitti", "Oturumlar", "liste"]);
  assert.deepEqual(karar(4403, { ad: "is" }), ["baglanti-kesildi", "Yeniden Bağlan", "yeniden"]);
  assert.deepEqual(karar(4429, { ad: "is" }), ["cok-baglanti", "Yeniden Bağlan", "yeniden"]);
  // tmux yokken kopan kabuk geri gelmez; düğme hiçbir zaman "yeniden bağlan" demez.
  assert.deepEqual(karar(1000, { kabukOldu: true, koparak: true }), ["kabuk-koptu", "Yeni Kabuk", "kabuk"]);
  assert.deepEqual(karar(1000, { kabukOldu: true }), ["oturum-bitti", "Yeni Kabuk", "kabuk"]);
  assert.deepEqual(karar(4403, { kabukOldu: true, koparak: true }), ["baglanti-kesildi", "Yeni Kabuk", "kabuk"]);
  assert.match(durusYorumla(kapanisYorumla(4403, "terminal"), { kabukOldu: true }).metin, /kabuk da kapandı\.$/);
  // Hiç açılmamış kabuk ölmemiştir; düğmesi olmayan duruşa düğme eklenmez.
  assert.deepEqual(karar(4403, {}), ["baglanti-kesildi", "Yeniden Bağlan", "yeniden"]);
  for (const durum of [{ ad: "is" }, { kabukOldu: true }]) assert.equal(durusYorumla({ neden: "x", metin: "x", dugme: null }, durum).eylem, null);
});

// ---- bağlantı, sahte servisle ----

async function baglantiHazirla(t, senaryo) {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  const kapi = sunucu.address().port, taban = `http://127.0.0.1:${kapi}`;
  const istemci = istemciKur({ taban });
  const o = { haller: [], adlar: [], metin: "", ilkler: 0, adresler: [], boyut: { sutun: 45, satir: 31 }, son: null, gorunur: true, bekci: null };
  const cozucu = new TextDecoder();
  const baglanti = terminalBaglantisiKur({
    istemci,
    baglantiKur({ sorgu, ...secenekler }) {
      o.bekci = baglantiBekcisiKur({
        tur: "terminal", kimlikSor: () => istemci.kimlik(), gorunurMu: () => o.gorunur, ...secenekler,
        async adresAl() {
          const { bilet } = await istemci.biletAl("terminal");
          const p = new URLSearchParams(sorgu());
          o.adresler.push(String(p));
          return `ws://127.0.0.1:${kapi}/ws/terminal?${p}&bilet=${bilet}`;
        },
      });
      return o.bekci;
    },
    boyutAl: () => o.boyut,
    veri(bayt, ilk) { if (ilk) { o.ilkler += 1; o.metin = ""; } o.metin += cozucu.decode(bayt, { stream: true }); },
    adDegisti(ad) { o.adlar.push(ad); },
    durum(hal, ayrinti) { o.haller.push(hal); o.son = ayrinti ?? null; },
  });
  t.after(() => { baglanti.birak(); sunucu.closeAllConnections(); sunucu.close(); });
  const sahte = async (s = "") => (await fetch(`${taban}/_sahte?${s}`)).json();
  await sahte(senaryo);
  const hal = (h) => olana(() => o.haller.at(-1) === h, `${h} (${o.haller})`);
  return { o, baglanti, istemci, sahte, hal };
}

test("bağlan, yaz, yankıyı al; boyut yalnızca durulunca ve değiştiyse gider", SURE, async (t) => {
  const { o, baglanti, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal,tmux&oturumlar=is");
  assert.equal(baglanti.gonder("kayıp"), false, "bağlantı yokken yazılan saklanmaz");
  baglanti.ac("is");
  await hal("bagli");
  assert.deepEqual(o.adresler, ["oturum=is&sutun=45&satir=31"]);
  assert.equal(baglanti.gonder("ls çğıİöşü 🙂"), true);
  baglanti.gonder(Uint8Array.of(0x0d));
  await olana(() => /ls çğıİöşü 🙂\r\n\$ $/.test(o.metin), "yankı");
  assert.doesNotMatch(o.metin, /kayıp/);
  const boyut = async () => { const [b] = (await sahte()).baglantilar; return [b.sutun, b.satir]; };
  for (const satir of [30, 25, 20, 16]) { o.boyut = { sutun: 45, satir }; baglanti.boyutDegisti(); }
  assert.deepEqual(await boyut(), [45, 31], "ara değerler yollanmaz");
  await olana(async () => (await boyut())[1] === 16, "son boyut");
});

test("aynı boyut ikinci kez yollanmaz; büyük yapıştırma servisin sınırının altında parçalanır", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const giden = [];
  let soket, boyut = { sutun: 45, satir: 31 };
  const baglanti = terminalBaglantisiKur({
    istemci: {}, boyutAl: () => boyut, veri() {}, durum() {},
    baglantiKur: (s) => ({ baslat() { s.sorgu(); s.bagla("wss://x", { acildi() {}, kapandi() {} }); }, kapat() {} }),
    soketAc: () => (soket = { readyState: 1, send: (x) => giden.push(x), close() {} }),
  });
  baglanti.ac("is"); await tik(1);
  soket.onopen();
  baglanti.boyutDegisti(); t.mock.timers.tick(1000);
  assert.deepEqual(giden, [], "adreste giden boyut yinelenmez");
  boyut = { sutun: 80, satir: 20 };
  baglanti.boyutDegisti(); t.mock.timers.tick(1000);
  baglanti.boyutDegisti(); t.mock.timers.tick(1000);
  assert.deepEqual(giden.splice(0), ['{"tip":"boyut","sutun":80,"satir":20}']);
  baglanti.gonder("ş".repeat(400_000));
  assert.ok(giden.length > 1 && giden.every((p) => p.length <= 1 << 20));
  assert.equal(Buffer.concat(giden).toString(), "ş".repeat(400_000));
});

test("kopunca aynı oturuma döner; oturum bu arada bittiyse yerine boş bir oturum açılmaz", SURE, async (t) => {
  const { o, baglanti, istemci, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal,tmux&oturumlar=is,oburu");
  baglanti.ac("is"); await hal("bagli");
  await sahte("ws-kes=1006");
  await olana(() => o.ilkler === 2, "yeniden bağlandı");
  assert.deepEqual([...new Set(o.adresler.map((a) => new URLSearchParams(a).get("oturum")))], ["is"]);
  assert.deepEqual(o.haller, ["baglaniyor", "bagli", "yeniden", "bagli"]);

  // Telefon arka plandayken bağlantı kopar ve oturum Mac'te biter.
  o.gorunur = false;
  await sahte("ws-kes=1006"); await hal("yeniden");
  await istemci.oturumBitir("is");
  o.gorunur = true;
  o.bekci.oneGeldi(); await hal("koptu");
  assert.deepEqual([o.son.neden, o.son.eylem], ["oturum-bitti", "liste"]);
  assert.deepEqual((await istemci.oturumlar()).oturumlar.map((x) => x.ad), ["oburu"]);
});

test("adı değişen oturum kaybolmaz: bağlıyken öğrenilir, kopukken değiştiyse yine ona dönülür", SURE, async (t) => {
  const { o, baglanti, istemci, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal,tmux&oturumlar=is,oburu");
  baglanti.ac("is"); await hal("bagli");
  await istemci.oturumAdlandir("is", "derleme");
  await olana(() => baglanti.ad === "derleme", "yeni ad söylendi");
  await sahte("ws-kes=1006");
  await olana(() => o.ilkler === 2, "yeniden bağlandı");

  // Telefon uzaktayken ad değişir, eski adı başka bir oturum alır.
  o.gorunur = false;
  await sahte("ws-kes=1006"); await hal("yeniden");
  await istemci.oturumAdlandir("derleme", "yayin");
  await istemci.oturumAc("derleme");
  o.gorunur = true;
  o.bekci.oneGeldi();
  await olana(() => o.ilkler === 3, "yeni adıyla bağlandı");
  assert.match(o.metin, /\(yayin,/, "eski addaki yabancı oturuma bağlanılmaz");
  assert.deepEqual([baglanti.ad, o.adlar], ["yayin", ["derleme", "yayin"]]);
  assert.deepEqual((await istemci.oturumlar()).oturumlar.map((x) => x.ad).sort(), ["derleme", "oburu", "yayin"], "eski adla boş oturum açılmaz");

  // Oturum bitip adı yenisine geçerse yenisi onun yerine konmaz.
  await istemci.oturumBitir("yayin"); await hal("koptu");
  assert.equal(o.son.neden, "oturum-bitti");
  await istemci.oturumAc("yayin");
  baglanti.yenidenDene();
  await olana(() => o.haller.slice(-2).join() === "yeniden,koptu", "yeniden durdu");
  assert.equal(o.son.neden, "oturum-bitti");
});

test("kimlik bildirmeyen eski Yaver'de oturum adıyla aranır; bilinmeyen ileti yok sayılır", async () => {
  let soket, liste = [{ ad: "is", kimlik: null }];
  const adlar = [], kapanan = [];
  const baglanti = terminalBaglantisiKur({
    istemci: { oturumlar: async () => ({ oturumlar: liste }) }, boyutAl: () => ({ sutun: 45, satir: 31 }), veri() {}, durum() {}, adDegisti: (ad) => adlar.push(ad),
    baglantiKur: (s) => ({ baslat() { s.sorgu(); s.bagla("wss://x/ws", { acildi() {}, kapandi: (kod) => kapanan.push(kod) }); }, kapat() {} }),
    soketAc: () => (soket = { readyState: 1, send() {}, close() {} }),
  });
  baglanti.ac("is"); await tik(1);
  soket.onopen();
  for (const data of ["", "{", "null", '{"tip":"gelecekteki"}', '{"tip":"oturum","ad":"x"}', '{"tip":"oturum","kimlik":"3-1","ad":"a b"}']) soket.onmessage({ data });
  assert.deepEqual([baglanti.ad, adlar], ["is", []]);
  liste = [];
  soket.onclose({ code: 1000 }); await tik();
  assert.deepEqual(kapanan, [1000]);
});

test("1000: Mac'ten ayrılınca oturum durur, kabuk bitince durmaz", SURE, async (t) => {
  const { o, baglanti, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal,tmux&oturumlar=is");
  baglanti.ac("is"); await hal("bagli");
  await sahte("ws-kes=1000"); await hal("koptu");
  assert.equal(o.son.neden, "ayrildi");
  baglanti.yenidenDene(); await hal("bagli");
  baglanti.gonder(Uint8Array.of(4)); await hal("koptu");
  assert.equal(o.son.neden, "oturum-bitti");
});

test("tmux'suz kabuk kopunca kendiliğinden yenisi açılmaz; kullanıcı isterse açılır", SURE, async (t) => {
  const { o, baglanti, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal");
  baglanti.ac(null); await hal("bagli");
  assert.deepEqual(o.adresler, ["sutun=45&satir=31"], "oturum adı yollanmaz");
  await sahte("ws-kes=1006"); await hal("koptu");
  assert.deepEqual([o.son.neden, o.son.dugme], ["kabuk-koptu", "Yeni Kabuk"]);
  o.bekci.oneGeldi(); await tik();
  assert.equal(o.adresler.length, 1);
  baglanti.yeniKabuk(); await hal("bagli");
  // 4401'de önce eşleşmeye bakılır; servis yalnızca yeniden başladıysa yine yeni kabuk açılmaz.
  await sahte("ws-kes=4401"); await hal("koptu");
  assert.equal(o.son.neden, "kabuk-koptu");
  assert.equal(o.ilkler, 2);
});

// ---- kapak ----

// xterm.js'in yerine geçen ekran: kendisinden istenenleri `istenen`e yazar, hâli dışarıdan verilir.
function sahteEkran({ yer, yaziBoyu, ...geri }) {
  const e = {
    ...geri, yer, boy: yaziBoyu, istenen: [], yansiyor: false, yansit(ac) { e.yansiyor = ac; }, gezdir(dx, dy) { e.istenen.push(["gezdir", dx, dy]); }, fare: true, ust: ["", ""], yukari: false, odak: false, temizlenen: 0, kapanan: 0, klavye: 0, secili: null,
    boyut: () => ({ sutun: 45, satir: 31 }), sigdir() {}, yaz() {}, odakIzle(is) { e.odakDegisti = is; }, odakta: () => e.odak, okKipi: () => false,
    temizle() { e.temizlenen += 1; }, klavyeyiKapat() { e.klavye += 1; }, kapat() { e.kapanan += 1; },
    yazildi: (metin) => geri.girdi(metin, "yazi"), yapistir: (metin) => geri.girdi(metin, "yapistirma"), yaziBoyuYap(boy) { e.boy = boy; },
    satirBoyu: () => 10, fareAcik: () => e.fare, ustSatirlar: () => e.ust.map((metin) => ({ metin, ucuRenkli: true })), yukarida: () => e.yukari, kendiGecmisi: () => true,
    alta() { e.istenen.push("alta"); e.yukari = false; }, kaydir(n) { e.istenen.push(["kaydir", n]); e.yukari = n > 0; geri.degisti(); }, tekerlek: (n, p) => e.istenen.push(["tekerlek", n, p.y]),
    hucre: (n) => n.x, sozcuk: (sira) => ({ bas: sira - 2, son: sira + 2 }), secimMetni: () => `${e.secili.bas}-${e.secili.son}`,
    sec(secim) { e.secili = secim; geri.secimDegisti(true); }, secimiKaldir() { if (e.secili) { e.secili = null; geri.secimDegisti(false); } },
  };
  return e;
}

function kapakHazirla(t, { tmux = true, oturumlar = [], gecmis, istemci = {}, ozellikler = { terminal: true }, ayarlar } = {}) {
  document = belgeKur();
  globalThis.WebSocket = class {
    constructor() { this.readyState = 1; o.soket = this; queueMicrotask(() => this.onopen()); }
    send(veri) { o.yazilan.push(typeof veri === "string" ? veri : new TextDecoder().decode(veri)); }
    close() { this.readyState = 3; }
  };
  t.after(() => { globalThis.WebSocket = AsilSoket; });
  const o = { liste: oturumlar.map((x) => ({ kimlik: `ilk-${x.ad}`, acilis: 1, bagli: 0, pencere: 1, bizim: true, ...x })), acilan: [], bitirilen: [], adlandirilan: [], kapandi: 0, gecilen: [], sorgular: [], uc: null, birakilan: 0, ekran: null, yazilan: [] };
  const sahne = kapakSahnesi({ ad: "Stüdyo", kapat() {} });
  const kapak = terminalKapagi({
    sahne, gecmis, ayarlar, mac: { ad: "Stüdyo", ozellikler }, kapakVarMi: () => true, gec: (x) => o.gecilen.push(x), kapat: () => { o.kapandi += 1; },
    istemci: {
      async oturumlar() { return { tmux, oturumlar: [...o.liste] }; },
      async oturumAc(ad = "oturum-1") { o.acilan.push(ad); o.liste.push({ ad, acilis: 9, bagli: 0, pencere: 1, bizim: true }); return ad; },
      // Gerçek servis gibi: açık bağlantıya yeni adı söyler.
      async oturumAdlandir(ad, yeni) {
        o.adlandirilan.push([ad, yeni]);
        const oturum = o.liste.find((x) => x.ad === ad);
        o.liste = o.liste.map((x) => (x === oturum ? { ...x, ad: yeni } : x));
        o.soket?.onmessage?.({ data: JSON.stringify({ tip: "oturum", kimlik: oturum.kimlik, ad: yeni }) });
      },
      async oturumBitir(ad) { o.bitirilen.push(ad); o.liste = o.liste.filter((x) => x.ad !== ad); },
      ...istemci,
    },
    // Bağlantı açılır açılmaz bağlı sayılır; gerçeği yukarıda sınandı.
    baglantiKur({ sorgu, durum, bagla }) {
      const ac = () => { o.sorgular.push(sorgu()); o.birak = bagla("wss://x", { acildi() { sahne.hal("bagli"); durum("bagli"); }, kapandi() {} }); };
      o.kopar = (ayrinti) => durum("koptu", ayrinti);
      return { baslat: ac, yenidenDene: ac, kapat() { o.birakilan += 1; o.birak?.(); } };
    },
    ekranKur: (s) => (o.ekran = sahteEkran(s)),
  });
  t.after(() => kapak.kapandi());
  const { oge } = sahne;
  return {
    o, oge, kapak,
    liste: () => oge.sinifla("oturumlar"),
    satirlar: () => oge.sinifla("oturumlar").hepsi((x) => x.classList.contains("satir-ad")).map((x) => x.textContent),
    menu(dugme = oge.sinifla("hap")) {
      dugme.olay("click");
      const satirlar = oge.hepsi((x) => x.classList.contains("menu")).at(-1).hepsi((x) => x.classList.contains("menu-satir"));
      return { metinler: satirlar.map((s) => s.textContent), sec: (m) => satirlar.find((s) => s.textContent === m).olay("click") };
    },
    dugme: (kap, metin) => oge.sinifla(kap).hepsi((x) => x.etiket === "button").find((x) => x.textContent === metin),
  };
}

test("birden çok oturum: liste, bitirme düğmesi yalnızca Yaver'inkinde, ad metin olarak", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is", acilis: 5 }, { ad: "claude", bizim: false, bagli: 1 }] });
  await tik();
  assert.deepEqual([k.oge.dataset.gorunum, k.o.sorgular.length], ["liste", 0]);
  assert.deepEqual(k.satirlar(), ["Yeni oturum", "claude", "is"]);
  const fazlalar = k.liste().hepsi((x) => x.getAttribute("aria-label")?.includes("diğer komutlar"));
  assert.deepEqual(fazlalar.map((x) => x.getAttribute("aria-label")), ["is: diğer komutlar"]);

  assert.deepEqual(k.menu(fazlalar[0]).metinler, ["Ad Ver…", "Oturumu Bitir…"]);
  k.menu(fazlalar[0]).sec("Oturumu Bitir…");
  assert.deepEqual(k.o.bitirilen, [], "sorulmadan bitirilmez");
  assert.equal(k.oge.sinifla("uyari-baslik").textContent, "“is” bitirilsin mi?");
  k.dugme("uyari", "Bitir").olay("click"); await tik();
  assert.deepEqual([k.o.bitirilen, k.satirlar()], [["is"], ["Yeni oturum", "claude"]]);
});

test("bitirilemeyen oturum listede kalır ve nedeni üstte yazar", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "a" }, { ad: "b" }], istemci: { async oturumBitir() { throw { kod: "ic-hata", mesaj: "İşlem yapılamadı. Yeniden dene." }; } } });
  await tik();
  k.menu(k.liste().hepsi((x) => x.getAttribute("aria-label")?.startsWith("a:"))[0]).sec("Oturumu Bitir…");
  k.dugme("uyari", "Bitir").olay("click"); await tik();
  assert.match(k.oge.sinifla("oturum-hatasi").textContent, /Oturum bitirilemedi.*İşlem yapılamadı/);
  assert.ok(k.satirlar().includes("a"));
});

test("tek oturum varsa doğrudan ona, hiç yoksa yenisine bağlanılır; klavyeden gelen bağlantıya gider", async (t) => {
  const tek = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  assert.deepEqual([tek.oge.dataset.gorunum, tek.o.sorgular, tek.o.acilan], ["terminal", [{ oturum: "is", sutun: 45, satir: 31 }], []]);
  assert.equal(tek.oge.sinifla("hap").textContent, "is");
  assert.equal(tek.oge.sinifla("terminal-notu").hidden, true);
  const yok = kapakHazirla(t);
  await tik();
  assert.deepEqual([yok.o.acilan, yok.o.sorgular[0].oturum], [["oturum-1"], "oturum-1"]);
});

test("tmux yoksa liste yerine kabuk ve not; menüde oturum komutu yoktur", async (t) => {
  const k = kapakHazirla(t, { tmux: false });
  await tik();
  assert.deepEqual([k.oge.dataset.gorunum, k.o.sorgular], ["terminal", [{ sutun: 45, satir: 31 }]]);
  const not = k.oge.sinifla("terminal-notu");
  assert.equal(not.hidden, false);
  assert.match(not.textContent, /Bağlantı kopunca bu kabuk kapanır\. Kalıcı oturum için .*tmux/);
  assert.deepEqual(k.menu().metinler, ["Bağlantıyı Kes"]);
  not.bul((x) => x.etiket === "button").olay("click");
  assert.equal(not.hidden, true);
});

test("hap menüsü: oturum değiştirir, listeye döner, bağlantıyı keser; bitirme yalnızca bizimkinde", async (t) => {
  const gecmis = new SahteGecmis();
  gecmis.pushState({ ekran: "kapak", veri: { ozellik: "terminal", oturum: "is" } });
  const k = kapakHazirla(t, { gecmis, oturumlar: [{ ad: "is" }, { ad: "claude", bizim: false }], ozellikler: { ekran: true } });
  await tik();
  assert.equal(k.o.sorgular[0].oturum, "is", "yenilenen sayfa aynı oturuma döner");
  assert.deepEqual(k.menu().metinler, ["is", "claude", "Oturumlar", "Yeni Oturum…", "Ekran", "Ad Ver…", "Bağlantıyı Kes", "Oturumu Bitir…"]);
  k.menu().sec("claude"); await tik();
  assert.deepEqual([k.o.sorgular.at(-1).oturum, k.o.ekran.temizlenen, gecmis.state.veri], ["claude", 1, { ozellik: "terminal", oturum: "claude" }]);
  assert.equal(k.menu().metinler.some((m) => /Ad Ver|Oturumu Bitir/.test(m)), false);
  k.menu().sec("Ekran");
  assert.deepEqual(k.o.gecilen, ["ekran"]);
  k.menu().sec("Bağlantıyı Kes");
  assert.equal(k.o.kapandi, 1);
  k.menu().sec("Oturumlar"); await tik();
  assert.deepEqual([k.oge.dataset.gorunum, gecmis.state.veri.oturum, k.oge.sinifla("hap").textContent], ["liste", undefined, "Stüdyo"]);
});

test("oturum bitince düğme listeye götürür; klavye kapanır, boş liste yeni oturum önerir", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  k.o.liste = [];
  k.o.kopar(kapanisYorumla(1000, "terminal"));
  assert.match(k.oge.sinifla("kapak-ileti").textContent, /^Oturum bitti“is” artık açık değil\.Oturumlar$/);
  assert.equal(k.o.ekran.klavye, 1);
  k.dugme("kapak-ileti", "Oturumlar").olay("click"); await tik();
  assert.match(k.liste().textContent, /Açık oturum yok.*Yeni Oturum$/);
  assert.equal(k.oge.sinifla("kapak-ileti").textContent, "");
});

test("yeni oturum: ad hazır gelir, yanlış ad yola çıkmaz, sunucunun reddi alanın altında yazar", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "oturum-1" }, { ad: "b" }], istemci: { async oturumAc(ad) { k.o.acilan.push(ad); if (ad === "dolu") throw { kod: "oturum-var", mesaj: "Bu adda bir oturum zaten var." }; return ad; } } });
  await tik();
  k.liste().hepsi((x) => x.classList.contains("satir-vurgulu"))[0].olay("click");
  const alan = k.oge.sinifla("alan"), form = k.oge.bul((x) => x.etiket === "form"), hata = () => k.oge.sinifla("alan-hatasi").textContent;
  assert.equal(alan.value, "oturum-2");
  assert.deepEqual(["autocapitalize", "autocorrect", "spellcheck"].map((a) => alan.getAttribute(a)), ["none", "off", "false"]);
  alan.value = "çok iş"; form.olay("submit"); await tik();
  assert.match(hata(), /Türkçe harf/);
  alan.value = "dolu"; form.olay("submit"); await tik();
  assert.deepEqual([k.o.acilan, hata()], [["dolu"], "Bu adda bir oturum zaten var."]);
  alan.value = "yeni"; form.olay("submit"); form.olay("submit"); await tik();
  assert.deepEqual([k.o.acilan, k.o.sorgular.at(-1).oturum], [["dolu", "yeni"], "yeni"], "ikinci basış yok sayılır");
});

test("ad verme: listede eski ad seçili gelir, reddedilirse sayfa açık kalır, değişince liste yenilenir", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }, { ad: "b" }] });
  await tik();
  const fazla = k.liste().hepsi((x) => x.getAttribute("aria-label") === "is: diğer komutlar")[0];
  k.menu(fazla).sec("Ad Ver…");
  const alan = k.oge.sinifla("alan"), form = k.oge.bul((x) => x.etiket === "form"), hata = () => k.oge.sinifla("alan-hatasi").textContent;
  assert.deepEqual([k.oge.sinifla("sayfa-baslik").textContent, alan.value], ["Oturuma Ad Ver", "is"]);
  alan.value = "b"; form.olay("submit"); await tik();
  assert.match(hata(), /zaten var/);
  alan.value = "derleme"; form.olay("submit"); form.olay("submit"); await tik();
  assert.deepEqual([k.o.adlandirilan, k.satirlar()], [[["is", "derleme"]], ["Yeni oturum", "b", "derleme"]]);
});

test("ad verme: açık oturumda hap ve geçmiş yeni adı alır; değişmeyen ad yola çıkmaz", async (t) => {
  const gecmis = new SahteGecmis();
  gecmis.pushState({ ekran: "kapak", veri: { ozellik: "terminal" } });
  const k = kapakHazirla(t, { gecmis, oturumlar: [{ ad: "is" }] });
  await tik();
  const gonder = async (ad) => {
    k.menu().sec("Ad Ver…");
    const form = k.oge.hepsi((x) => x.etiket === "form").at(-1);
    form.sinifla("alan").value = ad; form.olay("submit"); await tik();
  };
  await gonder("is");
  assert.deepEqual(k.o.adlandirilan, []);
  await gonder("derleme");
  assert.deepEqual([k.o.adlandirilan, k.oge.sinifla("hap").textContent, gecmis.state.veri.oturum], [[["is", "derleme"]], "derleme", "derleme"]);
  assert.ok(k.menu().metinler.includes("derleme"), "menü de yenilenir");
  assert.equal(k.o.sorgular.length, 1, "bağlantı kopmaz");
});

test("satıra basılı tutunca menüsü açılır; kaydırınca açılmaz, kalkan parmak satırı açmaz", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }, { ad: "claude", bizim: false }] });
  await tik();
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const satir = (ad) => k.liste().hepsi((x) => x.classList.contains("satir") && x.sinifla("satir-ad")?.textContent === ad)[0];
  const menu = () => k.oge.hepsi((x) => x.classList.contains("menu")).length;
  let engellenen = 0;
  const dokun = (hedef, tur, x = 10, y = 10) => hedef.olay(tur, { touches: tur === "touchend" ? [] : [{ clientX: x, clientY: y }], preventDefault() { engellenen += 1; } });

  dokun(satir("is"), "touchstart"); t.mock.timers.tick(300); dokun(satir("is"), "touchend"); t.mock.timers.tick(500);
  assert.deepEqual([menu(), engellenen], [0, 0], "kısa dokunuş satırı açar");
  dokun(satir("is"), "touchstart"); dokun(satir("is"), "touchmove", 10, 40); t.mock.timers.tick(600);
  assert.equal(menu(), 0);
  dokun(satir("is"), "touchstart"); dokun(satir("is"), "touchmove", 12, 12); t.mock.timers.tick(500);
  assert.equal(menu(), 1);
  // Android aynı basışta ayrıca `contextmenu` yollar.
  dokun(satir("is"), "contextmenu"); dokun(satir("is"), "touchend");
  assert.deepEqual([menu(), engellenen], [1, 2]);
  satir("is").olay("contextmenu");
  assert.equal(menu(), 2, "farede sağ tık");
  dokun(satir("claude"), "touchstart"); t.mock.timers.tick(600);
  assert.equal(menu(), 2, "Yaver'in açmadığı oturumun menüsü yoktur");
});

test("liste alınamazsa neden yazar ve yeniden denenir; kapanan kapak geç yanıtla dirilmez", async (t) => {
  let deneme = 0, ver;
  const k = kapakHazirla(t, { istemci: { oturumlar() { deneme += 1; return deneme === 1 ? Promise.reject({ kod: "ulasilamadi", mesaj: "Mac’ine ulaşılamadı." }) : new Promise((coz) => { ver = coz; }); } } });
  await tik();
  assert.match(k.oge.sinifla("kapak-ileti").textContent, /^Oturumlar alınamadıMac’ine ulaşılamadı\.Yeniden Dene$/);
  k.dugme("kapak-ileti", "Yeniden Dene").olay("click");
  k.kapak.kapandi();
  ver({ tmux: true, oturumlar: [{ ad: "is", bizim: true }] }); await tik();
  assert.deepEqual([deneme, k.o.sorgular.length, k.o.ekran], [2, 0, null]);
});

test("kapanınca bağlantı ve xterm.js bırakılır", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  const once = k.o.birakilan;
  k.kapak.kapandi();
  assert.deepEqual([k.o.birakilan > once, k.o.ekran.kapanan], [true, 1]);
});

// ---- telefon kullanımı ----

const parmak = (k, tur, ...noktalar) => k.o.ekran.yer.olay(tur, { touches: noktalar.map(([clientX, clientY]) => ({ clientX, clientY })), timeStamp: (k.an = (k.an ?? 0) + 10), preventDefault() { k.engellendi = true; } });
const surukle = (k, bas, ...ara) => { parmak(k, "touchstart", bas); for (const n of ara) parmak(k, "touchmove", n); k.an += 500; parmak(k, "touchend"); };
const tus = (k, etiket) => k.oge.bul((x) => x.classList.contains("tus") && x.getAttribute("aria-label").startsWith(etiket));

test("tuş satırı: esc ve oklar gider, ⌃ sonraki harfle birleşir, yapıştırılanla birleşmez", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  const { ekran, yazilan } = k.o;
  for (const e of ["Escape", "Tab", "Sol ok", "Dik"]) tus(k, e).olay("click");
  assert.deepEqual(yazilan.splice(0), ["\x1b", "\t", "\x1b[D", "|"]);
  tus(k, "Control").olay("click");
  ekran.girdi("\x1b]11;rgb:0000/0000/0000\x1b\\", "rapor");
  ekran.girdi("c", "yazi"); ekran.girdi("c", "yazi");
  assert.deepEqual(yazilan.splice(0).slice(1), ["\x03", "c"], "programa giden yanıt ⌃'yi harcamaz");
  tus(k, "Control").olay("click"); tus(k, "Sağ ok").olay("click");
  tus(k, "Control").olay("click"); ekran.girdi("c", "yapistirma");
  assert.deepEqual(yazilan.splice(0), ["\x1b[1;5C", "c"]);
  const sabit = k.oge.sinifla("tus-sabit");
  assert.equal(sabit.hidden, true);
  ekran.odak = true; ekran.odakDegisti();
  assert.equal(sabit.hidden, false);
  tus(k, "Klavyeyi").olay("click");
  assert.equal(ekran.klavye, 1);
});

test("tmux geçmişi: parmak tekerleğe çevrilir, düğme ve yazmak kipten çıkar", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  const { ekran, yazilan } = k.o, asagi = k.oge.sinifla("terminal-asagi");
  ekran.fare = false;
  surukle(k, [50, 100], [50, 120], [50, 200]);
  assert.deepEqual([yazilan.splice(0), ekran.istenen.splice(0)], [['{"tip":"fare"}'], []], "fare kapalıysa bir kez istenir");
  ekran.fare = true;
  surukle(k, [50, 100], [50, 112], [50, 212]);
  assert.deepEqual(ekran.istenen.splice(0).map(([ad, n]) => [ad, n]), [["tekerlek", 1], ["tekerlek", 2]], "ilk adım kısa, sonrakiler beş satır");
  assert.equal(asagi.hidden, true);
  ekran.ust = ["214     18:49 [10/291]", ""]; ekran.degisti();
  assert.equal(asagi.hidden, false);
  ekran.girdi("\x1b[<64;5;9M", "rapor");
  assert.deepEqual([yazilan.splice(0), asagi.hidden], [["\x1b[<64;5;9M"], false], "kaydırmanın kendi raporu kipten çıkarmaz");
  ekran.girdi("l", "yazi"); ekran.girdi("s", "yazi");
  assert.deepEqual([yazilan.splice(0), asagi.hidden], [["q", "l", "s"], true], "yazılan tmux'a değil kabuğa gider");
  surukle(k, [50, 100], [50, 112]); ekran.degisti();
  asagi.olay("click");
  assert.deepEqual(yazilan.splice(0), ["q"]);

  surukle(k, [50, 100], [50, 112]); ekran.degisti();
  surukle(k, [50, 300], [50, 290], [50, 190]);
  ekran.girdi("x", "yazi");
  assert.deepEqual(yazilan.splice(0), ["x"], "en alta inince tmux kipten kendisi çıkar, q kabuğa düşmez");
});

test("klavyeden bilerek girilen geçmiş kipine dokunulmaz; bağlanınca bulunan ve oturumdan çıkarken kalan kapatılır", async (t) => {
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }, { ad: "b" }] });
  await tik();
  k.liste().hepsi((x) => x.classList.contains("satir"))[1].olay("click"); await tik();
  const { ekran, yazilan } = k.o;
  ekran.girdi("a", "yazi");
  ekran.ust = ["x [3/40]", ""]; ekran.degisti();
  ekran.girdi("k", "yazi");
  assert.deepEqual(yazilan.splice(0), ["a", "k"]);
  k.o.soket.onmessage({ data: new Uint8Array([65]).buffer }); ekran.degisti();
  ekran.girdi("k", "yazi");
  assert.deepEqual(yazilan.splice(0), ["q", "k"]);
  surukle(k, [50, 100], [50, 112]); ekran.degisti();
  k.menu().sec("Oturumlar"); await tik();
  assert.deepEqual(yazilan, ["q"]);
});

test("tmux yokken xterm.js'in kendi geçmişi kayar", async (t) => {
  const k = kapakHazirla(t, { tmux: false });
  await tik();
  const { ekran, yazilan } = k.o, asagi = k.oge.sinifla("terminal-asagi");
  surukle(k, [50, 100], [50, 130]);
  assert.deepEqual(ekran.istenen.splice(0), [["tekerlek", 1, 100]], "fareyi isteyen program kendisi kaydırır");
  ekran.fare = false;
  surukle(k, [50, 100], [50, 130]);
  assert.deepEqual([ekran.istenen.splice(0), asagi.hidden], [[["kaydir", 3]], false]);
  asagi.olay("click");
  assert.deepEqual([ekran.istenen.splice(0), asagi.hidden, yazilan], [["alta"], true, []]);
});

test("yansıtılan terminal: geçmişteki pencere doğrudan açılır, parmak her yöne gezdirir, menüsünde oturum komutu yoktur", async (t) => {
  const gosterilen = [];
  const gecmis = new SahteGecmis();
  gecmis.replaceState({ ekran: "kapak", veri: { ozellik: "terminal", pencere: { id: "pencere-ttys001-5", ad: "Giriş hatası" } } }, "");
  const k = kapakHazirla(t, { gecmis, oturumlar: [{ ad: "is" }], ozellikler: { terminal: true, ekran: true }, istemci: { async ajanGoster(id) { gosterilen.push(id); throw new Error("yanıt yok"); } } });
  await tik();
  const { ekran, sorgular, yazilan } = k.o;
  assert.deepEqual(sorgular, [{ pencere: "pencere-ttys001-5" }], "boyut yollanmaz: o, Mac'teki pencerenindir");
  assert.equal(ekran.yansiyor, true);
  assert.match(k.oge.sinifla("hap").textContent, /Giriş hatası/);
  assert.equal(k.oge.sinifla("terminal-notu").hidden, true, "tmux önerilmez");
  surukle(k, [50, 100], [70, 90]);
  assert.deepEqual(ekran.istenen.splice(0), [["gezdir", 20, 0], ["gezdir", 0, -10]]);
  ekran.girdi("a", "yazi");
  assert.deepEqual(yazilan.splice(0), ["a"]);

  assert.deepEqual(k.menu().metinler, ["Oturumlar", "Ekranda Aç", "Bağlantıyı Kes"]);
  k.menu().sec("Ekranda Aç"); await tik();
  assert.deepEqual([gosterilen, k.o.gecilen], [["pencere-ttys001-5"], ["ekran"]], "öne getirilemese de ekran açılır");

  k.menu().sec("Oturumlar"); await tik();
  assert.equal(gecmis.state.veri.pencere, undefined, "sayfa yenilenirse pencereye değil listeye dönülür");
  k.liste().hepsi((x) => x.classList.contains("satir")).find((x) => x.sinifla("satir-ad")?.textContent === "is").olay("click"); await tik();
  assert.equal(ekran.yansiyor, false, "tmux oturumu yine telefona sığar");
  assert.equal(sorgular.at(-1).oturum, "is");
});

test("yansıtılan terminal, sahte servisle: yazılan gider, kopunca kendiliğinden döner, kapanınca söyler", SURE, async (t) => {
  const { o, baglanti, sahte, hal } = await baglantiHazirla(t, "ozellik=terminal&pencereler=claude:site:iTerm:3:Giriş,vim:yaver:Orca:4");
  baglanti.ac(null, { yansit: "pencere-ttys000-100" });
  await hal("bagli");
  assert.deepEqual(o.adresler, ["pencere=pencere-ttys000-100"]);
  assert.match(o.metin, /\x1b\[8;78;120t/);
  baglanti.boyutDegisti();
  baglanti.gonder("ls");
  await olana(() => /\$ ls\x1b\[K/.test(o.metin), "yankı");
  await sahte("ws-kes=1006");
  await olana(() => o.ilkler === 2 && o.adresler.length === 2 && o.haller.at(-1) === "bagli", "kopan yansıma geri gelir");
  baglanti.gonder("\x04");
  await hal("koptu");
  assert.deepEqual([o.son.baslik, o.son.dugme], ["Terminal kapandı", null]);

  for (const [kod, neden] of [[4470, "iterm-izni-bekleniyor"], [4471, "iterm-izni-yok"], [4472, "iterm-api-kapali"], [4473, "pencere-yok"]]) {
    await sahte(`pencere-kapat=${kod}`);
    baglanti.ac(null, { yansit: "pencere-ttys001-101" });
    await olana(() => o.son?.neden === neden, neden);
    assert.deepEqual([o.son.dugme, o.son.eylem], ["Yeniden Dene", "yeniden"]);
  }
});

test("yazı boyu: gerçek depoda saklanır, 10-20 arasında kalır; kayıt yoksa 13'tür", async (t) => {
  const depo = depoKur(new SahteSaklama());
  const ayarlar = { oku: depo.ayarOku, yaz: depo.ayarYaz };
  const ilk = kapakHazirla(t, { ayarlar, oturumlar: [{ ad: "is" }] });
  await tik();
  assert.equal(ilk.o.ekran.boy, 13);
  depo.ayarYaz("terminalYazi", 19);
  const k = kapakHazirla(t, { ayarlar, oturumlar: [{ ad: "is" }] });
  await tik();
  assert.equal(k.o.ekran.boy, 19);
  tus(k, "Yazı boyu").olay("click");
  for (let i = 0; i < 3; i++) tus(k, "Yazıyı büyüt").olay("click");
  assert.deepEqual([k.o.ekran.boy, depo.ayarOku("terminalYazi"), k.oge.sinifla("tus-metni").textContent], [20, 20, "20"]);
  tus(k, "Bitti").olay("click");
  assert.ok(tus(k, "Escape"));
  parmak(k, "touchstart", [100, 100], [200, 100]); parmak(k, "touchmove", [125, 100], [195, 100]); parmak(k, "touchmove", [150, 100], [170, 100]); parmak(k, "touchend");
  assert.deepEqual([k.o.ekran.boy, depo.ayarOku("terminalYazi")], [10, 10]);
});

test("seçim üst şeridi değiştirir; pano yalnızca dokununca okunur ve yazılır", async (t) => {
  const pano = { okunan: 0, yazilan: [], icerik: "", async readText() { this.okunan += 1; if (this.icerik === null) throw new Error("izin yok"); return this.icerik; }, async writeText(m) { this.yazilan.push(m); } };
  Object.defineProperty(globalThis.navigator, "clipboard", { value: pano, configurable: true });
  t.after(() => { delete globalThis.navigator.clipboard; });
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const k = kapakHazirla(t, { oturumlar: [{ ad: "is" }] });
  await tik();
  const serit = k.oge.sinifla("secim-seridi");
  parmak(k, "touchstart", [50, 100]); t.mock.timers.tick(500); parmak(k, "touchmove", [90, 100]); parmak(k, "touchmove", [70, 100]); parmak(k, "touchend");
  assert.deepEqual([serit.hidden, k.o.ekran.secili, k.oge.dataset.secim], [false, { bas: 48, son: 70 }, ""]);
  parmak(k, "touchstart", [72, 100]); parmak(k, "touchmove", [90, 100]); parmak(k, "touchend");
  assert.deepEqual(k.o.ekran.secili, { bas: 48, son: 90 });
  k.dugme("secim-seridi", "Kopyala").olay("click"); await tik();
  assert.deepEqual([pano.yazilan, serit.hidden, k.oge.dataset.secim, pano.okunan], [["48-90"], true, undefined, 0]);
  assert.match(document.body.sinifla("bildirim").textContent, /Kopyalandı/);

  pano.icerik = "ls\npwd"; tus(k, "Yapıştır").olay("click"); await tik();
  assert.deepEqual([k.o.yazilan.splice(0), pano.okunan], [["ls\npwd"], 1]);
  pano.icerik = null; tus(k, "Yapıştır").olay("click"); await tik();
  assert.deepEqual(k.o.yazilan, [], "vazgeçilen yapıştırma hata sayılmaz");
});

test("görünen yer çok kısaysa tuş satırı terminale yer bırakır", async (t) => {
  const { telefonKullanimiKur } = await import("../web/js/terminal/telefon-kullanimi.js");
  const gorunen = Object.assign(new Oge("pencere"), { height: 390 });
  const sahne = kapakSahnesi({ ad: "x", kapat() {} });
  const yer = new Oge("div");
  const kullanim = telefonKullanimiKur({ sahne, yer, gorunen, ekran: sahteEkran({ yer, secimDegisti() {} }), baglanti: { ad: "is" }, gonder() {} });
  assert.equal(sahne.oge.dataset.dar, undefined);
  gorunen.height = 78; gorunen.olay("resize");
  assert.equal(sahne.oge.dataset.dar, "");
  gorunen.height = 390; gorunen.olay("resize");
  assert.equal(sahne.oge.dataset.dar, undefined);
  kullanim.kapat();
  gorunen.height = 78; gorunen.olay("resize");
  assert.equal(sahne.oge.dataset.dar, undefined);
});

test("sonradan açılan özelliklerin stilleri de önden getirilir", async (t) => {
  const { kapaklariHazirla } = await import("../web/js/ekranlar/kayit.js");
  const { stiller } = await import("../web/js/ekranlar/terminal.js");
  const istenen = [];
  t.mock.method(globalThis, "fetch", async (yol) => { istenen.push(yol); return new Response(""); });
  await kapaklariHazirla();
  assert.ok(stiller.length === 2 && stiller.every((s) => istenen.includes(s)), String(istenen));
});
