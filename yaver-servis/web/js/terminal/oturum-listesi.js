// Mac'teki oturumların listesi.

import { oge, ikon, gosterge } from "../gorunum/dom.js";
import { bosDurum, dugme, grup, satir, satirOku, yuvarlakDugme } from "../gorunum/bilesenler.js";
import { menuAc } from "../gorunum/menu.js";
import { uzunBasisKur } from "../gorunum/uzun-basis.js";
import { adVerilebilir, bitirilebilir, oturumAltYazisi, oturumlariSirala } from "../cekirdek/oturumlar.js";

//   ac(ad), yeni(), adVer(ad), bitir(ad)   satırlara dokununca
export function oturumListesi({ ac, yeni, adVer, bitir }) {
  const icerik = oge("div");
  const kap = oge("div", { sinif: "oturumlar" },
    oge("div", { sinif: "icerik" }, oge("h1", { sinif: "buyuk-baslik" }, "Terminal"), icerik));

  function oturumSatiri(oturum) {
    const ana = satir({ simge: "terminal", ad: oturum.ad, alt: oturumAltYazisi(oturum) || null, son: satirOku(), bas: () => ac(oturum.ad) });
    if (!bitirilebilir(oturum)) return ana;
    const menu = () => menuAc(fazla, [
      [adVerilebilir(oturum) && { metin: "Ad Ver…", simge: "kalem", bas: () => adVer(oturum.ad) }],
      [{ metin: "Oturumu Bitir…", simge: "sil", yikici: true, bas: () => bitir(oturum.ad) }],
    ].filter((b) => b.some(Boolean)));
    const fazla = yuvarlakDugme({ simge: "fazla", cam: false, etiket: `${oturum.ad}: diğer komutlar`, bas: menu });
    uzunBasisKur(ana, menu);
    // İki düğme iç içe yazılamaz: satır alttadır, küçük düğme onun üstünde durur.
    return oge("div", { sinif: "oturum-satiri" }, ana, fazla);
  }

  return {
    oge: kap,
    // Liste gelene dek; kısa sürerse hiç görünmez.
    bekle() { icerik.replaceChildren(oge("div", { sinif: "oturumlar-bekliyor" }, gosterge())); },
    bosalt() { icerik.replaceChildren(); },
    ciz(oturumlar, hata = null) {
      const uyari = hata && oge("div", { sinif: "oturum-hatasi", role: "alert" }, grup([satir({ simge: "hata", ad: hata.baslik, alt: hata.metin })]));
      if (!oturumlar.length) {
        icerik.replaceChildren(...(uyari ? [uyari] : []), bosDurum({
          kart: true, simge: "terminal", baslik: "Açık oturum yok",
          metin: "Oturum, telefonunu kapatsan da Mac’inde çalışmayı sürdürür.",
          eylem: dugme({ metin: "Yeni Oturum", simge: "arti", tur: "dugme-soluk", bas: yeni }),
        }));
        return;
      }
      const yeniSatiri = satir({ on: oge("span", { sinif: "satir-ikon" }, ikon("arti")), ad: "Yeni oturum", bas: yeni });
      yeniSatiri.classList.add("satir-vurgulu");
      icerik.replaceChildren(...(uyari ? [uyari] : []),
        grup([yeniSatiri, ...oturumlariSirala(oturumlar).map(oturumSatiri)], "Oturumlar"));
    },
  };
}
