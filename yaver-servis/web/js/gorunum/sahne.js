// Ekranları değiştirir: geçişi oynatır, durum çubuğunun rengini ekrana uydurur.

import { oge } from "./dom.js";
import { manzara } from "./manzara.js";

// iOS 26'dan önce durum çubuğu `theme-color` etiketinden boyanır (sonrası için bkz.
// temel.css, .ekran). Etiket CSS değişkeni okuyamaz; değerler belirtecler.css'tekilerle
// aynıdır (testli).
export const TEMALAR = {
  zemin: { acik: "#EAF3FE", koyu: "#050A17" },
  manzara: { acik: "#B9D8FB", koyu: "#050A17" },
  kapak: { acik: "#000000", koyu: "#000000" },
};

const KAPAK_SURESI = 300;
// kapak.css'teki kayma süresiyle (--yay-yumusak-sure) aynı.
const UST_EKRAN_SURESI = 670;
const KAYDIRMA_EFEKTI = typeof CSS !== "undefined" && CSS.supports("timeline-scope: --kaydirma");

export function sahneKur({ kok, ekranlar }) {
  const html = document.documentElement;
  let acik = null;
  let sira = 0;

  function temaUygula(ad) {
    for (const etiket of document.querySelectorAll('meta[name="theme-color"]')) {
      etiket.content = TEMALAR[ad][etiket.media.includes("dark") ? "koyu" : "acik"];
    }
  }

  // Kapak (ekran, terminal) altındaki ekranı sökmez: kapanınca liste kaydırıldığı yerde,
  // yeniden kurulmadan görünür.
  let altta = null;

  function kapagiAc(yeni, gecis) {
    acik?.kapandi?.();
    if (acik?.kapak) acik.oge.remove();
    else altta = acik;
    if (altta) altta.oge.inert = true;
    kok.append(yeni.oge);
    if (gecis !== "yok") yeni.oge.classList.add("kapak-geliyor");
    acik = yeni;
    temaUygula("kapak");
    yeni.acildi?.({ gecis });
  }

  function kapagiKapat(ad, yeniKur, gecis) {
    const kapak = acik;
    kapak.kapandi?.();
    const yeni = altta?.ad === ad ? altta : yeniKur();
    if (yeni !== altta) { altta?.oge.remove(); kok.prepend(yeni.oge); }
    altta = null;
    yeni.oge.inert = false;
    acik = yeni;
    temaUygula(yeni.oge.dataset.zemin);
    kapak.oge.classList.remove("kapak-geliyor");
    kapak.oge.classList.add("kapak-gidiyor");
    setTimeout(() => { kapak.oge.remove(); ustSeridiTazele(); }, gecis === "yok" ? 0 : KAPAK_SURESI);
    yeni.acildi?.({ gecis });
  }

  // Kapaktan açılan alt ekran (Dosyalar, Pano) kapağı sökmez ve kapatmaz: bağlantı sürer, geri
  // gelince görüntü yerindedir. Canlı tuval View Transitions'ta donduğu için ekranın kendisi
  // kayar (bkz. kapak.css).
  let ortulen = null;

  function kapagiOrt(yeni, gecis) {
    ortulen = acik;
    ortulen.oge.inert = true;
    yeni.oge.classList.add("kapak-ustu");
    if (gecis !== "yok") yeni.oge.classList.add("kapak-ustu-geliyor");
    kok.append(yeni.oge);
    acik = yeni;
    temaUygula(yeni.oge.dataset.zemin);
    yeni.acildi?.({ gecis });
  }

  function ortuyuKaldir(gecis) {
    const ust = acik;
    ust.kapandi?.();
    acik = ortulen;
    ortulen = null;
    acik.oge.inert = false;
    temaUygula("kapak");
    const sok = () => { ust.oge.remove(); ustSeridiTazele(); };
    if (gecis === "yok") return sok();
    ust.oge.classList.remove("kapak-ustu-geliyor");
    ust.oge.classList.add("kapak-ustu-gidiyor");
    return void setTimeout(sok, UST_EKRAN_SURESI);
  }

  return function goster(ad, veri, gecis, derinlik) {
    const kur = () => ({ ...ekranlar[ad]({ veri: veri ?? {}, derinlik }), ad, derinlik });
    if (ortulen) {
      // Geri: geçmişte bir alttaki adım, altta duran kapağın kendisidir.
      if (ad === "kapak" && derinlik === ortulen.derinlik) return ortuyuKaldir(gecis);
      // Başka bir yere gidiliyor (başka bir kapak): üstteki kalkar, kapak olağan yoldan kapanır.
      ortuyuKaldir("yok");
    }
    if (acik?.kapak && ad !== "kapak") return kapagiKapat(ad, kur, gecis);
    const yeni = kur();
    if (yeni.kapak) return kapagiAc(yeni, gecis);
    if (acik?.kapak && derinlik > acik.derinlik) return kapagiOrt(yeni, gecis);

    const degistir = () => {
      acik?.kapandi?.();
      kok.replaceChildren(yeni.oge);
      temaUygula(yeni.oge.dataset.zemin);
      acik = yeni;
      yeni.acildi?.({ gecis });
    };

    if (gecis === "yok" || !document.startViewTransition || document.visibilityState !== "visible") return degistir();
    const bu = ++sira;
    html.dataset.gecis = gecis;
    document.startViewTransition(degistir).finished.finally(() => { if (bu === sira) delete html.dataset.gecis; });
  };
}

export function kenarSeridi(kenar, zemin) {
  return oge("div", { sinif: `kenar-seridi kenar-seridi-${kenar}`, "data-zemin": zemin, "aria-hidden": "true" });
}

// iOS bir kez baktığı öğenin rengine yeniden bakmaz: üstünü örten sayfa ya da kapak
// kalkınca durum çubuğu onun renginde kalırdı. Yeni bir öğe görünce yeniden bakar.
export function ustSeridiTazele() {
  for (const serit of document.querySelectorAll(".ekran > .kenar-seridi-ust")) serit.replaceWith(serit.cloneNode(false));
}

// `kaydirici` ayrıca döner: aşağı çekip yenileme onun kaydırma konumunu izler.
export function ekran({ sinif = "", zemin = "zemin", cubuk, icerik }) {
  const kaydirici = oge("div", { sinif: "kaydirici" }, oge("div", { sinif }, icerik));
  const cati = oge("div", { sinif: "ekran", "data-zemin": zemin }, manzara(), kaydirici, cubuk,
    kenarSeridi("ust", zemin), kenarSeridi("alt", zemin));
  if (!KAYDIRMA_EFEKTI) {
    kaydirici.addEventListener("scroll", () => cati.classList.toggle("kaydi", kaydirici.scrollTop > 36), { passive: true });
  }
  return { oge: cati, kaydirici };
}
