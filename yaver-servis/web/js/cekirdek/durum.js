// Hangi ekranın ve hangi durumun gösterileceğine karar veren saf işlevler.

// iPhone'da ilk açılış ana ekrana eklemeyi anlatır. Safari'de devam eden bir kez Mac'lerini
// görünce artık doğrudan listeye gelir.
//   tanidik: bu telefon daha önce en az bir Mac'ten yanıt aldı mı
export function ilkEkran({ tanidik, tur, anaEkran }) {
  return !tanidik && tur === "iphone" && !anaEkran ? "anlatim" : "maclerim";
}

// Geçmişten gelen bir adım bugünkü duruma uymayabilir: Mac'lerini gören telefon anlatıma,
// hiçbir Mac tanımayan telefon kapağa dönmez.
export function ekranDuzelt(istenen, durum) {
  if (istenen === "maclerim" || (["kapak", "ajanlar", "oturumlar", "mac"].includes(istenen) && durum.tanidik)) return istenen;
  return ilkEkran(durum);
}

export function surumDurumu(api, beklenenApi) {
  if (api < beklenenApi) return "mac-eski";
  if (api > beklenenApi) return "sayfa-eski";
  return null;
}

// Bir Mac hakkında bilinenlerin tamamı → tek durum.
//   yoklama: son /api/kimlik sonucu ({kimlik} ya da {hata}); henüz yoksa null
//   tailnet: taze cihaz listesindeki kaydı ({acik}); liste alınamıyorsa null
// "Yanıt vermiyor" ile "ulaşılamıyor" ayrıdır: ilkinde Mac'in ağda açık olduğu bilinir,
// sorun Yaver'dedir. İkincisinde hiçbir şey bilinmez, telefonun Tailscale'i de kapalı olabilir.
export function macDurumu({ yoklama, tailnet, beklenenApi, cevrimici = true }) {
  if (!cevrimici) return "cevrimdisi";
  if (yoklama?.kimlik) return surumDurumu(yoklama.kimlik.api, beklenenApi) ?? "acik";
  if (yoklama?.hata?.kod === "izin-yok") return "izin-yok";
  if (tailnet && !tailnet.acik) return "kapali";
  if (!yoklama) return "denetleniyor";
  return tailnet ? "yanit-vermiyor" : "ulasilamiyor";
}

const KART_DURUMLARI = new Set(["acik", "mac-eski", "sayfa-eski"]);
// Bu durumlar Mac hakkında yeni bir şey söylemez; öğe olduğu yerde kalır.
const BELIRSIZ_DURUMLAR = new Set(["denetleniyor", "cevrimdisi", "ulasilamiyor"]);

// Ekranın hangi bölümünde duracağı: kart ya da "Ulaşılamayanlar"daki satır.
//   taninan: bu Mac daha önce yanıt verdi mi
export function yerSec(durum, taninan, onceki = null) {
  if (BELIRSIZ_DURUMLAR.has(durum)) return onceki ?? (taninan ? "kart" : "satir");
  return KART_DURUMLARI.has(durum) ? "kart" : "satir";
}

// Kullanılabilir bir yere çıkmak hemen, aşağı inmek yalnızca yenileyince olur: parmağın
// altındaki düğme kaymasın.
export function yerTasi(onceki, yeni, tasinabilir) {
  return !onceki || tasinabilir || yeni === "kart" ? yeni : onceki;
}

// Başlığın altındaki genel uyarı. Tek tek durumlar kartlarda zaten yazar.
export function genelUyari(macler, { cevrimici, sayfaninMaci }) {
  if (!cevrimici) return "cevrimdisi";
  if (macler.every((m) => m.durum === "ulasilamiyor" || m.durum === "kapali")
    && macler.some((m) => m.taninan && m.durum === "ulasilamiyor")) return "ulasilamiyor";
  // Sayfayı yenilemek yalnızca sayfanın geldiği Mac güncellendiyse işe yarar.
  if (macler.some((m) => m.durum === "sayfa-eski" && m.dnsAdi === sayfaninMaci)) return "sayfa-eski";
  return null;
}

// Karttaki Ekran/Terminal düğmesinin hâli. Açılamıyorsa düğme nedenini söyler.
//   kayitli: bu sürümde o özelliğin ekranı var mı
export function ozellikDurumu(mac, ozellik, kayitli) {
  if (mac.durum !== "acik" && mac.durum !== "denetleniyor") return "mac-kapali";
  // Mac'in söylediği neden önce gelir: kullanıcının düzeltebileceği odur.
  if (!mac.ozellikler?.[ozellik]) return "ozellik-kapali";
  if (!kayitli) return "ekrani-yok";
  return "acilir";
}
