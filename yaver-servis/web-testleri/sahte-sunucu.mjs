// Arayüzü gerçek servis olmadan geliştirmek için sahte Yaver servisi.
//
//   node yaver-servis/web-testleri/sahte-sunucu.mjs [--port 7750] [--sonek tail1234.ts.net]
//
// Senaryo çalışırken değiştirilir (yanıt o anki ayardır):
//
//   curl 'http://127.0.0.1:7750/_sahte?ozellik=ekran,terminal'
//
//   izin=0|1                      her istek reddedilir (telefon başka bir Tailscale hesabında)
//   api=<sayı>                    /api/kimlik'teki api sürümü
//   ad=<metin>                    Mac'in adı
//   ozellik=ekran,terminal        açık görünen özellikler (boş: hepsi kapalı)
//   gorsel=<PNG dosyası>          Mac'in kartında duracak kendi resmi (boş: yok, kart çizimle durur)
//   gecikme=<ms>                  her /api yanıtından önce beklenir
//   ulasilamaz=1|0                /api bağlantıları yanıtsız koparılır
//   kod=<ek>                      stil dosyasının sonuna yorum ekler (yeni arayüz sürümü)
//   macler=karisik|tek            tailnet'teki öbür Mac'ler (aşağıdaki KARISIK ya da hiç)
//   mac=<etiket>&hal=<hal>        öbür Mac'lerden birini ekler ya da değiştirir. hal:
//                                 acik | sessiz (Yaver yok) | kapali (tailnet'te çevrimdışı) |
//                                 takili (hiç yanıt vermez) | eski | yeni (api sürümü)
//   mac=<etiket>&hal=sil          listeden çıkarır
//   mac=…&ad=…&ozellik=…&izin=0   yukarıdakilerin o Mac'e uygulanmışı
//   oturumlar=<ad>,<ad>*,…        terminal oturumları; yıldızlı olan Yaver'in açtığı değildir (boş: hiç yok).
//                                 `ozellik` içinde `tmux` yoksa oturum da yoktur, her bağlantı ayrı kabuktur
//   pencereler=<program>:<klasör>:<uygulama>:<dk>:<başlık>,…   tmux dışında açık terminaller; program "claude" ya
//                                 da "codex" ise ajandır, "zsh" ise boş kabuk (boş: hiç yok)
//                                 "Terminal" dışındaki uygulamalarınki telefonda açılır: 120×78'lik sahte ekran,
//                                 "zsh"de yalnızca ilk satırı dolu
//   pencere-kapat=<kod>|0         o ekran açılmadan bu kodla kapanır (4470: izin bekleniyor, 4471, 4472, 4473)
//   ajanlar=<durum>:<başlık>:<pencere kimliği>,…   (kimlik isteğe bağlı: ajan terminalde açılır) kod ajanları; durum: bekliyor | calisiyor | bitti (Orca'da) ya da acik (tmux'ta;
//                                 başlığı oturumun adıdır). `ozellik` içinde `ajan` yoksa bölüm görünmez
//   orca-telefonda=1              Orca'ya bir telefon eşlidir: ajan sayfasında onun uygulamasını açan düğme çıkar
//   ajan-hata=<hata kodu>|0       ajanı göstermek bu hatayı verir (ajan-yok, orca-yok)
//   ws-kes=<kod>                  açık WebSocket'leri şimdi bu kodla kapatır (1006: haber vermeden)
//   ws-kapat=<kod>&ws-sure=<ms>   her yeni WebSocket açıldıktan ms sonra bu kodla kapanır; yalnız
//                                 süre verilirse 1006, yalnız kod verilirse hemen (ws-kapat=0: kapanmaz)
//   ekran-giris=<ad>:<parola>     giriş sayfasından yalnızca bu bilgiyle girilir (0: her bilgi kabul edilir);
//                                 komut satırında `--ekran-giris` ornek:dogru-parola demektir
//   ekran-kayit=1|0|gecersiz      Mac'te kayıtlı giriş var, yok ya da var ama parolası artık geçmiyor.
//                                 "Bu Mac'te hatırla" açık giriş de kaydı oluşturur
//   ekran-bekleme=<ms>            giriş yanıtı bu kadar gecikir
//   dosyalar=<ad>:<bayt>:<dk>,…   ortak klasör; bayt ve "kaç dakika önce değişti" yazılmayabilir (boş: klasör boş)
//   dosya-hata=<hata kodu>|0      liste, yükleme ve dosya bileti, o uçta geçerliyse bu hatayı verir
//                                 (klasor-acilamadi, dosya-okunamadi, dosya-yok, disk-dolu, dosya-yazilamadi, cok-buyuk)
//   yukleme-hizi=<bayt/sn>        yükleme bu hızda okunur (0: sınırsız); ilerleme çizgisini görmek için
//   pano=<metin>                  Mac'in panosundaki metin (boş: pano boş)
//   pano-hata=<hata kodu>|0       pano uçları, o uçta geçerliyse bu hatayı verir
//                                 (pano-yok, metin-degil, cok-buyuk, pano-okunamadi, pano-yazilamadi)
//   sifirla=1                     başlangıç ayarına döner
//
// Yanıttaki `baglantilar` açık WebSocket'lerdir: terminalin son boyutu, ekrana son gelen fare ve tuş.
//
// Terminale bağlanınca, gerçek serviste olduğu gibi, olmayan oturum açılır; Ctrl-D oturumu bitirir,
// `ws-kes=1000` ise yalnızca ayırır.
//
// `/ws/ekran` ve `/ws/terminal` gerçek servisteki gibi tek kullanımlık bilet ister ve
// sahte-ws.mjs'teki uçlara bağlanır. Ekran için özellik açık olmalıdır (`ozellik=ekran`), yoksa
// 4503 gelir. `--ws-kapat=4401` ve `--ws-sure=5000` yukarıdakileri baştan ayarlar.
//
// Öbür Mac'ler aynı sunucudadır: `/_mac/<etiket>/api/…`. Tarayıcıda açılan sayfaya küçük
// bir köprü betiği eklenir (KOPRU); `https://<etiket>.<sonek>:<kapı>` adresine giden her
// istek ve WebSocket oraya çevrilir ve sayfa kendini `ornek-mac.<sonek>` adresinde sanır. Arayüzün kendi
// kodu değişmez. `--kapak` ile Ekran düğmesi `ornek-kapak.js`'i açar; `--swsiz` ile service
// worker kurulmaz, değişen dosya ilk yenilemede görünür (kuruluysa bir açılış geriden gelir).
//
// Yalnızca 127.0.0.1 dinler; kimlik denetimi yoktur, gerçek ağa açılacak bir şey değildir.

import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { readFileSync } from "node:fs";
import { createHash, randomBytes } from "node:crypto";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";
import { wsKabul, kabukOyna, pencereOyna, ekranOyna } from "./sahte-ws.mjs";

const BILET_SURESI = 30_000;
const WEB = fileURLToPath(new URL("../web/", import.meta.url));

const TURLER = {
  ".html": "text/html; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".webmanifest": "application/manifest+json",
};

const HATALAR = {
  "istek-gecersiz": [400, "İstek anlaşılamadı. Sayfayı yenileyip yeniden dene."],
  "oturum-ad-gecersiz": [400, "Bu ad kullanılamaz. Türkçe harf ve boşluk olmadan en çok 32 harf, rakam, tire ya da alt çizgi yaz; tireyle başlama."],
  "oturum-var": [409, "Bu adda bir oturum zaten var. Başka bir ad yaz."],
  "tmux-yok": [409, "Mac’inde tmux kurulu değil. Kurmak için Mac’indeki Terminal’de “brew install tmux” yaz."],
  "oturum-yok": [404, "Bu oturum artık yok. Başka bir yerden kapatılmış."],
  "oturum-bizim-degil": [403, "Bu oturumu Yaver açmadı. Onu Mac’inde açtığın terminalden kapat."],
};

// Dosya ve pano uçlarının hataları; cümleler internal/api'dekilerle aynıdır. Üçüncü öğe hatanın
// çıkabileceği uçlardır: `dosya-hata` ve `pano-hata` yalnızca oralarda etki eder.
const AKTARIM_HATALARI = {
  "dosya-ad-gecersiz": [400, "Bu dosya adı kullanılamaz. Adı kısalt, başındaki noktayı ve özel işaretleri çıkar, sonra yeniden dene.", []],
  "dosya-yok": [404, "Bu dosya artık yok. Listeyi yenile.", ["bilet", "indir"]],
  "klasor-acilamadi": [503, "Mac’indeki İndirilenler/Yaver klasörü açılamadı. Mac’inde Yaver’e İndirilenler klasörü için izin verdiğini denetle.", ["liste", "yukle", "bilet", "indir"]],
  "dosya-okunamadi": [500, "Dosyalar okunamadı. Yeniden dene.", ["liste", "bilet", "indir"]],
  "dosya-yazilamadi": [500, "Dosya Mac’ine yazılamadı. Yeniden dene.", ["yukle"]],
  "disk-dolu": [507, "Mac’inde yer kalmadı. Yer açıp yeniden dene.", ["yukle"]],
  "yukleme-kesildi": [400, "Gönderme yarıda kesildi. Yeniden dene.", ["yukle"]],
  "cok-buyuk": [413, "Dosya çok büyük. En çok 2 GB’lık dosya gönderilebilir.", ["yukle"]],
  "metin-bos": [400, "Gönderilecek metin yok. Önce bir şey yaz ya da yapıştır.", []],
  "pano-bos": [409, "Mac’inin panosunda metin yok. Mac’inde bir metin kopyalayıp yeniden dene.", []],
  "pano-cok-buyuk": [413, "Metin çok uzun. En çok 1 MB metin gönderilebilir.", []],
  "pano-yok": [503, "Bu Mac’te pano kullanılamıyor.", ["pano-al", "pano-gonder"]],
  "metin-degil": [409, "Mac’inin panosundaki içerik düz metin değil. Yalnızca metin alınabilir.", ["pano-al"]],
  "pano-okunamadi": [500, "Mac’inin panosu okunamadı. Yeniden dene.", ["pano-al"]],
  "pano-yazilamadi": [500, "Metin Mac’inin panosuna konamadı. Yeniden dene.", ["pano-gonder"]],
};
export const DOSYA_SINIRI = 2 * 1024 ** 3;
export const PANO_SINIRI = 1024 * 1024;
// Bundan büyük yüklemenin yalnızca boyutu tutulur; indirilince aynı boyda dolgu gelir.
const SAKLANAN_BOYUT = 4 * 1024 * 1024;
const INDIRME_HEDEFLERI = ["document", "empty"];

// internal/dosya'daki AdGecerli ile aynı kural.
export function dosyaAdiGecerli(ad) {
  if (typeof ad !== "string" || !ad || Buffer.byteLength(ad) > 255 || ad.startsWith(".") || !ad.isWellFormed()) return false;
  if (/[/\\\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/u.test(ad)) return false;
  return !/[.\p{White_Space}]$/u.test(ad);
}

// "ad.txt" varsa "ad (2).txt", o da varsa "ad (3).txt".
function bosAd(dosyalar, ad) {
  const nokta = ad.lastIndexOf(".");
  const [govde, uzanti] = nokta > 0 ? [ad.slice(0, nokta), ad.slice(nokta)] : [ad, ""];
  let aday = ad;
  for (let no = 2; dosyalar.some((d) => d.ad === aday); no++) aday = `${govde} (${no})${uzanti}`;
  return aday;
}

// internal/yetki'deki cspOlustur ile aynı metin (testli): burada geçen sayfa orada da geçsin.
export function cspOlustur(sonek, kapiEki) {
  let baglanti = "'self'";
  if (sonek) baglanti += ` https://*.${sonek}${kapiEki} wss://*.${sonek}${kapiEki}`;
  return `default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src ${baglanti}; frame-ancestors 'none'; base-uri 'none'; form-action 'self'`;
}

export const BASLIKLAR = {
  "X-Content-Type-Options": "nosniff",
  "Referrer-Policy": "no-referrer",
  "Cross-Origin-Resource-Policy": "same-site",
  "X-Frame-Options": "DENY",
  "Vary": "Origin",
};

const SAAT = 3_600_000;
// Alanlar internal/pencere'deki Pencere ile aynıdır.
const pencereKur = (program, klasor, uygulama = "iTerm", dakika = "5", ...kalan) => {
  const sira = kalan.pop(), baslik = kalan.join(":");
  return {
    id: `pencere-ttys${String(sira).padStart(3, "0")}-${100 + sira}`, program, ...(program === "zsh" ? { kabuk: true } : {}),
    ...(["claude", "codex"].includes(program) ? { ajan: program } : {}), ...(baslik ? { baslik, durum: "bitti" } : {}),
    klasor, uygulama, zaman: new Date(Date.now() - Number(dakika) * 60_000).toISOString().replace(/\.\d+/, ""),
    ...(uygulama === "Terminal" ? {} : { acilir: true }),
  };
};
const macKur = (ek = {}) => ({ hal: "acik", izin: true, api: 2, ad: "Örnek Mac", ozellik: [], gorulme: null, oturumlar: new Map(), pencereler: [], ajanlar: [], orcaTelefonda: false, ajanHata: null, gosterilen: [], ...ek });

// Mac'lerim ekranının her durumu bir arada. "ornek-mac" sayfanın geldiği Mac'tir.
const KARISIK = {
  studyo: { ad: "Stüdyo" },
  "ev-mac": { ad: "Ev Mac’i", hal: "kapali", gorulme: 3 * SAAT },
  "yedek-mac": { ad: "Yedek Mac", hal: "sessiz" },
  "salon-mac": { ad: "Salon", hal: "eski" },
};
// Tailnet'teki Mac olmayan cihazlar listede gelir ama gösterilmez.
const DIGER_CIHAZLAR = [["telefon", "iOS"], ["sunucu", "linux"], ["oyun-pc", "windows"]];

export const KOPRU = `
const BEN = "ornek-mac";
const cevir = (adres) => {
  const a = new URL(adres, location.href);
  const m = /^([a-z0-9-]+)\\.[a-z0-9-]+\\.ts\\.net$/.exec(a.hostname);
  if (!m) return adres;
  const on = m[1] === BEN ? "" : "/_mac/" + m[1];
  return on + a.pathname + a.search;
};
const asil = window.fetch;
window.fetch = (adres, secenek) => asil(typeof adres === "string" ? cevir(adres) : adres, secenek);
// Alt sınıf değil vekil: noVNC, verilen nesnenin kendi prototipinde WebSocket'in alanlarını arar.
window.WebSocket = new Proxy(window.WebSocket, {
  construct(Asil, [adres, ...kalan]) {
    const yol = cevir(adres);
    return new Asil(yol === adres ? adres : location.origin.replace(/^http/, "ws") + yol, ...kalan);
  },
});
// Dosya yüklemesi XMLHttpRequest ile, indirme sayfaya eklenen bir bağlantıya tıklanarak yapılır.
const Xhr = window.XMLHttpRequest;
if (Xhr) {
  const asilAc = Xhr.prototype.open;
  Xhr.prototype.open = function (yontem, adres, ...kalan) { return asilAc.call(this, yontem, cevir(adres), ...kalan); };
}
window.document?.addEventListener("click", (olay) => { const bag = olay.target.closest?.("a[download]"); if (bag) bag.href = cevir(bag.href); }, true);
`;

const WS_TURLERI = ["ekran", "terminal"];
export const EKRAN_GIRISI = "ornek:dogru-parola";
function girisCoz(metin) {
  if (!metin || metin === "0") return null;
  const [ad, ...parola] = metin.split(":");
  return { ad, parola: parola.join(":") };
}
const OTURUM = /^(?!-)[A-Za-z0-9_-]{1,32}$/;
const boyutGecerli = (n) => Number.isInteger(n) && n >= 1 && n <= 1000;

function kapanisKodu(metin) {
  const kod = Number(metin);
  if (kod !== 0 && !(Number.isInteger(kod) && kod >= 1000 && kod <= 4999)) throw new RangeError(`geçersiz kapanış kodu: ${metin}`);
  return kod;
}

export function sahteSunucu({ sonek = "tail1234.ts.net", kapi = 7443, kopru = false, kapak = false, swsiz = false, wsKapat = 0, wsSure = 0, ekranGiris = "", gunluk = () => {} } = {}) {
  let genel, macler;
  let oturumNo = 0;
  const biletler = new Map();
  const aciklar = new Map();   // açık WebSocket → /_sahte'de görünen bilgisi
  const wsKes = (kod) => { for (const hat of aciklar.keys()) hat.kapat(kod); };
  const sifirla = () => {
    genel = { gecikme: 0, ulasilamaz: false, kod: "", wsKapat, wsSure, ekranGiris, ekranBekleme: 0 };
    macler = new Map([["ornek-mac", macKur()]]);
  };
  sifirla();
  const ben = () => macler.get("ornek-mac");

  const yaz = (yanit, durum, govde) => {
    yanit.writeHead(durum, { "Content-Type": "application/json; charset=utf-8", "Cache-Control": "no-store" });
    yanit.end(JSON.stringify(govde) + "\n");
  };
  const hata = (yanit, kod) => yaz(yanit, HATALAR[kod][0], { hata: kod.replace(/^oturum-ad-/, "ad-"), mesaj: HATALAR[kod][1] });
  const izinYok = (yanit) => yaz(yanit, 403, { hata: "izin-yok", mesaj: "Bu isteğe izin verilmiyor." });

  // Mac'in Anahtar Zinciri'ndeki uzak ekran girişinin yerine geçer; parola tutulmaz.
  const ekranKayitlari = new WeakMap();
  function ekranKaydi(mac) {
    if (!ekranKayitlari.has(mac)) ekranKayitlari.set(mac, { var: false, gecersiz: false });
    return ekranKayitlari.get(mac);
  }

  // Ortak klasör ve pano Mac başınadır; `sifirla` Mac'leri yeniden kurduğu için bunlar da sıfırlanır.
  const aktarimlar = new WeakMap();
  function aktarim(mac) {
    if (!aktarimlar.has(mac)) aktarimlar.set(mac, { dosyalar: [], dosyaHata: null, hiz: 0, bekleyenler: new Set(), pano: "", panoHata: null });
    return aktarimlar.get(mac);
  }
  // Hız değişince süren bekleme de biter: yavaşlığı kaldıran test, okunmakta olan parçanın
  // kalan süresini beklemez.
  function yavasla(a, sure) {
    return new Promise((coz) => {
      const bitir = () => { clearTimeout(sayac); a.bekleyenler.delete(bitir); coz(); };
      const sayac = setTimeout(bitir, sure);
      a.bekleyenler.add(bitir);
    });
  }
  function hizAyarla(a, hiz) {
    a.hiz = hiz;
    for (const bitir of [...a.bekleyenler]) bitir();
  }
  const aktarimHatasi = (yanit, kod) => yaz(yanit, AKTARIM_HATALARI[kod][0], { hata: kod.replace(/^(dosya|pano)-(?=ad-|cok-)/, ""), mesaj: AKTARIM_HATALARI[kod][1] });
  // Ayarlanmış hata bu uçta çıkabiliyorsa yanıtı yazar ve doğru döner.
  function ayarliHata(yanit, kod, uc) {
    if (!kod || !AKTARIM_HATALARI[kod]?.[2].includes(uc)) return false;
    aktarimHatasi(yanit, kod);
    return true;
  }
  const zaman = (an) => new Date(an).toISOString().replace(/\.\d+/, "");
  const dosyaYaniti = (d) => ({ ad: d.ad, boyut: d.boyut, degisim: zaman(d.degisim) });

  function dosyaBileti(mac, yanit, ad) {
    if (!dosyaAdiGecerli(ad)) return aktarimHatasi(yanit, "dosya-ad-gecersiz");
    const a = aktarim(mac);
    if (ayarliHata(yanit, a.dosyaHata, "bilet")) return undefined;
    if (!a.dosyalar.some((d) => d.ad === ad)) return aktarimHatasi(yanit, "dosya-yok");
    const bilet = randomBytes(16).toString("base64url");
    biletler.set(bilet, { mac, tur: "dosya", ad, bitis: Date.now() + BILET_SURESI });
    return yaz(yanit, 200, { bilet });
  }

  async function dosyaYukle(mac, istek, yanit, ad) {
    const a = aktarim(mac);
    if (istek.headers["content-type"] !== "application/octet-stream") { istek.resume(); return hata(yanit, "istek-gecersiz"); }
    if (!dosyaAdiGecerli(ad)) { istek.resume(); return aktarimHatasi(yanit, "dosya-ad-gecersiz"); }
    if (Number(istek.headers["content-length"]) > DOSYA_SINIRI) { istek.resume(); return aktarimHatasi(yanit, "cok-buyuk"); }
    const parcalar = [];
    let boyut = 0;
    try {
      for await (const parca of istek) {
        boyut += parca.length;
        if (boyut <= SAKLANAN_BOYUT) parcalar.push(parca);
        if (a.hiz) await yavasla(a, parca.length / a.hiz * 1000);
      }
    } catch {
      // Yarıda kesilen yükleme klasöre konmaz.
      return undefined;
    }
    if (!istek.complete) return undefined;
    if (ayarliHata(yanit, a.dosyaHata, "yukle")) return undefined;
    const dosya = { ad: bosAd(a.dosyalar, ad), boyut, degisim: Date.now(), icerik: boyut <= SAKLANAN_BOYUT ? Buffer.concat(parcalar) : null };
    a.dosyalar.unshift(dosya);
    return yaz(yanit, 201, dosyaYaniti(dosya));
  }

  // Gerçek servisteki gibi bilet arar; gömme hedefi bileti harcamadan reddedilir.
  function dosyaIndir(mac, istek, yanit, ad, bilet) {
    const hedef = istek.headers["sec-fetch-dest"];
    if (istek.method !== "GET" || (hedef && !INDIRME_HEDEFLERI.includes(hedef)) || istek.headers["sec-fetch-site"] === "cross-site") return izinYok(yanit);
    const b = biletler.get(bilet);
    biletler.delete(bilet);
    if (!b || b.mac !== mac || b.tur !== "dosya" || b.ad !== ad || Date.now() >= b.bitis) return izinYok(yanit);
    const a = aktarim(mac);
    if (ayarliHata(yanit, a.dosyaHata, "indir")) return undefined;
    const dosya = a.dosyalar.find((d) => d.ad === ad);
    if (!dosya) return aktarimHatasi(yanit, "dosya-yok");
    yanit.writeHead(200, {
      "Content-Type": "application/octet-stream", "Content-Length": dosya.boyut, "Cache-Control": "no-store", "Accept-Ranges": "none",
      "Content-Disposition": `attachment; filename*=UTF-8''${encodeURIComponent(dosya.ad)}`,
      "Content-Security-Policy": "default-src 'none'; sandbox",
    });
    return yanit.end(dosya.icerik ?? Buffer.alloc(dosya.boyut, "."));
  }

  function panoAl(mac, yanit) {
    const a = aktarim(mac);
    if (ayarliHata(yanit, a.panoHata, "pano-al")) return undefined;
    if (!a.pano) return aktarimHatasi(yanit, "pano-bos");
    yanit.writeHead(200, { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" });
    return yanit.end(a.pano);
  }

  async function panoGonder(mac, istek, yanit) {
    const a = aktarim(mac);
    const parcalar = [];
    for await (const p of istek) parcalar.push(p);
    const govde = Buffer.concat(parcalar);
    if (!/^text\/plain(;\s*charset=utf-8)?$/i.test(istek.headers["content-type"] ?? "")) return hata(yanit, "istek-gecersiz");
    if (ayarliHata(yanit, a.panoHata, "pano-gonder")) return undefined;
    if (!govde.length) return aktarimHatasi(yanit, "metin-bos");
    if (govde.length > PANO_SINIRI) return aktarimHatasi(yanit, "pano-cok-buyuk");
    a.pano = govde.toString("utf8");
    yanit.writeHead(204).end();
    return undefined;
  }

  function ayarla(p) {
    if (p.has("sifirla")) sifirla();
    if (p.has("macler")) {
      macler = new Map([["ornek-mac", ben()]]);
      if (p.get("macler") === "karisik") for (const [etiket, m] of Object.entries(KARISIK)) macler.set(etiket, macKur(m));
    }
    const etiket = p.get("mac") ?? "ornek-mac";
    if (!macler.has(etiket)) macler.set(etiket, macKur({ ad: etiket }));
    const mac = macler.get(etiket);
    if (p.get("hal") === "sil") macler.delete(etiket);
    else if (p.has("hal")) mac.hal = p.get("hal");
    if (p.has("izin")) mac.izin = p.get("izin") !== "0";
    if (p.has("api")) mac.api = Number(p.get("api"));
    if (p.has("ad")) mac.ad = p.get("ad");
    if (p.has("ozellik")) mac.ozellik = p.get("ozellik").split(",").filter(Boolean);
    if (p.has("gorsel")) {
      const resim = p.get("gorsel") ? readFileSync(p.get("gorsel")) : null;
      mac.gorsel = resim?.subarray(1, 4).toString() === "PNG" ? resim : null;
    }
    if (p.has("orca-telefonda")) mac.orcaTelefonda = p.get("orca-telefonda") === "1";
    if (p.has("ajan-hata")) mac.ajanHata = p.get("ajan-hata") === "0" ? null : p.get("ajan-hata");
    if (p.has("ajanlar")) mac.ajanlar = p.get("ajanlar").split(",").filter(Boolean).map((a, i) => ajanKur(...a.split(":"), i));
    if (p.has("pencereler")) mac.pencereler = p.get("pencereler").split(",").filter(Boolean).map((a, i) => pencereKur(...a.split(":"), i));
    if (p.has("pencere-kapat")) mac.pencereKapat = Number(p.get("pencere-kapat"));
    if (p.has("oturumlar")) {
      mac.oturumlar.clear();
      p.get("oturumlar").split(",").filter(Boolean).forEach((o, i) => oturumKur(mac, o.replace("*", ""), { bizim: !o.endsWith("*"), acilis: Date.now() - (i * 7 + 2) * 60_000, pencere: 1 + (i % 3) }));
    }
    if (p.has("gecikme")) genel.gecikme = Number(p.get("gecikme"));
    if (p.has("kod")) genel.kod = p.get("kod");
    if (p.has("ulasilamaz")) genel.ulasilamaz = p.get("ulasilamaz") === "1";
    if (p.has("ws-kapat")) genel.wsKapat = kapanisKodu(p.get("ws-kapat"));
    if (p.has("ws-sure")) genel.wsSure = Number(p.get("ws-sure"));
    if (p.has("ekran-giris")) genel.ekranGiris = p.get("ekran-giris");
    if (p.has("ekran-bekleme")) genel.ekranBekleme = Number(p.get("ekran-bekleme"));
    if (p.has("ekran-kayit")) Object.assign(ekranKaydi(mac), { var: p.get("ekran-kayit") !== "0", gecersiz: p.get("ekran-kayit") === "gecersiz" });
    if (p.has("dosyalar")) {
      aktarim(mac).dosyalar = p.get("dosyalar").split(",").filter(Boolean).map((d, i) => {
        const [ad, boyut = "1200", dakika = String(i * 90 + 5)] = d.split(":");
        return { ad, boyut: Number(boyut), degisim: Date.now() - Number(dakika) * 60_000, icerik: null };
      });
    }
    const hataAyari = (ad) => (p.get(ad) === "0" || !p.get(ad) ? null : p.get(ad));
    if (p.has("dosya-hata")) aktarim(mac).dosyaHata = hataAyari("dosya-hata");
    if (p.has("yukleme-hizi")) hizAyarla(aktarim(mac), Number(p.get("yukleme-hizi")));
    if (p.has("pano")) aktarim(mac).pano = p.get("pano");
    if (p.has("pano-hata")) aktarim(mac).panoHata = hataAyari("pano-hata");
    if (p.has("ws-kes")) wsKes(kapanisKodu(p.get("ws-kes")) || 1006);
    return { ...genel, ad: mac.ad, gosterilen: mac.gosterilen, macler: Object.fromEntries([...macler].map(([e, m]) => [e, m.hal])), baglantilar: [...aciklar.values()] };
  }

  function biletVer(mac, yanit, govde) {
    if (typeof govde?.tur !== "string") return yaz(yanit, 400, { hata: "istek-gecersiz", mesaj: "İstek anlaşılamadı. Sayfayı yenileyip yeniden dene." });
    // `ad` yalnızca ve mutlaka dosya biletinde verilir.
    if ((govde.tur === "dosya") !== (govde.ad !== undefined)) return hata(yanit, "istek-gecersiz");
    if (govde.tur === "dosya") return dosyaBileti(mac, yanit, govde.ad);
    if (!WS_TURLERI.includes(govde.tur)) return yaz(yanit, 400, { hata: "tur-gecersiz", mesaj: "Bu bağlantı türü bu Mac’te yok. Mac’inde Yaver’i güncelle." });
    const bilet = randomBytes(16).toString("base64url");
    biletler.set(bilet, { mac, tur: govde.tur, bitis: Date.now() + BILET_SURESI });
    // Ekran biletiyle Mac'e girişin nasıl yapılacağı da söylenir.
    return yaz(yanit, 200, govde.tur === "ekran" ? { bilet, giris: ekranKaydi(mac).var ? "kayitli" : "sor" } : { bilet });
  }

  const tmuxVar = (mac) => mac.ozellik.includes("tmux");
  function oturumKur(mac, ad, { bizim = true, acilis = Date.now(), pencere = 1 } = {}) {
    mac.oturumlar.set(ad, { bizim, acilis, pencere, kimlik: `${oturumNo++}-${Math.floor(acilis / 1000)}`, hatlar: new Set() });
  }

  // Alanlar internal/ajan'daki Ajan ile aynıdır (testli).
  function ajanKur(durum, baslik, ...kalan) {
    const i = kalan.pop(), [pencere] = kalan;
    const ortak = { ajan: ["claude", "codex", "antigravity", "gemini", "opencode"][i % 5], durum, baslik, zaman: new Date(Date.now() - (i * 9 + 2) * 60_000).toISOString() };
    if (durum === "acik") return { ...ortak, id: `terminal-${baslik}`, kaynak: "terminal", oturum: baslik, proje: "yaver" };
    return { ...ortak, id: `orca-sekme:${i}`, kaynak: "orca", proje: "yaver", dal: "main", mesaj: `${baslik} için yaptıklarım hazır.\nAna dala alayım mı?`, ...(pencere ? { pencere } : {}) };
  }

  // Alanlar internal/terminal'deki OturumBilgisi ile aynıdır (testli).
  function oturumlarYaniti(mac) {
    const satirlar = tmuxVar(mac) ? [...mac.oturumlar] : [];
    return {
      tmux: tmuxVar(mac),
      oturumlar: satirlar.map(([ad, o]) => ({ ad, kimlik: o.kimlik, olusturma: new Date(o.acilis).toISOString().replace(/\.\d+/, ""), bagli: o.hatlar.size, bizim: o.bizim, pencere: o.pencere, hareket: new Date(o.acilis).toISOString().replace(/\.\d+/, "") })),
      pencereler: mac.pencereler,
    };
  }

  function oturumAc(mac, yanit, govde) {
    if (!govde || typeof govde !== "object") return hata(yanit, "istek-gecersiz");
    let { ad } = govde;
    if (ad !== undefined && !OTURUM.test(ad)) return hata(yanit, "oturum-ad-gecersiz");
    if (!tmuxVar(mac)) return hata(yanit, "tmux-yok");
    for (let no = 1; ad === undefined; no++) if (!mac.oturumlar.has(`oturum-${no}`)) ad = `oturum-${no}`;
    if (mac.oturumlar.has(ad)) return hata(yanit, "oturum-var");
    oturumKur(mac, ad);
    return yaz(yanit, 201, { ad });
  }

  function oturumBitir(mac, yanit, ad) {
    if (!OTURUM.test(ad)) return hata(yanit, "oturum-ad-gecersiz");
    if (!tmuxVar(mac)) return hata(yanit, "tmux-yok");
    const oturum = mac.oturumlar.get(ad);
    if (!oturum) return hata(yanit, "oturum-yok");
    if (!oturum.bizim) return hata(yanit, "oturum-bizim-degil");
    mac.oturumlar.delete(ad);
    for (const hat of oturum.hatlar) hat.kapat(1000);
    yanit.writeHead(204).end();
    return undefined;
  }

  function oturumAdlandir(mac, yanit, ad, govde) {
    if (typeof govde?.ad !== "string") return hata(yanit, "istek-gecersiz");
    if (!OTURUM.test(ad) || !OTURUM.test(govde.ad)) return hata(yanit, "oturum-ad-gecersiz");
    if (!tmuxVar(mac)) return hata(yanit, "tmux-yok");
    const oturum = mac.oturumlar.get(ad);
    if (!oturum) return hata(yanit, "oturum-yok");
    if (!oturum.bizim) return hata(yanit, "oturum-bizim-degil");
    if (govde.ad !== ad) {
      if (mac.oturumlar.has(govde.ad)) return hata(yanit, "oturum-var");
      mac.oturumlar.delete(ad);
      mac.oturumlar.set(govde.ad, oturum);
      for (const hat of oturum.hatlar) {
        aciklar.get(hat).oturum = govde.ad;
        hat.yazMetin({ tip: "oturum", kimlik: oturum.kimlik, ad: govde.ad });
      }
    }
    yanit.writeHead(204).end();
    return undefined;
  }

  // Bilet yanlış uçta denense de harcanır.
  function biletHarca(mac, tur, bilet) {
    const b = biletler.get(bilet);
    biletler.delete(bilet);
    return Boolean(b) && b.mac === mac && b.tur === tur && Date.now() < b.bitis;
  }

  // internal/tailnet'teki Cihaz alanlarıyla aynı biçim.
  function cihazlar() {
    const satir = (etiket, ad, isletimSistemi, acik, gorulme, buCihaz = false) => ({
      id: `n${etiket}`, ad, dnsAdi: `${etiket}.${sonek}`, isletimSistemi, acik,
      ...(gorulme ? { sonGorulme: new Date(Date.now() - gorulme).toISOString() } : {}), buCihaz,
    });
    return {
      cihazlar: [
        ...[...macler].map(([e, m]) => satir(e, m.ad, "macOS", m.hal !== "kapali", m.gorulme, e === "ornek-mac")),
        ...DIGER_CIHAZLAR.map(([e, os]) => satir(e, e, os, true, null)),
      ],
    };
  }

  const ulasilmaz = (mac) => !mac || genel.ulasilamaz || mac.hal === "sessiz" || mac.hal === "kapali";

  async function api(mac, istek, yanit, yol) {
    if (genel.gecikme) await new Promise((t) => setTimeout(t, genel.gecikme));
    if (mac?.hal === "takili") return undefined;
    if (ulasilmaz(mac)) return istek.socket.destroy();
    if (!mac.izin) { istek.resume(); return izinYok(yanit); }

    if (istek.method === "GET" && yol === "/api/kimlik") {
      const ozellikler = Object.fromEntries(["ekran", "terminal", "tmux", "dosya", "pano", "ajan"].map((o) => [o, mac.ozellik.includes(o)]));
      return yaz(yanit, 200, { ad: mac.ad, surum: "0.0.0-sahte", api: { eski: 1, yeni: 3 }[mac.hal] ?? mac.api, ozellikler, ...(mac.gorsel ? { gorsel: createHash("sha256").update(mac.gorsel).digest("hex").slice(0, 16) } : {}) });
    }
    if (istek.method === "GET" && yol === "/api/gorsel") {
      if (!mac.gorsel) return yaz(yanit, 404, { hata: "gorsel-yok", mesaj: "Bu Mac’in görseli yok." });
      return yanit.writeHead(200, { "Content-Type": "image/png", "Cache-Control": "no-store" }).end(mac.gorsel);
    }
    if (istek.method === "GET" && yol === "/api/cihazlar") return yaz(yanit, 200, cihazlar());
    if (istek.method === "POST" && yol === "/api/bilet") return biletVer(mac, yanit, await govdeOku(istek));
    if (istek.method === "DELETE" && yol === "/api/ekran-girisi") {
      Object.assign(ekranKaydi(mac), { var: false, gecersiz: false });
      yanit.writeHead(204, { "Cache-Control": "no-store" }).end();
      return undefined;
    }
    if (istek.method === "GET" && yol === "/api/ajanlar") return yaz(yanit, 200, { ajanlar: mac.ajanlar, orcaTelefonda: mac.orcaTelefonda });
    const ajan = /^\/api\/ajanlar\/([^/]+)$/.exec(yol);
    if (ajan && istek.method === "POST") {
      const id = decodeURIComponent(ajan[1]);
      if (mac.ajanHata || !(mac.ajanlar.some((a) => a.id === id && a.kaynak === "orca") || mac.pencereler.some((a) => a.id === id))) return yaz(yanit, mac.ajanHata === "orca-yok" ? 409 : 404, { hata: mac.ajanHata ?? "ajan-yok", mesaj: "Bu ajan artık açık değil. Listeyi yenile." });
      mac.gosterilen.push(id);
      yanit.writeHead(204, { "Cache-Control": "no-store" }).end();
      return undefined;
    }
    const oturum = /^\/api\/oturumlar(?:\/([^/]+))?$/.exec(yol);
    if (oturum) {
      if (istek.method === "GET" && !oturum[1]) return yaz(yanit, 200, oturumlarYaniti(mac));
      if (istek.method === "POST" && !oturum[1]) return oturumAc(mac, yanit, await govdeOku(istek));
      if (istek.method === "DELETE" && oturum[1]) return oturumBitir(mac, yanit, decodeURIComponent(oturum[1]));
      if (istek.method === "PATCH" && oturum[1]) return oturumAdlandir(mac, yanit, decodeURIComponent(oturum[1]), await govdeOku(istek));
    }
    const dosyaUcu = /^\/api\/dosyalar(?:\/([^/]+))?$/.exec(yol);
    if (dosyaUcu) {
      const sorgu = new URL(istek.url, "http://yerel").searchParams;
      if (dosyaUcu[1]) return dosyaIndir(mac, istek, yanit, decodeURIComponent(dosyaUcu[1]), sorgu.get("bilet"));
      if (istek.method === "GET") return ayarliHata(yanit, aktarim(mac).dosyaHata, "liste") ? undefined : yaz(yanit, 200, { dosyalar: aktarim(mac).dosyalar.map(dosyaYaniti) });
      if (istek.method === "POST") return dosyaYukle(mac, istek, yanit, sorgu.get("ad"));
    }
    if (yol === "/api/pano") {
      if (istek.method === "GET") return panoAl(mac, yanit);
      if (istek.method === "POST") return panoGonder(mac, istek, yanit);
    }
    return izinYok(yanit);
  }

  function yukselt(istek, soket, bas) {
    soket.on("error", () => {});
    const adres = new URL(istek.url, "http://yerel");
    const [, etiket = "ornek-mac", tur] = /^(?:\/_mac\/([a-z0-9-]+))?\/ws\/(ekran|terminal)$/.exec(adres.pathname) ?? [];
    const mac = macler.get(etiket);
    const p = adres.searchParams;
    gunluk("WS", adres.pathname);
    // Tarayıcı bu yanıtları sayfaya okutmaz; sayfa yalnızca 1006 görür.
    const reddet = (durum, hata, mesaj) => soket.end(`HTTP/1.1 ${durum}\r\nContent-Type: application/json; charset=utf-8\r\nConnection: close\r\n\r\n${JSON.stringify({ hata, mesaj })}\n`);
    if (mac?.hal === "takili") return undefined;
    if (ulasilmaz(mac)) return soket.destroy();
    if (!mac.izin || !tur || !biletHarca(mac, tur, p.get("bilet"))) return reddet("403 Forbidden", "izin-yok", "Bu isteğe izin verilmiyor.");
    const bilgi = { mac: etiket, tur };
    if (tur === "terminal") {
      if (p.has("pencere") && (p.has("oturum") || !/^pencere-[\w.:-]+$/.test(p.get("pencere")))) return reddet("400 Bad Request", "pencere-gecersiz", "Bu terminal açılamaz. Listeyi yenileyip yeniden dene.");
      Object.assign(bilgi, p.has("pencere") ? { pencere: p.get("pencere") } : {}, { oturum: p.get("oturum") ?? "yaver", sutun: Number(p.get("sutun") ?? 80), satir: Number(p.get("satir") ?? 24) });
      if (!OTURUM.test(bilgi.oturum)) return reddet("400 Bad Request", "ad-gecersiz", "Bu oturum adı kullanılamaz. Başka bir oturum seç.");
      if (!boyutGecerli(bilgi.sutun) || !boyutGecerli(bilgi.satir)) return reddet("400 Bad Request", "boyut-gecersiz", "Terminal bu boyutta açılamaz. Sayfayı yenileyip yeniden dene.");
    }
    const hat = wsKabul(istek, soket, bas);
    if (!hat) return reddet("403 Forbidden", "izin-yok", "Bu isteğe izin verilmiyor.");
    aciklar.set(hat, bilgi);
    const sayac = genel.wsKapat || genel.wsSure ? setTimeout(() => hat.kapat(genel.wsKapat || 1006), genel.wsSure) : null;
    soket.on("close", () => { clearTimeout(sayac); aciklar.delete(hat); });
    if (bilgi.pencere) {
      if (mac.pencereKapat) return hat.kapat(mac.pencereKapat);
      const pencere = mac.pencereler.find((x) => x.id === bilgi.pencere);
      if (!pencere) return hat.kapat(4473);
      return pencereOyna(hat, { bos: pencere.kabuk === true, satir: 78, bitti: () => { mac.pencereler = mac.pencereler.filter((x) => x.id !== bilgi.pencere); } });
    }
    if (tur === "terminal") {
      if (tmuxVar(mac)) {
        if (!mac.oturumlar.has(bilgi.oturum)) oturumKur(mac, bilgi.oturum);
        const { hatlar, kimlik } = mac.oturumlar.get(bilgi.oturum);
        hatlar.add(hat);
        hat.yazMetin({ tip: "oturum", kimlik, ad: bilgi.oturum });
        soket.on("close", () => hatlar.delete(hat));
      }
      return kabukOyna(hat, { ad: mac.ad, bilgi, boyutGecerli, bitti: () => mac.oturumlar.delete(bilgi.oturum) });
    }
    if (!mac.ozellik.includes("ekran")) return hat.kapat(4503);
    return ekranOyna(hat, { ad: mac.ad, bilgi, giris: girisCoz(genel.ekranGiris), kayit: ekranKaydi(mac), bekleme: genel.ekranBekleme });
  }

  // Köprülü sayfada iki dosya yolda değişir; gerisi diskteki gibidir.
  function uyarla(bagil, icerik) {
    const degistir = (metin, eski, yeni) => {
      if (!metin.includes(eski)) throw new Error(`sahte sunucu: ${bagil} içinde bulunamadı: ${eski}`);
      return metin.replaceAll(eski, yeni);
    };
    if (genel.kod && bagil === "stil/temel.css") return `${icerik}\n/* ${genel.kod.replace(/[^\w-]/g, "")} */\n`;
    if (kopru && bagil === "index.html") return degistir(String(icerik), "<script type=\"module\"", "<script src=\"/_sahte/kopru.js\"></script>\n  <script type=\"module\"");
    if (kopru && bagil === "js/uygulama.js") return degistir(String(icerik), "location.hostname", JSON.stringify(`ornek-mac.${sonek}`));
    // Satır gerçek ekranla dolduktan sonra da örnek kapak açılabilsin.
    if (kapak && bagil === "js/ekranlar/kayit.js") return degistir(String(icerik), /^ +ekran: .*$/m.exec(icerik)?.[0], "  ekran: () => import(\"/_sahte/ornek-kapak.js\"),");
    return icerik;
  }

  async function dosya(istek, yanit, yol) {
    if (yol === "/_sahte/kopru.js") return dosyaYaz(istek, yanit, ".js", KOPRU);
    if (yol === "/_sahte/ornek-kapak.js") return dosyaYaz(istek, yanit, ".js", await readFile(new URL("ornek-kapak.js", import.meta.url)));
    const bagil = normalize(yol === "/" ? "index.html" : yol.slice(1));
    if (swsiz && bagil === "sw.js") return izinYok(yanit);
    if (bagil.startsWith("..") || !TURLER[extname(bagil)]) return izinYok(yanit);
    let icerik;
    try { icerik = await readFile(join(WEB, bagil)); } catch { return izinYok(yanit); }
    return dosyaYaz(istek, yanit, extname(bagil), uyarla(bagil, icerik));
  }

  function dosyaYaz(istek, yanit, uzanti, icerik) {
    const etiket = `"${createHash("sha256").update(icerik).digest("hex").slice(0, 32)}"`;
    const ayni = istek.headers["if-none-match"] === etiket;
    yanit.writeHead(ayni ? 304 : 200, { "Content-Type": TURLER[uzanti], "Cache-Control": "no-cache", ETag: etiket });
    yanit.end(ayni ? undefined : icerik);
  }

  const sunucu = createServer(async (istek, yanit) => {
    const adres = new URL(istek.url, "http://yerel");
    for (const [ad, deger] of Object.entries(BASLIKLAR)) yanit.setHeader(ad, deger);
    yanit.setHeader("Content-Security-Policy", cspOlustur(sonek, kapi === 443 ? "" : `:${kapi}`));
    gunluk(istek.method, adres.pathname);
    if (adres.pathname === "/_sahte") {
      try { return yaz(yanit, 200, ayarla(adres.searchParams)); } catch (h) { return yaz(yanit, 400, { hata: h.message }); }
    }
    const obur = /^\/_mac\/([a-z0-9-]+)(\/api\/.*)$/.exec(adres.pathname);
    if (obur) return api(macler.get(obur[1]), istek, yanit, obur[2]);
    if (adres.pathname.startsWith("/api/")) return api(ben(), istek, yanit, adres.pathname);
    return dosya(istek, yanit, adres.pathname);
  });

  // Yükseltilen soketi http sunucusu unutur; burada izlenmezse testin süreci kapanmaz.
  const soketler = new Set();
  sunucu.on("upgrade", (istek, soket, bas) => {
    soketler.add(soket);
    soket.on("close", () => soketler.delete(soket));
    yukselt(istek, soket, bas);
  });
  const httpleriKapat = sunucu.closeAllConnections.bind(sunucu);
  sunucu.closeAllConnections = () => { httpleriKapat(); for (const s of soketler) s.destroy(); };
  return sunucu;
}

async function govdeOku(istek) {
  const parcalar = [];
  for await (const p of istek) parcalar.push(p);
  try { return JSON.parse(Buffer.concat(parcalar).toString("utf8")); } catch { return null; }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  // İki yazım da geçer: `--port 7750` ve `--port=7750`.
  const secenek = (ad, yedek) => {
    const i = process.argv.findIndex((a) => a === `--${ad}` || a.startsWith(`--${ad}=`));
    return i < 0 ? yedek : process.argv[i].includes("=") ? process.argv[i].split("=")[1] : process.argv[i + 1];
  };
  const port = Number(secenek("port", "7750"));
  const gunluk = process.argv.includes("--gunluk") ? (y, a) => console.log(y, a) : undefined;
  sahteSunucu({ sonek: secenek("sonek"), kapi: Number(secenek("kapi", "7443")), kopru: true, kapak: process.argv.includes("--kapak"), swsiz: process.argv.includes("--swsiz"), wsKapat: kapanisKodu(secenek("ws-kapat", "0")), wsSure: Number(secenek("ws-sure", "0")), ekranGiris: process.argv.includes("--ekran-giris") ? EKRAN_GIRISI : "", gunluk })
    .listen(port, "127.0.0.1", () => console.log(`Sahte servis: http://127.0.0.1:${port}/`));
}
