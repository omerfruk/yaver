// Mac'lerim ekranının gösterdiği liste. Üç kaynağı birleştirir: telefonda saklı Mac kayıtları,
// tailnet'teki cihazların listesi (saklı ya da taze) ve her Mac'in kendi yanıtı. Saklı
// olanlar anında çizilir; yeni bilgi geldikçe öğeler yerlerinde güncellenir.
//
// Yanıt veren Mac kendiliğinden tanınır: kaydı açılır, kart olur, kapalıyken de listede kalır.

import { adTahmini } from "./depo.js";
import { macDurumu, surumDurumu, yerSec, yerTasi } from "./durum.js";

// Yoklama her birkaç saniyede bir sürer; saklama yalnızca bir şey değişince ya da
// "son görülme" bu kadar eskiyince yazılır.
const SAKLAMA_ARALIGI = 60_000;
// Bundan eski bir cihaz listesinden "şu an kapalı" sonucu çıkarılmaz.
const TAILNET_OMRU = 40_000;
const AZAMI_AD = 100;

const adaGore = (a, b) => a.ad.localeCompare(b.ad, "tr") || a.dnsAdi.localeCompare(b.dnsAdi);

// Sunucudan gelen listeyi süzer: yalnızca Mac'ler ve yalnızca sayfanın gidebileceği adresler.
export function macleriSuz(cihazlar, gidilebilir) {
  const macler = new Map();
  for (const c of Array.isArray(cihazlar) ? cihazlar : []) {
    if (String(c?.isletimSistemi).toLowerCase() !== "macos") continue;
    const dnsAdi = String(c.dnsAdi ?? "").toLowerCase().replace(/\.$/, "");
    if (!gidilebilir(dnsAdi)) continue;
    const ad = typeof c.ad === "string" && c.ad.trim() ? c.ad.trim().slice(0, AZAMI_AD) : dnsAdi.split(".")[0];
    const sonGorulme = Date.parse(c.sonGorulme);
    macler.set(dnsAdi, { dnsAdi, ad, acik: c.acik === true, sonGorulme: sonGorulme > 0 ? sonGorulme : null });
  }
  return [...macler.values()];
}

export function macListesiKur({ depo, beklenenApi, gidilebilir, sayfaninMaci, cevrimici = () => true, simdi = Date.now }) {
  // dnsAdi → { ad, acik, sonGorulme }: hiç yanıt vermemişler dahil bilinen bütün Mac'ler.
  const bilinenler = new Map();
  // dnsAdi → { yanit, an, kararsiz }: her Mac'in son yanıtı.
  const yoklamalar = new Map();
  // dnsAdi → { yer, sira, tasinabilir }
  const yerler = new Map();
  let listeAni = -Infinity;
  let siraSonu = 0;
  let siralanacak = false;
  let saklanan = "";

  const saklilar = depo.listeOku().filter((m) => gidilebilir(m.dnsAdi));
  for (const { yer, ...m } of saklilar) {
    bilinenler.set(m.dnsAdi, { ...m, acik: null });
    yerler.set(m.dnsAdi, { yer, sira: 0, tasinabilir: false });
  }
  // Sayfa bu Mac'ten geldi: ilk açılışta yanıtı beklenirken liste boş durmaz.
  if (sayfaninMaci && !bilinenler.has(sayfaninMaci) && !depo.macOku(sayfaninMaci)) {
    bilinenler.set(sayfaninMaci, { dnsAdi: sayfaninMaci, ad: adTahmini(sayfaninMaci), acik: null, sonGorulme: null });
    yerler.set(sayfaninMaci, { yer: "kart", sira: 0, tasinabilir: false });
  }

  const listeTaze = () => simdi() - listeAni < TAILNET_OMRU;

  function durumAl(dnsAdi) {
    const y = yoklamalar.get(dnsAdi);
    if (y?.kararsiz && cevrimici()) return "denetleniyor";
    const bilinen = bilinenler.get(dnsAdi);
    return macDurumu({
      yoklama: y?.yanit ?? null,
      tailnet: listeTaze() && typeof bilinen?.acik === "boolean" ? bilinen : null,
      beklenenApi,
      cevrimici: cevrimici(),
    });
  }

  function hamListe() {
    const kayitlar = new Map(depo.macler().map((m) => [m.dnsAdi, m]));
    return [...new Set([...kayitlar.keys(), ...bilinenler.keys()])].map((dnsAdi) => {
      const kayit = kayitlar.get(dnsAdi);
      const bilinen = bilinenler.get(dnsAdi);
      return {
        dnsAdi,
        ad: kayit?.ad ?? bilinen.ad,
        taninan: Boolean(kayit),
        durum: durumAl(dnsAdi),
        sonGorulme: Math.max(kayit?.sonGorulme ?? 0, bilinen?.sonGorulme ?? 0) || null,
        ozellikler: kayit?.ozellikler ?? {},
        gorsel: (kayit && depo.gorselOku(dnsAdi)?.adres) || null,
      };
    });
  }

  function liste() {
    const macler = hamListe();
    // Yeni gelenler kendi aralarında ada göre, var olanların arkasına dizilir.
    for (const m of macler.toSorted(adaGore)) {
      const onceki = yerler.get(m.dnsAdi);
      const kesin = m.durum !== "denetleniyor";
      const yer = yerTasi(onceki?.yer, yerSec(m.durum, m.taninan, onceki?.yer), onceki?.tasinabilir && kesin);
      yerler.set(m.dnsAdi, {
        yer,
        sira: onceki && onceki.yer === yer ? onceki.sira : ++siraSonu,
        tasinabilir: Boolean(onceki?.tasinabilir && !kesin),
      });
      m.yer = yer;
    }
    if (siralanacak && ![...yerler.values()].some((y) => y.tasinabilir)) adaGoreSirala(macler);
    listeyiSakla(macler);
    return macler.sort((a, b) => yerler.get(a.dnsAdi).sira - yerler.get(b.dnsAdi).sira);
  }

  // Saklanan yer bugünkü duruma göredir, ekrandakine değil: bir sonraki açılış düzenli başlar.
  function listeyiSakla(macler) {
    const satirlar = macler.filter((m) => gidilebilir(m.dnsAdi)).sort(adaGore)
      .map(({ dnsAdi, ad, durum, taninan, yer }) => ({ dnsAdi, ad, sonGorulme: bilinenler.get(dnsAdi)?.sonGorulme ?? null, yer: yerSec(durum, taninan, yer) }));
    const imza = JSON.stringify(satirlar);
    if (imza === saklanan) return;
    saklanan = imza;
    depo.listeYaz(satirlar);
  }

  function adaGoreSirala(macler) {
    siralanacak = false;
    siraSonu = 0;
    for (const m of macler.toSorted(adaGore)) yerler.get(m.dnsAdi).sira = ++siraSonu;
  }

  // Sıra ekran açılırken ve kullanıcı yenileyince ada göre kurulur, arada değişmez.
  function yerlestir() {
    const macler = hamListe();
    for (const m of macler) {
      yerler.set(m.dnsAdi, { yer: yerSec(m.durum, m.taninan, yerler.get(m.dnsAdi)?.yer), sira: 0, tasinabilir: false });
    }
    adaGoreSirala(macler);
  }

  yerlestir();

  return {
    liste,
    durumAl,
    yerlestir,
    listeTaze,

    hedefler() {
      return [...new Set([...depo.macler().map((m) => m.dnsAdi), ...bilinenler.keys()])].map((dnsAdi) => ({ dnsAdi }));
    },

    isle(mac, yanit) {
      const onceki = yoklamalar.get(mac.dnsAdi);
      // Telefon uyanınca ağ birkaç saniye sonra gelir: az önce yanıt veren bir Mac'in tek
      // yanıtsız yoklaması kararsız sayılır, ikincisi durumu değiştirir.
      const kararsiz = Boolean(yanit.hata && onceki?.yanit?.kimlik && !onceki.kararsiz);
      yoklamalar.set(mac.dnsAdi, { yanit: kararsiz ? onceki.yanit : yanit, an: simdi(), kararsiz });

      const { kimlik } = yanit;
      if (kimlik) {
        const bilinen = bilinenler.get(mac.dnsAdi);
        if (bilinen) bilinen.ad = kimlik.ad;
      }
      const kayit = depo.macOku(mac.dnsAdi);
      // Sürümü uymayan Mac güncellenince tanınır; o zamana dek kartında ne yapılacağı yazar.
      if (kimlik && (kayit || !surumDurumu(kimlik.api, beklenenApi))) {
        const degisti = !kayit || kayit.ad !== kimlik.ad
          || JSON.stringify(kayit.ozellikler) !== JSON.stringify(kimlik.ozellikler)
          || simdi() - (kayit.sonGorulme ?? 0) > SAKLAMA_ARALIGI;
        if (degisti) depo.macYaz(mac.dnsAdi, { ad: kimlik.ad, ozellikler: kimlik.ozellikler, sonGorulme: simdi() });
      }
      return durumAl(mac.dnsAdi);
    },

    cihazlarGeldi(cihazlar) {
      const macler = macleriSuz(cihazlar, gidilebilir);
      const gelen = new Set(macler.map((m) => m.dnsAdi));
      // Kapalı Mac de bu listededir; hiç olmayan Mac Tailscale'den çıkarılmış ya da adı
      // değişmiştir. Tanınan Mac ancak kendisi de yanıt vermiyorsa unutulur: eksik gelen bir
      // liste çalışan Mac'i ve tercihlerini götürmesin. Geri gelirse yeniden tanınır.
      for (const { dnsAdi } of this.hedefler()) {
        if (gelen.has(dnsAdi)) continue;
        if (depo.macOku(dnsAdi) && !yoklamalar.get(dnsAdi)?.yanit?.hata) continue;
        depo.macSil(dnsAdi);
        for (const m of [bilinenler, yoklamalar, yerler]) m.delete(dnsAdi);
      }
      for (const m of macler) {
        // Yaver'in verdiği ad Tailscale'dekinden doğrudur; yanıt alınmışsa o kalır.
        const ad = yoklamalar.get(m.dnsAdi)?.yanit?.kimlik?.ad ?? m.ad;
        bilinenler.set(m.dnsAdi, { ...m, ad, sonGorulme: m.sonGorulme ?? bilinenler.get(m.dnsAdi)?.sonGorulme ?? null });
      }
      listeAni = simdi();
    },

    // Hiçbir Mac liste vermedi: "kapalı" ile "ulaşılamıyor" artık ayırt edilemez.
    cihazlarGelmedi() { listeAni = -Infinity; },

    // Kullanıcı yenileyince yanıtlar silinir ve yerler yanıt gelince baştan hesaplanır.
    // Açık olan "Açık" kalır: birkaç yüz milisaniyelik bir denetim için yazı titremesin.
    yenidenDenetle() {
      for (const [ad, y] of [...yoklamalar]) if (durumAl(ad) !== "acik") yoklamalar.delete(ad);
      for (const y of yerler.values()) y.tasinabilir = true;
      siralanacak = true;
    },

    // Arka plandan dönünce: bu andan beri yanıtlamamış Mac'lerin eski durumu artık bilinmiyor.
    eskiyenleriUnut(an) {
      for (const [ad, y] of [...yoklamalar]) if (y.an < an) yoklamalar.delete(ad);
    },
  };
}
