// Uzak ekranı tarayıcısız sınamak için sahte noVNC, WebSocket ve ölçü ortamı.
import { Oge } from "./sahte-dom.mjs";

export const kure = (ad, value) => Object.defineProperty(globalThis, ad, { value, configurable: true, writable: true });

let gozculer = [];
class Gozcu { constructor(f) { this.f = f; gozculer.push(this); } observe() {} disconnect() { gozculer = gozculer.filter((g) => g !== this); } }
export const gozculereHaberVer = () => gozculer.forEach((g) => g.f());

// Görüntü kutusunun ölçüleri; testler değiştirir (klavye açıldı, telefon döndü).
export const olcu = { en: 393, boy: 852, orta: "0.38", stil: {} };

// Dik tutulan 393×852 bir telefon.
export function ekranOrtamiKur() {
  kure("ResizeObserver", Gozcu);
  kure("MutationObserver", Gozcu);
  kure("devicePixelRatio", 3);
  kure("innerWidth", 393);
  kure("innerHeight", 852);
  kure("getComputedStyle", () => ({
    paddingTop: "113px", paddingBottom: "0px", paddingLeft: "0px", paddingRight: "0px", ...olcu.stil,
    getPropertyValue: (ad) => (ad === "--uzak-orta" ? olcu.orta : ""),
  }));
  Object.defineProperties(Oge.prototype, { clientWidth: { get: () => olcu.en, configurable: true }, clientHeight: { get: () => olcu.boy, configurable: true } });
  Oge.prototype.focus = function odak() { if (document.activeElement === this) return; document.activeElement?.blur?.(); document.activeElement = this; this.olay("focus"); };
  Oge.prototype.blur = function birak() { if (document.activeElement !== this) return; document.activeElement = null; this.olay("blur"); };
}

export class SahteWs {
  constructor(adres) { this.adres = adres; this.dinleyen = []; this.kapatildi = 0; this.gonderilen = []; SahteWs.acilan.push(this); }
  addEventListener(tur, f) { this.dinleyen.push([tur, f]); }
  send(veri) { this.gonderilen.push(veri); }
  ac() { for (const [t, f] of this.dinleyen) if (t === "open") f({}); this.onopen?.(); }
  // Tarayıcıdaki sıra: önce bizim dinleyicimiz, sonra noVNC'nin `onclose`u.
  kapan(kod) { for (const [t, f] of this.dinleyen) if (t === "close") f({ code: kod }); this.onclose?.(); }
  close() { this.kapatildi += 1; }
}

// noVNC'nin dışa açık yüzü. Giriş bilgisi almaz: Mac'e girişi servis yapar.
export class SahteRfb {
  constructor(hedef, ws) {
    Object.assign(this, { hedef, ws, olay: new Map(), kapatildi: 0 });
    this.tuval = new Oge("canvas");
    this.tuval.width = 0; this.tuval.height = 0;
    // Tarayıcıda yapay olay noVNC'nin dinleyicilerine gider; burada yalnızca yazılır.
    this.fare = [];
    this.tuval.dispatchEvent = (o) => { this.fare.push(o); this.yakalama = typeof this.tuval.setCapture; };
    this.kutu = new Oge("div");
    this.kutu.append(this.tuval);
    hedef.append(this.kutu);
    ws.onclose = () => this.bitti();
    SahteRfb.son = this;
    (SahteRfb.hepsi ??= []).push(this);
  }
  addEventListener(tur, f) { this.olay.set(tur, f); }
  yay(tur, detail = {}) { this.olay.get(tur)?.({ detail }); }
  sendKey(...a) { this.tuslar = [...(this.tuslar ?? []), a]; }
  bitti() { if (this.sokuldu) return; this.sokuldu = true; this.kutu.remove(); this.yay("disconnect", { clean: false }); }
  disconnect() { this.kapatildi += 1; this.kutu.remove(); this.sokuldu = true; }
  // Gerçek noVNC'nin sırası: tuval asıl boyu alır, sonra renk düzeni, kodlamalar ve ilk kare isteği gider.
  tanis(en, boy) {
    Object.assign(this.tuval, { width: en, height: boy });
    this.ws.send(new Uint8Array(20));
    this.ws.send(new Uint8Array([2, 0, 0, 1, 0, 0, 0, 16]));
    this.kareIste();
    this.yay("connect");
    gozculereHaberVer();
  }
  kareIste() { this.ws.send(new Uint8Array([3, 1, 0, 0, 0, 0, 0, 0, 0, 0])); }
  // Mac'ten yeni boy geldi: tuval değişir, sıradaki kare istenir.
  boyGeldi(en, boy) { Object.assign(this.tuval, { width: en, height: boy }); this.kareIste(); gozculereHaberVer(); }
  baglan(en = 2560, boy = 1600) { Object.assign(this.tuval, { width: en, height: boy }); this.yay("connect"); gozculereHaberVer(); }
}
