// Uzak ekran: Mac'in görüntüsü, Mac'e giriş, parmak hareketleri ve kopunca geri dönüş. Bileti, yeniden bağlanmayı
// ve kapanış kodlarını bağlantı bekçisi yürütür; burası parçaları birbirine bağlar.

import { ekranGirisiKur } from "../cekirdek/ekran-girisi.js";
import { ekranYorumcusuKur } from "../cekirdek/ekran-yorumcusu.js";
import { uzakTuslarKur } from "../cekirdek/uzak-tuslar.js";
import { aracCubuguKur } from "../ekran/arac-cubugu.js";
import { ekranaBaglan } from "../ekran/baglanti.js";
import { girdiKur } from "../ekran/girdi.js";
import { girisSayfasi } from "../ekran/giris-sayfasi.js";
import { goruntuKur } from "../ekran/goruntu.js";
import { hareketKatmaniKur } from "../ekran/hareket-katmani.js";
import { hareketSayfasi } from "../ekran/hareket-sayfasi.js";
import { uzakKlavyeKur } from "../ekran/klavye.js";
import { novncYukle } from "../ekran/novnc.js";
import { tusSatiriKur } from "../ekran/tus-satiri.js";
import { bildir } from "../gorunum/bildirim.js";
import { stilYukle } from "../gorunum/kapak.js";
import { itilenVarMi, kapakVarMi } from "./kayit.js";

export const stiller = ["/stil/ekran.css"];

const KIP_BILDIRIMI = 1500;
// Menü, satırına dokunulduktan bu kadar sonra belgeden kalkar (gorunum/menu.js).
const MENU_KAPANISI = 250;
const EN_KISA_YER = 110;
const KIP_METINLERI = {
  dortgen: ["İzleme dörtgeni: imleç parmağınla kayar", "imlec"],
  dogrudan: ["Doğrudan: dokunduğun yere tıklar", "parmak"],
};

// Kapak bunu bekleyip açılır.
export const hazirla = novncYukle;
// Bu modül boş vakitte getirilir (bkz. kayit.js); gerisi de o zaman iner ki sayfanın geldiği
// Mac sonradan kapansa da ekran açılabilsin. Ağ yoksa kapak açılırken yeniden denenir.
Promise.all([novncYukle(), ...stiller.map(stilYukle)]).catch(() => {});

// Hap menüsünden açılan alt ekranlar; kapak altlarında bağlı kalır.
const ALT_EKRANLAR = [["dosya", "Dosyalar", "klasor"], ["pano", "Pano", "pano"]];

export function kapakBaslat({ sahne, mac, istemci, tercih, baglantiKur, kapat, gec, altEkranAc }) {
  let sayfa = null;
  let anlatim = null;
  sahne.oge.classList.add("uzak-ekran");
  const goruntu = goruntuKur(sahne.icerik, { boyutDegisti: () => yorumcu.tazele() });
  const girdi = girdiKur({ goruntu, tiklandi: () => tuslar.tiklandi() });
  const tuslar = uzakTuslarKur({ tus: (kod, basili) => girdi.tus(kod, null, basili), degisti: () => tusSatiri.degistiricileriCiz() });
  const klavye = uzakKlavyeKur({
    kap: sahne.oge, tuslar,
    degisti(acik) {
      if (acik) sahne.oge.dataset.klavye = "";
      else delete sahne.oge.dataset.klavye;
      goruntu.klavye(acik);
      // Kapanınca araçlar yerine döner.
      if (!acik) araclar.ac();
    },
  });
  const tusSatiri = tusSatiriKur({ tuslar, klavyeyiKapat: klavye.kapat });
  const yorumcu = ekranYorumcusuKur({ goruntu, girdi, kip: tercih.oku("ekranKipi") ?? undefined });
  const katman = hareketKatmaniKur({
    kutu: goruntu.kutu,
    olay(ad, veri) {
      if (ad === "degdi") araclar.dokunuldu();
      yorumcu.olay(ad, veri);
    },
  });
  const araclar = aracCubuguKur({
    sahne, kip: yorumcu.kip,
    kipDegisti(kip) {
      yorumcu.kipSec(kip);
      tercih.yaz("ekranKipi", kip);
      bildir(...KIP_METINLERI[kip], KIP_BILDIRIMI);
    },
    klavyeAc: klavye.ac,
    uygulamaDegistir: () => tuslar.kisayol(["komut"], "tab"),
    menu: () => [[{ metin: "Hareketler", simge: "parmak", bas: hareketleriAnlat }]],
    kose: tercih.oku("ekranKosesi") ?? "sag-alt",
    koseDegisti: (kose) => tercih.yaz("ekranKosesi", kose),
  });
  sahne.alt.append(tusSatiri.oge);
  // Görünen yer çok kısaysa (yatayda klavye) tuş satırı görüntüye hiç yer bırakmıyor.
  const gorunen = globalThis.visualViewport;
  function yeriOlc() {
    if (gorunen.height < EN_KISA_YER) sahne.oge.dataset.dar = "";
    else delete sahne.oge.dataset.dar;
  }
  gorunen?.addEventListener("resize", yeriOlc);
  // iPhone yatayken Dynamic Island'ın hangi yanda olduğunu yalnızca açı söyler.
  const yon = globalThis.screen?.orientation;
  const adayaBak = () => sahne.oge.classList.toggle("ada-sagda", yon?.angle === 270);
  yon?.addEventListener("change", adayaBak);
  adayaBak();
  // Kapak büyüyerek açılır; noVNC o sırada ölçtüyse dokunulan yer kayar.
  sahne.oge.addEventListener("animationend", goruntu.yerlestir);

  const giris = ekranGirisiKur({
    adOku: () => tercih.oku("ekranKullanici"),
    adYaz: (ad) => tercih.yaz("ekranKullanici", ad),
    hatirlaOku: () => tercih.oku("ekranHatirla"),
    hatirlaYaz: (acik) => tercih.yaz("ekranHatirla", acik),
    sor(soru) {
      sayfa ??= girisSayfasi({ baslik: mac.ad, gonder: giris.gonder, vazgecildi() { sayfa = null; kapat(); } });
      sayfa.sor(soru);
    },
    baglan: () => bekci.baslat(),
  });

  function sayfayiKapat() {
    sayfa?.kapat();
    sayfa = null;
  }

  function hareketleriAnlat() { anlatim = hareketSayfasi(); }

  function hareketleriTanit() {
    if (tercih.varMi("hareketlerGoruldu")) return;
    tercih.yaz("hareketlerGoruldu", true);
    hareketleriAnlat();
  }

  const bekci = baglantiKur({
    bagla: (hedef, uc) => ekranaBaglan({ hedef, goruntu, girdi, giris, ...uc }),
    durum(ad, ayrinti) {
      // Bağlantının hâli hapta yazar; küçülmüşse geri açılır.
      araclar.ac();
      if (ad === "bagli") {
        tuslar.baglandi();
        sayfayiKapat();
        hareketleriTanit();
      }
      if (ad === "yeniden") tuslar.koptu();
      if (ad !== "koptu") return;
      tuslar.koptu();
      klavye.kapat();
      // Neden kapağın ortasında yazar; giriş sayfası onu örtmesin.
      sayfayiKapat();
      // Telefon başka bir Tailscale hesabına geçmiş: parola bellekte beklemesin.
      if (ayrinti.neden === "izin-yok") giris.unut();
      else giris.birak();
    },
  });

  // Mac'teki kayıt silinir; açık bağlantı sürer, sıradaki bağlantı parolayı sorar.
  async function parolayiUnut() {
    // Bildirim en üstteki açık katmana konur; kapanmakta olan menüye konursa onunla birlikte
    // kalkar ve yakındaki bir Mac'in çabuk gelen yanıtı hiç görünmez.
    const menuKalkti = new Promise((tamam) => { setTimeout(tamam, MENU_KAPANISI); });
    try {
      await istemci.ekranGirisiniUnut();
    } catch (hata) {
      await menuKalkti;
      return bildir(hata?.mesaj ?? "Parola unutulamadı. Yeniden dene.", "uyari");
    }
    giris.kayitSilindi();
    await menuKalkti;
    return bildir("Mac’indeki kayıtlı parola silindi", "onay");
  }

  const kipSatiri = (ad, metin, simge) => ({ metin, simge, secili: goruntu.kip === ad, bas: () => goruntu.kipSec(ad) });
  // Mac'in sunmadığı özellik hiç gösterilmez.
  sahne.hapMenusu(() => [
    [
      kapakVarMi("terminal") && mac.ozellikler?.terminal && { metin: "Terminal", simge: "terminal", bas: () => gec("terminal") },
      ...ALT_EKRANLAR.filter(([ozellik]) => itilenVarMi(ozellik) && mac.ozellikler?.[ozellik])
        .map(([ozellik, metin, simge]) => ({ metin, simge, bas: () => altEkranAc(ozellik) })),
    ],
    [kipSatiri("sigdir", "Sığdır", "sigdir"), kipSatiri("gercek", "Gerçek Boyut", "gercek-boy")],
    [
      giris.kayitli && { metin: "Parolayı Unut", simge: "sil", bas: parolayiUnut },
      { metin: "Bağlantıyı Kes", simge: "kes", yikici: true, bas: kapat },
    ],
  ].filter((bolum) => bolum.some(Boolean)));

  bekci.baslat();
  return {
    kapandi() {
      sayfayiKapat();
      anlatim?.kapat();
      yon?.removeEventListener("change", adayaBak);
      katman.iptal();
      yorumcu.birak();
      araclar.kapat();
      klavye.kapat();
      tusSatiri.birak();
      gorunen?.removeEventListener("resize", yeriOlc);
      giris.unut();
      goruntu.kapat();
    },
  };
}
