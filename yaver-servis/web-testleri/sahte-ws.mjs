// Sahte servisin WebSocket yarısı: kabul, çerçeveleme ve iki sahte uç (kabuk, ekran).
// Elle yazıldı, çünkü Node'da yerleşik WebSocket sunucusu yok ve yeni bağımlılık eklenmiyor;
// yalnızca tarayıcının ve gerçek servisin kullandığı kadarı var.

import { createHash } from "node:crypto";

const AZAMI_ILETI = 1 << 20;   // internal/kopru, AzamiIleti
const KAPANIS_SURESI = 1000;
const ISLEM = { surdur: 0, metin: 1, ikili: 2, kapat: 8, yokla: 9, yanitla: 10 };

// Servisin kapanış nedenleri (internal/kopru ve internal/ekran, kapanis.go).
const NEDENLER = {
  1000: "oturum-bitti", 1003: "yalnizca-ikili", 4401: "erisim-kapandi", 4403: "baglanti-kesildi",
  4429: "cok-baglanti", 4500: "ic-hata", 4503: "ekran-paylasma-kapali",
  4400: "giris-gecersiz", 4460: "giris-gerekli", 4461: "giris-reddedildi", 4462: "kayitli-giris-gecersiz", 4463: "giris-desteklenmiyor",
};

function cerceve(islem, veri) {
  const uzun = veri.length > 0xffff, orta = veri.length > 125;
  const bas = Buffer.alloc(uzun ? 10 : orta ? 4 : 2);
  bas[0] = 0x80 | islem;
  bas[1] = uzun ? 127 : orta ? 126 : veri.length;
  if (uzun) bas.writeBigUInt64BE(BigInt(veri.length), 2);
  else if (orta) bas.writeUInt16BE(veri.length, 2);
  return Buffer.concat([bas, veri]);
}

// Yükseltilemeyen istekte null döner. Dönen `hat`:
//   yaz(veri)            ikili çerçeve
//   yazMetin(ileti)      köprünün kendi iletisi, JSON metin çerçevesi (yalnızca terminalde vardır)
//   kapat(kod)           kapanış çerçevesiyle kapatır; 1006 haber vermeden koparır
//   ileti(veri, metin)   gelen her bütün ileti için çağrılır; uç kendi işlevini buraya koyar
export function wsKabul(istek, soket, bas) {
  const anahtar = istek.headers["sec-websocket-key"];
  if (istek.headers.upgrade?.toLowerCase() !== "websocket" || !anahtar) return null;
  const kabul = createHash("sha1").update(`${anahtar}258EAFA5-E914-47DA-95CA-C5AB0DC85B11`).digest("base64");
  // Gerçek servis de yalnızca bunu tanır (internal/kopru, kabulSecenekleri).
  const altProtokol = istek.headers["sec-websocket-protocol"]?.split(",").some((p) => p.trim() === "binary") ? "Sec-WebSocket-Protocol: binary\r\n" : "";
  soket.write(`HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ${kabul}\r\n${altProtokol}\r\n`);
  soket.setNoDelay(true);

  let gelen = Buffer.alloc(0);
  let ilkIslem = null, parcalar = [], birikmis = 0;   // parçalı gelen ileti
  let bitti = false;
  const hat = {
    ileti() {},
    yaz(veri) { if (!bitti) soket.write(cerceve(ISLEM.ikili, Buffer.from(veri))); },
    yazMetin(ileti) { if (!bitti) soket.write(cerceve(ISLEM.metin, Buffer.from(JSON.stringify(ileti)))); },
    kapat(kod) {
      if (bitti) return;
      bitti = true;
      if (kod === 1006) return void soket.destroy();
      const govde = Buffer.alloc(2);
      govde.writeUInt16BE(kod);
      soket.end(cerceve(ISLEM.kapat, Buffer.concat([govde, Buffer.from(NEDENLER[kod] ?? "")])));
      setTimeout(() => soket.destroy(), KAPANIS_SURESI).unref();
    },
  };

  // Sıradaki çerçeveyi ayırır; daha tamamı gelmediyse null döner.
  function ayir() {
    if (gelen.length < 2) return null;
    let boy = gelen[1] & 0x7f, i = 2;
    if (gelen.length < (boy === 127 ? 10 : boy === 126 ? 4 : 2)) return null;
    if (boy === 126) { boy = gelen.readUInt16BE(2); i = 4; }
    else if (boy === 127) { boy = Number(gelen.readBigUInt64BE(2)); i = 10; }
    // İstemci her çerçeveyi maskeler; uzatma (sıkıştırma) hiç kabul edilmedi.
    if (!(gelen[1] & 0x80) || gelen[0] & 0x70) return hat.kapat(1002), null;
    if (birikmis + boy > AZAMI_ILETI) return hat.kapat(1009), null;
    if (gelen.length < i + 4 + boy) return null;
    const maske = gelen.subarray(i, i + 4);
    const veri = Buffer.from(gelen.subarray(i + 4, i + 4 + boy)).map((b, n) => b ^ maske[n & 3]);
    const cikan = { son: Boolean(gelen[0] & 0x80), islem: gelen[0] & 0x0f, veri };
    gelen = gelen.subarray(i + 4 + boy);
    return cikan;
  }

  function oku(parca) {
    gelen = Buffer.concat([gelen, parca]);
    for (let c; !bitti && (c = ayir());) {
      if (c.islem === ISLEM.kapat) { hat.kapat(c.veri.length < 2 ? 1000 : c.veri.readUInt16BE(0)); continue; }
      if (c.islem === ISLEM.yokla) { soket.write(cerceve(ISLEM.yanitla, c.veri)); continue; }
      if (c.islem === ISLEM.yanitla) continue;
      if (c.islem !== ISLEM.surdur) ilkIslem = c.islem;
      parcalar.push(c.veri);
      birikmis += c.veri.length;
      if (!c.son) continue;
      const veri = Buffer.concat(parcalar), metin = ilkIslem === ISLEM.metin;
      parcalar = []; birikmis = 0;
      hat.ileti(veri, metin);
    }
  }
  soket.on("data", oku);
  soket.on("end", () => soket.end());
  // Uç kendi `ileti` işlevini koymadan, yükseltmeyle birlikte gelen veri işlenmesin.
  if (bas.length) queueMicrotask(() => oku(bas));
  return hat;
}

const ISTEM = "$ ";

// Yankı kabuğu. Protokol internal/terminalkoprusu'nunkidir: ikili çerçeve ham bayttır, metin
// çerçevesi `{"tip":"boyut","sutun":…,"satir":…}`. Tanınmayan metin iletisi yok sayılır.
export function kabukOyna(hat, { ad, bilgi, boyutGecerli, bitti = () => {} }) {
  hat.yaz(`${ad}: sahte kabuk (${bilgi.oturum}, ${bilgi.sutun}×${bilgi.satir}). Yazdığın geri yazılır, Ctrl-D bitirir.\r\n${ISTEM}`);
  hat.ileti = (veri, metin) => {
    if (metin) {
      let i = null;
      try { i = JSON.parse(veri); } catch { /* gerçek köprü de yok sayar */ }
      if (i?.tip === "boyut" && boyutGecerli(i.sutun) && boyutGecerli(i.satir)) Object.assign(bilgi, { sutun: i.sutun, satir: i.satir });
      return;
    }
    if (veri.includes(4)) { bitti(); return hat.kapat(1000); }
    // latin1: baytlar olduğu gibi kalır, iki iletiye bölünmüş bir harf bozulmaz.
    const yanki = veri.toString("latin1").replaceAll("\r", `\r\n${ISTEM}`).replaceAll("\x7f", "\b \b");
    hat.yaz(Buffer.from(yanki, "latin1"));
  };
}

// Başka bir uygulamadaki terminalin yansıması: boyunu kendi söyler (internal/ayna) ve telefona sığmaz.
//   bos   yeni açılmış kabuk: yalnızca ilk satırda yazı vardır, pencerenin gerisi boştur
export function pencereOyna(hat, { sutun = 120, satir = 40, bos = false, bitti = () => {} } = {}) {
  let yazilan = "";
  const yer = bos ? 1 : satir;
  const son = () => `\x1b[${yer};1H\x1b[0m$ ${yazilan}\x1b[K\x1b[${yer};${yazilan.length + 3}H\x1b[?25h`;
  const satirlar = bos ? [] : Array.from({ length: satir - 1 }, (_, i) => `\x1b[${i + 1};1H\x1b[0;38;5;${(i % 6) + 1}m${String(i + 1).padStart(2)}\x1b[0m ${"yansıtılan terminalin uzun satırı ".repeat(4).slice(0, sutun - 6)}|`);
  hat.yaz(`\x1b[?2026h\x1b[?25l\x1b[8;${satir};${sutun}t\x1b[?7l\x1b[0m\x1b[2J\x1b[3J\x1b[H${satirlar.join("")}${son()}\x1b[?2026l`);
  hat.ileti = (veri, metin) => {
    if (metin) return undefined;
    if (veri.includes(4)) { bitti(); return hat.kapat(1000); }
    yazilan = veri.includes(13) ? "" : (yazilan + veri.toString()).slice(-60);
    return hat.yaz(son());
  };
}

export const EN = 1280, BOY = 800;
const AZAMI_IZ = 40;
const PARCA = 64 << 10;   // gerçek köprünün bir iletide yolladığı en çok bayt
let kare = null;

// Tek dikdörtgenlik FramebufferUpdate, Raw: soldan sağa kırmızı, yukarıdan aşağı yeşil artar.
function kareUret() {
  const bas = Buffer.alloc(16);
  bas.writeUInt16BE(1, 2);
  bas.writeUInt16BE(EN, 8);
  bas.writeUInt16BE(BOY, 10);
  const nokta = Buffer.alloc(EN * BOY * 4);
  for (let y = 0, i = 0; y < BOY; y++) for (let x = 0; x < EN; x++, i += 4) {
    // Ortadaki açık renk pencere ve düğmesi: isabet, yakınlaştırma ve yazının okunurluğu bununla görülür.
    const pencere = x >= 280 && x < 1000 && y >= 160 && y < 640, dugme = x >= 900 && x < 960 && y >= 590 && y < 614;
    const renk = dugme ? [0, 122, 255] : pencere ? (y < 188 ? [214, 214, 220] : [250, 250, 252]) : [(x * 255) / EN, (y * 255) / BOY, 160];
    nokta.set(renk, i);
  }
  return Buffer.concat([bas, nokta]);
}

function tanitim(ad) {
  const b = Buffer.alloc(24), isim = Buffer.from(ad);
  b.writeUInt16BE(EN, 0);
  b.writeUInt16BE(BOY, 2);
  // 32 bit, derinlik 24, küçük uçlu, gerçek renk; kırmızı ilk bayttadır.
  b.set([32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16], 4);
  b.writeUInt32BE(isim.length, 20);
  return Buffer.concat([b, isim]);
}

// Bağlantının ilk iletisi (internal/ekran, baglanti.go): `{tip:"giris", kayitli:true}` ya da
// `{tip:"giris", kullanici, parola, hatirla}`; parola UTF-8 baytlarının base64'üdür.
function girisIletisiCoz(veri, metin) {
  if (!metin) return null;
  let i;
  try { i = JSON.parse(String(veri)); } catch { return null; }
  if (i?.tip !== "giris") return null;
  if (i.kayitli === true) return i.kullanici === undefined && i.parola === undefined && !i.hatirla ? { kayitli: true } : null;
  if (typeof i.kullanici !== "string" || !i.kullanici || typeof i.parola !== "string" || !/^[A-Za-z0-9+/]+=*$/.test(i.parola)) return null;
  return { ad: i.kullanici, parola: String(Buffer.from(i.parola, "base64")), hatirla: i.hatirla === true };
}

// Gerçek servisin telefona göründüğü hâli: önce giriş iletisini bekler, Mac'e kendisi "girer",
// sonra en küçük RFB 3.8 sunucusu olur ve giriş istemez. Tek bir kare yollar, sonra değişmeyen
// bir ekran gibi susar. Fare ve tuşlar bir şey yapmaz, son gelenleri `bilgi`'de görünür.
//
// Piksel biçimi isteği uygulanmaz; tanıtımdaki biçim zaten noVNC'nin istediğidir.
//
//   giris      { ad, parola }: formdan yalnızca bununla girilir (yoksa her bilgi kabul edilir)
//   kayit      { var, gecersiz }: Mac'in Anahtar Zinciri'ndeki kaydın yerine geçer. Hatırla açık
//              giriş `var`'ı doğru yapar; `gecersiz` ise kayıtlı deneme 4462 alır ve kayıt silinir
//   bekleme    giriş yanıtından önce geçen ms (Mac yanlış denemelerden sonra geciktirir)
export async function ekranOyna(hat, { ad, bilgi, giris = null, kayit = { var: false }, bekleme = 0 }) {
  let gelen = Buffer.alloc(0), bekleyen = null;
  const dene = () => {
    if (!bekleyen || gelen.length < bekleyen.n) return;
    const { n, coz } = bekleyen;
    bekleyen = null;
    const veri = gelen.subarray(0, n);
    gelen = gelen.subarray(n);
    coz(veri);
  };
  // İletiler WebSocket çerçevelerine göre bölünmez; akıştan bayt sayarak okunur.
  const al = (n) => new Promise((coz) => { bekleyen = { n, coz }; dene(); });
  const istek = await new Promise((coz) => { hat.ileti = (veri, metin) => coz(girisIletisiCoz(veri, metin)); });
  hat.ileti = (veri, metin) => {
    if (metin) return hat.kapat(1003);
    gelen = Buffer.concat([gelen, veri]);
    dene();
  };
  if (!istek) return hat.kapat(4400);
  if (bekleme) await new Promise((t) => setTimeout(t, bekleme));
  if (istek.kayitli) {
    if (!kayit.var) return hat.kapat(4460);
    if (kayit.gecersiz) { Object.assign(kayit, { var: false, gecersiz: false }); return hat.kapat(4462); }
  } else {
    if (giris && (istek.ad !== giris.ad || istek.parola !== giris.parola)) return hat.kapat(4461);
    kayit.var = istek.hatirla;
  }
  bilgi.giris = istek.kayitli ? "kayitli" : "form";

  hat.yaz("RFB 003.008\n");
  await al(12);
  hat.yaz([1, 1]);   // tek güvenlik türü: None
  if ((await al(1))[0] !== 1) return hat.kapat(4400);
  hat.yaz([0, 0, 0, 0]);
  await al(1);
  hat.yaz(tanitim(ad));
  for (;;) {
    switch ((await al(1))[0]) {
      case 0: await al(19); break;                                    // SetPixelFormat
      case 2: await al(4 * (await al(3)).readUInt16BE(1)); break;     // SetEncodings
      case 3: {                                                       // FramebufferUpdateRequest
        const artimli = (await al(9))[0];
        if (artimli) break;      // ekran hiç değişmez; yanıtlansaydı 4 MB'lık kareler durmadan akardı
        kare ??= kareUret();
        for (let i = 0; i < kare.length; i += PARCA) hat.yaz(kare.subarray(i, i + PARCA));
        break;
      }
      case 4: {
        const t = await al(7);
        bilgi.tus = { basili: t[0] === 1, kod: t.readUInt32BE(3) };
        bilgi.tuslar = [...(bilgi.tuslar ?? []), `${t[0] ? "+" : "-"}${bilgi.tus.kod.toString(16)}`].slice(-AZAMI_IZ);
        break;
      }
      case 5: {
        const f = await al(5);
        bilgi.fare = { dugmeler: f[0], x: f.readUInt16BE(1), y: f.readUInt16BE(3) };
        // Son basıp bırakmalar; yalnızca yer değiştiren fare bunları silip götürmesin.
        if (f[0] !== (bilgi.basmalar?.at(-1)?.[0] ?? 0)) bilgi.basmalar = [...(bilgi.basmalar ?? []), Object.values(bilgi.fare)].slice(-AZAMI_IZ);
        break;
      }
      case 6: await al(Math.abs((await al(7)).readInt32BE(3))); break; // ClientCutText
      default: return hat.kapat(1000);
    }
  }
}
