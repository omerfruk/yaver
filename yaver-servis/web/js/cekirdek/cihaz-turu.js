// Kartta hangi cihaz çiziminin duracağı. Tailscale cihazın modelini vermez; tür, kullanıcının
// Mac'ine verdiği addan ve ağdaki adından sezilir. Sezilemeyen Mac yanlış bir modele
// benzetilmez, genel çizimi alır.

// Sıra önemlidir: "MacBook Pro" dizüstüdür, "Mac Pro" değildir. Kalıplar üç biçimi de tanır:
// kullanıcının verdiği ad ("Ömer’in MacBook Air’i"), macOS'un türettiği ağ adı
// ("omers-mac-mini") ve model kimliği gibi bitişik yazımlar ("Macmini9,1", "iMac21,1").
const IPUCLARI = [
  ["dizustu", /macbook|\bmb[pa]\b|\bair\b|laptop|notebook|dizustu|tasinabilir/],
  ["mini", /\bmini\b|mac ?mini/],
  ["studyo", /studio|studyo|mac ?pro(?![a-z])/],
  ["masaustu", /imac|masaustu|desktop/],
];

// Türkçe harfler ve ayraçlar sadeleşir: "Stüdyo" ile "studyo", "ev-macbook" ile "Ev MacBook" aynı okunur.
const sade = (metin) => String(metin ?? "").toLocaleLowerCase("tr").replaceAll("ı", "i")
  .normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/[-_.’']+/g, " ");

export function cihazTuru({ ad, dnsAdi } = {}) {
  // Ağ adının yalnızca ilk parçası Mac'e aittir; gerisi tailnet'in adıdır.
  const metin = `${sade(ad)} ${sade(String(dnsAdi ?? "").split(".")[0])}`;
  return IPUCLARI.find(([, kalip]) => kalip.test(metin))?.[0] ?? "genel";
}

// Genel Mac, ekranı olan yalın bir masaüstü olarak çizilir.
export const cizimAdi = (tur) => `cihaz-${tur === "genel" ? "masaustu" : tur}`;
