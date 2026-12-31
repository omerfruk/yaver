# Program logoları

Ajan satırlarında programın (Claude, Codex, Antigravity…) logosu görünsün
istersen logoları her Mac'te şu klasöre koy ve Yaver'i yeniden aç:

```
~/Library/Application Support/Yaver/logolar/
```

Klasör yoksa ya da programın logosu içinde değilse adının iki harfi görünür.
Klasör uygulamanın dışındadır: Yaver'i güncellemek onu silmez. Telefon, sayfayı
hangi Mac'ten açtıysa onun logolarını gösterir.

**Logolar Yaver'le gelmez.** Şirketlerin markasıdırlar ve herkese açık bir projede
dağıtılmaları izin ister: Anthropic ve Google önceden onay şart koşar, OpenAI
izinsiz kullanımı kabul etmez (kullanım koşullarına 2026-12-29'da bakıldı).
Yaver logo indirmez de; klasörü elle doldurursun. README'deki ekran görüntülerinde,
arayüzün parçası olarak görünürler.

## Dosya adları

| Ad | Ne zaman |
|---|---|
| `claude.svg` | Renkli logo. Şeffaf zeminli `claude.png` de olur (256×256 yeter) |
| `codex.tek.svg` | Tek renkli logo; açık görünümde siyah, koyu görünümde beyaz çizilir |

Adın başı, servisin programa verdiği addır (`/api/ajanlar` yanıtında `ajan`):
`claude`, `codex`, `antigravity`, `gemini`, `opencode`, `goose`, `aider`,
`cursor`, `copilot`, `amp`, `kimi`. Yalnızca küçük harf, rakam ve tire; dosya
en çok 1 MB.

Çizim karenin kenarlarına kadar uzanmalı; boşluk bırakılmış logo küçük görünür.
Bulanıklık süzgeci (`<filter>`) olan SVG'yi macOS düzgün çizmez, onun PNG'sini koy.
