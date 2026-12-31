// Tek bir ekran bağlantısı: WebSocket'i açar, giriş iletisini yollar, noVNC'ye verir, olanları
// giriş makinesine, görüntü katmanına ve bağlantı bekçisine dağıtır.
//
// Mac'e girişi servis yapar ve noVNC'ye "giriş gerekmez" der; noVNC parolayı hiç görmez.

import { ekranOlcegiKur, olcekSec } from "../cekirdek/ekran-olcegi.js";
import { novnc } from "./novnc.js";

// Bağlantı bu sürede açılmazsa ölmüştür.
const ACILIS_SURESI = 20_000;
// Giriş iletisinden sonra görüntünün gelmesi için. Servis en çok 43 sn bekler (uygulama, Mac'in
// yanlış denemeden sonra bilerek geciktirdiği yanıt) ve nedenini kapanış koduyla söyler; bu
// süre yalnızca o kapanışın da ulaşmadığı ölü bağlantı içindir.
const GIRIS_SURESI = 50_000;
// Görüntünün uzun kenarı bunu aşmasın. Yan tutulan telefonun ekranı da bu kadardır; fazlasını
// çözmek ve çizmek kareyi geciktirir, göze bir şey katmaz.
const AZAMI_KENAR = 2560;
// ekran.css'teki koşulla aynı.
const FARELI = "(hover: hover) and (pointer: fine)";
const KOPTU = 1006, IC_HATA = 4500;

// `hedef`: { adres, giris }; `giris` biletle gelen "kayitli" ya da "sor"dur.
// Bağlantıyı kapatan işlevi döndürür (bkz. cekirdek/baglanti-bekcisi.js, `bagla`).
export function ekranaBaglan({ hedef, goruntu, girdi, giris, acildi, kapandi }) {
  let ileti = giris.ilkIleti(hedef.giris);
  // Giriş sayfası açıldı. Kullanıcı gönderince yeni biletle yeniden bağlanılır; bu bilet harcanmaz.
  if (!ileti) return () => {};

  let bitti = false;
  const fareli = globalThis.matchMedia?.(FARELI).matches === true;
  const ws = new WebSocket(hedef.adres);
  const yolla = ws.send.bind(ws);
  // Kanal noVNC'ye hazır verilir: kapanış kodunu o söylemez. Bu dinleyiciler onunkilerden önce
  // eklenir; tuvali sayfadan kaldırmadan son kare alınır.
  ws.addEventListener("open", () => {
    yolla(JSON.stringify(ileti));
    ileti = null;
    sayaciKur(GIRIS_SURESI);
  });
  ws.addEventListener("close", (o) => bitir(o.code));
  const olcek = ekranOlcegiKur({
    boyut: () => ({ en: goruntu.tuval.width, boy: goruntu.tuval.height }),
    // Bilgisayarın ekranı büyük, işlemcisi hızlıdır.
    sec: (uzak) => (fareli ? 1 : olcekSec(uzak, AZAMI_KENAR)),
    vazgecildi: () => goruntu.boyutuOku(),
  });
  ws.send = (veri) => { for (const parca of bitti ? [veri] : olcek.cevir(veri)) yolla(parca); };
  let rfb;
  try {
    rfb = new novnc.RFB(goruntu.hedef, ws);
  } catch (hata) {
    // iOS yeni tuvale bellek vermeyebilir. Açık kalan kanal telefonun bağlantı hakkını yerdi.
    bitti = true;
    ileti = null;
    ws.close();
    throw hata;
  }
  rfb.scaleViewport = true;
  rfb.background = "transparent";
  // Parmakla tıklayınca odak klavyenin alanında kalır, yoksa klavye kapanırdı. Faresi ve
  // klavyesi olan aygıtta tuşlar noVNC'nin tuvaline gelir; orada odak gerekir.
  rfb.focusOnClick = fareli;
  goruntu.takip(() => { rfb.scaleViewport = true; }, olcek);
  let sayac = null;
  function sayaciKur(sure) {
    clearTimeout(sayac);
    sayac = setTimeout(() => { bitir(KOPTU); rfb.disconnect(); }, sure);
  }
  sayaciKur(ACILIS_SURESI);

  function sonlandir() {
    bitti = true;
    ileti = null;
    clearTimeout(sayac);
    girdi.birak();
    goruntu.kareSakla();
  }

  function bitir(kod) {
    if (bitti) return;
    sonlandir();
    if (!giris.kapanisYutulur(kod)) kapandi(kod);
  }

  rfb.addEventListener("connect", () => {
    clearTimeout(sayac);
    giris.kabul();
    girdi.bagla(rfb);
    acildi();
  });
  // WebSocket açıkken gelirse noVNC gelen veriyi anlayamamıştır; yeniden denemek aynı yere çıkar.
  rfb.addEventListener("disconnect", () => bitir(IC_HATA));

  return () => {
    if (bitti) return;
    sonlandir();
    rfb.disconnect();
  };
}
