// Yüklemeyi tarayıcısız sınamak için XMLHttpRequest'in arayüzün kullandığı kadarı. İstek gerçek
// bir HTTP bağlantısıyla sahte servise gider; gövde parça parça yazılır ki ilerleme ve yarıda
// kesme gerçekten sınansın.

import { request } from "node:http";

const PARCA = 16 * 1024;

// `kurulanlar`: açılan istekler; test başlıklara ve adrese buradan bakar.
export function sahteXhrKur(kurulanlar = []) {
  return () => {
    const x = {
      upload: { onprogress: null }, status: 0, responseText: "", basliklar: {}, yontem: "", adres: "", istek: null, kesildi: false,
      open(yontem, adres) { Object.assign(x, { yontem, adres }); },
      setRequestHeader(ad, deger) { x.basliklar[ad] = deger; },
      abort() { if (x.kesildi) return; x.kesildi = true; x.istek?.destroy(); x.onabort?.(); },
      send(govde) {
        x.istek = request(x.adres, { method: x.yontem, headers: { ...x.basliklar, "Content-Length": govde.size } }, (yanit) => {
          const parcalar = [];
          yanit.on("data", (p) => parcalar.push(p));
          yanit.on("end", () => { if (x.kesildi) return; x.status = yanit.statusCode; x.responseText = Buffer.concat(parcalar).toString("utf8"); x.onload?.(); });
        });
        x.istek.on("error", () => { if (!x.kesildi) x.onerror?.(); });
        yaz(govde);
      },
    };
    async function yaz(govde) {
      const baytlar = Buffer.from(await govde.arrayBuffer());
      for (let giden = 0; giden < baytlar.length && !x.kesildi; giden += PARCA) {
        const son = Math.min(baytlar.length, giden + PARCA);
        await new Promise((tamam) => x.istek.write(baytlar.subarray(giden, son), tamam));
        if (!x.kesildi) x.upload.onprogress?.({ loaded: son, total: baytlar.length });
      }
      if (!x.kesildi) x.istek.end();
    }
    kurulanlar.push(x);
    return x;
  };
}
