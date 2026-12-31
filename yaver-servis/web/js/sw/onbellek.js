// Service worker'ın kararları ve önbellek düzeni. Tarayıcı nesneleri dışarıdan verilir,
// böylece `node --test` ile sınanır.
//
// Güncelleme düzeni: arayüz bütün hâlinde saklanır ("sürüm" = tek bir önbellek). Dosya dosya
// tazelenseydi eski bir modül yeni bir modülle birlikte çalışabilirdi. Sayfa her açılışta
// önbellekten gelir; arkada her dosya ETag'iyle sorulur, biri bile değiştiyse YENİ bir
// önbellek kurulur ve ancak tamamlanınca, bir sonraki açılışta devreye girer. Yarıda kalan
// kurulum silinir. Dosya listesi elle tutulmaz: index.html'den başlayıp içe aktarmaları
// izleyerek bulunanlar çekirdektir ve kurulumda iner. `import(…)` ile sonradan açılanlar
// (js/ekranlar/kayit.js, ucuncu-taraf/) ilk istendiğinde saklanır.

const DURUM_ONBELLEGI = "yaver-durum";
const DURUM_KAYDI = "/_durum";
const KABUK_ONEKI = "yaver-kabuk-";
const DOSYA = /^\/(?:[A-Za-z0-9._-]+\/)*[A-Za-z0-9._-]+\.(?:html|js|mjs|css|json|webmanifest|svg|png|ico|woff2|wasm|txt|md)$/;

// "karisma": istek service worker yokmuş gibi ağa gider. Kuşkuda kalınan her şey buraya düşer.
export function istekSinifi({ yontem, adres, kip, menzil = false }, kok) {
  let a;
  try { a = new URL(adres); } catch { return "karisma"; }
  if (yontem !== "GET" || a.origin !== kok || menzil) return "karisma";
  // Yanıtlar kişiye ve ana özeldir; bayat bir durum ya da bilet saklanmaz.
  if (/^\/(?:api|ws)(?:\/|$)/.test(a.pathname)) return "karisma";
  if (a.pathname === "/" || a.pathname === "/index.html") return "kabuk";
  if (kip === "navigate" || a.pathname === "/sw.js") return "karisma";
  return DOSYA.test(a.pathname) ? "dosya" : "karisma";
}

const topla = (metin, kaliplar) => kaliplar.flatMap((k) => [...metin.matchAll(k)].map((m) => m[1]));
const ETIKETLER = [/<(?:link|script|img)\b[^>]*?\s(?:href|src)="([^"]+)"/g];
// Dinamik `import(…)` parantez içerdiği için uymaz; öyle açılanlar çekirdek değildir.
const ICE_AKTARMALAR = [/\b(?:import|export)\b[^"'();]*?\bfrom\s*["']([^"']+)["']/g, /(?:^|[;\n])\s*import\s*["']([^"']+)["']/g];
// Betiğin kendi yüklediği durağan dosya: "/ikonlar.svg" gibi tam yazılmış yol.
const YOLLAR = [/["'](\/[A-Za-z0-9._/-]+\.(?:svg|png|css|json|woff2|wasm))["']/g];
// Program simgelerinin listesi (gorunum/program-simgesi.js). Simgeler de çekirdektedir: Mac kapalıyken
// açılan sayfa, listede adı geçen bir simgeyi boş göstermesin.
const LOGOLAR = "/logolar.json";
const icindeBagVar = (yol) => yol === "/" || yol === LOGOLAR || /\.m?js$/.test(yol);

// Bir dosyanın istediği aynı kaynaklı öbür dosyalar.
export function bagliDosyalar(yol, metin) {
  let ham = [];
  if (yol === "/" || yol.endsWith(".html")) ham = topla(metin, ETIKETLER);
  else if (yol === LOGOLAR) ham = topla(metin, [/"([^"]+)"/g]).map((d) => `/logolar/${d}`);
  else if (/\.m?js$/.test(yol)) ham = [...topla(metin, ICE_AKTARMALAR).filter((y) => /^[./]/.test(y)), ...topla(metin, YOLLAR)];
  const yollar = ham.flatMap((y) => {
    try {
      const a = new URL(y, `https://kok${yol}`);
      return a.host === "kok" && istekSinifi({ yontem: "GET", adres: a.href }, a.origin) === "dosya" ? [a.pathname] : [];
    } catch { return []; }
  });
  return [...new Set(yollar)];
}

const gecerli = (yanit) => yanit.status === 200 && !yanit.redirected && yanit.type !== "opaque" && yanit.type !== "opaqueredirect";

export function kabukKur({ onbellekler, getir, kok, bildir = () => {} }) {
  let suren = null;
  const yolu = (istek) => new URL(istek.url ?? istek, kok).pathname;

  async function durumOku() {
    const kayit = await (await onbellekler.open(DURUM_ONBELLEGI)).match(DURUM_KAYDI);
    return kayit ? kayit.json() : { sayac: 0, etkin: null, bekleyen: null };
  }
  async function durumYaz(durum) {
    await (await onbellekler.open(DURUM_ONBELLEGI)).put(DURUM_KAYDI, new Response(JSON.stringify(durum)));
  }

  async function artiklariSil(durum) {
    for (const ad of await onbellekler.keys()) {
      if (ad.startsWith(KABUK_ONEKI) && ad !== durum.etkin && ad !== durum.bekleyen) await onbellekler.delete(ad);
    }
  }

  // Yeni sürüm yalnızca sayfa yeniden açılırken devreye girer; açık sayfanın sonradan
  // istediği modüller başladığı sürümden gelmeye devam eder.
  async function kabuguVer(istek) {
    let durum = await durumOku();
    if (durum.bekleyen) {
      durum = { ...durum, etkin: durum.bekleyen, bekleyen: null };
      await durumYaz(durum);
      await artiklariSil(durum);
    }
    const sakli = durum.etkin && await (await onbellekler.open(durum.etkin)).match("/");
    return sakli || getir(istek);
  }

  async function dosyaVer(istek) {
    const { etkin } = await durumOku();
    const onbellek = etkin && await onbellekler.open(etkin);
    const yol = yolu(istek);
    const sakli = onbellek && await onbellek.match(yol);
    if (sakli) return sakli;
    const yanit = await getir(istek);
    // Saklanamazsa (kota) dosya yine de verilir.
    if (onbellek && gecerli(yanit)) await onbellek.put(yol, yanit.clone()).catch(() => {});
    return yanit;
  }

  async function sunucuylaKarsilastir() {
    const durum = await durumOku();
    await artiklariSil(durum);
    const temel = durum.bekleyen ?? durum.etkin;
    const eski = temel ? await onbellekler.open(temel) : null;
    const dosyalar = new Map();
    let degisti = !eski;

    const istenen = new Map();
    // Bağlı dosyalar da izlenir; her dosya bir kez sorulur.
    function sor(yol, zorunlu) {
      if (!istenen.has(yol)) istenen.set(yol, al(yol, zorunlu));
      return istenen.get(yol);
    }
    async function al(yol, zorunlu) {
      const onceki = await eski?.match(yol);
      const etiket = onceki?.headers.get("ETag");
      // ETag elle yollanır: 304 ile "değişmedi" ayrımı tarayıcının HTTP önbelleğine bırakılmaz.
      const yanit = await getir(yol, { cache: "no-store", headers: etiket ? { "If-None-Match": etiket } : {} });
      if (yanit.status === 304 && onceki) dosyalar.set(yol, onceki);
      else {
        degisti = true;
        if (!gecerli(yanit)) {
          if (zorunlu) throw new Error(`alınamadı: ${yol} (${yanit.status})`);
          return;   // sunucudan kalkmış; yeni sürüme taşınmaz
        }
        dosyalar.set(yol, yanit);
      }
      if (!icindeBagVar(yol)) return;
      const metin = await dosyalar.get(yol).clone().text();
      await Promise.all(bagliDosyalar(yol, metin).map((y) => sor(y, zorunlu)));
    }

    await sor("/", true);
    // Daha önce sonradan açılmış dosyalar da aynı sürüme gelir.
    await Promise.all((eski ? (await eski.keys()).map(yolu) : []).map((y) => sor(y, false)));
    if (!degisti) return Boolean(durum.bekleyen);

    const sayac = durum.sayac + 1;
    const yeni = KABUK_ONEKI + sayac;
    try {
      const onbellek = await onbellekler.open(yeni);
      await Promise.all([...dosyalar].map(([yol, yanit]) => onbellek.put(yol, yanit)));
    } catch (hata) {
      await onbellekler.delete(yeni);
      throw hata;
    }
    // Durum yeniden okunur: bu arada sayfa açılmış, bekleyen sürüm etkinleşmiş olabilir.
    const simdiki = await durumOku();
    const sonraki = simdiki.etkin ? { ...simdiki, sayac, bekleyen: yeni } : { sayac, etkin: yeni, bekleyen: null };
    await durumYaz(sonraki);
    await artiklariSil(sonraki);
    if (sonraki.bekleyen) bildir();
    return Boolean(sonraki.bekleyen);
  }

  return {
    kabuguVer,
    dosyaVer,
    // Bekleyen yeni bir sürüm varsa true döner. Eşzamanlı istekler tek işi paylaşır.
    tazele() {
      suren ??= sunucuylaKarsilastir().finally(() => { suren = null; });
      return suren;
    },
  };
}
