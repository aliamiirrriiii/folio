// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"github.com/carlos7ags/folio/content"
	"github.com/carlos7ags/folio/font"
	"strings"
	"testing"
)

// Expected page order checked against Chromium reference PDFs for the
// Persian conformance fixture, 09_root_ltr D06 and 13_bidi_controls B04/B07.
func TestFullBidiLevelsMatchChromeNestedRuns(t *testing.T) {
	cases := []struct {
		text string
		base Direction
		want string
	}{
		{"متن فارسی و \u2066API (v2) 123\u2069 در یک جمله.", DirectionLTR, "هلمجکیردAPI(v2)123ویسرافنتم."},
		{"English: \u2067سلام ۱۲۳\u2069; end.", DirectionLTR, "English:۱۲۳مالس;end."},
		{"آغاز \u202aABC (123)\u202c سپس \u202eABC 123\u202c پایان.", DirectionRTL, ".نایاپ321CBAسپسABC(123)زاغآ"},
	}
	for _, tc := range cases {
		visual, _ := resolveLineBidi(wordsOf(tc.text), tc.base)
		page := string(pageOrderOf(visual))
		if page != tc.want {
			t.Errorf("%q: page %q, want %q", tc.text, page, tc.want)
		}
	}
}

func TestRTLOverridePaintsReversedLatinAndDigits(t *testing.T) {
	p := NewParagraph("\u202eABC 123\u202c", font.Helvetica, 12)
	p.SetDirection(DirectionRTL)
	plan := p.PlanLayout(LayoutArea{Width: 200, Height: 500})
	stream := content.NewStream()
	for _, block := range plan.Blocks {
		block.Draw(DrawContext{Stream: stream, Page: &PageResult{}}, block.X, 200)
	}
	raw := string(stream.Bytes())
	// Validate the actual text sent to PDF, rather than a simulated word order.
	digits, latin := strings.Index(raw, "(321)"), strings.Index(raw, "(CBA)")
	if digits < 0 || latin < 0 || digits > latin {
		t.Fatalf("PDF must paint 321 then CBA:\n%s", raw)
	}
}

func TestArabicGlyphOverridesFollowResolvedLevel(t *testing.T) {
	cases := []struct {
		control, text string
		gids          []uint16
		sources       []rune
		want          string
	}{
		{"\u202e", "۱۲۳", []uint16{1, 2, 3}, []rune("۱۲۳"), "<000300020001>"},
		{"\u202d", "الف", []uint16{3, 2, 1}, []rune("فلا"), "<108c1063>"},
	}
	for _, tc := range cases {
		ef := newMockArabicEmbedded()
		words := []Word{{Text: tc.control}, {Text: tc.text, GIDs: tc.gids, GIDRunes: tc.sources, Embedded: ef, FontSize: 12}, {Text: "\u202c"}}
		visual, _ := resolveLineBidi(words, DirectionRTL)
		stream := content.NewStream()
		drawTextLine(DrawContext{Stream: stream, Page: &PageResult{}}, visual, 0, 100, 200, AlignLeft, true)
		if !strings.Contains(strings.ToLower(string(stream.Bytes())), tc.want) {
			t.Fatalf("override %q must paint %s:\n%s", tc.text, tc.want, stream.Bytes())
		}
	}
}
