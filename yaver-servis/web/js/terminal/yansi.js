// Başka bir uygulamadaki (iTerm, Orca) terminalin yansıması. Boyu telefona göre değildir, servis söyler
// ("CSI 8 ; satır ; sütun t"); kutudan taşar ve kutunun içinde parmakla gezilir.

// Bu izin verilmezse xterm.js o dizilimi hiç işletmez. Yalnızca boyut içindir.
export const PENCERE_IZNI = { setWinSizeChars: true };

const EN_BUYUK = 1000;

//   terminal     xterm.js
//   yer          onu taşıyan, kayabilen kutu
//   hucre()      { en, boy } px
//   degisti()    görünen yer değişti; kutunun kaymasını xterm.js bilmez
export function yansiKur({ terminal, yer, hucre, degisti }) {
  let acik = false;
  let dipte = true;         // yazının bittiği yer izleniyor; kullanıcı yukarı çıkınca bırakılır
  let yaziliyor = false;    // yazarken imleç yana doğru da izlenir; parmakla gezince bırakılır
  let imlecGorunuyor = false;
  let artan = 0;            // bir satırı doldurmayan dikey hareket
  const tampon = () => terminal.buffer.active;
  const gecmiste = () => tampon().viewportY < tampon().baseY;

  // Pencerenin altı boş olabilir: yeni açılmış kabukta yazı en üsttedir. Dip, pencerenin değil yazının sonudur.
  function sonSatir() {
    const t = tampon();
    for (let y = terminal.rows - 1; y > t.cursorY; y--) if (t.getLine(t.baseY + y)?.translateToString(true).trim()) return y;
    return t.cursorY;
  }
  const dipYeri = () => Math.max(0, Math.min((sonSatir() + 1) * hucre().boy, yer.scrollHeight) - yer.clientHeight);

  function izle() {
    if (!acik) return;
    if (dipte) yer.scrollTop = dipYeri();
    if (!yaziliyor || !imlecGorunuyor) return;
    const { en } = hucre(), x = tampon().cursorX * en, pay = 4 * en;
    if (x + pay > yer.scrollLeft + yer.clientWidth) yer.scrollLeft = x + pay - yer.clientWidth;
    else if (x - pay < yer.scrollLeft) yer.scrollLeft = x - pay;
  }

  terminal.parser.registerCsiHandler({ final: "t" }, ([is, satir, sutun]) => {
    if (!acik || is !== 8 || !(satir > 0) || !(sutun > 0)) return false;
    terminal.resize(Math.min(sutun, EN_BUYUK), Math.min(satir, EN_BUYUK));
    return true;
  });
  // Orca imlecin yerini bilmez, o zaman gizli gelir ve yana doğru izlenmez.
  for (const [final, gorunur] of [["h", true], ["l", false]]) {
    terminal.parser.registerCsiHandler({ prefix: "?", final }, (kipler) => { if (kipler.includes(25)) imlecGorunuyor = gorunur; return false; });
  }
  terminal.onWriteParsed(izle);

  return {
    get acik() { return acik; },
    izle,
    yukarida: () => acik && !dipte,
    alta() { dipte = true; izle(); },
    yazildi() { yaziliyor = true; },
    yansit(ac) {
      acik = ac;
      dipte = true;
      yaziliyor = false;
      artan = 0;
      if (ac) yer.dataset.yansi = "";
      else { delete yer.dataset.yansi; yer.scrollLeft = yer.scrollTop = 0; }
    },
    // Parmak kadar kayar; üstte yer bitince geçmişe geçer, inerken önce geçmişten döner.
    gezdir(dx, dy) {
      yer.scrollLeft -= dx;
      if (dx) yaziliyor = false;
      const { boy } = hucre();
      if (dy > 0 ? yer.scrollTop > 0 : dy < 0 && !gecmiste()) {
        yer.scrollTop -= dy;
        artan = 0;
      } else if (dy) {
        artan += dy;
        const n = Math.trunc(artan / boy);
        artan -= n * boy;
        if (n) terminal.scrollLines(-n);
      }
      if (dy) dipte = !gecmiste() && yer.scrollTop >= dipYeri() - boy;
      degisti();
    },
  };
}
