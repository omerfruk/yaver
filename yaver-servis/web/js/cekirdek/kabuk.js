// Service worker'ın sayfa tarafı. Yeni sürüm sessizce iner; sayfa ona kimsenin işi
// bölünmeyecekken kendiliğinden geçer: açılışta, daha hiçbir şey gösterilmeden, ve sonradan
// liste açıkken (açık bir bağlantı ya da sayfa yokken). Kullanıcıya yalnızca Mac'indeki sürüm
// sayfayla konuşamayacak kadar yeniyse bir şey sorulur.

const YANIT_SURESI = 10_000;
const GECIS_ISARETI = "yaver.surum-gecisi";

//   oturum   sessionStorage; yenilemeden sonra da duran tek yer
//   yenile   sayfayı yeniden yükler
export function kabukBagla(sw, { oturum = null, yenile = () => {} } = {}) {
  let hazir = false;
  sw?.addEventListener("message", (olay) => { if (olay.data?.tip === "yeni-surum") hazir = true; });

  // Kendiliğinden geçiş art arda yinelenmez: service worker bir nedenle her açılışta "yeni
  // sürüm var" derse sayfa durmadan yenilenirdi. İşaret, sürüm oturunca kalkar.
  const isaret = {
    varMi() { try { return oturum?.getItem(GECIS_ISARETI) === "1"; } catch { return false; } },
    koy() { try { oturum?.setItem(GECIS_ISARETI, "1"); } catch { /* işaretsiz de geçilir */ } },
    kaldir() { try { oturum?.removeItem(GECIS_ISARETI); } catch { /* bkz. yukarısı */ } },
  };

  // Mac'te daha yeni bir arayüz var mı? true/false; sorulamadıysa null.
  async function tazele() {
    const isci = sw?.controller;
    if (!isci) return null;
    const kanal = new MessageChannel();
    const yeni = await new Promise((coz) => {
      const sayac = setTimeout(() => coz(null), YANIT_SURESI);
      kanal.port1.onmessage = (olay) => { clearTimeout(sayac); coz(olay.data?.yeni ?? null); };
      isci.postMessage({ tip: "tazele" }, [kanal.port2]);
    });
    kanal.port1.close();
    if (yeni) hazir = true;
    if (yeni === false) isaret.kaldir();
    return yeni;
  }

  // İnmiş yeni sürüme geçer; geçtiyse true. Ne zaman çağrılacağına çağıran karar verir.
  function gec() {
    if (!hazir || isaret.varMi()) return false;
    isaret.koy();
    yenile();
    return true;
  }

  return {
    get yeniSurumHazir() { return hazir; },
    tazele,
    gec,

    async kaydet() {
      // Kayıt başarısızsa (gizli sekme, eski tarayıcı) arayüz çevrimdışı açılmaz, gerisi çalışır.
      try { await sw?.register("/sw.js", { type: "module", updateViaCache: "none" }); } catch { /* bkz. yukarısı */ }
    },

    // Sayfa açılırken, hiçbir ekran kurulmadan çağrılır. Service worker sayfayı önbellekten
    // verip yenisini arkadan indirdiği için, Mac güncellendikten sonraki ilk açılış eski
    // sürümle başlar; burada beklenmezse yeni sürüm ancak bir sonraki yenilemede görünür. Mac'e
    // ulaşılamıyorsa açılış `sure`den uzun bekletilmez. Geçildiyse true döner.
    async acilistaGec(sure) {
      if (!sw?.controller) return false;
      let sayac;
      await Promise.race([tazele(), new Promise((coz) => { sayac = setTimeout(coz, sure); })]);
      clearTimeout(sayac);
      return gec();
    },
  };
}
