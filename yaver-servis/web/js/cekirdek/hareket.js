// Parmakların ne yaptığını anlar: dokunma, kaydırma, basılı tutma, iki parmak, kıstırma.
// Ne anlama geldiğini bilmez; onu kipe göre ekran-yorumcusu.js söyler. Yalnızca sayı ve saat
// görür: `parmaklar` o an ekrana değenlerdir ([{ id, x, y }]), `an` olayın zamanıdır (ms).
//
//   degdi                          ilk parmak değdi
//   dokun      { parmak, x, y, an }        1 ya da 2 parmakla kısa dokunuş
//   kay        { dx, dy, x, y, hiz }       tek parmak kayıyor (hiz: px/ms)
//   basili     { x, y }                    parmak kıpırdamadan durdu
//   basiliKay  { dx, dy, x, y, hiz }       … ve şimdi kayıyor
//   basiliBitti
//   teker      { dx, dy, x, y }            iki parmak birlikte kayıyor
//   tekerBitti { hizX, hizY }
//   kistir     { oran, odak, simdi }       baştan beri açılma oranı, ilk ve şimdiki orta nokta
//   kistirBitti

const DOKUNMA_SURESI = 300;
// İki parmak aynı anda inip kalkmaz.
const IKI_DOKUNMA_SURESI = 400;
const BASILI_SURESI = 450;
// Dokunurken parmak biraz kayar; bu kadarı hareket sayılmaz.
const KAYMA_PAYI = 10;
// Yavaş ve bilerek yapılan küçük hareket ise tıklama değildir: küçük bir düğmeye böyle nişan alınır.
const YAVAS_AN = 180;
const YAVAS_KAYMA_PAYI = 5;
const IKI_KAYMA_PAYI = 8;
const ACILMA_PAYI = 14;
// Eğik kaydırma, iki eksenden biri belirginse ona kilitlenir; sayfa yana kaymasın.
const EKSEN_ORANI = 2;
// Son hareketten sonra bu kadar duran parmak, kalkarken fırlatmış sayılmaz.
const DURMA = 60;

const orta = ([a, b]) => ({ x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 });
const aralik = ([a, b]) => Math.max(1, Math.hypot(a.x - b.x, a.y - b.y));

export function hareketTaniyiciKur(olay) {
  let hal = "bos";
  let ilk = null;        // hareketin başladığı yer ve an
  let son = null;        // son görülen yer ve an
  let hiz = { x: 0, y: 0 };
  let tiklanabilir = false;
  let eksen = null;
  let sayac = null;

  const yer = (parmaklar) => (parmaklar.length > 1 ? orta(parmaklar) : { x: parmaklar[0].x, y: parmaklar[0].y });

  function gec(yeni) {
    clearTimeout(sayac);
    hal = yeni;
  }

  function basla(yeni, parmaklar, an) {
    gec(yeni);
    son = { ...yer(parmaklar), an };
    ilk = { ...son, id: parmaklar[0].id, aralik: parmaklar.length > 1 ? aralik(parmaklar) : 0 };
    hiz = { x: 0, y: 0 };
  }

  function adim(nokta, an) {
    const dx = nokta.x - son.x, dy = nokta.y - son.y, sure = Math.max(1, an - son.an);
    // Tek bir gecikmiş olay hızı zıplatmasın diye önceki değerle ortalanır.
    hiz = { x: (hiz.x + dx / sure) / 2, y: (hiz.y + dy / sure) / 2 };
    son = { ...nokta, an };
    return { dx, dy, ...nokta, hiz: Math.hypot(hiz.x, hiz.y) };
  }

  function ikiKarar(parmaklar, nokta) {
    const acilma = Math.abs(aralik(parmaklar) - ilk.aralik);
    const dx = Math.abs(nokta.x - ilk.x), dy = Math.abs(nokta.y - ilk.y);
    if (acilma > ACILMA_PAYI && acilma > Math.hypot(dx, dy)) return "kistir";
    if (Math.hypot(dx, dy) <= IKI_KAYMA_PAYI) return null;
    eksen = dy > EKSEN_ORANI * dx ? "y" : dx > EKSEN_ORANI * dy ? "x" : null;
    return "teker";
  }

  function bitir() {
    if (hal === "basili") olay("basiliBitti");
    if (hal === "kistir") olay("kistirBitti");
    if (hal === "teker") olay("tekerBitti", { hizX: 0, hizY: 0 });
  }

  return {
    get hal() { return hal; },

    dokunuldu(parmaklar, an) {
      if (hal === "bos") {
        basla("bir", parmaklar.slice(0, 1), an);
        tiklanabilir = true;
        olay("degdi");
        sayac = setTimeout(() => { gec("basili"); olay("basili", { x: son.x, y: son.y }); }, BASILI_SURESI);
      }
      if (parmaklar.length === 2 && (hal === "bir" || hal === "kay")) {
        const baslangic = ilk.an;
        if (hal === "kay") tiklanabilir = false;
        basla("iki", parmaklar, an);
        ilk.an = baslangic;
      } else if (parmaklar.length > 2 && hal !== "basili") {
        bitir();
        gec("bekle");
      }
    },

    oynadi(parmaklar, an) {
      if (hal === "bir" || hal === "kay" || hal === "basili") {
        // Sürüklerken değen ikinci parmak karışmaz.
        const parmak = parmaklar.find((p) => p.id === ilk.id);
        if (!parmak) return;
        const nokta = { x: parmak.x, y: parmak.y };
        if (hal === "bir") {
          const yol = Math.hypot(nokta.x - ilk.x, nokta.y - ilk.y);
          if (yol <= (an - ilk.an > YAVAS_AN ? YAVAS_KAYMA_PAYI : KAYMA_PAYI)) return;
          // Eşiğe kadarki yol sayılmaz; imleç zıplamasın.
          basla("kay", [parmak], an);
          return;
        }
        return void olay(hal === "kay" ? "kay" : "basiliKay", adim(nokta, an));
      }
      if (parmaklar.length < 2) return;
      const iki = parmaklar.slice(0, 2), nokta = orta(iki);
      if (hal === "iki") {
        const karar = ikiKarar(iki, nokta);
        if (!karar) return;
        basla(karar, iki, an);
        return;
      }
      if (hal === "teker") {
        const a = adim(nokta, an);
        olay("teker", { dx: eksen === "y" ? 0 : a.dx, dy: eksen === "x" ? 0 : a.dy, x: ilk.x, y: ilk.y });
      } else if (hal === "kistir") {
        olay("kistir", { oran: aralik(iki) / ilk.aralik, odak: { x: ilk.x, y: ilk.y }, simdi: nokta });
      }
    },

    // `parmaklar`: hâlâ değenler.
    kalkti(parmaklar, an) {
      const suren = an - ilk?.an;
      if (hal === "teker") {
        const durdu = an - son.an > DURMA;
        gec("bekle");
        olay("tekerBitti", { hizX: durdu || eksen === "y" ? 0 : hiz.x, hizY: durdu || eksen === "x" ? 0 : hiz.y });
      } else if (hal === "kistir") {
        gec("bekle");
        olay("kistirBitti");
      } else if (hal === "basili" && !parmaklar.some((p) => p.id === ilk.id)) {
        gec("bekle");
        olay("basiliBitti");
      } else if (hal === "kay" || (hal === "bir" && parmaklar.length)) {
        gec("bekle");
      }
      if (parmaklar.length) return;
      const bitti = hal;
      gec("bos");
      if (!tiklanabilir) return;
      if (bitti === "bir" && suren <= DOKUNMA_SURESI) olay("dokun", { parmak: 1, x: ilk.x, y: ilk.y, an });
      if (bitti === "iki" && suren <= IKI_DOKUNMA_SURESI) olay("dokun", { parmak: 2, x: ilk.x, y: ilk.y, an });
    },

    // Sistem dokunuşu elimizden aldı (bildirim merkezi, uygulama değişti): basılı düğme basılı kalmasın.
    iptal() {
      bitir();
      gec("bos");
    },
  };
}
