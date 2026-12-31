// WebSocket kapanış kodlarının anlamı. Kodlar servisle ortaktır; metinler doğrudan
// kullanıcıya gösterilir.

// eylem:
//   "sor"      neden belli değil; önce o Mac'e /api/kimlik sorulur, sonra karar verilir
//   "dur"      kendiliğinden yeniden bağlanılmaz, kullanıcı isterse dener
//   "bitti"    karşı uç olağan biçimde kapattı
const YENIDEN = "Yeniden Bağlan";
const KODLAR = {
  1003: { eylem: "dur", neden: "ic-hata" },
  1009: { eylem: "dur", neden: "ic-hata" },
  4400: { eylem: "dur", neden: "ic-hata" },
  4401: { eylem: "sor", neden: "erisim-kapandi" },
  4403: { eylem: "dur", neden: "baglanti-kesildi", baslik: "Bağlantı Mac’inden kesildi", metin: "Yeniden bağlanmak için dokun.", dugme: YENIDEN },
  4429: { eylem: "dur", neden: "cok-baglanti", baslik: "Bağlantı başka yerde açıldı", metin: "Bu telefon aynı Mac’e yeni bir bağlantı açtı, buradaki kapandı.", dugme: YENIDEN },
  // 4460-4462'de giriş sayfası açılır (bkz. ekran-girisi.js); buraya ancak sayfa açılamadıysa gelir.
  4460: { eylem: "dur", neden: "giris-gerekli", baslik: "Giriş gerekli", metin: "Mac’ine girmek için yeniden bağlan.", dugme: YENIDEN },
  4461: { eylem: "dur", neden: "giris-reddedildi", baslik: "Giriş yapılamadı", metin: "Mac’in kullanıcı adını ya da parolayı kabul etmedi.", dugme: "Yeniden Dene" },
  4462: { eylem: "dur", neden: "kayitli-giris-gecersiz", baslik: "Kayıtlı parola geçmiyor", metin: "Mac’inde kayıtlı parola silindi. Yeniden bağlanıp yeni parolanı yaz.", dugme: YENIDEN },
  4463: { eylem: "dur", neden: "giris-desteklenmiyor", baslik: "Giriş yapılamadı", metin: "Mac’in kullanıcı adı ve parolayla girişi şu an kabul etmiyor. Biraz sonra yeniden dene.", dugme: "Yeniden Dene" },
  // 447x: başka bir uygulamada (iTerm, Orca) açık duran terminal açılamadı.
  4470: { eylem: "dur", neden: "iterm-izni-bekleniyor", baslik: "Mac’inde izin bekleniyor", metin: "O Mac’in ekranında Yaver’in iTerm’i denetlemesine izin ver, sonra yeniden dene.", dugme: "Yeniden Dene" },
  4471: { eylem: "dur", neden: "iterm-izni-yok", baslik: "iTerm izni yok", metin: "O Mac’te Sistem Ayarları > Gizlilik ve Güvenlik > Otomasyon’dan Yaver’in altındaki iTerm’i aç.", dugme: "Yeniden Dene" },
  4472: { eylem: "dur", neden: "iterm-api-kapali", baslik: "iTerm’in API’si kapalı", metin: "O Mac’te iTerm > Settings > General > Magic’ten “Enable Python API”yi aç.", dugme: "Yeniden Dene" },
  4473: { eylem: "dur", neden: "pencere-yok", baslik: "Terminal açılamadı", metin: "Mac’inde kapatılmış ya da dışarıdan açılamıyor.", dugme: "Yeniden Dene" },
  4500: { eylem: "dur", neden: "ic-hata" },
  4503: { eylem: "dur", neden: "ekran-paylasma-kapali", baslik: "Ekran Paylaşma kapalı", metin: "Mac’inde Sistem Ayarları > Genel > Paylaşma’dan aç.", dugme: "Yeniden Dene" },
};
const IC_HATA = { baslik: "Bağlantı kesildi", metin: "Beklenmeyen bir hata oldu. Yeniden dene.", dugme: "Yeniden Dene" };
const BITTI = {
  ekran: { baslik: "Bağlantı bitti", metin: "Ekran Paylaşma bağlantıyı kapattı.", dugme: YENIDEN },
  terminal: { baslik: "Oturum bitti", metin: "Mac’indeki kabuk kapandı.", dugme: null },
};

export function kapanisYorumla(kod, tur) {
  if (kod === 1000) return { eylem: "bitti", neden: "oturum-bitti", ...BITTI[tur] };
  const k = KODLAR[kod];
  if (k?.neden === "ic-hata") return { ...IC_HATA, ...k };
  // 1006 (ağ koptu) dahil tanınmayan her kod: ne olduğunu Mac'in kendisi söyler.
  return k ?? { eylem: "sor", neden: "koptu" };
}

// "sor" kararından sonra gelen kimlik yanıtı → sıradaki adım.
//   "yeniden"  yeni bilet alınıp bağlanılır
//   "bekle"    Mac'e şu an ulaşılamıyor, arayla denenir
//   "izin-yok" telefon artık başka bir Tailscale hesabında
export function kimlikYanitiYorumla({ kimlik, hata }) {
  if (kimlik) return "yeniden";
  return hata?.kod === "izin-yok" ? "izin-yok" : "bekle";
}
