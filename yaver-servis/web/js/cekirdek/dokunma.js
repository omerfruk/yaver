// Terminaldeki parmak hareketleri: dokunma, dikey kaydırma, basılı tutup seçme, kıstırma.
// Belgeyi bilmez; dokunma olaylarının noktaları ve anları dışarıdan verilir.

const OYNAMA = 8;          // px; bundan az kıpırdayan parmak yerinde sayılır
const UZUN_BASIS = 500;
const HIZ_PENCERESI = 100; // ms

const uzaklik = ([a, b]) => Math.hypot(a.x - b.x, a.y - b.y);

//   secimdeMi()            seçim varken sürüklemek kaydırmaz, seçimin yakın ucunu taşır
//   dokundu()              parmak değdi; true dönerse bu dokunuş yalnızca bir kaymayı durdurdu
//   serbestMi()            içerik yana da taşıyor: parmak her yöne kaydırır
//   surukle(dy, dx), birak(hiz)
//   uzunBas(nokta), secimiTasi(nokta, ilk), secimiBirak()
//   kistir(oran, ilk)      kıstırmanın başından beri büyüme
export function dokunmaKur({ secimdeMi, serbestMi = () => false, dokundu, surukle, birak, uzunBas, secimiTasi, secimiBirak, kistir }) {
  let kip = "bos";
  let ilk = null, son = null;
  let ornekler = [];
  let ilkUzaklik = 0;
  let sayac = null;

  const kipYap = (yeni) => { clearTimeout(sayac); kip = yeni; };

  return {
    basla(noktalar, an) {
      if (noktalar.length === 2) {
        ilkUzaklik = uzaklik(noktalar);
        if (!(ilkUzaklik > 0)) return kipYap("yok");
        kipYap("kistirma");
        return kistir(1, true);
      }
      if (noktalar.length > 2) return kipYap("yok");
      [ilk] = noktalar;
      son = ilk;
      ornekler = [{ y: ilk.y, an }];
      if (dokundu()) return kipYap("yok");
      if (secimdeMi()) return kipYap("secim-bekliyor");
      kipYap("bekliyor");
      sayac = setTimeout(() => { kip = "secim"; uzunBas(ilk); }, UZUN_BASIS);
      return undefined;
    },

    tasi(noktalar, an) {
      if (kip === "kistirma") return void (noktalar.length === 2 && kistir(uzaklik(noktalar) / ilkUzaklik, false));
      const [n] = noktalar;
      const dx = n.x - ilk.x, dy = n.y - ilk.y;
      if (kip === "bekliyor") {
        if (Math.hypot(dx, dy) < OYNAMA) return;
        // Yana giden parmağın, sığdırılmış terminalde karşılığı yok.
        kipYap(serbestMi() || Math.abs(dy) >= Math.abs(dx) ? "kaydirma" : "yok");
      } else if (kip === "secim-bekliyor") {
        if (Math.hypot(dx, dy) < OYNAMA) return;
        kipYap("secim-ucu");
        secimiTasi(ilk, true);
      }
      if (kip === "secim" || kip === "secim-ucu") secimiTasi(n, false);
      if (kip === "kaydirma") {
        surukle(n.y - son.y, n.x - son.x);
        ornekler = [...ornekler.filter((o) => an - o.an <= HIZ_PENCERESI), { y: n.y, an }];
      }
      son = n;
    },

    // Kalan parmaklar verilir. true: hareket kullanıldı, tarayıcı bir de tıklama üretmesin.
    bitir(kalan, an) {
      const biten = kip;
      if (biten === "bekliyor") { kipYap("bos"); return false; }
      if (biten === "kaydirma") {
        const [bas] = ornekler.filter((o) => an - o.an <= HIZ_PENCERESI);
        birak(bas && an > bas.an ? (son.y - bas.y) / (an - bas.an) : 0);
      }
      if (biten === "secim-bekliyor") secimiBirak();
      kipYap(kalan.length ? "yok" : "bos");
      return biten !== "bos";
    },

    iptal() { kipYap("bos"); },
  };
}
