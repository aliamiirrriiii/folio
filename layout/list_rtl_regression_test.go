// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"testing"

	"github.com/carlos7ags/folio/font"
)

func TestRTLSubListInheritsDirectionAndIndentsMarker(t *testing.T) {
	for _, kind := range []string{"text", "runs", "element"} {
		t.Run(kind, func(t *testing.T) {
			list := NewList(font.Helvetica, 12).SetDirection(DirectionRTL).SetStyle(ListOrdered)
			var child *List
			switch kind {
			case "text":
				child = list.AddItemWithSubList("parent")
			case "runs":
				child = list.AddItemRunsWithSubList([]TextRun{{Text: "parent", Font: font.Helvetica, FontSize: 12}})
			case "element":
				child = list.AddItemElementWithSubList(NewParagraph("parent", font.Helvetica, 12).SetDirection(DirectionRTL))
			}
			if child.direction != DirectionRTL {
				t.Fatal("nested list lost the parent's RTL direction")
			}
			child.SetStyle(ListOrdered).AddItem("child")
			lines := drawnLines(t, list.PlanLayout(LayoutArea{Width: 300, Height: 1000}))
			var markerX []float64
			for _, line := range lines {
				for _, piece := range line {
					if piece.text == "1." {
						markerX = append(markerX, piece.x)
					}
				}
			}
			if len(markerX) != 2 {
				t.Fatalf("want two markers, got %v", markerX)
			}
			if !approxEqual(markerX[0]-markerX[1], list.effectiveIndent(), .01) {
				t.Errorf("nested marker should move left by one indent: %v", markerX)
			}
		})
	}
}

func TestRTLListReordersEachWrappedLineAndLinks(t *testing.T) {
	list := NewList(font.Helvetica, 12).SetDirection(DirectionRTL)
	// Separate links identify logical words without relying on PDF font
	// encoding. Both complete and wrapped lines must put the first logical
	// Persian word at the right, while preserving each link's painted span.
	list.AddItemRuns([]TextRun{
		{Text: "نخستین ", Font: font.Helvetica, FontSize: 12, LinkURI: "https://example.com/1"},
		{Text: "دومین ", Font: font.Helvetica, FontSize: 12, LinkURI: "https://example.com/2"},
		{Text: "سومین ", Font: font.Helvetica, FontSize: 12, LinkURI: "https://example.com/3"},
		{Text: "چهارمین", Font: font.Helvetica, FontSize: 12, LinkURI: "https://example.com/4"},
	})
	for _, width := range []float64{300, 90} {
		plan := list.PlanLayout(LayoutArea{Width: width, Height: 1000})
		var links []LinkArea
		textLines := 0
		var visit func([]PlacedBlock)
		visit = func(blocks []PlacedBlock) {
			for _, block := range blocks {
				if len(block.Links) > 0 {
					textLines++
				}
				links = append(links, block.Links...)
				for i := 1; i < len(block.Links); i++ {
					if block.Links[i-1].URI < block.Links[i].URI {
						t.Errorf("width %v: logical links were not reordered for RTL: %+v", width, block.Links)
					}
				}
				for _, link := range block.Links {
					if link.X+link.W > width-list.effectiveIndent()+.01 {
						t.Errorf("width %v: RTL link extends into marker gutter: %+v", width, link)
					}
				}
				visit(block.Children)
			}
		}
		visit(plan.Blocks)
		if width == 90 && textLines < 2 {
			t.Fatal("narrow fixture must wrap to exercise line-by-line bidi")
		}
		if len(links) != 4 {
			t.Errorf("width %v: missing or duplicate word links: %+v", width, links)
		}
	}
}

func TestRTLRichListItemLeavesRightMarkerGutter(t *testing.T) {
	list := NewList(font.Helvetica, 12).SetDirection(DirectionRTL).SetStyle(ListOrdered)
	list.AddItemElement(NewParagraph("body", font.Helvetica, 12).SetDirection(DirectionRTL))
	lines := drawnLines(t, list.PlanLayout(LayoutArea{Width: 300, Height: 1000}))
	var markerX, bodyX float64
	for _, line := range lines {
		for _, piece := range line {
			switch piece.text {
			case "1.":
				markerX = piece.x
			case "body":
				bodyX = piece.x
			}
		}
	}
	bodyWidth := font.Helvetica.MeasureString("body", 12)
	if bodyX+bodyWidth > 300-list.effectiveIndent()+.01 || markerX < 300-list.effectiveIndent() {
		t.Fatalf("body overlaps right marker gutter: body x=%v width=%v marker x=%v", bodyX, bodyWidth, markerX)
	}
}
