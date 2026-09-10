package layout

import (
	"reflect"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func arabicInlineFace() *font.EmbeddedFont {
	return font.NewEmbeddedFont(&mockGPOSFace{
		upem:    1000,
		cmap:    map[rune]uint16{'ب': 1, '\uFE8F': 2, '\uFE90': 3, '\uFE91': 4, '\uFE92': 5, ' ': 6, '\u200C': 7},
		advance: map[uint16]int{1: 600, 2: 600, 3: 650, 4: 450, 5: 500, 6: 250},
	})
}

func TestArabicInlineStylesRetainJoiningAndRunProperties(t *testing.T) {
	regular, bold := arabicInlineFace(), arabicInlineFace()
	runs := []TextRun{
		{Text: "ب", Embedded: regular, FontSize: 10, Color: RGB(1, 0, 0)},
		{Text: "ب", Embedded: bold, FontSize: 10, LinkURI: "https://example.com"},
		{Text: "ب", Embedded: regular, FontSize: 10},
	}
	words, _ := NewStyledParagraph(runs...).measureWords(500)
	if len(words) != 3 {
		t.Fatalf("styled fragments: %d", len(words))
	}
	for i, want := range []uint16{4, 5, 3} {
		if !reflect.DeepEqual(words[i].GIDs, []uint16{want}) {
			t.Errorf("fragment %d glyphs %v, want [%d]", i, words[i].GIDs, want)
		}
		if words[i].OriginalText != "ب" || string(words[i].GIDRunes) != "ب" {
			t.Errorf("temporary context leaked into extraction: %+v", words[i])
		}
		if words[i].Embedded != runs[i].Embedded || words[i].Color != runs[i].Color || words[i].LinkURI != runs[i].LinkURI {
			t.Errorf("fragment %d lost run properties", i)
		}
		wantWidth := runs[i].Embedded.MeasureGIDs([]uint16{want}, 10)
		if words[i].Width != wantWidth {
			t.Errorf("fragment %d width %v, want shaped width %v", i, words[i].Width, wantWidth)
		}
	}
}

func TestArabicInlineJoiningStopsAtWhitespaceZWNJAndBreak(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []TextRun
	}{
		{"space", []TextRun{{Text: "ب "}, {Text: "ب"}}},
		{"ZWNJ", []TextRun{{Text: "ب\u200C"}, {Text: "ب"}}},
		{"line break", []TextRun{{Text: "ب"}, {IsLineBreak: true}, {Text: "ب"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.runs {
				tc.runs[i].Embedded = arabicInlineFace()
				tc.runs[i].FontSize = 10
			}
			words, _ := NewStyledParagraph(tc.runs...).measureWords(500)
			for _, word := range words {
				if len(word.GIDs) > 0 && !reflect.DeepEqual(word.GIDs, []uint16{2}) {
					t.Errorf("boundary must stop joining: %v", word.GIDs)
				}
			}
		})
	}
}
