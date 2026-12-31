// Her Mac'in kendi resmi: macOS onu modeliyle ve rengiyle bilir, Yaver telefona verir.
// Mac yoklama yanıtında resmin imzasını söyler; resim ancak imza değişince indirilir ve saklanır,
// böylece telefon çevrimdışıyken ve Mac kapalıyken de kartında durur.

const AZAMI_BAYT = 512 * 1024;
// Alınamayan resim için yeniden denemeden önce beklenen süre; yoklama üç saniyede bir gelir.
const YENIDEN_DENEME = 60_000;
const PNG = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
const ADRES = /^data:image\/png;base64,[A-Za-z0-9+/]+={0,2}$/;
const IMZA = /^[0-9a-f]{8,64}$/;

export const imzaGecerli = (imza) => typeof imza === "string" && IMZA.test(imza);

export const gorselAdresiGecerli = (adres) => typeof adres === "string" && adres.length <= AZAMI_BAYT * 1.4 && ADRES.test(adres);

// Sayfanın güvenlik kuralı yalnızca kendi dosyalarına ve `data:` resimlerine izin verir; başka
// bir Mac'in resmi bu yüzden adresiyle değil içeriğiyle gösterilir. PNG değilse null.
export function gorselAdresi(bayt) {
  if (bayt.length > AZAMI_BAYT || !PNG.every((b, i) => bayt[i] === b)) return null;
  let metin = "";
  // Bütün dizi tek seferde açılırsa yığın taşar.
  for (let i = 0; i < bayt.length; i += 8192) metin += String.fromCharCode(...bayt.subarray(i, i + 8192));
  return `data:image/png;base64,${btoa(metin)}`;
}

export function gorselAlicisiKur({ depo, al, degisti, simdi = Date.now }) {
  const surenler = new Set();
  // dnsAdi → { imza, an }
  const alinamayanlar = new Map();

  return {
    async imzaGeldi(dnsAdi, imza) {
      // Eski bir Yaver imza söylemez; eldeki resim kalır.
      if (!imzaGecerli(imza) || surenler.has(dnsAdi) || depo.gorselOku(dnsAdi)?.imza === imza) return;
      const son = alinamayanlar.get(dnsAdi);
      if (son?.imza === imza && simdi() - son.an < YENIDEN_DENEME) return;
      surenler.add(dnsAdi);
      try {
        const adres = await al(dnsAdi);
        alinamayanlar.delete(dnsAdi);
        if (depo.gorselYaz(dnsAdi, imza, adres)) degisti();
      } catch {
        // Süstür: alınamazsa kart kendi çizimiyle durur, kullanıcıya hata gösterilmez.
        alinamayanlar.set(dnsAdi, { imza, an: simdi() });
      } finally {
        surenler.delete(dnsAdi);
      }
    },
  };
}
