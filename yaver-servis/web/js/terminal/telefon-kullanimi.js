// Terminalin telefonda kullanılması: ek tuş satırı, parmakla kaydırma, yazı boyu, seçip
// kopyalama ve yapıştırma. Kabuğa giden her şey `gonder` ile çıkar.
//
// Geçmiş iki ayrı yerdedir. tmux varsa geçmiş onundur: parmak tekerlek raporuna çevrilir, tmux
// kendi geçmiş kipine geçer. O kipte basılan harfler kabuğa değil tmux'a gider; bu yüzden
// yazmaya başlanınca önce kipten çıkılır. tmux yoksa xterm.js'in kendi geçmişi kayar.

import { oge } from "../gorunum/dom.js";
import { dugme, yuvarlakDugme } from "../gorunum/bilesenler.js";
import { bildir } from "../gorunum/bildirim.js";
import { tusCubugu } from "../gorunum/tus-cubugu.js";
import { degistiricilerKur } from "../cekirdek/degistiriciler.js";
import { dokunmaKur } from "../cekirdek/dokunma.js";
import { kaydiriciKur } from "../cekirdek/kaydirma.js";
import { secimCapasi, secimUzat } from "../cekirdek/secim.js";
import { kontrolUygula, tmuxKonumu, tusDizisi } from "../cekirdek/terminal-tuslari.js";

const EN_KUCUK_YAZI = 10, EN_BUYUK_YAZI = 20;   // depo.js'teki sınırlarla aynı
const VARSAYILAN_YAZI = 13;
const YAZI_AYARI = "terminalYazi";
// Bir tekerlek adımının kaydırdığı satır: tmux'un varsayılan bağlaması ve programların çoğu.
const TMUX_ADIMI = 5, PROGRAM_ADIMI = 3;
const GECMISTEN_CIK = "q";
// Görünen yer bundan kısaysa (Safari sekmesinde yatay tutuş ve açık klavye) tuş satırı
// gizlenir; yoksa terminale tek satır bile kalmıyor.
const EN_KISA_YER = 110;

const harf = (ad, etiket) => ({ ad, metin: ad, etiket, tek: true });
const ok = (ad, metin, etiket) => ({ ad, metin, etiket, yinele: true });
const TUSLAR = [
  [{ ad: "esc", metin: "esc", etiket: "Escape" }, { ad: "tab", metin: "tab", etiket: "Tab" }, { ad: "kontrol", metin: "⌃", etiket: "Control", degistirici: true }],
  [ok("sol", "←", "Sol ok"), ok("asagi", "↓", "Aşağı ok"), ok("yukari", "↑", "Yukarı ok"), ok("sag", "→", "Sağ ok")],
  [harf("|", "Dik çizgi"), harf("/", "Bölü"), harf("~", "Yaklaşık işareti"), harf("-", "Tire")],
  [{ ad: "yapistir", simge: "yapistir", etiket: "Yapıştır" }, { ad: "yazi-boyu", simge: "yazi-boyu", etiket: "Yazı boyutu" }],
];
const HARFLER = new Set(["|", "/", "~", "-"]);

// Terminalin denetimlerine dokunmak yazı alanının odağını almaz; klavye açıksa açık kalır.
const odagiKoru = (oge) => oge.addEventListener("mousedown", (o) => o.preventDefault());

export const yaziBoyuOku = (ayarlar) => ayarlar?.oku(YAZI_AYARI) ?? VARSAYILAN_YAZI;

//   ekran     xterm-ekrani.js'in verdiği nesne
//   baglanti  { ad, fareAc() }; ad null ise tmux yoktur
export function telefonKullanimiKur({ sahne, yer, ekran, baglanti, gonder, ayarlar, pano = globalThis.navigator?.clipboard, gorunen = globalThis.visualViewport }) {
  const degistiriciler = degistiricilerKur({ degisti: () => cubuk.degistiricileriCiz() });
  const tmuxta = () => baglanti.ad !== null;
  // Başka bir uygulamadaki terminal: boyu telefona uymaz, parmak önce ekranın içinde gezdirir.
  const yansiyor = () => baglanti.pencere != null;

  // ---- geçmiş ----

  // Geçmiş kipine parmakla girildi ya da bağlanınca öyle bulundu. Klavyeden (⌃B [) bilerek
  // girildiyse tuşlar tmux'undur, kipten çıkılmaz.
  let gezildi = false;
  let adimSayisi = 0;       // bu harekette atılan
  let konum = null;         // tmux geçmişinde kaç satır yukarıda; gezilmiyorsa null
  let parmak = { x: 0, y: 0 };
  const asagi = yuvarlakDugme({ simge: "asagi", etiket: "En alta in", bas: () => gecmistenDon() });
  asagi.classList.add("terminal-asagi");
  odagiKoru(asagi);

  function adimBoyu(yon) {
    // tmux'ta ilk adım yalnızca geçmişi açar, satır kaydırmaz; onun için uzun yol beklenmez.
    const acacak = konum === null && yon > 0 && adimSayisi === 0;
    if (tmuxta()) return ekran.satirBoyu() * (acacak ? 1 : TMUX_ADIMI);
    if (yansiyor()) return 1;
    return ekran.satirBoyu() * (ekran.fareAcik() ? PROGRAM_ADIMI : 1);
  }
  const kaydirici = kaydiriciKur({
    adimBoyu,
    adim(n) {
      if (yansiyor()) return ekran.gezdir(0, n);
      if (!tmuxta() && ekran.kendiGecmisi() && !ekran.fareAcik()) return ekran.kaydir(n);
      if (tmuxta() && !ekran.fareAcik()) return baglanti.fareAc();
      adimSayisi += 1;
      if (n > 0) gezildi = true;
      // tmux en alta varınca kipten kendisi çıkar; yeni görüntü gelmeden yazılırsa çıkılmış sayılır.
      else if (konum !== null && (konum += n * TMUX_ADIMI) <= 0) konum = null;
      return ekran.tekerlek(n, parmak);
    },
  });

  function goruntuDegisti() {
    if (tmuxta()) konum = gezildi ? tmuxKonumu(ekran.ustSatirlar()) : null;
    asagi.hidden = tmuxta() ? !konum : !ekran.yukarida();
  }
  function gecmistenDon() {
    kaydirici.dur();
    if (!tmuxta()) ekran.alta();
    else if (konum !== null) gonder(GECMISTEN_CIK);
    gezildi = false;
    konum = null;
    asagi.hidden = true;
  }

  // ---- tuşlar ----

  const cubuk = tusCubugu({
    etiket: "Terminal tuşları", gruplar: TUSLAR, degistiriciler, bas: tusaBasildi,
    sabit: { ad: "klavye-indir", simge: "klavye-indir", etiket: "Klavyeyi indir" },
  });
  const odakDegisti = () => cubuk.sabitGoster(ekran.odakta());

  function tusaBasildi(ad) {
    if (HARFLER.has(ad)) return ekran.yazildi(ad);
    switch (ad) {
      case "yapistir": return panodanYapistir();
      case "klavye-indir": return ekran.klavyeyiKapat();
      case "yazi-boyu": return boyTuslari();
      case "kucult": return yaziBoyuYap(boy - 1);
      case "buyut": return yaziBoyuYap(boy + 1);
      case "boy-bitti": return boyTuslariniKapat();
      default: {
        const kontrol = degistiriciler.harca().has("kontrol");
        gecmistenDon();
        return gonder(tusDizisi(ad, { kontrol, uygulamaKipi: ekran.okKipi() }));
      }
    }
  }

  // xterm.js'ten gelen girdi: klavye, yapıştırma ve raporlar.
  function girdi(veri, tur) {
    if (tur !== "rapor") gecmistenDon();
    if (tur === "yazi" && degistiriciler.harca().has("kontrol") && [...veri].length === 1) veri = kontrolUygula(veri);
    gonder(veri);
  }

  async function panodanYapistir() {
    let metin;
    try {
      // iOS sormadan vermez: küçük bir "Yapıştır" baloncuğu çıkar, dışına dokunmak vazgeçmektir.
      metin = await pano.readText();
    } catch { return; }
    if (metin) ekran.yapistir(metin);
    else bildir("Panoda metin yok", "bilgi");
  }

  // ---- yazı boyu ----

  let boy = yaziBoyuOku(ayarlar);
  let kistirmaBasi = boy;
  let boySeciliyor = false;

  function boyTuslari() {
    boySeciliyor = true;
    cubuk.gruplariYaz([[
      { ad: "kucult", simge: "yazi-kucult", etiket: "Yazıyı küçült" }, { metin: String(boy), metinMi: true }, { ad: "buyut", simge: "yazi-buyut", etiket: "Yazıyı büyüt" },
    ], [{ ad: "boy-bitti", metin: "Bitti" }]]);
  }
  function boyTuslariniKapat() {
    if (!boySeciliyor) return;
    boySeciliyor = false;
    cubuk.gruplariYaz(TUSLAR);
  }
  function yaziBoyuYap(yeni) {
    yeni = Math.max(EN_KUCUK_YAZI, Math.min(EN_BUYUK_YAZI, yeni));
    if (yeni === boy) return;
    boy = yeni;
    ekran.yaziBoyuYap(boy);
    ayarlar?.yaz(YAZI_AYARI, boy);
    if (boySeciliyor) boyTuslari();
  }

  // ---- seçim ----

  let secim = null, capa = null;
  const secimSeridi = oge("div", { sinif: "secim-seridi", role: "toolbar", "aria-label": "Seçim", hidden: true },
    dugme({ metin: "Vazgeç", simge: "kapat", bas: () => ekran.secimiKaldir() }),
    dugme({ metin: "Kopyala", simge: "kopyala", tur: "dugme-soluk", bas: kopyala }));
  odagiKoru(secimSeridi);

  function sec(yeni) { secim = yeni; ekran.sec(yeni); }
  function secimDegisti(varMi) {
    if (!varMi) secim = capa = null;
    secimSeridi.hidden = !varMi;
    if (varMi) sahne.oge.dataset.secim = "";
    else delete sahne.oge.dataset.secim;
  }
  async function kopyala() {
    const metin = ekran.secimMetni();
    try {
      await pano.writeText(metin);
    } catch {
      return bildir("Kopyalanamadı", "uyari");
    }
    ekran.secimiKaldir();
    return bildir("Kopyalandı");
  }

  // ---- parmak ----

  const dokunma = dokunmaKur({
    secimdeMi: () => secim !== null,
    serbestMi: yansiyor,
    dokundu: () => kaydirici.dur(),
    surukle(dy, dx) {
      if (yansiyor()) ekran.gezdir(dx, 0);
      kaydirici.surukle(dy);
    },
    birak: (hiz) => kaydirici.savur(hiz),
    uzunBas(nokta) { capa = ekran.sozcuk(ekran.hucre(nokta)); sec(capa); },
    secimiTasi(nokta, ilk) {
      const uc = ekran.hucre(nokta);
      if (ilk) capa = secimCapasi(secim, uc);
      sec(secimUzat(capa, uc));
    },
    secimiBirak: () => ekran.secimiKaldir(),
    kistir(oran, ilk) {
      if (ilk) kistirmaBasi = boy;
      else yaziBoyuYap(Math.round(kistirmaBasi * oran));
    },
  });
  // `touch-action: none` yetmez: Safari kıstırmayı sekme görünümüne geçmek için kendisi kullanır.
  const safariyiDurdur = (o) => { if (o.touches.length > 1) o.preventDefault(); };
  const noktalar = (o) => [...o.touches].map((t) => ({ x: t.clientX, y: t.clientY }));
  const olaylar = {
    touchstart(o) {
      safariyiDurdur(o);
      [parmak] = noktalar(o);
      adimSayisi = 0;
      dokunma.basla(noktalar(o), o.timeStamp);
    },
    touchmove(o) {
      safariyiDurdur(o);
      dokunma.tasi(noktalar(o), o.timeStamp);
      [parmak] = noktalar(o);
    },
    touchend(o) { if (dokunma.bitir(noktalar(o), o.timeStamp)) o.preventDefault(); },
    touchcancel() { dokunma.iptal(); },
    gesturestart(o) { o.preventDefault(); },
  };
  for (const [tur, is] of Object.entries(olaylar)) yer.addEventListener(tur, is, { passive: false });

  function yeriOlc() {
    if (gorunen && gorunen.height < EN_KISA_YER) sahne.oge.dataset.dar = "";
    else delete sahne.oge.dataset.dar;
  }
  gorunen?.addEventListener("resize", yeriOlc);
  yeriOlc();

  asagi.hidden = true;
  sahne.alt.append(cubuk.oge);
  sahne.oge.append(asagi, secimSeridi);
  ekran.odakIzle(odakDegisti);
  odakDegisti();

  return {
    girdi, goruntuDegisti, secimDegisti,
    baglandi() { gezildi = true; },
    // Oturumdan çıkılıyor. Geçmişte bırakılan oturum Mac'te de öyle kalır, sonra yazılanı yutardı.
    birak() {
      gecmistenDon();
      degistiriciler.sifirla();
      ekran.secimiKaldir();
      boyTuslariniKapat();
    },
    kapat() {
      kaydirici.dur();
      dokunma.iptal();
      cubuk.birak();
      gorunen?.removeEventListener("resize", yeriOlc);
    },
  };
}
