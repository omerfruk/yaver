// Bir Mac'te açık olan her terminal: tmux oturumları ve terminal uygulamalarının (iTerm…) sekmeleri.
// Oturuma telefondan bağlanılır. Sekme de terminalde açılır (`acilir`); içini vermeyen uygulamanınki ise
// o Mac'te öne getirilip ekranı açılır.

import { PENCERE_KIMLIGI, durumBilgisi, programAdi } from "./ajanlar.js";
import { adVerilebilir } from "./oturumlar.js";

const metin = (deger, azami) => (typeof deger === "string" ? deger.trim().slice(0, azami) : "");
const tarih = (deger) => { const t = Date.parse(deger); return Number.isFinite(t) ? t : null; };

// Çalışan terminalin zamanı durmadan değişir. Sıra bu dilimlere göredir: iki satır, tam basılırken
// yer değiştirip başka bir terminali açtırmasın.
const DILIM = 10 * 60_000;
const dilim = (zaman) => Math.floor((zaman ?? 0) / DILIM);

// Servisin yanıtındaki sekme → arayüzün kullandığı biçim; tanınmayan null'dır.
export function pencereCoz(ham) {
  if (typeof ham?.id !== "string" || !PENCERE_KIMLIGI.test(ham.id)) return null;
  return {
    id: ham.id,
    program: metin(ham.program, 100),
    kabuk: ham.kabuk === true,
    ajan: metin(ham.ajan, 40),
    durum: typeof ham.durum === "string" && durumBilgisi(ham.durum) ? ham.durum : null,
    baslik: metin(ham.baslik, 200),
    klasor: metin(ham.klasor, 100),
    uygulama: metin(ham.uygulama, 100) || "Terminal",
    zaman: tarih(ham.zaman),
    acilir: ham.acilir === true,
  };
}

const klasorAdi = (klasor) => (klasor === "~" ? "Ev klasörü" : klasor);

function pencereYazisi(p) {
  const program = p.ajan ? programAdi(p.ajan) : p.program;
  const klasor = klasorAdi(p.klasor);
  if (p.baslik) return { ad: p.baslik, parcalar: [program, klasor, p.uygulama] };
  // Boş kabuğu öbüründen ayıran tek şey klasörüdür.
  if (p.kabuk) return { ad: klasor || "Kabuk", parcalar: ["Kabuk", p.uygulama] };
  return { ad: program || klasor || p.uygulama, parcalar: [klasor, p.uygulama] };
}

// `ajanKimligi`: içinde ajan çalışıyorsa ajan listesindeki kimliği (internal/servis, terminalOnEki).
//
// Bir Mac'in iki listesi → en son hareket edenden başlayan tek liste.
export function acikTerminaller(mac, { oturumlar = [], pencereler = [] }) {
  return [
    ...oturumlar.map((o) => ({
      mac, tur: "oturum", kimlik: o.ad, ad: o.ad, zaman: o.hareket ?? o.acilis, oturum: o.ad, acilir: true, adVerilir: adVerilebilir(o), ajan: "", durum: null,
      parcalar: ["tmux", o.bagli > 0 && "Şu an açık", o.pencere > 1 && `${o.pencere} pencere`],
    })),
    ...pencereler.map((p) => ({
      mac, tur: "pencere", kimlik: p.id, zaman: p.zaman, oturum: null, acilir: p.acilir, adVerilir: false, ajan: p.ajan, durum: p.durum, klasor: klasorAdi(p.klasor),
      program: p.ajan ? programAdi(p.ajan) : p.kabuk ? "" : p.program, uygulama: p.uygulama, ...pencereYazisi(p),
    })),
  ].map((t) => ({ ...t, ajanKimligi: t.oturum ? `terminal-${t.oturum}` : t.kimlik, anahtar: `${mac.dnsAdi} ${t.tur} ${t.kimlik}`, alt: t.parcalar.filter((p) => p && p !== t.ad).join(" · ") }))
    .sort((a, b) => dilim(b.zaman) - dilim(a.zaman) || a.anahtar.localeCompare(b.anahtar));
}

// Mac'lerin son bilinen listeleri; ajanlarınki gibi, yanıtsız kalan bir yenilemede eldeki durur.
export function terminalDeposuKur() {
  const listeler = new Map();
  return {
    geldi(dnsAdi, yanit) { listeler.set(dnsAdi, yanit); },
    // [{ mac, terminaller }], Mac listesinin sırasıyla; açık terminali olmayan Mac yoktur.
    liste(macler) {
      return macler
        .filter((m) => ["acik", "denetleniyor"].includes(m.durum) && listeler.has(m.dnsAdi))
        .map((mac) => ({ mac, terminaller: acikTerminaller(mac, listeler.get(mac.dnsAdi)) }))
        .filter((g) => g.terminaller.length);
    },
  };
}
