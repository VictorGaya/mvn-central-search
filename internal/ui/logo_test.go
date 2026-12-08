package ui

import (
	"strings"
	"testing"
)

func TestLogoMAndNGlyphsDiffer(t *testing.T) {
	if strings.Join(logoGlyphs['M'], "\n") == strings.Join(logoGlyphs['N'], "\n") {
		t.Fatal("M and N glyphs are identical")
	}
}

func TestLogoGlyphsHaveConsistentWidth(t *testing.T) {
	for char, glyph := range logoGlyphs {
		width := len([]rune(glyph[0]))
		for row, line := range glyph {
			if got := len([]rune(line)); got != width {
				t.Fatalf("%q row %d width = %d, want %d", char, row, got, width)
			}
		}
	}
}

func TestLogoWordsHaveGlyphs(t *testing.T) {
	for _, word := range logoWords {
		for _, char := range word {
			if _, ok := logoGlyphs[char]; !ok {
				t.Errorf("logo word %q uses %q without a glyph", word, char)
			}
		}
	}
}
