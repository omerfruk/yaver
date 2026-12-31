package ajan

import (
	"path/filepath"
	"slices"
	"strings"
)

// taninanlar, bir terminalde çalıştığı görülünce ajan sayılan komutlardır. Karşılarında Orca'nın aynı
// programa verdiği ad durur: program her yerde aynı simgeyle görünsün.
var taninanlar = map[string]string{
	"claude": "claude", "codex": "codex", "gemini": "gemini", "agy": "antigravity", "opencode": "opencode",
	"aider": "aider", "cursor-agent": "cursor", "copilot": "copilot", "amp": "amp", "kimi": "kimi",
}

// yorumlayicilar: ajanların bir bölümü bunlarla çalışır, adı ikinci sözcüktedir.
var yorumlayicilar = []string{"node", "bun", "deno", "python", "python3", "sh", "bash", "zsh"}

// KomutAdi, komut satırının çalıştırdığı programın adıdır; yorumlayıcıda betiğin adı. Geri kalan
// argümanlar (istemin kendisi ya da parola olabilir) okunmaz ve saklanmaz.
func KomutAdi(komut []string) string {
	if len(komut) == 0 {
		return ""
	}
	ad := strings.TrimPrefix(filepath.Base(komut[0]), "-")
	if len(komut) > 1 && slices.Contains(yorumlayicilar, ad) && !strings.HasPrefix(komut[1], "-") {
		return filepath.Base(komut[1])
	}
	return ad
}

// Tani, programın bir kod ajanı olup olmadığını söyler; değilse boştur.
func Tani(program string) string { return taninanlar[program] }
