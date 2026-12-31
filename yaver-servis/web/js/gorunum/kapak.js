// Ekran ve terminalin durduğu sahne: her zaman koyu, içerik kenardan kenara, denetimler
// üstünde yüzer. Bağlantının hâlini sağ üstteki hap gösterir; kopunca son görüntü yerinde
// kalır ve soluklaşır, boş ekrana ya da listeye atılmaz.

import { oge } from "./dom.js";
import { bosDurum, dugme, rozet, yuvarlakDugme } from "./bilesenler.js";
import { menuAc } from "./menu.js";
import { kenarSeridi } from "./sahne.js";

const HAPLAR = {
  baglaniyor: ["bekliyor", "Bağlanıyor…"],
  bagli: ["acik", null],
  yeniden: ["yeniden", "Yeniden bağlanıyor…"],
  yavas: ["yavas", "Bağlantı yavaş"],
  koptu: ["koptu", "Bağlantı kesildi"],
};

// Dönen nesne özelliğin dosyasına verilir:
//   icerik        tuvalin ya da terminalin konduğu, bütün ekranı kaplayan kutu
//   alt           alttaki araç çubuğunun yeri (klavye açılınca onun üstüne çıkar)
//   hal(ad, {baslik, metin, dugme, bas})   hapı, soluklaşmayı ve ortadaki iletiyi yazar
//   adYaz(ad)     bağlıyken hapta yazan ad; başta Mac'in adıdır (terminal oturumun adını yazar)
//   serit()       üst denetimler içeriğin üstüne binmesin, kendi şeridinde dursun (terminal)
//   hapMenusu(bolumler)   bağlıyken hapa dokununca açılan menü; işlev her açılışta sorulur (bkz. menu.js)
export function kapakSahnesi({ ad, kapat }) {
  const icerik = oge("div", { sinif: "kapak-icerik" });
  const alt = oge("div", { sinif: "kapak-alt" });
  const ileti = oge("div", { sinif: "kapak-ileti", role: "alert" });
  const hapIci = oge("span", { sinif: "hap-ici", "aria-live": "polite" });
  let menu = null;
  let yenidenDene = null;
  let gorunenAd = ad;
  const hap = oge("button", { type: "button", sinif: "hap cam", olaylar: { click: () => (yenidenDene ? yenidenDene() : menu && menuAc(hap, menu())) } }, hapIci);
  const cati = oge("div", { sinif: "ekran kapak koyu-alan", "data-zemin": "kapak" },
    icerik, ileti,
    oge("div", { sinif: "kapak-ust" }, yuvarlakDugme({ simge: "kapat", etiket: "Kapat, Mac’lerim", bas: kapat }), hap),
    alt, kenarSeridi("ust", "kapak"), kenarSeridi("alt", "kapak"));

  function hal(yeni, ayrinti = null) {
    const [isaret, metin] = HAPLAR[yeni];
    cati.dataset.hal = yeni;
    hapIci.replaceChildren(rozet(isaret, metin ?? gorunenAd));
    yenidenDene = ayrinti?.dugme ? ayrinti.bas : null;
    // Altta soluklaşmış bir görüntü ya da terminal yazısı olabilir; ileti kendi zemininde durur.
    ileti.replaceChildren(...(ayrinti?.baslik ? [oge("div", { sinif: "kapak-ileti-kutu cam-yogun" }, bosDurum({
      simge: "kes", baslik: ayrinti.baslik, metin: ayrinti.metin,
      eylem: ayrinti.dugme && dugme({ metin: ayrinti.dugme, bas: ayrinti.bas }),
    }))] : []));
  }
  hal("baglaniyor");

  return {
    oge: cati, icerik, alt, hal,
    adYaz(yeni) { gorunenAd = yeni; if (cati.dataset.hal === "bagli") hal("bagli"); },
    serit: () => cati.classList.add("kapak-seritli"),
    hapMenusu(bolumler) { menu = bolumler; },
  };
}

const yuklenenler = new Map();

// Özelliğin stil dosyası. Satır içi stil yazılmaz: CSP ona yalnızca xterm.js için izin verir.
export function stilYukle(yol) {
  if (!yuklenenler.has(yol)) {
    yuklenenler.set(yol, new Promise((coz, reddet) => {
      const link = oge("link", { rel: "stylesheet", href: yol, olaylar: { load: coz, error: () => { yuklenenler.delete(yol); link.remove(); reddet(new Error(yol)); } } });
      document.head.append(link);
    }));
  }
  return yuklenenler.get(yol);
}

// Kapağı hemen açar, özelliğin dosyasını arkadan yükler.
//   baglam: özelliğe verilecekler ({ mac, istemci, baglantiKur, gec, altEkranAc, tercih, ayarlar }).
//   `gec(ozellik)` bu kapağın yerine öbür kapağı açar; `altEkranAc(ozellik)` kapağı kapatmadan
//   üstüne Dosyalar ya da Pano'yu iter.
//   `tercih.oku(ad)` ve `tercih.yaz(ad, deger)` o Mac için hatırlananlardır, `tercih.varMi(ad)`
//   herhangi bir Mac'te yazılmış mı der (bkz. depo.js, TERCIHLER). `ayarlar.oku` ve `ayarlar.yaz`
//   Mac'ten bağımsız, telefonun kendi seçimleridir.
// Özellik `hazirla()` dışa verirse (büyük bir kitaplık) kapakBaslat'tan önce beklenir.
export function kapakEkrani({ yukle, baglam, kapat }) {
  const sahne = kapakSahnesi({ ad: baglam.mac.ad, kapat });
  let ozellik = null;
  let kapali = false;
  const bekciler = [];

  // Bağlantının hâli hapa kendiliğinden yazılır; özellik yalnızca bağlantıyı açar.
  function baglantiKur(secenekler) {
    const bekci = baglam.baglantiKur({
      ...secenekler,
      durum(ad, ayrinti) {
        sahne.hal(ad, ayrinti && { ...ayrinti, bas: () => bekci.yenidenDene() });
        secenekler.durum?.(ad, ayrinti);
      },
    });
    bekciler.push(bekci);
    return bekci;
  }

  async function baslat() {
    sahne.hal("baglaniyor");
    try {
      const modul = await yukle();
      await Promise.all([modul.hazirla?.(), ...(modul.stiller ?? []).map(stilYukle)]);
      if (!kapali) ozellik = modul.kapakBaslat({ ...baglam, baglantiKur, sahne, kapat });
    } catch {
      // Dosya hiç indirilmemişken sayfanın geldiği Mac kapalıysa buraya düşer.
      if (!kapali) sahne.hal("koptu", { baslik: "Açılamadı", metin: "Gerekli dosyalar yüklenemedi. Bağlantını denetle, yeniden dene.", dugme: "Yeniden Dene", bas: baslat });
    }
  }

  return { oge: sahne.oge, kapak: true, acildi: baslat, kapandi() { kapali = true; bekciler.forEach((b) => b.kapat()); ozellik?.kapandi?.(); } };
}
