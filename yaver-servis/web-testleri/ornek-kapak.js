// Kapak sahnesini gerçek bir özellik olmadan görmek için örnek (sahte-sunucu.mjs --kapak).
// Yeni bir kapağın en küçük hâli de budur.

export const stiller = [];

export function kapakBaslat({ sahne, baglantiKur, kapat: kapatKapagi }) {
  const tuval = document.createElement("canvas");
  tuval.width = 1600; tuval.height = 1000;
  tuval.style.setProperty("width", "100%");
  tuval.style.setProperty("margin-top", "60%");
  const c = tuval.getContext("2d");
  const renk = c.createLinearGradient(0, 0, 1600, 1000);
  renk.addColorStop(0, "#ff8a3d"); renk.addColorStop(0.5, "#b03aa8"); renk.addColorStop(1, "#1d2b7a");
  c.fillStyle = renk; c.fillRect(0, 0, 1600, 1000);
  sahne.icerik.append(tuval);

  let kapat = () => {};
  const bekci = baglantiKur({
    bagla(adres, { acildi, kapandi }) {
      console.log(adres.replace(/bilet=.*/, "bilet=…"));
      const sayac = setTimeout(acildi, 600);
      kapat = (kod) => { clearTimeout(sayac); kapandi(kod); };
      return () => clearTimeout(sayac);
    },
  });
  // Konsoldan ya da WebDriver'dan: ornekKapat(4503)
  globalThis.ornekKapat = (kod) => kapat(kod);
  sahne.hapMenusu(() => [
    [{ metin: "Terminal", simge: "terminal", bas() {} }, { metin: "Sığdır", secili: true, bas() {} }, { metin: "Gerçek boyut", secili: false, bas() {} }],
    [{ metin: "Bağlantıyı kes", simge: "kes", yikici: true, bas: kapatKapagi }],
  ]);
  bekci.baslat();
  return { kapandi() { delete globalThis.ornekKapat; } };
}
