// Giriş noktası: parçaları birbirine bağlar.

import { depoKur, dnsAdiDuzelt } from "./cekirdek/depo.js";
import { ApiHatasi, istemciKur, BEKLENEN_API } from "./cekirdek/istemci.js";
import { macAdresi } from "./cekirdek/adres.js";
import { biletliAdresAl, biletliHedefAl } from "./cekirdek/bilet.js";
import { baglantiBekcisiKur } from "./cekirdek/baglanti-bekcisi.js";
import { donmaOlcerKur } from "./cekirdek/donma.js";
import { ortamBul } from "./cekirdek/ortam.js";
import { ilkEkran, ekranDuzelt } from "./cekirdek/durum.js";
import { macListesiKur } from "./cekirdek/mac-listesi.js";
import { listeKaynagiKur } from "./cekirdek/liste-kaynagi.js";
import { gorselAlicisiKur } from "./cekirdek/gorsel.js";
import { ajanDeposuKur } from "./cekirdek/ajanlar.js";
import { terminalDeposuKur } from "./cekirdek/acik-terminaller.js";
import { yoklayiciKur } from "./cekirdek/yoklayici.js";
import { gezginKur } from "./cekirdek/gezgin.js";
import { kabukBagla } from "./cekirdek/kabuk.js";
import { sahneKur } from "./gorunum/sahne.js";
import { kapakEkrani } from "./gorunum/kapak.js";
import { sayfaAcikMi } from "./gorunum/sayfa.js";
import { ajanSayfasi, pencereSayfasi } from "./gorunum/ajan-sayfasi.js";
import { ikonlariYukle } from "./gorunum/dom.js";
import { logolariYukle } from "./gorunum/program-simgesi.js";
import { anlatimEkrani } from "./ekranlar/anlatim.js";
import { maclerimEkrani } from "./ekranlar/maclerim.js";
import { ajanlarEkrani } from "./ekranlar/ajanlar.js";
import { oturumlarEkrani } from "./ekranlar/oturumlar.js";
import { macEkrani } from "./ekranlar/mac.js";
import { KAPAKLAR, kapakVarMi, kapaklariHazirla } from "./ekranlar/kayit.js";
import { ITILENLER, ITILEN_BASLIKLARI, itilenVarMi, itilenleriHazirla } from "./ekranlar/kayit.js";
import { itilenEkran } from "./gorunum/itilen-ekran.js";

const SIK = 3000;        // yanıt veren Mac
const SEYREK = 10_000;   // gerisi
const AJAN_ARALIGI = 5000;
// Arka planda bundan uzun kalınca eldeki durumlar bilinmiyor sayılır.
const BAYATLAMA = 10_000;
const DENETIM_PAYI = 300;
const HAZIRLIK_GECIKMESI = 4000;
// Açılışta yeni sürüm en çok bu kadar beklenir; sayfanın geldiği Mac kapalıysa açılış bundan
// uzun gecikmez.
const SURUM_BEKLEME = 1000;

const buMac = dnsAdiDuzelt(location.hostname);
const sayfaKonumu = { hostname: location.hostname, port: location.port };
const ortam = ortamBul({
  kullaniciAracisi: navigator.userAgent,
  dokunmaNoktasi: navigator.maxTouchPoints,
  anaEkran: navigator.standalone === true || matchMedia("(display-mode: standalone)").matches,
  kip: new URLSearchParams(location.search).get("kip"),
});

let saklama = null;
try { saklama = window.localStorage; } catch { /* depo bellekte tutar */ }
const depo = depoKur(saklama);
const cevrimici = () => navigator.onLine;
const gorunurMu = () => document.visibilityState === "visible";
let oturumDeposu = null;
try { oturumDeposu = window.sessionStorage; } catch { /* geçiş işaretsiz yapılır */ }
const kabuk = kabukBagla(navigator.serviceWorker, { oturum: oturumDeposu, yenile: () => location.reload() });

// Sayfanın geldiği Mac için adres boştur; öbürlerine kendi adreslerinden gidilir. Bu
// tailnet'in dışındaki bir ada istemci hiç kurulmaz, dolayısıyla hiçbir şey yollanmaz.
const tabanAl = (dnsAdi) => (dnsAdi === buMac ? "" : macAdresi(dnsAdi, sayfaKonumu));
const gidilebilir = (dnsAdi) => tabanAl(dnsAdi) !== null;
const istemciler = new Map();
function istemciAl(dnsAdi) {
  const taban = tabanAl(dnsAdi);
  if (taban === null) throw new ApiHatasi("ulasilamadi");
  if (!istemciler.has(dnsAdi)) {
    istemciler.set(dnsAdi, istemciKur({ taban }));
  }
  return istemciler.get(dnsAdi);
}

const liste = macListesiKur({ depo, beklenenApi: BEKLENEN_API, gidilebilir, cevrimici, sayfaninMaci: buMac });
const durum = () => ({ tanidik: depo.macler().length > 0, tur: ortam.tur, anaEkran: ortam.anaEkran });
const ajanlar = ajanDeposuKur();
const ajanListesi = () => ajanlar.liste(liste.liste());
const terminaller = terminalDeposuKur();
const terminalListesi = () => terminaller.liste(liste.liste());
// Mac'lerin durumunu gösteren açık ekran: ana ekran, ajanlar ya da bir Mac'in ayrıntısı.
let acikListe = null;
let acikBekci = null;
let hazirlandi = false;

const kapakAc = (mac, ozellik, ek = {}) => gezgin.ilerle("kapak", { ozellik, dnsAdi: mac.dnsAdi, ...ek });
const yenile = () => { liste.yenidenDenetle(); acikListe?.guncelle(); return denetle(); };

// Ajanı ya da pencereyi Mac'te öne getiren sayfanın iki işi.
const acmaIsleri = (mac, id) => ({
  goster: () => istemciAl(mac.dnsAdi).ajanGoster(id),
  ekranAc: mac.ozellikler?.ekran && kapakVarMi("ekran") ? () => kapakAc(mac, "ekran") : null,
});

// Terminaldeki ajan doğrudan kendi oturumunda açılır. Orca'daki için önce son sözü gösterilir.
function ajanAc(ajan) {
  if (ajan.oturum) return kapakAc(ajan.mac, "terminal", { oturum: ajan.oturum });
  if (ajan.pencere) return kapakAc(ajan.mac, "terminal", { pencere: { id: ajan.pencere, ad: ajan.baslik } });
  return ajanSayfasi({ ajan, ...acmaIsleri(ajan.mac, ajan.id) });
}

const terminalAc = (t, ek) => (t.acilir
  ? kapakAc(t.mac, "terminal", { ...(t.oturum ? { oturum: t.oturum } : { pencere: { id: t.kimlik, ad: t.ad } }), ...ek })
  : pencereSayfasi({ terminal: t, ...acmaIsleri(t.mac, t.kimlik) }));

// Ekran görünürken Mac'ler ve ajanlar yoklanır, gidince durur.
function canli(ekran) {
  return {
    ...ekran,
    acildi() {
      acikListe = ekran;
      // Kapak açıkken inen sürüme, kapak kapanıp bu ekrana dönülünce geçilir.
      if (surumeGec()) return;
      yoklayici.baslat(); kaynak.baslat(); ajanYoklayici.baslat(); terminalYoklayici.baslat(); ekran.guncelle(); ekran.acildi?.();
    },
    kapandi() { acikListe = null; yoklayici.durdur(); kaynak.durdur(); ajanYoklayici.durdur(); terminalYoklayici.durdur(); ekran.kapandi?.(); },
  };
}

const goster = sahneKur({
  kok: document.getElementById("uygulama"),
  ekranlar: {
    anlatim: () => anlatimEkrani({ ortam, tarayicidaSurdur: () => gezgin.degistir("maclerim") }),

    maclerim: () => canli(maclerimEkrani({
      cevrimici, kapakVarMi, sayfaYenile, yenile, kapakAc, ajanAc,
      sayfaninMaci: buMac,
      liste: () => liste.liste(),
      ajanlar: ajanListesi,
      ajanlariAc: () => gezgin.ilerle("ajanlar"),
      terminaller: terminalListesi, terminalAc,
      oturumlariAc: () => gezgin.ilerle("oturumlar"),
      macAc: (mac) => gezgin.ilerle("mac", { dnsAdi: mac.dnsAdi }),
    })),

    ajanlar: () => canli(ajanlarEkrani({ ajanlar: ajanListesi, ajanAc, geri: () => gezgin.geri() })),

    oturumlar: () => canli(oturumlarEkrani({ terminaller: terminalListesi, terminalAc, geri: () => gezgin.geri() })),

    mac({ veri: { dnsAdi } }) {
      const macAl = () => liste.liste().find((m) => m.dnsAdi === dnsAdi);
      return canli(macEkrani({
        // Geçmişte kalan Mac listeden çıkmış olabilir.
        mac: macAl() ?? { dnsAdi, ad: "Mac", durum: "ulasilamiyor", ozellikler: {} },
        macAl, ajanAc, kapakVarMi, yenile,
        kapakAc: (mac, ozellik, ek) => kapakAc(mac, ozellik, { ...ek, geri: mac.ad }),
        ajanlar: ajanListesi,
        oturumlariAl: () => istemciAl(dnsAdi).oturumlar(),
        terminalAc: (t) => terminalAc(t, { geri: t.mac.ad }),
        adlandir: (ad, yeni) => istemciAl(dnsAdi).oturumAdlandir(ad, yeni),
        geri: () => gezgin.geri(),
      }));
    },

    kapak({ veri: { ozellik, dnsAdi, geri } }) {
      const mac = liste.liste().find((m) => m.dnsAdi === dnsAdi) ?? { dnsAdi, ad: "Mac", ozellikler: {} };
      if (itilenVarMi(ozellik)) {
        return itilenEkran({
          baslik: ITILEN_BASLIKLARI[ozellik], yukle: ITILENLER[ozellik], geri: () => gezgin.geri(),
          // Ana ekrandan başka uzak ekranın menüsünden ve Mac'in ayrıntısından da gelinir.
          geriEtiketi: geri ? `Geri, ${geri}` : undefined,
          baglam: { mac, istemci: istemciAl(dnsAdi) },
        });
      }
      return kapakEkrani({
        // Kapatılmış bir sürümün geçmiş kaydı burada olmayan bir özelliği isteyebilir.
        yukle: async () => (kapakVarMi(ozellik) ? KAPAKLAR[ozellik]() : Promise.reject(new Error(ozellik))),
        kapat: () => gezgin.geri(),
        baglam: {
          mac,
          istemci: istemciAl(dnsAdi),
          ayarlar: { oku: depo.ayarOku, yaz: depo.ayarYaz },
          gec: (baska) => gezgin.degistir("kapak", { ozellik: baska, dnsAdi }),
          altEkranAc: (alt) => gezgin.ilerle("kapak", { ozellik: alt, dnsAdi, geri: "Ekran" }),
          tercih: {
            oku: (ad) => depo.tercihOku(dnsAdi, ad), yaz: (ad, deger) => depo.tercihYaz(dnsAdi, ad, deger),
            varMi: (ad) => depo.tercihVarMi(ad),
          },
          baglantiKur: (secenekler) => bekciKur({ tur: ozellik, dnsAdi, ...secenekler }),
        },
      });
    },
  },
});

const gezgin = gezginKur({ gecmis: history, goster, duzelt: (ad) => ekranDuzelt(ad, durum()) });

// ---- Mac'lerin durumu ----

const gorseller = gorselAlicisiKur({
  depo,
  al: (dnsAdi) => istemciAl(dnsAdi).gorsel(),
  degisti: () => acikListe?.guncelle(),
});

// Ajanlar yalnızca açık ve ajan bildiren Mac'lere sorulur; yanıtsız kalanın eldeki listesi durur.
const ajanYoklayici = yoklayiciKur({
  macler: () => liste.hedefler().filter((m) => liste.durumAl(m.dnsAdi) === "acik" && depo.macOku(m.dnsAdi)?.ozellikler?.ajan),
  sor: (mac) => istemciAl(mac.dnsAdi).ajanlar(),
  gorunurMu,
  aralik: () => AJAN_ARALIGI,
  sonuc(mac, { kimlik: gelen }) {
    if (!gelen) return;
    ajanlar.geldi(mac.dnsAdi, gelen);
    acikListe?.guncelle();
  },
});

const terminalYoklayici = yoklayiciKur({
  macler: () => liste.hedefler().filter((m) => liste.durumAl(m.dnsAdi) === "acik" && depo.macOku(m.dnsAdi)?.ozellikler?.terminal),
  sor: (mac) => istemciAl(mac.dnsAdi).oturumlar(),
  gorunurMu,
  aralik: () => AJAN_ARALIGI,
  sonuc(mac, { kimlik: gelen }) {
    if (!gelen) return;
    terminaller.geldi(mac.dnsAdi, gelen);
    acikListe?.guncelle();
  },
});

const yoklayici = yoklayiciKur({
  macler: () => liste.hedefler(),
  sor: (mac) => istemciAl(mac.dnsAdi).kimlik(),
  gorunurMu,
  aralik: (mac) => (liste.durumAl(mac.dnsAdi) === "acik" ? SIK : SEYREK),
  sonuc(mac, yanit) {
    const yeni = liste.isle(mac, yanit);
    acikListe?.guncelle();
    if (yeni === "acik") {
      gorseller.imzaGeldi(mac.dnsAdi, yanit.kimlik?.gorsel);
      // Liste verecek Mac yoktu; ilk yanıt geldi ya da biri geri döndü.
      if (!liste.listeTaze()) kaynak.simdi();
      kapaklariBirazdanHazirla();
      ajanYoklayici.yenileriSor();
      terminalYoklayici.yenileriSor();
    }
    return yeni;
  },
});

const kaynak = listeKaynagiKur({
  macler: () => depo.macler(),
  sor: (mac) => istemciAl(mac.dnsAdi).cihazlar(),
  gorunurMu,
  geldi(cihazlar) { liste.cihazlarGeldi(cihazlar); acikListe?.guncelle(); yoklayici.yenileriSor(); },
  gelmedi() { liste.cihazlarGelmedi(); acikListe?.guncelle(); },
});

const denetle = () => Promise.all([yoklayici.simdi(), kaynak.simdi(), ajanYoklayici.simdi(), terminalYoklayici.simdi()]);

function kapaklariBirazdanHazirla() {
  if (hazirlandi) return;
  hazirlandi = true;
  setTimeout(kapaklariHazirla, HAZIRLIK_GECIKMESI);
  setTimeout(itilenleriHazirla, HAZIRLIK_GECIKMESI);
}

// ---- kapakların bağlantısı ----

function bekciKur({ tur, dnsAdi, sorgu, bagla, durum: durumBildir }) {
  const bekci = baglantiBekcisiKur({
    tur, bagla, gorunurMu, durum: durumBildir,
    // Ekran bağlantısı adresin yanında giriş kipini de ister.
    adresAl: () => (tur === "ekran" ? biletliHedefAl : biletliAdresAl)({ istemci: istemciAl(dnsAdi), dnsAdi, sayfa: sayfaKonumu, tur, sorgu: typeof sorgu === "function" ? sorgu() : sorgu }),
    kimlikSor: () => istemciAl(dnsAdi).kimlik(),
  });
  acikBekci = bekci;
  return bekci;
}

// ---- yeni sürüm ----

// İnmiş sürüme yalnızca kimsenin işi bölünmeyecekken geçilir: liste açık, üstünde sayfa yok.
// Kapak açıkken (bağlantı, giriş formu) sayfa kendiliğinden yenilenmez.
function surumeGec() {
  return Boolean(acikListe) && !sayfaAcikMi() && kabuk.gec();
}

// Önce yeni dosyalar istenir: service worker varken düz yenileme eski sayfayı getirirdi.
async function sayfaYenile() {
  await kabuk.tazele();
  location.reload();
}

// ---- sayfanın hâli ----

let gizlenme = null;
const donmaOlcer = donmaOlcerKur();
document.addEventListener("visibilitychange", () => {
  if (!gorunurMu()) { gizlenme = Date.now(); donmaOlcer.gizlendi(); return; }
  const an = Date.now();
  const uzak = gizlenme === null ? 0 : an - gizlenme;
  gizlenme = null;
  acikBekci?.oneGeldi(donmaOlcer.gorundu());
  if (surumeGec()) return;
  kabuk.tazele();
  if (uzak > BAYATLAMA) {
    liste.yerlestir();
    acikListe?.guncelle();
    // Yanıt genelde bundan çabuk gelir; "Açık" yazısı boşuna kaybolup geri gelmesin.
    setTimeout(() => { liste.eskiyenleriUnut(an); acikListe?.guncelle(); }, DENETIM_PAYI);
  }
  denetle();
});
addEventListener("popstate", (olay) => gezgin.gecmisDegisti(olay));
addEventListener("pageshow", (olay) => {
  if (!olay.persisted) return;
  acikBekci?.oneGeldi();
  denetle();
});
addEventListener("offline", () => acikListe?.guncelle());
addEventListener("online", () => {
  liste.eskiyenleriUnut(Date.now());
  acikListe?.guncelle();
  acikBekci?.oneGeldi();
  denetle();
});

klavyeyiIzle();
// Yeni sürüm, kaldığı kapağa dönen sayfa bağlantı kurmadan ve giriş formunu göstermeden önce
// alınır; sonrasında kapak açıkken geçilemez. Geçiliyorsa bu sayfa hiçbir ekran kurmaz.
const [geciliyor] = await Promise.all([cevrimici() ? kabuk.acilistaGec(SURUM_BEKLEME) : false, ikonlariYukle("/ikonlar.svg"), logolariYukle("/logolar.json")]);
if (!geciliyor) {
  gezgin.baslat(ilkEkran(durum()));
  kabuk.kaydet();
}

// Klavye açılınca sayfanın boyu değişmeyen iOS sürümlerinde klavyenin kapladığı yer
// ölçülür. Boyu değişen sürümlerde fark sıfır çıkar, aynı hesap ikisinde de doğrudur.
function klavyeyiIzle() {
  const gorunen = window.visualViewport;
  if (!gorunen) return;
  const olc = () => {
    const kapali = innerHeight - gorunen.height - gorunen.offsetTop;
    // Kıstırarak yakınlaştırma da görünen alanı küçültür; o klavye değildir.
    const klavye = gorunen.scale > 1.01 ? 0 : Math.max(0, Math.round(kapali));
    document.documentElement.style.setProperty("--klavye", `${klavye}px`);
  };
  gorunen.addEventListener("resize", olc);
  gorunen.addEventListener("scroll", olc);
}
