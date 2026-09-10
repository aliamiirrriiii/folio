package layout

import (
	"reflect"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func splitMarkFonts() (*font.EmbeddedFont, *font.EmbeddedFont) {
	base := font.NewEmbeddedFont(newLamFathaFace())
	markFace := newLamFathaFace()
	// Deliberately different glyph IDs, UPEM and anchors. Looking up
	// this font's mark GID in the base font must not accidentally pass.
	markFace.upem = 2000
	markFace.cmap['َ'] = 160
	markFace.advance[160] = 0
	markFace.gpos.Marks[font.GPOSMark][160] = font.MarkRecord{Class: 0, Anchor: font.Anchor{X: 800, Y: 400}}
	return base, font.NewEmbeddedFont(markFace)
}

func TestArabicSplitMarkMatchesUnsplitGlyphsAndAnchors(t *testing.T) {
	ef := font.NewEmbeddedFont(newLamFathaFace())
	unsplit, _ := NewStyledParagraph(TextRun{Text: "لَ", Embedded: ef, FontSize: 10}).measureWords(100)
	split, _ := NewStyledParagraph(TextRun{Text: "ل", Embedded: ef, FontSize: 10},
		TextRun{Text: "َ", Embedded: ef, FontSize: 10}).measureWords(100)
	if len(split) != 1 || !reflect.DeepEqual(split[0].GIDs, unsplit[0].GIDs) || split[0].OriginalText != unsplit[0].OriginalText {
		t.Fatalf("split cluster differs from unsplit: %+v versus %+v", split, unsplit)
	}
	want := arabicGlyphOrigins(t, capturedWordStream(unsplit[0]))
	got := arabicGlyphOrigins(t, capturedWordStream(registerArabicMarkFonts(&PageResult{}, split[0])))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split positions %v, want %v", got, want)
	}
}

func TestArabicSplitMarkPreservesOwnFontColorAndScale(t *testing.T) {
	base, mark := splitMarkFonts()
	words, _ := NewStyledParagraph(TextRun{Text: "ل", Embedded: base, FontSize: 10},
		TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)}).measureWords(100)
	if len(words) != 1 || words[0].arabicMarkStyles[1].Embedded != mark {
		t.Fatalf("mark font was lost: %+v", words)
	}
	stream := capturedWordStream(registerArabicMarkFonts(&PageResult{}, words[0]))
	positions := arabicGlyphOrigins(t, stream)
	// Base anchor (500,800)/1000*10 minus mark (800,400)/2000*10.
	if !reflect.DeepEqual(positions, [][2]float64{{0, 0}, {1, 6}}) {
		t.Fatalf("cross-font anchors use wrong glyph or scale: %v", positions)
	}
	if !strings.Contains(string(stream), "<00A0> Tj") || !strings.Contains(string(stream), "1 0 0 rg") || !strings.Contains(string(stream), "/F2 10 Tf") {
		t.Fatalf("styled mark did not retain glyph/font/color:\n%s", stream)
	}
}

func TestArabicSplitStackedMarksRetainColor(t *testing.T) {
	face := newLamFathaFace()
	addStackedShadda(face)
	ef := font.NewEmbeddedFont(face)
	words, _ := NewStyledParagraph(TextRun{Text: "ل", Embedded: ef, FontSize: 10},
		TextRun{Text: "َّ", Embedded: ef, FontSize: 10, Color: RGB(1, 0, 0)}).measureWords(100)
	if len(words) != 1 || len(words[0].arabicMarkStyles) != 2 {
		t.Fatalf("stacked marks must stay on base: %+v", words)
	}
	stream := capturedWordStream(registerArabicMarkFonts(&PageResult{}, words[0]))
	got := arabicGlyphOrigins(t, stream)
	want := [][2]float64{{0, 0}, {3, 5}, {3.5, 10.5}}
	if !reflect.DeepEqual(got, want) || strings.Count(string(stream), "1 0 0 rg") != 2 {
		t.Fatalf("stacked marks lost anchors or color: %v\n%s", got, stream)
	}
}

func TestArabicSplitMarksSurviveLineContinuation(t *testing.T) {
	base, mark := splitMarkFonts()
	p := NewStyledParagraph(TextRun{Text: "ل", Embedded: base, FontSize: 10},
		TextRun{IsLineBreak: true}, TextRun{Text: "ل", Embedded: base, FontSize: 10},
		TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)})
	_, tail := p.SplitAfterLine(1, 100)
	if tail == nil {
		t.Fatal("expected a continuation paragraph")
	}
	words, _ := tail.measureWords(100)
	if len(words) != 1 || words[0].OriginalText != "لَ" || words[0].arabicMarkStyles[1].Embedded != mark || words[0].arabicMarkStyles[1].Color != RGB(1, 0, 0) {
		t.Fatalf("page/line continuation lost mark source or style: %+v", words)
	}
	visual, _ := resolveLineBidi(words, DirectionRTL)
	if len(visual) != 1 || len(visual[0].arabicMarkStyles) != 1 {
		t.Fatal("bidi reordering lost mark style")
	}
}

func TestArabicSplitMarksSurviveEmergencyWordBreak(t *testing.T) {
	base, mark := splitMarkFonts()
	words, _ := NewStyledParagraph(TextRun{Text: "للل", Embedded: base, FontSize: 10},
		TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)}).measureWords(100)
	for name, chunks := range map[string][]Word{
		"long word": breakLongWords(words, 8),
		"break all": breakAllWords(words, 8),
	} {
		if len(chunks) < 2 {
			t.Fatalf("%s: expected wrapped word chunks", name)
		}
		last := chunks[len(chunks)-1]
		if last.OriginalText != "لَ" || len(last.GIDRunes) != 2 || last.arabicMarkStyles[1].Embedded != mark {
			t.Errorf("%s: marked cluster split or style lost: %+v", name, last)
		}
	}
}

func TestArabicSplitMarkPreservesBaselineShift(t *testing.T) {
	base, mark := splitMarkFonts()
	words, _ := NewStyledParagraph(TextRun{Text: "ل", Embedded: base, FontSize: 10, BaselineShift: 2}, TextRun{Text: "َ", Embedded: mark, FontSize: 10, BaselineShift: 5}).measureWords(100)
	positions := arabicGlyphOrigins(t, capturedWordStream(registerArabicMarkFonts(&PageResult{}, words[0])))
	if !reflect.DeepEqual(positions, [][2]float64{{0, 0}, {1, 9}}) {
		t.Fatalf("mark baseline shift lost: %v", positions)
	}
}

func TestArabicSplitCanonicalAccentUsesAvailableAnchor(t *testing.T) {
	base := newLamFathaFace()
	mark := newLamFathaFace()
	base.cmap['ٔ'], mark.cmap['ٔ'] = 62, 162
	base.gpos.Marks[font.GPOSMark][62] = font.MarkRecord{Class: 1, Anchor: font.Anchor{X: 200, Y: 300}}
	mark.gpos.Marks[font.GPOSMark][162] = font.MarkRecord{Class: 1, Anchor: font.Anchor{X: 220, Y: 320}}
	base.gpos.Bases[font.GPOSMark][50] = font.BaseRecord{Anchors: []font.Anchor{{X: 500, Y: 800}, {}}, AnchorPresent: []bool{true, false}}
	x, y, ok := arabicCrossFontMarkOffset(base, 50, .01, mark, 162, .01, 'ٔ', false)
	if !ok || x != 2.8 || y != 4.8 {
		t.Fatalf("canonical accent attached to null anchor: %v,%v,%v", x, y, ok)
	}
	// A real origin anchor remains valid; zero coordinates do not mean absent.
	base.gpos.Bases[font.GPOSMark][50] = font.BaseRecord{Anchors: []font.Anchor{{X: 500, Y: 800}, {}}, AnchorPresent: []bool{true, true}}
	x, y, ok = arabicCrossFontMarkOffset(base, 50, .01, mark, 162, .01, 'ٔ', false)
	if !ok || x != -2.2 || y != -3.2 {
		t.Fatalf("real zero anchor ignored: %v,%v,%v", x, y, ok)
	}
}
