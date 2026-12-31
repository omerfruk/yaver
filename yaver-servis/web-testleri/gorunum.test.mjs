// Ekrandan bağımsız arayüz parçaları: yerleştirme, kapak sahnesi, menü.
import { test } from "node:test";
import assert from "node:assert/strict";
import { belgeKur, Oge } from "./sahte-dom.mjs";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { cocuklariEsitle, kaydirarakDegistir } = await import("../web/js/gorunum/yerlestir.js");
const { sahneKur } = await import("../web/js/gorunum/sahne.js");
const { kapakEkrani } = await import("../web/js/gorunum/kapak.js");
const { menuAc } = await import("../web/js/gorunum/menu.js");
const { uyariAc } = await import("../web/js/gorunum/uyari.js");
const { baglantiBekcisiKur } = await import("../web/js/cekirdek/baglanti-bekcisi.js");
const tik = () => new Promise((t) => setImmediate(t));

test("yerinde duran öğe belgeden hiç çıkmaz; basılı düğme parmağın altından gitmez", () => {
  const kap = new Oge("div");
  const [a, b, c, d] = ["a", "b", "c", "d"].map((e) => new Oge(e));
  kap.append(a, b, c);
  const tasinan = [];
  const asil = kap.insertBefore.bind(kap);
  kap.insertBefore = (o, once) => { tasinan.push(o.etiket); asil(o, once); };
  cocuklariEsitle(kap, [a, b, c]);
  assert.deepEqual(tasinan, []);
  cocuklariEsitle(kap, [a, d, c]);
  assert.deepEqual([kap.children.map((o) => o.etiket), tasinan], [["a", "d", "c"], ["d"]]);
  cocuklariEsitle(kap, []);
  assert.equal(kap.children.length, 0);
});

test("yeri değişen öğe eski yerinden kayar; ilk kez görünen bölüm kaymaz", () => {
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => "" });
  const kaymalar = [];
  const kur = (ad, yer) => Object.assign(new Oge("section"), { yer, getBoundingClientRect() { return { top: this.hidden ? 0 : this.yer }; }, animate: ([bas]) => kaymalar.push([ad, bas.transform]) });
  const [duran, kayan, yeni] = [kur("duran", 100), kur("kayan", 300), kur("yeni", 300)];
  yeni.hidden = true;
  kaydirarakDegistir(() => [duran, kayan, yeni], () => { yeni.hidden = false; kayan.yer = 500; });
  assert.deepEqual(kaymalar, [["kayan", "translateY(-200px)"]]);
});

function sahneHazirla(modul) {
  const kok = new Oge("div");
  const olay = { kurulan: 0, acilan: 0, kapanan: 0, uc: null, birakilan: 0, ozellikKapandi: 0, kapakKurulan: 0, altAcilan: 0, altKapanan: 0 };
  // Dosyalar ve Pano gibi: kapakla aynı adı taşır ama kapak değildir.
  const altEkran = () => {
    const oge = new Oge("section");
    oge.dataset.zemin = "zemin";
    return { oge, acildi: () => { olay.altAcilan += 1; }, kapandi: () => { olay.altKapanan += 1; } };
  };
  const listeEkrani = () => {
    olay.kurulan += 1;
    const oge = new Oge("section");
    oge.dataset.zemin = "manzara";
    return { oge, acildi: () => { olay.acilan += 1; }, kapandi: () => { olay.kapanan += 1; } };
  };
  const goster = sahneKur({
    kok,
    ekranlar: {
      maclerim: listeEkrani,
      kapak: ({ veri }) => (veri.ozellik === "dosya" ? altEkran() : (olay.kapakKurulan += 1) && kapakEkrani({
        kapat: () => {},
        yukle: modul ?? (async () => ({
          kapakBaslat({ sahne, baglantiKur }) {
            sahne.icerik.append(new Oge("canvas"));
            baglantiKur({ bagla: (_, uc) => { olay.uc = uc; return () => { olay.birakilan += 1; }; } }).baslat();
            return { kapandi: () => { olay.ozellikKapandi += 1; } };
          },
        })),
        baglam: {
          mac: { ad: "Stüdyo" },
          baglantiKur: (s) => baglantiBekcisiKur({ tur: "ekran", adresAl: async () => "wss://x", kimlikSor: async () => ({}), ...s }),
        },
      })),
    },
  });
  return { kok, olay, goster };
}

test("kapak listeyi sökmeden üstüne açılır; kapanınca aynı liste durur, bağlantı bırakılır", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { kok, olay, goster } = sahneHazirla();
  goster("maclerim", null, "yok", 0);
  const liste = kok.children[0];
  goster("kapak", {}, "ileri", 1);
  await tik(); await tik();
  const kapak = kok.children[1];
  assert.deepEqual([kok.children[0], liste.inert, olay.kapanan], [liste, true, 1], "altta kalan liste yoklamayı bırakır");
  assert.equal(kapak.dataset.zemin, "kapak");
  assert.match(kapak.sinifla("hap").textContent, /Bağlanıyor…/);
  olay.uc.acildi();
  assert.equal(kapak.sinifla("hap").textContent, "Stüdyo");
  assert.equal(kapak.dataset.hal, "bagli");

  goster("maclerim", null, "geri", 0);
  t.mock.timers.tick(300);
  assert.deepEqual([kok.children.length, kok.children[0], liste.inert, olay.kurulan, olay.acilan], [1, liste, false, 1, 2]);
  assert.deepEqual([olay.birakilan, olay.ozellikKapandi], [1, 1]);
});

test("kapaktan açılan alt ekran kapağı kapatmaz: bağlantı sürer, geri gelince aynı kapak yerindedir", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { kok, olay, goster } = sahneHazirla();
  goster("maclerim", null, "yok", 0);
  goster("kapak", { ozellik: "ekran" }, "ileri", 1);
  await tik(); await tik();
  olay.uc.acildi();
  const [liste, kapak] = kok.children;
  const tuval = kapak.sinifla("kapak-icerik").bul((o) => o.etiket === "canvas");

  goster("kapak", { ozellik: "dosya" }, "ileri", 2);
  const alt = kok.children[2];
  assert.deepEqual(kok.children.slice(0, 2), [liste, kapak], "liste ve kapak sökülmez");
  assert.deepEqual([kapak.inert, alt.classList.contains("kapak-ustu"), alt.classList.contains("kapak-ustu-geliyor"), olay.altAcilan], [true, true, true, 1]);
  assert.deepEqual([olay.birakilan, olay.ozellikKapandi, kapak.dataset.hal], [0, 0, "bagli"], "bağlantı açık kalır");

  goster("kapak", { ozellik: "ekran" }, "geri", 1);
  assert.deepEqual([kapak.inert, olay.altKapanan, alt.classList.contains("kapak-ustu-gidiyor")], [false, 1, true]);
  t.mock.timers.tick(670);
  assert.deepEqual(kok.children, [liste, kapak]);
  assert.equal(kapak.sinifla("kapak-icerik").bul((o) => o.etiket === "canvas"), tuval, "görüntü yerinde");
  assert.deepEqual([olay.kapakKurulan, olay.birakilan, olay.ozellikKapandi], [1, 0, 0], "kapak yeniden kurulmaz, bağlantı kopmaz");

  // Alt ekran açıkken başka yere gidilirse (eşleşme kalktı) ikisi de kapanır.
  goster("kapak", { ozellik: "dosya" }, "ileri", 2);
  goster("maclerim", null, "geri", 0);
  t.mock.timers.tick(670);
  assert.deepEqual([kok.children, liste.inert], [[liste], false]);
  assert.deepEqual([olay.altAcilan, olay.altKapanan, olay.birakilan, olay.ozellikKapandi], [2, 2, 1, 1]);
});

test("kopan bağlantıda içerik yerinde kalır, neden ve düğme ortada yazar", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { kok, olay, goster } = sahneHazirla();
  goster("kapak", {}, "yok", 1);
  await tik(); await tik();
  const kapak = kok.children[0];
  olay.uc.acildi();
  olay.uc.kapandi(4503); await tik();
  assert.equal(kapak.dataset.hal, "koptu");
  assert.ok(kapak.sinifla("kapak-icerik").bul((o) => o.etiket === "canvas"), "son görüntü durur");
  assert.match(kapak.sinifla("kapak-ileti").textContent, /^Ekran Paylaşma kapalı.*Yeniden Dene$/);
  kapak.sinifla("kapak-ileti").sinifla("dugme").olay("click");
  assert.equal(kapak.sinifla("kapak-ileti").textContent, "");
  assert.match(kapak.sinifla("hap").textContent, /Yeniden bağlanıyor…/);
});

test("dosyası yüklenemeyen kapak nedenini söyler, yeniden denenebilir", async () => {
  let deneme = 0;
  const { kok, goster } = sahneHazirla(async () => { deneme += 1; throw new Error("ağ yok"); });
  goster("kapak", {}, "yok", 1);
  await tik();
  const ileti = kok.children[0].sinifla("kapak-ileti");
  assert.match(ileti.textContent, /^Açılamadı/);
  ileti.sinifla("dugme").olay("click"); await tik();
  assert.equal(deneme, 2);
});

test("menü: seçim işi yapar ve kapanır, dışına dokunmak yalnızca kapatır", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const cati = new Oge("div"); cati.className = "ekran";
  const dugme = new Oge("button"); cati.append(dugme);
  const yapilan = [];
  const ac = () => { menuAc(dugme, [[{ metin: "<b>claude</b>", secili: true, bas: () => yapilan.push("claude") }, null], [{ metin: "Bağlantıyı kes", simge: "kes", yikici: true, bas: () => yapilan.push("kes") }]]); return cati.sinifla("katman"); };
  let katman = ac();
  assert.equal(dugme.getAttribute("aria-expanded"), "true");
  const satirlar = katman.hepsi((o) => o.classList.contains("menu-satir"));
  assert.deepEqual(satirlar.map((s) => [s.textContent, s.getAttribute("role"), s.getAttribute("aria-checked")]), [["<b>claude</b>", "menuitemradio", "true"], ["Bağlantıyı kes", "menuitem", null]]);
  satirlar[1].olay("click");
  t.mock.timers.tick(200);
  assert.deepEqual([yapilan, cati.sinifla("katman"), dugme.getAttribute("aria-expanded")], [["kes"], null, null]);
  katman = ac();
  katman.olay("click");
  t.mock.timers.tick(200);
  assert.deepEqual([yapilan, cati.sinifla("katman")], [["kes"], null]);
});

test("menü ortadaki düğmenin altında ortalanır, kenardakinin kenarına yaslanır; ekrana sığar", () => {
  const ac = (yer, secenek) => {
    const cati = new Oge("div"); cati.className = "ekran";
    const dugme = new Oge("button"); cati.append(dugme);
    dugme.getBoundingClientRect = () => ({ height: 44, bottom: yer.top + 44, right: yer.left + yer.width, ...yer });
    menuAc(dugme, [[{ metin: "Yenile", bas() {} }]], secenek);
    return cati.sinifla("menu");
  };
  const orta = ac({ left: 146, width: 100, top: 50 }), sag = ac({ left: 337, width: 44, top: 50 }), alt = ac({ left: 12, width: 44, top: 780 });
  assert.deepEqual([orta, sag, alt].map((m) => m.classList.contains("menu-ortada")), [true, false, false]);
  assert.deepEqual([orta.ozellikler.get("right"), sag.ozellikler.get("right"), alt.ozellikler.get("left")], [undefined, "12px", "12px"]);
  const yan = ac({ left: 337, width: 44, top: 780 }, { yanda: true });
  assert.deepEqual([yan.ozellikler.get("right"), yan.ozellikler.get("bottom")], [`${393 - 337 + 8}px`, `${852 - 824}px`], "dikey çubuğun yanında");
  assert.deepEqual([orta.ozellikler.get("--menu-yeri"), alt.ozellikler.get("--menu-yeri")], [`${852 - 94 - 16}px`, `${780 - 16}px`]);
});

test("uyarı: eylem bir kez çalışır, Vazgeç çalıştırmaz; adı metin olarak basar", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const kok = new Oge("div"); kok.className = "ekran";
  let yapilan = 0;
  const ac = () => {
    uyariAc({ baslik: "“<b>x</b>” bitirilsin mi?", metin: "Geri alınamaz.", eylem: "Bitir", bas: () => { yapilan += 1; }, kok });
    const [vazgec, bitir] = kok.sinifla("uyari-dugmeler").children;
    return { vazgec, bitir };
  };
  let d = ac();
  assert.equal(kok.sinifla("katman").getAttribute("role"), "alertdialog");
  assert.equal(kok.sinifla("uyari-baslik").textContent, "“<b>x</b>” bitirilsin mi?");
  d.vazgec.olay("click"); t.mock.timers.tick(200);
  assert.deepEqual([yapilan, kok.sinifla("katman")], [0, null]);
  d = ac();
  d.bitir.olay("click"); d.bitir.olay("click"); t.mock.timers.tick(200);
  assert.deepEqual([yapilan, kok.sinifla("katman")], [1, null]);
});

test("hapta bağlıyken verilen ad, bağlı değilken durum yazar", async () => {
  const { kapakSahnesi } = await import("../web/js/gorunum/kapak.js");
  const sahne = kapakSahnesi({ ad: "Stüdyo", kapat() {} });
  const hap = () => sahne.oge.sinifla("hap").textContent;
  sahne.adYaz("sunucu");
  assert.match(hap(), /Bağlanıyor…/);
  sahne.hal("bagli");
  assert.equal(hap(), "sunucu");
  sahne.adYaz("claude");
  assert.equal(hap(), "claude");
});
