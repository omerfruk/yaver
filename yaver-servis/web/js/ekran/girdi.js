// Uzaktaki ekrana giden her şey: fare, tekerlek ve tuş. Bağlantı yokken sessizce düşer.
//
// Fare noVNC'nin tuvaline yapay olayla gider. Olay `MouseEvent` değildir: o, noktayı tam CSS
// pikseline yuvarlar, sığdırılmış bir 5K ekranda ise bir CSS pikseli 13 uzak pikseldir.

// noVNC bundan küçük tekerlek hareketini biriktirir, buna varınca tek adım yollar.
const TEKER_BOYU = 50;

//   tiklandi()   basılan fare düğmesi bırakıldı
export function girdiKur({ goruntu, tiklandi = () => {} }) {
  let rfb = null;
  let basili = 0;

  // `nokta` uzaktaki pikselle; noVNC onu tuvalin ekrandaki yerinden geri hesaplar.
  function yolla(tur, nokta, ek) {
    const { tuval, yer } = goruntu;
    if (!rfb || !tuval) return;
    const k = tuval.getBoundingClientRect();
    const olay = Object.assign(new Event(tur, { cancelable: true }), {
      clientX: k.left + (Math.floor(nokta.x) + 0.5) * yer.olcek,
      clientY: k.top + (Math.floor(nokta.y) + 0.5) * yer.olcek,
      buttons: 0, ...ek,
    });
    // noVNC basılı fareyi izlemek için bütün ekranı kaplayan bir öğe açar ve gerçek bir
    // `mouseup` bekler; parmakta öylesi gelmez, dokunuşlar o öğede kalırdı. Tuvalin kendi
    // `setCapture`'ı varsa o yolu kullanmaz.
    tuval.setCapture = () => {};
    tuval.dispatchEvent(olay);
    delete tuval.setCapture;
  }

  return {
    bagla(yeni) { rfb = yeni; basili = 0; },
    birak() { rfb = null; },

    // `dugmeler`: basılı olanların toplamı (1 sol, 2 sağ). Değişmediyse yalnızca imleç gider.
    fare(nokta, dugmeler) {
      const tur = dugmeler === basili ? "mousemove" : dugmeler > basili ? "mousedown" : "mouseup";
      basili = dugmeler;
      yolla(tur, nokta, { buttons: dugmeler });
      if (tur === "mouseup") tiklandi();
    },

    // Bir tekerlek adımı; `x` ve `y` -1, 0 ya da 1.
    teker(nokta, x, y) {
      yolla("wheel", nokta, { deltaX: x * TEKER_BOYU, deltaY: y * TEKER_BOYU, deltaMode: 0, buttons: basili });
    },

    // X11 tuş kodu ve isteğe bağlı fiziksel tuş ("KeyC"). `basili` verilmezse basılıp bırakılır.
    tus(kod, fiziksel, basiliMi) { rfb?.sendKey(kod, fiziksel, basiliMi); },
  };
}
