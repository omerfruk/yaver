// Mac'leri sayfa görünürken yoklar. Her Mac'in kendi sayacı vardır: yanıt vermeyen bir
// Mac'in 3 saniyelik beklemesi öbürlerini geciktirmez. Bir Mac'in önceki isteği bitmeden
// yenisi atılmaz; yavaş ağda istekler üst üste yığılmaz.

export function yoklayiciKur({ macler, sor, sonuc, gorunurMu, aralik = () => 3000 }) {
  let calisiyor = false;
  const suren = new Map();
  const sayaclar = new Map();

  function yokla(mac) {
    clearTimeout(sayaclar.get(mac.dnsAdi));
    sayaclar.delete(mac.dnsAdi);
    if (suren.has(mac.dnsAdi)) return suren.get(mac.dnsAdi);
    const is = (async () => sor(mac))()
      .then((kimlik) => ({ kimlik }), (hata) => ({ hata }))
      .then((yanit) => {
        suren.delete(mac.dnsAdi);
        if (!calisiyor) return;
        // "denetleniyor" kararsız demektir; kullanıcı beklemesin diye hemen yeniden sorulur.
        const kararsiz = sonuc(mac, yanit) === "denetleniyor";
        sirala(mac.dnsAdi, kararsiz ? 0 : aralik(mac));
      });
    suren.set(mac.dnsAdi, is);
    return is;
  }

  function sirala(dnsAdi, sure) {
    if (!calisiyor || suren.has(dnsAdi)) return;
    clearTimeout(sayaclar.get(dnsAdi));
    sayaclar.set(dnsAdi, setTimeout(() => {
      sayaclar.delete(dnsAdi);
      if (!calisiyor || !gorunurMu()) return;
      // Bu arada listeden çıkmış olabilir.
      const mac = macler().find((m) => m.dnsAdi === dnsAdi);
      if (mac) yokla(mac);
    }, sure));
  }

  return {
    baslat() { calisiyor = true; return this.simdi(); },
    durdur() {
      calisiyor = false;
      for (const s of sayaclar.values()) clearTimeout(s);
      sayaclar.clear();
    },
    // Sayfa öne gelince, ağ dönünce ya da kullanıcı isteyince beklemeden sorar.
    async simdi() {
      if (calisiyor) await Promise.all(macler().map(yokla));
    },
    // Listeye sonradan giren Mac'ler sıradaki turu beklemez.
    yenileriSor() {
      if (!calisiyor) return;
      for (const m of macler()) if (!suren.has(m.dnsAdi) && !sayaclar.has(m.dnsAdi)) yokla(m);
    },
  };
}
