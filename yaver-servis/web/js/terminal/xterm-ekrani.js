// xterm.js'in Yaver'e uyarlanması: renk, yazı, sığdırma ve iOS klavyesi. Kitaplığın dosyaları
// değiştirilmez (ucuncu-taraf/OKU.md); ona özgü ne varsa buradadır.

import { Terminal } from "../../ucuncu-taraf/xterm/lib/xterm.mjs";
import { FitAddon } from "../../ucuncu-taraf/xterm/addon-fit/lib/addon-fit.mjs";
import { GENISLIK_SAGLAYICI, yaziSimgeleriKur } from "../cekirdek/karakterler.js";
import { sozcukBul } from "../cekirdek/secim.js";
import { raporMu } from "../cekirdek/terminal-tuslari.js";
import { PENCERE_IZNI, yansiKur } from "./yansi.js";

const RENKLER = {
  black: "siyah", red: "kirmizi", green: "yesil", yellow: "sari", blue: "mavi", magenta: "macenta", cyan: "camgobegi", white: "beyaz",
  brightBlack: "acik-siyah", brightRed: "acik-kirmizi", brightGreen: "acik-yesil", brightYellow: "acik-sari",
  brightBlue: "acik-mavi", brightMagenta: "acik-macenta", brightCyan: "acik-camgobegi", brightWhite: "acik-beyaz",
};

// ESC c: terminali sıfırlar, yarım kalmış diziyi ya da harfi de bırakır (kopan bağlantı tam
// ortasında kesilmiş olabilir). `reset()` yerine bu, yeni bağlantının ilk baytlarıyla birlikte
// yazılır; son görüntü yenisi gelene dek yerinde kalır.
export const SIFIRLA = Uint8Array.of(0x1b, 0x63);

// Görünen y'inci satır, tmuxKonumu'nun beklediği biçimde.
export function ustSatir(terminal, y) {
  const tampon = terminal.buffer.active;
  const satir = tampon.getLine(tampon.viewportY + y);
  return { metin: satir?.translateToString(false) ?? "", ucuRenkli: satir?.getCell(terminal.cols - 1)?.isBgDefault() === false };
}

// Harfin kutu içindeki boyu. getBoundingClientRect kapağın açılış büyümesini de sayar, o sırada küçük
// ölçerdi; kaydırma ise büyümeden etkilenmeyen piksellerle yapılır.
export function hucreBoyu(terminal) {
  const ekran = terminal.element.querySelector(".xterm-screen");
  return { en: ekran.offsetWidth / terminal.cols, boy: ekran.offsetHeight / terminal.rows };
}

function temaOku(stil) {
  const tema = Object.fromEntries(Object.entries(RENKLER).map(([ad, bizim]) => [ad, stil.getPropertyValue(`--terminal-${bizim}`).trim()]));
  // light-dark() içeren belirteçler ham metin döner; çözülmüş hâli öğenin kendi renklerindedir.
  // Klavye kapalıyken de seçim aynı renktedir: odaksız sayılıp solmaz.
  const secim = stil.getPropertyValue("--terminal-secim").trim();
  return { ...tema, background: stil.backgroundColor, foreground: stil.color, cursor: stil.caretColor, cursorAccent: stil.backgroundColor, selectionBackground: secim, selectionInactiveBackground: secim };
}

//   yer               terminalin kutusu; kurulurken görünür olmalıdır
//   yaziBoyu          piksel
//   girdi(veri, tur)  kabuğa gidecek metin ya da bayt. tur: "yazi", "yapistirma" ya da "rapor"
//                     (fare ve odak raporları, kaydırmanın ürettiği tuşlar: kullanıcı yazmadı)
//   boyutDegisti()    sütun ya da satır sayısı değişti
//   degisti()         görüntü ya da kaydırma konumu değişti
//   secimDegisti(var) seçim yapıldı ya da kalktı; xterm.js yazınca ve boyut değişince kaldırır
export function terminalEkraniKur({ yer, yaziBoyu, girdi, boyutDegisti, degisti, secimDegisti }) {
  const stil = getComputedStyle(yer);
  const terminal = new Terminal({
    fontFamily: stil.fontFamily,
    fontSize: yaziBoyu,
    // xterm.js bunu yazı boyuyla değil harfin kendi yüksekliğiyle çarpar; 1 zaten boyun 1,3 katıdır.
    // Fazlası hem satır yer hem de çerçeve çizgilerinin arasını açar.
    lineHeight: 1,
    fontWeightBold: "700",
    cursorInactiveStyle: "outline",
    scrollback: 5000,
    theme: temaOku(stil),
    allowProposedApi: true,   // terminal.unicode bunu ister
    windowOptions: PENCERE_IZNI,
  });
  terminal.unicode.register(GENISLIK_SAGLAYICI);
  terminal.unicode.activeVersion = GENISLIK_SAGLAYICI.version;
  const sigdirici = new FitAddon();
  terminal.loadAddon(sigdirici);
  terminal.open(yer);
  // xterm.js imleci ilk odağa dek çizmez, bunun ayarı da yoktur. Okumak için girilmiş
  // olabilir: klavye açılmadan da imlecin yeri görünsün.
  terminal._core?._showCursor?.();

  // Otomatik düzeltme ve büyük harf komutu bozar. Üçünü xterm.js de kapatır, sonuncular
  // iOS'un satır içi tahmini ile parola önerisidir.
  const ozellikler = { autocapitalize: "none", autocorrect: "off", spellcheck: "false", autocomplete: "off", writingsuggestions: "false", "aria-label": "Terminal girişi" };
  for (const [ad, deger] of Object.entries(ozellikler)) terminal.textarea.setAttribute(ad, deger);

  let tur = "yazi";
  const olarak = (gecici, is) => { tur = gecici; try { is(); } finally { tur = "yazi"; } };
  // Yapıştırmayı (klavyeden ⌘V, iOS menüsü) xterm.js kendisi işler; önce kimin yolladığı yazılır.
  yer.addEventListener("paste", (o) => {
    o.preventDefault();
    o.stopPropagation();
    yapistir(o.clipboardData?.getData("text/plain") ?? "");
  }, true);
  const yapistir = (metin) => olarak("yapistirma", () => terminal.paste(metin));

  terminal.onData((metin) => {
    const rapor = raporMu(metin);
    if (!rapor) yansi.yazildi();
    girdi(metin, rapor ? "rapor" : tur);
  });
  // Eski fare kiplerinin raporları UTF-8 değildir, her harf bir bayttır.
  terminal.onBinary((metin) => girdi(Uint8Array.from(metin, (h) => h.charCodeAt(0)), "rapor"));
  terminal.onResize(boyutDegisti);
  terminal.onWriteParsed(degisti);
  terminal.onScroll(degisti);
  terminal.onSelectionChange(() => secimDegisti(terminal.hasSelection()));

  // Klavye bir dokunuşun içinde verilen odakla açılır; açılışta kendiliğinden açılmaz.
  yer.addEventListener("click", () => terminal.focus());

  let kare = 0;
  let yaziSimgeleri = null;
  const yansi = yansiKur({ terminal, yer, hucre: () => hucreBoyu(terminal), degisti });
  const sigdir = () => (yansi.acik ? yansi.izle() : sigdirici.fit());
  const gozcu = new ResizeObserver(() => { cancelAnimationFrame(kare); kare = requestAnimationFrame(sigdir); });
  gozcu.observe(yer);

  const tampon = () => terminal.buffer.active;
  function izgara() {
    const k = terminal.element.querySelector(".xterm-screen").getBoundingClientRect();
    return { k, en: k.width / terminal.cols, boy: k.height / terminal.rows };
  }
  const sinirla = (n, alt, ust) => Math.max(alt, Math.min(ust, n));

  return {
    // Metin, klavyeden yazılmış gibi gider.
    yazildi: (metin) => terminal.input(metin, true),
    yapistir,
    odakta: () => document.activeElement === terminal.textarea,
    odakIzle(is) { for (const o of ["focus", "blur"]) terminal.textarea.addEventListener(o, is); },
    okKipi: () => terminal.modes.applicationCursorKeysMode,

    // ---- yazı boyu ----
    yaziBoyuYap(boy) { terminal.options.fontSize = boy; sigdir(); },

    // ---- kaydırma ----
    satirBoyu: () => izgara().boy,
    fareAcik: () => terminal.modes.mouseTrackingMode !== "none",
    ustSatirlar: () => [ustSatir(terminal, 0), ustSatir(terminal, 1)],
    // Kendi geri kaydırmasında yukarı çıkıldı mı (tmux'ta böyle bir geçmiş yoktur).
    yukarida: () => tampon().viewportY < tampon().baseY || yansi.yukarida(),
    alta() { terminal.scrollToBottom(); yansi.alta(); },
    kaydir: (satir) => terminal.scrollLines(-satir),
    // Başka bir uygulamadaki terminal gösterilecek ya da bırakıldı (yansi.js).
    yansit: yansi.yansit,
    gezdir: yansi.gezdir,
    kendiGecmisi: () => tampon().type === "normal",
    // Tekerlek olayını xterm.js programın istediği biçime çevirir (fare raporu ya da ok tuşu).
    tekerlek(adim, nokta) {
      const { k, boy } = izgara();
      // En alt ve üst satır dışarıda: tmux'un durum satırında tekerlek pencere değiştirir.
      const olay = { deltaY: adim > 0 ? -1 : 1, deltaMode: 1, clientX: sinirla(nokta.x, k.left + 1, k.right - 1), clientY: sinirla(nokta.y, k.top + boy * 1.5, k.bottom - boy * 1.5), bubbles: true, cancelable: true };
      olarak("rapor", () => { for (let i = 0; i < Math.abs(adim); i++) terminal.element.dispatchEvent(new WheelEvent("wheel", olay)); });
    },

    // ---- seçim ---- (sıra: cekirdek/secim.js)
    hucre(nokta) {
      const { k, en, boy } = izgara();
      const x = sinirla(Math.floor((nokta.x - k.left) / en), 0, terminal.cols - 1);
      const y = sinirla(Math.floor((nokta.y - k.top) / boy), 0, terminal.rows - 1);
      return (tampon().viewportY + y) * terminal.cols + x;
    },
    sozcuk(sira) {
      const satir = Math.floor(sira / terminal.cols);
      const cizgi = tampon().getLine(satir);
      const hucreler = Array.from({ length: terminal.cols }, (_, x) => { const h = cizgi?.getCell(x); return h?.getWidth() === 0 ? null : h?.getChars() ?? ""; });
      const { bas, son } = sozcukBul(hucreler, sira % terminal.cols);
      return { bas: satir * terminal.cols + bas, son: satir * terminal.cols + son };
    },
    sec: ({ bas, son }) => terminal.select(bas % terminal.cols, Math.floor(bas / terminal.cols), son - bas + 1),
    secimMetni: () => terminal.getSelection(),
    secimiKaldir: () => terminal.clearSelection(),

    boyut: () => ({ sutun: terminal.cols, satir: terminal.rows }),
    yaz(bayt, ilk) {
      if (ilk) {
        terminal.write(SIFIRLA);
        yaziSimgeleri = yaziSimgeleriKur();
      }
      terminal.write(yaziSimgeleri(bayt));
    },
    temizle: () => terminal.reset(),
    sigdir,
    klavyeyiKapat: () => terminal.blur(),
    kapat() {
      cancelAnimationFrame(kare);
      gozcu.disconnect();
      terminal.dispose();
    },
  };
}
