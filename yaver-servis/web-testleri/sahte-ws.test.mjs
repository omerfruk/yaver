// Sahte servisin WebSocket'leri: ekran ve terminal bunlarla denenir, bu yüzden bilet akışı,
// baytlar ve kapanış kodları gerçek servisinkiyle aynı olmalıdır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { connect } from "node:net";
import { runInNewContext } from "node:vm";
import { istemciKur } from "../web/js/cekirdek/istemci.js";
import { sahteSunucu, EKRAN_GIRISI, KOPRU } from "./sahte-sunucu.mjs";
import { EN, BOY } from "./sahte-ws.mjs";

const SURE = { timeout: 5000 };

async function kur(t, secenekler) {
  const sunucu = sahteSunucu(secenekler).listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const kapi = sunucu.address().port, taban = `http://127.0.0.1:${kapi}`;
  const istemci = istemciKur({ taban });
  const bilet = async (tur) => (await istemci.biletAl(tur)).bilet;
  return {
    kapi, bilet, istemci,
    senaryo: async (s) => (await fetch(`${taban}/_sahte?${s}`)).json(),
    baglan: async (tur, sorgu = "") => baglanti(`ws://127.0.0.1:${kapi}/ws/${tur}?bilet=${await bilet(tur)}${sorgu}`),
    baglanti: (yol) => baglanti(`ws://127.0.0.1:${kapi}${yol}`),
  };
}

function baglanti(adres) {
  const ws = new WebSocket(adres);
  ws.binaryType = "arraybuffer";
  let gelen = Buffer.alloc(0), acildi = false, uyan = () => {};
  ws.onmessage = (o) => { gelen = Buffer.concat([gelen, Buffer.from(o.data)]); uyan(); };
  let acildiHaber = () => {};
  const acildiSozu = new Promise((coz) => { acildiHaber = coz; });
  ws.onopen = () => { acildi = true; acildiHaber(); };
  const kapanis = new Promise((coz) => { ws.onclose = (o) => { acildiHaber(); coz({ kod: o.code, neden: o.reason, acildi }); }; });
  return {
    kapanis, acildi: acildiSozu,
    yolla: (veri) => ws.send(typeof veri === "string" ? veri : Uint8Array.from(veri)),
    async al(n) {
      while (gelen.length < n) await new Promise((coz) => { uyan = coz; });
      const veri = gelen.subarray(0, n);
      gelen = gelen.subarray(n);
      return veri;
    },
    async oku(son) {
      while (!gelen.includes(son)) await new Promise((coz) => { uyan = coz; });
      return String(await this.al(gelen.indexOf(son) + Buffer.byteLength(son)));
    },
  };
}

test("terminal: karşılar, ham baytı geri yazar, boyut iletisini alır, Ctrl-D bitirir", SURE, async (t) => {
  const s = await kur(t);
  const b = await s.baglan("terminal", "&oturum=deneme&sutun=100&satir=30");
  assert.match(await b.oku("\r\n$ "), /sahte kabuk \(deneme, 100×30\)/);
  b.yolla(Buffer.from("ls ş\r"));
  assert.equal(await b.oku("\r\n$ "), "ls ş\r\n$ ");
  b.yolla('{"tip":"boyut","sutun":44,"satir":20}');
  b.yolla('{"tip":"boyut","sutun":0,"satir":20}');
  b.yolla('{"tip":"bilinmeyen"}');
  b.yolla("bozuk");
  b.yolla(Buffer.from("x"));
  assert.equal(await b.oku("x"), "x", "metin çerçevesi kabuğa yazılmaz");
  assert.deepEqual((await s.senaryo("")).baglantilar, [{ mac: "ornek-mac", tur: "terminal", oturum: "deneme", sutun: 44, satir: 20 }]);
  b.yolla([4]);
  assert.deepEqual(await b.kapanis, { kod: 1000, neden: "oturum-bitti", acildi: true });
});

test("ekran: RFB 3.8 selamlaşması, tek bütün kare, fare ve tuş yutulur", SURE, async (t) => {
  const s = await kur(t);
  await s.senaryo("ozellik=ekran");
  const b = await s.baglan("ekran");
  await b.acildi;
  b.yolla(girisIletisi("ornek", "herhangi", false));
  assert.equal(String(await b.al(12)), "RFB 003.008\n");
  b.yolla(Buffer.from("RFB 003.008\n"));
  assert.deepEqual([...await b.al(2)], [1, 1]);
  b.yolla([1]);
  assert.equal((await b.al(4)).readUInt32BE(0), 0);
  b.yolla([1]);
  const tanitim = await b.al(24);
  assert.deepEqual([tanitim.readUInt16BE(0), tanitim.readUInt16BE(2), tanitim[4]], [EN, BOY, 32]);
  assert.equal(String(await b.al(tanitim.readUInt32BE(20))), "Örnek Mac");

  // İletiler çerçeve sınırına uymaz: biri ikiye bölünür, ikisi tek çerçevede gelir.
  b.yolla([2, 0, 0, 2, 0, 0, 0, 0, 0]);
  b.yolla([0, 0, 1, 3, 1, 0, 0, 0, 0, 0, 1, 0, 1]);
  b.yolla([6, 0, 0, 0, 0, 0, 0, 2, 65, 66, 4, 1, 0, 0, 0, 0, 0xff, 0x0d, 5, 1, 1, 0, 0, 200]);
  b.yolla([3, 0, 0, 0, 0, 0, EN >> 8, EN & 255, BOY >> 8, BOY & 255]);
  const bas = await b.al(16);
  assert.deepEqual([bas.readUInt16BE(2), bas.readUInt16BE(8), bas.readUInt16BE(10), bas.readInt32BE(12)], [1, EN, BOY, 0]);
  const kare = await b.al(EN * BOY * 4);
  assert.ok(kare[4 * (EN - 1)] > kare[0] && kare[4 * EN * (BOY - 1) + 1] > kare[1], "degrade");
  const [bilgi] = (await s.senaryo("")).baglantilar;
  assert.deepEqual([bilgi.tus, bilgi.fare], [{ basili: true, kod: 0xff0d }, { dugmeler: 1, x: 256, y: 200 }]);
  b.yolla("metin");
  assert.equal((await b.kapanis).kod, 1003);
});

const girisIletisi = (kullanici, parola, hatirla) => JSON.stringify({ tip: "giris", kullanici, parola: Buffer.from(parola).toString("base64"), hatirla });
const KAYITLI = '{"tip":"giris","kayitli":true}';

test("ekran girişi: ilk iletiyle; yanlış bilgi 4461, hatırla kaydı oluşturur, bilet kipi söyler, Unut siler", SURE, async (t) => {
  const s = await kur(t);
  await s.senaryo(`ozellik=ekran&ekran-giris=${EKRAN_GIRISI}`);
  const [ad, parola] = EKRAN_GIRISI.split(":");
  const gir = async (ileti) => { const b = await s.baglan("ekran"); await b.acildi; b.yolla(ileti); return b; };
  const selam = async (b) => {
    assert.equal(String(await b.al(12)), "RFB 003.008\n");
    b.yolla(Buffer.from("RFB 003.008\n"));
    assert.deepEqual([...await b.al(2)], [1, 1], "telefona giriş sorulmaz");
    b.yolla([1]);
    assert.equal((await b.al(4)).readUInt32BE(0), 0);
  };
  const kip = async () => (await s.istemci.biletAl("ekran")).giris;

  assert.equal(await kip(), "sor");
  assert.equal((await s.istemci.biletAl("terminal")).giris, undefined);
  assert.deepEqual(await (await gir(KAYITLI)).kapanis, { kod: 4460, neden: "giris-gerekli", acildi: true });
  assert.deepEqual(await (await gir(girisIletisi(ad, "yanlis", true))).kapanis, { kod: 4461, neden: "giris-reddedildi", acildi: true });
  for (const bozuk of ["merhaba", '{"tip":"giris"}', '{"tip":"giris","kayitli":true,"hatirla":true}', `{"tip":"giris","kullanici":"${ad}","parola":"düz metin"}`]) {
    assert.equal((await (await gir(bozuk)).kapanis).kod, 4400, bozuk);
  }
  assert.equal(await kip(), "sor", "yanlış ya da bozuk giriş kayıt oluşturmaz");

  await selam(await gir(girisIletisi(ad, parola, false)));
  assert.equal(await kip(), "sor", "hatırla kapalıyken saklanmaz");
  await selam(await gir(girisIletisi(ad, parola, true)));
  assert.equal(await kip(), "kayitli");
  await selam(await gir(KAYITLI));

  await s.senaryo("ekran-kayit=gecersiz");
  assert.equal((await (await gir(KAYITLI)).kapanis).kod, 4462);
  assert.equal(await kip(), "sor", "geçmeyen kayıt silinir");

  await s.senaryo("ekran-kayit=1");
  await s.istemci.ekranGirisiniUnut();
  assert.equal(await kip(), "sor");
});

test("bilet: olmadan, ikinci kez, başka uçta ve izin kalkınca geçmez", SURE, async (t) => {
  const s = await kur(t);
  const red = async (yol, neden) => assert.deepEqual(await s.baglanti(yol).kapanis, { kod: 1006, neden: "", acildi: false }, neden);
  await red("/ws/terminal", "biletsiz");
  await red("/ws/terminal?bilet=uydurma", "uydurma");
  await red(`/ws/ekran?bilet=${await s.bilet("terminal")}`, "başka uç");
  await red(`/ws/olmayan?bilet=${await s.bilet("terminal")}`, "olmayan uç");
  await red(`/_mac/studyo/ws/terminal?bilet=${await s.bilet("terminal")}`, "başka Mac");
  const bilet = await s.bilet("terminal");
  const b = s.baglanti(`/ws/terminal?bilet=${bilet}`);
  await b.oku("$ ");
  await red(`/ws/terminal?bilet=${bilet}`, "ikinci kez");
  const kalan = await s.bilet("terminal");
  await s.senaryo("izin=0&ws-kes=4401");
  assert.equal((await b.kapanis).kod, 4401);
  await red(`/ws/terminal?bilet=${kalan}`, "başka hesaptaki telefon");
});

test("kapanış kodları denenebilir", SURE, async (t) => {
  const s = await kur(t, { wsKapat: 4403 });
  assert.deepEqual(await (await s.baglan("terminal")).kapanis, { kod: 4403, neden: "baglanti-kesildi", acildi: true });
  await s.senaryo("ws-kapat=0&ws-sure=20");
  assert.equal((await (await s.baglan("terminal")).kapanis).kod, 1006, "yalnız süre: haber vermeden kopar");
  await s.senaryo("ws-sure=0");
  assert.equal((await (await s.baglan("ekran")).kapanis).kod, 4503, "ekran özelliği kapalı");
  const b = await s.baglan("terminal");
  await b.oku("$ ");
  await s.senaryo("ws-kes=4429");
  assert.equal((await b.kapanis).kod, 4429);
  assert.match((await s.senaryo("ws-kes=7")).hata, /geçersiz/);
});

test("çerçeveleme: yoklama yanıtlanır, parçalı ileti birleşir, maskesiz çerçeve kapatır", SURE, async (t) => {
  const s = await kur(t);
  const soket = connect(s.kapi, "127.0.0.1");
  t.after(() => soket.destroy());
  let gelen = Buffer.alloc(0), uyan = () => {};
  soket.on("data", (d) => { gelen = Buffer.concat([gelen, d]); uyan(); });
  const bekle = async (parca) => {
    while (!gelen.includes(parca)) await new Promise((coz) => { uyan = coz; });
    gelen = gelen.subarray(gelen.indexOf(parca) + parca.length);
  };
  const maskeli = (ilk, metin) => Buffer.from([ilk, 0x80 | metin.length, 1, 2, 3, 4, ...Buffer.from(metin).map((b, i) => b ^ [1, 2, 3, 4][i & 3])]);
  soket.write(`GET /ws/terminal?bilet=${await s.bilet("terminal")} HTTP/1.1\r\nHost: yerel\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Protocol: binary\r\n\r\n`);
  await bekle(Buffer.from("Sec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo="));
  await bekle(Buffer.from("Sec-WebSocket-Protocol: binary\r\n\r\n"));
  await bekle(Buffer.from("$ "));
  soket.write(Buffer.concat([maskeli(0x02, "ab"), maskeli(0x89, "yo"), maskeli(0x80, "cd")]));
  await bekle(Buffer.from([0x8a, 2, ...Buffer.from("yo")]));
  await bekle(Buffer.from([0x82, 4, ...Buffer.from("abcd")]));
  soket.write(Buffer.from([0x82, 1, 65]));
  await bekle(Buffer.from([0x88, 2, 1002 >> 8, 1002 & 255]));
});

test("köprü WebSocket'i de sahte sunucuya çevirir ve gerçek WebSocket nesnesi verir", () => {
  class Soket { static OPEN = 1; constructor(...a) { this.a = a; } send() {} }
  const window = { fetch() {}, WebSocket: Soket };
  runInNewContext(KOPRU, { window, URL, location: { href: "http://127.0.0.1:7750/", origin: "http://127.0.0.1:7750" } });
  const ac = (adres, ...kalan) => new window.WebSocket(adres, ...kalan);
  assert.deepEqual(ac("wss://ornek-mac.tail1234.ts.net:7443/ws/ekran?bilet=x", ["binary"]).a, ["ws://127.0.0.1:7750/ws/ekran?bilet=x", ["binary"]]);
  assert.deepEqual(ac("wss://studyo.tail1234.ts.net:7443/ws/terminal?bilet=x").a, ["ws://127.0.0.1:7750/_mac/studyo/ws/terminal?bilet=x"]);
  assert.equal(window.WebSocket.OPEN, 1);
  assert.equal(Object.getPrototypeOf(ac("ws://127.0.0.1:1/")), Soket.prototype, "noVNC alanları nesnenin kendi prototipinde arar");
});
