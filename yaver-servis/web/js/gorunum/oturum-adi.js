// Terminal oturumunun adının yazıldığı sayfa: yeni oturum açarken ve var olana ad verirken.

import { oge, ikon, gosterge } from "./dom.js";
import { dugme, grup } from "./bilesenler.js";
import { kaydirmadanOdakla } from "./alan.js";
import { sayfaAc } from "./sayfa.js";
import { oturumAdiHatasi, oturumAdiOner } from "../cekirdek/oturumlar.js";

// `ac(ad)` oturumu açar.
export function yeniOturumSayfasi({ oturumlar, ac, kok }) {
  return adSayfasi({ baslik: "Yeni Oturum", ad: oturumAdiOner(oturumlar), eylem: "Oturumu Aç", surerken: "Açılıyor…", oturumlar, gonder: ac, kok }).sayfa;
}

// `ver(yeni)` adı değiştirir. Bir dokunuşun içinde çağrılmalıdır: iOS klavyeyi yalnızca o zaman açar.
export function adVerSayfasi({ ad, oturumlar, ver, kok }) {
  const { sayfa, alan } = adSayfasi({
    baslik: "Oturuma Ad Ver", ad, eylem: "Adı Değiştir", surerken: "Değiştiriliyor…",
    oturumlar: oturumlar.filter((o) => o.ad !== ad),
    gonder: async (yeni) => { if (yeni !== ad) await ver(yeni); },
    kok,
  });
  kaydirmadanOdakla(alan);
  alan.setSelectionRange(0, alan.value.length);
  return sayfa;
}

// `gonder(ad)` hata fırlatırsa cümlesi alanın altında yazar ve sayfa açık kalır.
function adSayfasi({ baslik, ad: ilkAd, eylem, surerken, oturumlar, gonder, kok }) {
  const alan = oge("input", {
    type: "text", sinif: "alan", id: "oturum-adi", autocapitalize: "none", autocorrect: "off", autocomplete: "off",
    spellcheck: "false", enterkeyhint: "go", "aria-describedby": "oturum-hatasi",
  });
  alan.value = ilkAd;
  const hata = oge("p", { sinif: "alan-hatasi", id: "oturum-hatasi", role: "alert" });
  const dugmesi = dugme({ metin: eylem, tur: "dugme-birincil", bas() {} });
  let mesgul = false;

  function hataYaz(metin) {
    hata.replaceChildren(...(metin ? [ikon("hata", "ikon-kucuk"), oge("span", {}, metin)] : []));
    alan.setAttribute("aria-invalid", String(Boolean(metin)));
  }
  function mesgulYap(deger) {
    mesgul = deger;
    if (deger) dugmesi.setAttribute("aria-busy", "true");
    else dugmesi.removeAttribute("aria-busy");
    dugmesi.replaceChildren(...(deger ? [gosterge()] : []), oge("span", {}, deger ? surerken : eylem));
  }

  const form = oge("form", {
    novalidate: true,
    olaylar: {
      async submit(o) {
        o.preventDefault();
        if (mesgul) return;
        const ad = alan.value.trim();
        const neden = oturumAdiHatasi(ad, oturumlar);
        hataYaz(neden);
        if (neden) return;
        mesgulYap(true);
        try {
          await gonder(ad);
          sayfa.kapat();
        } catch (h) {
          hataYaz(h.mesaj);
          mesgulYap(false);
        }
      },
    },
  }, grup([oge("label", { sinif: "satir satir-alan", for: "oturum-adi" }, oge("span", { sinif: "alan-etiketi" }, "Ad"), alan)]), hata, dugmesi);
  dugmesi.setAttribute("type", "submit");
  alan.addEventListener("input", () => hataYaz(null));

  const sayfa = sayfaAc({ baslik, icerik: form, kok });
  return { sayfa, alan };
}
