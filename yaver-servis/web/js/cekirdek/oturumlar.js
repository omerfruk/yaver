// Mac'teki terminal oturumları: ad kuralı, sıralama, satır yazıları ve terminale girince
// nereye gidileceği. İstekleri istemci.js atar.

import { neZaman } from "./zaman.js";

// Servistekiyle aynı kural (internal/terminal, AdGecerli). Asıl denetim oradadır; burada
// yalnızca yanlış ad yola çıkmadan söylenir.
const AZAMI_AD = 32;
const HARFLER = /^[A-Za-z0-9_-]+$/;

export const oturumAdiGecerli = (ad) => typeof ad === "string" && ad.length <= AZAMI_AD && HARFLER.test(ad) && !ad.startsWith("-");

// Kullanıcıya gösterilecek neden; ad kullanılabiliyorsa null.
export function oturumAdiHatasi(ad, oturumlar = []) {
  if (!ad) return "Oturuma bir ad yaz.";
  if (ad.startsWith("-")) return "Ad tireyle başlayamaz.";
  if (!HARFLER.test(ad)) return "Türkçe harf ve boşluk olmadan harf, rakam, tire ya da alt çizgi kullan.";
  if (ad.length > AZAMI_AD) return `Ad en çok ${AZAMI_AD} harf olabilir.`;
  if (oturumlar.some((o) => o.ad === ad)) return "Bu adda bir oturum zaten var. Başka bir ad yaz.";
  return null;
}

// Servisin adsız istekte verdiği adla aynıdır (internal/servis, siradakiOturumAdi).
export function oturumAdiOner(oturumlar) {
  const adlar = new Set(oturumlar.map((o) => o.ad));
  for (let no = 1; ; no++) if (!adlar.has(`oturum-${no}`)) return `oturum-${no}`;
}

// Servisin yanıtındaki oturum → arayüzün kullandığı biçim. Adı kurala uymayan oturuma
// bağlanılamaz; servis de onu listelemez.
export function oturumCoz(ham) {
  if (!oturumAdiGecerli(ham?.ad)) return null;
  const acilis = Date.parse(ham.olusturma);
  const hareket = Date.parse(ham.hareket);
  return {
    ad: ham.ad,
    kimlik: typeof ham.kimlik === "string" && ham.kimlik ? ham.kimlik : null,
    acilis: Number.isFinite(acilis) ? acilis : null,
    // Eski Yaver son hareketi bildirmez.
    hareket: Number.isFinite(hareket) ? hareket : null,
    bagli: Number.isInteger(ham.bagli) ? ham.bagli : 0,
    pencere: Number.isInteger(ham.pencere) ? ham.pencere : 1,
    bizim: ham.bizim === true,
  };
}

// Şu an bir yerde açık olanlar üstte, gerisi yeniden eskiye.
export function oturumlariSirala(oturumlar) {
  return [...oturumlar].sort((a, b) => (b.bagli > 0) - (a.bagli > 0) || (b.acilis ?? 0) - (a.acilis ?? 0) || a.ad.localeCompare(b.ad));
}

// Servis başkasının açtığı oturumu bitirmeyi zaten reddeder; o satırda düğme hiç görünmez.
export const bitirilebilir = (oturum) => oturum?.bizim === true;
// Kimlik bildirmeyen eski Yaver ad da değiştiremez.
export const adVerilebilir = (oturum) => bitirilebilir(oturum) && Boolean(oturum.kimlik);

export function oturumAltYazisi(oturum, simdi = Date.now()) {
  const parcalar = [];
  if (oturum.bagli > 0) parcalar.push("Şu an açık");
  else if (oturum.acilis !== null) parcalar.push(`Açılış: ${neZaman(oturum.acilis, simdi)}`);
  if (oturum.pencere > 1) parcalar.push(`${oturum.pencere} pencere`);
  return parcalar.join(" · ");
}

// Terminale girilince ilk adım. Seçilecek bir şey yoksa liste gösterilmez.
//   kalinan: sayfa bellekten atılıp yeniden yüklendiyse o an açık olan oturum
export function ilkAdim({ tmux, oturumlar }, kalinan = null) {
  if (!tmux) return { tur: "kabuk" };
  if (kalinan && oturumlar.some((o) => o.ad === kalinan)) return { tur: "oturum", ad: kalinan };
  if (oturumlar.length === 0) return { tur: "yeni" };
  return oturumlar.length === 1 ? { tur: "oturum", ad: oturumlar[0].ad } : { tur: "liste" };
}
