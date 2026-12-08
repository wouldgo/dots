package render

import "testing"

// testFont must be installed where the tests run; it is the -font default.
const testFont = "JetBrainsMono Nerd Font Mono"

func TestAnUninstalledFamilyPanicsInsteadOfFallingBack(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic: fontconfig's fallback was accepted")
		}
	}()
	LoadFont("No Such Family glyphlock")
}

func TestMaskOfAMissingRuneIsTheFallback(t *testing.T) {
	g := NewGlyphs(LoadFont(testFont), 16)
	// U+10FFFD is a private-use code point no font maps
	if g.Mask(0x10fffd) != g.Mask(g.fallback) {
		t.Fatal("a missing rune did not draw as the fallback")
	}
}
