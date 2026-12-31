package ajan

import "testing"

func TestKomuttanAjan(t *testing.T) {
	t.Parallel()
	ornekler := []struct {
		komut    []string
		beklenen string
	}{
		{[]string{"claude"}, "claude"},
		{[]string{"/opt/bin/codex", "--full-auto"}, "codex"},
		{[]string{"node", "/opt/homebrew/bin/gemini"}, "gemini"},
		{[]string{"/opt/bin/agy", "-p", "claude"}, "antigravity"},
		{[]string{"cursor-agent"}, "cursor"},
		{[]string{"-zsh"}, ""},
		{[]string{"-zsh", "claude"}, "claude"},
		{[]string{"vim", "claude"}, ""},
		{[]string{"grep", "-r", "claude"}, ""},
		{[]string{"node", "sunucu.js", "claude"}, ""},
	}
	for _, o := range ornekler {
		if ad := Tani(KomutAdi(o.komut)); ad != o.beklenen {
			t.Errorf("%v: %q, beklenen %q", o.komut, ad, o.beklenen)
		}
	}
}

func TestKomutAdi(t *testing.T) {
	t.Parallel()
	for _, o := range []struct {
		komut    []string
		beklenen string
	}{
		{nil, ""}, {[]string{"-zsh"}, "zsh"}, {[]string{"/usr/bin/vim", "gizli.txt"}, "vim"},
		{[]string{"python3", "/ornek/sunucu.py", "--parola=x"}, "sunucu.py"}, {[]string{"python3", "-m", "http.server"}, "python3"},
	} {
		if ad := KomutAdi(o.komut); ad != o.beklenen {
			t.Errorf("%v: %q, beklenen %q", o.komut, ad, o.beklenen)
		}
	}
}
