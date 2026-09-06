// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
)

var reTextMove = regexp.MustCompile(`(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)\s+Td`)

// wordStartsOf draws the words as one justified line and reads back
// where each one was painted.
func wordStartsOf(t *testing.T, words []Word, maxWidth float64) []float64 {
	t.Helper()
	stream := content.NewStream()
	ctx := DrawContext{Stream: stream, Page: &PageResult{}}
	drawTextLine(ctx, words, 0, 50, maxWidth, AlignJustify, false)
	var xs []float64
	for _, m := range reTextMove.FindAllStringSubmatch(string(stream.Bytes()), -1) {
		x, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatalf("could not parse %q: %v", m[1], err)
		}
		xs = append(xs, x)
	}
	if len(xs) != len(words) {
		t.Fatalf("expected %d text positions, got %d in stream:\n%s", len(words), len(xs), stream.Bytes())
	}
	return xs
}

// A word cut off from its neighbour at SpaceAfter 0 — punctuation peeled
// off a Latin word, or the two halves of a mixed-script word — is not a
// gap. Sharing the slack out over it too opened "(Know-How)،" up while
// the real spaces around it barely moved.
func TestJustifyStretchesOnlyRealGaps(t *testing.T) {
	words := []Word{
		{Text: "aaa", Font: font.Helvetica, FontSize: 12, Width: 20, SpaceAfter: 4},
		{Text: "bbb", Font: font.Helvetica, FontSize: 12, Width: 20, SpaceAfter: 0},
		{Text: ",", Font: font.Helvetica, FontSize: 12, Width: 4, SpaceAfter: 4},
		{Text: "ccc", Font: font.Helvetica, FontSize: 12, Width: 20},
	}
	xs := wordStartsOf(t, words, 100)

	if got := xs[2] - (xs[1] + words[1].Width); got != 0 {
		t.Errorf("the zero-width gap opened to %v", got)
	}
	// 100 - 64 of words - 8 of natural spaces = 28 of slack over two gaps.
	wantGap := 4.0 + 14.0
	for _, i := range []int{0, 2} {
		if got := xs[i+1] - (xs[i] + words[i].Width); got != wantGap {
			t.Errorf("gap after word %d = %v, want %v", i, got, wantGap)
		}
	}
	if end := xs[3] + words[3].Width; end != 100 {
		t.Errorf("line ends at %v, want the full 100", end)
	}
}

// With no gap to stretch the line is painted at its natural width
// rather than divided by zero.
func TestJustifyWithoutGapsLeavesTheLineAlone(t *testing.T) {
	words := []Word{
		{Text: "aaa", Font: font.Helvetica, FontSize: 12, Width: 20, SpaceAfter: 0},
		{Text: "bbb", Font: font.Helvetica, FontSize: 12, Width: 20},
	}
	xs := wordStartsOf(t, words, 100)
	if xs[1] != 20 {
		t.Errorf("second word painted at %v, want 20", xs[1])
	}
}

// A word the shaper took is painted from its GIDs, so a tatweel written
// into Text never reaches the page: the Width grew, the glyphs did not,
// and every justified Farsi line carried blank gaps after its words.
func TestKashidaLeavesShapedWordsAlone(t *testing.T) {
	ef := newMockArabicEmbedded()
	shaped := Word{Text: ShapeArabic("سلام"), Embedded: ef, FontSize: 12, SpaceAfter: 6}
	shaped.Width = ef.MeasureString(shaped.Text, 12)
	shaped.GIDs = []uint16{1, 2, 3, 4}
	visual := Word{Text: reverseVisual(ShapeArabic("سلام")), Embedded: ef, FontSize: 12, VisualOrder: true}
	visual.Width = ef.MeasureString(visual.Text, 12)
	words := []Word{shaped, visual}

	if consumed := applyKashidaJustification(words, 200); consumed != 0 {
		t.Errorf("consumed %v of slack on words that cannot show it", consumed)
	}
	for i, w := range words {
		if w.Text != [2]string{shaped.Text, visual.Text}[i] || w.Width != [2]float64{shaped.Width, visual.Width}[i] {
			t.Errorf("word %d was edited: %q width %v", i, w.Text, w.Width)
		}
	}
}
