// Terminalin bağlantısı: hangi oturuma bağlı olunduğu, baytların gidip gelmesi, boyut iletisi
// ve durunca ne söyleneceği. Bileti, beklemeleri ve yeniden denemeyi baglanti-bekcisi yürütür.
//
// tmux varsa oturum bağlantıdan bağımsız yaşar ve kopunca ona yeniden bağlanılır; adı o sırada
// değişmiş olabilir, bu yüzden Mac'in bağlanınca bildirdiği kimliğiyle aranır. tmux
// yoksa kabuk bağlantıyla birlikte ölür; kendiliğinden yeniden bağlanmak, kullanıcı fark
// etmeden boş bir kabuk açmak olurdu.

import { kapanisYorumla } from "./kapanis.js";
import { oturumAdiGecerli } from "./oturumlar.js";

const BOYUT_BEKLEMESI = 120;
const EN_BUYUK_BOYUT = 1000;
const PARCA = 256 << 10;   // servis tek iletide en çok 1 MB alır
const ACIK = 1;            // WebSocket.OPEN
const BITTI = 1000;
const KOPTU = 1006;

const boyutGecerli = (n) => Number.isInteger(n) && n >= 1 && n <= EN_BUYUK_BOYUT;

// Biçim servisle ortaktır (internal/terminalkoprusu, denetimIletisi).
export function boyutIletisi({ sutun, satir }) {
  return boyutGecerli(sutun) && boyutGecerli(satir) ? JSON.stringify({ tip: "boyut", sutun, satir }) : null;
}

// tmux'un faresi kapalıysa yalnızca bu oturumda açar; kaydırma tekerlek raporuyla yapılır.
const FARE_ILETISI = JSON.stringify({ tip: "fare" });

const YENI_KABUK = "Yeni Kabuk";

// Bekçinin duruş nedeni → ekranda yazan. `eylem`, düğmenin yapacağıdır: "yeniden" aynı
// oturuma bağlanır, "liste" oturumlara döner, "kabuk" yeni bir kabuk açar.
//   oturumVar  1000'den sonra oturum Mac'te hâlâ duruyor mu
//   koparak    tmux'suz kabuk kendi bitmedi, bağlantıyla birlikte öldü
//   pencere    başka bir uygulamadaki terminal yansıtılıyor; o, bağlantı kopunca da yaşar
export function durusYorumla(ayrinti, { ad = null, pencere = null, oturumVar = false, kabukOldu = false, koparak = false } = {}) {
  if (pencere !== null) {
    if (ayrinti.neden === "oturum-bitti") return { neden: "oturum-bitti", baslik: "Terminal kapandı", metin: "Mac’indeki pencere artık açık değil.", dugme: null, eylem: null };
    return { ...ayrinti, eylem: ayrinti.dugme ? "yeniden" : null };
  }
  if (ad !== null) {
    if (ayrinti.neden !== "oturum-bitti") return { ...ayrinti, eylem: ayrinti.dugme ? "yeniden" : null };
    // 1000 iki anlama gelir: oturum bitmiş ya da yalnızca bu telefon ondan ayrılmıştır.
    return oturumVar
      ? { neden: "ayrildi", baslik: "Oturumdan ayrıldın", metin: `“${ad}” Mac’inde açık duruyor.`, dugme: "Yeniden Bağlan", eylem: "yeniden" }
      : { neden: "oturum-bitti", baslik: "Oturum bitti", metin: `“${ad}” artık açık değil.`, dugme: "Oturumlar", eylem: "liste" };
  }
  if (ayrinti.neden === "oturum-bitti") {
    return koparak
      ? { neden: "kabuk-koptu", baslik: "Kabuk kapandı", metin: "Bağlantı kopunca kabuk ve içinde çalışanlar da kapandı. Kalıcı oturum için bu Mac’e tmux kur.", dugme: YENI_KABUK, eylem: "kabuk" }
      : { neden: "oturum-bitti", baslik: "Kabuk kapandı", metin: "Mac’indeki kabuk bitti.", dugme: YENI_KABUK, eylem: "kabuk" };
  }
  if (!ayrinti.dugme) return { ...ayrinti, eylem: null };
  return kabukOldu
    ? { ...ayrinti, metin: `${ayrinti.metin} Açık olan kabuk da kapandı.`, dugme: YENI_KABUK, eylem: "kabuk" }
    : { ...ayrinti, eylem: "yeniden" };
}

//   boyutAl()          terminalin o anki { sutun, satir } değeri
//   veri(bayt, ilk)    gelen baytlar; `ilk`, yeni bir bağlantının ilk parçasıdır
//   adDegisti(ad)      bağlı olunan oturuma başka bir yerden (ya da bu telefondan) ad verildi
//   durum(ad, ayrinti) bekçinin durumları; "koptu" ayrıntısı durusYorumla'dan geçmiştir
export function terminalBaglantisiKur({ istemci, baglantiKur, boyutAl, veri, adDegisti = () => {}, durum, soketAc = (adres) => new WebSocket(adres) }) {
  const kodlayici = new TextEncoder();
  let ad = null;
  let pencere = null;      // doluysa oturum yerine başka bir uygulamadaki terminal yansıtılır
  let kimlik = null;       // eski Yaver bildirmez; o zaman oturum adıyla aranır
  let soket = null;
  let denetle = false;     // bağlanmadan önce oturumun durduğuna bakılır
  let oturumVar = false;
  let kabukOldu = false;
  let koparak = false;
  let sonBoyut = null;
  let boyutSayaci = null;
  let fareIstendi = false;

  const bekci = baglantiKur({
    sorgu() {
      // Yansıtılanın boyu kendi penceresinindir.
      if (pencere !== null) return { pencere };
      const boyut = boyutAl();
      sonBoyut = boyutIletisi(boyut);
      return { ...(ad !== null && { oturum: ad }), ...boyut };
    },
    bagla,
    durum: (hal, ayrinti) => durum(hal, ayrinti && durusYorumla(ayrinti, { ad, pencere, oturumVar, kabukOldu, koparak })),
  });

  // Oturumun Mac'teki hâli; bittiyse false, Mac'e sorulamadıysa null.
  async function oturumaBak() {
    const aranan = kimlik === null ? (o) => o.ad === ad : (o) => o.kimlik === kimlik;
    try {
      return (await istemci.oturumlar()).oturumlar.find(aranan) ?? false;
    } catch {
      return null;
    }
  }

  function adYap(yeni) {
    if (yeni === ad) return;
    ad = yeni;
    adDegisti(ad);
  }

  // Servisin kendi iletileri metin çerçevesiyle gelir; bilinmeyeni yok sayılır.
  function iletiGeldi(metin) {
    let i = null;
    try { i = JSON.parse(metin); } catch { /* aşağıda elenir */ }
    if (ad === null || i?.tip !== "oturum" || typeof i.kimlik !== "string" || !oturumAdiGecerli(i.ad)) return;
    kimlik = i.kimlik;
    adYap(i.ad);
  }

  function bagla(adres, uc) {
    let gecerli = true;
    let acildi = false;
    let benim = null;

    function birak() {
      gecerli = false;
      if (soket === benim) soket = null;
    }
    function bitir(kod) {
      if (!gecerli) return;
      birak();
      uc.kapandi(kod);
    }
    async function oturumaBakipBitir() {
      const bulunan = await oturumaBak();
      if (!gecerli) return;
      oturumVar = Boolean(bulunan);
      if (bulunan) adYap(bulunan.ad);
      // Mac yanıt vermediyse ne olduğu bilinmiyor; bekçi ağ kopmuş gibi sürdürür ve
      // yeniden bağlanmadan önce oturuma yine bakılır.
      bitir(bulunan === null ? KOPTU : BITTI);
    }

    async function basla() {
      if (!gecerli) return undefined;
      if (ad === null && kabukOldu) return bitir(BITTI);
      if (ad !== null && denetle) {
        // Servis olmayan oturumu kendiliğinden açar. Bakılmasaydı telefon uzaktayken biten
        // oturumun yerine, aynı adla boş bir oturum gelirdi.
        const bulunan = await oturumaBak();
        if (!gecerli) return undefined;
        if (!bulunan) { oturumVar = false; return bitir(bulunan === null ? KOPTU : BITTI); }
        if (bulunan.ad !== ad) {
          // Adres eski adla kuruldu; onunla bağlanılsaydı servis o adda boş bir oturum açardı.
          adYap(bulunan.ad);
          const yeni = new URL(adres);
          yeni.searchParams.set("oturum", ad);
          adres = yeni.href;
        }
      }
      benim = soketAc(adres);
      soket = benim;
      benim.binaryType = "arraybuffer";
      let ilk = true;
      benim.onopen = () => {
        if (!gecerli) return;
        acildi = true;
        denetle = true;
        fareIstendi = false;
        uc.acildi();
        boyutYolla();
      };
      benim.onmessage = (o) => {
        if (!gecerli) return;
        if (typeof o.data === "string") return void iletiGeldi(o.data);
        veri(new Uint8Array(o.data), ilk);
        ilk = false;
      };
      benim.onclose = ({ code: kod }) => {
        if (!gecerli) return undefined;
        if (soket === benim) soket = null;
        if (ad !== null) return kod === BITTI ? oturumaBakipBitir() : bitir(kod);
        if (!acildi || pencere !== null) return bitir(kod);
        kabukOldu = true;
        koparak = kod !== BITTI;
        // Nedeni belli kapanışları (kaldırıldı, Mac'ten kesildi) bekçi kendi metniyle söyler.
        return bitir(kapanisYorumla(kod, "terminal").neden === "koptu" ? BITTI : kod);
      };
      return undefined;
    }

    // Bekçi, kapatan işlevi alana dek kapanış duymamalı.
    queueMicrotask(basla);
    return () => { birak(); benim?.close(); };
  }

  function boyutYolla() {
    clearTimeout(boyutSayaci);
    const ileti = boyutIletisi(boyutAl());
    if (pencere !== null || !ileti || ileti === sonBoyut || soket?.readyState !== ACIK) return;
    sonBoyut = ileti;
    soket.send(ileti);
  }

  return {
    get ad() { return ad; },
    get pencere() { return pencere; },

    // `yeniAd` null ise tmux'suz kabuk açılır. `bakarak`: ad eski bir listeden geldiyse
    // oturumun hâlâ durduğuna önce bakılır. `yansit`: yansıtılacak pencerenin kimliği.
    ac(yeniAd, { bakarak = false, yansit = null } = {}) {
      bekci.kapat();
      ad = yeniAd;
      pencere = yansit;
      kimlik = null;
      denetle = bakarak;
      oturumVar = kabukOldu = koparak = false;
      bekci.baslat();
    },
    yenidenDene() { bekci.yenidenDene(); },
    yeniKabuk() { kabukOldu = koparak = false; bekci.yenidenDene(); },
    birak() { clearTimeout(boyutSayaci); bekci.kapat(); },

    // Telefondan kabuğa giden tek yol. Bağlantı yokken yazılan saklanmaz: kopukken basılan
    // tuşlar dakikalar sonra kabuğa düşmesin.
    gonder(girdi) {
      if (soket?.readyState !== ACIK) return false;
      const bayt = typeof girdi === "string" ? kodlayici.encode(girdi) : girdi;
      for (let i = 0; i < bayt.length; i += PARCA) soket.send(bayt.subarray(i, i + PARCA));
      return true;
    },

    fareAc() {
      if (fareIstendi || soket?.readyState !== ACIK) return;
      fareIstendi = true;
      soket.send(FARE_ILETISI);
    },

    // Klavye açılırken ve ekran dönerken boyut art arda değişir; yalnızca durulan değer gider.
    boyutDegisti() {
      clearTimeout(boyutSayaci);
      boyutSayaci = setTimeout(boyutYolla, BOYUT_BEKLEMESI);
    },
  };
}
