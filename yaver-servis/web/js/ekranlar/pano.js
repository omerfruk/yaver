// Telefon ile Mac arasında metin panosu. Hiçbir şey kendiliğinden okunmaz ya da yazılmaz:
// panoda parola olabilir. Her iş kullanıcının dokunuşuyla başlar; metin yalnızca bu ekranda,
// bellekte durur.

import { oge, ikon } from "../gorunum/dom.js";
import { dugme } from "../gorunum/bilesenler.js";
import { bildir } from "../gorunum/bildirim.js";

export const stiller = ["/stil/pano.css"];

// Servisin sınırı (internal/pano); aşan metin yola çıkmadan söylenir.
const AZAMI_BAYT = 1024 * 1024;

//   pano: navigator.clipboard; güvenli olmayan bağlamda ya da eski tarayıcıda yoktur
export function ekranBaslat({ govde, mac, istemci, pano = globalThis.navigator?.clipboard }) {
  let kapali = false;

  // ---- Mac'e gönder ----

  const alan = oge("textarea", {
    sinif: "pano-alan", rows: "3", placeholder: "Metni buraya yapıştır", "aria-label": "Mac’e gönderilecek metin",
    autocapitalize: "none", autocorrect: "off", spellcheck: "false", hidden: true,
  });
  const gonderNotu = notYeri();
  const gonderDugmesi = dugme({ metin: "Gönder", tur: "dugme-soluk dugme-kucuk", bas: gonder });

  // iOS panoyu okutmadan önce kendi "Yapıştır" onayını gösterir. Reddedilirse ya da pano
  // okunamıyorsa metin elle yapıştırılır.
  function alaniAc(metin) {
    alan.hidden = false;
    gonderNotu.yaz(metin, false);
  }

  async function telefonPanosu() {
    try {
      return await pano.readText();
    } catch {
      return null;
    }
  }

  async function gonder() {
    if (gonderDugmesi.disabled) return;
    gonderNotu.yaz("");
    let metin = alan.value;
    if (alan.hidden) {
      // Okuma dokunuşun içinde, başka hiçbir şey beklenmeden istenir; yoksa iOS reddeder.
      metin = await telefonPanosu();
      if (kapali) return;
      if (metin === null) return alaniAc("Pano okunamadı. Metni yukarıya yapıştır, sonra Gönder’e dokun.");
      if (!metin) return alaniAc("Telefonunun panosunda metin yok. Göndereceğin metni yukarıya yaz ya da yapıştır.");
    }
    if (!metin) return gonderNotu.yaz("Gönderilecek metin yok. Önce bir şey yaz ya da yapıştır.", true);
    if (new TextEncoder().encode(metin).length > AZAMI_BAYT) return gonderNotu.yaz("Metin çok uzun. En çok 1 MB metin gönderilebilir.", true);

    mesgul(gonderDugmesi, "Gönderiliyor…");
    try {
      await istemci.panoGonder(metin);
      // Gönderilen metin ekranda kalmaz.
      alan.value = "";
      bildir("Mac’ine gönderildi");
    } catch (h) {
      if (!kapali) gonderNotu.yaz(h.mesaj, true);
    } finally {
      mesgul(gonderDugmesi, null, "Gönder");
    }
    return undefined;
  }

  // ---- Mac'ten al ----

  let alinan = "";
  const metinKutusu = oge("div", { sinif: "pano-metin secilir", tabindex: "0", role: "textbox", "aria-readonly": "true", "aria-label": "Mac’ten alınan metin", hidden: true });
  const alNotu = notYeri();
  const alDugmesi = dugme({ metin: "Al", tur: "dugme-soluk dugme-kucuk", bas: al });
  const kopyalaDugmesi = dugme({ metin: "Kopyala", simge: "kopyala", tur: "dugme-soluk", bas: kopyala });
  kopyalaDugmesi.hidden = true;

  async function al() {
    if (alDugmesi.disabled) return;
    alNotu.yaz("");
    mesgul(alDugmesi, "Alınıyor…");
    try {
      alinan = await istemci.panoAl();
      if (kapali) return;
      metinKutusu.textContent = alinan;
    } catch (h) {
      alinan = "";
      metinKutusu.textContent = "";
      if (!kapali) alNotu.yaz(h.mesaj, true);
    } finally {
      mesgul(alDugmesi, null, "Al");
      metinKutusu.hidden = kopyalaDugmesi.hidden = alinan === "";
    }
  }

  // Telefonun panosuna yalnızca bu dokunuşla yazılır; alınan metin kendiliğinden kopyalanmaz.
  async function kopyala() {
    try {
      await pano.writeText(alinan);
      bildir("Kopyalandı");
    } catch {
      bildir("Kopyalanamadı, metni seçip kopyala", "hata");
    }
  }

  govde.append(
    oge("div", { sinif: "pano-kartlar" },
      kart({ simge: "gonder", ad: "Mac’e gönder", aciklama: "Telefonunda kopyaladığın metin Mac’ine gider.", eylem: gonderDugmesi }, alan, gonderNotu.oge),
      kart({ simge: "al", ad: "Mac’ten al", aciklama: "Mac’inde kopyaladığın metin burada görünür.", eylem: alDugmesi }, metinKutusu, kopyalaDugmesi, alNotu.oge)),
    oge("p", { sinif: "dip-not" }, `“${mac.ad}” ile bu telefon arasında. Pano kendiliğinden eşitlenmez, çünkü içinde parola olabilir.`));

  return {
    kapandi() {
      kapali = true;
      alinan = "";
      alan.value = "";
      metinKutusu.textContent = "";
    },
  };
}

function kart({ simge, ad, aciklama, eylem }, ...ek) {
  return oge("section", { sinif: "pano-karti cam-kart", "aria-label": ad },
    oge("div", { sinif: "pano-ust" },
      oge("span", { sinif: "satir-ikon" }, ikon(simge)),
      oge("div", { sinif: "pano-govde" }, oge("h2", { sinif: "pano-ad" }, ad), oge("p", { sinif: "pano-aciklama" }, aciklama)),
      eylem),
    ek);
}

// Kartın içindeki açıklama ya da hata satırı; hata olan yerinde durur ve yüksek sesle okunur.
function notYeri() {
  const yer = oge("p", { sinif: "pano-notu", hidden: true });
  return {
    oge: yer,
    yaz(metin, hatali = false) {
      yer.replaceChildren(...(metin ? [hatali && ikon("hata", "ikon-kucuk"), oge("span", {}, metin)].filter(Boolean) : []));
      yer.hidden = !metin;
      yer.classList.toggle("pano-hatasi", hatali);
      if (hatali) yer.setAttribute("role", "alert"); else yer.removeAttribute("role");
    },
  };
}

// Süren işte düğme ne beklendiğini yazar ve ikinci dokunuşu almaz.
function mesgul(dugmeOgesi, suren, olagan) {
  dugmeOgesi.disabled = suren !== null;
  dugmeOgesi.querySelector("span").textContent = suren ?? olagan;
}
