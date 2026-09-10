// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
)

func TestExplicitLTRPersianKeepsLatinAtRight(t *testing.T) {
	visual, dir := resolveLineBidi(wordsOf("متن فارسی ABC"), DirectionLTR)
	if dir != DirectionLTR {
		t.Fatalf("direction = %v", dir)
	}
	page := string(pageOrderOf(visual))
	if !strings.HasSuffix(page, "ABC") {
		t.Fatalf("LTR page = %q; Latin must remain at right", page)
	}
	for _, w := range visual {
		if strings.ContainsRune(w.Text, '\u200e') {
			t.Fatal("synthetic LRM reached paint words")
		}
	}
}

func drawPlanTextStarts(t *testing.T, block PlacedBlock) []float64 {
	t.Helper()
	stream := content.NewStream()
	block.Draw(DrawContext{Stream: stream, Page: &PageResult{}}, block.X, 200)
	var xs []float64
	for _, m := range reTextMove.FindAllStringSubmatch(string(stream.Bytes()), -1) {
		x, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatal(err)
		}
		xs = append(xs, x)
	}
	return xs
}

func TestRTLExplicitLastLineJustifyActuallyStretches(t *testing.T) {
	p := NewParagraph("one two", font.Helvetica, 12)
	p.SetDirection(DirectionRTL)
	p.SetAlign(AlignJustify)
	p.SetTextAlignLast(AlignJustify)
	plan := p.PlanLayout(LayoutArea{Width: 200, Height: 500})
	xs := drawPlanTextStarts(t, plan.Blocks[0])
	if len(xs) != 2 {
		t.Fatalf("positions %v", xs)
	}
	end := xs[1] + font.Helvetica.MeasureString("two", 12)
	if math.Abs(end-200) > 0.01 {
		t.Fatalf("justified last line ends at %v", end)
	}
}

func TestRTLPageFragmentStillJustifies(t *testing.T) {
	p := NewParagraph("one two three four five six seven eight nine ten", font.Helvetica, 12)
	p.SetDirection(DirectionRTL)
	p.SetAlign(AlignJustify)
	p.SetTextAlignLast(AlignCenter)
	full := p.PlanLayout(LayoutArea{Width: 120, Height: 500})
	partial := p.PlanLayout(LayoutArea{Width: 120, Height: 1})
	if partial.Status != LayoutPartial {
		t.Fatal("fixture must span pages")
	}
	want := drawPlanTextStarts(t, full.Blocks[0])
	got := drawPlanTextStarts(t, partial.Blocks[0])
	if len(got) != len(want) {
		t.Fatalf("positions %v vs %v", got, want)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 0.01 {
			t.Fatalf("page fragment changed text positions: %v vs %v", got, want)
		}
	}
}

func TestRTLOverflowPreservesLogicalWords(t *testing.T) {
	p := NewParagraph("אחד שני שלוש ארבע חמש שש שבע שמונה תשע עשר", font.Helvetica, 12)
	p.SetDirection(DirectionRTL)
	measured, _ := p.measureWords(100)
	logical := p.wrapWords(measured, 100)
	plan := p.PlanLayout(LayoutArea{Width: 100, Height: 1})
	if plan.Status != LayoutPartial || len(logical) < 2 {
		t.Fatal("fixture must span pages")
	}
	overflow := plan.Overflow.(*Paragraph)
	var expected []Word
	for _, line := range logical[1:] {
		expected = append(expected, line...)
	}
	want := p.cloneWithWords(expected)
	if len(overflow.runs) != len(want.runs) {
		t.Fatalf("runs differ")
	}
	for i := range want.runs {
		if overflow.runs[i].Text != want.runs[i].Text {
			t.Fatalf("overflow logical text = %q, want %q", overflow.runs[i].Text, want.runs[i].Text)
		}
	}
}

func TestCloneWithWordsKeepsEveryOriginalText(t *testing.T) {
	p := NewParagraph("", font.Helvetica, 12)
	clone := p.cloneWithWords([]Word{
		{Text: "visual1", OriginalText: "logical1", SpaceAfter: 4},
		{Text: "visual2", OriginalText: "logical2", SpaceAfter: 4},
		{Text: "visual3", OriginalText: "logical3", LineBreak: true},
	})
	if clone.runs[0].Text != "logical1 logical2\nlogical3" {
		t.Fatalf("cloned %q", clone.runs[0].Text)
	}
}
