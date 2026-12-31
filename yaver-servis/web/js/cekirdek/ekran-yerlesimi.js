// Uzaktaki görüntünün telefonda nereye, hangi ölçekle konacağı. Yalnızca sayı bilir.
//
//   alan   { en, boy, ust, alt, sol, sag, orta }   görüntüye ayrılan kutu ve denetimlerin örttüğü
//          paylar. orta: sığan görüntünün ortası yüksekliğin neresinde (0,5 tam orta, 0 üste dayalı)
//   uzak   { en, boy }                       uzaktaki ekran, kendi pikselleriyle
//   yer    { olcek, x, y }                   bir uzak pikselin boyu ve sol üst köşenin yeri

const AZAMI_KAT = 4;
const OLCEK_DIRENCI = 0.3;
const YOL_DIRENCI = 0.7;
// Görüntü, imleç kenara bu kadar yaklaşınca kayar; gidilen yön önceden görünsün.
const IZLEME_PAYI = 40;

const arala = (sayi, enAz, enCok) => Math.max(enAz, Math.min(enCok, sayi));

function dikeyYer(alan, boy) {
  return arala(alan.boy * alan.orta - boy / 2, alan.ust, Math.max(alan.ust, alan.boy - alan.alt - boy));
}

// Bütün ekran, denetimlerin örtmediği yere sığar.
export function sigdir(alan, uzak) {
  const olcek = Math.min(alan.en / uzak.en, (alan.boy - alan.ust - alan.alt) / uzak.boy);
  return { olcek, x: (alan.en - uzak.en * olcek) / 2, y: dikeyYer(alan, uzak.boy * olcek) };
}

// Alandan taşan görüntünün kenarı içeri çekilmez. Paylar kadar fazladan kayar: köşedeki menü,
// üstündeki düğmenin altından çıkarılabilsin.
export function kisitla(alan, uzak, { olcek, x, y }) {
  const en = uzak.en * olcek, boy = uzak.boy * olcek;
  return {
    olcek,
    x: en <= alan.en ? (alan.en - en) / 2 : arala(x, alan.en - alan.sag - en, alan.sol),
    y: boy <= alan.boy - alan.ust - alan.alt ? dikeyYer(alan, boy) : arala(y, alan.boy - alan.alt - boy, alan.ust),
  };
}

// Verilen uzak noktayı, denetimlerin örtmediği yerin ortasına getirir.
export function ortala(alan, uzak, olcek, nokta) {
  return kisitla(alan, uzak, {
    olcek,
    x: (alan.sol + alan.en - alan.sag) / 2 - nokta.x * olcek,
    y: (alan.ust + alan.boy - alan.alt) / 2 - nokta.y * olcek,
  });
}

// Kıstırmanın gidebileceği en küçük ve en büyük ölçek. Büyük bir Mac ekranında 4 kat, "Gerçek
// Boyut"a yetmeyebilir; oraya her zaman varılır.
export function olcekSinirlari(alan, uzak, gercek) {
  const az = sigdir(alan, uzak).olcek;
  return { az, cok: Math.max(az * AZAMI_KAT, gercek) };
}

// İki parmağın arasındaki uzak nokta parmaklarla birlikte gider. `bas`, hareketin başladığı
// yerdir; `odak` ve `simdi` parmakların ilk ve şimdiki ortası. Sınırın dışına lastik gibi çıkılır.
export function kistir(alan, uzak, bas, { oran, odak, simdi }, { az, cok }) {
  const ham = bas.olcek * oran;
  const olcek = ham > cok ? cok * (ham / cok) ** OLCEK_DIRENCI : ham < az ? az * (ham / az) ** OLCEK_DIRENCI : ham;
  const kat = olcek / bas.olcek;
  const istenen = { olcek, x: simdi.x - (odak.x - bas.x) * kat, y: simdi.y - (odak.y - bas.y) * kat };
  const sinirda = kisitla(alan, uzak, istenen);
  return { olcek, x: esnet(istenen.x, sinirda.x), y: esnet(istenen.y, sinirda.y) };
}

const esnet = (istenen, sinir) => sinir + Math.sign(istenen - sinir) * Math.abs(istenen - sinir) ** YOL_DIRENCI;

// Uzak nokta (imleç) denetimlerin altında ya da ekranın dışında kalmasın diye görüntüyü
// gerektiği kadar kaydırır.
export function izle(alan, uzak, { olcek, x, y }, nokta) {
  const kaydir = (konum, bas, son) => {
    // Yatayda klavye açıkken görünen yer dar bir şerittir; pay onu yemesin.
    const pay = Math.min(IZLEME_PAYI, (son - bas) / 3);
    return konum < bas + pay ? bas + pay - konum : konum > son - pay ? son - pay - konum : 0;
  };
  return kisitla(alan, uzak, {
    olcek,
    x: x + kaydir(x + nokta.x * olcek, alan.sol, alan.en - alan.sag),
    y: y + kaydir(y + nokta.y * olcek, alan.ust, alan.boy - alan.alt),
  });
}
