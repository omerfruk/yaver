// Mac'ten küçültülmüş görüntü istemek: ne zaman, ne kadar; farenin asıl piksele çevrilmesi.
import { test } from "node:test";
import assert from "node:assert/strict";
import { ekranOlcegiKur, olcekIletisi, olcekSec } from "../web/js/cekirdek/ekran-olcegi.js";

const KODLAMALAR = new Uint8Array([2, 0, 0, 1, 0, 0, 0, 16]);
const ISTEK = new Uint8Array([3, 0, 0, 0, 0, 0, 20, 0, 11, 64]);
const fare = (x, y, dugmeler = 0) => new Uint8Array([5, dugmeler, x >> 8, x & 255, y >> 8, y & 255]);
const nokta = (v) => [v[2] * 256 + v[3], v[4] * 256 + v[5]];

function kur({ en = 5120, boy = 2880, hedef = 2560 } = {}) {
  const o = { tuval: { en, boy }, vazgecilen: 0 };
  o.olcek = ekranOlcegiKur({ boyut: () => ({ ...o.tuval }), sec: (b) => olcekSec(b, hedef), vazgecildi: () => { o.vazgecilen += 1; } });
  return o;
}

test("uzun kenar sınırı aşmayana dek tam yarılar seçilir; sığan ekran küçültülmez", () => {
  assert.equal(olcekSec({ en: 5120, boy: 2880 }, 2560), 0.5);
  assert.equal(olcekSec({ en: 6016, boy: 3384 }, 2560), 0.25);
  assert.equal(olcekSec({ en: 3024, boy: 1964 }, 2560), 0.5);
  assert.equal(olcekSec({ en: 2560, boy: 1440 }, 2560), 1);
  assert.equal(olcekSec({ en: 1080, boy: 3840 }, 2560), 0.5, "dik duran ekranda uzun kenar boydur");
});

test("ölçek iletisi macOS'un beklediği biçimdedir: tür 8, bir dolgu baytı, büyük uçlu float64", () => {
  assert.deepEqual([...olcekIletisi(0.5)], [8, 0, 0x3f, 0xe0, 0, 0, 0, 0, 0, 0]);
});

test("küçültme kodlamaların hemen ardından, ilk kareden önce ve bir kez istenir", () => {
  const { olcek } = kur();
  const renk = new Uint8Array(20);
  assert.deepEqual(olcek.cevir(renk), [renk]);
  assert.deepEqual(olcek.cevir(KODLAMALAR), [KODLAMALAR, olcekIletisi(0.5)]);
  assert.deepEqual(olcek.cevir(ISTEK), [ISTEK]);
  assert.deepEqual(olcek.cevir(KODLAMALAR), [KODLAMALAR], "noVNC kodlamaları sonradan yeniden yollayabilir");
});

test("küçük ekranda hiçbir ileti eklenmez ve değişmez", () => {
  const { olcek } = kur({ en: 1920, boy: 1080 });
  assert.deepEqual(olcek.cevir(KODLAMALAR), [KODLAMALAR]);
  assert.equal(olcek.bekliyor, false);
  assert.deepEqual(nokta(olcek.cevir(fare(700, 500))[0]), [700, 500]);
  assert.equal(olcek.olcek, 1);
});

test("fare asıl piksele çevrilir, düğmeler ve noVNC'nin arabelleği bozulmaz", () => {
  const o = kur();
  o.olcek.cevir(KODLAMALAR);
  o.olcek.cevir(ISTEK);
  assert.deepEqual(nokta(o.olcek.cevir(fare(1000, 800))[0]), [1000, 800], "yeni boy gelmeden tuval asıl boydadır");
  o.tuval = { en: 2560, boy: 1440 };
  const giden = fare(1000, 800, 1), [gelen] = o.olcek.cevir(giden);
  assert.deepEqual(nokta(gelen), [2001, 1601], "küçük pikselin ortası");
  assert.equal(gelen[1], 1);
  assert.deepEqual(nokta(giden), [1000, 800]);
  assert.deepEqual(nokta(o.olcek.cevir(fare(2559, 1439))[0]), [5119, 2879], "son piksel ekranın içinde kalır");
  // noVNC iletiyi büyük bir arabelleğin içinden verir.
  const arabellek = new Uint8Array(64);
  arabellek.set(fare(10, 20), 9);
  assert.deepEqual(nokta(o.olcek.cevir(arabellek.subarray(9, 15))[0]), [21, 41]);
});

test("Mac küçültmezse görüntü asıl boyuyla kullanılır ve fare değişmez", () => {
  const o = kur();
  o.olcek.cevir(KODLAMALAR);
  o.olcek.cevir(ISTEK);
  assert.equal(o.olcek.bekliyor, true);
  o.olcek.cevir(ISTEK);
  assert.equal(o.vazgecilen, 1);
  assert.equal(o.olcek.bekliyor, false);
  assert.equal(o.olcek.olcek, 1);
  assert.deepEqual(nokta(o.olcek.cevir(fare(1000, 800))[0]), [1000, 800]);
  o.olcek.cevir(ISTEK);
  assert.equal(o.vazgecilen, 1);
});

test("Mac'in çözünürlüğü bağlıyken değişse de oran aynı kalır", () => {
  const o = kur();
  o.olcek.cevir(KODLAMALAR);
  o.tuval = { en: 2560, boy: 1440 };
  assert.equal(o.olcek.olcek, 0.5);
  o.tuval = { en: 960, boy: 540 };
  assert.deepEqual(nokta(o.olcek.cevir(fare(100, 50))[0]), [201, 101]);
});

test("yeni boydaki ilk kare isteği bütün ekranadır, sonrakiler yalnızca değişene", () => {
  const o = kur();
  const degisen = new Uint8Array([3, 1, 0, 0, 0, 0, 10, 0, 5, 160]);
  const tam = new Uint8Array([3, 0, 0, 0, 0, 0, 10, 0, 5, 160]);
  o.olcek.cevir(KODLAMALAR);
  assert.deepEqual(o.olcek.cevir(ISTEK), [ISTEK]);
  o.tuval = { en: 2560, boy: 1440 };
  assert.deepEqual(o.olcek.cevir(degisen), [tam], "Mac boyu bildirmekle ilk isteği yanıtlamış sayabilir");
  assert.equal(degisen[1], 1, "noVNC'nin arabelleği bozulmaz");
  assert.deepEqual(o.olcek.cevir(degisen), [degisen]);
  o.tuval = { en: 960, boy: 540 };
  assert.deepEqual(o.olcek.cevir(degisen), [tam], "çözünürlük bağlıyken de değişir");
  assert.deepEqual(o.olcek.cevir(degisen), [degisen]);
});

test("boy değişmediyse kare istekleri olduğu gibi gider", () => {
  const degisen = new Uint8Array([3, 1, 0, 0, 0, 0, 10, 0, 5, 160]);
  for (const ekran of [{ en: 5120, boy: 2880 }, { en: 1920, boy: 1080 }]) {
    const { olcek } = kur(ekran);
    olcek.cevir(KODLAMALAR);
    olcek.cevir(ISTEK);
    for (let i = 0; i < 3; i += 1) assert.deepEqual(olcek.cevir(degisen), [degisen]);
  }
});
