// Her ekranın arkasındaki manzara: gök stilden gelir (temel.css, .manzara), tepeler burada
// çizilir. Çizim özgündür; renkleri belirteçlerdir, açık/koyu onlarla döner.

const SVG = "http://www.w3.org/2000/svg";

// Uzaktan yakına dört sırt. Kutu enine esnediği için eğriler yalnızca yumuşak dalgalardır.
const TEPELER = [
  "M0 150C46 112 96 128 150 146C214 168 262 74 322 84C356 90 382 112 400 124V600H0Z",
  "M0 262C40 226 92 196 150 222C206 247 238 300 298 284C340 273 372 236 400 220V600H0Z",
  "M0 372C56 318 118 322 176 352C240 385 300 330 352 336C374 339 390 348 400 354V600H0Z",
  "M0 486C70 440 150 470 226 462C296 455 346 416 400 430V600H0Z",
];

export function manzara() {
  const tepeler = document.createElementNS(SVG, "svg");
  tepeler.setAttribute("class", "manzara-tepeler");
  tepeler.setAttribute("viewBox", "0 0 400 600");
  tepeler.setAttribute("preserveAspectRatio", "none");
  TEPELER.forEach((yol, i) => {
    const tepe = document.createElementNS(SVG, "path");
    tepe.setAttribute("class", `tepe-${i + 1}`);
    tepe.setAttribute("d", yol);
    tepeler.append(tepe);
  });
  const kap = document.createElement("div");
  kap.className = "manzara";
  kap.setAttribute("aria-hidden", "true");
  kap.append(tepeler);
  return kap;
}
