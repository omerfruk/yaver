// Bir ajana ya da pencereye dokununca: ne olduğu ve onu Mac'in ekranında açan düğme. Yanıtı kullanıcı
// orada verir.

import { oge, ikon, gosterge } from "./dom.js";
import { dugme, grup } from "./bilesenler.js";
import { sayfaAc } from "./sayfa.js";
import { ajanKarosu } from "./ajan-satiri.js";
import { ajanSuresi, durumBilgisi, programAdi } from "../cekirdek/ajanlar.js";

// Orca'nın telefondaki uygulaması. Ajanın kendisine gidilemez: oradaki adres, uygulamanın Mac'e
// telefonda verdiği kimlikle başlar ve o kimliği Mac bilmez.
const ORCA_UYGULAMASI = "orca://";

const bilgi = (ad, deger) => oge("div", { sinif: "satir bilgi-satiri" }, oge("span", { sinif: "satir-ad" }, ad), oge("span", { sinif: "bilgi-degeri secilir" }, deger));

//   goster()    Mac'te ajanı ya da pencereyi öne getirir; olmazsa `mesaj`lı hata fırlatır
//   ekranAc     o Mac'in ekranını açar; Mac'in ekranı kapalıysa null
//   dugmeAdi    ekran açılamıyorsa düğmede yazacak
function acmaSayfasi({ baslik, ust, goster, ekranAc, dugmeAdi, dugmeSimgesi, alt = [], notu }) {
  const hata = oge("p", { sinif: "alan-hatasi", role: "alert" });
  const ac = dugme({ metin: ekranAc ? "Ekranda Aç" : dugmeAdi, simge: ekranAc ? "ekran" : dugmeSimgesi, tur: "dugme-birincil", bas: gec });
  const eskiIcerik = [...ac.children];
  let mesgul = false;
  let kapandi = false;

  async function gec() {
    if (mesgul) return;
    mesgul = true;
    hata.replaceChildren();
    ac.setAttribute("aria-busy", "true");
    ac.replaceChildren(gosterge(), oge("span", {}, "Açılıyor…"));
    try {
      await goster();
      // Kullanıcı beklerken sayfayı kapattıysa ekranı istemiyordur.
      if (kapandi) return;
      sayfa.kapat();
      ekranAc?.();
    } catch (h) {
      hata.replaceChildren(ikon("hata", "ikon-kucuk"), oge("span", {}, h.mesaj));
      mesgul = false;
      ac.removeAttribute("aria-busy");
      ac.replaceChildren(...eskiIcerik);
    }
  }

  const sayfa = sayfaAc({
    baslik,
    kapaninca: () => { kapandi = true; },
    icerik: [...ust, ac, hata, ...alt, oge("p", { sinif: "dip-not" }, notu)],
  });
  return sayfa;
}

const EKRAN_KAPALI = "Ekranı buradan açmak için o Mac’te Ekran Paylaşma’yı aç.";

export function ajanSayfasi({ ajan, goster, ekranAc }) {
  const { metin } = durumBilgisi(ajan.durum);
  const sure = ajanSuresi(ajan);
  const orcada = ajan.kaynak === "orca";
  const olan = orcada ? "O Mac’te Orca bu ajanın çalışma alanına geçer" : "O Mac’te ajanın penceresi öne gelir";
  return acmaSayfasi({
    baslik: ajan.baslik, goster, ekranAc, dugmeAdi: orcada ? "Orca’da Göster" : "Mac’te Göster", dugmeSimgesi: "ajan-soru",
    ust: [
      oge("div", { sinif: "ajan-ozeti" }, ajanKarosu(ajan).oge, oge("span", { sinif: `ajan-durumu ajan-yazi-${ajan.durum}` }, sure ? `${metin} · ${sure}` : metin)),
      grup([programAdi(ajan.program) && bilgi("Program", programAdi(ajan.program)), bilgi("Mac", ajan.mac.ad), ajan.proje && bilgi("Proje", ajan.proje), ajan.dal && bilgi("Dal", ajan.dal)].filter(Boolean), "Ajan"),
      ajan.mesaj && oge("div", { sinif: "ajan-mesaji" }, oge("h3", {}, "Son mesajı"), oge("p", { sinif: "secilir" }, ajan.mesaj)),
    ],
    alt: [ajan.orcaTelefonda && oge("a", { sinif: "dugme dugme-ikincil", href: ORCA_UYGULAMASI }, "Orca Uygulamasını Aç")],
    notu: [ekranAc ? `${olan}, sonra ekranı burada açılır.` : `${olan}. ${EKRAN_KAPALI}`, ajan.orcaTelefonda && "Orca uygulamasında ajanı listeden seç."].filter(Boolean).join(" "),
  });
}

// İçini dışarıya vermeyen uygulamadaki terminal: Mac'te öne getirilip ekranı açılır.
//   terminal   bkz. cekirdek/acik-terminaller.js
export function pencereSayfasi({ terminal: t, goster, ekranAc }) {
  const sure = ajanSuresi({ zaman: t.zaman, durum: null });
  const olan = `O Mac’te ${t.uygulama} öne gelir`;
  return acmaSayfasi({
    baslik: t.ad, goster, ekranAc, dugmeAdi: "Mac’te Göster", dugmeSimgesi: "terminal",
    ust: [grup([
      bilgi("Mac", t.mac.ad), bilgi("Uygulama", t.uygulama), t.program && bilgi("Program", t.program), t.klasor && bilgi("Klasör", t.klasor),
      bilgi("Son hareket", sure ? `${sure} önce` : "Şimdi"),
    ].filter(Boolean), "Terminal")],
    notu: `${ekranAc ? `${olan}, sonra ekranı burada açılır.` : `${olan}. ${EKRAN_KAPALI}`} Terminali Yaver’den açarsan telefonda da kaldığın yerden sürer.`,
  });
}
