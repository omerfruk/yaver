// Terminalde seçim. Hücreler satır satır tek sıraya dizilir: sıra = satır × sütun sayısı + sütun.

const AYIRICI = /^[\s"'`()[\]{}<>|│┃,;]*$/;

// Dokunulan hücredeki sözcüğün ilk ve son sütunu. `hucreler`: sütun başına yazı; iki sütunluk
// karakterin ikinci sütunu null'dır.
export function sozcukBul(hucreler, sutun) {
  const bosMu = (x) => hucreler[x] !== null && AYIRICI.test(hucreler[x] ?? "");
  let bas = sutun, son = sutun;
  if (!bosMu(sutun)) {
    while (bas > 0 && !bosMu(bas - 1)) bas -= 1;
    while (son < hucreler.length - 1 && !bosMu(son + 1)) son += 1;
  }
  while (bas > 0 && hucreler[bas] === null) bas -= 1;
  return { bas, son };
}

// Seçim: { bas, son }, iki uç da içindedir. `capa` yerinde kalan parça, `uc` parmağın altındaki.
export const secimUzat = (capa, uc) => ({ bas: Math.min(capa.bas, uc), son: Math.max(capa.son, uc) });

// Sürükleme başlayınca parmağa uzak olan uç yerinde kalır.
export function secimCapasi({ bas, son }, uc) {
  const kalan = Math.abs(uc - bas) < Math.abs(uc - son) ? son : bas;
  return { bas: kalan, son: kalan };
}
