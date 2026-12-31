// Bir Mac'in servisiyle konuşan istemci. Adres dışarıdan verilir: aynı sayfa öbür
// Mac'lere de doğrudan istek atar (bkz. adres.js).

import { oturumCoz } from "./oturumlar.js";
import { ajanCoz } from "./ajanlar.js";
import { pencereCoz } from "./acik-terminaller.js";
import { dosyaCoz, indirmeAdresi } from "./dosya.js";
import { gorselAdresi, imzaGecerli } from "./gorsel.js";

export const BEKLENEN_API = 2;
export const ZAMAN_ASIMI = 3000;
// Yoğun bir Mac'te tmux oturumu açmak uzayabilir; erken kesilirse oturum açılır ama telefon bilmez.
const OTURUM_ZAMAN_ASIMI = 10000;
// Mac, Orca'nın aracını art arda birkaç kez çalıştırır.
const AJAN_ZAMAN_ASIMI = 12000;
// Mac ortak klasörü ilk kullanımda açar, pano için ayrı bir süreç çalıştırır.
const AKTARIM_ZAMAN_ASIMI = 10000;

const AZAMI_MESAJ = 300;

const YEDEK_MESAJLAR = {
  "ulasilamadi": "Mac’ine ulaşılamadı. Açık ve uyanık olduğundan emin ol.",
  "zaman-asimi": "Mac’in yanıt vermedi. Açık ve uyanık olduğundan emin ol.",
  "gecersiz-yanit": "Mac’inden beklenmeyen bir yanıt geldi. Yeniden dene.",
  "ad-gecersiz": "Bu ad kullanılamaz. Başka bir ad yaz.",
  "cihazlar-okunamadi": "Cihaz listesi alınamadı. Mac’inde Tailscale’in açık olduğundan emin ol.",
  "tur-gecersiz": "Bu bağlantı türü bu Mac’te yok. Mac’inde Yaver’i güncelle.",
  "izin-yok": "Bu Mac bu isteğe izin vermiyor. Tailscale hesabının iki cihazda da aynı olduğundan emin ol.",
  "yukleme-kesildi": "Gönderme yarıda kesildi. Yeniden dene.",
};

export class ApiHatasi extends Error {
  constructor(kod, mesaj, durum = 0) {
    super(kod);
    this.name = "ApiHatasi";
    this.kod = kod;
    this.durum = durum;
    this.mesaj = mesajSec(kod, mesaj);
  }
}

function mesajSec(kod, mesaj) {
  // Sunucunun cümlesi öndedir: nedeni en iyi o bilir.
  if (typeof mesaj === "string" && mesaj.trim()) return mesaj.trim().slice(0, AZAMI_MESAJ);
  return YEDEK_MESAJLAR[kod] ?? YEDEK_MESAJLAR["gecersiz-yanit"];
}

// İsteklere kimlik eklenmez: telefonun kim olduğunu Mac'e Tailscale söyler.
export function istemciKur({ taban = "", getir, zamanAsimi = ZAMAN_ASIMI } = {}) {
  const yolla = getir ?? ((...a) => globalThis.fetch(...a));

  async function istek(yontem, yol, { govde, sure = zamanAsimi } = {}) {
    const basliklar = {};
    if (govde !== undefined) basliklar["Content-Type"] = "application/json";

    const kesici = new AbortController();
    let zamanDoldu = false;
    // Sayaç gövde okunana dek işler: başlıkları gönderip takılan bir bağlantı da kesilir.
    const sayac = setTimeout(() => { zamanDoldu = true; kesici.abort(); }, sure);
    let yanit, veri;
    try {
      yanit = await yolla(taban + yol, {
        method: yontem,
        headers: basliklar,
        body: govde === undefined ? undefined : JSON.stringify(govde),
        signal: kesici.signal,
        cache: "no-store",
        credentials: "omit",
      });
      veri = jsonCoz(await yanit.text());
    } catch {
      throw new ApiHatasi(zamanDoldu ? "zaman-asimi" : "ulasilamadi");
    } finally {
      clearTimeout(sayac);
    }

    if (yanit.ok) {
      if (yanit.status === 204) return null;
      if (veri === undefined) throw new ApiHatasi("gecersiz-yanit", null, yanit.status);
      return veri;
    }
    throw yanitHatasi(yanit.status, veri);
  }

  // Gövdesi ya da yanıtı JSON olmayan uçlar (pano, görsel). Hata gövdesi yine {hata, mesaj} biçimindedir.
  async function duzIstek(yontem, yol, metin, oku = (y) => y.text()) {
    const basliklar = {};
    if (metin !== undefined) basliklar["Content-Type"] = "text/plain; charset=utf-8";

    const kesici = new AbortController();
    let zamanDoldu = false;
    const sayac = setTimeout(() => { zamanDoldu = true; kesici.abort(); }, AKTARIM_ZAMAN_ASIMI);
    let yanit, govde;
    try {
      yanit = await yolla(taban + yol, { method: yontem, headers: basliklar, body: metin, signal: kesici.signal, cache: "no-store", credentials: "omit" });
      govde = await (yanit.ok ? oku(yanit) : yanit.text());
    } catch {
      throw new ApiHatasi(zamanDoldu ? "zaman-asimi" : "ulasilamadi");
    } finally {
      clearTimeout(sayac);
    }
    if (yanit.ok) return govde;
    throw yanitHatasi(yanit.status, jsonCoz(govde));
  }

  return {
    istek,
    async kimlik() { return kimlikDogrula(await istek("GET", "/api/kimlik")); },
    // Tailnet'teki bütün cihazlar, bu Mac dahil.
    async cihazlar() {
      const yanit = await istek("GET", "/api/cihazlar");
      if (!Array.isArray(yanit?.cihazlar)) throw new ApiHatasi("gecersiz-yanit");
      return yanit.cihazlar;
    },
    async biletAl(tur) {
      const yanit = await istek("POST", "/api/bilet", { govde: { tur } });
      if (typeof yanit?.bilet !== "string" || !yanit.bilet) throw new ApiHatasi("gecersiz-yanit");
      return { bilet: yanit.bilet, giris: yanit.giris };
    },
    // Mac'in Anahtar Zinciri'ndeki uzak ekran girişini sildirir.
    async ekranGirisiniUnut() {
      await istek("DELETE", "/api/ekran-girisi");
    },
    // `tmux` yanlışsa oturum kavramı yoktur, liste boştur. `pencereler` tmux dışındaki açık terminallerdir;
    // eski Yaver onları bildirmez.
    async oturumlar() {
      const yanit = await istek("GET", "/api/oturumlar");
      if (!Array.isArray(yanit?.oturumlar)) throw new ApiHatasi("gecersiz-yanit");
      return { tmux: yanit.tmux === true, oturumlar: yanit.oturumlar.map(oturumCoz).filter(Boolean), pencereler: Array.isArray(yanit.pencereler) ? yanit.pencereler.map(pencereCoz).filter(Boolean) : [] };
    },
    // Ad verilmezse servis sıradaki "oturum-N" adını verir.
    async oturumAc(ad) {
      const yanit = await istek("POST", "/api/oturumlar", { govde: ad === undefined ? {} : { ad }, sure: OTURUM_ZAMAN_ASIMI });
      if (typeof yanit?.ad !== "string" || !yanit.ad) throw new ApiHatasi("gecersiz-yanit");
      return yanit.ad;
    },
    async oturumBitir(ad) { await istek("DELETE", `/api/oturumlar/${encodeURIComponent(ad)}`, { sure: OTURUM_ZAMAN_ASIMI }); },
    async oturumAdlandir(ad, yeni) { await istek("PATCH", `/api/oturumlar/${encodeURIComponent(ad)}`, { govde: { ad: yeni }, sure: OTURUM_ZAMAN_ASIMI }); },

    // Bu Mac'teki kod ajanları (Orca ve tmux).
    async ajanlar() {
      const yanit = await istek("GET", "/api/ajanlar", { sure: AJAN_ZAMAN_ASIMI });
      if (!Array.isArray(yanit?.ajanlar)) throw new ApiHatasi("gecersiz-yanit");
      const orcaTelefonda = yanit.orcaTelefonda === true;
      return yanit.ajanlar.map(ajanCoz).filter(Boolean).map((a) => ({ ...a, orcaTelefonda: orcaTelefonda && a.kaynak === "orca" }));
    },
    // Mac'teki Orca'yı o ajana geçirir ya da kimliği verilen pencereyi öne getirir.
    async ajanGoster(id) { await istek("POST", `/api/ajanlar/${encodeURIComponent(id)}`, { sure: AJAN_ZAMAN_ASIMI }); },

    // Ortak klasör, en yeni başta.
    async dosyalar() {
      const yanit = await istek("GET", "/api/dosyalar", { sure: AKTARIM_ZAMAN_ASIMI });
      if (!Array.isArray(yanit?.dosyalar)) throw new ApiHatasi("gecersiz-yanit");
      return yanit.dosyalar.map(dosyaCoz).filter(Boolean);
    },
    // Tarayıcının doğrudan gideceği adres. Bilet o ada bağlıdır, 30 saniye geçer ve bir kez
    // kullanılır; her indirme yenisini ister. Dosya yoksa hata burada gelir.
    async indirmeAdresiAl(ad) {
      const yanit = await istek("POST", "/api/bilet", { govde: { tur: "dosya", ad }, sure: AKTARIM_ZAMAN_ASIMI });
      if (typeof yanit?.bilet !== "string" || !yanit.bilet) throw new ApiHatasi("gecersiz-yanit");
      return indirmeAdresi(taban, ad, yanit.bilet);
    },
    // Gövde dosyanın kendisidir: bellekte kopyası tutulmaz. `fetch` iOS'ta giden baytı
    // bildirmediği için XMLHttpRequest kullanılır. Toplam süre sınırı yoktur; video dakikalar sürer.
    dosyaYukle(ad, dosya, { ilerleme = () => {}, xhrKur = () => new XMLHttpRequest() } = {}) {
      const x = xhrKur();
      const soz = new Promise((coz, reddet) => {
        x.open("POST", `${taban}/api/dosyalar?ad=${encodeURIComponent(ad)}`);
        // Dosyanın kendi türü (image/jpeg) yazılırsa servis isteği reddeder.
        x.setRequestHeader("Content-Type", "application/octet-stream");
        x.upload.onprogress = (o) => ilerleme(o.loaded);
        x.onload = () => {
          if (x.status !== 201) return reddet(yanitHatasi(x.status, jsonCoz(x.responseText)));
          const sonuc = dosyaCoz(jsonCoz(x.responseText));
          return sonuc ? coz(sonuc) : reddet(new ApiHatasi("gecersiz-yanit", null, x.status));
        };
        x.onerror = x.onabort = x.ontimeout = () => reddet(new ApiHatasi("yukleme-kesildi"));
        x.send(dosya);
      });
      return { soz, kes: () => x.abort() };
    },
    // Bu Mac'in resmi, <img>'nin gösterebileceği `data:` adresi olarak.
    async gorsel() {
      const adres = gorselAdresi(new Uint8Array(await duzIstek("GET", "/api/gorsel", undefined, (y) => y.arrayBuffer())));
      if (!adres) throw new ApiHatasi("gecersiz-yanit");
      return adres;
    },
    async panoAl() { return duzIstek("GET", "/api/pano"); },
    async panoGonder(metin) { await duzIstek("POST", "/api/pano", metin); },
  };
}

function yanitHatasi(durum, veri) {
  return new ApiHatasi(typeof veri?.hata === "string" ? veri.hata : "gecersiz-yanit", veri?.mesaj, durum);
}

function jsonCoz(metin) {
  try { return JSON.parse(metin); } catch { return undefined; }
}

const OZELLIKLER = ["ekran", "terminal", "tmux", "dosya", "pano", "ajan"];

export function kimlikDogrula(veri) {
  if (!veri || typeof veri !== "object" || !Number.isInteger(veri.api)) throw new ApiHatasi("gecersiz-yanit");
  const ozellikler = {};
  for (const ad of OZELLIKLER) ozellikler[ad] = veri.ozellikler?.[ad] === true;
  return {
    ad: typeof veri.ad === "string" && veri.ad.trim() ? veri.ad.trim().slice(0, 100) : "Mac",
    surum: typeof veri.surum === "string" ? veri.surum : "",
    api: veri.api,
    ozellikler,
    gorsel: imzaGecerli(veri.gorsel) ? veri.gorsel : "",
  };
}
