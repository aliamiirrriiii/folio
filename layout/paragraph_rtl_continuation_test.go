// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func TestRTLLastLineJustifyWithoutGapUsesStartEdge(t *testing.T) {
	for _, dir := range []Direction{DirectionRTL, DirectionLTR} {
		p := NewParagraph("PDF", font.Helvetica, 12).
			SetDirection(dir).SetAlign(AlignJustify).SetTextAlignLast(AlignJustify)
		plan := p.PlanLayout(LayoutArea{Width: 300, Height: 1000})
		if len(plan.Blocks) != 1 {
			t.Fatalf("want one block, got %d", len(plan.Blocks))
		}
		b := plan.Blocks[0]
		wantX := 0.0
		if dir == DirectionRTL {
			wantX = 300 - b.Width
		}
		if !approxEqual(b.X, wantX, .01) {
			t.Fatalf("direction %v: gapless justified last line x=%v, want start x=%v", dir, b.X, wantX)
		}
	}
}

func TestCloneWordsPreservesSpacesAcrossStyleAndFontBoundaries(t *testing.T) {
	for _, space := range []float64{0, 3} {
		p := NewParagraph("", font.Helvetica, 12)
		words := []Word{
			{Text: "سلام", OriginalText: "سلام", Font: font.Helvetica, FontSize: 12, SpaceAfter: space},
			{Text: "دنیا", OriginalText: "دنیا", Font: font.HelveticaBold, FontSize: 12, SpaceAfter: space},
			{Text: "پایان", OriginalText: "پایان", Font: font.Helvetica, FontSize: 10},
		}
		clone := p.cloneWithWords(words)
		var text strings.Builder
		for _, run := range clone.runs {
			text.WriteString(run.Text)
		}
		separator := ""
		if space > 0 {
			separator = " "
		}
		want := strings.Join([]string{"سلام", "دنیا", "پایان"}, separator)
		if text.String() != want {
			t.Fatalf("space %v: continuation text %q, want %q", space, text.String(), want)
		}
	}
}
