// Sayfanın nerede açıldığı. Kullanıcı aracısı kabaca okunur: yalnızca hangi anlatımın
// gösterileceğini belirler, güvenlik kararı vermez.

export function ortamBul({ kullaniciAracisi = "", dokunmaNoktasi = 0, anaEkran = false, kip = null } = {}) {
  const ua = kullaniciAracisi;
  let tur = "diger";
  if (/iPhone|iPod/.test(ua)) tur = "iphone";
  // iPad masaüstü kipinde kendini Mac diye tanıtır; dokunmatik Mac yoktur.
  else if (/iPad/.test(ua) || (/Macintosh/.test(ua) && dokunmaNoktasi > 1)) tur = "ipad";
  else if (/Macintosh/.test(ua)) tur = "mac";

  // Geliştirme anahtarı: ana ekran kipini tarayıcıda görmek için. Yalnızca ekran seçer.
  if (kip === "anaekran") anaEkran = true;

  return {
    tur,
    anaEkran,
    safariSurumu: safariSurumu(ua),
  };
}

// Paylaş düğmesinin yeri Safari sürümüne göre değişir. iOS kullanıcı aracısında kendi
// sürümünü dondurur, Safari'ninki doğrudur. Safari değilse null.
function safariSurumu(ua) {
  if (/CriOS|FxiOS|EdgiOS|OPT\/|DuckDuckGo|GSA\//.test(ua) || !/Safari\//.test(ua)) return null;
  const surum = /Version\/(\d+)/.exec(ua);
  return surum ? Number(surum[1]) : null;
}
