// Bütün Mac'lerde açık olan terminaller, cihaz cihaz; her cihazda en son hareket edenler başta.

import { oge } from "../gorunum/dom.js";
import { ustCubuk, bosDurum } from "../gorunum/bilesenler.js";
import { terminalGrubu } from "../gorunum/terminal-satiri.js";
import { cocuklariEsitle } from "../gorunum/yerlestir.js";
import { ekran } from "../gorunum/sahne.js";

const ONDEKI = 5;

//   terminaller()   [{ mac, terminaller }] (bkz. cekirdek/acik-terminaller.js)
export function oturumlarEkrani({ terminaller, terminalAc, geri }) {
  const gruplar = new Map();
  const kap = oge("div", { sinif: "terminal-gruplari" });
  const bos = bosDurum({ kart: true, simge: "terminal", baslik: "Açık oturum yok", metin: "Mac’lerinde bir terminal açınca burada görünür." });

  const { oge: govde } = ekran({
    cubuk: ustCubuk({ baslik: "Oturumlar", geri, geriEtiketi: "Geri, Mac’lerim" }),
    icerik: oge("main", { sinif: "icerik acik-terminaller" }, oge("h1", { sinif: "buyuk-baslik" }, "Oturumlar"), bos, kap),
  });

  function guncelle() {
    const liste = terminaller();
    for (const { mac, terminaller: satirlar } of liste) {
      if (!gruplar.has(mac.dnsAdi)) {
        const baslik = oge("h2", { sinif: "bolum-basligi" });
        const grup = terminalGrubu({ etiket: mac.ad, sinir: ONDEKI, bas: terminalAc });
        gruplar.set(mac.dnsAdi, { baslik, grup, oge: oge("section", {}, baslik, grup.oge) });
      }
      const g = gruplar.get(mac.dnsAdi);
      if (g.baslik.textContent !== mac.ad) g.baslik.textContent = mac.ad;
      g.grup.esitle(satirlar);
    }
    cocuklariEsitle(kap, liste.map((g) => gruplar.get(g.mac.dnsAdi).oge));
    bos.hidden = liste.length > 0;
  }
  guncelle();
  return { oge: govde, guncelle };
}
