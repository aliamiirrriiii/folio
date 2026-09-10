// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"regexp"
	"testing"

	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
)

func TestRTLCollapsedTableKeepsPhysicalPerimeters(t *testing.T) {
	table := NewTable().SetDirection(DirectionRTL).SetBorderCollapse(true)
	table.SetColumnWidths([]float64{40, 140, 80})
	row := table.AddRow()
	for _, label := range []string{"A", "B", "C"} {
		row.AddCell(label, font.Helvetica, 12)
	}
	lines := table.Layout(260)
	grid := lines[0].tableRow.grid
	first, last := grid[0].cells[0], grid[0].cells[2]
	if first.resolved.Right.Width <= 0 {
		t.Fatal("logical first cell lost the physical right perimeter")
	}
	if last.resolved.Left.Width <= 0 {
		t.Fatal("logical last cell lost the physical left perimeter")
	}
	for i := 0; i < 2; i++ {
		if grid[0].cells[i].resolved.Left.Width != 0 || grid[0].cells[i+1].resolved.Right.Width <= 0 {
			t.Fatalf("interior edge %d must be painted once from its physical left neighbor", i)
		}
	}
	// Check the actual drawing path as well: the rightmost stroke must be
	// located at x=260, independent of unequal column widths.
	stream := content.NewStream()
	drawTableRowDirect(DrawContext{Stream: stream, Page: &PageResult{}}, table, grid, 0,
		table.resolveColWidths(260), 260, 0, 100, 0)
	if !regexp.MustCompile(`260 [0-9.]+ m\s+260 100 l`).Match(stream.Bytes()) {
		t.Fatalf("missing physical right border stroke:\n%s", stream.Bytes())
	}
}

func TestRTLCollapsedRowspanResolvesPhysicalNeighbors(t *testing.T) {
	table := NewTable().SetDirection(DirectionRTL).SetBorderCollapse(true)
	table.SetColumnWidths([]float64{40, 140})
	row := table.AddRow()
	row.AddCell("span", font.Helvetica, 12).SetRowspan(2).SetBorders(CellBorders{
		Left: SolidBorder(1, ColorBlack), Right: SolidBorder(5, ColorBlack)})
	row.AddCell("top", font.Helvetica, 12).SetBorders(CellBorders{Right: SolidBorder(2, ColorBlack)})
	table.AddRow().AddCell("bottom", font.Helvetica, 12).SetBorders(CellBorders{Right: SolidBorder(3, ColorBlack)})
	grid := table.Layout(180)[0].tableRow.grid
	if grid[0].cells[0].segRight[0].Width != 5 || grid[0].cells[0].segRight[1].Width != 5 {
		t.Fatal("rowspan's declared physical right perimeter was overwritten by an interior neighbor")
	}
	if grid[0].cells[1].segRight[0].Width != 2 || grid[1].cells[0].segRight[0].Width != 3 {
		t.Fatal("rowspan's physical left edge did not resolve independently against both neighbors")
	}
}
