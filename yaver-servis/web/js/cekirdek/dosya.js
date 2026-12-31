// Ortak klasörün saf kuralları: dosya adı, boyut ve zaman yazıları, indirme adresi.

// Servisin sınırlarıyla aynıdır (internal/dosya): aşan ad ya da dosya orada reddedilir.
export const AZAMI_BOYUT = 2 * 1024 ** 3;
const AZAMI_AD_BAYTI = 255;
const AZAMI_UZANTI_BAYTI = 32;
const YEDEK_AD = "dosya";

// Denetim ve biçim karakterleri (birleşik emojiyi tutan ZWJ dahil), satır ayırıcılar ve
// eşi olmayan vekil kod birimleri. Sonuncusu adresi kodlarken hata fırlatırdı.
const YASAK = /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Cs}]/gu;
const BASTAKI = /^[.\p{White_Space}]+/u;
const SONDAKI = /[.\p{White_Space}]+$/u;
const kodlayici = new TextEncoder();
const bayt = (metin) => kodlayici.encode(metin).length;

// Telefonun verdiği adı servisin kabul edeceği hâle getirir. Reddedilecek bir adla gigabaytlık
// video yola çıkmasın diye göndermeden önce çağrılır.
export function adAyikla(ham) {
  const temiz = String(ham ?? "").normalize("NFC").replace(/[/\\]/g, "-").replace(YASAK, "")
    .replace(BASTAKI, "").replace(SONDAKI, "");
  let [govde, uzanti] = uzantiAyir(temiz);
  // Uzantı korunur: Mac dosyayı onunla tanır.
  const harfler = Array.from(govde);
  while (harfler.length && bayt(harfler.join("")) + bayt(uzanti) > AZAMI_AD_BAYTI) harfler.pop();
  govde = harfler.join("").replace(SONDAKI, "");
  return (govde || YEDEK_AD) + uzanti;
}

function uzantiAyir(ad) {
  const nokta = ad.lastIndexOf(".");
  if (nokta <= 0) return [ad, ""];
  const uzanti = ad.slice(nokta);
  if (bayt(uzanti) > AZAMI_UZANTI_BAYTI || /\p{White_Space}/u.test(uzanti)) return [ad, ""];
  return [ad.slice(0, nokta), uzanti];
}

// Uzun ad ortadan kırpılır; sonu (uzantı ve ayırt eden son harfler) hep görünür.
const SON_HARF = 7;
export function adBol(ad) {
  const harfler = Array.from(String(ad));
  if (harfler.length <= SON_HARF * 2) return [harfler.join(""), ""];
  return [harfler.slice(0, -SON_HARF).join(""), harfler.slice(-SON_HARF).join("")];
}

const TURLER = {
  gorsel: ["jpg", "jpeg", "png", "heic", "heif", "gif", "webp", "tif", "tiff", "bmp", "svg", "raw", "dng"],
  video: ["mov", "mp4", "m4v", "avi", "mkv", "webm", "hevc"],
  arsiv: ["zip", "gz", "tgz", "tar", "rar", "7z", "bz2", "xz", "dmg", "pkg"],
};
export function turIkonu(ad) {
  const uzanti = String(ad).split(".").pop().toLowerCase();
  return Object.keys(TURLER).find((tur) => TURLER[tur].includes(uzanti)) ?? "dosya";
}

const BIRIMLER = ["bayt", "KB", "MB", "GB"];
const sayi = (deger, kesir) => new Intl.NumberFormat("tr", { minimumFractionDigits: kesir, maximumFractionDigits: 1 }).format(deger);
function basamak(boyut) {
  let b = 0;
  // 999,96 KB "1.000 KB" diye yazılmasın.
  while (b < BIRIMLER.length - 1 && Math.round(boyut / 1000 ** b * 10) / 10 >= 1000) b += 1;
  return b;
}

// Finder gibi onluk birimler: "24,1 MB".
export function boyutYaz(boyut) {
  if (!Number.isFinite(boyut) || boyut < 0) return "";
  const b = basamak(boyut);
  return `${sayi(boyut / 1000 ** b, 0)} ${BIRIMLER[b]}`;
}

// "8,2 / 24,1 MB": ikisi de toplamın biriminde, kesir sabit; yazı ilerlerken titremez.
export function ilerlemeYaz(giden, toplam) {
  const b = basamak(toplam);
  const kesir = b === 0 ? 0 : 1;
  return `${sayi(Math.min(giden, toplam) / 1000 ** b, kesir)} / ${sayi(toplam / 1000 ** b, kesir)} ${BIRIMLER[b]}`;
}

export const oran = (giden, toplam) => (toplam > 0 ? Math.min(1, Math.max(0, giden / toplam)) : 0);

const iki = (n) => String(n).padStart(2, "0");
// Dosyanın değişme zamanı: "bugün 14.20", "dün 18.40", "12 Aralık".
export function degisimYaz(an, simdi = Date.now()) {
  const o = new Date(an), b = new Date(simdi);
  if (Number.isNaN(o.getTime())) return "";
  const gunBasi = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const gun = Math.round((gunBasi(b) - gunBasi(o)) / 86_400_000);
  const saat = `${iki(o.getHours())}.${iki(o.getMinutes())}`;
  if (gun === 0) return `bugün ${saat}`;
  if (gun === 1) return `dün ${saat}`;
  const yil = o.getFullYear() === b.getFullYear() ? undefined : "numeric";
  return new Intl.DateTimeFormat("tr", { day: "numeric", month: "long", year: yil }).format(o);
}

export const dosyaAltYazisi = (dosya, simdi) => [boyutYaz(dosya.boyut), degisimYaz(dosya.degisim, simdi)].filter(Boolean).join(" · ");

// Servisin liste öğesi; tanınmayan biçim listeyi bozmasın diye atılır.
export function dosyaCoz(ham) {
  if (!ham || typeof ham.ad !== "string" || !ham.ad) return null;
  return { ad: ham.ad, boyut: Number.isFinite(ham.boyut) ? ham.boyut : NaN, degisim: typeof ham.degisim === "string" ? ham.degisim : "" };
}

// Tarayıcı bu adrese kendisi gider, başlık ekleyemez; yetki tek kullanımlık bilettedir.
export function indirmeAdresi(taban, ad, bilet) {
  return `${taban}/api/dosyalar/${encodeURIComponent(ad)}?bilet=${encodeURIComponent(bilet)}`;
}
