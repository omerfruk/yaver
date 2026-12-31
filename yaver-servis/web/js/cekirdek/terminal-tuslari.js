// Tuşların kabuğa giden karşılıkları.

const OKLAR = { yukari: "A", asagi: "B", sag: "C", sol: "D" };

//   uygulamaKipi   tam ekran programlar okları başka diziyle ister (DECCKM)
export function tusDizisi(ad, { kontrol = false, uygulamaKipi = false } = {}) {
  if (ad === "esc") return "\x1b";
  if (ad === "tab") return "\t";
  const harf = OKLAR[ad];
  if (!harf) throw new RangeError(`bilinmeyen tuş: ${ad}`);
  if (kontrol) return `\x1b[1;5${harf}`;
  return uygulamaKipi ? `\x1bO${harf}` : `\x1b[${harf}`;
}

const OZEL = { " ": "\x00", "?": "\x7f", "/": "\x1f", "-": "\x1f", "|": "\x1c", "~": "\x1e", "\x7f": "\x08" };

// ⌃ ile birlikte basılan tek karakter. Karşılığı olmayan karakter olduğu gibi gider.
export function kontrolUygula(metin) {
  if (OZEL[metin] !== undefined) return OZEL[metin];
  // Türkçe klavyede küçük i'nin yerinde ı vardır; ikisi de ⌃I'dır.
  const buyuk = metin === "İ" ? "I" : metin.toUpperCase();
  const kod = buyuk.length === 1 ? buyuk.charCodeAt(0) : 0;
  return kod >= 0x40 && kod <= 0x5f ? String.fromCharCode(kod & 0x1f) : metin;
}

// xterm.js'in kendi ürettiği: fare ve odak raporları, programın renk, imleç ve sürüm sorularına
// yanıtlar. Hepsi kullanıcının yazdıklarıyla aynı yoldan gelir, ama yazılmış sayılmaz.
export const raporMu = (metin) => /^\x1b(?:\]|P|\[(?:[<M?>]|[IO]$|\d+;\d+R$|\dn$))/.test(metin);

// tmux geçmişte gezerken üst satırın sağ ucuna, renkli zeminle "[konum/toplam]" yazar. Kaç
// satır yukarıda olunduğunu söyler, gezilmiyorsa null.
//   satirlar   ilk iki satır (tmux'un durum satırı üstte olabilir): { metin, ucuRenkli }; metin
//              sağdaki boşluklarıyla birliktedir
export function tmuxKonumu(satirlar) {
  for (const { metin, ucuRenkli } of satirlar) {
    const m = ucuRenkli && /\[(\d+)\/\d+\]$/.exec(metin);
    if (m) return Number(m[1]);
  }
  return null;
}
