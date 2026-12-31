// Satıra basılı tutunca (farede sağ tıkta) açılan menü. iOS Safari uzun basışı sayfaya bildirmez,
// süre burada tutulur; Android ve fare `contextmenu` yollar.

const SURE = 500;
const OYNAMA = 8;   // px; liste kaydırılırken menü açılmasın

export function uzunBasisKur(hedef, ac) {
  let sayac = null;
  let ilk = null;       // parmağın değdiği yer; parmak yokken null
  let acildi = false;   // bu dokunuş menüyü açtı

  const birak = () => clearTimeout(sayac);
  function menuyuAc() {
    birak();
    acildi = true;
    ac();
  }

  hedef.addEventListener("touchstart", ({ touches }) => {
    birak();
    acildi = false;
    ilk = { x: touches[0].clientX, y: touches[0].clientY };
    if (touches.length === 1) sayac = setTimeout(menuyuAc, SURE);
  }, { passive: true });
  hedef.addEventListener("touchmove", ({ touches: [n] }) => {
    if (Math.hypot(n.clientX - ilk.x, n.clientY - ilk.y) >= OYNAMA) birak();
  }, { passive: true });
  hedef.addEventListener("touchend", (o) => {
    birak();
    ilk = null;
    // Kalkan parmak tıklama sayılsaydı satır da açılır ya da menü açıldığı an kapanırdı.
    if (acildi) o.preventDefault();
  });
  hedef.addEventListener("touchcancel", () => { birak(); ilk = null; });
  hedef.addEventListener("contextmenu", (o) => {
    o.preventDefault();
    if (ilk === null || !acildi) menuyuAc();
  });
}
