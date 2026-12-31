// Bir Mac'in ayrıntısı: dört özelliği, çalışan ajanları ve açık terminalleri.

import { oge, ikon } from "../gorunum/dom.js";
import { ustCubuk } from "../gorunum/bilesenler.js";
import { gorselYeri, rozetYeri, sonukMu } from "../gorunum/cihaz-karti.js";
import { ajanGrubu } from "../gorunum/ajan-satiri.js";
import { ozellikAciciKur } from "../gorunum/ozellik-ac.js";
import { ekran } from "../gorunum/sahne.js";
import { menuAc } from "../gorunum/menu.js";
import { adVerSayfasi } from "../gorunum/oturum-adi.js";
import { terminalGrubu } from "../gorunum/terminal-satiri.js";
import { acikTerminaller } from "../cekirdek/acik-terminaller.js";
import { itilenVarMi } from "./kayit.js";

const OTURUM_ARALIGI = 5000;
const ONDEKI_TERMINAL = 5;
const KUTULAR = [["ekran", "Ekran", "ekran"], ["terminal", "Terminal", "terminal"], ["dosya", "Dosyalar", "klasor"], ["pano", "Pano", "pano"]];

//   macAl()          Mac'in şu anki kaydı; listeden çıktıysa undefined
//   ajanlar()        bütün ajanlar, sıralı; burada yalnızca bu Mac'inkiler durur
//   oturumlariAl()   Mac'e oturumlarını ve açık pencerelerini sorar
//   terminalAc(t)    oturumu terminalde, pencereyi o Mac'in ekranında açar
//   adlandir(ad, yeni)   oturumun adını değiştirir
export function macEkrani({ mac: ilk, macAl, ajanlar, ajanAc, oturumlariAl, terminalAc, adlandir, kapakVarMi, kapakAc, yenile, geri }) {
  let mac = ilk;
  const ozellikler = ozellikAciciKur({ ekraniVarMi: (o) => kapakVarMi(o) || itilenVarMi(o), kapakAc, yenile });

  const gorsel = gorselYeri(oge("div", { sinif: "mac-gorseli" }));
  const ad = oge("h1", { sinif: "mac-adi" });
  const durum = rozetYeri();
  const kutular = KUTULAR.map(([ozellik, metin, simge]) => ({
    ozellik,
    oge: oge("button", { type: "button", sinif: "mac-kutusu cam-kart", olaylar: { click: () => ozellikler.ac(mac, ozellik) } },
      ikon(simge), oge("span", {}, metin)),
  }));

  const ajanSatirlari = ajanGrubu({ etiket: "Ajanlar", alt: ["durum", "proje"], bas: ajanAc });
  const ajanYok = oge("p", { sinif: "bolum-notu" }, "Şu an açık ajan yok.");
  const ajanBolumu = oge("section", { sinif: "bolum cam-kart ajanlar" }, oge("h2", { sinif: "bolum-basligi" }, "Ajanlar"), ajanSatirlari.oge, ajanYok);
  let sonOturumlar = [];
  const terminaller = terminalGrubu({
    etiket: "Oturumlar", sinir: ONDEKI_TERMINAL, bas: (t) => terminalAc(t),
    basili: (s, t) => menuAc(s, [[{ metin: "Ad Ver…", simge: "kalem", bas: () => adVer(t.oturum, sonOturumlar) }]]),
  });
  const oturumBolumu = oge("section", { sinif: "bolum cam-kart acik-terminaller", hidden: true }, oge("h2", { sinif: "bolum-basligi" }, "Oturumlar"), terminaller.oge);

  const { oge: govde } = ekran({
    zemin: "manzara",
    cubuk: ustCubuk({ baslik: ilk.ad, geri, geriEtiketi: "Geri, Mac’lerim" }),
    icerik: oge("main", { sinif: "icerik mac-ayrintisi" },
      oge("header", { sinif: "mac-basligi cam-kart" }, gorsel.oge, ad, durum.oge),
      oge("div", { sinif: "mac-kutulari" }, kutular.map((k) => k.oge)), ajanBolumu, oturumBolumu),
  });

  function guncelle() {
    mac = macAl() ?? mac;
    if (ad.textContent !== mac.ad) ad.textContent = mac.ad;
    gorsel.guncelle(mac);
    durum.guncelle(mac);
    govde.classList.toggle("mac-sonuk", sonukMu(mac));
    for (const { ozellik, oge: kutu } of kutular) {
      const d = ozellikler.durum(mac, ozellik);
      kutu.classList.toggle("mac-kutusu-kapali", d !== "acilir");
      // Ekran ve Terminal hep durur ve neden açılmadığını söyler; öbür ikisini sunmayan Mac'te kutu yoktur.
      kutu.hidden = !["ekran", "terminal"].includes(ozellik) && !mac.ozellikler?.[ozellik];
    }
    const buradakiler = ajanlar().filter((a) => a.mac.dnsAdi === mac.dnsAdi);
    ajanSatirlari.esitle(buradakiler);
    ajanSatirlari.oge.hidden = !buradakiler.length;
    ajanYok.hidden = buradakiler.length > 0;
    ajanBolumu.hidden = !mac.ozellikler?.ajan;
    if (mac.durum !== "acik") oturumlariCiz({});
  }

  function oturumlariCiz(yanit) {
    const satirlar = acikTerminaller(mac, yanit);
    sonOturumlar = yanit.oturumlar ?? [];
    terminaller.esitle(satirlar);
    oturumBolumu.hidden = !satirlar.length;
  }

  function adVer(ad, oturumlar) {
    adVerSayfasi({ ad, oturumlar, async ver(yeni) { await adlandir(ad, yeni); await oturumlariSor(); } });
  }

  let sayac = null;
  let calisiyor = false;
  async function oturumlariSor() {
    clearTimeout(sayac);
    if (document.visibilityState === "visible" && mac.durum === "acik" && mac.ozellikler?.terminal) {
      try {
        const yanit = await oturumlariAl();
        if (calisiyor && mac.durum === "acik") oturumlariCiz(yanit);
      } catch { /* eldeki liste kalır, birazdan yeniden sorulur */ }
    }
    if (calisiyor) sayac = setTimeout(oturumlariSor, OTURUM_ARALIGI);
  }

  guncelle();
  return {
    oge: govde,
    guncelle,
    acildi() { calisiyor = true; oturumlariSor(); },
    kapandi() { calisiyor = false; clearTimeout(sayac); },
  };
}
