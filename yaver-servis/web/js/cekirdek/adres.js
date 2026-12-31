// Bir Mac'e hangi adresten gidileceğine yalnızca burada karar verilir. Cihaz listesi
// ağdan gelir; listeye bakıp rastgele bir alana gidilirse pano, dosya ve Mac'in parolası
// oraya yazılır. Bu yüzden ad, sayfanın kendi tailnet'inde olmalıdır ve adres parçalardan
// yeniden kurulur, listeden gelen metin olduğu gibi kullanılmaz.

const ETIKET = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
const TAILNET = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.ts\.net$/;
const KAPI = /^[0-9]{1,5}$/;

function parcala(ad) {
  const metin = typeof ad === "string" ? ad.toLowerCase().replace(/\.$/, "") : "";
  const nokta = metin.indexOf(".");
  return { etiket: metin.slice(0, nokta), sonek: metin.slice(nokta + 1) };
}

// `sayfa` window.location'dır (hostname, port). Gidilemeyecek ad için null döner.
export function macKonagi(dnsAdi, sayfa) {
  const { etiket, sonek } = parcala(dnsAdi);
  if (!ETIKET.test(etiket) || !TAILNET.test(sonek) || sonek !== parcala(sayfa.hostname).sonek) return null;
  const kapi = String(sayfa.port ?? "");
  if (kapi && !KAPI.test(kapi)) return null;
  return `${etiket}.${sonek}${kapi ? `:${kapi}` : ""}`;
}

export function macAdresi(dnsAdi, sayfa) {
  const konak = macKonagi(dnsAdi, sayfa);
  return konak && `https://${konak}`;
}
