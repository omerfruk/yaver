// Mac'e girişi artık servis yapar (internal/ekran/ard.go). Aynı girişi yıllardır gerçek
// macOS'a karşı yapan noVNC'nin istemci kodu burada aynı girdilerle koşturulur; iki uygulama
// da ortak dosyadaki baytları üretmelidir. Dosya değişirse Go testi de kırılır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { belgeKur } from "./sahte-dom.mjs";
import { ekranOrtamiKur, kure } from "./sahte-rfb.mjs";

const hex = (bayt) => Buffer.from(bayt).toString("hex");
const hexten = (metin) => new Uint8Array(Buffer.from(metin, "hex"));

// noVNC özel anahtarı ve alanların dolgusunu buradan alır; sırası Go'dakiyle aynıdır.
let kaynak = new Uint8Array(0);
const rastgele = { subtle: globalThis.crypto.subtle, getRandomValues(dizi) { dizi.set(kaynak.subarray(0, dizi.length)); kaynak = kaynak.subarray(dizi.length); return dizi; } };

ekranOrtamiKur();
kure("window", { crypto: rastgele, addEventListener() {}, navigator: {} });
kure("document", belgeKur());
const { default: RFB } = await import("../web/ucuncu-taraf/novnc/core/rfb.js");
const { default: sifreleme } = await import("../web/ucuncu-taraf/novnc/core/crypto/crypto.js");

const vektorler = JSON.parse(readFileSync(new URL("../internal/ekran/testdata/ard-vektor.json", import.meta.url), "utf8"));

test("noVNC aynı girdilerle servisin yolladığı baytları üretir", async () => {
  assert.ok(vektorler.length >= 5);
  for (const v of vektorler) {
    kaynak = hexten(v.rastgele);
    const asal = hexten(v.asal);
    const istemci = { _rfbCredentials: { username: v.kullanici, password: v.parola }, _resumeAuthentication() {} };
    const anahtar = sifreleme.generateKey({ name: "DH", g: hexten(v.uretec), p: asal }, false, ["deriveBits"]);
    await RFB.prototype._negotiateARDAuthAsync.call(istemci, asal.length, hexten(v.sunucuAcik), anahtar);
    assert.equal(hex(istemci._rfbCredentials.ardCredentials) + hex(istemci._rfbCredentials.ardPublicKey), v.beklenen, v.ad);
    assert.equal(kaynak.length, 0, "rastgele baytların hepsi kullanılır");
  }
});
