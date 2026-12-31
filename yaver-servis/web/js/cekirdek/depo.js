// Telefonda saklananların tek yeri. Yanıt veren her Mac'in kaydı ayrıdır: biri unutulunca
// öbürlerine dokunulmaz. Parola ve giriş belirteci buraya hiçbir zaman yazılmaz.

import { gorselAdresiGecerli, imzaGecerli } from "./gorsel.js";

const MAC_ONEKI = "yaver.mac.";
// Mac'in kartında duran kendi resmi. Mac'in kaydıyla birlikte silinir.
const GORSEL_ONEKI = "yaver.gorsel.";
// Son görülen cihaz listesi. Bozulursa yalnızca ilk çizim eksik başlar.
const LISTE = "yaver.liste";
// Mac'ten bağımsız, telefonun kendi seçimleri ve geçerli değerleri; olmayan ad yazılamaz.
const AYAR_KAYDI = "yaver.ayar";
const AYARLAR = {
  terminalYazi: (deger) => Number.isInteger(deger) && deger >= 10 && deger <= 20,
};
const YERLER = ["kart", "satir"];
const KAYIT_SURUMU = 1;
const DNS_ADI = /^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$/;
// Kod istenen eski sürümlerin bıraktığı alanlar. Artık hiçbir işe yaramazlar.
const ESKI_ALANLAR = ["anahtar", "cihazId"];
// Mac başına hatırlanan tercihler ve geçerli değerleri. Burada olmayan ad yazılamaz: neyin
// saklandığı tek yerde görünür.
const TERCIHLER = {
  // Ekran Paylaşma'nın kabul ettiği son kullanıcı adı.
  ekranKullanici: (d) => typeof d === "string" && d.length > 0 && d.length <= 255,
  // Giriş sayfasındaki "Bu Mac'te hatırla" anahtarının son konumu. Parola burada durmaz.
  ekranHatirla: (d) => typeof d === "boolean",
  // Uzak ekranda parmağın ne yaptığı (bkz. ekran-yorumcusu.js) ve küçülen araç düğmesinin köşesi.
  ekranKipi: (d) => ["dortgen", "dogrudan"].includes(d),
  ekranKosesi: (d) => ["sol-ust", "sag-ust", "sol-alt", "sag-alt"].includes(d),
  // Hareketleri anlatan sayfa bir kez kendiliğinden açılır.
  hareketlerGoruldu: (d) => d === true,
};
const ALANLAR = ["ad", "sonGorulme", "ozellikler", "tercihler"];

export function dnsAdiDuzelt(ham) {
  const ad = String(ham ?? "").trim().toLowerCase().replace(/\.$/, "");
  return DNS_ADI.test(ad) ? ad : null;
}

export function depoKur(saklama) {
  // Saklama kapalıysa (gizli sekme, dolu kota) oturum boyunca bellekte tutulur.
  const bellek = new Map();
  // Resimler her çizimde istenir; yüz kilobaytlık kayıt her seferinde yeniden çözülmesin.
  const gorseller = new Map();

  function oku(ad) {
    if (bellek.has(ad)) return bellek.get(ad);
    try { return saklama.getItem(ad); } catch { return null; }
  }
  function yaz(ad, metin) {
    try { saklama.setItem(ad, metin); bellek.delete(ad); } catch { bellek.set(ad, metin); }
  }
  function sil(ad) {
    bellek.delete(ad);
    try { saklama.removeItem(ad); } catch { /* yazılamayan yerde silinecek bir şey de yok */ }
  }
  function adlar() {
    const hepsi = new Set(bellek.keys());
    try {
      for (let i = 0; i < saklama.length; i++) hepsi.add(saklama.key(i));
    } catch { /* yalnızca bellektekiler */ }
    return [...hepsi].filter((ad) => ad.startsWith(MAC_ONEKI));
  }

  function macOku(dnsAdi) {
    const ad = dnsAdiDuzelt(dnsAdi);
    if (!ad) return null;
    return kayitCoz(ad, oku(MAC_ONEKI + ad));
  }

  // Kayıt ve içindeki tercihler durur, yalnızca eski giriş anahtarı telefondan silinir.
  function eskileriTemizle() {
    for (const ad of adlar()) {
      let kayit;
      try { kayit = JSON.parse(oku(ad)); } catch { continue; }
      if (!ESKI_ALANLAR.some((a) => kayit?.[a] !== undefined)) continue;
      for (const a of ESKI_ALANLAR) delete kayit[a];
      yaz(ad, JSON.stringify(kayit));
    }
  }
  eskileriTemizle();

  function ayarlariOku() {
    try { const a = JSON.parse(oku(AYAR_KAYDI)); return a && typeof a === "object" ? a : {}; } catch { return {}; }
  }

  return {
    macOku,

    // Yazılmamış ya da bozulmuş ayar null döner.
    ayarOku(ad) {
      const deger = ayarlariOku()[ad];
      return AYARLAR[ad]?.(deger) ? deger : null;
    },
    ayarYaz(ad, deger) {
      if (!AYARLAR[ad]?.(deger)) throw new TypeError(`geçersiz ayar: ${ad}`);
      yaz(AYAR_KAYDI, JSON.stringify({ ...ayarlariOku(), [ad]: deger }));
    },

    listeOku() {
      let kayit;
      try { kayit = JSON.parse(oku(LISTE)); } catch { return []; }
      if (kayit?.surum !== KAYIT_SURUMU || !Array.isArray(kayit.macler)) return [];
      return kayit.macler.flatMap((m) => {
        const dnsAdi = dnsAdiDuzelt(m?.dnsAdi);
        return dnsAdi ? [{
          dnsAdi,
          ad: metinMi(m.ad) || adTahmini(dnsAdi),
          sonGorulme: Number.isFinite(m.sonGorulme) ? m.sonGorulme : null,
          yer: YERLER.includes(m.yer) ? m.yer : "satir",
        }] : [];
      });
    },

    listeYaz(macler) { yaz(LISTE, JSON.stringify({ surum: KAYIT_SURUMU, macler })); },

    macYaz(dnsAdi, alanlar) {
      const ad = dnsAdiDuzelt(dnsAdi);
      if (!ad) throw new TypeError("geçersiz DNS adı");
      const kayit = { ...macOku(ad), ...alanlar };
      const saklanan = { ...Object.fromEntries(ALANLAR.map((a) => [a, kayit[a]])), tercihler: tercihleriSuz(kayit.tercihler) };
      yaz(MAC_ONEKI + ad, JSON.stringify({ ...saklanan, surum: KAYIT_SURUMU }));
      return macOku(ad);
    },

    tercihOku(dnsAdi, ad) { return macOku(dnsAdi)?.tercihler[ad] ?? null; },

    // Tercih herhangi bir Mac'te yazılmış mı: bir kez gösterilen şey her yeni Mac'te yinelenmesin.
    tercihVarMi(ad) { return this.macler().some((m) => ad in m.tercihler); },

    // Kaydı olmayan (hiç yanıt vermemiş ya da unutulmuş) Mac'in tercihi yazılmaz.
    tercihYaz(dnsAdi, ad, deger) {
      if (!TERCIHLER[ad]?.(deger)) throw new TypeError(`geçersiz tercih: ${ad}`);
      const kayit = macOku(dnsAdi);
      if (kayit) this.macYaz(dnsAdi, { tercihler: { ...kayit.tercihler, [ad]: deger } });
    },

    // { imza, adres } ya da null.
    gorselOku(dnsAdi) {
      const ad = dnsAdiDuzelt(dnsAdi);
      if (!ad) return null;
      if (!gorseller.has(ad)) {
        let kayit = null;
        try { kayit = JSON.parse(oku(GORSEL_ONEKI + ad)); } catch { /* bozuk kayıt yok sayılır */ }
        gorseller.set(ad, imzaGecerli(kayit?.imza) && gorselAdresiGecerli(kayit.adres) ? { imza: kayit.imza, adres: kayit.adres } : null);
      }
      return gorseller.get(ad);
    },
    // Resim yoldayken unutulan Mac'inki yazılmaz.
    gorselYaz(dnsAdi, imza, adres) {
      const ad = macOku(dnsAdi)?.dnsAdi;
      if (!ad || !imzaGecerli(imza) || !gorselAdresiGecerli(adres)) return false;
      gorseller.set(ad, { imza, adres });
      yaz(GORSEL_ONEKI + ad, JSON.stringify({ imza, adres }));
      return true;
    },

    macSil(dnsAdi) {
      const ad = dnsAdiDuzelt(dnsAdi);
      if (!ad) return;
      sil(MAC_ONEKI + ad);
      sil(GORSEL_ONEKI + ad);
      gorseller.delete(ad);
    },

    macler() {
      return adlar()
        .map((ad) => macOku(ad.slice(MAC_ONEKI.length)))
        .filter(Boolean)
        .sort((a, b) => a.dnsAdi.localeCompare(b.dnsAdi));
    },
  };
}

function kayitCoz(dnsAdi, metin) {
  if (!metin) return null;
  let kayit;
  try { kayit = JSON.parse(metin); } catch { return null; }
  // Şema değişince eski sürüm burada yükseltilir; tanınmayan sürüm okunmaz ama silinmez.
  if (kayit?.surum !== KAYIT_SURUMU) return null;
  return {
    dnsAdi,
    ad: metinMi(kayit.ad) || adTahmini(dnsAdi),
    sonGorulme: Number.isFinite(kayit.sonGorulme) ? kayit.sonGorulme : null,
    ozellikler: kayit.ozellikler && typeof kayit.ozellikler === "object" ? kayit.ozellikler : {},
    tercihler: tercihleriSuz(kayit.tercihler),
  };
}

function tercihleriSuz(tercihler) {
  return Object.fromEntries(Object.entries(tercihler ?? {}).filter(([ad, deger]) => TERCIHLER[ad]?.(deger)));
}

function metinMi(deger) { return typeof deger === "string" ? deger : ""; }

export function adTahmini(dnsAdi) { return String(dnsAdi).split(".")[0] || "Mac"; }
