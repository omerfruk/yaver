// Tailnet'teki cihazların listesini yanıt vermiş Mac'lerden birinden alır. Her Mac aynı
// listeyi bilir; en son yanıt verene sorulur, o susarsa öbürlerine birlikte sorulur.

export function listeKaynagiKur({ macler, sor, geldi, gelmedi, gorunurMu, aralik = 15_000 }) {
  let calisiyor = false;
  let sayac = null;
  let suren = null;
  let kaynak = null;

  const birindenAl = (adaylar) => Promise.any(adaylar.map(async (mac) => {
    const cihazlar = await sor(mac);
    return { mac, cihazlar };
  }));

  async function getir() {
    const hepsi = macler();
    const sonuncu = hepsi.filter((m) => m.dnsAdi === kaynak);
    const obur = hepsi.filter((m) => m.dnsAdi !== kaynak);
    for (const adaylar of [sonuncu, obur]) {
      if (!adaylar.length) continue;
      try {
        const { mac, cihazlar } = await birindenAl(adaylar);
        kaynak = mac.dnsAdi;
        if (calisiyor) geldi(cihazlar);
        return;
      } catch { /* sıradaki gruba geçilir */ }
    }
    kaynak = null;
    if (calisiyor) gelmedi();
  }

  function simdi() {
    if (!calisiyor) return Promise.resolve();
    clearTimeout(sayac);
    suren ??= getir().finally(() => {
      suren = null;
      if (calisiyor) sayac = setTimeout(() => { if (gorunurMu()) simdi(); }, aralik);
    });
    return suren;
  }

  return {
    simdi,
    baslat() { calisiyor = true; return simdi(); },
    durdur() { calisiyor = false; clearTimeout(sayac); },
  };
}
