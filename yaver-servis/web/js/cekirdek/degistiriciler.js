// Tuş çubuğundaki ⌃ ⌥ ⇧ ⌘. Dokununca bir kez, art arda iki kez dokununca kilitli etkin olur;
// etkinken yeniden dokunmak kapatır.

const CIFT_DOKUNUS = 300;

//   degisti()   hâllerden biri değişti; çubuk kendini yeniden çizer
export function degistiricilerKur({ degisti = () => {}, simdi = Date.now } = {}) {
  const haller = new Map();   // ad → { kilitli, an }

  return {
    hal: (ad) => (!haller.has(ad) ? "kapali" : haller.get(ad).kilitli ? "kilitli" : "bir-kez"),
    dokun(ad) {
      const eski = haller.get(ad);
      const an = simdi();
      if (!eski) haller.set(ad, { kilitli: false, an });
      else if (!eski.kilitli && an - eski.an <= CIFT_DOKUNUS) eski.kilitli = true;
      else haller.delete(ad);
      degisti();
    },
    // Bir tuş gidiyor: etkin olanları verir, bir kezlikleri kapatır.
    harca() {
      const etkinler = [...haller.keys()];
      const kalici = etkinler.filter((ad) => haller.get(ad).kilitli);
      if (kalici.length !== etkinler.length) {
        for (const ad of etkinler) if (!kalici.includes(ad)) haller.delete(ad);
        degisti();
      }
      return new Set(etkinler);
    },
    sifirla() { if (haller.size) { haller.clear(); degisti(); } },
  };
}
