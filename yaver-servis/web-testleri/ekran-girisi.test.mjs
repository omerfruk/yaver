// Mac'e girişin durum makinesi ve görüntünün yerleşimi: tarayıcısız mantık.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ekranGirisiKur } from "../web/js/cekirdek/ekran-girisi.js";
import { kisitla, ortala, sigdir } from "../web/js/cekirdek/ekran-yerlesimi.js";

const b64 = (metin) => Buffer.from(metin).toString("base64");
const KAYITLI = { tip: "giris", kayitli: true };

function kur({ hatirlanan = null, hatirla = null } = {}) {
  const o = { hatirlanan, hatirla, sorular: [], yazilan: [], baglanma: 0 };
  o.giris = ekranGirisiKur({
    adOku: () => o.hatirlanan,
    adYaz: (ad) => { o.hatirlanan = ad; o.yazilan.push(ad); },
    hatirlaOku: () => o.hatirla,
    hatirlaYaz: (acik) => { o.hatirla = acik; },
    sor: (s) => o.sorular.push(s),
    baglan: () => { o.baglanma += 1; },
  });
  return o;
}

test("sor → gönderildi → yanlış → yeniden gönderildi → açık", () => {
  const o = kur();
  assert.equal(o.giris.ilkIleti("sor"), null, "yazılacak bir şey yokken bağlantı açılmaz");
  assert.deepEqual([o.giris.hal, o.sorular], ["soruluyor", [{ ad: null, hatirla: true, hata: null }]]);
  o.giris.gonder(" ornek ", "yanlis");
  assert.deepEqual([o.giris.hal, o.baglanma], ["bekliyor", 1]);
  o.giris.gonder("ornek", "ikinci dokunuş");
  assert.equal(o.baglanma, 1, "süren deneme varken ikincisi açılmaz");
  assert.deepEqual(o.giris.ilkIleti("sor"), { tip: "giris", kullanici: "ornek", parola: b64("yanlis"), hatirla: true });
  assert.equal(o.giris.hal, "gonderildi");
  assert.equal(o.giris.kapanisYutulur(4461), true, "yanlış bilgi kopma sayılmaz");
  assert.equal(o.giris.hal, "soruluyor");
  assert.equal(o.sorular.at(-1).ad, "ornek");
  assert.match(o.sorular.at(-1).hata, /^Kullanıcı adı ya da parola yanlış\. .+\.$/);
  assert.deepEqual(o.yazilan, [], "kabul edilmeyen ad saklanmaz");

  o.giris.gonder("ornek", "dogru");
  assert.deepEqual(o.giris.ilkIleti("sor").parola, b64("dogru"));
  o.giris.kabul();
  assert.deepEqual([o.giris.hal, o.yazilan, o.sorular.length, o.giris.kayitli], ["acik", ["ornek"], 2, true]);
});

test("Mac'te kayıt varsa sorulmaz; telefon yalnızca kayıtlı girişi ister", () => {
  const o = kur({ hatirlanan: "ornek" });
  for (let i = 0; i < 3; i++) {
    assert.deepEqual(o.giris.ilkIleti("kayitli"), KAYITLI);
    o.giris.kabul();
  }
  assert.deepEqual([o.sorular, o.yazilan, o.giris.kayitli], [[], [], true]);
});

test("hatırla açıkken kabul edilen parola telefonda bırakılmaz: sıradaki bağlantı Mac'teki kayıtla açılır", () => {
  const o = kur();
  o.giris.ilkIleti("sor"); o.giris.gonder("ornek", "dogru");
  assert.equal(o.giris.ilkIleti("sor").hatirla, true);
  o.giris.kabul();
  assert.deepEqual(o.giris.ilkIleti("kayitli"), KAYITLI, "parola ikinci kez yollanmaz");
  o.giris.kabul();
  // Mac saklayamadıysa bilet yine "sor" der; telefonun elinde parola kalmadığı için sorar.
  assert.equal(o.giris.ilkIleti("sor"), null);
  assert.deepEqual(o.sorular.at(-1), { ad: "ornek", hatirla: true, hata: null });
});

test("hatırla kapalıyken parola kapak açık kaldıkça bellekte durur; unutulunca yeniden sorulur", () => {
  const o = kur();
  o.giris.ilkIleti("sor"); o.giris.gonder("ornek", "dogru", false);
  assert.equal(o.hatirla, false, "anahtarın konumu hatırlanır");
  for (let i = 0; i < 3; i++) {
    assert.deepEqual(o.giris.ilkIleti("sor"), { tip: "giris", kullanici: "ornek", parola: b64("dogru"), hatirla: false });
    o.giris.kabul();
  }
  assert.deepEqual([o.sorular.length, o.giris.kayitli], [1, false]);
  o.giris.birak();
  assert.ok(o.giris.ilkIleti("sor"), "Yeniden Dene parolayı yeniden sormaz");
  o.giris.unut();
  assert.equal(o.giris.hal, "bos");
  assert.equal(o.giris.ilkIleti("sor"), null);
  assert.deepEqual(o.sorular.at(-1), { ad: "ornek", hatirla: false, hata: null });
});

test("yanlış çıkan parola bellekten hemen silinir, kendiliğinden ikinci kez denenmez", () => {
  const o = kur({ hatirlanan: "ornek" });
  o.giris.ilkIleti("sor"); o.giris.gonder("ornek", "eskimis", false); o.giris.ilkIleti("sor"); o.giris.kabul();
  o.giris.ilkIleti("sor");
  assert.equal(o.giris.kapanisYutulur(4461), true);
  assert.match(o.sorular.at(-1).hata, /^Parola yanlış\. /, "ad daha önce kabul edildiyse suç parolanın");
  assert.equal(o.giris.ilkIleti("sor"), null, "silinen parola yollanamaz");
});

test("kayıtlı parola geçmezse nedeniyle, alınamazsa nedensiz sorulur; kayıtlı giriş yeniden denenmez", () => {
  for (const [kod, hata] of [[4462, /^Mac’inde kayıtlı parola artık geçmiyor\. Yeni parolanı yaz\.$/], [4460, null]]) {
    const o = kur({ hatirlanan: "ornek" });
    o.giris.ilkIleti("kayitli");
    assert.equal(o.giris.kapanisYutulur(kod), true, String(kod));
    assert.deepEqual([o.giris.hal, o.giris.kayitli, o.sorular.length, o.sorular[0].ad], ["soruluyor", false, 1, "ornek"]);
    if (hata) assert.match(o.sorular[0].hata, hata); else assert.equal(o.sorular[0].hata, null);
    assert.equal(o.giris.ilkIleti("sor"), null);
    assert.equal(o.sorular.length, 1, "kullanıcı yazarken sayfasına dokunulmaz");
  }
});

test("giriş kapanışı olmayan kod yutulmaz; giriş gönderilmemişken hiçbiri yutulmaz", () => {
  const o = kur();
  for (const kod of [4460, 4461, 4462, 1000, 1006]) assert.equal(o.giris.kapanisYutulur(kod), false, `boşken ${kod}`);
  o.giris.ilkIleti("kayitli");
  for (const kod of [1000, 1006, 4401, 4403, 4461, 4463, 4500]) assert.equal(o.giris.kapanisYutulur(kod), false, `kayıtlı denerken ${kod}`);
  const p = kur();
  p.giris.ilkIleti("sor"); p.giris.gonder("ornek", "p"); p.giris.ilkIleti("sor");
  for (const kod of [1000, 1006, 4460, 4462, 4463]) assert.equal(p.giris.kapanisYutulur(kod), false, `yazılanı denerken ${kod}`);
  assert.equal(p.sorular.length, 1);
  p.giris.kabul();
  assert.equal(p.giris.kapanisYutulur(4461), false, "bağlıyken gelen kapanış kopmadır");
});

test("hiçbir hata metni suçlamaz, kod göstermez, ne yapılacağını söyler", () => {
  const metinler = [];
  for (const hatirlanan of [null, "ornek"]) {
    const o = kur({ hatirlanan });
    o.giris.ilkIleti("sor"); o.giris.gonder("ornek", "x"); o.giris.ilkIleti("sor"); o.giris.kapanisYutulur(4461);
    metinler.push(o.sorular.at(-1).hata);
  }
  const k = kur();
  k.giris.ilkIleti("kayitli"); k.giris.kapanisYutulur(4462);
  metinler.push(k.sorular.at(-1).hata);
  assert.equal(new Set(metinler).size, 3);
  for (const metin of metinler) {
    assert.match(metin, /yaz\.$/);
    assert.doesNotMatch(metin, /lütfen|başarısız|geçersiz|hata|!|\d/i);
  }
});

test("parola iletide UTF-8 baytlarının base64'üdür; ad kırpılır, parola kırpılmaz", () => {
  const o = kur();
  o.giris.ilkIleti("sor"); o.giris.gonder("  ornek ", " çğıİöşü 🔑 ");
  const ileti = o.giris.ilkIleti("sor");
  assert.equal(ileti.kullanici, "ornek");
  assert.equal(Buffer.from(ileti.parola, "base64").toString(), " çğıİöşü 🔑 ");
  assert.match(ileti.parola, /^[A-Za-z0-9+/]+=*$/);
});

test("Mac'teki kayıt sildirilince artık kayıtlı sayılmaz", () => {
  const o = kur();
  o.giris.ilkIleti("kayitli"); o.giris.kabul();
  o.giris.kayitSilindi();
  assert.equal(o.giris.kayitli, false);
});

// ---- yerleşim ----

const DIK = { en: 393, boy: 852, ust: 113, alt: 0, sol: 0, sag: 0, orta: 0.38 };
const YATAY = { en: 852, boy: 393, ust: 0, alt: 0, sol: 113, sag: 113, orta: 0.5 };
const MAC = { en: 2560, boy: 1600 };
const yakin = (a, b) => assert.ok(Math.abs(a - b) < 0.01, `${a} ≠ ${b}`);

test("dik: genişliğe sığar, ortası yüksekliğin %38'inde, üst denetimlerin altında", () => {
  const y = sigdir(DIK, MAC);
  yakin(y.olcek * MAC.en, 393); yakin(y.x, 0);
  yakin(y.y + (y.olcek * MAC.boy) / 2, 852 * 0.38);
  // Dik duran bir ekran üst denetimlerin altından başlar, alttan taşmaz.
  const uzun = sigdir(DIK, { en: 1080, boy: 1920 });
  yakin(uzun.y, 113); assert.ok(uzun.y + uzun.olcek * 1920 <= 852.01);
  // Klavye açıkken (alt pay) kalan yere sığar.
  const klavyeli = sigdir({ ...DIK, ust: 63, alt: 437, orta: 0 }, MAC);
  yakin(klavyeli.y, 63); yakin(klavyeli.olcek * MAC.en, 393);
});

test("yatay: yüksekliğin tamamı, yanlarda denetimlere yer; geniş ekran yine sığar", () => {
  const y = sigdir(YATAY, MAC);
  yakin(y.olcek * MAC.boy, 393); yakin(y.y, 0); yakin(y.x, (852 - y.olcek * MAC.en) / 2);
  const genis = sigdir(YATAY, { en: 5120, boy: 1440 });
  yakin(genis.x, 0); assert.ok(genis.y > 0);
});

test("yakınlaştırılmış görüntü kenardan ayrılmaz, köşesi denetimlerin altından çıkarılabilir", () => {
  const olcek = 1 / 3;
  const son = kisitla(DIK, MAC, { olcek, x: 9999, y: 9999 });
  yakin(son.x, 0); assert.ok(son.y <= DIK.ust && son.y >= 0);
  yakin(kisitla(DIK, MAC, { olcek, x: -9999, y: 0 }).x, 393 - MAC.en * olcek);
  const y = kisitla(YATAY, MAC, { olcek, x: 9999, y: 9999 });
  yakin(y.x, YATAY.sol); yakin(y.y, 0);
  const b = kisitla(DIK, { en: 5120, boy: 2880 }, { olcek, x: 0, y: -9999 });
  yakin(b.y, 852 - 2880 * olcek);
  // Alandan küçükse ortada durur.
  yakin(kisitla(YATAY, { en: 600, boy: 300 }, { olcek, x: 5, y: 5 }).x, (852 - 200) / 2);
});

test("ortala: istenen nokta görünen yerin ortasına gelir, kenarda sınıra dayanır", () => {
  const uzak = { en: 5120, boy: 2880 }, olcek = 1 / 3;
  const y = ortala(DIK, uzak, olcek, { x: 2560, y: 1440 });
  yakin(2560 * olcek + y.x, 393 / 2); yakin(1440 * olcek + y.y, (113 + 852) / 2);
  const kose = ortala(DIK, uzak, olcek, { x: 0, y: 0 });
  yakin(kose.x, 0); yakin(kose.y, 113);
});
