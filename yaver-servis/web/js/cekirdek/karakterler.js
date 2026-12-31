// Karakterlerin terminalde kapladığı yer ve simgelerin biçimi.
//
// tmux imleci kendi hesabına göre yerleştirir; terminal aynı karakteri başka genişlikte
// sayarsa satırın kalanı kayar, çerçeveler bozulur. xterm.js'in yerleşik tablosu emojilerin
// çoğunu tek sütun sayar, tmux ve kabuk iki. Buradaki kural tmux 3.8'inkidir (ölçüldü).

// Doğu Asya yazıları ve geniş simgeler; emojiler aşağıda ayrıca tanınır.
const GENIS = [
  [0x1100, 0x115f], [0x2329, 0x232a], [0x2630, 0x2637], [0x268a, 0x268f], [0x2e80, 0x303e], [0x3041, 0x3247], [0x3250, 0xa4c6],
  [0xa960, 0xa97c], [0xac00, 0xd7a3], [0xf900, 0xfad9], [0xfe10, 0xfe19], [0xfe30, 0xfe6b], [0xff01, 0xff60], [0xffe0, 0xffe6],
  [0x16fe0, 0x1b2fb], [0x1f200, 0x1f265], [0x1fa70, 0x1faff], [0x20000, 0x3fffd],
];
const EMOJI = /^[\p{Emoji_Presentation}\p{Emoji_Modifier_Base}]$/u;
const RESIM = /^\p{Extended_Pictographic}$/u;
const YERSIZ = /^[\p{M}\p{Cf}\u1160-\u11ff]$/u;

const BIRLESTIR = 0x200d;       // ZWJ: iki emojiyi tek resim yapar
const EMOJI_YAP = 0xfe0f;       // önceki karakteri emoji olarak çizdirir
const bayrakHarfi = (k) => k >= 0x1f1e6 && k <= 0x1f1ff;
const tenRengi = (k) => k >= 0x1f3fb && k <= 0x1f3ff;

const bilinen = new Map();

// Tek başına yazılan karakterin sütun sayısı: 0, 1 ya da 2.
export function karakterGenisligi(kod) {
  if (kod < 0x300) return kod < 0x20 || (kod >= 0x7f && kod < 0xa0) ? 0 : 1;
  let g = bilinen.get(kod);
  if (g === undefined) {
    const harf = String.fromCodePoint(kod);
    if (bayrakHarfi(kod)) g = 1;
    else if (EMOJI.test(harf)) g = 2;
    else if (YERSIZ.test(harf)) g = 0;
    else g = GENIS.some(([bas, son]) => kod >= bas && kod <= son) ? 2 : 1;
    bilinen.set(kod, g);
  }
  return g;
}

// xterm.js'in karakter özelliği tek sayıdır: en alt bit "öncekiyle birleşir", sonraki iki bit
// genişlik, gerisi sağlayıcının kendi durumu.
const paketle = (durum, genislik, birlesir) => (durum << 3) | (genislik << 1) | (birlesir ? 1 : 0);
const BIRLESTIRICIDEN_SONRA = 1;
const TEK_BAYRAK_HARFI = 2;

// xterm.js'e verilen genişlik sağlayıcısı (terminal.unicode.register).
export const GENISLIK_SAGLAYICI = {
  version: "yaver",
  wcwidth: karakterGenisligi,
  charProperties(kod, onceki) {
    const genislik = karakterGenisligi(kod);
    const oncekiGenislik = (onceki >> 1) & 3;
    const durum = onceki >>> 3;
    if (oncekiGenislik > 0) {
      if (kod === EMOJI_YAP) return paketle(0, 2, true);
      if (genislik === 0) return paketle(kod === BIRLESTIR ? BIRLESTIRICIDEN_SONRA : 0, oncekiGenislik, true);
      if (durum === TEK_BAYRAK_HARFI && bayrakHarfi(kod)) return paketle(0, 2, true);
      if (tenRengi(kod) || (durum === BIRLESTIRICIDEN_SONRA && RESIM.test(String.fromCodePoint(kod)))) {
        return paketle(0, Math.max(genislik, oncekiGenislik), true);
      }
    }
    return paketle(bayrakHarfi(kod) ? TEK_BAYRAK_HARFI : 0, genislik, false);
  },
};

// Bu simgeler yazıdır ve tek sütundur, ama iOS'ta yazı biçimleri yalnızca açıkça istenince
// çizilir; yoksa renkli bir emoji gelir ve yanındaki harfin üstüne taşar. Kodlama
// araçlarının satır başı işareti (⏺) bunlardandır. Sonlarına "yazı olarak çiz" işareti eklenir.
const SIMGE_SONLARI = new Set([0xad, 0xae, 0xaf, 0xb1, 0xb2, 0xb8, 0xb9, 0xba]);   // U+23ED–23FA, UTF-8'de E2 8F ..
const YAZI_YAP = [0xef, 0xb8, 0x8e];                                             // U+FE0E

// Akan baytlara uygulanır; karakter iki parçaya bölünmüş olabileceği için son iki baytı
// hatırlar. Dönen işlev, eklenecek bir şey yoksa parçayı kopyalamadan geri verir.
export function yaziSimgeleriKur() {
  let b1 = 0, b2 = 0;   // son iki bayt, eskisi önce
  return (bayt) => {
    const yerler = [];
    for (let i = 0; i < bayt.length; i++) {
      const b = bayt[i];
      if (b1 === 0xe2 && b2 === 0x8f && SIMGE_SONLARI.has(b)) yerler.push(i + 1);
      b1 = b2; b2 = b;
    }
    if (!yerler.length) return bayt;
    const cikan = new Uint8Array(bayt.length + yerler.length * YAZI_YAP.length);
    let okunan = 0, yazilan = 0;
    for (const yer of yerler) {
      cikan.set(bayt.subarray(okunan, yer), yazilan);
      yazilan += yer - okunan;
      cikan.set(YAZI_YAP, yazilan);
      yazilan += YAZI_YAP.length;
      okunan = yer;
    }
    cikan.set(bayt.subarray(okunan), yazilan);
    return cikan;
  };
}
