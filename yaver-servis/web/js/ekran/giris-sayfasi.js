// Mac'e giriş sayfası. Gerçek bir <form>'dur: iOS parola yöneticisi alanları tanısın ve
// doldursun. Parola telefonda saklanmaz; "Bu Mac'te hatırla" açıksa Mac kendi Anahtar
// Zinciri'nde saklar ve sayfa bir daha açılmaz.

import { oge, ikon, gosterge } from "../gorunum/dom.js";
import { kaydirmadanAcilir, kaydirmadanOdakla } from "../gorunum/alan.js";
import { sayfaAc } from "../gorunum/sayfa.js";

const UZUN_BEKLEME = 5000;

//   gonder(ad, parola, hatirla)   "Bağlan"a basıldı
//   vazgecildi()         sayfayı kullanıcı kapattı
export function girisSayfasi({ baslik, gonder, vazgecildi }) {
  let bizKapattik = false;
  let sorulduMu = false;
  let sayac = null;

  // Alanların `name`'i yoktur: gönderme olayı bir hata yüzünden durdurulamasa bile tarayıcının
  // yollayacağı istekte parola bulunmaz.
  const ad = oge("input", {
    id: "giris-ad", type: "text", autocomplete: "username", inputmode: "text", enterkeyhint: "next",
    autocapitalize: "none", autocorrect: "off", spellcheck: "false",
  });
  const parola = oge("input", {
    id: "giris-parola", type: "password", autocomplete: "current-password", enterkeyhint: "go",
    autocapitalize: "none", autocorrect: "off", spellcheck: "false", "aria-describedby": "giris-hatasi",
  });
  const goz = oge("button", {
    type: "button", sinif: "giris-goz", "aria-label": "Parolayı göster", "aria-pressed": "false",
    // Odak alanda kalır, klavye inmez.
    olaylar: { pointerdown: (o) => o.preventDefault(), click: () => parolayiGoster(parola.getAttribute("type") === "password") },
  }, ikon("goz"));
  // Sistem anahtarı (iOS 17.4+); bütün satır etiketidir. Konumu gönderince geçerli olur.
  const hatirla = oge("input", { id: "giris-hatirla", type: "checkbox", switch: true, "aria-describedby": "giris-notu", olaylar: { change: notuYaz } });
  const hatirlaSatiri = oge("label", { sinif: "satir giris-hatirla", for: "giris-hatirla" }, oge("span", { sinif: "satir-govde" }, "Bu Mac’te hatırla"), hatirla);
  const hata = oge("div", { sinif: "giris-hatasi", id: "giris-hatasi", role: "alert" });
  const not = oge("p", { sinif: "dip-not", id: "giris-notu" });
  const bagla = oge("button", { type: "submit", sinif: "dugme dugme-birincil" });
  const form = oge("form", { method: "post", sinif: "giris", novalidate: true, olaylar: { submit: gonderildi } },
    oge("div", { sinif: "grup" }, alanSatiri("Kullanıcı adı", ad), alanSatiri("Parola", parola, goz), hatirlaSatiri), hata, not, bagla);
  let bekleniyor = false;

  // Parolanın nereye gideceği anahtarın konumuna göre söylenir.
  function notuYaz() {
    if (bekleniyor) not.textContent = "Mac’inden yanıt bekleniyor…";
    else if (hatirla.checked) not.textContent = "Parolan Mac’inin Anahtar Zinciri’nde saklanır, telefonda tutulmaz. Bir daha sorulmaz.";
    else not.textContent = "Parolan saklanmaz, her bağlanışta sorulur.";
  }

  function parolayiGoster(acik) {
    parola.setAttribute("type", acik ? "text" : "password");
    goz.setAttribute("aria-pressed", String(acik));
    goz.replaceChildren(ikon(acik ? "goz-kapali" : "goz"));
  }

  function mesgulYaz(mesgul) {
    clearTimeout(sayac);
    bagla.setAttribute("aria-busy", String(mesgul));
    bagla.replaceChildren(...(mesgul ? [gosterge(), oge("span", {}, "Bağlanıyor…")] : [oge("span", {}, "Bağlan")]));
    bekleniyor = false;
    notuYaz();
    // Art arda yanlış denemeden sonra Mac yanıtı bilerek geciktirir; donmuş sanılmasın.
    if (mesgul) sayac = setTimeout(() => { bekleniyor = true; notuYaz(); }, UZUN_BEKLEME);
  }

  function gonderildi(olay) {
    olay.preventDefault();
    if (bagla.getAttribute("aria-busy") === "true") return;
    if (!ad.value.trim()) return kaydirmadanOdakla(ad);
    if (!parola.value) return kaydirmadanOdakla(parola);
    // Görünür bırakılan alanı iOS parola saymaz, kaydetmeyi önermez.
    parolayiGoster(false);
    hataYaz(null);
    mesgulYaz(true);
    gonder(ad.value, parola.value, hatirla.checked === true);
  }

  function hataYaz(metin) {
    hata.replaceChildren(...(metin ? [ikon("hata", "ikon-kucuk"), oge("span", {}, metin)] : []));
    parola.setAttribute("aria-invalid", String(Boolean(metin)));
  }

  for (const alan of [ad, parola]) kaydirmadanAcilir(alan);
  // Yatayda klavyeden kalan yere sayfanın tamamı sığmaz; yazılan alan içeride kaydırılır.
  const gorunurKil = () => [ad, parola].find((a) => a === document.activeElement)?.scrollIntoView({ block: "center" });
  window.visualViewport?.addEventListener("resize", gorunurKil);
  form.addEventListener("focusin", gorunurKil);

  mesgulYaz(false);
  const sayfa = sayfaAc({
    baslik, icerik: form,
    dolu: () => Boolean(parola.value),
    kapaninca() {
      clearTimeout(sayac);
      window.visualViewport?.removeEventListener("resize", gorunurKil);
      if (!bizKapattik) vazgecildi();
    },
  });

  return {
    sor({ ad: bilinen, hatirla: acik, hata: metin }) {
      if (bilinen) ad.value = bilinen;
      // Kullanıcının bu sayfada değiştirdiği konum, yanlış parola yüzünden geri dönmez.
      if (!sorulduMu) hatirla.checked = acik;
      sorulduMu = true;
      mesgulYaz(false);
      hataYaz(metin);
      if (metin) parola.value = "";
      kaydirmadanOdakla(ad.value ? parola : ad);
      gorunurKil();
      if (metin) hata.scrollIntoView({ block: "nearest" });
    },
    kapat() { bizKapattik = true; parola.blur(); ad.blur(); sayfa.kapat(); },
  };
}

function alanSatiri(etiket, alan, son) {
  return oge("div", { sinif: "satir giris-satiri" }, oge("label", { for: alan.getAttribute("id") }, etiket), alan, son);
}
