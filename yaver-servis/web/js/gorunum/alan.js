// Yazı alanlarının iOS'taki odak davranışı.

const UZUN_BASIS = 400;

export const kaydirmadanOdakla = (alan) => alan.focus({ preventScroll: true });

// Olağan dokunuşta iOS alanı görünen yerin ortasına kaydırır ve bütün ekran zıplar. Alan
// klavyenin üstünde zaten görünüyorsa odağı kaydırmadan biz veririz. Uzun basışa karışılmaz:
// Yapıştır menüsünü sistem açar.
export function kaydirmadanAcilir(alan) {
  let basildi = 0;
  alan.addEventListener("touchstart", (o) => { basildi = o.timeStamp; }, { passive: true });
  alan.addEventListener("touchend", (o) => {
    if (document.activeElement === alan || o.timeStamp - basildi > UZUN_BASIS) return;
    o.preventDefault();
    kaydirmadanOdakla(alan);
  });
}
