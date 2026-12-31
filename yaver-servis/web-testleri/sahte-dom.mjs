// Arayüz parçalarını tarayıcısız sınamak için en küçük belge. Yalnızca arayüzün
// kullandığı kadarını bilir: metin düğümü ile biçimlemeyi birbirinden ayırır,
// biçimleme çözmez.

export class MetinDugumu {
  constructor(metin) { this.metin = metin; this.parentNode = null; }
  get textContent() { return this.metin; }
}

export class Oge {
  constructor(etiket) {
    this.etiket = etiket.toLowerCase();
    this.dugumler = [];
    this.oznitelik = new Map();
    this.dinleyici = new Map();
    this.parentNode = null;
    this.ozellikler = new Map();
    this.style = { setProperty: (ad, deger) => this.ozellikler.set(ad, deger) };
    this.value = "";
    this.scrollTop = 0;
    this.scrollLeft = 0;
    this.classList = {
      siniflar: () => this.className.split(/\s+/).filter(Boolean),
      contains: (s) => this.classList.siniflar().includes(s),
      add: (...s) => { this.className = [...new Set([...this.classList.siniflar(), ...s])].join(" "); },
      remove: (...s) => { this.className = this.classList.siniflar().filter((x) => !s.includes(x)).join(" "); },
      toggle: (s, varMi) => (varMi ? this.classList.add(s) : this.classList.remove(s)),
    };
    this.dataset = new Proxy({}, {
      get: (_, ad) => this.oznitelik.get(`data-${ad}`),
      set: (_, ad, deger) => { this.oznitelik.set(`data-${ad}`, deger); return true; },
      deleteProperty: (_, ad) => { this.oznitelik.delete(`data-${ad}`); return true; },
    });
  }
  get className() { return this.oznitelik.get("class") ?? ""; }
  set className(s) { this.oznitelik.set("class", s); }
  set innerHTML(_) { throw new Error("innerHTML yasak"); }
  get children() { return this.dugumler.filter((d) => d instanceof Oge); }
  get textContent() { return this.dugumler.map((d) => d.textContent).join(""); }
  set textContent(metin) { this.replaceChildren(...(metin === "" ? [] : [new MetinDugumu(String(metin))])); }
  setAttribute(ad, deger) { this.oznitelik.set(ad, String(deger)); }
  getAttribute(ad) { return this.oznitelik.get(ad) ?? null; }
  removeAttribute(ad) { this.oznitelik.delete(ad); }
  append(...dugumler) {
    for (const d of dugumler) {
      const dugum = typeof d === "string" ? new MetinDugumu(d) : d;
      // Tarayıcı düğüm olmayanı metne çevirir: dizi "[object …],[object …]" diye ekrana yazılırdı.
      if (!(dugum instanceof Oge || dugum instanceof MetinDugumu)) throw new TypeError(`düğüm değil: ${String(d)}`);
      dugum.parentNode?.cikar(dugum);
      dugum.parentNode = this;
      this.dugumler.push(dugum);
    }
  }
  insertBefore(d, once) {
    d.parentNode?.cikar(d);
    d.parentNode = this;
    this.dugumler.splice(once ? this.dugumler.indexOf(once) : this.dugumler.length, 0, d);
  }
  prepend(d) { d.parentNode = this; this.dugumler.unshift(d); }
  cikar(d) { this.dugumler = this.dugumler.filter((x) => x !== d); d.parentNode = null; }
  remove() { this.parentNode?.cikar(this); }
  replaceChildren(...yeni) { for (const d of [...this.dugumler]) this.cikar(d); this.append(...yeni); }
  removeEventListener(tur, islev) { this.dinleyici.set(tur, (this.dinleyici.get(tur) ?? []).filter((f) => f !== islev)); }
  get hidden() { return this.oznitelik.has("hidden"); }
  set hidden(deger) { if (deger) this.oznitelik.set("hidden", ""); else this.oznitelik.delete("hidden"); }
  addEventListener(tur, islev) { this.dinleyici.set(tur, [...(this.dinleyici.get(tur) ?? []), islev]); }
  olay(tur, ek = {}) { for (const f of this.dinleyici.get(tur) ?? []) f({ type: tur, target: this, preventDefault() {}, ...ek }); }
  hepsi(kosul) { return this.children.flatMap((c) => [...(kosul(c) ? [c] : []), ...c.hepsi(kosul)]); }
  bul(kosul) { return this.hepsi(kosul)[0] ?? null; }
  sinifla(sinif) { return this.bul((o) => o.classList.contains(sinif)); }
  closest(s) { return this.classList.contains(s.replace(/^\./, "")) ? this : this.parentNode?.closest?.(s) ?? null; }
  querySelector(s) { return s.startsWith(".") ? this.sinifla(s.slice(1)) : this.bul((o) => o.etiket === s); }
  querySelectorAll() { return []; }
  getBoundingClientRect() { return { top: 0, bottom: 0, left: 0, right: 0 }; }
  setSelectionRange() {}
  scrollIntoView() {}
  getContext() { return { drawImage: (...a) => { this.cizilen = a; } }; }
  showModal() { this.acik = true; }
  close() { this.acik = false; }
  focus() {}
  blur() {}
  click() { this.olay("click"); }
}

export class SahteSaklama {
  constructor() { this.icerik = new Map(); }
  get length() { return this.icerik.size; }
  key(i) { return [...this.icerik.keys()][i] ?? null; }
  getItem(ad) { return this.icerik.get(ad) ?? null; }
  setItem(ad, deger) { this.icerik.set(ad, String(deger)); }
  removeItem(ad) { this.icerik.delete(ad); }
}

export class SahteGecmis {
  constructor(bildir = () => {}) { this.kayitlar = [null]; this.yer = 0; this.bildir = bildir; }
  get state() { return this.kayitlar[this.yer]; }
  pushState(d) { this.kayitlar = [...this.kayitlar.slice(0, this.yer + 1), structuredClone(d)]; this.yer += 1; }
  replaceState(d) { this.kayitlar[this.yer] = structuredClone(d); }
  go(n) { this.yer = Math.max(0, this.yer + n); queueMicrotask(() => this.bildir({ state: this.state })); }
  back() { this.go(-1); }
}

export function belgeKur() {
  const belge = new Oge("#belge");
  Object.assign(belge, {
    createElement: (e) => new Oge(e),
    createElementNS: (_, e) => new Oge(e),
    createTextNode: (m) => new MetinDugumu(m),
    importNode: (d) => d,
    documentElement: new Oge("html"),
    body: new Oge("body"),
    visibilityState: "visible",
    activeElement: null,
  });
  belge.querySelector = (s) => belge.body.querySelector(s);
  return belge;
}
