// Cihaz çizimleri, tür seçimi, kartın görünüm kipleri ve manzara zemini.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { belgeKur } from "./sahte-dom.mjs";

globalThis.document = belgeKur();
const { cihazTuru, cizimAdi } = await import("../web/js/cekirdek/cihaz-turu.js");
const { cihazKarti, macSatiri } = await import("../web/js/gorunum/cihaz-karti.js");
const { ekran, TEMALAR } = await import("../web/js/gorunum/sahne.js");

const oku = (yol) => readFileSync(new URL(`../web/${yol}`, import.meta.url), "utf8");
const ikonlar = oku("ikonlar.svg");
const cizili = (kart) => kart.sinifla("kart-sahne").bul((o) => o.etiket === "use").getAttribute("href");

test("cihaz türü addan ve ağ adından sezilir; sezilemeyen Mac bir modele benzetilmez", () => {
  const tur = (ad, dnsAdi = "ornek-mac.tail1234.ts.net") => cihazTuru({ ad, dnsAdi });
  assert.deepEqual(["MacBook Air", "Ofis MBP", "İş Dizüstü", "ev laptop"].map((a) => tur(a)), Array(4).fill("dizustu"));
  assert.deepEqual(["Mac mini", "MİNİ sunucu", "macmini-salon"].map((a) => tur(a)), Array(3).fill("mini"));
  assert.deepEqual(["Stüdyo", "Mac Studio", "STUDYO", "Mac Pro"].map((a) => tur(a)), Array(4).fill("studyo"));
  assert.deepEqual(["iMac", "Salon İMAC", "Masaüstü"].map((a) => tur(a)), Array(3).fill("masaustu"));
  assert.deepEqual(["Örnek Mac", "Ev", "", undefined, "Minik", "Fuar"].map((a) => tur(a)), Array(6).fill("genel"));
  assert.equal(tur("MacBook Pro"), "dizustu", "“Pro” tek başına stüdyo kutusu demek değildir");
  assert.equal(tur("Ev", "ev-macbook-air.tail1234.ts.net"), "dizustu", "ad bir şey söylemiyorsa ağ adına bakılır");
  assert.equal(tur("Ev", "ev.macbook-tailnet.ts.net"), "genel", "tailnet'in adı Mac'in türünü söylemez");
  // Türkçe ad ekleri, macOS'un türettiği ağ adları ve bitişik model yazımları.
  assert.deepEqual(["Ömer’in MacBook Air’i", "Ömer MacBook Pro'su", "MacBookPro18,3", "Taşınabilir"].map((a) => tur(a)), Array(4).fill("dizustu"));
  assert.deepEqual(["Ömer Mac mini’si", "Macmini9,1"].map((a) => tur(a)), Array(2).fill("mini"));
  assert.deepEqual(["MacStudio", "MacPro7,1", "Ömer’in Mac Studio’su"].map((a) => tur(a)), Array(3).fill("studyo"));
  assert.equal(tur("iMac21,1"), "masaustu");
  assert.equal(tur("Ev", "omers-mac-mini.tail1234.ts.net"), "mini");
  assert.equal(tur("Mac Prova"), "genel", "“pro” ile başlayan başka sözcük Mac Pro değildir");
  assert.equal(cihazTuru(), "genel");
});

test("her türün ve adıyla istenen her çizimin karşılığı ikon dosyasında var; geçişleri tanımlı", () => {
  const tanimli = new Set([...ikonlar.matchAll(/<symbol id="(cihaz-[a-z]+)"/g)].map((m) => m[1]));
  for (const tur of ["dizustu", "masaustu", "mini", "studyo", "genel"]) assert.ok(tanimli.has(cizimAdi(tur)), tur);
  const istenen = ["js/ekranlar/maclerim.js", "js/gorunum/cihaz-karti.js"]
    .flatMap((d) => [...oku(d).matchAll(/cizim\("([^"]+)"/g)].map((m) => m[1]));
  assert.ok(istenen.includes("cihaz-telefon"));
  for (const ad of istenen) assert.ok(tanimli.has(ad), ad);
  // Tanımsız bir geçiş hata vermez; biçim boş çizilir, cihazın yarısı kaybolur.
  const gecisler = new Set([...ikonlar.matchAll(/<(?:linear|radial)Gradient id="([^"]+)"/g)].map((m) => m[1]));
  const kullanilan = [...ikonlar.matchAll(/url\(#([^)]+)\)/g)].map((m) => m[1]);
  assert.ok(kullanilan.length > 10);
  for (const ad of kullanilan) assert.ok(gecisler.has(ad), ad);
});

test("kart türüne göre çizim alır; ad değişince çizim de değişir, değişmeyince yeniden kurulmaz", () => {
  const mac = { ad: "Ev", dnsAdi: "ornek-mac.tail1234.ts.net", durum: "acik", ozellikler: {} };
  const kart = cihazKarti({ mac, acilabilir: () => true });
  assert.equal(cizili(kart.oge), "#cihaz-masaustu");
  assert.equal(kart.oge.sinifla("kart-sahne").bul((o) => o.etiket === "svg").getAttribute("aria-hidden"), "true");
  const ilk = kart.oge.sinifla("kart-sahne").children[0];
  kart.guncelle({ ...mac, durum: "denetleniyor" });
  assert.equal(kart.oge.sinifla("kart-sahne").children[0], ilk);
  kart.guncelle({ ...mac, ad: "Ev MacBook" });
  assert.equal(cizili(kart.oge), "#cihaz-dizustu");
});

test("Mac kendi resmini verdiyse kartta ve satırda o durur; açılamayan resmin yerine çizim gelir", () => {
  const resim = "data:image/png;base64,iVBORw0KGgo=";
  const mac = { ad: "Ev mini", dnsAdi: "ornek-mac.tail1234.ts.net", durum: "acik", ozellikler: {}, gorsel: null };
  for (const [kur, sinif] of [
    [(m) => cihazKarti({ mac: m, acilabilir: () => true }), "kart-sahne"],
    [(m) => macSatiri({ mac: m, ac() {} }), "satir-cihaz"],
  ]) {
    const parca = kur(mac);
    const yer = parca.oge.sinifla(sinif);
    assert.equal(yer.children[0].etiket, "svg");
    parca.guncelle({ ...mac, gorsel: resim });
    const [img] = yer.children;
    // Boş `alt`: adı yanında yazar, ekran okuyucu iki kez okumaz.
    assert.deepEqual([img.etiket, img.className, img.getAttribute("src"), img.getAttribute("alt")], ["img", "cizim", resim, ""]);
    parca.guncelle({ ...mac, gorsel: resim, durum: "denetleniyor" });
    assert.equal(yer.children[0], img, "aynı resim yeniden kurulmaz");
    img.olay("error");
    assert.equal(yer.bul((o) => o.etiket === "use").getAttribute("href"), "#cihaz-mini");
  }
});

test("ulaşılamayan Mac'in satırdaki resmi de söner", () => {
  const mac = { ad: "Ev", dnsAdi: "ornek-mac.tail1234.ts.net", durum: "kapali", ozellikler: {} };
  const satir = macSatiri({ mac, ac() {} });
  assert.ok(satir.oge.classList.contains("satir-sonuk"));
  satir.guncelle({ ...mac, durum: "acik" });
  assert.ok(!satir.oge.classList.contains("satir-sonuk"));
});

test("kartta tek dolu düğme vardır; ulaşılamayan Mac'in çizimi söner, düğmeleri nötrleşir ama durur", () => {
  const mac = { ad: "Stüdyo", dnsAdi: "ornek-mac.tail1234.ts.net", durum: "acik", taninan: true, ozellikler: {} };
  let acilir = true;
  const kart = cihazKarti({ mac, acilabilir: () => acilir });
  const turler = () => kart.oge.sinifla("kart-eylemler").children.map((d) => [d.textContent, d.className]);
  assert.deepEqual(turler(), [["Ekran", "dugme dugme-dolu"], ["Terminal", "dugme dugme-hap"]]);
  assert.ok(kart.oge.classList.contains("cam-kart") && !kart.oge.classList.contains("kart-sonuk"));
  kart.guncelle({ ...mac, durum: "denetleniyor" });
  assert.ok(!kart.oge.classList.contains("kart-sonuk"), "denetlenirken son bilinen hâl durur");
  acilir = false;
  kart.guncelle({ ...mac, durum: "ulasilamiyor" });
  assert.ok(kart.oge.classList.contains("kart-sonuk"));
  assert.deepEqual(turler(), [["Ekran", "dugme dugme-kapali"], ["Terminal", "dugme dugme-kapali"]]);
});

test("her ekranın arkasında manzara vardır: okunmaz, dokunulmaz, içeriğin altındadır", () => {
  const { oge } = ekran({ zemin: "manzara", icerik: document.createElement("main") });
  const [ilk, kaydirici] = oge.children;
  assert.deepEqual([ilk.className, ilk.getAttribute("aria-hidden"), kaydirici.className], ["manzara", "true", "kaydirici"]);
  assert.equal(ilk.hepsi((o) => o.etiket === "path").length, 4);
  // Alt şerit de ekranın zeminini bildirir: ana ekranın altı derin mavidir, öbürlerininki perdeli.
  assert.deepEqual(oge.hepsi((o) => o.classList.contains("kenar-seridi")).map((s) => s.dataset.zemin), ["manzara", "manzara"]);
  assert.equal(ekran({ icerik: document.createElement("main") }).oge.dataset.zemin, "zemin");
});

test("zeminin kenar renkleri sayfanın ilk boyamasıyla ve manzaranın uçlarıyla aynıdır", () => {
  const html = oku("index.html");
  for (const [kip, ad] of [["light", "acik"], ["dark", "koyu"]]) {
    assert.ok(html.includes(`media="(prefers-color-scheme: ${kip})" content="${TEMALAR.zemin[ad]}"`), kip);
  }
  const temel = oku("stil/temel.css");
  // Gök üstte tam olarak durum çubuğunun rengiyle başlar, altta tam olarak alt şeridin rengiyle biter.
  assert.match(temel, /\.manzara \{[^}]*linear-gradient\(var\(--renk-manzara\),/);
  assert.match(temel, /\.manzara::after \{[^}]*linear-gradient\(transparent \d+%, var\(--renk-manzara-alt\)\)/);
  assert.match(temel, /\.kenar-seridi-alt\[data-zemin="manzara"\] \{ background-color: var\(--renk-manzara-alt\); \}/);
});

test("kart camı ve buzlu yüzey saydamlık azaltılınca ve yüksek karşıtlıkta opak olur", () => {
  const temel = oku("stil/temel.css");
  const belirtec = oku("stil/belirtecler.css");
  assert.match(temel, /html\.saydamlik-az :is\(\.cam, \.cam-yogun, \.cam-kart, \.buzlu\) \{ background: var\(--renk-yuzey\); -webkit-backdrop-filter: none; backdrop-filter: none; \}/);
  assert.match(belirtec, /html\.saydamlik-az:root \{[^}]*--yuzey-buzlu: var\(--renk-yuzey\);/);
  const karsitlik = belirtec.slice(belirtec.indexOf("@media (prefers-contrast: more)"));
  for (const ad of ["--cam-kart-dolgu", "--yuzey-buzlu", "--cam-dolgu-yogun"]) assert.match(karsitlik, new RegExp(`${ad}:\\s+light-dark\\(#[0-9A-F]{6}, #[0-9A-F]{6}\\)`), ad);
});
