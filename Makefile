# Geliştirme, deneme ve CI aynı komutları buradan çalıştırır; iş akışında ayrı bir
# komut listesi tutulsaydı zamanla yereldekinden ayrışırdı.
# macOS'un kendi make'i 3.81'dir: .ONESHELL ve .SHELLFLAGS yoktur, bu yüzden çok
# satırlı tarifler tek kabukta `set -eu` ile birleştirilir.

.DEFAULT_GOAL := yardim
.PHONY: help yardim test test-go test-web test-swift test-dagitim uyum-servisi calistir uygulama paket kur temizle

CIKTI  := cikti
PAKET  := $(CIKTI)/Yaver.app
SERVIS := $(CIKTI)/yaver-servis
UYUM_SERVISI := $(CIKTI)/yaver-servis-uyum

# Etiket yokken --always kısa commit'i verir; git deposu olmayan bir kaynak
# arşivinde de derleme durmasın.
SURUM ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo gelistirme)

HEDEF ?= /Applications
# AC=0: kurulumdan sonra uygulamayı açma (denemeler ve betikler için).
AC ?= 1

# Kullanıcının verdiği değerler tarife metin olarak gömülmez, ortamdan okunur;
# boşluk ya da tırnak içeren bir yol komutu bölmesin.
export SURUM HEDEF AC PORT DIS_KAPI VERI TMUX_SOKET

help yardim:
	@echo "Yaver komutları:"
	@echo ""
	@echo "  make test       Go denetimleri ve testleri, telefon arayüzü, Swift ve sürüm testleri"
	@echo "  make calistir   Servisi uygulama olmadan başlatır"
	@echo "                  PORT=... yerel port, DIS_KAPI=... Tailscale'in açtığı kapı,"
	@echo "                  VERI=... veri klasörü, TMUX_SOKET=... ayrı tmux sunucusu"
	@echo "  make uygulama   $(PAKET) paketini üretir (yalnızca bu Mac'in mimarisi)"
	@echo "  make paket      Başka Mac'lere verilecek evrensel paketi ve DMG'yi üretir"
	@echo "                  SURUM=0.3.0 verilmezse sürüm git etiketinden türetilir"
	@echo "  make kur        Paketi HEDEF klasörüne (varsayılan /Applications) kurar ve açar (AC=0: açmaz)"
	@echo "  make temizle    Üretilen dosyaları siler"

test: test-go test-web test-swift test-dagitim

test-go:
	go -C yaver-servis vet ./...
	@# gofmt biçimsiz dosya bulsa da 0 ile çıkar; hata saymak için çıktısına bakılır.
	@set -eu; \
	bicimsiz="$$(gofmt -l yaver-servis)"; \
	if [ -n "$$bicimsiz" ]; then \
		echo "gofmt uygulanmamış dosyalar:" >&2; \
		echo "$$bicimsiz" >&2; \
		exit 1; \
	fi
	go -C yaver-servis test -race ./...

# Node yalnızca test için gerekir; uygulamada ve derlemede yeri yoktur.
test-web:
	@set -eu; \
	if ! command -v node >/dev/null 2>&1; then \
		echo "Telefon arayüzünün testleri için Node 22 ya da yenisi gerekli (brew install node)." >&2; exit 1; \
	fi; \
	surum="$$(node --version)"; ana="$${surum#v}"; ana="$${ana%%.*}"; \
	if [ "$$ana" -lt 22 ]; then \
		echo "Node 22 ya da yenisi gerekli, bulunan: $$surum" >&2; exit 1; \
	fi
	node --test 'yaver-servis/web-testleri/*.test.mjs'

# Uygulama, uyum testlerinde (UyumTests.swift) gerçek servisle konuşur.
test-swift: uyum-servisi
	YAVER_UYUM_SERVISI="$(CURDIR)/$(UYUM_SERVISI)" swift test --package-path YaverMac

# Go'nun test ikilisi servisle aynı kodu koşar ama Tailscale'i sahtedir; asıl ikili bu Mac'in gerçek
# tailnet'inde kapı açardı. -race: test-go aynı paketleri böyle derlemiştir, burada yalnızca bağlanır.
uyum-servisi:
	@mkdir -p $(CIKTI)
	go -C yaver-servis test -c -race -o ../$(UYUM_SERVISI) .

test-dagitim:
	@# Kurulum penceresi testi çoğunlukla hdiutil'i bekler; öbürleri o sırada koşar.
	@set -eu; \
	./dagitim/dmg/dmg-testi.sh & dmg=$$!; \
	sonuc=0; \
	./dagitim/surum-testi.sh || sonuc=1; \
	./dagitim/paket-testi.sh || sonuc=1; \
	wait $$dmg || sonuc=1; \
	exit $$sonuc

# `go -C` klasör değiştirdiği için göreli VERI yolu burada tamamlanır; yoksa veri kaynak
# klasörüne yazılırdı. "~", zsh'te değişkenin içinde açılmaz.
calistir:
	@set -eu; \
	case "$${VERI:-}" in \
		"" | /*) ;; \
		"~/"*) VERI="$$HOME/$${VERI#??}" ;; \
		*) VERI="$$PWD/$$VERI" ;; \
	esac; \
	set -x; \
	exec go -C yaver-servis run . --gelistirme $${PORT:+--port "$$PORT"} $${DIS_KAPI:+--dis-kapi "$$DIS_KAPI"} \
		$${VERI:+--veri "$$VERI"} $${TMUX_SOKET:+--tmux-soket "$$TMUX_SOKET"}

uygulama:
	@mkdir -p $(CIKTI)
	@# CGO kapalı: tek, kendi başına çalışan ikili. -trimpath: derleyenin ev yolu
	@# dağıtılan ikiliye yazılmasın.
	CGO_ENABLED=0 go -C yaver-servis build -trimpath -ldflags "-s -w -X 'main.surum=$$SURUM'" -o ../$(SERVIS) .
	./YaverMac/paketle-gelistirme.sh $(SERVIS)

# SURUM verilmediyse betik onu kendisi türetir: yukarıdaki değer anlamsal sürüm değildir.
paket:
	./dagitim/paketle.sh $(if $(filter file,$(origin SURUM)),,"$$SURUM")

kur: uygulama
	@set -eu; \
	if [ ! -d "$$HEDEF" ]; then echo "Hedef klasör yok: $$HEDEF" >&2; exit 1; fi; \
	kurulu="$$HEDEF/Yaver.app"; \
	if [ "$$kurulu" -ef "$(PAKET)" ]; then echo "HEDEF, derleme klasörünün kendisi olamaz." >&2; exit 1; fi; \
	: "Çalışan kopyanın dosyaları altından değiştirilmesin. Servis de beklenir:"; \
	: "portu bırakmadan yenisi açılırsa başka bir porta kayar."; \
	eski="$$(pgrep -x Yaver || true)"; \
	if [ -n "$$eski" ]; then \
		for kimlik in $$eski; do eski="$$eski $$(pgrep -P "$$kimlik" || true)"; done; \
		pkill -x Yaver || true; \
		for kimlik in $$eski; do \
			deneme=0; \
			while kill -0 "$$kimlik" 2>/dev/null; do \
				deneme=$$((deneme + 1)); \
				if [ "$$deneme" -gt 50 ]; then echo "Çalışan Yaver kapanmadı (süreç $$kimlik)." >&2; exit 1; fi; \
				sleep 0.1; \
			done; \
		done; \
	fi; \
	rm -rf "$$kurulu"; \
	ditto "$(PAKET)" "$$kurulu"; \
	echo "Kuruldu: $$kurulu"; \
	: "Kapanan kopyayı macOS bir an daha çalışıyor sayabilir; open o sırada -600 ile döner."; \
	if [ "$$AC" != 0 ]; then \
		deneme=0; \
		until open "$$kurulu"; do \
			deneme=$$((deneme + 1)); \
			if [ "$$deneme" -ge 20 ]; then echo "Yaver açılamadı, elle aç: $$kurulu" >&2; exit 1; fi; \
			sleep 0.5; \
		done; \
	fi

temizle:
	rm -rf $(CIKTI) YaverMac/.build yaver-servis/yaver-servis
