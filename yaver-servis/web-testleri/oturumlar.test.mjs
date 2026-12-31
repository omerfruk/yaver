// Terminal oturumları: ad kuralı, liste, ilk adım ve servisle sözleşme.
import { test } from "node:test";
import assert from "node:assert/strict";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import { istemciKur } from "../web/js/cekirdek/istemci.js";
import { adVerilebilir, bitirilebilir, ilkAdim, oturumAdiGecerli, oturumAdiHatasi, oturumAdiOner, oturumAltYazisi, oturumCoz, oturumlariSirala } from "../web/js/cekirdek/oturumlar.js";
import { sahteSunucu } from "./sahte-sunucu.mjs";

const oturum = (ad, ek = {}) => ({ ad, acilis: 0, bagli: 0, pencere: 1, bizim: true, ...ek });

test("oturum adı servisin kuralıyla aynıdır ve her yanlışın kendi cümlesi vardır", () => {
  for (const ad of ["a", "oturum-1", "A_b-9", "_x", "9", "x".repeat(32)]) assert.equal(oturumAdiHatasi(ad), null, ad);
  const kotu = ["", "-a", "x".repeat(33), "çay", "iki ad", "a.b", "a:b", "a/b", "$(ls)", "a\n", "ａ"];
  for (const ad of kotu) {
    assert.equal(oturumAdiGecerli(ad), false, ad);
    assert.match(oturumAdiHatasi(ad), /^[A-ZÇĞİÖŞÜ].+\.$/, ad);
  }
  assert.match(oturumAdiHatasi("claude", [oturum("claude")]), /zaten var/);
  for (const ad of [null, undefined, 5, {}]) assert.equal(oturumAdiGecerli(ad), false);
});

test("önerilen ad ilk boş sıradır ve geçerlidir", () => {
  assert.equal(oturumAdiOner([]), "oturum-1");
  assert.equal(oturumAdiOner([oturum("oturum-1"), oturum("oturum-3"), oturum("claude")]), "oturum-2");
  assert.ok(oturumAdiGecerli(oturumAdiOner([])));
});

test("açık olanlar üstte, sonra yeniden eskiye; bitirme yalnızca Yaver'in açtığında", () => {
  const liste = [oturum("eski", { acilis: 1 }), oturum("yeni", { acilis: 9 }), oturum("acik", { acilis: 2, bagli: 1 }), oturum("b", { acilis: 5 }), oturum("a", { acilis: 5 })];
  assert.deepEqual(oturumlariSirala(liste).map((o) => o.ad), ["acik", "yeni", "a", "b", "eski"]);
  assert.equal(liste[0].ad, "eski", "verilen liste değişmez");
  assert.deepEqual([oturum("x"), oturum("x", { bizim: false }), undefined].map(bitirilebilir), [true, false, false]);
});

test("ad yalnızca Yaver'in açtığında ve kimlik bildiren serviste değişir", () => {
  assert.deepEqual([oturum("x", { kimlik: "3-1" }), oturum("x", { kimlik: "3-1", bizim: false }), oturum("x", { kimlik: null }), undefined].map(adVerilebilir), [true, false, false, false]);
});

test("satırın alt yazısı", () => {
  const an = Date.now();
  assert.equal(oturumAltYazisi(oturum("x", { acilis: an - 12 * 60_000 }), an), "Açılış: 12 dk önce");
  assert.equal(oturumAltYazisi(oturum("x", { bagli: 2, pencere: 3 }), an), "Şu an açık · 3 pencere");
  assert.equal(oturumAltYazisi(oturum("x", { acilis: null }), an), "");
});

test("terminale girince: seçilecek bir şey yoksa liste gösterilmez", () => {
  const [a, b] = [oturum("a"), oturum("b")];
  assert.deepEqual(ilkAdim({ tmux: false, oturumlar: [] }, "a"), { tur: "kabuk" });
  assert.deepEqual(ilkAdim({ tmux: true, oturumlar: [] }), { tur: "yeni" });
  assert.deepEqual(ilkAdim({ tmux: true, oturumlar: [a] }), { tur: "oturum", ad: "a" });
  assert.deepEqual(ilkAdim({ tmux: true, oturumlar: [a, b] }), { tur: "liste" });
  assert.deepEqual(ilkAdim({ tmux: true, oturumlar: [a, b] }, "b"), { tur: "oturum", ad: "b" }, "yenilenen sayfa kaldığı oturuma döner");
  assert.deepEqual(ilkAdim({ tmux: true, oturumlar: [a, b] }, "bitmis"), { tur: "liste" });
});

test("servisin yanıtı tek biçime indirilir; adı bozuk oturum listeye girmez", () => {
  assert.deepEqual(oturumCoz({ ad: "x", kimlik: "3-1", olusturma: "2026-12-28T10:00:00Z", bagli: 1, bizim: "evet", pencere: 2 }), { ad: "x", kimlik: "3-1", acilis: Date.UTC(2026, 11, 28, 10), hareket: null, bagli: 1, pencere: 2, bizim: false });
  assert.deepEqual(oturumCoz({ ad: "x" }), { ad: "x", kimlik: null, acilis: null, hareket: null, bagli: 0, pencere: 1, bizim: false });
  for (const kotu of [null, {}, { ad: "a b" }, { ad: "-L" }]) assert.equal(oturumCoz(kotu), null);
});

test("sahte servisle sözleşme: listele, aç, ad ver, bitir; alanlar gerçek servisinkiyle aynı", async (t) => {
  const sunucu = sahteSunucu().listen(0, "127.0.0.1");
  await once(sunucu, "listening");
  t.after(() => { sunucu.closeAllConnections(); sunucu.close(); });
  const taban = `http://127.0.0.1:${sunucu.address().port}`;
  const istemci = istemciKur({ taban });
  const red = (is) => is.then(() => assert.fail("hata bekleniyordu"), (h) => [h.kod, h.durum]);
  assert.deepEqual(await istemci.oturumlar(), { tmux: false, oturumlar: [], pencereler: [] });
  assert.deepEqual(await red(istemci.oturumAc()), ["tmux-yok", 409]);
  await fetch(`${taban}/_sahte?ozellik=terminal,tmux&oturumlar=claude*,oturum-1`);
  assert.deepEqual((await istemci.oturumlar()).oturumlar.map((o) => [o.ad, o.bizim]), [["claude", false], ["oturum-1", true]]);
  assert.equal(await istemci.oturumAc(), "oturum-2");
  assert.equal(await istemci.oturumAc("yeni"), "yeni");
  assert.deepEqual(await red(istemci.oturumAc("yeni")), ["oturum-var", 409]);
  assert.deepEqual(await red(istemci.oturumAc("")), ["ad-gecersiz", 400]);
  const kimlikler = async () => Object.fromEntries((await istemci.oturumlar()).oturumlar.map((o) => [o.ad, o.kimlik]));
  const ilkKimlikler = await kimlikler();
  await istemci.oturumAdlandir("yeni", "derleme");
  assert.deepEqual([(await kimlikler()).derleme, (await kimlikler()).yeni], [ilkKimlikler.yeni, undefined], "ad değişir, kimlik kalır");
  assert.deepEqual(await red(istemci.oturumAdlandir("derleme", "oturum-1")), ["oturum-var", 409]);
  assert.deepEqual(await red(istemci.oturumAdlandir("derleme", "a b")), ["ad-gecersiz", 400]);
  assert.deepEqual(await red(istemci.oturumAdlandir("yeni", "x")), ["oturum-yok", 404]);
  assert.deepEqual(await red(istemci.oturumAdlandir("claude", "x")), ["oturum-bizim-degil", 403]);
  assert.equal(await istemci.oturumBitir("derleme"), undefined, "204 gövdesizdir");
  assert.deepEqual(await red(istemci.oturumBitir("derleme")), ["oturum-yok", 404]);
  assert.deepEqual(await red(istemci.oturumBitir("claude")), ["oturum-bizim-degil", 403]);

  const [ham] = (await (await fetch(`${taban}/api/oturumlar`)).json()).oturumlar;
  const go = readFileSync(new URL("../internal/terminal/terminal.go", import.meta.url), "utf8");
  const alanlar = [.../type OturumBilgisi struct \{([^}]*)\}/.exec(go)[1].matchAll(/json:"(\w+)/g)].map((m) => m[1]);
  assert.deepEqual(Object.keys(ham).sort(), alanlar.sort());
  const uclar = readFileSync(new URL("../internal/api/oturumlar.go", import.meta.url), "utf8");
  for (const kod of ["ad-gecersiz", "oturum-var", "tmux-yok", "oturum-yok", "oturum-bizim-degil"]) assert.ok(uclar.includes(`"${kod}"`), kod);
});
