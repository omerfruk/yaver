// Kod ajanları: doğrulama, sıra, yazılar, satırların yerinde güncellenmesi ve ajan sayfası.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { belgeKur } from "./sahte-dom.mjs";
import { sahteSunucu } from "./sahte-sunucu.mjs";
import { once } from "node:events";

globalThis.document = belgeKur();
globalThis.innerWidth = 393;
globalThis.innerHeight = 852;
const { ajanCoz, ajanDeposuKur, ajanlariBirlestir, ajanOzeti, ajanSuresi, programAdi, programHarfi } = await import("../web/js/cekirdek/ajanlar.js");
const { istemciKur } = await import("../web/js/cekirdek/istemci.js");
const { ajanGrubu } = await import("../web/js/gorunum/ajan-satiri.js");
const { logolariYukle } = await import("../web/js/gorunum/program-simgesi.js");
const { ajanSayfasi } = await import("../web/js/gorunum/ajan-sayfasi.js");
const { ajanlarEkrani } = await import("../web/js/ekranlar/ajanlar.js");
const { macEkrani } = await import("../web/js/ekranlar/mac.js");
const { maclerimEkrani } = await import("../web/js/ekranlar/maclerim.js");

const tik = () => new Promise((t) => setImmediate(t));
const SIMDI = Date.parse("2026-12-29T09:00:00Z");
const ham = (ek = {}) => ({ id: "orca-a:b", kaynak: "orca", ajan: "claude", durum: "bekliyor", baslik: "Giriş", proje: "yaver", dal: "main", mesaj: "Alayım mı?", zaman: "2026-12-29T08:58:00Z", ...ek });
const mac = (ek = {}) => ({ dnsAdi: "ev.tail1234.ts.net", ad: "Ev Mac’i", durum: "acik", yer: "kart", taninan: true, ozellikler: { ekran: true, terminal: true, tmux: true, ajan: true }, ...ek });
const ajan = (ek = {}, m = mac()) => ajanlariBirlestir([{ mac: m, ajanlar: [ajanCoz(ham(ek))] }])[0];
const dugmeler = (o) => o.hepsi((d) => d.etiket === "button");

test("servisin ajanı arayüzün biçimine iner; tanınmayan satır atılır", () => {
  assert.deepEqual(ajanCoz(ham()), { id: "orca-a:b", kaynak: "orca", program: "claude", durum: "bekliyor", baslik: "Giriş", proje: "yaver", dal: "main", mesaj: "Alayım mı?", zaman: SIMDI - 120_000, oturum: null, pencere: null });
  assert.deepEqual(ajanCoz({ id: "terminal-x", kaynak: "terminal", durum: "acik", oturum: "x" }), { id: "terminal-x", kaynak: "terminal", program: "", durum: "acik", baslik: "Ajan", proje: "", dal: "", mesaj: "", zaman: null, oturum: "x", pencere: null });
  assert.equal(ajanCoz(ham({ pencere: "pencere-ttys001-5" })).pencere, "pencere-ttys001-5", "Orca'daki ajanın terminali");
  for (const pencere of ["orca-a", "pencere-../x", 7]) assert.equal(ajanCoz(ham({ pencere })).pencere, null);
  for (const bozuk of [null, {}, ham({ id: "a/b" }), ham({ id: 7 }), ham({ durum: "yeni" }), ham({ durum: "toString" }), ham({ kaynak: "baska" }), ham({ kaynak: "terminal" }), ham({ kaynak: "terminal", oturum: "-x" })]) {
    assert.equal(ajanCoz(bozuk), null, JSON.stringify(bozuk));
  }
  assert.equal(ajanCoz(ham({ oturum: "x" })).oturum, null, "Orca'daki ajan terminalde açılmaz");
});

test("liste: seni bekleyen en üstte, iki Mac'in ajanları tek sırada", () => {
  const ofis = mac({ dnsAdi: "ofis.tail1234.ts.net", ad: "Ofis" });
  const l = ajanlariBirlestir([
    { mac: mac(), ajanlar: [ham({ id: "a", durum: "bitti" }), ham({ id: "b", durum: "calisiyor", zaman: "2026-12-29T08:00:00Z" })].map(ajanCoz) },
    { mac: ofis, ajanlar: [ham({ id: "a", durum: "calisiyor" }), ham({ id: "c" }), { id: "terminal-x", kaynak: "terminal", durum: "acik", oturum: "x" }].map(ajanCoz) },
  ]);
  assert.deepEqual(l.map((a) => `${a.mac.ad}/${a.id}`), ["Ofis/c", "Ev Mac’i/b", "Ofis/a", "Ofis/terminal-x", "Ev Mac’i/a"]);
  assert.equal(new Set(l.map((a) => a.anahtar)).size, 5, "iki Mac'te aynı kimlik karışmaz");
  assert.equal(ajanOzeti(l), "4 ajan");
  assert.equal(ajanOzeti(l.slice(-1)), "", "yalnızca biten varsa karta yazılmaz");
});

test("bekleyen ve biten en yeniden eskiye; çalışan ve terminaldeki satır, hareketi değişince yerinden oynamaz", () => {
  const sira = (durum, [bir, iki]) => ajanlariBirlestir([{ mac: mac(), ajanlar: [["1", bir], ["2", iki]].map(([no, dakika]) => {
    const zaman = new Date(SIMDI - dakika * 60_000).toISOString();
    return ajanCoz(durum === "acik" ? { id: no, kaynak: "terminal", durum, oturum: `o${no}`, zaman } : ham({ id: no, durum, zaman }));
  }) }]).map((a) => a.id).join("");
  for (const durum of ["bekliyor", "bitti"]) assert.deepEqual([sira(durum, [1, 5]), sira(durum, [5, 1])], ["12", "21"], durum);
  for (const durum of ["calisiyor", "acik"]) assert.deepEqual([sira(durum, [1, 5]), sira(durum, [5, 1])], ["12", "12"], durum);
});

test("süre kısadır; çalışan ajana 'şimdi' yazılmaz", () => {
  const s = (durum, dakika) => ajanSuresi({ durum, zaman: SIMDI - dakika * 60_000 }, SIMDI);
  assert.deepEqual([s("bekliyor", 0), s("bitti", 0.5), s("calisiyor", 0), s("acik", 0)], ["şimdi", "şimdi", "", ""]);
  assert.deepEqual([s("calisiyor", 12), s("bitti", 61), s("bekliyor", 60 * 23), s("bekliyor", 60 * 49)], ["12 dk", "1 sa", "23 sa", "2 gün"]);
  assert.equal(ajanSuresi({ durum: "bitti", zaman: null }, SIMDI), "");
  assert.equal(s("bitti", -5), "şimdi", "Mac'in saati ileri olabilir");
});

// Mac de aynı adı ve harfi gösterir: beklenenler YaverMac/Tests/YaverTests/AjanTests.swift'tekilerdir.
test("programın okunan adı ve logosu olmayınca duran harfi", () => {
  for (const [program, ad, harf] of [
    ["claude", "Claude", "Cl"], ["codex", "Codex", "Cx"], ["antigravity", "Antigravity", "Ag"], ["gemini", "Gemini", "Ge"], ["opencode", "OpenCode", "Op"],
    ["copilot", "Copilot", "Co"], ["qwen-code", "Qwen Code", "Qw"], ["iflow", "Iflow", "If"], ["-", "", "Aj"], ["", "", "Aj"], ["constructor", "Constructor", "Co"],
  ]) assert.deepEqual([programAdi(program), programHarfi(program)], [ad, harf], program);
});

test("logo varsa harfin yerine geçer; liste alınamazsa ya da ad tanınmazsa harf kalır", async (t) => {
  const asil = globalThis.fetch;
  t.after(() => { globalThis.fetch = asil; });
  const simge = (program) => {
    const g = ajanGrubu({ etiket: "x", alt: [], bas() {} });
    g.esitle([ajan({ ajan: program })]);
    return g.oge.sinifla("ajan-karosu").children[0];
  };
  const yukle = async (yanit) => { globalThis.fetch = async (yol) => { assert.equal(yol, "/logolar.json"); return yanit(); }; await logolariYukle("/logolar.json"); };
  await yukle(() => Response.json(["claude.svg", "codex.tek.svg", "antigravity.png", "../gemini.svg", "Kimi.svg", 7]));
  assert.deepEqual(["claude", "antigravity", "codex"].map((p) => [simge(p).children[0].getAttribute("src"), simge(p).classList.contains("program-tek"), simge(p).textContent]),
    [["/logolar/claude.svg", false, ""], ["/logolar/antigravity.png", false, ""], ["/logolar/codex.tek.svg", true, ""]]);
  assert.deepEqual(["gemini", "kimi", "aider"].map((p) => simge(p).textContent), ["Ge", "Ki", "Ai"]);
  await yukle(() => Response.json([]));
  assert.equal(simge("claude").textContent, "Cl");
  await yukle(() => { throw new TypeError("ağ yok"); });
  assert.equal(simge("claude").textContent, "Cl");
});

test("yanıt vermeyen ve ajan bildirmeyen Mac'in ajanları gösterilmez", () => {
  const depo = ajanDeposuKur();
  depo.geldi("ev.tail1234.ts.net", [ajanCoz(ham())]);
  const sayi = (ek) => depo.liste([mac(ek)]).length;
  assert.deepEqual([sayi(), sayi({ durum: "denetleniyor" }), sayi({ durum: "kapali" }), sayi({ durum: "ulasilamiyor" }), sayi({ ozellikler: {} }), sayi({ dnsAdi: "baska.tail1234.ts.net" })], [1, 1, 0, 0, 0, 0]);
});

test("satır yerinde güncellenir; dönen gösterge durum değişmedikçe yeniden kurulmaz", () => {
  const basilan = [];
  const g = ajanGrubu({ etiket: "Ajanlar", alt: ["durum", "mac"], bas: (a) => basilan.push(a.baslik) });
  g.esitle([ajan({ durum: "calisiyor", zaman: undefined })]);
  const [satir] = g.oge.children;
  const karo = satir.sinifla("ajan-karosu");
  const [simge, isaret] = karo.children;
  const gosterge = isaret.children[0];
  assert.equal(satir.textContent, "ClGirişÇalışıyor · Ev Mac’i");
  assert.deepEqual([karo.getAttribute("role"), karo.getAttribute("aria-label")], ["img", "Claude"], "programın adı okunur");
  g.esitle([ajan({ durum: "calisiyor", zaman: undefined, baslik: "Yeni ad" })]);
  assert.deepEqual([g.oge.children[0], satir.sinifla("ajan-karosu"), isaret.children[0]], [satir, karo, gosterge]);
  satir.sinifla("satir").olay("click");
  assert.deepEqual(basilan, ["Yeni ad"], "basınca son bilinen ajan verilir");
  g.esitle([ajan({ zaman: undefined })]);
  assert.notEqual(isaret.children[0], gosterge);
  assert.equal(isaret.className, "durum-isareti isaret-bekliyor");
  assert.equal(karo.children[0], simge, "durum değişince simge yeniden yüklenmez");
  assert.equal(satir.textContent, "ClGirişSeni bekliyor · Ev Mac’i");
  g.esitle([ajan({ zaman: undefined, ajan: "codex" })]);
  assert.deepEqual([satir.textContent, karo.getAttribute("aria-label")], ["CxGirişSeni bekliyor · Ev Mac’i", "Codex"]);
  g.esitle([]);
  assert.equal(g.oge.children.length, 0);

  const projeli = ajanGrubu({ etiket: "x", alt: ["proje", "mac"], bas() {} });
  projeli.esitle([ajan({ proje: "", zaman: undefined })]);
  assert.equal(projeli.oge.textContent, "ClGirişEv Mac’i", "projesi olmayan ajanda boş ayraç kalmaz");
});

const acikSayfa = () => document.body.children.at(-1);

test("ajan sayfası: önce Mac'te gösterilir, sonra ekranı açılır", async () => {
  const sira = [];
  ajanSayfasi({ ajan: ajan(), goster: async () => { sira.push("goster"); }, ekranAc: () => sira.push("ekran") });
  const s = acikSayfa();
  assert.match(s.textContent, /Giriş.*Seni bekliyor.*ProgramClaudeMacEv Mac’iProjeyaverDalmain.*Son mesajıAlayım mı\?.*Ekranda Aç/s);
  const ac = dugmeler(s).at(-1);
  ac.olay("click"); ac.olay("click");
  assert.match(ac.textContent, /Açılıyor…/);
  await tik();
  assert.deepEqual(sira, ["goster", "ekran"], "çift dokunuş iki kez açmaz");
  assert.equal(s.classList.contains("acik"), false);
});

test("ajan sayfası: gösterilemezse nedeni yazar ve ekran açılmaz; kapatılan sayfa ekranı açmaz", async () => {
  let acilan = 0;
  let sonuc = Promise.reject(Object.assign(new Error(), { mesaj: "Bu ajan artık açık değil." }));
  ajanSayfasi({ ajan: ajan(), goster: () => sonuc, ekranAc: () => { acilan += 1; } });
  const s = acikSayfa();
  const ac = dugmeler(s).at(-1);
  ac.olay("click");
  await tik();
  assert.match(s.textContent, /Ekranda AçBu ajan artık açık değil\./);
  assert.equal(s.classList.contains("acik"), true);
  let bitir;
  sonuc = new Promise((c) => { bitir = c; });
  ac.olay("click");
  dugmeler(s)[0].olay("click");
  bitir();
  await tik();
  assert.equal(acilan, 0);

  ajanSayfasi({ ajan: ajan({ mesaj: "", proje: "", dal: "" }), goster: async () => {}, ekranAc: null });
  assert.match(acikSayfa().textContent, /Orca’da Göster/, "ekranı kapalı Mac'te yalnızca Orca'ya geçilir");
  assert.doesNotMatch(acikSayfa().textContent, /Son mesajı|Proje|Dal|Ekranda Aç/);
});

test("ajan sayfası: Orca'nın uygulaması yalnızca telefonda varsa önerilir", () => {
  const baglar = () => acikSayfa().hepsi((o) => o.etiket === "a").map((o) => [o.textContent, o.getAttribute("href")]);
  ajanSayfasi({ ajan: ajan(), goster: async () => {}, ekranAc() {} });
  assert.deepEqual(baglar(), []);
  assert.doesNotMatch(acikSayfa().textContent, /uygulama/i);
  ajanSayfasi({ ajan: { ...ajan(), orcaTelefonda: true }, goster: async () => {}, ekranAc() {} });
  assert.deepEqual(baglar(), [["Orca Uygulamasını Aç", "orca://"]]);
  assert.match(acikSayfa().textContent, /Ekranda Aç.*ajanı listeden seç\.$/s);
});

test("Ajanlar ekranı duruma göre gruplar; boş grup ve boş liste", () => {
  let liste = [ajan(), ajan({ id: "b", durum: "bitti", baslik: "Testler" })];
  const e = ajanlarEkrani({ ajanlar: () => liste, ajanAc() {}, geri() {} });
  const gorunen = () => e.oge.hepsi((o) => o.etiket === "section" && !o.hidden).map((o) => o.children[0].textContent);
  assert.deepEqual(gorunen(), ["Seni bekliyor", "Bitti"]);
  assert.equal(e.oge.sinifla("bos-durum").hidden, true);
  liste = [];
  e.guncelle();
  assert.deepEqual([gorunen(), e.oge.sinifla("bos-durum").hidden, e.oge.sinifla("dip-not").hidden], [[], false, true]);
});

test("ana ekran: ilk üç ajan, kartta sayısı; Mac'e dokununca ayrıntısı", () => {
  let liste = ["a", "b", "c", "d"].map((id) => ajan({ id, baslik: id }));
  const acilan = [];
  const e = maclerimEkrani({
    liste: () => [mac(), mac({ dnsAdi: "ofis.tail1234.ts.net", ad: "Ofis" })], ajanlar: () => liste, yenile: async () => {}, cevrimici: () => true, sayfaninMaci: "ev.tail1234.ts.net",
    kapakVarMi: () => true, kapakAc() {}, sayfaYenile() {}, ajanAc: (a) => acilan.push(a.id), ajanlariAc: () => acilan.push("tumu"), macAc: (m) => acilan.push(m.ad),
  });
  const bolum = e.oge.sinifla("ajanlar");
  assert.deepEqual([bolum.hidden, bolum.sinifla("ajan-grubu").children.length], [false, 3]);
  assert.deepEqual(e.oge.hepsi((o) => o.classList.contains("rozet")).map((o) => o.textContent), ["Açık · 4 ajan", "Açık"]);
  bolum.sinifla("bolum-tumu").olay("click");
  bolum.sinifla("satir").olay("click");
  e.oge.sinifla("kart-ac").olay("click");
  assert.deepEqual(acilan, ["tumu", "a", "Ev Mac’i"]);
  liste = [];
  e.guncelle();
  assert.equal(bolum.hidden, true, "ajan yoksa bölüm de yoktur");
});

test("Mac ayrıntısı: dört kutu, yalnızca o Mac'in ajanları, oturuma tek dokunuş", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let kayit = mac({ ozellikler: { ekran: false, terminal: true, tmux: true, ajan: true, dosya: true } });
  const acilan = [];
  let sorulan = 0;
  let oturumAdi = "derleme";
  const baska = mac({ dnsAdi: "ofis.tail1234.ts.net", ad: "Ofis" });
  const e = macEkrani({
    mac: kayit, macAl: () => kayit, ajanlar: () => [ajan({}, baska), ajan({ id: "b", baslik: "Buradaki" })], ajanAc: (a) => acilan.push(a.id),
    oturumlariAl: async () => { sorulan += 1; return { tmux: true, oturumlar: [{ ad: oturumAdi, kimlik: "3-1", acilis: null, bagli: 1, pencere: 1, bizim: true }] }; },
    terminalAc: (t) => acilan.push(["terminal", { oturum: t.oturum }]),
    adlandir: async (eski, yeni) => { acilan.push([eski, yeni]); oturumAdi = yeni; },
    kapakVarMi: () => true, kapakAc: (m, ozellik, ek) => acilan.push([ozellik, ek]), yenile() {}, geri() {},
  });
  const kutular = () => e.oge.hepsi((o) => o.classList.contains("mac-kutusu") && !o.hidden).map((o) => [o.textContent, o.classList.contains("mac-kutusu-kapali")]);
  assert.deepEqual(kutular(), [["Ekran", true], ["Terminal", false], ["Dosyalar", false]], "sunulmayan Pano yoktur, kapalı Ekran nedenini söyler");
  assert.deepEqual(e.oge.sinifla("ajan-grubu").children.map((o) => o.sinifla("satir-ad").textContent), ["Buradaki"]);
  e.acildi();
  await tik();
  const oturumlar = e.oge.sinifla("acik-terminaller");
  assert.equal(oturumlar.hidden, false);
  const satir = oturumlar.sinifla("satir");
  t.mock.timers.tick(5000);
  await tik();
  assert.deepEqual([sorulan, oturumlar.sinifla("satir")], [2, satir], "değişmeyen liste yeniden kurulmaz");
  satir.olay("click");
  assert.deepEqual(acilan, [["terminal", { oturum: "derleme" }]]);

  // Basılı tutunca menü, oradan ad sayfası; değişen ad beklenmeden görünür.
  satir.olay("contextmenu");
  e.oge.hepsi((o) => o.classList.contains("menu-satir")).find((o) => o.textContent === "Ad Ver…").olay("click");
  document.body.hepsi((o) => o.classList.contains("alan")).at(-1).value = "yayin";
  document.body.hepsi((o) => o.etiket === "form").at(-1).olay("submit");
  await tik();
  assert.deepEqual([acilan.pop(), oturumlar.sinifla("satir-ad").textContent, sorulan], [["derleme", "yayin"], "yayin", 3]);

  kayit = { ...kayit, durum: "ulasilamiyor" };
  e.guncelle();
  assert.deepEqual([oturumlar.hidden, e.oge.classList.contains("mac-sonuk"), kutular().every(([, kapali]) => kapali)], [true, true, true]);
  t.mock.timers.tick(5000);
  await tik();
  assert.equal(sorulan, 3, "yanıt vermeyen Mac'e sorulmaz");
  e.kapandi();
  t.mock.timers.tick(60_000);
  assert.equal(sorulan, 3);

  kayit = mac({ ozellikler: { terminal: true } });
  e.guncelle();
  assert.equal(e.oge.sinifla("ajanlar").hidden, true, "ajan bildirmeyen eski Yaver'de bölüm yoktur");
});

test("istemci: ajan listesi ve gösterme; sahte servisin alanları gerçeğininkiyle aynıdır", async (t) => {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  await fetch(`${taban}/_sahte?ozellik=ajan&ajanlar=bekliyor:Giriş:pencere-ttys001-5,acik:derleme`);
  const istemci = istemciKur({ taban });
  assert.deepEqual((await istemci.ajanlar()).map((a) => [a.id, a.baslik, a.oturum]), [["orca-sekme:0", "Giriş", null], ["terminal-derleme", "derleme", "derleme"]]);
  assert.equal((await istemci.kimlik()).ozellikler.ajan, true);
  assert.deepEqual((await istemci.ajanlar()).map((a) => a.orcaTelefonda), [false, false]);
  await fetch(`${taban}/_sahte?orca-telefonda=1`);
  assert.deepEqual((await istemci.ajanlar()).map((a) => a.orcaTelefonda), [true, false], "tmux'taki ajan Orca'da yoktur");
  await istemci.ajanGoster("orca-sekme:0");
  assert.deepEqual((await (await fetch(`${taban}/_sahte`)).json()).gosterilen, ["orca-sekme:0"]);
  await assert.rejects(istemci.ajanGoster("orca-yok"), { kod: "ajan-yok", durum: 404 });

  const go = readFileSync(new URL("../internal/ajan/ajan.go", import.meta.url), "utf8");
  const alanlar = [.../type Ajan struct \{(.*?)\n\}/s.exec(go)[1].matchAll(/json:"([a-z]+)/gi)].map((m) => m[1]);
  const gelen = (await (await fetch(`${taban}/api/ajanlar`)).json()).ajanlar.flatMap(Object.keys);
  assert.deepEqual([...new Set(gelen)].sort(), alanlar.sort());
  const uc = readFileSync(new URL("../internal/api/ajanlar.go", import.meta.url), "utf8");
  assert.deepEqual(Object.keys(await (await fetch(`${taban}/api/ajanlar`)).json()).sort(), [.../type ajanlarYaniti struct \{(.*?)\n\}/s.exec(uc)[1].matchAll(/json:"([a-z]+)/gi)].map((m) => m[1]).sort());
});
