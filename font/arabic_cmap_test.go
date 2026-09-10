package font

import (
	"strings"
	"testing"
)

func TestArabicCMapUsesLogicalUnicodeForLigatures(t *testing.T) {
	ef := NewEmbeddedFont(nil)
	ef.usedGlyphs = map[uint16]rune{
		1: '\uFEFB', // lam-alef isolated
		2: '\uFEFC', // lam-alef final
		3: '\uFEF7', // lam-alef with hamza above
		4: '\uFB8E', // keheh isolated
		5: '\uFE91', // beh initial
		6: 'ب',
		7: '𝑨', // unrelated compatibility character remains unchanged
	}
	cmap := ef.buildToUnicodeCMap()
	for _, want := range []string{
		"<0001> <06440627>", "<0002> <06440627>",
		"<0003> <06440623>", "<0004> <06A9>",
		"<0005> <0628>", "<0006> <0628>",
		"<0007> <D835DC68>",
	} {
		if !strings.Contains(cmap, want) {
			t.Errorf("missing %s in CMap:\n%s", want, cmap)
		}
	}
	if strings.Contains(cmap, "<FEFB>") || strings.Contains(cmap, "<FEFC>") {
		t.Fatal("lam-alef must be searchable as base Unicode letters")
	}
}
