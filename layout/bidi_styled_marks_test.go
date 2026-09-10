// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0
package layout

import (
	"regexp"
	"testing"
	"unicode"
)

func assertBidiMarkStyleTargets(t *testing.T, words []Word) {
	t.Helper()
	for _, word := range words {
		for i := range word.arabicMarkStyles {
			if i < 0 || i >= len(word.GIDRunes) || !(unicode.Is(unicode.Mn, word.GIDRunes[i]) || unicode.Is(unicode.Me, word.GIDRunes[i])) {
				t.Fatalf("style index %d targets a non-mark in %q / %q", i, word.Text, string(word.GIDRunes))
			}
		}
	}
}

func TestBidiSplitDoesNotLeakMarkStyleToDigits(t *testing.T) {
	base, mark := splitMarkFonts()
	face := base.Face().(*mockGPOSFace)
	face.cmap['۱'], face.cmap['۲'] = 201, 202
	face.advance[201], face.advance[202] = 500, 500
	p := NewStyledParagraph(TextRun{Text: "۱۲ل", Embedded: base, FontSize: 10}, TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)})
	measured, _ := p.measureWords(200)
	visual, _ := resolveLineBidi(measured, DirectionRTL)
	assertBidiMarkStyleTargets(t, visual)
	marks, digits := 0, 0
	for _, w := range visual {
		if w.Text == "۱۲" {
			digits++
			if len(w.arabicMarkStyles) != 0 || len(w.arabicSourceMarkStyles) != 0 {
				t.Fatal("numeric subword inherited a styled mark")
			}
		}
		for _, style := range w.arabicMarkStyles {
			marks++
			if style.Embedded != mark || style.Color != RGB(1, 0, 0) {
				t.Fatal("mark lost its font/color")
			}
		}
	}
	if digits != 1 || marks != 1 {
		t.Fatalf("expected one numeric subword and one styled mark, got %d/%d", digits, marks)
	}
}

func TestLRORepeatedMarksPreserveLogicalStyleIdentity(t *testing.T) {
	base, mark := splitMarkFonts()
	p := NewStyledParagraph(TextRun{Text: "\u202dلَل", Embedded: base, FontSize: 10}, TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)}, TextRun{Text: "\u202c", Embedded: base, FontSize: 10})
	measured, _ := p.measureWords(200)
	visual, _ := resolveLineBidi(measured, DirectionRTL)
	assertBidiMarkStyleTargets(t, visual)
	styled := 0
	for _, w := range visual {
		if len(w.arabicMarkStyles) == 0 {
			continue
		}
		styled++
		if len(w.GIDRunes) != 4 || w.arabicMarkStyles[3].Embedded != mark {
			t.Fatalf("final logical fatha must be styled at glyph3 under LRO: %q %#v", string(w.GIDRunes), w.arabicMarkStyles)
		}
		if _, ok := w.arabicMarkStyles[1]; ok {
			t.Fatal("style moved to the earlier identical fatha")
		}
		stream := capturedWordStream(registerArabicMarkFonts(&PageResult{}, w))
		glyphs := regexp.MustCompile(`<([0-9A-F]+)> Tj`).FindAllStringSubmatch(string(stream), -1)
		if len(glyphs) != 4 || glyphs[3][1] != "00A0" {
			t.Fatalf("actual PDF must paint styled mark fourth: %s", stream)
		}
	}
	if styled != 1 {
		t.Fatalf("expected exactly one styled cluster word, got %d", styled)
	}
}

func TestLROStyledMarksSurviveContinuation(t *testing.T) {
	for _, viaPlan := range []bool{false, true} {
		t.Run(map[bool]string{false: "SplitAfterLine", true: "PlanLayout"}[viaPlan], func(t *testing.T) {
			base, mark := splitMarkFonts()
			p := NewStyledParagraph(TextRun{Text: "ل", Embedded: base, FontSize: 10}, TextRun{IsLineBreak: true},
				TextRun{Text: "\u202dلَل", Embedded: base, FontSize: 10}, TextRun{Text: "َ", Embedded: mark, FontSize: 10, Color: RGB(1, 0, 0)}, TextRun{Text: "\u202c", Embedded: base, FontSize: 10})
			var tail *Paragraph
			if viaPlan {
				plan := p.PlanLayout(LayoutArea{Width: 200, Height: 12})
				tail, _ = plan.Overflow.(*Paragraph)
			} else {
				_, tail = p.SplitAfterLine(1, 200)
			}
			if tail == nil {
				t.Fatal("fixture must produce continuation")
			}
			measured, _ := tail.measureWords(200)
			visual, _ := resolveLineBidi(measured, DirectionRTL)
			assertBidiMarkStyleTargets(t, visual)
			count := 0
			for _, word := range visual {
				if len(word.arabicMarkStyles) > 0 {
					count++
					if word.arabicMarkStyles[3].Embedded != mark || word.arabicMarkStyles[3].Color != RGB(1, 0, 0) {
						t.Fatalf("continuation lost source identity: %q %#v", word.OriginalText, word.arabicMarkStyles)
					}
				}
			}
			if count != 1 {
				t.Fatalf("continuation must retain one styled mark, got %d", count)
			}

		})
	}
}
