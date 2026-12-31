// Parmak hareketini (hareket.js) uzaktaki fareye çevirir. İki kip vardır:
//
//   dortgen    ekran bir izleme dörtgenidir: imleç parmakla kayar, dokunmak imlecin olduğu yere
//              tıklar. Telefonda küçük bir hedefe ancak böyle isabet ettirilir.
//   dogrudan   dokunulan yere tıklanır; yakınlaştırılmışken tek parmak görüntüyü gezdirir.
//
// İki parmak (sağ tık, kaydırma, kıstırma) ve basılı tutup sürükleme iki kipte de aynıdır.
// Noktalar görüntü kutusunun kendi koordinatındadır.

export const KIPLER = ["dortgen", "dogrudan"];

const SOL = 1, SAG = 2;
// Parmağın bu kadar yolu bir tekerlek adımıdır.
const TEKER_ADIMI = 22;
const AZAMI_ADIM = 8;
// Art arda iki dokunuş aynı yere sayılır; parmak birkaç piksel oynasa çift tık olmazdı.
const CIFT_SURESI = 450;
const CIFT_PAYI = 20;
const KARE = 16;
// Kaydırma bırakılınca bu sürede söner (sistemin listelerindeki yavaşlamaya yakın).
const SONME = 325;
const EN_AZ_HIZ = 0.08;

const arala = (sayi, enAz, enCok) => Math.max(enAz, Math.min(enCok, sayi));

// Yavaş parmak ince ayar yapar, hızlı parmak ekranı bir uçtan öbürüne geçer.
export const ivme = (hiz) => 0.5 + 1.9 * arala((hiz - 0.15) / 1.2, 0, 1);

//   goruntu   bkz. ekran/goruntu.js
//   girdi     fare(nokta, dugmeler), teker(nokta, x, y): x ve y adımın yönüdür
export function ekranYorumcusuKur({ goruntu, girdi, kip = KIPLER[0] }) {
  let imlec = null;         // uzaktaki piksellerle, kesirli
  let imlecAlani = null;    // imleç yazılırken uzaktaki ekranın boyu
  let suruklenen = false;
  let sonDokunus = null;
  let birikmis = { x: 0, y: 0 };
  let sayac = null;
  let kistirmaBasi = null;

  const icinde = (n) => n !== null && n.x >= 0 && n.y >= 0 && n.x < goruntu.uzak.en && n.y < goruntu.uzak.boy;
  const kirp = (n) => ({ x: arala(n.x, 0, goruntu.uzak.en - 1), y: arala(n.y, 0, goruntu.uzak.boy - 1) });

  function imleciYaz(nokta) {
    imlec = kirp(nokta);
    imlecAlani = goruntu.uzak;
    goruntu.imlecYaz(imlec, kip === "dortgen");
  }

  function imleciKaydir({ dx, dy, hiz }) {
    const kat = ivme(hiz) / goruntu.yer.olcek;
    imleciYaz({ x: imlec.x + dx * kat, y: imlec.y + dy * kat });
    goruntu.izle(imlec);
  }

  function tikla(nokta, dugme) {
    // Önce imleç gider: Mac üstüne gelinen düğmeyi tıklamadan önce tanısın.
    girdi.fare(nokta, 0);
    girdi.fare(nokta, dugme);
    girdi.fare(nokta, 0);
  }

  function dokunulan({ x, y, an, parmak }) {
    const once = sonDokunus;
    if (parmak === 1 && once && an - once.an < CIFT_SURESI && Math.hypot(x - once.x, y - once.y) < CIFT_PAYI) {
      sonDokunus = { ...once, an };
      return once.nokta;
    }
    const nokta = goruntu.uzakNokta(x, y);
    sonDokunus = parmak === 1 ? { x, y, an, nokta } : null;
    return nokta;
  }

  function tekerle(dx, dy, nokta) {
    birikmis.x += dx; birikmis.y += dy;
    for (const eksen of ["x", "y"]) {
      const adim = Math.trunc(birikmis[eksen] / TEKER_ADIMI);
      birikmis[eksen] -= adim * TEKER_ADIMI;
      // İçerik parmakla birlikte gider: parmak aşağı inerken tekerlek yukarı döner.
      const yon = -Math.sign(adim);
      for (let i = Math.min(Math.abs(adim), AZAMI_ADIM); i > 0; i--) girdi.teker(nokta, eksen === "x" ? yon : 0, eksen === "y" ? yon : 0);
    }
  }

  let sonTeker = null;
  // Görüntünün altındaki boşlukta kaydıran parmak, kenardaki Dock'u değil son dokunulan yeri kaydırır.
  function tekerNoktasi(v) {
    const nokta = kip === "dortgen" ? imlec : goruntu.uzakNokta(v.x, v.y);
    return icinde(nokta) ? nokta : imlec;
  }

  function savur(hizX, hizY) {
    if (Math.hypot(hizX, hizY) < EN_AZ_HIZ) return;
    tekerle(hizX * KARE, hizY * KARE, sonTeker);
    const kalan = Math.exp(-KARE / SONME);
    sayac = setTimeout(() => savur(hizX * kalan, hizY * kalan), KARE);
  }

  const isler = {
    degdi() {
      clearTimeout(sayac);
      birikmis = { x: 0, y: 0 };
      if (kip === "dortgen") goruntu.imleciBelirt();
    },
    dokun(v) {
      const nokta = kip === "dortgen" ? imlec : dokunulan(v);
      // Görüntünün dışındaki boşluğa dokunmak kenardaki bir şeye tıklamasın.
      if (!icinde(nokta)) return;
      if (kip === "dogrudan") imleciYaz(nokta);
      tikla(nokta, v.parmak === 2 ? SAG : SOL);
    },
    kay(v) {
      if (kip === "dortgen") {
        imleciKaydir(v);
        girdi.fare(imlec, 0);
      } else if (goruntu.yakin) {
        const { olcek, x, y } = goruntu.yer;
        goruntu.tasi({ olcek, x: x + v.dx, y: y + v.dy });
      } else {
        const nokta = goruntu.uzakNokta(v.x, v.y);
        if (!icinde(nokta)) return;
        imleciYaz(nokta);
        girdi.fare(imlec, 0);
      }
    },
    basili(v) {
      if (kip === "dogrudan") {
        const nokta = goruntu.uzakNokta(v.x, v.y);
        if (!icinde(nokta)) return;
        imleciYaz(nokta);
      } else goruntu.imleciBelirt();
      suruklenen = true;
      girdi.fare(imlec, 0);
      girdi.fare(imlec, SOL);
    },
    basiliKay(v) {
      if (!suruklenen) return;
      if (kip === "dortgen") imleciKaydir(v);
      else imleciYaz(goruntu.uzakNokta(v.x, v.y));
      girdi.fare(imlec, SOL);
    },
    basiliBitti() {
      if (suruklenen) girdi.fare(imlec, 0);
      suruklenen = false;
    },
    teker(v) {
      sonTeker = tekerNoktasi(v);
      tekerle(v.dx, v.dy, sonTeker);
    },
    tekerBitti(v) { if (sonTeker) savur(v.hizX, v.hizY); },
    kistir(v) {
      kistirmaBasi ??= goruntu.yer;
      goruntu.kistir(kistirmaBasi, v);
    },
    kistirBitti() {
      if (kistirmaBasi) goruntu.birak();
      kistirmaBasi = null;
    },
  };

  return {
    get kip() { return kip; },

    olay(ad, veri) {
      // Bağlantı daha görüntü vermediyse çevrilecek bir şey yoktur.
      if (!goruntu.yer) return;
      if (!imlec || !icinde(imlec)) imleciYaz(imlec ?? { x: goruntu.uzak.en / 2, y: goruntu.uzak.boy / 2 });
      isler[ad](veri);
    },

    kipSec(yeni) {
      isler.basiliBitti();
      kip = yeni;
      if (imlec) goruntu.imlecYaz(imlec, kip === "dortgen");
    },

    // Görüntü geldi ya da değişti; imleç görünür dursun.
    tazele() {
      if (!goruntu.uzak) return;
      const { en, boy } = goruntu.uzak;
      // Boy değiştiyse (Mac'in çözünürlüğü, istenen küçültme) imleç ekranda aynı yerde kalır.
      imleciYaz(imlec ? { x: imlec.x * en / imlecAlani.en, y: imlec.y * boy / imlecAlani.boy } : { x: en / 2, y: boy / 2 });
    },

    birak() { clearTimeout(sayac); isler.basiliBitti(); isler.kistirBitti(); },
  };
}
