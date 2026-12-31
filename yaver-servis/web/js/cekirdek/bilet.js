// WebSocket adresi. Bağlantı 30 saniyelik, tek kullanımlık biletle açılır: başka bir sayfa
// bileti alamadığı için bağlantı da açamaz. Her bağlantı yeni bilet ister.

import { macKonagi } from "./adres.js";

export const TURLER = ["ekran", "terminal"];
const BILET = /^[A-Za-z0-9._~+/=-]{1,512}$/;

// Hedef Mac, sayfanın yüklendiği Mac olmayabilir; adres her zaman tam yazılır.
export function wsAdresi({ dnsAdi, sayfa, tur, bilet, sorgu = {} }) {
  const konak = macKonagi(dnsAdi, sayfa);
  if (!konak || !TURLER.includes(tur) || !BILET.test(bilet ?? "")) return null;
  const parametreler = new URLSearchParams({ ...sorgu, bilet });
  return `wss://${konak}/ws/${tur}?${parametreler}`;
}

export async function biletliAdresAl(secenekler) {
  return (await biletliHedefAl(secenekler)).adres;
}

// Ekran biletiyle birlikte Mac'e girişin nasıl yapılacağı da gelir: "kayitli" ise servis
// kendi kaydıyla girer, "sor" ise kullanıcıya sorulur. Eski servis söylemez; sorulur.
export async function biletliHedefAl({ istemci, dnsAdi, sayfa, tur, sorgu }) {
  const { bilet, giris } = await istemci.biletAl(tur);
  const adres = wsAdresi({ dnsAdi, sayfa, tur, bilet, sorgu });
  if (!adres) throw new TypeError("bağlantı adresi kurulamadı");
  return { adres, giris: giris === "kayitli" ? "kayitli" : "sor" };
}
