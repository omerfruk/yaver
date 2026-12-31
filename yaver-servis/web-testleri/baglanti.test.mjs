// Kapanış kodları ve kopunca ne yapılacağı.
import { test } from "node:test";
import assert from "node:assert/strict";
import { kapanisYorumla, kimlikYanitiYorumla } from "../web/js/cekirdek/kapanis.js";
import { baglantiBekcisiKur } from "../web/js/cekirdek/baglanti-bekcisi.js";
import { donmaOlcerKur } from "../web/js/cekirdek/donma.js";

const tik = () => new Promise((t) => setImmediate(t));

test("her kapanış kodunun eylemi ve nedeni", () => {
  const tablo = {
    1000: ["bitti", "oturum-bitti"], 1003: ["dur", "ic-hata"], 1009: ["dur", "ic-hata"], 4500: ["dur", "ic-hata"],
    4401: ["sor", "erisim-kapandi"], 1006: ["sor", "koptu"], 1001: ["sor", "koptu"], 4999: ["sor", "koptu"],
    4403: ["dur", "baglanti-kesildi"], 4429: ["dur", "cok-baglanti"], 4503: ["dur", "ekran-paylasma-kapali"],
    // Giriş kapanışları: hiçbiri kendiliğinden yeniden denenmez, yoksa yanlış parola Mac'e durmadan giderdi.
    4400: ["dur", "ic-hata"], 4460: ["dur", "giris-gerekli"], 4461: ["dur", "giris-reddedildi"],
    4462: ["dur", "kayitli-giris-gecersiz"], 4463: ["dur", "giris-desteklenmiyor"],
  };
  for (const [kod, beklenen] of Object.entries(tablo)) {
    const y = kapanisYorumla(Number(kod), "ekran");
    assert.deepEqual([y.eylem, y.neden], beklenen, kod);
    if (y.eylem !== "sor") assert.ok(y.baslik && /\.$/.test(y.metin), `${kod}: kullanıcıya ne olduğu söylenir`);
  }
  assert.equal(kapanisYorumla(4503, "ekran").baslik, "Ekran Paylaşma kapalı");
  assert.notEqual(kapanisYorumla(1000, "ekran").baslik, kapanisYorumla(1000, "terminal").baslik);
});

test("kopunca kimlik yanıtı sıradaki adımı belirler", () => {
  assert.equal(kimlikYanitiYorumla({ kimlik: {} }), "yeniden");
  assert.equal(kimlikYanitiYorumla({ hata: { kod: "zaman-asimi" } }), "bekle");
  assert.equal(kimlikYanitiYorumla({ hata: { kod: "izin-yok" } }), "izin-yok");
});

function kur(t) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const o = { haller: [], adresler: 0, kapatilan: 0, sorulan: 0, gorunur: true, an: 0, kimlik: {}, red: "zaman-asimi", bilet: null, uc: null };
  const bekci = baglantiBekcisiKur({
    tur: "ekran", gorunurMu: () => o.gorunur, simdi: () => o.an,
    adresAl: async () => { o.adresler += 1; if (o.bilet) throw o.bilet; return `wss://x/${o.adresler}`; },
    kimlikSor: async () => { o.sorulan += 1; if (!o.kimlik) throw { kod: o.red }; return o.kimlik; },
    bagla: (adres, uc) => { if (o.baglanamaz) throw new Error("tuval yok"); o.uc = uc; o.adres = adres; return () => { o.kapatilan += 1; }; },
    durum: (hal, ayrinti) => o.haller.push(ayrinti ? `${hal}:${ayrinti.neden}` : hal),
  });
  const ilerle = async (sure) => { t.mock.timers.tick(sure); await tik(); };
  return { o, bekci, ilerle };
}

test("ağ kopunca önce Mac'e sorulur, sonra yeni biletle yeniden bağlanılır", async (t) => {
  const { o, bekci, ilerle } = kur(t);
  bekci.baslat(); await tik();
  o.uc.acildi(); o.an = 60_000;
  o.uc.kapandi(1006); await tik();
  assert.deepEqual([o.sorulan, o.adresler], [1, 1]);
  await ilerle(0);
  assert.equal(o.adres, "wss://x/2", "her bağlantı yeni bilet ister");
  o.uc.acildi();
  assert.deepEqual(o.haller, ["baglaniyor", "bagli", "yeniden", "bagli"]);
  bekci.kapat();
});

test("4401'de erişim kapandıysa bekleyip dener, telefonun izni kalktıysa durur", async (t) => {
  const { o, bekci, ilerle } = kur(t);
  bekci.baslat(); await tik(); o.uc.acildi(); o.an = 60_000;
  o.kimlik = null;
  o.uc.kapandi(4401); await tik(); await ilerle(0);
  assert.equal(o.adresler, 2);
  o.uc.acildi(); o.an = 120_000; o.red = "izin-yok";
  o.uc.kapandi(4401); await tik(); await ilerle(60_000);
  assert.equal(o.haller.at(-1), "koptu:izin-yok");
  assert.equal(o.adresler, 2);
});

test("4403, 4429 ve 4503'te kendiliğinden yeniden bağlanılmaz; kullanıcı isterse denenir", async (t) => {
  for (const [kod, neden] of [[4403, "baglanti-kesildi"], [4429, "cok-baglanti"], [4503, "ekran-paylasma-kapali"], [1000, "oturum-bitti"], [4500, "ic-hata"]]) {
    await t.test(String(kod), async (t2) => {
      const { o, bekci, ilerle } = kur(t2);
      bekci.baslat(); await tik(); o.uc.acildi();
      o.uc.kapandi(kod); await tik(); await ilerle(120_000);
      bekci.oneGeldi(); await tik();
      assert.deepEqual([o.haller.at(-1), o.adresler, o.sorulan], [`koptu:${neden}`, 1, 0]);
      bekci.yenidenDene(); await tik();
      assert.equal(o.adresler, 2);
      bekci.kapat();
    });
  }
});

test("açılıp hemen kapanan bağlantı Mac'i durmadan yoklamaz; sonunda durur, öne gelince sürer", async (t) => {
  const { o, bekci, ilerle } = kur(t);
  bekci.baslat(); await tik();
  let sure = 0;
  while (bekci.hal !== "koptu" && sure < 600) {
    o.uc.acildi(); o.uc.kapandi(1006); await tik();
    const once = o.adresler;
    while (o.adresler === once && bekci.hal !== "koptu") { await ilerle(1000); sure += 1; }
  }
  assert.equal(o.haller.at(-1), "koptu:ulasilamiyor");
  assert.ok(o.adresler <= 9 && sure >= 55, `${o.adresler} deneme, ${sure} sn`);
  const once = o.adresler;
  bekci.oneGeldi(); await tik();
  assert.equal(o.adresler, once + 1);
  bekci.kapat();
});

test("arka planda denenmez, öne gelince beklemeden denenir", async (t) => {
  const { o, bekci, ilerle } = kur(t);
  bekci.baslat(); await tik(); o.uc.acildi(); o.an = 60_000;
  o.gorunur = false;
  o.uc.kapandi(1006); await tik(); await ilerle(300_000);
  assert.deepEqual([o.adresler, o.haller.at(-1)], [1, "yeniden"]);
  o.gorunur = true;
  bekci.oneGeldi(); await tik();
  assert.equal(o.adresler, 2);
  bekci.kapat();
});

test("donmuş sayfa öne gelince açık görünen bağlantı beklenmeden yenilenir; donmamışa dokunulmaz", async (t) => {
  const { o, bekci } = kur(t);
  bekci.baslat(); await tik(); o.uc.acildi();
  bekci.oneGeldi(); bekci.oneGeldi(44_000); await tik();
  assert.deepEqual([o.adresler, o.haller.at(-1)], [1, "bagli"]);
  bekci.oneGeldi(45_000); await tik();
  assert.deepEqual([o.adresler, o.kapatilan, o.haller.at(-1)], [2, 1, "yeniden"]);
  bekci.kapat();
  bekci.oneGeldi(300_000); await tik();
  assert.equal(o.adresler, 2, "kapatılmış bağlantı dirilmez");
});

test("kendi kapatılan ya da 4403 ile duran bağlantı uzun donmadan sonra da kendiliğinden açılmaz", async (t) => {
  const { o, bekci } = kur(t);
  bekci.baslat(); await tik(); o.uc.acildi();
  o.uc.kapandi(4403); await tik();
  bekci.oneGeldi(600_000); await tik();
  assert.deepEqual([o.adresler, o.haller.at(-1)], [1, "koptu:baglanti-kesildi"]);
});

test("bağlantıyı kuramayan özellik nedenini söyler, yeniden denenebilir", async (t) => {
  const { o, bekci } = kur(t);
  o.baglanamaz = true;
  bekci.baslat(); await tik();
  assert.equal(o.haller.at(-1), "koptu:ic-hata");
  o.baglanamaz = false;
  bekci.yenidenDene(); await tik(); o.uc.acildi();
  assert.equal(o.haller.at(-1), "bagli");
  bekci.kapat();
});

test("donma: işleyen sayaçta süre küçük, duran sayaçta gizli geçen süre kadardır", (t) => {
  t.mock.timers.enable({ apis: ["setInterval"] });
  let an = 0;
  const olcer = donmaOlcerKur({ simdi: () => an });
  assert.equal(olcer.gorundu(), 0, "hiç gizlenmedi");
  const gec = (sure, isler) => { for (let i = 0; i < sure; i += 1000) { an += 1000; if (isler) t.mock.timers.tick(1000); } };
  olcer.gizlendi(); gec(300_000, true);
  assert.ok(olcer.gorundu() <= 5000, "masaüstünde gizli sekme donmaz");
  olcer.gizlendi(); gec(300_000, false);
  assert.equal(olcer.gorundu(), 300_000);
  olcer.gizlendi(); gec(10_000, true); gec(60_000, false); t.mock.timers.tick(5000);
  assert.ok(olcer.gorundu() >= 60_000, "sayaç görünürlük olayından önce uyansa da unutulmaz");
});

test("kapatılan bekçi geç gelen olayla dirilmez; bilet hatası söylenir", async (t) => {
  const { o, bekci, ilerle } = kur(t);
  bekci.baslat(); await tik();
  const eskiUc = o.uc;
  bekci.kapat();
  assert.equal(o.kapatilan, 1);
  eskiUc.acildi(); eskiUc.kapandi(1006); await tik(); await ilerle(60_000);
  assert.deepEqual([o.haller, o.adresler], [["baglaniyor"], 1]);

  o.bilet = { kod: "izin-yok" };
  bekci.baslat(); await tik();
  assert.equal(o.haller.at(-1), "koptu:izin-yok");
  o.bilet = { kod: "tur-gecersiz", mesaj: "Güncelle." };
  bekci.baslat(); await tik();
  assert.equal(o.haller.at(-1), "koptu:bilet");
  // Sonuncusu servis yeniden başlarken Tailscale'in kendi verdiği, biçimi bizim olmayan yanıttır.
  for (const kod of ["ulasilamadi", "zaman-asimi", "gecersiz-yanit"]) {
    o.bilet = { kod };
    bekci.baslat(); await tik();
    assert.equal(o.haller.at(-1), "yeniden", kod);
  }
  bekci.kapat();
});
