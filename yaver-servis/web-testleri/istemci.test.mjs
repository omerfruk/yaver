import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import { istemciKur, ApiHatasi, kimlikDogrula, BEKLENEN_API, ZAMAN_ASIMI } from "../web/js/cekirdek/istemci.js";
import { sahteSunucu } from "./sahte-sunucu.mjs";

const yanit = (durum, govde) => async () => new Response(typeof govde === "string" ? govde : JSON.stringify(govde), { status: durum });
const hatasi = async (istemci, is = (i) => i.kimlik()) => {
  try { await is(istemci); } catch (h) { assert.ok(h instanceof ApiHatasi); return h; }
  return assert.fail("hata bekleniyordu");
};

test("istek verilen tabana gider ve hiçbir istek yetki başlığı taşımaz", async () => {
  const istekler = [];
  const getir = async (adres, secenek) => { istekler.push([adres, secenek]); return new Response('{"api":2,"cihazlar":[],"bilet":"b","oturumlar":[]}'); };
  await istemciKur({ getir }).kimlik();
  const obur = istemciKur({ getir, taban: "https://ev-mac.tail1234.ts.net:7443" });
  await obur.kimlik(); await obur.cihazlar(); await obur.biletAl("ekran"); await obur.oturumlar(); await obur.panoGonder("x"); await obur.ekranGirisiniUnut();
  assert.equal(istekler[0][0], "/api/kimlik");
  assert.equal(istekler[1][0], "https://ev-mac.tail1234.ts.net:7443/api/kimlik");
  // Servisin CORS izin listesinde yalnızca Content-Type vardır; başka başlık öbür Mac'e hiç gitmezdi.
  for (const [adres, s] of istekler) assert.deepEqual([Object.keys(s.headers).filter((b) => b !== "Content-Type"), s.credentials], [[], "omit"], adres);
});

test("sunucunun cümlesi öne geçer, yoksa kodun kendi cümlesi kullanılır", async () => {
  const kendi = await hatasi(istemciKur({ getir: yanit(409, { hata: "oturum-var", mesaj: "Bu adda bir oturum zaten var." }) }));
  assert.deepEqual([kendi.kod, kendi.durum, kendi.mesaj], ["oturum-var", 409, "Bu adda bir oturum zaten var."]);

  for (const kod of ["cihazlar-okunamadi", "tur-gecersiz", "ad-gecersiz", "izin-yok"]) {
    const yedek = await hatasi(istemciKur({ getir: yanit(400, { hata: kod }) }));
    assert.equal(yedek.kod, kod);
    assert.match(yedek.mesaj, /^[A-ZÇĞİÖŞÜ].+\.$/, kod);
  }
});

test("JSON olmayan ya da biçimi tutmayan yanıt ayrı bir hatadır", async () => {
  assert.equal((await hatasi(istemciKur({ getir: yanit(200, "<html>") }))).kod, "gecersiz-yanit");
  assert.equal((await hatasi(istemciKur({ getir: yanit(502, "<html>") }))).kod, "gecersiz-yanit");
  assert.equal((await hatasi(istemciKur({ getir: yanit(200, { ad: "x" }) }))).kod, "gecersiz-yanit");
  assert.equal((await hatasi(istemciKur({ getir: yanit(200, {}) }), (i) => i.biletAl("ekran"))).kod, "gecersiz-yanit");
  assert.equal((await hatasi(istemciKur({ getir: yanit(200, []) }), (i) => i.cihazlar())).kod, "gecersiz-yanit", "liste {cihazlar} içindedir");
  assert.equal((await hatasi(istemciKur({ getir: async () => { throw new TypeError("ağ"); } }))).kod, "ulasilamadi");
});

test("3 saniyede yanıt gelmezse istek kesilir", async (t) => {
  assert.equal(ZAMAN_ASIMI, 3000);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const getir = (_, { signal }) => new Promise((_, red) => signal.addEventListener("abort", () => red(new DOMException("", "AbortError"))));
  const bekleyen = hatasi(istemciKur({ getir }));
  t.mock.timers.tick(ZAMAN_ASIMI - 1);
  t.mock.timers.tick(1);
  assert.equal((await bekleyen).kod, "zaman-asimi");
});

test("zamanında gelen yanıttan sonra sayaç durur", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  let sinyal;
  await istemciKur({ getir: async (_, { signal }) => { sinyal = signal; return new Response('{"api":1}'); } }).kimlik();
  t.mock.timers.tick(ZAMAN_ASIMI * 2);
  assert.equal(sinyal.aborted, false);
});

test("başlıkları gelip gövdesi takılan yanıt da kesilir", async (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const getir = async (_, { signal }) => ({
    ok: true, status: 200,
    text: () => new Promise((_, red) => signal.addEventListener("abort", () => red(new DOMException("", "AbortError")))),
  });
  const bekleyen = hatasi(istemciKur({ getir }));
  await new Promise((t) => setImmediate(t));
  t.mock.timers.tick(ZAMAN_ASIMI);
  assert.equal((await bekleyen).kod, "zaman-asimi");
});

test("kimlik yanıtı tek biçime indirilir; özellik yalnızca true ise vardır", () => {
  const k = kimlikDogrula({ ad: "  Örnek  ", api: 1, ozellikler: { ekran: true, terminal: 1, bilinmeyen: true } });
  assert.equal(k.ad, "Örnek");
  assert.deepEqual(k.ozellikler, { ekran: true, terminal: false, tmux: false, dosya: false, pano: false, ajan: false });
  for (const kotu of [null, [], {}, { api: "1" }, { api: 1.5 }]) assert.throws(() => kimlikDogrula(kotu), ApiHatasi);
});

test("Mac'in resmi içeriğiyle gelir; PNG olmayan yanıt resim sayılmaz", async () => {
  const PNG = Uint8Array.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, ...Array.from({ length: 20_000 }, (_, i) => i % 256)]);
  let istenen;
  const istemci = istemciKur({ getir: async (...a) => { istenen = a; return new Response(PNG); } });
  const adres = await istemci.gorsel();
  assert.deepEqual(Buffer.from(adres.split(",")[1], "base64"), Buffer.from(PNG));
  assert.ok(adres.startsWith("data:image/png;base64,"));
  assert.deepEqual([istenen[0], istenen[1].method], ["/api/gorsel", "GET"]);
  assert.equal((await hatasi(istemciKur({ getir: async () => new Response("<svg onload=x>") }), (i) => i.gorsel())).kod, "gecersiz-yanit");
  assert.equal((await hatasi(istemciKur({ getir: async () => new Response(Buffer.concat([PNG, Buffer.alloc(600_000)])) }), (i) => i.gorsel())).kod, "gecersiz-yanit", "çok büyük");
  assert.equal((await hatasi(istemciKur({ getir: yanit(404, { hata: "gorsel-yok" }) }), (i) => i.gorsel())).kod, "gorsel-yok");
});

test("sahte servisle sözleşme: kimlik ve cihazlar; başka hesaptaki telefon reddedilir", async (t) => {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const istemci = istemciKur({ taban });

  assert.equal((await istemci.kimlik()).api, BEKLENEN_API);
  const [bu] = await istemci.cihazlar();
  assert.deepEqual([bu.dnsAdi, bu.isletimSistemi, bu.buCihaz], ["ornek-mac.tail1234.ts.net", "macOS", true]);
  // Alanlar gerçek servisinkiyle aynı olmalı; değişirse sahte-sunucu.mjs de değişir.
  const go = readFileSync(new URL("../internal/tailnet/durum.go", import.meta.url), "utf8");
  for (const alan of ["id", "ad", "dnsAdi", "isletimSistemi", "acik", "buCihaz"]) assert.ok(alan in bu && go.includes(`json:"${alan}"`), alan);

  await fetch(`${taban}/_sahte?izin=0`);
  for (const is of [(i) => i.kimlik(), (i) => i.cihazlar(), (i) => i.biletAl("ekran")]) {
    const h = await hatasi(istemci, is);
    assert.deepEqual([h.kod, h.durum], ["izin-yok", 403]);
  }
});
