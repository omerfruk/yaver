// Arayüzü telefonda saklar: sayfa, geldiği Mac kapalıyken de açılır. Kararlar ve
// güncelleme düzeni js/sw/onbellek.js'tedir. `/api` ve `/ws` buradan hiç geçmez.

import { istekSinifi, kabukKur } from "/js/sw/onbellek.js";

const kabuk = kabukKur({
  onbellekler: caches,
  getir: (...a) => fetch(...a),
  kok: location.origin,
  bildir: async () => {
    for (const sayfa of await clients.matchAll({ type: "window" })) sayfa.postMessage({ tip: "yeni-surum" });
  },
});

addEventListener("install", (olay) => {
  // Bu dosya sayfayla sürüm paylaşmaz, bekletilmesi gerekmez.
  skipWaiting();
  olay.waitUntil(kabuk.tazele());
});

addEventListener("activate", (olay) => olay.waitUntil(clients.claim()));

addEventListener("fetch", (olay) => {
  const { method, url, mode, headers } = olay.request;
  const sinif = istekSinifi({ yontem: method, adres: url, kip: mode, menzil: headers.has("range") }, location.origin);
  if (sinif === "kabuk") {
    const yanit = kabuk.kabuguVer(olay.request);
    olay.respondWith(yanit);
    // Tazeleme ilk boyamayı beklesin; ağ yoksa sessizce vazgeçilir, eski sürüm kalır.
    olay.waitUntil(yanit.then(() => kabuk.tazele()).catch(() => {}));
  } else if (sinif === "dosya") {
    olay.respondWith(kabuk.dosyaVer(olay.request));
  }
});

addEventListener("message", (olay) => {
  if (olay.data?.tip !== "tazele") return;
  const yanitla = (yeni) => olay.ports[0]?.postMessage({ yeni });
  olay.waitUntil(kabuk.tazele().then(yanitla, () => yanitla(null)));
});
