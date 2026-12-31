# Üçüncü taraf kitaplıklar

Dosyalar arşivdeki hâliyle durur, değiştirilmez. Uyarlama gerekiyorsa kitaplığı kullanan
ekranın kodunda yapılır; burada yapılan değişiklik ilk güncellemede kaybolur. Derleme adımı
yoktur, tarayıcı bu dosyaları olduğu gibi ES modülü olarak yükler.

| | noVNC | xterm.js | xterm.js, fit eklentisi |
|---|---|---|---|
| Paket | `@novnc/novnc` | `@xterm/xterm` | `@xterm/addon-fit` |
| Sürüm | 1.7.0 | 6.0.0 | 0.11.0 |
| Kaynak | <https://github.com/novnc/noVNC> | <https://github.com/xtermjs/xterm.js> | aynı depo |
| Lisans | MPL-2.0 (pako: MIT; `core/crypto/des.js`: BSD türü, başlığında) | MIT | MIT |
| Klasör | `novnc/` | `xterm/` | `xterm/addon-fit/` |
| Alınan | `core/`, `vendor/pako/`, `LICENSE.txt`, `AUTHORS`, `docs/LICENSE.MPL-2.0` | `lib/xterm.mjs`, `css/xterm.css`, `LICENSE` | `lib/addon-fit.mjs`, `LICENSE` |

Klasörlerin içindeki yollar arşivdekiyle aynıdır. Alınmayanlar: belgeler, tip tanımları,
CommonJS derlemeleri ve kaynak haritaları (`*.map`; geliştirici araçları açıkken istenir, 403
alması zararsızdır).

```js
import RFB from "/ucuncu-taraf/novnc/core/rfb.js";
import { Terminal } from "/ucuncu-taraf/xterm/lib/xterm.mjs";
import { FitAddon } from "/ucuncu-taraf/xterm/addon-fit/lib/addon-fit.mjs";
// stil: "/ucuncu-taraf/xterm/css/xterm.css"
```

## Arşivler

npm kayıt defterinden indirildi, özetleri kayıt defterinin verdikleriyle karşılaştırıldı.

- <https://registry.npmjs.org/@novnc/novnc/-/novnc-1.7.0.tgz>
  `sha512-ucEJOx4T2avIRCleodk7YobZj5O2Ga2AeLfQ69A/yjG9HHba2+PDgwSkN3FttrmG+70ZGx21sElNFouK13RzyA==`
- <https://registry.npmjs.org/@xterm/xterm/-/xterm-6.0.0.tgz>
  `sha512-TQwDdQGtwwDt+2cgKDLn0IRaSxYu1tSUjgKarSDkUM0ZNiSRXFpjxEsvc/Zgc5kq5omJ+V0a8/kIM2WD3sMOYg==`
- <https://registry.npmjs.org/@xterm/addon-fit/-/addon-fit-0.11.0.tgz>
  `sha512-jYcgT6xtVYhnhgxh3QgYDnnNMYTcf8ElbxxFzX0IZo+vabQqSPAjC3c1wJrKB5E19VwQei89QCiZZP86DCPF7g==`

## Güncelleme

1. Yeni sürümün `dist.tarball` ve `dist.integrity` değerlerini
   `https://registry.npmjs.org/<paket>/<sürüm>` adresinden al, arşivi boş bir geçici klasöre indir.
2. Özeti karşılaştır: `openssl dgst -sha512 -binary <arşiv> | base64`.
3. Yukarıdaki klasörü sil, "Alınan" satırındaki dosyaları aynı yollarla kopyala.
4. Kaynakta `blob:`, `new Worker`, `eval`, `WebAssembly` ve `<style>` kullanımına bak; değiştiyse
   CSP'yi gözden geçir (`internal/yetki/yanit.go`, `cspOlustur`).
5. Bu dosyayı güncelle, `make test-go test-web` çalıştır, uzak ekranı ve terminali telefonda aç.
