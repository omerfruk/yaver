// "3 saat önce" gibi kısa zaman yazıları.

const DAKIKA = 60_000;
const SAAT = 60 * DAKIKA;

export function neZaman(an, simdi = Date.now()) {
  const fark = simdi - an;
  if (!Number.isFinite(fark)) return "";
  // Mac'in saati ileriyse eksi çıkar; "2 dakika sonra" yazmak yanıltırdı.
  if (fark < DAKIKA) return "az önce";
  if (fark < SAAT) return `${Math.floor(fark / DAKIKA)} dk önce`;
  const o = new Date(an), b = new Date(simdi);
  const gunBasi = (d) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const gun = Math.round((gunBasi(b) - gunBasi(o)) / (24 * SAAT));
  if (gun === 0 || fark < 6 * SAAT) return `${Math.floor(fark / SAAT)} saat önce`;
  if (gun === 1) return `dün ${String(o.getHours()).padStart(2, "0")}.${String(o.getMinutes()).padStart(2, "0")}`;
  if (gun < 7) return `${gun} gün önce`;
  const yil = o.getFullYear() === b.getFullYear() ? undefined : "numeric";
  return new Intl.DateTimeFormat("tr", { day: "numeric", month: "long", year: yil }).format(o);
}
