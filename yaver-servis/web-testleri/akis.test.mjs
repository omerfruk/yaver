// Bütün arayüzü sahte belge ve sahte servisle uçtan uca çalıştırır.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { sahteSunucu } from "./sahte-sunucu.mjs";
import { belgeKur, Oge, SahteGecmis, SahteSaklama } from "./sahte-dom.mjs";
import { ekranOrtamiKur, kure as evrensel, SahteRfb, SahteWs } from "./sahte-rfb.mjs";

const MAC = "ornek-mac.tail1234.ts.net";
const STUDYO = "studyo.tail1234.ts.net";
const asilFetch = globalThis.fetch;
const asilSayac = globalThis.setTimeout;
let kacinci = 0;

async function olana(kosul, aciklama) {
  for (let i = 0; i < 300; i++) {
    const s = kosul();
    if (s) return s;
    await new Promise((t) => asilSayac(t, 10));
  }
  return assert.fail(`olmadı: ${aciklama}`);
}

// `sw`: navigator.serviceWorker yerine geçer; verilmezse sayfayı service worker yönetmiyordur.
async function ac(t, { hazirla = () => {}, sw } = {}) {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const pencere = new Oge("pencere");
  const belge = belgeKur();
  const kok = new Oge("div");
  belge.getElementById = () => kok;
  belge.body.append(kok);
  t.after(() => { belge.visibilityState = "hidden"; sunucu.closeAllConnections(); sunucu.close(); });
  const saklama = new SahteSaklama();
  hazirla(saklama);
  const istekler = [];
  const kur = (ad, value) => Object.defineProperty(globalThis, ad, { value, configurable: true, writable: true });
  // Arayüzün ileri tarihli sayaçları testin bitmesini bekletmez.
  kur("setTimeout", (...a) => { const s = asilSayac(...a); s.unref(); return s; });
  kur("document", belge);
  kur("window", pencere);
  pencere.localStorage = saklama;
  pencere.sessionStorage = new SahteSaklama();
  const yenilemeler = [];
  kur("addEventListener", (...a) => pencere.addEventListener(...a));
  // Yenileme anında ekranda ne olduğu ve o ana dek hangi isteklerin gittiği yazılır.
  kur("location", { hostname: MAC, port: "7443", search: "", reload: () => yenilemeler.push({ ekran: kok.textContent, istekler: istekler.map((i) => i.adres) }) });
  kur("history", new SahteGecmis((o) => pencere.olay("popstate", o)));
  kur("navigator", { userAgent: "(iPhone; CPU iPhone OS 18_7) Version/27.0 Safari/604.1", maxTouchPoints: 5, standalone: true, onLine: true, serviceWorker: sw });
  kur("matchMedia", () => ({ matches: false }));
  kur("fetch", (adres, secenek) => {
    istekler.push({ adres, basliklar: Object.keys(secenek?.headers ?? {}) });
    // Öbür Mac'ler aynı sahte sunucudadır; başka bir ada giden istek ağa çıkmadan düşer.
    const obur = /^https:\/\/([a-z0-9-]+)\.tail1234\.ts\.net:7443(\/.*)$/.exec(adres);
    if (obur) return asilFetch(`${taban}/_mac/${obur[1]}${obur[2]}`, secenek);
    if (!adres.startsWith("/")) throw new Error(`yabancı adrese istek: ${adres}`);
    return asilFetch(taban + adres, secenek);
  });
  return {
    kok, belge, saklama, istekler, pencere, yenilemeler,
    senaryo: (s) => asilFetch(`${taban}/_sahte?${s}`),
    baslat: () => import(`../web/js/uygulama.js?${++kacinci}`),
    one: () => belge.olay("visibilitychange"),
    kayitlar: () => [...saklama.icerik.keys()].filter((a) => a.startsWith("yaver.mac.")).sort(),
  };
}

test("ilk açılış: hiçbir şey sormadan Mac'in kartı gelir ve açılır; Mac tanınır", async (t) => {
  const { kok, belge, saklama, istekler, senaryo, baslat, kayitlar } = await ac(t);
  await senaryo("gecikme=60&ozellik=ekran");
  await baslat();
  assert.match(kok.textContent, /^Mac’lerim.*ornek-macDenetleniyor…/s, "yanıt beklenirken liste boş değildir");
  assert.equal(kok.sinifla("bos-kart").hidden, true);
  const kart = kok.sinifla("kart");
  await olana(() => /^Örnek MacAçık/.test(kart.textContent), "Açık durumu");
  assert.equal(kok.sinifla("kart"), kart, "aynı kart yerinde güncellenir");
  assert.deepEqual(kayitlar(), [`yaver.mac.${MAC}`]);
  assert.deepEqual(JSON.parse(saklama.getItem(`yaver.mac.${MAC}`)).ozellikler.ekran, true);
  await olana(() => istekler.some((i) => i.adres === "/api/cihazlar"), "ilk yanıttan sonra liste beklemeden istenir");
  assert.deepEqual(istekler.flatMap((i) => i.basliklar), [], "istekler kimlik taşımaz");
  assert.equal(belge.documentElement.oznitelik.has("style"), false);
});

test("Safari'de önce ana ekrana ekleme anlatılır; devam eden listeye geçer, geri kaydırınca anlatıma dönmez", async (t) => {
  const a = await ac(t);
  globalThis.navigator.standalone = false;
  await a.baslat();
  assert.match(a.kok.textContent, /Yaver’i ana ekranına ekle/);
  assert.doesNotMatch(a.kok.textContent, /[Kk]od/);
  assert.deepEqual(a.istekler.filter((i) => i.adres.startsWith("/api")), []);
  a.kok.bul((o) => o.etiket === "button" && o.textContent === "Safari’de devam et").olay("click");
  await olana(() => /^Örnek MacAçık/.test(a.kok.sinifla("kart")?.textContent ?? ""), "Mac'in kartı");
  assert.deepEqual([history.state.ekran, history.state.derinlik], ["maclerim", 0]);
});

test("çok Mac: saklı liste anında gelir, yanıt veren Mac kendiliğinden kart olur, Tailscale'den çıkan unutulur", async (t) => {
  const a = await ac(t, {
    hazirla(saklama) {
      saklama.setItem("yaver.liste", JSON.stringify({ surum: 1, macler: [
        { dnsAdi: MAC, ad: "Örnek Mac", yer: "kart" }, { dnsAdi: STUDYO, ad: "Stüdyo", yer: "satir" },
        { dnsAdi: "hirsiz.example.com", ad: "Hırsız", yer: "kart" },
      ] }));
      // Kod istenen sürümden kalan kayıt.
      saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, anahtar: "eski-anahtar", cihazId: "c1", ad: "Örnek Mac", tercihler: { ekranKullanici: "ornek" } }));
    },
  });
  await a.senaryo("macler=karisik");
  await a.senaryo("mac=hirsiz.example.com&hal=acik");
  await a.senaryo("gecikme=60");

  await a.baslat();
  assert.match(a.kok.textContent, /Örnek MacDenetleniyor….*UlaşılamayanlarStüdyoDenetleniyor…/s, "saklı liste yanıt beklemeden çizilir");
  assert.doesNotMatch(a.kok.textContent, /Hırsız|Açık/);
  assert.doesNotMatch([...a.saklama.icerik.values()].join(), /eski-anahtar/, "eski anahtar telefondan silinir");
  const kart = a.kok.sinifla("kart");
  await a.senaryo("gecikme=0");

  const kartlar = () => a.kok.hepsi((o) => o.classList.contains("kart")).map((k) => k.textContent);
  await olana(() => kartlar().some((k) => /^StüdyoAçık/.test(k)), "Stüdyo kendiliğinden kart olur");
  await olana(() => /Ev Mac’iKapalı · 3 saat önce/.test(a.kok.textContent), "kapalı Mac");
  await olana(() => /Yedek MacYaver kurulu değil ya da kapalı/.test(a.kok.textContent), "yanıt vermeyen Mac");
  await olana(() => kartlar().some((k) => /^SalonAçık.*Bu Mac’te Yaver’i güncelle/.test(k)), "eski sürümlü Mac");
  assert.doesNotMatch(a.kok.textContent, /telefoniOS|sunucu|oyun-pc|hirsiz/, "yalnızca Mac'ler");
  assert.equal(a.kok.sinifla("kart"), kart, "kart yerinde güncellenir, yeniden kurulmaz");
  assert.match(kart.textContent, /^Örnek MacAçık/);
  assert.deepEqual(a.kayitlar(), [`yaver.mac.${MAC}`, `yaver.mac.${STUDYO}`], "yalnızca sürümü uyan yanıtla tanınır");
  assert.match(a.saklama.getItem(`yaver.mac.${MAC}`), /"ekranKullanici":"ornek"/, "tercihler korunur");

  await a.senaryo("mac=studyo&hal=sil");
  await olana(() => { a.one(); return !/Stüdyo/.test(a.kok.textContent); }, "listeden gider");
  assert.deepEqual(a.kayitlar(), [`yaver.mac.${MAC}`]);

  assert.deepEqual(a.istekler.flatMap((i) => i.basliklar), [], "hiçbir Mac'e kimlik gitmez");
  assert.deepEqual(a.istekler.filter(({ adres }) => /example|telefon|oyun/.test(adres)), []);
});

test("hiçbir Mac'e ulaşılamayınca liste durur, ne yapılacağı yazar", async (t) => {
  const a = await ac(t, {
    hazirla(saklama) { saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, ad: "Örnek Mac", sonGorulme: Date.now() - 12 * 60_000 })); },
  });
  await a.senaryo("ulasilamaz=1");
  await a.baslat();
  await olana(() => /Mac’ine ulaşılamıyor.*Tailscale’i Aç.*Örnek MacUlaşılamıyor · 12 dk önce/s.test(a.kok.textContent), "sakin uyarı");
  assert.equal(a.kok.bul((o) => o.etiket === "a").getAttribute("href"), "tailscale://");
  await a.senaryo("ulasilamaz=0");
  globalThis.navigator.onLine = false;
  a.pencere.olay("offline");
  assert.match(a.kok.textContent, /Telefonun çevrimdışı.*Denetlenemiyor/s);
  assert.doesNotMatch(a.kok.textContent, /ulaşılamıyor/);
});

test("parola yalnızca WebSocket'te gider; ekran açıkken telefonun izni kalkarsa nedeni yazar, yeniden bağlanılmaz", async (t) => {
  ekranOrtamiKur();
  (await import("../web/js/ekran/novnc.js")).novnc.RFB = SahteRfb;
  SahteWs.acilan = [];
  evrensel("WebSocket", SahteWs);
  const a = await ac(t);
  a.belge.head = new Oge("head");
  a.belge.head.append = (d) => queueMicrotask(() => d.olay("load"));
  await a.senaryo("ozellik=ekran");
  a.saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, ad: "Örnek Mac" }));
  await a.baslat();
  const dugme = await olana(() => a.kok.hepsi((o) => o.classList.contains("dugme-dolu")).find((o) => o.textContent === "Ekran"), "Ekran düğmesi");
  dugme.olay("click");
  // Mac'te kayıtlı giriş yok: bilet "sor" der, sayfa bağlantı açılmadan sorar.
  const sayfa = await olana(() => a.belge.body.sinifla("sayfa"), "giriş sayfası");
  assert.equal(SahteWs.acilan.length, 0);
  const [ad, parola] = sayfa.hepsi((o) => o.etiket === "input");
  ad.value = "ornek"; parola.value = "gizli-parola";
  sayfa.bul((o) => o.etiket === "form").olay("submit");
  await olana(() => SahteWs.acilan.length === 1, "bağlantı");
  assert.match(SahteWs.acilan[0].adres, /^wss:\/\/ornek-mac\.tail1234\.ts\.net:7443\/ws\/ekran\?bilet=[A-Za-z0-9_-]+$/, "adreste biletten başka bir şey yok");
  SahteWs.acilan[0].ac();
  SahteRfb.son.baglan();
  assert.match(a.saklama.getItem(`yaver.mac.${MAC}`), /"ekranKullanici":"ornek"/);
  // Parola yalnızca WebSocket'in ilk iletisinde gider: saklamada ve hiçbir HTTP isteğinde yoktur.
  const izler = /gizli-parola|Z2l6bGktcGFyb2xh/;
  assert.doesNotMatch([...a.saklama.icerik.values()].join() + JSON.stringify(a.istekler), izler);
  assert.match(SahteWs.acilan[0].gonderilen.join(), izler);

  await a.senaryo("izin=0");
  SahteRfb.son.ws.kapan(4401);
  await olana(() => /İzin verilmiyor.*aynı Tailscale hesabının açık olduğundan/s.test(a.kok.sinifla("kapak-ileti").textContent), "nedeni");
  assert.deepEqual([a.kayitlar(), SahteWs.acilan.length], [[`yaver.mac.${MAC}`], 1], "Mac unutulmaz");
});

// ---- yeni sürüm ----

// Sayfayı yöneten service worker'ın sayfaya görünen yüzü. `yanit`: "tazele" sorusuna verilen yanıt.
function sahteSw(yanit) {
  const sw = {
    yanit, dinleyenler: [],
    addEventListener(tur, f) { sw.dinleyenler.push(f); },
    bildir() { sw.dinleyenler.forEach((f) => f({ data: { tip: "yeni-surum" } })); },
    controller: { postMessage(ileti, [kapi]) { kapi.postMessage({ yeni: sw.yanit }); } },
    async register() {},
  };
  return sw;
}

async function ekranKapagindaAc(t, sw) {
  ekranOrtamiKur();
  (await import("../web/js/ekran/novnc.js")).novnc.RFB = SahteRfb;
  SahteWs.acilan = [];
  evrensel("WebSocket", SahteWs);
  const a = await ac(t, { sw });
  a.belge.head = new Oge("head");
  a.belge.head.append = (d) => queueMicrotask(() => d.olay("load"));
  await a.senaryo("ozellik=ekran");
  a.saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, ad: "Örnek Mac" }));
  // Sayfa, uzak ekran açıkken yenilenmiş: geçmişteki adım kapaktır.
  history.pushState({ yaver: 1, ekran: "kapak", veri: { ozellik: "ekran", dnsAdi: MAC }, derinlik: 1 });
  a.istekler.length = 0;
  return a;
}

test("açılışta yeni sürüm inmişse kaldığı kapağa dönmeden, bağlantı kurmadan önce sayfa yenilenir", async (t) => {
  const a = await ekranKapagindaAc(t, sahteSw(true));
  await a.baslat();
  assert.equal(a.yenilemeler.length, 1);
  assert.equal(a.yenilemeler[0].ekran, "", "hiçbir ekran kurulmadan");
  assert.deepEqual(a.yenilemeler[0].istekler.filter((i) => i.startsWith("/api")), [], "Mac'e istek gitmeden");
  await new Promise((s) => asilSayac(s, 30));
  assert.deepEqual([a.kok.textContent, SahteWs.acilan.length, a.istekler.filter((i) => i.adres.startsWith("/api"))], ["", 0, []], "yenilenecek sayfa bağlanmaz");
});

test("kapak açıkken inen sürüme geçilmez; listeye dönülünce geçilir", async (t) => {
  const sw = sahteSw(false);
  const a = await ekranKapagindaAc(t, sw);
  await a.baslat();
  const sayfa = await olana(() => a.belge.body.sinifla("sayfa"), "giriş formu");

  sw.yanit = true;
  sw.bildir();
  a.one();
  await new Promise((s) => asilSayac(s, 30));
  const [ad, parola] = sayfa.hepsi((o) => o.etiket === "input");
  ad.value = "ornek"; parola.value = "gizli-parola";
  sayfa.bul((o) => o.etiket === "form").olay("submit");
  await olana(() => SahteWs.acilan.length === 1, "bağlantı");
  SahteWs.acilan[0].ac();
  SahteRfb.son.baglan();
  a.one();
  await new Promise((s) => asilSayac(s, 30));
  assert.equal(a.yenilemeler.length, 0, "giriş formu açıkken de bağlıyken de yenilenmez");
  assert.equal(SahteWs.acilan.length, 1);

  history.back();
  await olana(() => a.yenilemeler.length === 1, "listeye dönünce yenilenir");
});

// ---- uzak ekrandan Dosyalar ve Pano ----

test("uzak ekranın menüsünden Pano açılır, geri dönülür: bağlantı kopmaz, görüntü yerindedir", async (t) => {
  ekranOrtamiKur();
  (await import("../web/js/ekran/novnc.js")).novnc.RFB = SahteRfb;
  SahteWs.acilan = [];
  evrensel("WebSocket", SahteWs);
  const a = await ac(t);
  a.belge.head = new Oge("head");
  a.belge.head.append = (d) => queueMicrotask(() => d.olay("load"));
  await a.senaryo("ozellik=ekran,pano");
  a.saklama.setItem(`yaver.mac.${MAC}`, JSON.stringify({ surum: 1, ad: "Örnek Mac", tercihler: { hareketlerGoruldu: true } }));
  await a.baslat();
  (await olana(() => a.kok.hepsi((o) => o.classList.contains("dugme-dolu")).find((o) => o.textContent === "Ekran"), "Ekran düğmesi")).olay("click");
  const sayfa = await olana(() => a.belge.body.sinifla("sayfa"), "giriş sayfası");
  const [ad, parola] = sayfa.hepsi((o) => o.etiket === "input");
  ad.value = "ornek"; parola.value = "gizli-parola";
  sayfa.bul((o) => o.etiket === "form").olay("submit");
  await olana(() => SahteWs.acilan.length === 1, "bağlantı");
  SahteWs.acilan[0].ac();
  SahteRfb.son.baglan();
  const kapak = a.kok.sinifla("kapak");
  const tuval = SahteRfb.son.tuval;

  kapak.sinifla("hap").olay("click");
  const satirlar = kapak.hepsi((o) => o.classList.contains("menu-satir")).map((s) => s.textContent);
  assert.deepEqual(satirlar.slice(0, 1), ["Pano"], "Mac'in sunmadığı Terminal ve Dosyalar yok");
  kapak.bul((o) => o.classList.contains("menu-satir") && o.textContent === "Pano").olay("click");
  const pano = await olana(() => a.kok.sinifla("kapak-ustu"), "Pano ekranı");
  await olana(() => pano.sinifla("pano-karti"), "Pano yüklendi");
  assert.equal(pano.sinifla("buyuk-baslik").textContent, "Pano");
  assert.deepEqual([kapak.parentNode, kapak.inert, kapak.dataset.hal], [a.kok, true, "bagli"]);
  assert.deepEqual([SahteWs.acilan.length, SahteWs.acilan[0].kapatildi, SahteRfb.son.kapatildi], [1, 0, 0], "bağlantı açık");
  assert.equal(history.state.derinlik, 2);

  pano.bul((o) => o.getAttribute("aria-label") === "Geri, Ekran").olay("click");
  await olana(() => kapak.inert === false, "kapağa dönüldü");
  assert.deepEqual([history.state.veri.ozellik, history.state.derinlik], ["ekran", 1]);
  assert.equal(kapak.bul((o) => o === tuval), tuval, "görüntü yerinde");
  assert.deepEqual([SahteWs.acilan.length, SahteWs.acilan[0].kapatildi, SahteRfb.son.kapatildi, kapak.dataset.hal], [1, 0, 0, "bagli"]);
});

test("ajanlar: ana ekrandan ajana ve Mac'in ayrıntısına gidilir, terminaldeki ajan kendi oturumunda açılır", async (t) => {
  const a = await ac(t);
  await a.senaryo("ozellik=ekran,terminal,tmux,dosya,ajan&oturumlar=derleme&ajanlar=calisiyor:Testler,bekliyor:Giriş,acik:derleme");
  await a.senaryo("mac=studyo&ad=Stüdyo&hal=acik&ozellik=terminal");
  await a.baslat();
  const ajanlar = () => (a.kok.sinifla("ajan-grubu")?.hepsi((o) => o.classList.contains("satir-ad")) ?? []).map((o) => o.textContent);
  await olana(() => ajanlar().length === 3, "ajanlar");
  assert.deepEqual(ajanlar(), ["Giriş", "Testler", "derleme"]);
  await olana(() => /Stüdyo/.test(a.kok.textContent), "öbür Mac");
  assert.equal(a.istekler.some((i) => /studyo.*\/api\/ajanlar/.test(i.adres)), false, "ajan bildirmeyen Mac'e sorulmaz");

  const satir = (metin) => a.kok.hepsi((o) => o.classList.contains("satir")).find((o) => o.sinifla("satir-ad")?.textContent === metin);
  satir("Giriş").olay("click");
  const sayfa = await olana(() => a.belge.body.sinifla("sayfa"), "ajan sayfası");
  sayfa.bul((o) => o.etiket === "button" && o.textContent === "Ekranda Aç").olay("click");
  await olana(() => history.state.ekran === "kapak", "ekran");
  assert.equal(history.state.veri.ozellik, "ekran");
  assert.deepEqual((await (await a.senaryo("")).json()).gosterilen, ["orca-sekme:1"]);
  history.back();
  await olana(() => history.state.ekran === "maclerim", "ana ekran");

  a.kok.sinifla("bolum-tumu").olay("click");
  await olana(() => a.kok.sinifla("buyuk-baslik")?.textContent === "Ajanlar", "Ajanlar ekranı");
  await olana(() => satir("derleme"), "terminaldeki ajan");
  satir("derleme").olay("click");
  assert.deepEqual([history.state.veri.ozellik, history.state.veri.oturum, history.state.derinlik], ["terminal", "derleme", 2]);
  history.go(-2);
  await olana(() => history.state.ekran === "maclerim" && a.kok.sinifla("kart-ac"), "ana ekran");

  a.kok.bul((o) => o.getAttribute("aria-label") === "Ayrıntılar, Örnek Mac").olay("click");
  await olana(() => a.kok.hepsi((o) => o.classList.contains("acik-terminaller")).at(-1)?.hidden === false, "oturumlar");
  assert.deepEqual(a.kok.hepsi((o) => o.classList.contains("mac-kutusu") && !o.hidden).map((o) => o.textContent), ["Ekran", "Terminal", "Dosyalar"]);
  a.kok.hepsi((o) => o.classList.contains("mac-kutusu"))[2].olay("click");
  await olana(() => a.kok.bul((o) => o.getAttribute("aria-label") === "Geri, Örnek Mac"), "Dosyalar, geri düğmesi Mac'in adını söyler");
});

test("açık terminaller: öbür Mac'in iTerm sekmesi terminalde açılır, içini vermeyen uygulamanınki ekranda", async (t) => {
  const a = await ac(t);
  await a.senaryo("ozellik=ekran,terminal,tmux&oturumlar=derleme&pencereler=vim:yaver:iTerm:1");
  await a.senaryo("mac=ofis&ad=Ofis&hal=acik&ozellik=ekran,terminal&pencereler=claude:site:iTerm:3:Giriş hatası,zsh:~:iTerm:9,sunucu.js:api:Terminal:30");
  await a.baslat();
  const bolum = () => a.kok.sinifla("acik-terminaller");
  const satirlar = () => bolum().hepsi((o) => o.classList.contains("satir-ad")).map((o) => o.textContent);
  await olana(() => bolum() && satirlar().length === 4, "iki Mac'in terminalleri");
  assert.deepEqual(satirlar().slice(2).sort(), ["Ev klasörü", "Giriş hatası"], "her Mac'ten son ikisi");

  bolum().sinifla("bolum-tumu").olay("click");
  await olana(() => a.kok.sinifla("buyuk-baslik")?.textContent === "Oturumlar", "Oturumlar ekranı");
  const satir = (metin) => a.kok.hepsi((o) => o.classList.contains("satir")).find((o) => o.sinifla("satir-ad")?.textContent === metin);
  await olana(() => satir("sunucu.js"), "gerisi burada");
  satir("Giriş hatası").olay("click");
  assert.deepEqual([history.state.ekran, history.state.veri.ozellik, history.state.veri.dnsAdi, history.state.veri.pencere],
    ["kapak", "terminal", "ofis.tail1234.ts.net", { id: "pencere-ttys000-100", ad: "Giriş hatası" }], "içini veren uygulamadaki sekme terminalde açılır");
  history.back();
  await olana(() => history.state.ekran === "oturumlar" && satir("sunucu.js"), "listeye dönülür");

  satir("sunucu.js").olay("click");
  const sayfa = await olana(() => a.belge.body.sinifla("sayfa"), "pencere sayfası");
  sayfa.bul((o) => o.etiket === "button" && o.textContent === "Ekranda Aç").olay("click");
  await olana(() => history.state.ekran === "kapak", "ekran");
  assert.deepEqual([history.state.veri.ozellik, history.state.veri.dnsAdi], ["ekran", "ofis.tail1234.ts.net"]);
  assert.deepEqual((await (await a.senaryo("mac=ofis")).json()).gosterilen, ["pencere-ttys002-102"]);
  history.back();
  await olana(() => history.state.ekran === "oturumlar" && satir("derleme"), "listeye dönülür");
  satir("derleme").olay("click");
  assert.deepEqual([history.state.veri.ozellik, history.state.veri.oturum], ["terminal", "derleme"], "tmux oturumuna terminalden bağlanılır");
});
