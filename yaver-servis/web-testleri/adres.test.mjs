import { test } from "node:test";
import assert from "node:assert/strict";
import { macAdresi, macKonagi } from "../web/js/cekirdek/adres.js";
import { wsAdresi, biletliAdresAl } from "../web/js/cekirdek/bilet.js";
import { istemciKur, ApiHatasi } from "../web/js/cekirdek/istemci.js";
import { macleriSuz } from "../web/js/cekirdek/mac-listesi.js";

const SAYFA = { hostname: "ornek-mac.tail1234.ts.net", port: "7443" };

test("öbür Mac'in adresi https'tir ve sayfanın kapısını kullanır", () => {
  assert.equal(macAdresi("studyo.tail1234.ts.net", SAYFA), "https://studyo.tail1234.ts.net:7443");
  assert.equal(macAdresi("Studyo.Tail1234.ts.net.", SAYFA), "https://studyo.tail1234.ts.net:7443");
  assert.equal(macAdresi("studyo.tail1234.ts.net", { ...SAYFA, port: "7448" }), "https://studyo.tail1234.ts.net:7448");
  assert.equal(macAdresi("studyo.tail1234.ts.net", { ...SAYFA, port: "" }), "https://studyo.tail1234.ts.net", "443 yazılmaz");
});

// Cihaz listesi ağdan gelir; içindeki adrese pano, dosya ve parola gider.
const YABANCI = [
  "studyo.tail9999.ts.net", "kotu.example.com", "tail1234.ts.net", "ts.net", "a.b.tail1234.ts.net",
  "studyo.tail1234.ts.net.example.com", "studyo.tail1234.ts.net:9999", "studyo.tail1234.ts.net/x", "studyo.tail1234.ts.net@kotu.example.com",
  "kotu.example.com#.tail1234.ts.net", "kotu.example.com/.tail1234.ts.net", "kotu.example.com?.tail1234.ts.net", "kullanici@studyo.tail1234.ts.net",
  "-a.tail1234.ts.net", "a-.tail1234.ts.net", "a_b.tail1234.ts.net", ".tail1234.ts.net", "ı.tail1234.ts.net", "studyo.tail1234.ts.net\n", " studyo.tail1234.ts.net",
  "", null, undefined, 5, {}, ["studyo.tail1234.ts.net"],
];

test("sayfanın tailnet'inde olmayan ya da bozuk ada adres kurulmaz", () => {
  for (const ad of YABANCI) assert.equal(macAdresi(ad, SAYFA), null, JSON.stringify(ad));
});

test("sayfa tailnet'ten açılmadıysa başka hiçbir Mac'e gidilmez", () => {
  for (const hostname of ["127.0.0.1", "localhost", "ornek.example.com", "ornek.ts.net", ""]) {
    assert.equal(macAdresi("studyo.tail1234.ts.net", { hostname, port: "7443" }), null, hostname);
  }
  assert.equal(macAdresi("x.example.com", { hostname: "y.example.com", port: "" }), null, "aynı sonek yetmez, ts.net olmalı");
  assert.equal(macKonagi("studyo.tail1234.ts.net", { ...SAYFA, port: "7443/x" }), null);
});

test("listeden yalnızca bu tailnet'teki Mac'ler alınır", () => {
  const cihaz = (dnsAdi, ek = {}) => ({ id: "n", ad: "X", dnsAdi, isletimSistemi: "macOS", acik: true, ...ek });
  const gidilebilir = (ad) => macAdresi(ad, SAYFA) !== null;
  const macler = macleriSuz([
    cihaz("studyo.tail1234.ts.net."), ...YABANCI.map((ad) => cihaz(ad)).filter((c) => typeof c.dnsAdi !== "object"),
    cihaz("telefon.tail1234.ts.net", { isletimSistemi: "iOS" }), cihaz("pc.tail1234.ts.net", { isletimSistemi: "windows" }),
    cihaz("sunucu.tail1234.ts.net", { isletimSistemi: "linux" }), cihaz("bos.tail1234.ts.net", { isletimSistemi: undefined }), null, "x",
  ], gidilebilir);
  assert.deepEqual(macler.map((m) => m.dnsAdi), ["studyo.tail1234.ts.net"]);
  assert.deepEqual(macleriSuz({ cihazlar: [] }, gidilebilir), []);
  const [ev] = macleriSuz([cihaz("ev.tail1234.ts.net", { ad: " ", acik: "evet", sonGorulme: "2026-12-28T10:00:00Z" })], gidilebilir);
  assert.deepEqual([ev.ad, ev.acik, ev.sonGorulme], ["ev", false, Date.UTC(2026, 11, 28, 10)]);
  assert.equal(macleriSuz([cihaz("ev.tail1234.ts.net", { sonGorulme: "0001-01-01T00:00:00Z" })], gidilebilir)[0].sonGorulme, null, "Go'nun sıfır zamanı");
});

test("WebSocket adresi hedef Mac'e ve türe göre kurulur", () => {
  const kur = (ek) => wsAdresi({ dnsAdi: "studyo.tail1234.ts.net", sayfa: SAYFA, tur: "ekran", bilet: "abc-_~", ...ek });
  assert.equal(kur(), "wss://studyo.tail1234.ts.net:7443/ws/ekran?bilet=abc-_%7E");
  const terminal = new URL(kur({ tur: "terminal", sorgu: { oturum: "is & güç", bilet: "sahte" } }));
  assert.equal(terminal.pathname, "/ws/terminal");
  assert.equal(terminal.searchParams.get("oturum"), "is & güç");
  assert.deepEqual(terminal.searchParams.getAll("bilet"), ["abc-_~"]);
  assert.equal(kur({ dnsAdi: "kotu.example.com" }), null);
  for (const tur of ["dosya", "../x", ""]) assert.equal(kur({ tur }), null, tur);
  for (const bilet of ["", null, "a b", "a\r\nb"]) assert.equal(kur({ bilet }), null, String(bilet));
});

test("bilet her bağlantıda o Mac'ten yeniden alınır", async () => {
  const istekler = [];
  let sira = 0;
  const istemci = istemciKur({
    taban: "https://studyo.tail1234.ts.net:7443",
    getir: async (adres, s) => { istekler.push([adres, s.method, s.body]); return new Response(JSON.stringify({ bilet: `b${++sira}` })); },
  });
  const al = () => biletliAdresAl({ istemci, dnsAdi: "studyo.tail1234.ts.net", sayfa: SAYFA, tur: "terminal", sorgu: { oturum: "claude" } });
  assert.equal(await al(), "wss://studyo.tail1234.ts.net:7443/ws/terminal?oturum=claude&bilet=b1");
  assert.match(await al(), /bilet=b2$/);
  assert.deepEqual(istekler[0], ["https://studyo.tail1234.ts.net:7443/api/bilet", "POST", '{"tur":"terminal"}']);
  await assert.rejects(istemciKur({ getir: async () => new Response("{}") }).biletAl("ekran"), ApiHatasi);
});
