// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0
package layout

import (
	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
	"strings"
	"testing"
)

func bidiVisibleText(words []Word) string {
	var parts []string
	for _, w := range words {
		if w.Text != "" {
			parts = append(parts, w.Text)
		}
	}
	return strings.Join(parts, " ")
}

func TestParagraphBidiRetainsOverrideAcrossLines(t *testing.T) {
	logical := [][]Word{
		{{Text: "\u202eABC", SpaceAfter: 3}},
		{{Text: "DEF", SpaceAfter: 3}},
		{{Text: "GHI\u202c"}},
	}
	visual, dir := resolveParagraphBidi(logical, DirectionLTR)
	if dir != DirectionLTR {
		t.Fatal("explicit paragraph direction changed")
	}
	for i, want := range []string{"CBA", "FED", "IHG"} {
		if got := bidiVisibleText(visual[i]); got != want {
			t.Errorf("line%d got %q want %q", i, got, want)
		}
	}
}

func TestParagraphBidiResolvesAutoFromWholeParagraph(t *testing.T) {
	logical := [][]Word{{{Text: "فارسی", SpaceAfter: 3}}, {{Text: "ABC"}}}
	visual, dir := resolveParagraphBidi(logical, DirectionAuto)
	if dir != DirectionRTL {
		t.Fatal("later Latin line changed paragraph direction")
	}
	if got := bidiVisibleText(visual[1]); got != "ABC" {
		t.Fatalf("Latin island reversed: %q", got)
	}
}

func TestParagraphBidiKeepsEmptyLinesAndZeroGapFragments(t *testing.T) {
	logical := [][]Word{{{Text: "\u202e12"}}, nil, {{Text: "34\u202c"}}}
	visual, _ := resolveParagraphBidi(logical, DirectionLTR)
	if len(visual) != 3 || len(visual[1]) != 0 {
		t.Fatalf("empty line lost: %#v", visual)
	}
	if got := bidiVisibleText(visual[0]); got != "21" {
		t.Fatalf("first numeric fragment %q", got)
	}
	if got := bidiVisibleText(visual[2]); got != "43" {
		t.Fatalf("override lost at numeric wrap: %q", got)
	}
}

func TestParagraphBidiPreservesIsolateAcrossLines(t *testing.T) {
	// The RLI's RTL scope remains open after wrapping. Latin words resolve
	// as independent LTR islands in the original RTL sentence.
	logical := [][]Word{
		{{Text: "start", SpaceAfter: 3}, {Text: "\u2067سلام", SpaceAfter: 3}},
		{{Text: "ABC", SpaceAfter: 3}, {Text: "فارسی", SpaceAfter: 3}, {Text: "DEF\u2069"}},
	}
	visual, _ := resolveParagraphBidi(logical, DirectionLTR)
	if got := bidiVisibleText(visual[1]); got != "DEF یسراف ABC" {
		t.Fatalf("isolate lost on next line: %q", got)
	}
}

func TestBidiOverrideSurvivesRepeatedPageContinuation(t *testing.T) {
	p := NewParagraph("\u202eABC\nDEF\nGHI\u202c", font.Helvetica, 12).SetDirection(DirectionLTR)
	for page, want := range []string{"CBA", "FED", "IHG"} {
		plan := p.PlanLayout(LayoutArea{Width: 200, Height: 15})
		stream := content.NewStream()
		for _, block := range plan.Blocks {
			block.Draw(DrawContext{Stream: stream, Page: &PageResult{}}, block.X, 100)
		}
		if !strings.Contains(string(stream.Bytes()), "("+want+")") {
			t.Fatalf("page%d lost override: %s", page+1, stream.Bytes())
		}
		if page < 2 {
			var ok bool
			p, ok = plan.Overflow.(*Paragraph)
			if !ok {
				t.Fatal("missing page continuation")
			}
		}
	}
}

func TestSplitAfterLineRetainsFullBracketAndIsolateContext(t *testing.T) {
	p := NewParagraph("English \u2067فارسی (\nABC 123\nفارسی)\u2069 end", font.Helvetica, 12).SetDirection(DirectionLTR)
	all := p.Layout(500)
	if len(all) != 3 {
		t.Fatalf("want3lines got%d", len(all))
	}
	head, tail := p.SplitAfterLine(1, 500)
	middle, last := tail.SplitAfterLine(1, 500)
	for i, part := range []*Paragraph{head, middle, last} {
		lines := part.Layout(500)
		if len(lines) != 1 {
			t.Fatalf("fragment%d has%d lines", i, len(lines))
		}
		got, want := string(pageOrderOf(lines[0].Words)), string(pageOrderOf(all[i].Words))
		if got != want {
			t.Fatalf("fragment%d lost surrounding bracket/isolate context: %q want %q", i, got, want)
		}
	}
}

func TestListBidiOverrideSurvivesPageContinuation(t *testing.T) {
	list := NewList(font.Helvetica, 12).SetDirection(DirectionLTR)
	list.AddItem("\u202eABC\nDEF\nGHI\u202c")
	for page, want := range []string{"CBA", "FED", "IHG"} {
		plan := list.PlanLayout(LayoutArea{Width: 200, Height: 15})
		found := false
		for _, line := range drawnLines(t, plan) {
			for _, painted := range line {
				if painted.text == want {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("list page%d lost override %q", page+1, want)
		}
		if page < 2 {
			var ok bool
			list, ok = plan.Overflow.(*List)
			if !ok {
				t.Fatal("missing list continuation")
			}
		}
	}
}
