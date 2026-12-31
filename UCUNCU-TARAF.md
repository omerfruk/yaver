# Üçüncü taraf kitaplıklar

Yaver'le birlikte dağıtılan, Yaver'e ait olmayan kodlar. Sürümler ve lisanslar
depodaki dosyalardan (`yaver-servis/web/ucuncu-taraf/`, `yaver-servis/go.mod`,
`yaver-servis/go.sum`) ve kitaplıkların kendi lisans dosyalarından alınmıştır.
Yaver'in kendi lisansı [LICENSE](LICENSE) dosyasındadır (MIT).

Menü çubuğu uygulaması (Swift) üçüncü taraf paket kullanmaz; yalnızca macOS'un
kendi çerçevelerine bağlanır.

Ajan satırlarında geçen program adları (Claude, Codex, Gemini, Antigravity ve
öbürleri) sahiplerinin markasıdır; yalnızca hangi programın çalıştığını söylemek
için kullanılır. Yaver'in bu şirketlerle bağı yoktur, logo dosyaları da depoda
ve dağıtılan pakette bulunmaz ([belgeler/logolar.md](belgeler/logolar.md)); README'deki ekran
görüntülerinde arayüzün parçası olarak görünürler. Aynı görüntülerdeki Mac ve iPhone resimleri Apple'ındır.

## Telefon arayüzüne gömülenler

Bu dosyalar npm arşivindeki hâlleriyle, **değiştirilmeden** `yaver-servis/web/ucuncu-taraf/`
altında durur ve servisin ikilisine gömülür. Arşiv adresleri, özetleri ve
güncelleme adımları [yaver-servis/web/ucuncu-taraf/OKU.md](yaver-servis/web/ucuncu-taraf/OKU.md)
dosyasındadır.

| Ad | Sürüm | Lisans | Kaynak | Telif |
|---|---|---|---|---|
| noVNC (`@novnc/novnc`) | 1.7.0 | MPL-2.0 | <https://github.com/novnc/noVNC> | noVNC is Copyright (C) 2022 The noVNC authors |
| pako (noVNC ile gelir, `vendor/pako/`) | 1.0.3 tabanlı, noVNC'nin ES modülü uyarlaması | MIT | <https://github.com/nodeca/pako> | Copyright (C) 2014-2016 by Vitaly Puzrin |
| DES (noVNC ile gelir, `core/crypto/des.js`) | noVNC 1.7.0 içindeki kopya | BSD türü lisanslar, dosyanın başlığında | <https://github.com/novnc/noVNC> | Copyright (C) 1999 AT&T Laboratories Cambridge; Copyright (c) 1996 Widget Workshop, Inc.; Copyright (C) 1996 by Jef Poskanzer |
| xterm.js (`@xterm/xterm`) | 6.0.0 | MIT | <https://github.com/xtermjs/xterm.js> | Copyright (c) 2017-2019, The xterm.js authors; Copyright (c) 2014-2016, SourceLair Private Company; Copyright (c) 2012-2013, Christopher Jeffrey |
| xterm.js fit eklentisi (`@xterm/addon-fit`) | 0.11.0 | MIT | <https://github.com/xtermjs/xterm.js> | Copyright (c) 2019, The xterm.js authors |

Lisans metinleri depoda, kitaplıkların yanındadır:

- noVNC: [LICENSE.txt](yaver-servis/web/ucuncu-taraf/novnc/LICENSE.txt),
  [AUTHORS](yaver-servis/web/ucuncu-taraf/novnc/AUTHORS),
  [MPL-2.0 metni](yaver-servis/web/ucuncu-taraf/novnc/docs/LICENSE.MPL-2.0)
- pako: [LICENSE](yaver-servis/web/ucuncu-taraf/novnc/vendor/pako/LICENSE)
- DES: lisans metinleri [des.js](yaver-servis/web/ucuncu-taraf/novnc/core/crypto/des.js) dosyasının başındadır
- xterm.js: [LICENSE](yaver-servis/web/ucuncu-taraf/xterm/LICENSE)
- fit eklentisi: [LICENSE](yaver-servis/web/ucuncu-taraf/xterm/addon-fit/LICENSE)

### noVNC ve MPL-2.0

noVNC'nin MPL-2.0 kapsamındaki dosyaları (`core/` altındakiler) kaynak hâlinde ve
değiştirilmeden dağıtılır; aynı dosyalar bu depoda ve yukarıdaki kaynak adresinde
bulunur. Yaver'in noVNC'yi kullanan kodu ayrı dosyalardadır
(`yaver-servis/web/js/ekran/`) ve Yaver'in kendi lisansına tabidir. noVNC'den
yalnızca `core/`, `vendor/pako/` ve lisans dosyaları alınmıştır; noVNC'nin kendi
arayüzü (HTML, CSS, yazı tipi, görseller) alınmamıştır.

## Servisin ikilisine derlenenler

| Ad | Sürüm | Lisans | Kaynak | Telif |
|---|---|---|---|---|
| `github.com/coder/websocket` | v1.8.17 | ISC | <https://github.com/coder/websocket> | Copyright (c) 2025 Coder |
| `github.com/creack/pty` | v1.1.24 | MIT | <https://github.com/creack/pty> | Copyright (c) 2011 Keith Rarick |
| Go standart kitaplığı ve çalışma zamanı | derleyen Go sürümü (`go.mod`: 1.27) | BSD 3-Clause | <https://go.dev> | Copyright 2009 The Go Authors. |

`go.mod` yalnızca ilk iki modülü ister; ikisinin de başka modüle bağımlılığı
yoktur (`go.sum` yalnızca bu ikisini içerir). Go'nun standart kitaplığı, içine
alınmış `golang.org/x/...` paketleriyle birlikte aynı BSD lisansıyla gelir.

Bu üçünün kaynağı depoda durmadığı için lisans metinleri aşağıdadır.

### github.com/coder/websocket (ISC)

```
Copyright (c) 2025 Coder

Permission to use, copy, modify, and distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```

### github.com/creack/pty (MIT)

```
Copyright (c) 2011 Keith Rarick

Permission is hereby granted, free of charge, to any person
obtaining a copy of this software and associated
documentation files (the "Software"), to deal in the
Software without restriction, including without limitation
the rights to use, copy, modify, merge, publish, distribute,
sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall
be included in all copies or substantial portions of the
Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY
KIND, EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO THE
WARRANTIES OF MERCHANTABILITY, FITNESS FOR A PARTICULAR
PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS
OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR
OTHER LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR
OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

### Go (BSD 3-Clause)

```
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```
