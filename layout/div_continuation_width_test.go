// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
)

func TestDivContinuationPreservesWidthAndAutoMargins(t *testing.T) {
	for _, tc := range []struct {
		name      string
		configure func(*Div)
	}{
		{"percent-unit", func(d *Div) { d.SetWidthUnit(Pct(76)) }},
		{"percent-legacy", func(d *Div) { d.SetWidthPercent(.76) }},
		{"fixed", func(d *Div) { d.SetWidth(380) }},
		{"max-width", func(d *Div) { d.SetMaxWidth(380) }},
		{"max-width-unit", func(d *Div) { d.SetMaxWidthUnit(Pct(76)) }},
		{"min-width", func(d *Div) { d.SetWidth(200).SetMinWidth(380) }},
		{"min-width-unit", func(d *Div) { d.SetWidth(200).SetMinWidthUnit(Pct(76)) }},
	} {
		for _, center := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "-right", true: "-center"}[center], func(t *testing.T) {
				div := NewDiv()
				tc.configure(div)
				if center {
					div.SetHCenter(true)
				} else {
					div.SetHRight(true)
				}
				div.Add(NewParagraph(strings.Repeat("فارسی متن ", 60), font.Helvetica, 12).SetDirection(DirectionRTL))
				var current Element = div
				for page := 1; page <= 2; page++ {
					plan := current.PlanLayout(LayoutArea{Width: 500, Height: 50})
					if (page == 1 && plan.Status != LayoutPartial) || len(plan.Blocks) != 1 {
						t.Fatalf("page %d: expected one container with overflow after page one, status=%v blocks=%d", page, plan.Status, len(plan.Blocks))
					}
					box := plan.Blocks[0]
					for _, child := range box.Children {
						if child.Y+child.Height > box.Height+.01 {
							t.Fatalf("page %d: container height %v excludes its partial child ending at %v", page, box.Height, child.Y+child.Height)
						}
					}
					wantX := 120.0
					if center {
						wantX = 60
					}
					if !approxEqual(box.Width, 380, .01) || !approxEqual(box.X, wantX, .01) {
						t.Fatalf("page %d: box x=%v width=%v, want x=%v width=380", page, box.X, box.Width, wantX)
					}
					current = plan.Overflow
				}
			})
		}
	}
}
