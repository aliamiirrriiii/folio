package layout

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func rtlMarginFace() *font.EmbeddedFont {
	return font.NewEmbeddedFont(&mockGPOSFace{
		upem: 1000,
		cmap: map[rune]uint16{
			'ب': 1, '\uFE8F': 2, '\uFE90': 3, '\uFE91': 4, '\uFE92': 5,
			'پ': 11, '\uFB56': 12, '\uFB57': 13, '\uFB58': 14, '\uFB59': 15,
			'۱': 21, '۲': 22, ' ': 23,
		},
		advance: map[uint16]int{
			1: 500, 2: 500, 3: 500, 4: 500, 5: 500,
			11: 500, 12: 500, 13: 500, 14: 500, 15: 500,
			21: 500, 22: 500, 23: 250,
		},
	})
}

func TestRTLMarginBoxesShapeLettersAndReorderWords(t *testing.T) {
	stream := renderEmbeddedMarginBox(t, "بب پپ", rtlMarginFace())
	// Reading order is beh-beh then peh-peh. PDF paint order starts
	// at the left with the second word, using final then initial GIDs.
	first := strings.Index(stream, "<000D000E> Tj")
	second := strings.Index(stream, "<00030004> Tj")
	if first < 0 || second <= first {
		t.Fatalf("margin text did not shape and reorder Arabic words:\n%s", stream)
	}
	if strings.Contains(stream, "<00010001") || strings.Contains(stream, "<000B000B") {
		t.Fatalf("margin text still uses isolated cmap letters:\n%s", stream)
	}
}

func TestRTLMarginBoxesKeepPersianDigitsInReadingOrder(t *testing.T) {
	stream := renderEmbeddedMarginBox(t, "بب ۱۲", rtlMarginFace())
	digits := strings.Index(stream, "<00150016> Tj")
	letters := strings.Index(stream, "<00030004> Tj")
	if digits < 0 || letters <= digits || strings.Contains(stream, "<00160015> Tj") {
		t.Fatalf("margin bidi must put intact digit sequence to the left of Persian:\n%s", stream)
	}
}

func TestRTLFirstPageMarginBoxesUseTheArabicShaper(t *testing.T) {
	r := NewRenderer(612, 792, Margins{Top: 72, Right: 72, Bottom: 72, Left: 72})
	r.Add(NewParagraph("Body", font.Helvetica, 12))
	r.SetMarginBoxes(map[string]MarginBox{
		"top-right": {Content: "بب", FontSize: 9, Embedded: rtlMarginFace()},
	})
	r.SetFirstMarginBoxes(map[string]MarginBox{
		"top-right": {Content: "پپ", FontSize: 9, Embedded: rtlMarginFace()},
	})
	pages := r.Render()
	if len(pages) != 1 {
		t.Fatalf("pages: %d", len(pages))
	}
	stream := string(pages[0].Stream.Bytes())
	if !strings.Contains(stream, "<000D000E> Tj") || strings.Contains(stream, "<00030004> Tj") {
		t.Fatalf("first-page override must retain Arabic shaping:\n%s", stream)
	}
}
