// Terminal kapağının akışı: oturum listesi, oturumlar arası geçiş, hap menüsü, ad verme, bitirme.
// Bağlantı cekirdek/terminal-baglantisi.js'te, xterm.js'in kendisi xterm-ekrani.js'tedir.

import { oge } from "../gorunum/dom.js";
import { yuvarlakDugme } from "../gorunum/bilesenler.js";
import { uyariAc } from "../gorunum/uyari.js";
import { terminalBaglantisiKur } from "../cekirdek/terminal-baglantisi.js";
import { adVerilebilir, bitirilebilir, ilkAdim, oturumlariSirala } from "../cekirdek/oturumlar.js";
import { adVerSayfasi, yeniOturumSayfasi } from "../gorunum/oturum-adi.js";
import { oturumListesi } from "./oturum-listesi.js";
import { telefonKullanimiKur, yaziBoyuOku } from "./telefon-kullanimi.js";

const MENUDEKI_OTURUM = 6;

//   ekranKur(…)           xterm.js sarmalayıcısı (xterm-ekrani.js)
//   ayarlar               telefonun seçimleri: { oku(ad), yaz(ad, deger) }
//   kapakVarMi(ozellik)   menüdeki Ekran satırı ancak o kapak bu sürümde varsa görünür
//   gecmis                açık oturumun adı buradaki adıma yazılır; sayfa bellekten atılıp
//                         yeniden yüklenirse listeye değil aynı oturuma dönülür
export function terminalKapagi({ sahne, mac, istemci, ayarlar, baglantiKur, kapat, gec, kapakVarMi, ekranKur, gecmis = globalThis.history }) {
  const yer = oge("div", { sinif: "terminal-kutusu", hidden: true });
  const not = oge("p", { sinif: "terminal-notu", hidden: true },
    oge("span", {}, "Bağlantı kopunca bu kabuk kapanır. Kalıcı oturum için bu Mac’e tmux kur: ", oge("code", { sinif: "secilir" }, "brew install tmux")),
    yuvarlakDugme({ simge: "kapat", etiket: "Notu kapat", cam: false, bas: () => { not.hidden = true; } }));
  const liste = oturumListesi({ ac: (ad) => oturumaGec(ad), yeni: yeniOturum, adVer, bitir: bitirmeyiSor });
  liste.oge.hidden = true;
  sahne.oge.classList.add("terminal-kapagi");
  sahne.serit();
  sahne.icerik.append(not, yer, liste.oge);

  let ekran = null;
  let kullanim = null;
  let oturumlar = [];
  let gorunen = null;       // "liste" ya da "terminal"
  let kapali = false;
  let sorgu = 0;            // geç gelen liste yanıtı, sonradan açılan ekranı değiştirmesin

  const baglanti = terminalBaglantisiKur({
    istemci, baglantiKur,
    boyutAl: () => ekran.boyut(),
    veri(bayt, ilk) {
      if (ilk) kullanim.baglandi();
      ekran.yaz(bayt, ilk);
    },
    adDegisti(ad) {
      sahne.adYaz(ad);
      adimaYaz(ad);
      listeyiTazele();
    },
    durum(hal, ayrinti) {
      if (hal === "koptu") {
        sahne.hal("koptu", { ...ayrinti, bas: EYLEMLER[ayrinti.eylem] });
        ekran.klavyeyiKapat();
      } else if (hal === "bagli" && baglanti.ad !== null) listeyiTazele();
    },
  });

  // Kabuğa giden her şey buradan geçer; `girdi` metin ya da bayttır.
  const gonder = (girdi) => baglanti.gonder(girdi);

  const EYLEMLER = {
    yeniden: () => baglanti.yenidenDene(),
    kabuk: () => baglanti.yeniKabuk(),
    liste: () => listeyeGec(),
  };

  function goster(hangisi) {
    gorunen = hangisi;
    sahne.oge.dataset.gorunum = hangisi;
    yer.hidden = hangisi !== "terminal";
    liste.oge.hidden = hangisi !== "liste";
    if (hangisi === "liste") not.hidden = true;
  }

  function adimaYaz(ad) {
    const adim = gecmis?.state;
    if (!adim?.veri) return;
    const { pencere: _, ...veri } = adim.veri;
    gecmis.replaceState({ ...adim, veri: { ...veri, oturum: ad } }, "");
  }

  // xterm.js ölçü alabilmek için görünür bir kutuya kurulur; bu yüzden baştan kurulmaz.
  function ekraniKur() {
    ekran = ekranKur({
      yer, yaziBoyu: yaziBoyuOku(ayarlar),
      girdi: (veri, tur) => kullanim.girdi(veri, tur),
      boyutDegisti: () => baglanti.boyutDegisti(),
      degisti: () => kullanim.goruntuDegisti(),
      secimDegisti: (varMi) => kullanim.secimDegisti(varMi),
    });
    kullanim = telefonKullanimiKur({ sahne, yer, ekran, baglanti, gonder, ayarlar });
  }

  function ekraniHazirla(yansiyor) {
    sorgu += 1;
    goster("terminal");
    if (ekran) {
      kullanim.birak();
      ekran.temizle();
    } else ekraniKur();
    ekran.yansit(yansiyor);
    ekran.sigdir();
  }

  // Başka bir uygulamada (iTerm, Orca) açık duran terminal. Geçmiş adımı onu zaten taşır.
  function pencereyeGec({ id, ad }) {
    ekraniHazirla(true);
    not.hidden = true;
    sahne.adYaz(ad || mac.ad);
    baglanti.ac(null, { yansit: id });
  }

  // `ad` null ise tmux'suz kabuk.
  function terminaleGec(ad, secenek) {
    ekraniHazirla(false);
    not.hidden = ad !== null;
    sahne.adYaz(ad ?? mac.ad);
    adimaYaz(ad);
    baglanti.ac(ad, secenek);
  }
  // Listedeki ad bayat olabilir; oturum bu arada bittiyse yenisi açılmaz, söylenir.
  const oturumaGec = (ad) => terminaleGec(ad, { bakarak: true });

  async function oturumAc(ad) {
    const acilan = await istemci.oturumAc(ad);
    if (!kapali) terminaleGec(acilan);
  }

  function yeniOturum() {
    yeniOturumSayfasi({ oturumlar, ac: oturumAc, kok: sahne.oge });
  }

  // Açık olan oturumun yeni adını bağlantı bildirir; başka bir telefondan verilse de öyle gelir.
  function adVer(ad) {
    adVerSayfasi({
      ad, oturumlar, kok: sahne.oge,
      async ver(yeni) {
        await istemci.oturumAdlandir(ad, yeni);
        await listeyiTazele();
        if (!kapali && gorunen === "liste") liste.ciz(oturumlar);
      },
    });
  }

  async function listeyiTazele() {
    try {
      const yanit = await istemci.oturumlar();
      if (!kapali) oturumlar = yanit.oturumlar;
    } catch { /* menüde eldeki liste kalır */ }
  }

  // `once`: liste sorulmadan yapılacak iş (oturumu bitirmek); hatası listenin üstünde yazar.
  async function listeyeGec(once) {
    const bu = ++sorgu;
    kullanim?.birak();
    baglanti.birak();
    ekran?.klavyeyiKapat();
    adimaYaz(undefined);
    sahne.adYaz(mac.ad);
    // Görünen liste yenilenirken yerinde kalır, boşalıp dolmaz.
    if (gorunen !== "liste" || sahne.oge.dataset.hal === "koptu") {
      goster("liste");
      liste.bekle();
      sahne.hal("baglaniyor");
    }
    const hata = await once?.();
    try {
      const yanit = await istemci.oturumlar();
      if (kapali || bu !== sorgu) return;
      if (!yanit.tmux) return void terminaleGec(null);
      oturumlar = yanit.oturumlar;
      liste.ciz(oturumlar, hata);
      sahne.hal("bagli");
    } catch (h) {
      if (!kapali && bu === sorgu) acilamadi("Oturumlar alınamadı", h, () => listeyeGec());
    }
  }

  function acilamadi(baslik, h, yeniden) {
    // İleti ortada yazar; altında eski satırlar kalırsa ikisi de okunmaz.
    liste.bosalt();
    sahne.hal("koptu", { baslik, metin: h.mesaj, dugme: "Yeniden Dene", bas: yeniden });
  }

  function bitirmeyiSor(ad) {
    uyariAc({
      baslik: `“${ad}” bitirilsin mi?`, metin: "Oturumda çalışan işler durur. Bu geri alınamaz.", eylem: "Bitir", kok: sahne.oge,
      bas: () => listeyeGec(async () => {
        try {
          await istemci.oturumBitir(ad);
          return null;
        } catch (h) {
          return h.kod === "oturum-yok" ? null : { baslik: "Oturum bitirilemedi", metin: h.mesaj };
        }
      }),
    });
  }

  function menu() {
    const pencere = baglanti.pencere;
    if (gorunen === "terminal" && pencere !== null) {
      // Ekrana geçince o terminal önde dursun; öne getirilemezse de ekran açılır.
      const ekrandaAc = async () => { await istemci.ajanGoster(pencere).catch(() => {}); if (!kapali) gec("ekran"); };
      return [
        [{ metin: "Oturumlar", simge: "terminal", bas: () => listeyeGec() }, mac.ozellikler?.ekran && kapakVarMi("ekran") && { metin: "Ekranda Aç", simge: "ekran", bas: ekrandaAc }],
        [{ metin: "Bağlantıyı Kes", simge: "kes", bas: kapat }],
      ];
    }
    const ekranSatiri = mac.ozellikler?.ekran && kapakVarMi("ekran") && { metin: "Ekran", simge: "ekran", bas: () => gec("ekran") };
    if (gorunen !== "terminal") return [[{ metin: "Yenile", simge: "yenile", bas: () => listeyeGec() }, ekranSatiri]];
    const ad = baglanti.ad;
    // tmux yoksa oturum da yoktur; bağlantıyı kesmek kabuğu bitirir.
    if (ad === null) return [[ekranSatiri], [{ metin: "Bağlantıyı Kes", simge: "kes", yikici: true, bas: kapat }]].filter((b) => b.some(Boolean));
    listeyiTazele();
    const acik = oturumlar.find((o) => o.ad === ad);
    const digerleri = oturumlariSirala(oturumlar).filter((o) => o.ad !== ad).slice(0, MENUDEKI_OTURUM - 1);
    return [
      [{ metin: ad, secili: true, bas() {} }, ...digerleri.map((o) => ({ metin: o.ad, secili: false, bas: () => oturumaGec(o.ad) }))],
      [{ metin: "Oturumlar", simge: "terminal", bas: () => listeyeGec() }, { metin: "Yeni Oturum…", simge: "arti", bas: yeniOturum }, ekranSatiri],
      [
        adVerilebilir(acik) && { metin: "Ad Ver…", simge: "kalem", bas: () => adVer(ad) },
        { metin: "Bağlantıyı Kes", simge: "kes", bas: kapat },
        bitirilebilir(acik) && { metin: "Oturumu Bitir…", simge: "sil", yikici: true, bas: () => bitirmeyiSor(ad) },
      ],
    ];
  }
  sahne.hapMenusu(menu);

  async function basla() {
    const istenen = gecmis?.state?.veri?.pencere;
    if (typeof istenen?.id === "string") return pencereyeGec(istenen);
    const bu = ++sorgu;
    let baslik = "Oturumlar alınamadı";
    sahne.hal("baglaniyor");
    try {
      const yanit = await istemci.oturumlar();
      if (kapali || bu !== sorgu) return;
      oturumlar = yanit.oturumlar;
      const adim = ilkAdim(yanit, gecmis?.state?.veri?.oturum);
      if (adim.tur === "kabuk") return void terminaleGec(null);
      if (adim.tur === "oturum") return void terminaleGec(adim.ad);
      if (adim.tur === "yeni") {
        baslik = "Oturum açılamadı";
        return void await oturumAc();
      }
      goster("liste");
      liste.ciz(oturumlar);
      sahne.hal("bagli");
    } catch (h) {
      if (!kapali && bu === sorgu) acilamadi(baslik, h, basla);
    }
    return undefined;
  }

  // Liste açıkken telefon kilitlenip açılırsa oturumlar değişmiş olabilir.
  async function gorunurluk() {
    if (document.visibilityState !== "visible" || gorunen !== "liste") return;
    if (sahne.oge.dataset.hal === "koptu") return void listeyeGec();
    const bu = sorgu;
    await listeyiTazele();
    if (!kapali && bu === sorgu) liste.ciz(oturumlar);
  }
  document.addEventListener("visibilitychange", gorunurluk);
  basla();

  return {
    kapandi() {
      kapali = true;
      document.removeEventListener("visibilitychange", gorunurluk);
      kullanim?.birak();
      baglanti.birak();
      kullanim?.kapat();
      ekran?.kapat();
    },
  };
}
