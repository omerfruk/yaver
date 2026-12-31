// noVNC tek bir söze bağlı yüklenir. Kitaplık modül düzeyinde `await` kullanır; WebKit böyle
// bir modülü ikinci kez isteyene, ilk yükleme bitmeden yarım hâlini verebiliyor. Kapaklar
// arkada hazırlanırken ekran açılırsa tam bu olurdu.

export const novnc = { RFB: null };

let yukleniyor = null;

export function novncYukle() {
  if (novnc.RFB) return Promise.resolve();
  yukleniyor ??= import("/ucuncu-taraf/novnc/core/rfb.js").then(
    (modul) => { novnc.RFB = modul.default; },
    (hata) => { yukleniyor = null; throw hata; });
  return yukleniyor;
}
