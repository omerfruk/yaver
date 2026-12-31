// Uzaktaki görüntünün katmanı: tuvalin yeri, ölçeği ve kopunca kalan son kare. Dokunmayı
// yorumlamaz; hareketleri yorumlayan katman bunun üstüne konur ve buradaki işlevleri çağırır.

import { ikon, oge } from "../gorunum/dom.js";
import { egri, hareketAz } from "../gorunum/yerlestir.js";
import { izle, kisitla, kistir, olcekSinirlari, ortala, sigdir } from "../cekirdek/ekran-yerlesimi.js";

// Son kare soluk gösterilir; 5K bir ekranın tam kopyası telefonun tuval belleğini boşuna doldurur.
const SON_KARE_AZAMI = 2048;

const DONUS_SURESI = 400;
// Klavye açılınca görüntü bundan çok küçülecekse küçültülmez: yazı okunmaz. Boyu korunur,
// görünen pencere imleci izler.
const EN_AZ_KUCULME = 0.6;

// Noktalar iki türlüdür: "yerel" görüntü kutusunun kendi koordinatı (kutu.getBoundingClientRect'e
// göre), "uzak" uzaktaki ekranın pikseli. Dönen nesne:
//   kutu, hedef           hareket katmanının konduğu kutu; noVNC'nin öğelerini koyduğu kutu
//   tuval                 bağlıyken noVNC'nin tuvali (yapay fare olayları buna yollanır), yoksa null
//   uzak                  uzaktaki ekranın boyu { en, boy }; görüntü hiç gelmediyse null
//   yer                   { olcek, x, y }: yerel = uzak × olcek + x
//   yakin                 görüntü ekrandan taşıyor, gezdirilebilir
//   uzakNokta(x, y)       yerel → uzak
//   tasi(yer)             kaydırır ya da yakınlaştırır; kenarlara göre kısıtlanır
//   izle(nokta)           uzak nokta görünecek kadar kaydırır
//   kistir(bas, v)        parmaklar ekrandayken: sınırın dışına lastik gibi çıkar
//   birak()               kıstırma bitti; sınıra yayla döner
//   imlecYaz(nokta, gorunur), imleciBelirt()   çizdiğimiz ok
//   kip, kipSec(ad)       "sigdir" | "gercek"; parmakla değişince "serbest"
//   takip(olcekle, kucultme)   yeni bağlantının tuvalini izler; `olcekle` noVNC'ye boyu değiştiğini
//                         söyler, `kucultme` Mac'in görüntüyü ne kadar küçülttüğünü (cekirdek/ekran-olcegi.js)
//   boyutuOku()           tuvalin boyu artık geçerlidir
//   kareSakla()           tuvali son kareye çevirir ve bırakır
//   klavye(acik)          sistem klavyesi açıldı ya da kapandı
//   yerlestir()           alan ölçüsü değişmiş olabilir, yeniden hesapla
export function goruntuKur(kap, { boyutDegisti = () => {} } = {}) {
  const sonKare = oge("canvas", { sinif: "uzak-son-kare", hidden: true });
  const hedef = oge("div", { sinif: "uzak-hedef" });
  const ok = ikon("imlec-oku", "uzak-imlec");
  const okKabi = oge("div", { sinif: "uzak-imlec-kabi", hidden: true }, ok);
  const yuzey = oge("div", { sinif: "uzak-yuzey" }, sonKare, hedef, okKabi);
  const kutu = oge("div", { sinif: "uzak" }, yuzey);
  kap.append(kutu);

  let uzak = null;
  let yer = null;
  let kip = "sigdir";
  let tuval = null;
  let olcekle = null;
  let kucultme = null;
  let uzakOlcek = 1;       // Mac'in küçülttüğü oran; bağlantı koptuktan sonra da son kare onunladır
  let imlec = null;
  let oturan = 0;          // yüzeyin boyunun yazıldığı ölçek; kıstırırken `yer.olcek` ondan ayrılır
  let donus = null;
  let klavyeAcik = false;
  let klavyesizOlcek = 0;

  const boyutGozcusu = new ResizeObserver(yerlestir);
  boyutGozcusu.observe(kutu);
  // noVNC uzaktaki çözünürlüğün değiştiğini söylemez; tuvalin boyundan anlaşılır.
  const tuvalGozcusu = new MutationObserver(boyutuOku);

  function alan() {
    const s = getComputedStyle(kutu);
    return {
      en: kutu.clientWidth, boy: kutu.clientHeight,
      ust: parseFloat(s.paddingTop), alt: parseFloat(s.paddingBottom), sol: parseFloat(s.paddingLeft), sag: parseFloat(s.paddingRight),
      orta: parseFloat(s.getPropertyValue("--uzak-orta")),
    };
  }

  const donusum = ({ olcek, x, y }) => `translate(${x}px, ${y}px) scale(${olcek / oturan})`;

  function yaz(yeni, boyuAyni = false) {
    const kesilen = donus;
    kesilen?.cancel();
    donus = null;
    yer = yeni;
    if (!boyuAyni) {
      oturan = yer.olcek;
      yuzey.style.setProperty("width", `${uzak.en * oturan}px`);
      yuzey.style.setProperty("height", `${uzak.boy * oturan}px`);
    }
    yuzey.style.setProperty("transform", donusum(yer));
    imleciCiz();
    if (!boyuAyni || kesilen) olcekle?.();
  }

  // Ok, yüzeyle birlikte kayar ama onunla büyümez.
  function imleciCiz() {
    if (!imlec) return;
    okKabi.style.setProperty("transform", `translate(${imlec.x * oturan}px, ${imlec.y * oturan}px) scale(${oturan / yer.olcek})`);
  }

  function sigan(a) {
    const s = sigdir(a, uzak);
    if (!klavyeAcik) klavyesizOlcek = s.olcek;
    else if (s.olcek < klavyesizOlcek * EN_AZ_KUCULME) return izle(a, uzak, { ...s, olcek: klavyesizOlcek }, imlec ?? { x: 0, y: 0 });
    return s;
  }

  function yerlestir() {
    const a = alan();
    if (!uzak || !a.en || !a.boy) return;
    if (kip === "sigdir" || !yer) return yaz(sigan(a));
    yaz(imlec ? izle(a, uzak, yer, imlec) : kisitla(a, uzak, yer));
  }

  const tasiyor = (a) => uzak.en * yer.olcek > a.en + 1 || uzak.boy * yer.olcek > a.boy - a.ust - a.alt + 1;

  function boyutuOku() {
    // Mac küçültülmüş görüntüyü yollamadan tuval bir an asıl boydadır. O boy okunsaydı yeniden
    // bağlanınca son kare silinir, yakınlaştırma sıfırlanırdı.
    if (!tuval?.width || !tuval.height || kucultme?.bekliyor) return;
    uzakOlcek = kucultme?.olcek ?? 1;
    const { width: en, height: boy } = tuval;
    const degisti = uzak?.en !== en || uzak.boy !== boy;
    if (degisti) {
      uzak = { en, boy };
      sonKare.hidden = true;
      kip = "sigdir";
    }
    yerlestir();
    if (degisti) boyutDegisti();
  }

  // Asıl ekrandaki bir piksel telefonun bir pikselidir; Mac küçülttüyse de görünen boy aynıdır.
  const gercek = () => 1 / devicePixelRatio / uzakOlcek;

  const uzakNokta = (x, y) => yer && { x: (x - yer.x) / yer.olcek, y: (y - yer.y) / yer.olcek };

  return {
    kutu, hedef, yerlestir, uzakNokta, boyutuOku,
    get tuval() { return tuval; },
    get uzak() { return uzak; },
    get yer() { return yer; },
    get kip() { return kip; },
    get yakin() { return uzak !== null && tasiyor(alan()); },

    tasi(yeni) {
      if (!uzak) return;
      kip = "serbest";
      // Kaydırırken noVNC'ye haber verilmez: her çağrısı sayfaya yeniden ölçü aldırır.
      yaz(kisitla(alan(), uzak, yeni), yeni.olcek === oturan);
    },

    izle(nokta) {
      const a = alan();
      if (tasiyor(a)) yaz(izle(a, uzak, yer, nokta), true);
    },

    klavye(acik) { klavyeAcik = acik; yerlestir(); },

    // Parmaklar kalkana dek yalnızca dönüşüm yazılır; boy değişseydi her karede sayfa yeniden ölçülürdü.
    kistir(bas, hareket) {
      const a = alan();
      kip = "serbest";
      yaz(kistir(a, uzak, bas, hareket, olcekSinirlari(a, uzak, gercek())), true);
    },

    birak() {
      const a = alan(), { az, cok } = olcekSinirlari(a, uzak, gercek());
      const once = yer;
      const olcek = Math.max(az, Math.min(cok, once.olcek));
      // Ölçek sınıra dönerken görünen yerin ortası yerinde kalır.
      const son = kisitla(a, uzak, {
        olcek, x: a.en / 2 - (a.en / 2 - once.x) * (olcek / once.olcek), y: a.boy / 2 - (a.boy / 2 - once.y) * (olcek / once.olcek),
      });
      if (olcek <= az * 1.02) kip = "sigdir";
      yaz(kip === "sigdir" ? sigan(a) : son);
      if (hareketAz() || typeof yuzey.animate !== "function") return;
      donus = yuzey.animate([{ transform: donusum(once) }, { transform: donusum(yer) }], { duration: DONUS_SURESI, easing: egri() });
      // noVNC boyu yüzeyin görünen hâlinden ölçer; dönerken ölçtüyse dokunulan yer kayardı.
      donus.onfinish = () => { donus = null; olcekle?.(); };
    },

    kipSec(yeni) {
      kip = yeni;
      if (!uzak) return;
      if (kip === "sigdir") return yerlestir();
      // İmlecin olduğu yer açılır.
      yaz(ortala(alan(), uzak, gercek(), imlec ?? { x: uzak.en / 2, y: uzak.boy / 2 }));
    },

    imlecYaz(nokta, gorunur) {
      imlec = nokta;
      okKabi.hidden = !gorunur;
      if (yer) imleciCiz();
    },

    // Bakan göz oku bulsun diye bir an büyür.
    imleciBelirt() {
      if (hareketAz() || typeof ok.animate !== "function") return;
      ok.animate([{ transform: "none" }, { transform: "scale(1.3)", offset: 0.4 }, { transform: "none" }], { duration: 300, easing: "ease-out" });
    },

    takip(yeniOlcekle, yeniKucultme = null) {
      tuval = hedef.querySelector("canvas");
      olcekle = yeniOlcekle;
      kucultme = yeniKucultme;
      tuvalGozcusu.observe(tuval, { attributes: true, attributeFilter: ["width", "height"] });
    },

    kareSakla() {
      tuvalGozcusu.disconnect();
      const eski = tuval;
      tuval = null;
      olcekle = null;
      kucultme = null;
      if (!eski?.width || !eski.height) return;
      const kat = Math.min(1, SON_KARE_AZAMI / Math.max(eski.width, eski.height));
      const en = Math.round(eski.width * kat), boy = Math.round(eski.height * kat);
      // Boyu aynıysa silinmeden üstüne çizilir: ilk karesi tamamlanmadan kopan bir bağlantı
      // öncekinin görüntüsünü götürmesin.
      if (sonKare.width !== en || sonKare.height !== boy) { sonKare.width = en; sonKare.height = boy; }
      sonKare.getContext("2d").drawImage(eski, 0, 0, en, boy);
      sonKare.hidden = false;
      // iOS tuval belleğini çöp toplayıcı gelene dek bırakmaz; art arda kopmalarda birikmesin.
      eski.width = 0;
      eski.height = 0;
    },

    kapat() { boyutGozcusu.disconnect(); tuvalGozcusu.disconnect(); },
  };
}
