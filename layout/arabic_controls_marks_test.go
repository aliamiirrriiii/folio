// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/core"
	"github.com/carlos7ags/folio/font"
)

func TestArabicJoiningControlsWithoutFontGlyphs(t *testing.T) {
	face := &mockGPOSFace{upem: 1000, cmap: map[rune]uint16{
		'ب': 1, '\uFE8F': 2, '\uFE90': 3, '\uFE91': 4, '\uFE92': 5,
		'\u08F0': 6,
		'ء':      7,
	}}
	ef := font.NewEmbeddedFont(face)
	for _, tc := range []struct {
		text string
		want []uint16
	}{
		{"بب", []uint16{3, 4}},
		{"ب\u200Dب", []uint16{3, 4}},
		{"ب\u200Cب", []uint16{2, 2}},
		{"\u200Dب", []uint16{3}},
		{"ب\u200D", []uint16{4}},
		{"ب\u200Eب", []uint16{3, 4}},
		{"ب\u200Fب", []uint16{3, 4}},
		{"ب\u061Cب", []uint16{3, 4}},
		{"ب\uFEFFب", []uint16{3, 4}},
		{"ب\u08F0ب", []uint16{3, 4, 6}},
		{"بءب", []uint16{2, 7, 2}},
	} {
		gids, src, ok := ShapeArabicWithEmbedded(tc.text, ef)
		if !ok || !reflect.DeepEqual(gids, tc.want) {
			t.Errorf("%q: shaped %v, ok=%v; want %v", tc.text, gids, ok, tc.want)
		}
		for _, r := range src {
			if isArabicFormatControl(r) {
				t.Errorf("%q: format control leaked into visible glyph mapping", tc.text)
			}
		}
	}
}

func TestLamAlefRetainsInterveningMarks(t *testing.T) {
	for _, text := range []string{"لَا", "بلَّا", "لِأ", "لُآ"} {
		got := applyLamAlef([]rune(text))
		for _, mark := range []rune{'َ', 'ِ', 'ُ', 'ّ'} {
			if strings.Count(string(got), string(mark)) != strings.Count(text, string(mark)) {
				t.Errorf("%q lost a mark in %q", text, string(got))
			}
		}
	}
}

// Interpret Td against the line matrix, independently of Tj advances.
// Assertions on operator substrings alone missed the original drift bug.
func arabicGlyphOrigins(t *testing.T, b []byte) [][2]float64 {
	t.Helper()
	var x, y float64
	var positions [][2]float64
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasSuffix(line, " Td") {
			var dx, dy float64
			if _, err := fmt.Sscanf(line, "%f %f Td", &dx, &dy); err != nil {
				t.Fatal(err)
			}
			x, y = x+dx, y+dy
		}
		if strings.HasSuffix(line, " Tj") {
			positions = append(positions, [2]float64{x, y})
		}
	}
	if math.Abs(x) > 1e-6 || math.Abs(y) > 1e-6 {
		t.Errorf("word leaves line origin at (%v,%v), want (0,0)", x, y)
	}
	return positions
}

func TestArabicGIDMarksUseContextualBaseAndLineOrigin(t *testing.T) {
	face := newLamFathaFace()
	// The contextual glyph has a different anchor from isolated lam.
	face.advance[51] = 700
	face.gpos.Bases[font.GPOSMark][51] = font.BaseRecord{Anchors: []font.Anchor{{X: 600, Y: 900}}}
	word := Word{Embedded: font.NewEmbeddedFont(face), FontSize: 10,
		GIDs: []uint16{51, 60, 51, 60}, GIDRunes: []rune("لَلَ"), OriginalText: "لَلَ"}
	got := arabicGlyphOrigins(t, capturedWordStream(word))
	want := [][2]float64{{0, 0}, {4, 6}, {7, 0}, {11, 6}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("origins %v, want %v", got, want)
	}
}

func TestArabicGIDStackedMarksAndLetterSpacing(t *testing.T) {
	face := newLamFathaFace()
	shadda := addStackedShadda(face)
	word := Word{Embedded: font.NewEmbeddedFont(face), FontSize: 10, LetterSpacing: 1,
		GIDs: []uint16{50, 60, shadda, 50}, GIDRunes: []rune("لَّل"), OriginalText: "لَّل"}
	got := arabicGlyphOrigins(t, capturedWordStream(word))
	want := [][2]float64{{0, 0}, {3, 5}, {3.5, 10.5}, {10, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("origins %v, want %v", got, want)
	}
}

func TestArabicGIDsDoNotUseLTRCursivePath(t *testing.T) {
	word := Word{Embedded: font.NewEmbeddedFont(newCursiveFace()), FontSize: 10,
		GIDs: []uint16{1, 2, 3}, GIDRunes: []rune("ببل"), OriginalText: "لبب"}
	if cursivePositioningEligible(word) {
		t.Fatal("Arabic must not enter a cursive path that assumes LTR lookup flags")
	}
	b := string(capturedWordStream(word))
	if strings.Count(b, " Tj") != 1 || !strings.Contains(b, "<000100020003> Tj") {
		t.Fatalf("Arabic natural advances must remain intact: %s", b)
	}
	assertArabicCMap(t, word.Embedded, "<0001> <0628>", "<0002> <0628>", "<0003> <0644>")
}

func assertArabicCMap(t *testing.T, ef *font.EmbeddedFont, mappings ...string) {
	t.Helper()
	var cmap string
	objectNumber := 0
	ef.BuildObjects(func(obj core.PdfObject) *core.PdfIndirectReference {
		objectNumber++
		if stream, ok := obj.(*core.PdfStream); ok && strings.Contains(string(stream.Data), "begincmap") {
			cmap = string(stream.Data)
		}
		return core.NewPdfIndirectReference(objectNumber, 0)
	})
	for _, mapping := range mappings {
		if !strings.Contains(cmap, mapping) {
			t.Errorf("missing Unicode mapping %q in %s", mapping, cmap)
		}
	}
}

func TestArabicMarkedGIDsRetainUnicodeMappings(t *testing.T) {
	word := Word{Embedded: font.NewEmbeddedFont(newLamFathaFace()), FontSize: 10,
		GIDs: []uint16{50, 60}, GIDRunes: []rune("لَ"), OriginalText: "لَ"}
	capturedWordStream(word)
	assertArabicCMap(t, word.Embedded, "<0032> <0644>", "<003C> <064E>")
}
