// Parmağın yolunu satır adımlarına çevirir; parmak kalkınca hız sönene dek sürer.

const SONME = 500;        // ms; sistemin olağan yavaşlaması (her ms'de binde iki)
const EN_HIZLI = 5;       // px/ms
const EN_YAVAS = 0.05;

//   adimBoyu(yon)   bir adımın piksel karşılığı; yön artıysa eskiye doğru
//   adim(n)         n > 0 eskiye, n < 0 yeniye doğru
export function kaydiriciKur({ adimBoyu, adim, kare = (is) => requestAnimationFrame(is), kareIptal = (k) => cancelAnimationFrame(k) }) {
  let birikim = 0;
  let suren = null;

  function surukle(dy) {
    birikim += dy;
    const boy = adimBoyu(birikim);
    const n = boy > 0 ? Math.trunc(birikim / boy) : 0;
    if (!n) return;
    birikim -= n * boy;
    adim(n);
  }
  function dur() {
    const suruyordu = suren !== null;
    if (suruyordu) kareIptal(suren);
    suren = null;
    birikim = 0;
    return suruyordu;
  }

  return {
    surukle,
    // Kayarken dokunulduysa true: o dokunuş yalnızca durdurur, tıklamaz.
    dur,
    savur(hiz) {
      let h = Math.max(-EN_HIZLI, Math.min(EN_HIZLI, hiz));
      let onceki = null;
      const ilerle = (an) => {
        const sure = onceki === null ? 0 : an - onceki;
        onceki = an;
        const yeni = h * Math.exp(-sure / SONME);
        surukle((h - yeni) * SONME);
        h = yeni;
        if (Math.abs(h) < EN_YAVAS) { suren = null; birikim = 0; } else suren = kare(ilerle);
      };
      if (Math.abs(h) >= EN_YAVAS) suren = kare(ilerle);
    },
  };
}
