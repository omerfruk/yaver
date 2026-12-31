// Dosyalar ve Pano'nun bütün arayüzdeki yeri: karttaki menüden açılır, geri dönülür, Mac'in
// sunmadığı özellik hiç görünmez. Bütün arayüz sahte belge ve sahte servisle çalışır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { sahteSunucu } from "./sahte-sunucu.mjs";
import { belgeKur, Oge, SahteGecmis, SahteSaklama } from "./sahte-dom.mjs";

const MAC = "ornek-mac.tail1234.ts.net";
const asilFetch = globalThis.fetch;
const asilSayac = globalThis.setTimeout;

async function olana(kosul, aciklama) {
  for (let i = 0; i < 300; i++) { const s = kosul(); if (s) return s; await new Promise((t) => asilSayac(t, 10)); }
  return assert.fail(`olmadı: ${aciklama}`);
}

async function ac(t, senaryo) {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const pencere = new Oge("pencere");
  const belge = belgeKur();
  const kok = new Oge("div");
  belge.getElementById = () => kok;
  belge.body.append(kok);
  // Özelliğin stil dosyası yüklenmiş sayılır.
  belge.head = new Oge("head");
  belge.head.append = (d) => queueMicrotask(() => d.olay("load"));
  t.after(() => { belge.visibilityState = "hidden"; sunucu.closeAllConnections(); sunucu.close(); });
  const saklama = new SahteSaklama();
  const kur = (ad, value) => Object.defineProperty(globalThis, ad, { value, configurable: true, writable: true });
  kur("setTimeout", (...a) => { const s = asilSayac(...a); s.unref(); return s; });
  kur("document", belge);
  kur("window", pencere);
  pencere.localStorage = saklama;
  kur("addEventListener", (...a) => pencere.addEventListener(...a));
  kur("location", { hostname: MAC, port: "7443", search: "" });
  kur("history", new SahteGecmis((o) => pencere.olay("popstate", o)));
  kur("navigator", { userAgent: "(iPhone; CPU iPhone OS 18_7) Version/27.0 Safari/604.1", maxTouchPoints: 5, standalone: true, onLine: true });
  kur("matchMedia", () => ({ matches: false }));
  kur("innerWidth", 393);
  kur("innerHeight", 852);
  kur("fetch", (adres, secenek) => asilFetch(taban + adres, secenek));
  const ayarla = (s) => asilFetch(`${taban}/_sahte?${s}`);
  await ayarla(senaryo);
  saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, ad: "Örnek Mac" }));
  await import(`../web/js/uygulama.js?aktarim-${senaryo}`);
  const menu = () => belge.body.hepsi((o) => o.classList.contains("menu-satir"));
  return { kok, belge, saklama, ayarla, menu, one: () => belge.olay("visibilitychange") };
}

test("karttaki menüden Dosyalar ve Pano açılır, geri dönülür; depoya ad ve metin girmez", async (t) => {
  const a = await ac(t, "ozellik=ekran,dosya,pano&dosyalar=gizli-rapor.pdf:1200&pano=gizli-metin");
  const fazla = await olana(() => { const d = a.kok.sinifla("kart-fazla"); return d && !d.hidden && d; }, "menü düğmesi");
  fazla.olay("click");
  assert.deepEqual(a.menu().map((s) => s.textContent), ["Dosyalar", "Pano"]);
  a.menu()[0].olay("click");
  await olana(() => a.kok.sinifla("dosya-satiri"), "dosya listesi");
  assert.equal(a.kok.sinifla("buyuk-baslik").textContent, "Dosyalar");
  assert.equal(a.kok.sinifla("dosya-ad").textContent, "gizli-rapor.pdf");
  const geri = a.kok.bul((o) => o.getAttribute("aria-label") === "Geri, Mac’lerim");
  geri.olay("click");
  const yeniden = await olana(() => { const d = a.kok.sinifla("kart-fazla"); return d && !d.hidden && d; }, "listeye dönüldü");

  yeniden.olay("click");
  a.menu().at(-1).olay("click");
  await olana(() => a.kok.sinifla("pano-karti"), "pano kartları");
  assert.equal(a.kok.sinifla("buyuk-baslik").textContent, "Pano");
  a.kok.bul((o) => o.etiket === "button" && o.textContent === "Al").olay("click");
  await olana(() => a.kok.sinifla("pano-metin").textContent === "gizli-metin", "metin geldi");
  assert.doesNotMatch([...a.saklama.icerik.keys(), ...a.saklama.icerik.values(), JSON.stringify(history.kayitlar)].join(), /gizli-(rapor|metin)/);
});

test("Mac dosya ve pano sunmuyorsa menü düğmesi görünmez; yalnızca sunduğu çıkar", async (t) => {
  const a = await ac(t, "ozellik=ekran,terminal");
  await olana(() => /Açık/.test(a.kok.sinifla("rozet")?.textContent ?? ""), "Açık durumu");
  assert.equal(a.kok.sinifla("kart-fazla").hidden, true);
  await a.ayarla("ozellik=ekran,pano");
  a.one();
  const fazla = await olana(() => { const d = a.kok.sinifla("kart-fazla"); return !d.hidden && d; }, "menü düğmesi");
  fazla.olay("click");
  assert.deepEqual(a.menu().map((s) => s.textContent), ["Pano"]);
});
