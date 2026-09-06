// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import "testing"

// reorderArabicVisual is the half of Arabic shaping that needs no font:
// given logical runes and their glyphs, it decides the paint order.
func TestReorderArabicVisualReversesLetters(t *testing.T) {
	runes := []rune("الف")
	gids := []uint16{1, 2, 3}
	got, src := reorderArabicVisual(runes, gids)
	want := []uint16{3, 2, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v (last letter paints first)", got, want)
		}
	}
	if string(src) != "فلا" {
		t.Fatalf("source runes must follow the glyphs, got %q", string(src))
	}
}

// Digits are AN: they run left-to-right inside right-to-left text, so a
// bare reversal would turn ۱۴۰۴ into ۴۰۴۱.
func TestReorderArabicVisualKeepsNumbersInLogicalOrder(t *testing.T) {
	runes := []rune("۱۴۰۴")
	got, _ := reorderArabicVisual(runes, []uint16{1, 2, 3, 4})
	for i, w := range []uint16{1, 2, 3, 4} {
		if got[i] != w {
			t.Fatalf("digits must not reverse: got %v", got)
		}
	}
}

// UAX #9 W4: a separator between two digits joins the number, which is
// what holds ۱۲،۵۰۰ and a date like ۱۴۰۴/۰۶/۰۷ together.
func TestReorderArabicVisualKeepsSeparatedNumbersTogether(t *testing.T) {
	for _, s := range []string{"۱۲،۵۰۰", "۱۴۰۴/۰۶/۰۷"} {
		runes := []rune(s)
		gids := make([]uint16, len(runes))
		for i := range gids {
			gids[i] = uint16(i + 1)
		}
		got, _ := reorderArabicVisual(runes, gids)
		for i := range gids {
			if got[i] != gids[i] {
				t.Fatalf("%q must stay in logical order, got %v", s, got)
			}
		}
	}
}

// A trailing percent sign is not part of the number: it belongs to the
// right-to-left flow, so ۵۰٪ paints the digits then the sign to their left.
func TestReorderArabicVisualMovesTrailingPercentOutOfTheNumber(t *testing.T) {
	runes := []rune("۵۰٪")
	got, _ := reorderArabicVisual(runes, []uint16{1, 2, 3})
	want := []uint16{3, 1, 2}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v (percent first, then the digits)", got, want)
		}
	}
}

func TestShapeArabicWithEmbeddedDeclinesNonArabic(t *testing.T) {
	if _, _, ok := ShapeArabicWithEmbedded("INVOICE", nil); ok {
		t.Fatal("must decline without a font")
	}
}

// The same blocks, applied to the string itself, for a word that never
// reached the shaper.
func TestReverseVisualKeepsNumbersAndMarks(t *testing.T) {
	cases := map[string]string{
		"[...]،": "،]...[",
		"«...»":  "»...«",
		"ماده12": "12هدام",
		"۱۴۰۴":   "۱۴۰۴",
		"1.5":    "1.5",
		"مُح":    "حمُ",
		"-":      "-",
		"":       "",
	}
	for in, want := range cases {
		if got := reverseVisual(in); got != want {
			t.Errorf("reverseVisual(%q) = %q, want %q", in, got, want)
		}
	}
}
