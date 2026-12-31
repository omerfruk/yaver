// Mac'teki ortak klasör: liste, indirme ve telefondan gönderme.

import { oge, ikon, gosterge } from "../gorunum/dom.js";
import { yuvarlakDugme, dugme, bosDurum } from "../gorunum/bilesenler.js";
import { menuAc } from "../gorunum/menu.js";
import { cocuklariEsitle } from "../gorunum/yerlestir.js";
import { adBol, turIkonu, dosyaAltYazisi, ilerlemeYaz, oran } from "../cekirdek/dosya.js";
import { yuklemeKuyruguKur } from "../cekirdek/yukleme-kuyrugu.js";

export const stiller = ["/stil/dosyalar.css"];

// Kuyruk ekrandan uzun yaşar: gönderme sürerken geri dönülürse dosya gitmeye devam eder,
// ekran yeniden açılınca kaldığı yerden görünür. Sayfa kapanırsa istek de kesilir; servis
// yarım dosyayı klasöre koymaz.
const kuyruklar = new Map();
function kuyrukAl(mac, istemci) {
  if (!kuyruklar.has(mac.dnsAdi)) kuyruklar.set(mac.dnsAdi, yuklemeKuyruguKur({ yukle: (ad, dosya, secenekler) => istemci.dosyaYukle(ad, dosya, secenekler) }));
  return kuyruklar.get(mac.dnsAdi);
}

// Gezinme olarak gidilir: `fetch` ile alınsaydı büyük video belleğe girerdi. Servis dosyayı
// ek olarak sunar, sayfa yerinde kalır.
function tarayiciylaIndir(adres, ad) {
  const bag = oge("a", { href: adres, download: ad, hidden: true });
  document.body.append(bag);
  bag.click();
  bag.remove();
}

export function ekranBaslat({ govde, cubuk, mac, istemci, kuyruk = kuyrukAl(mac, istemci), indir = tarayiciylaIndir }) {
  let dosyalar = null;   // null: henüz alınmadı
  let hata = null;
  let kapali = false;
  let istekNo = 0;
  let sonDurum = null;
  let sonDuzen = "";
  const yuklemeler = new Map();
  const satirlar = new Map();

  const liste = oge("ul", { sinif: "grup dosya-listesi", role: "list", "aria-label": "Dosyalar" });
  const durum = oge("div");
  const not = oge("p", { sinif: "dip-not" });
  // Fotoğraf seçici ile dosya seçici iOS'ta ayrı pencerelerdir; hangisinin açılacağını `accept` belirler.
  const secici = (accept) => oge("input", {
    type: "file", multiple: true, accept, hidden: true, tabindex: "-1", "aria-hidden": "true",
    olaylar: { change(o) { const secilen = [...(o.target.files ?? [])]; o.target.value = ""; if (secilen.length) kuyruk.ekle(secilen); } },
  });
  const fotografSecici = secici("image/*,video/*");
  const dosyaSecici = secici();
  const yenileDugmesi = yuvarlakDugme({ simge: "yenile", etiket: "Yenile", bas: () => yenile() });
  const ekleDugmesi = yuvarlakDugme({
    simge: "arti", etiket: "Mac’e Gönder",
    bas: () => menuAc(ekleDugmesi, [[
      { metin: "Fotoğraf Seç", simge: "gorsel", bas: () => fotografSecici.click() },
      { metin: "Dosya Seç", simge: "klasor", bas: () => dosyaSecici.click() },
    ]]),
  });
  cubuk.append(yenileDugmesi, ekleDugmesi);
  govde.append(liste, durum, not, fotografSecici, dosyaSecici);

  async function yenile() {
    const bu = ++istekNo;
    yenileDugmesi.setAttribute("aria-busy", "true");
    try {
      const gelen = await istemci.dosyalar();
      if (bu !== istekNo || kapali) return;
      [dosyalar, hata] = [gelen, null];
    } catch (h) {
      if (bu !== istekNo || kapali) return;
      hata = h;
    }
    yenileDugmesi.removeAttribute("aria-busy");
    ciz();
  }

  function ciz() {
    const isler = kuyruk.isler();
    sonDuzen = duzen(isler);
    for (const is of isler) {
      if (!yuklemeler.has(is.id)) yuklemeler.set(is.id, yuklemeSatiri(is));
      yuklemeler.get(is.id).guncelle();
    }
    for (const id of [...yuklemeler.keys()]) if (!isler.some((i) => i.id === id)) yuklemeler.delete(id);

    // Az önce giden dosya "Gönderildi" satırı dururken listede ikinci kez görünmesin.
    const bitenler = new Set(isler.filter((i) => i.hal === "bitti").map((i) => i.ad));
    const gorunen = hata ? [] : (dosyalar ?? []).filter((d) => !bitenler.has(d.ad));
    const anahtarlar = new Set();
    const dosyaOgeleri = gorunen.map((d) => {
      // Aynı dosya yeniden kurulmaz: hata yazısı ve bekleyen indirme yerinde kalır.
      const anahtar = JSON.stringify([d.ad, d.boyut, d.degisim]);
      anahtarlar.add(anahtar);
      if (!satirlar.has(anahtar)) satirlar.set(anahtar, dosyaSatiri(d));
      return satirlar.get(anahtar);
    });
    for (const a of [...satirlar.keys()]) if (!anahtarlar.has(a)) satirlar.delete(a);
    cocuklariEsitle(liste, [...isler.map((i) => yuklemeler.get(i.id).oge), ...dosyaOgeleri]);
    liste.hidden = liste.children.length === 0;

    const yeniDurum = hata ? `hata ${hata.mesaj}` : dosyalar === null ? "bekliyor" : liste.hidden ? "bos" : "";
    if (yeniDurum !== sonDurum) {
      sonDurum = yeniDurum;
      durum.replaceChildren(...durumOgesi());
    }
    // Boş durum ve hata klasörü zaten anlatır; altında ikinci bir açıklama durmaz.
    not.hidden = yeniDurum !== "";
    not.textContent = kuyruk.surenVarMi()
      ? "Gönderme bitene dek Yaver’i açık tut. Telefon kilitlenirse ya da sayfa kapanırsa gönderme yarıda kalır."
      : `Dosyalar “${mac.ad}” üzerinde, İndirilenler > Yaver klasöründe durur. Silmek için Mac’ini kullan.`;
  }

  function durumOgesi() {
    if (hata) {
      return [bosDurum({
        kart: true, simge: "hata", baslik: "Dosyalar alınamadı", metin: hata.mesaj,
        eylem: dugme({ metin: "Yeniden Dene", tur: "dugme-soluk", bas: () => yenile() }),
      })];
    }
    if (dosyalar === null) return [oge("div", { sinif: "itilen-bekleme" }, gosterge())];
    if (!liste.hidden) return [];
    return [bosDurum({
      kart: true, simge: "klasor", baslik: "Henüz dosya yok", metin: "Telefonundan gönderdiklerin ve Mac’inde İndirilenler > Yaver klasörüne koydukların burada görünür.",
      eylem: dugme({ metin: "Dosya Seç", tur: "dugme-soluk", bas: () => dosyaSecici.click() }),
    })];
  }

  // İlerleme saniyede birçok kez gelir; satırların yeri değişmediyse yalnızca yazılar güncellenir.
  const duzen = (isler) => isler.map((i) => `${i.id}:${i.hal}`).join(",");
  function yuklemeDegisti() {
    if (kapali) return;
    const isler = kuyruk.isler();
    if (duzen(isler) !== sonDuzen) return ciz();
    for (const is of isler) yuklemeler.get(is.id)?.guncelle();
    return undefined;
  }

  function yuklemeSatiri(is) {
    const ad = adOgesi(is.ad);
    const simge = oge("span", { sinif: "satir-ikon" });
    const cizgi = oge("div", { sinif: "ilerleme", role: "progressbar", "aria-valuemin": "0", "aria-valuemax": "100", "aria-label": "Gönderiliyor" },
      oge("div", { sinif: "ilerleme-dolgu" }));
    const alt = oge("div", { sinif: "satir-alt" });
    const yeniden = dugme({ metin: "Yeniden Gönder", tur: "dugme-soluk dugme-kucuk", bas: () => kuyruk.yeniden(is.id) });
    const birak = oge("button", { type: "button", sinif: "yukleme-birak", olaylar: { click: () => kuyruk.vazgec(is.id) } }, ikon("kapat"));
    const kutu = oge("div", { sinif: "satir satir-iki yukleme" }, simge, oge("span", { sinif: "satir-govde" }, ad.oge, cizgi, alt, yeniden), birak);
    let sonHal = "";

    function guncelle() {
      if (sonHal !== is.hal) {
        sonHal = is.hal;
        kutu.dataset.hal = is.hal;
        simge.replaceChildren(is.hal === "bitti" ? ikon("onay") : ikon(turIkonu(is.ad)));
        ad.yaz(is.ad);
        cizgi.hidden = is.hal !== "gidiyor";
        yeniden.hidden = !(is.hal === "kesildi" && is.yeniden);
        birak.hidden = is.hal === "bitti";
        birak.setAttribute("aria-label", is.hal === "kesildi" ? "Listeden Kaldır" : "Vazgeç");
        alt.classList.toggle("satir-hata", is.hal === "kesildi" && !is.yeniden);
      }
      const giden = oran(is.giden, is.boyut);
      cizgi.style.setProperty("--ilerleme", String(giden));
      cizgi.setAttribute("aria-valuenow", String(Math.round(giden * 100)));
      alt.textContent = {
        bekliyor: "Sırada",
        gidiyor: ilerlemeYaz(is.giden, is.boyut),
        bitti: "Gönderildi",
        kesildi: is.yarida ? "Yarıda kaldı" : is.mesaj,
      }[is.hal];
    }
    return { oge: oge("li", {}, kutu), guncelle };
  }

  function dosyaSatiri(d) {
    const altYazi = dosyaAltYazisi(d);
    const alt = oge("div", { sinif: "satir-alt" }, altYazi);
    const son = oge("span", { sinif: "satir-son" }, ikon("indir"));
    let mesgul = false;
    const satir = oge("button", { type: "button", sinif: "satir satir-iki dosya-satiri", olaylar: { click: bas } },
      oge("span", { sinif: "satir-ikon" }, ikon(turIkonu(d.ad))),
      oge("span", { sinif: "satir-govde" }, adOgesi(d.ad).oge, alt),
      son);

    function altYaz(metin, hatali) {
      alt.textContent = metin;
      alt.classList.toggle("satir-hata", hatali);
      // Ekran okuyucu satırı tek cümle okur; ne olacağı sonda söylenir.
      satir.setAttribute("aria-label", hatali ? `${d.ad}, ${metin}` : `${d.ad}, ${metin}, indir`);
    }
    altYaz(altYazi, false);

    // Bilet tek kullanımlıktır: her dokunuş yenisini ister, eskisi saklanmaz.
    async function bas() {
      if (mesgul) return;
      mesgul = true;
      altYaz(altYazi, false);
      son.replaceChildren(gosterge());
      try {
        const adres = await istemci.indirmeAdresiAl(d.ad);
        if (!kapali) indir(adres, d.ad);
      } catch (h) {
        altYaz(h.mesaj, true);
      } finally {
        mesgul = false;
        son.replaceChildren(ikon("indir"));
      }
    }
    return oge("li", {}, satir);
  }

  // Öne gelince liste tazelenir: arada Mac'te klasöre dosya konmuş olabilir.
  const gorundu = () => { if (document.visibilityState === "visible" && !kapali) yenile(); };
  document.addEventListener("visibilitychange", gorundu);
  kuyruk.dinle({ degisti: yuklemeDegisti, bitti: () => { if (!kapali) yenile(); } });
  ciz();
  yenile();

  return {
    kapandi() {
      kapali = true;
      kuyruk.dinle(null);
      document.removeEventListener("visibilitychange", gorundu);
    },
  };
}

// Uzun ad ortadan kırpılır: baş taraf daralır, son harfler ve uzantı yerinde kalır.
function adOgesi(ad) {
  const bas = oge("span", { sinif: "dosya-ad-bas" });
  const son = oge("span", { sinif: "dosya-ad-son" });
  const yaz = (yeni) => { [bas.textContent, son.textContent] = adBol(yeni); };
  yaz(ad);
  return { oge: oge("span", { sinif: "satir-ad dosya-ad" }, bas, son), yaz };
}
