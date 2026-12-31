import { test } from "node:test";
import assert from "node:assert/strict";
import { ilkEkran, ekranDuzelt, macDurumu, yerSec, yerTasi, genelUyari, ozellikDurumu } from "../web/js/cekirdek/durum.js";
import { neZaman } from "../web/js/cekirdek/zaman.js";
import { ortamBul } from "../web/js/cekirdek/ortam.js";
import { gezginKur, gecisSec } from "../web/js/cekirdek/gezgin.js";
import { eklemeAdimlari } from "../web/js/ekranlar/anlatim.js";
import { SahteGecmis } from "./sahte-dom.mjs";

const IPHONE = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Mobile/15E148 Safari/604.1";
const MAC = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/27.0 Safari/605.1.15";
const kimlik = (ek = {}) => ({ ad: "Örnek", surum: "1", api: 1, ozellikler: {}, ...ek });
const tik = () => new Promise((t) => setImmediate(t));

test("cihaz türü ve Safari sürümü kullanıcı aracısından kabaca bulunur", () => {
  const tur = (kullaniciAracisi, dokunmaNoktasi = 0) => ortamBul({ kullaniciAracisi, dokunmaNoktasi }).tur;
  assert.equal(tur(IPHONE, 5), "iphone");
  assert.equal(tur(MAC, 5), "ipad", "iPad kendini Mac diye tanıtır");
  assert.equal(tur(MAC.replace("Macintosh; Intel Mac OS X 10_15_7", "iPad; CPU OS 18_7"), 5), "ipad");
  assert.equal(tur(MAC), "mac");
  assert.equal(tur("Mozilla/5.0 (X11; Linux x86_64)"), "diger");
  assert.equal(tur(""), "diger");
  assert.equal(ortamBul({ kullaniciAracisi: IPHONE }).safariSurumu, 27);
  assert.equal(ortamBul({ kullaniciAracisi: IPHONE.replace("Version/27.0", "CriOS/140.0") }).safariSurumu, null);
});

test("ekleme adımları Safari sürümüne uyar", () => {
  const simgeler = (s) => eklemeAdimlari(s).map((a) => a.simge);
  assert.deepEqual(simgeler(27), ["sayfa-menusu", "paylas", "asagi", "ana-ekrana-ekle", undefined]);
  assert.deepEqual(simgeler(26), ["fazla", "paylas", "ana-ekrana-ekle", undefined]);
  assert.deepEqual(simgeler(18), ["paylas", "ana-ekrana-ekle", undefined]);
  assert.deepEqual(simgeler(null), ["paylas", "ana-ekrana-ekle", undefined]);
});

test("ilk açılış: Safari önce anlatır, ana ekran ve masaüstü doğrudan Mac'lerim'i açar", () => {
  assert.equal(ilkEkran({ tanidik: false, tur: "iphone", anaEkran: false }), "anlatim");
  assert.equal(ilkEkran({ tanidik: false, tur: "iphone", anaEkran: true }), "maclerim");
  assert.equal(ilkEkran({ tanidik: false, tur: "ipad", anaEkran: false }), "maclerim");
  assert.equal(ilkEkran({ tanidik: false, tur: "mac", anaEkran: false }), "maclerim");
  assert.equal(ilkEkran({ tanidik: true, tur: "iphone", anaEkran: false }), "maclerim");
  assert.equal(ortamBul({ kullaniciAracisi: IPHONE, kip: "anaekran" }).anaEkran, true);
});

test("geçmişteki adım bugünkü duruma uydurulur", () => {
  const iphone = { tur: "iphone", anaEkran: false };
  assert.equal(ekranDuzelt("maclerim", { ...iphone, tanidik: false }), "maclerim", "Safari'de devam eden yenileyince anlatıma dönmez");
  assert.equal(ekranDuzelt("anlatim", { ...iphone, tanidik: false }), "anlatim");
  assert.equal(ekranDuzelt("anlatim", { ...iphone, tanidik: true }), "maclerim");
  // "kod", eski sürümün geçmişte bıraktığı ekrandır.
  for (const eski of ["kod", "yok-boyle"]) assert.deepEqual([false, true].map((tanidik) => ekranDuzelt(eski, { ...iphone, tanidik })), ["anlatim", "maclerim"]);
});

test("geçmişteki kapak ve alt ekranlar yalnızca bir Mac tanıyan telefonda yeniden açılır", () => {
  for (const ekran of ["kapak", "ajanlar", "mac"]) {
    assert.equal(ekranDuzelt(ekran, { tur: "iphone", anaEkran: true, tanidik: true }), ekran);
    assert.equal(ekranDuzelt(ekran, { tur: "iphone", anaEkran: true, tanidik: false }), "maclerim");
  }
});

test("Mac'in durumu: her bilgi birleşimi tek ve ayrı bir ada iner", () => {
  const d = (ek) => macDurumu({ yoklama: null, tailnet: null, beklenenApi: 1, ...ek });
  const acik = { acik: true }, kapali = { acik: false };
  const yanitsiz = { hata: { kod: "zaman-asimi" } };
  assert.equal(d({}), "denetleniyor", "hiçbir şey bilinmeyen Mac açık sayılmaz");
  assert.equal(d({ yoklama: { kimlik: kimlik() } }), "acik");
  assert.equal(d({ yoklama: { kimlik: kimlik({ api: 0 }) } }), "mac-eski");
  assert.equal(d({ yoklama: { kimlik: kimlik({ api: 2 }) } }), "sayfa-eski");
  assert.equal(d({ yoklama: yanitsiz, tailnet: acik }), "yanit-vermiyor");
  assert.equal(d({ yoklama: yanitsiz, tailnet: kapali }), "kapali");
  assert.equal(d({ yoklama: yanitsiz }), "ulasilamiyor", "liste yoksa kapalı mı, Tailscale mi bilinmez");
  assert.equal(d({ tailnet: kapali }), "kapali", "tailnet kapalı diyorsa 3 saniye beklenmez");
  assert.equal(d({ yoklama: { kimlik: kimlik() }, tailnet: kapali }), "acik", "Mac'in kendi yanıtı listeden üstündür");
  assert.equal(d({ yoklama: { hata: { kod: "izin-yok" } } }), "izin-yok");
  assert.equal(d({ yoklama: { kimlik: kimlik() }, cevrimici: false }), "cevrimdisi", "telefon çevrimdışıyken eski Açık gösterilmez");
});

test("yer: yanıt veren her Mac karttır, belirsizlik yer değiştirmez", () => {
  for (const taninan of [true, false]) {
    for (const s of ["acik", "mac-eski", "sayfa-eski"]) assert.equal(yerSec(s, taninan), "kart", s);
    for (const s of ["kapali", "yanit-vermiyor", "izin-yok"]) assert.equal(yerSec(s, taninan), "satir", s);
  }
  for (const s of ["denetleniyor", "cevrimdisi", "ulasilamiyor"]) {
    assert.equal(yerSec(s, true, "satir"), "satir", s);
    assert.equal(yerSec(s, true, "kart"), "kart", s);
    assert.equal(yerSec(s, true), "kart", s);
    assert.equal(yerSec(s, false), "satir", s);
  }
  assert.equal(yerTasi("kart", "satir", false), "kart", "ekran açıkken kart satıra inmez");
  assert.equal(yerTasi("kart", "satir", true), "satir");
  assert.equal(yerTasi("satir", "kart", false), "kart", "açılan Mac kullanılabilir yere çıkar");
});

test("genel uyarı yalnızca hiçbir Mac'e ulaşılamayınca ya da telefon çevrimdışıyken çıkar", () => {
  const m = (durum, taninan = true, dnsAdi = "a") => ({ durum, taninan, dnsAdi });
  const u = (macler, ek = {}) => genelUyari(macler, { cevrimici: true, sayfaninMaci: "a", ...ek });
  assert.equal(u([m("acik")]), null);
  assert.equal(u([m("denetleniyor")]), null, "daha bilinmiyor");
  assert.equal(u([m("ulasilamiyor")]), "ulasilamiyor");
  assert.equal(u([m("ulasilamiyor"), m("acik")]), null);
  assert.equal(u([m("ulasilamiyor"), m("mac-eski", false)]), null, "biri yanıt veriyorsa ağ vardır");
  assert.equal(u([m("kapali")]), null, "kapalı olduğu biliniyorsa listeyi veren biri vardır");
  assert.equal(u([]), null);
  assert.equal(u([m("acik")], { cevrimici: false }), "cevrimdisi");
  assert.equal(u([m("sayfa-eski")]), "sayfa-eski");
  assert.equal(u([m("sayfa-eski", true, "b")]), null, "sayfayı yenilemek başka Mac'in sürümünü değiştirmez");
});

test("özellik düğmesi: açılır ya da nedenini bilir", () => {
  const mac = (durum, ekran) => ({ durum, ozellikler: { ekran } });
  assert.equal(ozellikDurumu(mac("acik", true), "ekran", true), "acilir");
  assert.equal(ozellikDurumu(mac("denetleniyor", true), "ekran", true), "acilir", "son bilinen hâliyle denenir");
  assert.equal(ozellikDurumu(mac("acik", false), "ekran", true), "ozellik-kapali");
  assert.equal(ozellikDurumu(mac("acik", false), "ekran", false), "ozellik-kapali");
  assert.equal(ozellikDurumu(mac("acik", true), "ekran", false), "ekrani-yok");
  for (const d of ["kapali", "yanit-vermiyor", "ulasilamiyor", "cevrimdisi", "izin-yok"]) assert.equal(ozellikDurumu(mac(d, true), "ekran", true), "mac-kapali", d);
});

test("zaman kısa ve Türkçe yazılır", () => {
  const simdi = new Date(2026, 11, 28, 14, 0).getTime();
  const z = (dakika) => neZaman(simdi - dakika * 60_000, simdi);
  assert.equal(z(0.5), "az önce");
  assert.equal(z(-10), "az önce", "Mac'in saati ileri olabilir");
  assert.equal(z(12), "12 dk önce");
  assert.equal(z(3 * 60 + 40), "3 saat önce");
  assert.equal(neZaman(new Date(2026, 11, 27, 8, 5).getTime(), simdi), "dün 08.05");
  assert.equal(neZaman(new Date(2026, 11, 24, 8, 5).getTime(), simdi), "4 gün önce");
  assert.equal(neZaman(new Date(2026, 11, 12, 8, 5).getTime(), simdi), "12 Aralık");
  assert.equal(neZaman(new Date(2025, 11, 12, 8, 5).getTime(), simdi), "12 Aralık 2025");
  assert.equal(neZaman(NaN, simdi), "");
});

test("geçiş yönü: tarayıcı kaydırmayı oynattıysa bizimki oynamaz", () => {
  assert.equal(gecisSec({ onceki: 1, yeni: 0 }), "geri");
  assert.equal(gecisSec({ onceki: 0, yeni: 1 }), "ileri");
  assert.equal(gecisSec({ onceki: 1, yeni: 0, tarayiciOynatti: true }), "yok");
});

test("gezgin: it, geri gel, adımı değiştir", async () => {
  const gosterilen = [];
  let gezgin;
  const gecmis = new SahteGecmis((o) => gezgin.gecmisDegisti(o));
  gezgin = gezginKur({ gecmis, goster: (...a) => gosterilen.push(a) });
  gezgin.baslat("anlatim");
  gezgin.degistir("maclerim");
  assert.deepEqual(gosterilen.at(-1), ["maclerim", null, "solma", 0]);
  assert.equal(gecmis.yer, 0, "değiştirmek adım eklemez: listeden anlatıma geri kaydırılmaz");

  gezgin.ilerle("kapak", { ozellik: "ekran" });
  assert.deepEqual(gosterilen.at(-1), ["kapak", { ozellik: "ekran" }, "ileri", 1]);
  gezgin.degistir("kapak", { ozellik: "terminal" });
  assert.deepEqual([gosterilen.at(-1), gecmis.yer], [["kapak", { ozellik: "terminal" }, "solma", 1], 1]);
  gezgin.geri(); await tik();
  assert.deepEqual(gosterilen.at(-1), ["maclerim", null, "geri", 0]);
});

test("gezgin: yenilenen sayfa kaldığı adımda, durum değiştiyse doğru ekranda açılır", () => {
  const gecmis = new SahteGecmis();
  const kur = (tanidik) => {
    const g = [];
    const gezgin = gezginKur({ gecmis, goster: (...a) => g.push(a), duzelt: (ad) => ekranDuzelt(ad, { tanidik, tur: "iphone", anaEkran: false }) });
    return { gezgin, g };
  };
  const ilk = kur(true);
  ilk.gezgin.baslat("maclerim");
  ilk.gezgin.ilerle("kapak", { ozellik: "ekran" });
  const ikinci = kur(true);
  ikinci.gezgin.baslat("maclerim");
  assert.deepEqual(ikinci.g[0], ["kapak", { ozellik: "ekran" }, "yok", 1]);
  const ucuncu = kur(false);
  ucuncu.gezgin.baslat("anlatim");
  assert.equal(ucuncu.g[0][0], "anlatim");
});
