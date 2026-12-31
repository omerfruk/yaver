import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { cspOlustur, BASLIKLAR } from "./sahte-sunucu.mjs";
import { belgeKur, MetinDugumu } from "./sahte-dom.mjs";

const WEB = fileURLToPath(new URL("../web/", import.meta.url));
const oku = (yol) => readFileSync(WEB + yol, "utf8");
const hepsi = readdirSync(WEB, { recursive: true, withFileTypes: true }).filter((d) => d.isFile())
  .map((d) => `${d.parentPath}/${d.name}`.slice(WEB.length).replace(/^\/+/, "")).sort();
const dosyalar = hepsi.filter((d) => !d.startsWith("ucuncu-taraf/"));
const turde = (...ekler) => dosyalar.filter((d) => ekler.some((e) => d.endsWith(e)));
const yorumsuz = (metin) => metin.replace(/\/\*[\s\S]*?\*\//g, "").replace(/(^|[^:"'])\/\/.*$/gm, "$1");

test("betikler metni biçimleme olarak basmaz ve kod üretmez", () => {
  const yasak = /innerHTML|outerHTML|insertAdjacentHTML|document\.write|createContextualFragment|srcdoc|\beval\b|new Function|setAttribute\(\s*["'](style|on)|text\/html/;
  for (const d of turde(".js")) assert.doesNotMatch(yorumsuz(oku(d)).replace(/const YASAK = .*/, ""), yasak, d);
});

test("üçüncü taraf kod, CSP'nin kapattığı bir yola dayanmaz", () => {
  // Güncellenen bir kitaplık bunlardan birini isterse özellik yalnızca tarayıcıda, sessizce bozulur.
  const kapali = /blob:|createObjectURL|new (?:Shared)?Worker\b|\beval\(|new Function\b|WebAssembly|insertAdjacentHTML|innerHTML\s*=/;
  const moduller = hepsi.filter((d) => /^ucuncu-taraf\/.*\.m?js$/.test(d));
  assert.ok(moduller.length > 40);
  for (const d of moduller) assert.doesNotMatch(oku(d), kapali, d);
  for (const d of hepsi.filter((d) => /^ucuncu-taraf\/.*\.css$/.test(d))) assert.doesNotMatch(oku(d), /@import|url\(/, d);
});

test("sayfada satır içi betik, olay ya da stil yok; dışarıdan dosya yüklenmez", () => {
  const html = oku("index.html");
  assert.doesNotMatch(html, /<style|\sstyle=|\son\w+=|javascript:/i);
  for (const [, ozellikler, icerik] of html.matchAll(/<script([^>]*)>([\s\S]*?)<\/script>/g)) {
    assert.match(ozellikler, /\ssrc="\//);
    assert.equal(icerik.trim(), "");
  }
  for (const d of turde(".html", ".js", ".css", ".svg", ".webmanifest")) {
    const adresler = oku(d).match(/(https?:)?\/\/[a-z0-9-]+\.[a-z0-9.-]+/gi) ?? [];
    assert.deepEqual(adresler.filter((a) => a !== "http://www.w3.org"), [], d);
    assert.doesNotMatch(oku(d), /@import|url\((?!#)/, d);
  }
});

test("sahte servisin güvenlik başlıkları gerçek servisinkiyle aynı", () => {
  const go = readFileSync(new URL("../internal/yetki/yanit.go", import.meta.url), "utf8");
  // Tutmuyorsa sahte-sunucu.mjs'teki değer güncellenir; yoksa sayfa yalnızca burada çalışır.
  const govde = go.slice(go.indexOf("func cspOlustur"));
  const parcalar = [...govde.slice(0, govde.indexOf("\n}\n")).matchAll(/"([^"]*)"/g)].map((m) => m[1]).filter(Boolean);
  const bizim = cspOlustur("tail1234.ts.net", ":7443");
  for (const p of parcalar) assert.ok(bizim.includes(p), `CSP'de yok: ${p}`);
  const goKalibi = /return "([^"]*)" \+ baglanti \+ "([^"]*)"/.exec(govde);
  assert.equal(cspOlustur("", ""), `${goKalibi[1]}'self'${goKalibi[2]}`);
  for (const [ad, deger] of Object.entries(BASLIKLAR)) assert.ok(go.includes(`h.Set("${ad}", "${deger}")`), ad);
});

// Statik içe aktarmaları izler; `import("…")` ile sonradan yüklenenler sayılmaz.
function modulAgaci(giris) {
  const agac = new Set();
  const gez = (d) => {
    if (agac.has(d)) return;
    agac.add(d);
    for (const [, yol] of oku(d).matchAll(/^(?:import|export)[^;]*?from "([^"]+)"/gm)) gez(new URL(yol, `http://x/${d}`).pathname.slice(1));
  };
  gez(giris);
  return agac;
}

test("sayfanın istediği her dosya var, hiçbir modül boşta değil, modül önceden yüklenmez", () => {
  const html = oku("index.html");
  const istenen = [...html.matchAll(/(?:href|src)="\/([^"]+)"/g)].map((m) => m[1]);
  for (const d of istenen) assert.ok(dosyalar.includes(d), d);
  const agac = modulAgaci("js/uygulama.js");
  assert.deepEqual(istenen.filter((d) => d.endsWith(".js")), ["js/uygulama.js"]);
  assert.doesNotMatch(html, /rel="(module)?preload"/, "WebKit yenilemede bunları sunucuya sormaz, sürümler karışır");
  // Ağaçta olmayan modül ya service worker'ındır ya da kayit.js'ten sonradan yüklenir.
  const sonradan = [...oku("js/ekranlar/kayit.js").matchAll(/^\s+\w+: \(\) => import\("\.\/([^"]+)"\)/gm)].flatMap((m) => [...modulAgaci(`js/ekranlar/${m[1]}`)]);
  const bilinen = new Set([...agac, ...modulAgaci("sw.js"), ...sonradan]);
  assert.deepEqual(turde(".js").filter((d) => !bilinen.has(d)), [], "hiçbir yerden yüklenmeyen modül");
  assert.deepEqual(turde(".css").filter((d) => !istenen.includes(d) && !turde(".js").some((j) => oku(j).includes(`"/${d}"`))), [], "hiçbir yerden yüklenmeyen stil");
});

test("manifest: ana ekrandan kendi penceresinde açılır, ikonları gerçek boydadır", () => {
  const m = JSON.parse(oku("uygulama.webmanifest"));
  assert.deepEqual([m.start_url, m.scope, m.id, m.display], ["/", "/", "/", "standalone"]);
  const css = oku("stil/belirtecler.css");
  for (const alan of ["theme_color", "background_color"]) assert.match(css, new RegExp(`--renk-zemin:\\s+light-dark\\(${m[alan]},`), alan);
  for (const s of m.icons) {
    const png = readFileSync(WEB + s.src.slice(1));
    assert.equal(`${png.readUInt32BE(16)}x${png.readUInt32BE(20)}`, s.sizes, s.src);
  }
  for (const b of [192, 512]) assert.ok(m.icons.some((s) => s.sizes === `${b}x${b}` && s.purpose === "any"), String(b));
});

test("ikonlar seçilen ikonun aynısıdır; telefonunkinde saydamlık yok", () => {
  const kaynak = new URL("../../dagitim/ikon/web/", import.meta.url);
  const adlar = readdirSync(kaynak).filter((d) => /\.(svg|png)$/.test(d)).sort();
  assert.deepEqual(adlar, dosyalar.filter((d) => /^ikon[-.].*(svg|png)$/.test(d)));
  for (const d of adlar) {
    const ikon = readFileSync(WEB + d);
    assert.ok(ikon.equals(readFileSync(new URL(d, kaynak))), `${d}: dagitim/ikon/web ile farklı`);
    // PNG renk türü 2 saydamlıksız RGB'dir; iOS saydam yeri siyaha boyar.
    if (d.endsWith(".png")) assert.ok(ikon[25] === 2 && !ikon.includes("tRNS"), `${d}: saydam`);
  }
  // Servis, telefonun kendiliğinden yokladığı adları da bu dosyaya bağlar; adı değişirse ikisi birden değişir.
  const [, telefon] = /rel="apple-touch-icon" href="\/([^"]+)"/.exec(oku("index.html"));
  assert.ok(readFileSync(new URL("../internal/api/arayuz.go", import.meta.url), "utf8").includes(`= "${telefon}"`), telefon);
});

test("program logoları depoda yoktur; servis kullanıcının klasöründen sunar", () => {
  assert.equal(oku("logolar.json"), "[]\n");
  assert.deepEqual(hepsi.filter((d) => /^logolar[\\/]/.test(d)), []);
});

test("dosya adları servisin kabul ettiği harflerden oluşur (ucuncu-taraf dahil)", () => {
  // Tutmayan tek bir ad servisi açılışta durdurur (internal/yetki, sabitParcaGecerli).
  for (const d of hepsi) for (const parca of d.split("/")) assert.match(parca, /^[A-Za-z0-9._-]+$/, d);
});

test("kullanılan her ikon ikon dosyasında tanımlı", () => {
  const tanimli = new Set([...oku("ikonlar.svg").matchAll(/<symbol id="([^"]+)"/g)].map((m) => m[1]));
  const kaynak = turde(".js").map(oku).join("\n");
  const kullanilan = [...kaynak.matchAll(/(?:ikon\(|simge: )"([^"]+)"/g)].map((m) => m[1]);
  assert.ok(kullanilan.length > 8);
  for (const ad of kullanilan) assert.ok(tanimli.has(ad), ad);
});

test("çıplak renk yalnızca belirteçlerdedir ve durum çubuğu renkleri onlarla aynıdır", async () => {
  for (const d of turde(".css").filter((d) => !d.endsWith("belirtecler.css"))) {
    // Maske ve karartmadaki saf siyah renk değil, ölçüdür.
    assert.deepEqual((yorumsuz(oku(d)).match(/#[0-9a-f]{3,8}\b|\brgb\(/gi) ?? []).filter((r) => r !== "#000"), [], d);
  }
  const { TEMALAR } = await import("../web/js/gorunum/sahne.js");
  const css = oku("stil/belirtecler.css");
  for (const [ad, { acik, koyu }] of Object.entries(TEMALAR)) {
    assert.match(css, new RegExp(`--renk-${ad}:\\s+light-dark\\(${acik}, ${koyu}\\)`));
  }
});

test("örneklerde gerçek adres yok", () => {
  for (const d of turde(".html", ".js", ".css", ".svg", ".webmanifest")) {
    assert.deepEqual((oku(d).match(/[\w.-]+\.ts\.net/g) ?? []).filter((a) => !a.endsWith("tail1234.ts.net")), [], d);
  }
});

test("Mac'ten gelen ad metin düğümü olarak basılır", async () => {
  globalThis.document = belgeKur();
  const { cihazKarti, macSatiri } = await import("../web/js/gorunum/cihaz-karti.js");
  const ad = '<img src=x onerror="alert(1)"> & “Ofis”';
  const mac = { ad, dnsAdi: "ornek-mac.tail1234.ts.net", durum: "acik", ozellikler: {} };
  const kart = cihazKarti({ mac: { ...mac, ad: "Eski" }, acilabilir: () => false });
  kart.guncelle(mac);
  const baslik = kart.oge.sinifla("kart-ad");
  assert.equal(baslik.dugumler.length, 1);
  assert.ok(baslik.dugumler[0] instanceof MetinDugumu);
  assert.equal(baslik.textContent, ad);
  assert.equal(kart.oge.bul((o) => o.etiket === "img"), null);
  assert.equal(macSatiri({ mac: { ...mac, durum: "yanit-vermiyor" } }).oge.sinifla("satir-ad").textContent, ad);
});

test("her durumun kartta ve satırda kendi yazısı ve işareti var; yalnızca açık olan yeşildir", async () => {
  globalThis.document = belgeKur();
  const { durumRozeti } = await import("../web/js/gorunum/cihaz-karti.js");
  const yazi = (durum, ek = {}) => durumRozeti({ durum, taninan: true, ...ek });
  const durumlar = ["denetleniyor", "acik", "kapali", "cevrimdisi", "ulasilamiyor", "yanit-vermiyor", "izin-yok"];
  assert.equal(new Set(durumlar.map((d) => yazi(d)[1])).size, durumlar.length);
  assert.deepEqual(durumlar.filter((d) => yazi(d)[0] === "acik"), ["acik"]);
  assert.notEqual(yazi("yanit-vermiyor")[1], yazi("yanit-vermiyor", { taninan: false })[1]);
  assert.match(yazi("kapali", { sonGorulme: Date.now() - 3 * 3_600_000 })[1], /^Kapalı · (3 saat önce görüldü|son görülme dün)/);
});

test("öğe üretici satır içi olay, stil ve biçimleme yazmaz", async () => {
  globalThis.document = belgeKur();
  const { oge } = await import("../web/js/gorunum/dom.js");
  for (const ad of ["onclick", "ONERROR", "style", "innerHTML", "srcdoc"]) assert.throws(() => oge("div", { [ad]: "x" }), TypeError, ad);
  assert.equal(oge("p", {}, "<b>", 5, null, false, ["a", "b"]).textContent, "<b>5ab");
});

test("stilde kullanılan her belirteç bir yerde tanımlı", () => {
  // Yanlış yazılan ad hata vermez; renk sessizce üst öğeninkine döner.
  const css = turde(".css").map((d) => yorumsuz(oku(d))).join("\n");
  const tanimli = new Set([...css.matchAll(/(--[\w-]+)\s*:/g), ...turde(".js").flatMap((d) => [...oku(d).matchAll(/setProperty\("(--[\w-]+)"/g)])].map((m) => m[1]));
  // Yedeği olan (`var(--x, 0px)`) bilerek tanımsız bırakılabilir.
  assert.deepEqual([...new Set([...css.matchAll(/var\((--[\w-]+)\)/g)].map((m) => m[1]))].filter((ad) => !tanimli.has(ad)), []);
});

test("terminal renkleri xterm.js'in tanıdığı yazımdadır ve kullanılan her biri tanımlıdır", () => {
  const renkler = Object.fromEntries([...oku("stil/belirtecler.css").matchAll(/--terminal-([a-z-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2]]));
  for (const [ad, deger] of Object.entries(renkler)) assert.match(deger, /^#(?:[0-9A-F]{6}|[0-9A-F]{8})$/, ad);
  const tablo = /const RENKLER = \{([\s\S]*?)\};/.exec(oku("js/terminal/xterm-ekrani.js"))[1];
  const kullanilan = [...tablo.matchAll(/: "([a-z-]+)"/g)].map((m) => m[1]);
  assert.equal(kullanilan.length, 16);
  assert.deepEqual([...kullanilan, "metin", "secim"].filter((ad) => !renkler[ad]), []);
});
