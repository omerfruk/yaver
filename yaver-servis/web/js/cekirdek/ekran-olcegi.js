// Mac'ten küçültülmüş görüntü istemek. 5K bir ekranın her karesini telefonun çözmesi ve çizmesi
// uzun sürer; telefon o kadar pikseli zaten gösteremez.
//
// macOS'un Ekran Paylaşma'sı görüntüyü Mac'te küçültebilir. Bunu RFB standardında olmayan bir
// iletiyle ister (tür 8, kesirli ölçek), yeni boyu standart DesktopSize ile bildirir; noVNC onu
// anlar. Fareyi ise hep ekranın asıl pikseliyle bekler. noVNC değiştirilmez: yolladığı iletiler
// kanala yazılmadan buradan geçer.

const KODLAMALAR = 2, KARE_ISTEGI = 3, FARE = 5, OLCEK = 8;
const FARE_BOYU = 6;

// Uzun kenarı `hedef` pikseli aşan ekran, aşmayana dek yarıya bölünür. Tam yarılar seçilir:
// Retina ekranda bir nokta tam piksele denk gelir, yazı bulanmaz.
export function olcekSec({ en, boy }, hedef) {
  let olcek = 1;
  while (Math.max(en, boy) * olcek > hedef) olcek /= 2;
  return olcek;
}

export function olcekIletisi(olcek) {
  const gorunum = new DataView(new ArrayBuffer(10));
  gorunum.setUint8(0, OLCEK);
  gorunum.setFloat64(2, olcek);
  return new Uint8Array(gorunum.buffer);
}

//   boyut()     noVNC'nin tuvalinin şimdiki boyu { en, boy }
//   sec(boyut)  istenecek ölçek; 1 ise hiçbir şey istenmez
//   vazgecildi()  Mac küçültmedi: tuval asıl boyuyla kullanılacak
export function ekranOlcegiKur({ boyut, sec, vazgecildi = () => {} }) {
  let olcek = 1;
  let asil = null;
  let hal = "once";       // once → bekliyor → kucuk ya da asil
  let istek = 0;
  let sonBoyut = null;    // son kare isteği gittiğinde tuvalin boyu

  // Boy değişince tuval boşalır, noVNC ise bundan sonra yalnızca değişeni ister. macOS bazen tam
  // kareyi kendiliğinden yollar, bazen boyu bildirmekle ilk isteği yanıtlamış sayar: duran ekran o
  // zaman hiç gelmez, telefon siyah kalır. Yeni boydaki ilk istek bu yüzden bütün ekranadır.
  function boyDegisti() {
    const once = sonBoyut;
    sonBoyut = boyut();
    return once !== null && (once.en !== sonBoyut.en || once.boy !== sonBoyut.boy);
  }

  function bak() {
    if (hal !== "bekliyor") return;
    const { en, boy } = boyut();
    if (en !== asil.en || boy !== asil.boy) hal = "kucuk";
  }

  return {
    // Mac'in küçülttüğü görüntü daha gelmedi; tuvalin boyu geçicidir.
    get bekliyor() { bak(); return hal === "bekliyor"; },
    // Tuvaldeki bir pikselin asıl ekrandakine oranı.
    get olcek() { bak(); return hal === "kucuk" ? olcek : 1; },

    // noVNC'nin yolladığı iletiyi alır, Mac'e sırayla gidecekleri verir.
    cevir(veri) {
      const tur = veri[0];
      if (tur === KODLAMALAR && hal === "once") {
        // Boyu noVNC bu iletiden önce öğrenir, ilk kareyi sonra ister: küçültme araya girerse
        // Mac asıl boydaki ilk kareyi hiç hazırlamaz.
        asil = boyut();
        olcek = sec(asil);
        hal = olcek < 1 ? "bekliyor" : "asil";
        return olcek < 1 ? [veri, olcekIletisi(olcek)] : [veri];
      }
      if (tur === KARE_ISTEGI) {
        if (hal === "bekliyor") {
          bak();
          istek += 1;
          // İlk isteğin yanıtı yeni boydur. İkinci istek gidiyorsa ve boy aynıysa Mac küçültmemiştir.
          if (hal === "bekliyor" && istek > 1) { hal = "asil"; vazgecildi(); }
        }
        return [boyDegisti() ? tamKare(veri) : veri];
      }
      if (tur === FARE && veri.length === FARE_BOYU) {
        bak();
        // Ölçek, boy gerçekten değiştiyse uygulanır; yoksa her tık ekranın dışına giderdi.
        if (hal === "kucuk") return [fareyiBuyut(veri, olcek)];
      }
      return [veri];
    },
  };
}

// İkinci bayt "yalnızca değişen"dir. noVNC'nin arabelleği değiştirilmez.
function tamKare(veri) {
  const yeni = veri.slice();
  yeni[1] = 0;
  return yeni;
}

function fareyiBuyut(veri, olcek) {
  const yeni = veri.slice();
  const gorunum = new DataView(yeni.buffer);
  // Küçük pikselin ortası: köşesi, sınırdaki tıkı komşu düğmeye kaydırırdı.
  for (const yer of [2, 4]) gorunum.setUint16(yer, Math.floor((gorunum.getUint16(yer) + 0.5) / olcek));
  return yeni;
}
