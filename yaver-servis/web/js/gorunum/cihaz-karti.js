// Bir Mac'in kartı ve listedeki satırı. İkisi de bir kez kurulur, sonra `guncelle` ile
// yerinde değişir: durum gelirken basılı tutulan düğme parmağın altından gitmesin.

import { oge, ikon, cizim, resim } from "./dom.js";
import { dugme, rozet, satir, satirOku } from "./bilesenler.js";
import { menuAc } from "./menu.js";
import { neZaman } from "../cekirdek/zaman.js";
import { cihazTuru, cizimAdi } from "../cekirdek/cihaz-turu.js";

function goruldu(mac) {
  const zaman = mac.sonGorulme ? neZaman(mac.sonGorulme) : "";
  return !zaman || zaman.endsWith("önce") ? zaman && `${zaman} görüldü` : `son görülme ${zaman}`;
}
const sonuna = (metin, ek) => (ek ? `${metin} · ${ek}` : metin);

// Durumu bilinmeyen hiçbir Mac "Açık" gibi görünmez; her durumun kendi işareti ve adı vardır.
export function durumRozeti(mac) {
  switch (mac.durum) {
    case "denetleniyor": return ["bekliyor", "Denetleniyor…"];
    case "acik": case "mac-eski": case "sayfa-eski": return ["acik", "Açık"];
    case "kapali": return ["kapali", sonuna("Kapalı", goruldu(mac))];
    case "cevrimdisi": return ["kapali", sonuna("Denetlenemiyor", goruldu(mac))];
    case "ulasilamiyor": return ["kapali", sonuna("Ulaşılamıyor", goruldu(mac))];
    // Hiç yanıt vermemiş bir Mac'te bu bir arıza değildir, uyarı işareti konmaz.
    case "yanit-vermiyor": return mac.taninan ? ["dikkat", "Uzaktan erişim kapalı olabilir"] : ["kapali", "Yaver kurulu değil ya da kapalı"];
    default: return ["koptu", "İzin verilmiyor"];
  }
}

// Değişmeyen durum yeniden kurulmaz; dönen gösterge her yoklamada baştan başlardı.
//   ek(mac)   Mac açıkken durumun yanına yazılacak kısa bilgi ("2 ajan")
export function rozetYeri(ek = () => "") {
  const yer = oge("div", { sinif: "rozet-yeri" });
  let son = "";
  return {
    oge: yer,
    guncelle(mac) {
      const [isaret, durum] = durumRozeti(mac);
      const metin = isaret === "acik" ? sonuna(durum, ek(mac)) : durum;
      if (son === isaret + metin) return;
      son = isaret + metin;
      yer.replaceChildren(rozet(isaret, metin));
    },
  };
}

// Mac'in resmi, yoksa ya da açılamazsa addan sezilen çizim. Aynı kaldıkça yeniden kurulmaz.
// Süstür: Mac'in adı ve durumu yazıyla söylenir, ekran okuyucu geçer.
export function gorselYeri(yer) {
  let son = "";
  return {
    oge: yer,
    guncelle(mac) {
      const ad = cizimAdi(cihazTuru(mac));
      const yeni = mac.gorsel || ad;
      if (yeni === son) return;
      son = yeni;
      const ciz = () => yer.replaceChildren(cizim(ad));
      if (mac.gorsel) yer.replaceChildren(resim(mac.gorsel, ciz));
      else ciz();
    },
  };
}

// Ulaşılamayan Mac'in resmi söner: durum yazıdan önce de göze çarpar.
export const sonukMu = (mac) => !["acik", "bekliyor"].includes(durumRozeti(mac)[0]);

const SURUM_SATIRI = {
  "mac-eski": "Bu Mac’te Yaver’i güncelle",
  "sayfa-eski": "Telefonundaki sürüm eski",
};

// Her kartta tek dolu mavi düğme vardır (Ekran); ikincisi açık haptır. İkisi de dolu olsaydı
// birkaç kartlı ekranda mavi bağırırdı.
const DUGME_TURU = { ekran: "dugme-dolu", terminal: "dugme-hap" };

// `acilabilir(mac, ozellik)` doğruysa düğme etkin görünür; değilse nötrdür ama yine dokunulur ve
// nedenini açıklar. Devre dışı bir düğme neden çalışmadığını söyleyemezdi.
// `fazla(mac)`: kartın sağ üstündeki menünün bölümleri (bkz. menu.js); boşsa düğme görünmez.
// `ayrintiAc(mac)`: kartın düğmeleri dışında bir yerine dokununca.
export function cihazKarti({ mac: ilk, acilabilir, ozellikAc, surumAc, fazla = () => [], ek, ayrintiAc }) {
  let mac = ilk;
  const baslikId = `mac-${mac.dnsAdi}`;
  const ad = oge("h2", { sinif: "kart-ad", id: baslikId });
  const durum = rozetYeri(ek);
  // Kartın kendisi düğme olamaz, içinde düğmeler vardır; gövdeyi kaplayan ayrı bir düğme altta durur.
  const govdeDugmesi = ayrintiAc && oge("button", { type: "button", sinif: "kart-ac", olaylar: { click: () => ayrintiAc(mac) } });
  const dugmeler = [["ekran", "Ekran"], ["terminal", "Terminal"]].map(([ozellik, metin]) => ({
    ozellik, oge: dugme({ metin, simge: ozellik, bas: () => ozellikAc(mac, ozellik) }),
  }));
  const eylemler = oge("div", { sinif: "kart-eylemler" }, dugmeler.map((d) => d.oge));
  const surumMetni = oge("span");
  const surum = oge("button", { type: "button", sinif: "kart-satir", olaylar: { click: () => surumAc(mac) } },
    ikon("guncelle", "ikon-kucuk"), surumMetni, satirOku());
  const fazlaDugmesi = oge("button", { type: "button", sinif: "kart-fazla", "aria-haspopup": "menu", olaylar: { click: () => menuAc(fazlaDugmesi, fazla(mac)) } }, ikon("fazla"));

  const sahne = gorselYeri(oge("div", { sinif: "kart-sahne" }));

  const kart = oge("article", { sinif: "kart cam-kart", "aria-labelledby": baslikId },
    govdeDugmesi, sahne.oge, fazlaDugmesi, oge("div", { sinif: "kart-govde" }, ad, durum.oge), eylemler, surum);

  function guncelle(yeniMac) {
    mac = yeniMac;
    if (ad.textContent !== mac.ad) ad.textContent = mac.ad;
    sahne.guncelle(mac);
    durum.guncelle(mac);
    kart.classList.toggle("kart-sonuk", sonukMu(mac));
    const surumFarkli = mac.durum in SURUM_SATIRI;
    eylemler.hidden = surumFarkli;
    surum.hidden = !surumFarkli;
    if (surumFarkli) surumMetni.textContent = SURUM_SATIRI[mac.durum];
    if (govdeDugmesi) {
      govdeDugmesi.hidden = !["acik", "denetleniyor"].includes(mac.durum);
      govdeDugmesi.setAttribute("aria-label", `Ayrıntılar, ${mac.ad}`);
    }
    fazlaDugmesi.hidden = !fazla(mac).some((bolum) => bolum.length);
    fazlaDugmesi.setAttribute("aria-label", `Daha Fazla, ${mac.ad}`);
    for (const d of dugmeler) d.oge.className = `dugme ${acilabilir(mac, d.ozellik) ? DUGME_TURU[d.ozellik] : "dugme-kapali"}`;
  }
  guncelle(mac);
  return { oge: kart, guncelle };
}

// Kullanılamayan Mac'in satırı: neden kullanılamadığını yazar, dokununca ne yapılacağını anlatır.
export function macSatiri({ mac: ilk, ac }) {
  let mac = ilk;
  const durum = rozetYeri();
  const ad = oge("span");
  const gorsel = gorselYeri(oge("span", { sinif: "satir-ikon satir-cihaz" }));
  const govde = satir({ on: gorsel.oge, ad, alt: durum.oge, son: satirOku(), bas: () => ac(mac) });
  function guncelle(yeniMac) {
    mac = yeniMac;
    if (ad.textContent !== mac.ad) ad.textContent = mac.ad;
    durum.guncelle(mac);
    gorsel.guncelle(mac);
    govde.classList.toggle("satir-sonuk", sonukMu(mac));
  }
  guncelle(mac);
  return { oge: govde, guncelle };
}
