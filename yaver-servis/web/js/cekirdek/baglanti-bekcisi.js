// Ekran ve terminalin ortak bağlantı davranışı: bilet al, bağlan, kopunca nedenini
// anla, gerekirse yeniden bağlan. Neyin çizildiğini bilmez; `durum` ile bildirir:
//
//   durum("baglaniyor")          ilk bağlantı kuruluyor
//   durum("bagli")               veri akıyor
//   durum("yeniden")             koptu, kendiliğinden yeniden bağlanıyor
//   durum("koptu", {baslik, metin, dugme})   durdu; `dugme` doluysa yenidenDene() ile sürer
//
// `bagla(adres, {acildi, kapandi})` bağlantıyı açar ve onu kapatan işlevi döndürür.
// Bağlantı açılınca `acildi()`, kapanınca bir kez `kapandi(kod)` çağrılır.

import { kapanisYorumla, kimlikYanitiYorumla } from "./kapanis.js";

const BEKLEMELER = [0, 1000, 2000, 4000, 8000, 15_000, 15_000, 15_000];
// Bundan kısa yaşayan bağlantı başarılı sayılmaz: açılıp hemen kapanan bir bağlantı
// bekleme süresini sıfırlarsa telefon Mac'i durmadan yoklar.
const SAGLAM_SURE = 5000;
// Servis bu kadar susan telefonun bağlantısını kapatır (internal/kopru, hat.go).
const SERVIS_SABRI = 45_000;

// Bilet isteğinin geçici hataları. Servis kapanır ya da yeniden başlarken açık kalan HTTP/2
// bağlantısına Tailscale'in kendisi yanıt verir (404, 502; gövdesi bizim biçimimizde değil):
// ulaşılamamakla aynı şeydir, biraz sonra geçer.
const GECICI = ["ulasilamadi", "zaman-asimi", "gecersiz-yanit"];

const ULASILAMIYOR = { neden: "ulasilamiyor", baslik: "Bağlantı kesildi", metin: "Mac’ine ulaşılamıyor. Açık ve uyanık olduğundan emin ol.", dugme: "Yeniden Dene" };
const IC_METIN = "Beklenmeyen bir hata oldu. Yeniden dene.";
const IZIN_YOK = { neden: "izin-yok", baslik: "İzin verilmiyor", metin: "İki cihazda da aynı Tailscale hesabının açık olduğundan emin ol.", dugme: "Yeniden Dene" };

export function baglantiBekcisiKur({ tur, adresAl, kimlikSor, bagla, durum, gorunurMu = () => true, simdi = Date.now }) {
  let nesil = 0;
  let deneme = 0;
  let sayac = null;
  let kapatici = null;
  let acilisAni = null;
  let bekleyen = false;   // sayfa görünür olunca hemen denenecek bir bağlantı var
  let hal = "bos";

  function hale(yeni, ayrinti) {
    if (hal === yeni && !ayrinti) return;
    hal = yeni;
    durum(yeni, ayrinti);
  }

  function birak() {
    nesil += 1;
    clearTimeout(sayac);
    bekleyen = false;
    kapatici?.();
    kapatici = null;
  }

  function dur(ayrinti) {
    birak();
    // Yalnızca ulaşılamadığı için duran bağlantı, telefon yeniden ele alınınca denenir.
    bekleyen = ayrinti.neden === "ulasilamiyor";
    hale("koptu", ayrinti);
  }

  function sirala() {
    if (deneme >= BEKLEMELER.length) return dur(ULASILAMIYOR);
    hale("yeniden");
    clearTimeout(sayac);
    bekleyen = true;
    // Arka plandaki sayfada ağ yoktur; denemeler boşa harcanmaz, öne gelince denenir.
    if (!gorunurMu()) return;
    sayac = setTimeout(dene, BEKLEMELER[deneme]);
    deneme += 1;
  }

  async function dene() {
    birak();
    const bu = nesil;
    acilisAni = null;
    let adres;
    try {
      adres = await adresAl();
    } catch (hata) {
      if (bu !== nesil) return;
      if (hata?.kod === "izin-yok") return dur(IZIN_YOK);
      if (GECICI.includes(hata?.kod)) return sirala();
      return dur({ neden: "bilet", baslik: "Bağlantı açılamadı", metin: hata?.mesaj ?? IC_METIN, dugme: "Yeniden Dene" });
    }
    if (bu !== nesil) return;
    try {
      kapatici = bagla(adres, {
        acildi() {
          if (bu !== nesil) return;
          acilisAni = simdi();
          hale("bagli");
        },
        kapandi(kod) { if (bu === nesil) koptu(kod); },
      });
    } catch {
      // Özellik bağlantıyı kuramadan düştü (ör. telefon tuvale bellek vermedi); hap
      // "Bağlanıyor…"da kalmasın.
      dur({ neden: "ic-hata", baslik: "Bağlantı açılamadı", metin: IC_METIN, dugme: "Yeniden Dene" });
    }
  }

  async function koptu(kod) {
    kapatici = null;
    if (acilisAni !== null && simdi() - acilisAni >= SAGLAM_SURE) deneme = 0;
    const bu = ++nesil;
    const yorum = kapanisYorumla(kod, tur);
    if (yorum.eylem !== "sor") return dur(yorum);
    if (!gorunurMu()) return sirala();
    hale("yeniden");
    const yanit = await kimlikSor().then((kimlik) => ({ kimlik }), (hata) => ({ hata }));
    if (bu !== nesil) return;
    const karar = kimlikYanitiYorumla(yanit);
    if (karar === "izin-yok") return dur(IZIN_YOK);
    sirala();
  }

  return {
    get hal() { return hal; },
    baslat() { deneme = 0; hale("baglaniyor"); return dene(); },
    yenidenDene() { deneme = 0; hale("yeniden"); return dene(); },
    // Sayfa öne geldi ya da ağ döndü. `donma`: sayfanın donuk geçirdiği süre (bkz. donma.js).
    // Donan telefon servisin yoklamasına yanıt vermemiştir; açık görünen bağlantı ölüdür ve
    // kapanış haberi hiç gelmeyebilir. Beklenirse eski görüntü canlıymış gibi durur.
    oneGeldi(donma = 0) {
      const olu = kapatici !== null && donma >= SERVIS_SABRI;
      if (!bekleyen && !olu) return;
      deneme = 0;
      hale("yeniden");
      dene();
    },
    kapat() { birak(); hal = "bos"; },
  };
}
