// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func TestRTLListPageContinuationKeepsLogicalStyledOrder(t *testing.T) {
	list := NewList(font.Helvetica, 12).SetDirection(DirectionRTL)
	var runs []TextRun
	for i := 1; i <= 16; i++ {
		f := font.Helvetica
		if i%2 == 0 {
			f = font.HelveticaBold
		}
		runs = append(runs, TextRun{Text: "فارسی ", Font: f, FontSize: 12,
			LinkURI: fmt.Sprintf("https://example.com/%02d", i)})
	}
	list.AddItemRuns(runs)
	plan := list.PlanLayout(LayoutArea{Width: 110, Height: 30})
	if plan.Status != LayoutPartial {
		t.Fatalf("long item must split, got %v", plan.Status)
	}
	tail := plan.Overflow.(*List)
	if !tail.items[0].suppressMarker {
		t.Fatal("continuation must not repeat its bullet")
	}
	continued := tail.items[0].contPara
	if continued == nil {
		t.Fatal("missing continuation paragraph")
	}
	lastURI := ""
	for _, run := range continued.Runs() {
		if run.LinkURI <= lastURI {
			t.Fatalf("continuation reordered logical style runs: %q after %q", run.LinkURI, lastURI)
		}
		lastURI = run.LinkURI
		var number int
		fmt.Sscanf(run.LinkURI, "https://example.com/%d", &number)
		wantFont := font.Helvetica
		if number%2 == 0 {
			wantFont = font.HelveticaBold
		}
		if run.Font != wantFont {
			t.Fatalf("run %s lost its font across page split", run.LinkURI)
		}
	}
	if lastURI != "https://example.com/16" {
		t.Fatalf("last word lost across split: %q", lastURI)
	}
}
