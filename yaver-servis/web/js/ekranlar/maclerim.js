// Ana ekran: tailnet'teki Mac'ler. Kullanılabilenler kart, öbürleri altta satırdır.

import { oge, gosterge, cizim } from "../gorunum/dom.js";
import { ustCubuk, yuvarlakDugme, dugme, grup, satir, satirOku } from "../gorunum/bilesenler.js";
import { cihazKarti, macSatiri } from "../gorunum/cihaz-karti.js";
import { cocuklariEsitle, kaydirarakDegistir } from "../gorunum/yerlestir.js";
import { ajanGrubu } from "../gorunum/ajan-satiri.js";
import { terminalGrubu } from "../gorunum/terminal-satiri.js";
import { bilgiSayfasi, ozellikAciciKur } from "../gorunum/ozellik-ac.js";
import { ekran } from "../gorunum/sahne.js";
import { genelUyari } from "../cekirdek/durum.js";
import { ajanOzeti } from "../cekirdek/ajanlar.js";
import { itilenVarMi } from "./kayit.js";

const CEKME_ESIGI = 60;
const EN_AZ_YENILEME = 600;
// Ana ekranda yalnızca en önemlileri durur; gerisi "Tümü"ndedir.
const ONDEKI_AJAN = 3;
// Her Mac'ten bu kadar: birinde çok terminal açıkken öbürününki "Tümü"nün arkasında kalmasın.
const ONDEKI_TERMINAL = 2;

//   ajanlar()       bütün Mac'lerin ajanları, sıralı (bkz. cekirdek/ajanlar.js)
//   terminaller()   Mac Mac açık terminaller (bkz. cekirdek/acik-terminaller.js)
//   macAc(mac)      kartın gövdesine dokununca açılan ayrıntı
export function maclerimEkrani({
  liste, yenile, cevrimici, sayfaninMaci, kapakVarMi, kapakAc, sayfaYenile,
  ajanlar = () => [], ajanAc, ajanlariAc, terminaller = () => [], terminalAc, oturumlariAc, macAc,
}) {
  const ozellikler = ozellikAciciKur({ ekraniVarMi: (o) => kapakVarMi(o) || itilenVarMi(o), kapakAc, yenile: () => elleYenile() });
  const uyariYeri = oge("div");
  const kartlar = oge("div", { sinif: "kart-listesi" });
  const ajanSatirlari = ajanGrubu({ etiket: "Ajanlar", alt: ["durum", "mac"], bas: (ajan) => ajanAc(ajan) });
  const ajanBolumu = oge("section", { sinif: "bolum cam-kart ajanlar", hidden: true },
    oge("div", { sinif: "bolum-ust" }, oge("h2", { sinif: "bolum-basligi" }, "Ajanlar"),
      oge("button", { type: "button", sinif: "bolum-tumu", "aria-label": "Bütün ajanlar", olaylar: { click: () => ajanlariAc() } }, "Tümü", satirOku())),
    ajanSatirlari.oge);
  const terminalSatirlari = terminalGrubu({ etiket: "Oturumlar", macYaz: true, bas: (t) => terminalAc(t) });
  const oturumBolumu = oge("section", { sinif: "bolum cam-kart acik-terminaller", hidden: true },
    oge("div", { sinif: "bolum-ust" }, oge("h2", { sinif: "bolum-basligi" }, "Oturumlar"),
      oge("button", { type: "button", sinif: "bolum-tumu", "aria-label": "Bütün oturumlar", olaylar: { click: () => oturumlariAc() } }, "Tümü", satirOku())),
    terminalSatirlari.oge);
  const ulasilamayan = bolum("Ulaşılamayanlar");
  // Boş durum da bir karttır: yazı doğrudan manzaranın üstünde durmaz.
  const bos = oge("div", { sinif: "cam-kart bos-kart" },
    oge("div", { sinif: "bos-sahne", "aria-hidden": "true" }, cizim("cihaz-dizustu"), cizim("cihaz-telefon")),
    oge("h2", {}, "Henüz Mac yok"), oge("p", {}, "Mac’inde menü çubuğundan Yaver’i aç, Uzaktan erişim’i aç."));
  const yenileDugmesi = yuvarlakDugme({ simge: "yenile", etiket: "Yenile", bas: () => elleYenile() });
  const cekme = oge("div", { sinif: "cek-gostergesi", "aria-hidden": "true" }, gosterge());

  const { oge: govde, kaydirici } = ekran({
    sinif: "cihazlar",
    zemin: "manzara",
    cubuk: ustCubuk({ baslik: "Mac’lerim", sag: [yenileDugmesi] }),
    icerik: oge("main", { sinif: "icerik" },
      oge("div", { sinif: "cekilen" }, cekme, oge("h1", { sinif: "buyuk-baslik" }, "Mac’lerim"),
        uyariYeri, bos, kartlar, ajanBolumu, oturumBolumu, ulasilamayan.oge)),
  });

  // Her öğe bir kez kurulur, sonra yerinde güncellenir. Yer değişince türü de değişir
  // (satır → kart), o zaman yenisi kurulur.
  const kurucular = {
    kart: (mac) => cihazKarti({
      mac, surumAc,
      acilabilir: (m, ozellik) => ozellikler.durum(m, ozellik) === "acilir",
      ozellikAc: ozellikler.ac,
      fazla: kartMenusu,
      ek: (m) => ajanOzeti(sonAjanlar.filter((a) => a.mac.dnsAdi === m.dnsAdi)),
      ayrintiAc: macAc,
    }),
    satir: (mac) => macSatiri({ mac, ac: ozellikler.kullanilamiyor }),
  };
  const parcalar = new Map();
  let sonDuzen = "";
  let sonUyari = null;
  let sonAjanlar = [];

  function ciz() {
    const macler = liste();
    sonAjanlar = ajanlar();
    const uyari = genelUyari(macler, { cevrimici: cevrimici(), sayfaninMaci });
    const ondekiler = sonAjanlar.slice(0, ONDEKI_AJAN);
    // Hemen üstte ajan olarak duran terminal burada yinelenmez.
    const ustteki = new Set(ondekiler.map((a) => `${a.mac.dnsAdi} ${a.id}`));
    const acikTerminaller = terminaller().flatMap((g) => g.terminaller
      .filter((t) => !ustteki.has(`${g.mac.dnsAdi} ${t.ajanKimligi}`)).slice(0, ONDEKI_TERMINAL));
    // Satır sayısı değişince alttaki bölüm kayar; hangi ajanın durduğu düzeni değiştirmez.
    const duzen = JSON.stringify([uyari, macler.map((m) => [m.dnsAdi, m.yer]), ondekiler.length, acikTerminaller.length]);
    const guncelle = () => {
      for (const mac of macler) {
        const eski = parcalar.get(mac.dnsAdi);
        if (eski?.yer === mac.yer) eski.guncelle(mac);
        else parcalar.set(mac.dnsAdi, { yer: mac.yer, ...kurucular[mac.yer](mac) });
      }
      ajanSatirlari.esitle(ondekiler);
      ajanBolumu.hidden = !ondekiler.length;
      terminalSatirlari.esitle(acikTerminaller);
      oturumBolumu.hidden = !acikTerminaller.length;
    };
    // Yoklama birkaç saniyede bir gelir; düzen aynıysa yalnızca yazılar değişir.
    if (duzen === sonDuzen) return guncelle();
    const ilk = sonDuzen === "";
    sonDuzen = duzen;

    const yerlestir = () => {
      guncelle();
      const buradakiler = new Set(macler.map((m) => m.dnsAdi));
      for (const ad of [...parcalar.keys()]) if (!buradakiler.has(ad)) parcalar.delete(ad);
      const ogeler = (yer) => macler.filter((m) => m.yer === yer).map((m) => parcalar.get(m.dnsAdi).oge);
      cocuklariEsitle(kartlar, ogeler("kart"));
      ulasilamayan.esitle(ogeler("satir"));
      kartlar.hidden = !kartlar.children.length;
      bos.hidden = macler.length > 0;
      if (uyari !== sonUyari) uyariYeri.replaceChildren(...uyariKur(uyari, macler, sayfaYenile));
      sonUyari = uyari;
    };
    if (ilk) return yerlestir();
    kaydirarakDegistir(() => [...kartlar.children, ajanBolumu, oturumBolumu, ulasilamayan.oge], yerlestir);
  }

  // Dosyalar ve Pano kartın menüsündedir. Mac'in sunmadığı özellik hiç gösterilmez.
  function kartMenusu(mac) {
    const satirlar = [["dosya", "Dosyalar", "klasor"], ["pano", "Pano", "pano"]]
      .filter(([ozellik]) => ozellikler.durum(mac, ozellik) === "acilir")
      .map(([ozellik, metin, simge]) => ({ metin, simge, bas: () => kapakAc(mac, ozellik) }));
    return satirlar.length ? [satirlar] : [];
  }

  function surumAc(mac) {
    if (mac.durum === "sayfa-eski" && mac.dnsAdi === sayfaninMaci) return sayfaYenile();
    const kaynak = liste().find((m) => m.dnsAdi === sayfaninMaci);
    return bilgiSayfasi("Yaver’i Güncelle", mac.durum === "mac-eski"
      ? ["Telefonundaki sürüm daha yeni. Bu Mac’te Yaver’in Ayarlar’ını aç, “Denetle ve Güncelle”ye bas."]
      : [`“${mac.ad}” daha yeni bir Yaver kullanıyor. Telefonundaki sayfa ${kaynak ? `“${kaynak.ad}”` : "başka bir Mac"} üzerinden geliyor; o Mac’te Yaver’in Ayarlar’ını aç, “Denetle ve Güncelle”ye bas.`]);
  }

  let yenileniyor = false;
  async function elleYenile() {
    if (yenileniyor) return;
    yenileniyor = true;
    govde.classList.add("yenileniyor");
    yenileDugmesi.setAttribute("aria-busy", "true");
    try {
      await Promise.all([yenile(), new Promise((t) => setTimeout(t, EN_AZ_YENILEME))]);
    } finally {
      govde.classList.remove("yenileniyor");
      yenileDugmesi.removeAttribute("aria-busy");
      yenileniyor = false;
    }
  }

  // iOS'un lastik bandı üst kenarı geçince kaydırma konumunu eksiye düşürür; ayrı bir
  // dokunma izleyicisi yazılmaz, hareket sistemin kendisinindir.
  // Yenilenirken de izlenir: sayfa yerine o sırada döner, son değer kalsaydı gösterge asılı dururdu.
  kaydirici.addEventListener("scroll", () => {
    govde.style.setProperty("--cekis", String(Math.min(1, Math.max(0, -kaydirici.scrollTop - 12) / (CEKME_ESIGI - 12))));
  }, { passive: true });
  kaydirici.addEventListener("touchend", () => { if (kaydirici.scrollTop <= -CEKME_ESIGI) elleYenile(); }, { passive: true });

  ciz();
  return { oge: govde, guncelle: ciz };
}

// Başlıklı satır grubu; boşken görünmez.
function bolum(baslik) {
  const satirlar = oge("ul", { sinif: "grup", role: "list", "aria-label": baslik });
  // Başlık yüzeyin içindedir: manzaranın koyu yerinde de okunur.
  const kap = oge("section", { sinif: "bolum cam-kart" }, oge("h2", { sinif: "bolum-basligi" }, baslik), satirlar);
  const maddeler = new Map();
  return {
    oge: kap,
    esitle(ogeler) {
      for (const o of [...maddeler.keys()]) if (!ogeler.includes(o)) maddeler.delete(o);
      for (const o of ogeler) if (!maddeler.has(o)) maddeler.set(o, oge("li", {}, o));
      cocuklariEsitle(satirlar, ogeler.map((o) => maddeler.get(o)));
      kap.hidden = ogeler.length === 0;
    },
  };
}

function uyariKur(uyari, macler, sayfaYenile) {
  const kutu = (satirlar, dikkat) => [oge("div", { sinif: `ust-uyari${dikkat ? " ust-uyari-dikkat" : ""}`, role: "status" }, grup(satirlar))];
  if (uyari === "cevrimdisi") {
    return kutu([satir({ simge: "cevrimdisi", ad: "Telefonun çevrimdışı", alt: "Bağlanınca kendiliğinden yenilenir." })]);
  }
  if (uyari === "ulasilamiyor") {
    const tek = macler.filter((m) => m.taninan).length === 1;
    return kutu([
      satir({
        simge: "uyari",
        ad: tek ? "Mac’ine ulaşılamıyor" : "Mac’lerine ulaşılamıyor",
        alt: `Telefonunda Tailscale kapalı ya da ${tek ? "Mac’in" : "Mac’lerin"} uyuyor olabilir.`,
      }),
      // Şema yalnızca Tailscale'in kendi uygulamasını açar; dışarıya istek gitmez.
      oge("a", { sinif: "satir satir-eylem", href: "tailscale://" }, "Tailscale’i Aç"),
    ], true);
  }
  if (uyari === "sayfa-eski") {
    return kutu([satir({ simge: "guncelle", ad: "Yaver güncellendi", son: dugme({ metin: "Yenile", tur: "dugme-soluk dugme-kucuk", bas: sayfaYenile }) })]);
  }
  return [];
}
