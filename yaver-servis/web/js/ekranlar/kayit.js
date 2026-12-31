// Bütün ekranı kaplayan özelliklerin tek kayıt yeri. Yeni özellik kendi dosyasında yazılır
// ve buraya bir satırla eklenir: `ad: () => import("./dosya.js")`. Dosya ilk açılışta değil
// gerekince yüklenir; service worker da onu o zaman saklar. index.html'e yazılmaz.
//
// Dosyanın dışa verdikleri:
//   stiller       ["/stil/<ad>.css", …]; içerik görünmeden önce yüklenir
//   kapakBaslat({ sahne, mac, istemci, ayarlar, baglantiKur, kapat, gec, altEkranAc })
//                 `sahne.icerik`'i doldurur; { kapandi() } döndürebilir (bkz. gorunum/kapak.js)
export const KAPAKLAR = {
  // 3.3–3.6
  ekran: () => import("./ekran.js"),

  // 5.2–5.4
  terminal: () => import("./terminal.js"),
};

export const kapakVarMi = (ozellik) => typeof KAPAKLAR[ozellik] === "function";

// Sayfanın geldiği Mac kapalıyken başka bir Mac'e bağlanılabilsin diye, liste oturduktan
// sonra özelliklerin dosyaları boş vakitte getirilir ve service worker'da kalır.
export async function kapaklariHazirla() {
  for (const yukle of Object.values(KAPAKLAR)) {
    try {
      const modul = await yukle?.();
      await Promise.all((modul?.stiller ?? []).map((yol) => fetch(yol)));
    } catch { /* ağ yok; açılırken yeniden denenir */ }
  }
}

// Bir Mac'in alt ekranları: kapak gibi koyu ve bağlantılı değildir, sistem görünümünde itilen
// ekranlardır (bkz. gorunum/itilen-ekran.js). Kapaklarla aynı geçmiş adımını kullanırlar.
// Dosyanın dışa verdikleri:
//   stiller       ["/stil/<ad>.css", …]
//   ekranBaslat({ govde, cubuk, mac, istemci })
//                 `govde`yi doldurur, üst çubuğa düğme koyacaksa `cubuk`a ekler; { kapandi() } döndürebilir
export const ITILENLER = {
  // 6.2
  dosya: () => import("./dosyalar.js"),

  // 6.3
  pano: () => import("./pano.js"),
};

// Ekran başlığı, dosya yüklenmeden çizilen çatıda yazar.
export const ITILEN_BASLIKLARI = { dosya: "Dosyalar", pano: "Pano" };

export const itilenVarMi = (ozellik) => typeof ITILENLER[ozellik] === "function";

export async function itilenleriHazirla() {
  for (const yukle of Object.values(ITILENLER)) {
    try { await yukle(); } catch { /* ağ yok; açılırken yeniden denenir */ }
  }
}
