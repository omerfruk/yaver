// Telefonda yazılanın ve tuş çubuğunun uzak Mac'teki karşılığı (X11 tuş kodları). Yazılan metin
// burada tutulmaz: her karakter gelince gider.
//
// Kodlar macOS Ekran Paylaşma'nın kendi tablosuna göredir. Bir karakter gelince Mac onu etkin
// klavye düzeninde arar, bulursa o tuşa (gerekiyorsa ⇧ ya da ⌥ ile) basar; bulamazsa karakteri
// olduğu gibi yazar. Bu yüzden harfin hangi tuşta olduğunu bilmek gerekmez.

import { degistiricilerKur } from "./degistiriciler.js";

// ⌘ macOS'ta Alt_L, ⌥ Meta_L'dir; adları başka sistemlerdekiyle uyuşmaz.
const DEGISTIRICI_KODLARI = { kontrol: 0xffe3, secenek: 0xffe7, ust: 0xffe1, komut: 0xffe9 };

const TUS_KODLARI = {
  esc: 0xff1b, tab: 0xff09, enter: 0xff0d, sil: 0xff08, "ileri-sil": 0xffff, bosluk: 0x20,
  sol: 0xff51, yukari: 0xff52, sag: 0xff53, asagi: 0xff54,
  bas: 0xff50, son: 0xff57, "sayfa-yukari": 0xff55, "sayfa-asagi": 0xff56,
  ...Object.fromEntries(Array.from({ length: 12 }, (_, i) => [`f${i + 1}`, 0xffbe + i])),
};

// iOS "akıllı" tırnakları klavyede çevirir; komutta ve kodda düz olanı istenir.
const TIRNAKLAR = { "“": "\"", "”": "\"", "„": "\"", "‟": "\"", "‘": "'", "’": "'", "‚": "'", "‛": "'" };

// Bir karakterin kodu; Mac'in alamayacağı karakterde null (emoji: 16 bite sığmaz).
export function harfKodu(harf) {
  const n = (TIRNAKLAR[harf] ?? harf).codePointAt(0);
  if (n === 0x0a || n === 0x0d) return TUS_KODLARI.enter;
  if (n === 0x09) return TUS_KODLARI.tab;
  if (n < 0x20 || (n >= 0x7f && n < 0xa0) || n > 0xffff) return null;
  // Latin-1 dışı doğrudan Unicode ile gider: ğ ı İ ş'nin eski kodlarına gerek kalmaz.
  return n <= 0xff ? n : 0x01000000 + n;
}

// Kısayolda tuşun kendisi istenir: ⌘Ş diye bir tuş yoktur ama Türkçe klavyenin ı'sı ⌘I'dır.
const kisayolHarfi = (harf) => (["ı", "I", "İ"].includes(harf) ? "i" : harf.toLowerCase());
// Çubuktaki ⇧ sistem klavyesinin büyük harfi gibi davranır; Türkçede i'nin büyüğü İ'dir.
function buyukHarf(harf) {
  const b = harf.toLocaleUpperCase("tr");
  return [...b].length === 1 ? b : harf;
}

//   tus(kod, basiliMi)   bağlantıya yollar
//   degisti()            değiştiricilerin hâli değişti
export function uzakTuslarKur({ tus, degisti = () => {}, simdi }) {
  const degistiriciler = degistiricilerKur({ simdi, degisti() { esitle(); degisti(); } });
  // Etkin değiştirici Mac'te de basılı durur: ⌘ kilitliyken ⇥ uygulamalar arasında gezer,
  // parmakla tıklamak ⌘ ile tıklamaktır.
  const basili = new Set();
  let askida = [];

  function esitle() {
    for (const [ad, kod] of Object.entries(DEGISTIRICI_KODLARI)) {
      const istenen = degistiriciler.hal(ad) !== "kapali";
      if (istenen === basili.has(ad)) continue;
      if (istenen) basili.add(ad); else basili.delete(ad);
      tus(kod, istenen);
    }
  }
  function vur(kod) { tus(kod, true); tus(kod, false); }

  return {
    degistiriciler,

    yaz(metin) {
      for (const harf of metin) {
        const kisayol = basili.has("komut") || basili.has("kontrol");
        const kod = harfKodu(kisayol ? kisayolHarfi(harf) : basili.has("ust") ? buyukHarf(harf) : harf);
        if (kod !== null) vur(kod);
        // Bir kezlik değiştirici yalnızca ilk harfe uygulanır.
        degistiriciler.harca();
      }
    },

    bas(ad) {
      vur(TUS_KODLARI[ad]);
      degistiriciler.harca();
    },

    // `ekler`: tuşla birlikte basılıp bırakılacak değiştiriciler. `ne`: tuş adı ya da harf.
    kisayol(ekler, ne) {
      const basilacak = ekler.filter((ad) => !basili.has(ad));
      const kod = TUS_KODLARI[ne] ?? harfKodu(kisayolHarfi(ne));
      if (kod === null) return;
      for (const ad of basilacak) tus(DEGISTIRICI_KODLARI[ad], true);
      vur(kod);
      for (const ad of basilacak.reverse()) tus(DEGISTIRICI_KODLARI[ad], false);
      degistiriciler.harca();
    },

    // Fareyle tıklandı; bir kezlik değiştirici onunla da harcanır.
    tiklandi() { degistiriciler.harca(); },

    sifirla() { degistiriciler.sifirla(); },

    // Bağlantı koptu: basılı olanların bırakıldığı Mac'e söylenemedi.
    koptu() {
      askida = [...new Set([...askida, ...basili])];
      basili.clear();
      degistiriciler.sifirla();
    },
    baglandi() {
      for (const ad of askida) tus(DEGISTIRICI_KODLARI[ad], false);
      askida = [];
    },
  };
}

// Dış klavyedeki tuşun karşılığı: { ekler, ne } ya da null (yazılacak karakterdir, metin
// olarak gelir). `o` bir KeyboardEvent'tir.
const DIS_KLAVYE = {
  Escape: "esc", Tab: "tab", Enter: "enter", Backspace: "sil", Delete: "ileri-sil",
  ArrowLeft: "sol", ArrowRight: "sag", ArrowUp: "yukari", ArrowDown: "asagi",
  Home: "bas", End: "son", PageUp: "sayfa-yukari", PageDown: "sayfa-asagi",
};
export function disKlavyeTusu(o) {
  const ekler = [["ctrlKey", "kontrol"], ["altKey", "secenek"], ["shiftKey", "ust"], ["metaKey", "komut"]].filter(([alan]) => o[alan]).map(([, ad]) => ad);
  const ne = DIS_KLAVYE[o.key] ?? (/^F([1-9]|1[0-2])$/.test(o.key) ? o.key.toLowerCase() : null);
  if (ne) return { ekler, ne };
  // ⌥ ile yazılan karakteri iOS kendisi üretir; yalnızca ⌘ ve ⌃ kısayoldur.
  if ((o.metaKey || o.ctrlKey) && [...(o.key ?? "")].length === 1) return { ekler, ne: o.key };
  return null;
}
