// Ekran yığını. Tarayıcı geçmişi gerçek adım tutar; kenardan kaydırarak geri gelme
// her itmede çalışır. Adres değişmez: durum yalnızca geçmiş kaydında durur.

const ISARET = "yaver";

export function gecisSec({ onceki, yeni, tarayiciOynatti }) {
  // Tarayıcı kaydırma hareketini kendisi oynattıysa bizimki sayfayı ikinci kez kaydırır.
  if (tarayiciOynatti || onceki === yeni) return "yok";
  return yeni < onceki ? "geri" : "ileri";
}

export function gezginKur({ gecmis, goster, duzelt = (ad) => ad }) {
  let derinlik = 0;

  const kayit = (ekran, veri, d) => ({ [ISARET]: 1, ekran, veri, derinlik: d });

  return {
    get derinlik() { return derinlik; },

    baslat(ekran) {
      const eski = gecmis.state?.[ISARET] ? gecmis.state : null;
      // Yenilenen sayfa kaldığı adımda açılır; geri düğmesi boşa düşmez.
      const hedef = eski ? duzelt(eski.ekran) : ekran;
      derinlik = eski && hedef === eski.ekran ? eski.derinlik : 0;
      gecmis.replaceState(kayit(hedef, eski?.veri ?? null, derinlik), "");
      goster(hedef, eski?.veri ?? null, "yok", derinlik);
    },

    ilerle(ekran, veri = null) {
      derinlik += 1;
      gecmis.pushState(kayit(ekran, veri, derinlik), "");
      goster(ekran, veri, "ileri", derinlik);
    },

    // Bulunulan adımı değiştirir: kapaktan kapağa geçince geri yine listeye döner, anlatımdan
    // listeye geçince geri kaydıracak adım kalmaz.
    degistir(ekran, veri = null) {
      gecmis.replaceState(kayit(ekran, veri, derinlik), "");
      goster(ekran, veri, "solma", derinlik);
    },

    geri() { if (derinlik > 0) gecmis.back(); },

    gecmisDegisti(olay) {
      const hedef = olay.state?.[ISARET] ? olay.state : kayit(null, null, 0);
      const gecis = gecisSec({ onceki: derinlik, yeni: hedef.derinlik, tarayiciOynatti: olay.hasUAVisualTransition === true });
      derinlik = hedef.derinlik;
      goster(duzelt(hedef.ekran), hedef.veri, gecis, derinlik);
    },
  };
}
