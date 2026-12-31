// Mac'lerdeki kod ajanları: doğrulama, sıralama, satır yazıları. İstekleri istemci.js atar.
// Yaver ajanı yönetmez; ne yaptığını gösterir ve açık olduğu yere götürür.

import { oturumAdiGecerli } from "./oturumlar.js";

const DAKIKA = 60_000;
const SAAT = 60 * DAKIKA;

// Sıra listedeki sıradır: önce kullanıcıyı bekleyenler. `yeniOnde` yalnızca zamanı duran durumlardadır:
// çalışanın ve terminaldekinin zamanı durmadan değişir (terminaline bakmak bile yeniler), sıraları
// ona bağlı olsaydı satır tam basılırken yer değiştirir, başka bir ajan açılırdı.
export const DURUMLAR = [
  { ad: "bekliyor", metin: "Seni bekliyor", simge: "ajan-soru", yeniOnde: true },
  { ad: "calisiyor", metin: "Çalışıyor", simge: null },
  // tmux'taki ajan ne yaptığını bildirmez; yalnızca açık olduğu bilinir.
  { ad: "acik", metin: "Terminalde açık", simge: "terminal" },
  { ad: "bitti", metin: "Bitti", simge: "onay", yeniOnde: true },
];
const SIRA = new Map(DURUMLAR.map((d, i) => [d.ad, i]));
export const durumBilgisi = (ad) => DURUMLAR[SIRA.get(ad)];

const KIMLIK = /^[A-Za-z0-9._:-]{1,200}$/;
export const PENCERE_KIMLIGI = /^pencere-[A-Za-z0-9._:-]{1,190}$/;
const metin = (deger, azami) => (typeof deger === "string" ? deger.trim().slice(0, azami) : "");

// Servisin yanıtındaki ajan → arayüzün kullandığı biçim; tanınmayan satır null'dır.
export function ajanCoz(ham) {
  if (typeof ham?.id !== "string" || !KIMLIK.test(ham.id) || !SIRA.has(ham.durum)) return null;
  const terminalde = ham.kaynak === "terminal";
  if (terminalde ? !oturumAdiGecerli(ham.oturum) : !["orca", "pencere"].includes(ham.kaynak)) return null;
  const zaman = Date.parse(ham.zaman);
  return {
    id: ham.id,
    kaynak: ham.kaynak,
    program: metin(ham.ajan, 40),
    durum: ham.durum,
    baslik: metin(ham.baslik, 200) || "Ajan",
    proje: metin(ham.proje, 100),
    dal: metin(ham.dal, 100),
    mesaj: metin(ham.mesaj, 1000),
    zaman: Number.isFinite(zaman) ? zaman : null,
    oturum: terminalde ? ham.oturum : null,
    // Doluysa terminali telefonda açılır; başka bir uygulamadaki (iTerm, Orca) sekmenin kimliğidir.
    pencere: typeof ham.pencere === "string" && PENCERE_KIMLIGI.test(ham.pencere) ? ham.pencere : null,
  };
}

// Servis programın komut adını yollar: "claude", "qwen-code". Ekranda okunan adı ve simgesi
// olmayınca karoda duran iki harfi buradadır; Mac uygulamasınınkiyle aynıdır (testli).
const OZEL_ADLAR = { opencode: "OpenCode" };
// İlk iki harf yetmez: Codex, Copilot'la karışır; Antigravity'nin komutu "agy"dir.
const OZEL_HARFLER = { codex: "Cx", antigravity: "Ag" };
export const programAdi = (program) => (Object.hasOwn(OZEL_ADLAR, program) ? OZEL_ADLAR[program]
  : program.split("-").filter(Boolean).map((s) => s[0].toUpperCase() + s.slice(1)).join(" "));
export const programHarfi = (program) => (Object.hasOwn(OZEL_HARFLER, program) ? OZEL_HARFLER[program] : (programAdi(program) || "Ajan").slice(0, 2));

// Birkaç Mac'in listesi → tek liste. `mac` satıra yazılır, `anahtar` satırı yenilemeler arasında tanıtır.
export function ajanlariBirlestir(kaynaklar) {
  return kaynaklar
    .flatMap(({ mac, ajanlar }) => ajanlar.map((a) => ({ ...a, mac, anahtar: `${mac.dnsAdi} ${a.id}` })))
    .sort((a, b) => SIRA.get(a.durum) - SIRA.get(b.durum)
      || (durumBilgisi(a.durum).yeniOnde ? (b.zaman ?? 0) - (a.zaman ?? 0) : 0)
      || a.anahtar.localeCompare(b.anahtar));
}

// Karttaki "2 ajan": biten ajan sayılmaz, orada yapılacak bir şey kalmamıştır.
export function ajanOzeti(ajanlar) {
  const suren = ajanlar.filter((a) => a.durum !== "bitti").length;
  return suren ? `${suren} ajan` : "";
}

// Satırın sonundaki süre: son hareketten bu yana. Çalışan ajan zaten hareketlidir, "şimdi" yazılmaz.
export function ajanSuresi({ zaman, durum }, simdi = Date.now()) {
  if (zaman === null) return "";
  const fark = simdi - zaman;
  if (fark < DAKIKA) return durum === "bekliyor" || durum === "bitti" ? "şimdi" : "";
  if (fark < SAAT) return `${Math.floor(fark / DAKIKA)} dk`;
  if (fark < 24 * SAAT) return `${Math.floor(fark / SAAT)} sa`;
  return `${Math.floor(fark / (24 * SAAT))} gün`;
}

// Mac'lerin son bilinen ajanları. Yanıt gelmeyen bir yenilemede eldeki kalır; Mac'in kendisi
// yanıt vermiyorsa ajanları da gösterilmez, eskimiş bir "seni bekliyor" kimseyi yanıltmasın.
export function ajanDeposuKur() {
  const listeler = new Map();
  return {
    geldi(dnsAdi, ajanlar) { listeler.set(dnsAdi, ajanlar); },
    //   macler: ekrandaki Mac listesi (bkz. mac-listesi.js)
    liste(macler) {
      return ajanlariBirlestir(macler
        .filter((m) => ["acik", "denetleniyor"].includes(m.durum) && m.ozellikler?.ajan && listeler.has(m.dnsAdi))
        .map((mac) => ({ mac, ajanlar: listeler.get(mac.dnsAdi) })));
    },
  };
}
