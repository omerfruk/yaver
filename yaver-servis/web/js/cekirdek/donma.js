// iOS arka plandaki sayfayı dondurur: betik durur, bağlantıların kapandığı haber verilmez.
// Gizli geçen süre bunu söylemez, çünkü masaüstünde gizli sekme çalışmayı sürdürür; donan
// sayfa, sayacı işlemeyen sayfadır.

const ATIS = 5000;

export function donmaOlcerKur({ simdi = Date.now } = {}) {
  let sayac = null;
  let son = 0;
  let enUzun = 0;

  function bak() {
    const an = simdi();
    enUzun = Math.max(enUzun, an - son);
    son = an;
  }

  return {
    gizlendi() {
      clearInterval(sayac);
      son = simdi();
      enUzun = 0;
      sayac = setInterval(bak, ATIS);
    },
    // Gizliyken aralıksız donuk geçen en uzun süre (ms).
    gorundu() {
      if (sayac === null) return 0;
      clearInterval(sayac);
      sayac = null;
      bak();
      return enUzun;
    },
  };
}
