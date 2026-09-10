// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"
)

func TestLTRBracketGroupsAcrossWords(t *testing.T) {
	for _, group := range []string{"[API v2]", "[(A + B) / 2]", "(Open AI)"} {
		visual, _ := resolveLineBidi(wordsOf("متن "+group+" پایان"), DirectionRTL)
		page := string(pageOrderOf(visual))
		compact := strings.ReplaceAll(group, " ", "")
		// Chrome's RTL rendering places the numeric term before the
		// nested Latin group (reference/04_punctuation.png, P05).
		if group == "[(A + B) / 2]" {
			compact = "[2/(A+B)]"
		}
		if !strings.Contains(page, compact) {
			t.Errorf("%q: page %q lacks intact %q", group, page, compact)
		}
	}
}

func TestFontSplitDateAndTimeKeepLogicalOrder(t *testing.T) {
	for _, parts := range [][]string{{"۱۴۰۴", "/", "۰۶", "/", "۰۷"}, {"۱۲", ":", "۳۰", ":", "۴۵"}} {
		words := []Word{{Text: "تاریخ", SpaceAfter: 4}}
		for _, part := range parts {
			words = append(words, Word{Text: part})
		}
		words[len(words)-1].SpaceAfter = 4
		words = append(words, Word{Text: "است"})
		visual, _ := resolveLineBidi(words, DirectionRTL)
		// The spaces surrounding the complete token survive, while its
		// internal font boundaries remain glued.
		totalGap := 0.0
		for i, w := range visual {
			if i+1 < len(visual) {
				totalGap += w.SpaceAfter
			}
		}
		if totalGap != 8 {
			t.Errorf("font-split %q has total gap %v, want 8", parts, totalGap)
		}

		page := string(pageOrderOf(visual))
		want := strings.Join(parts, "")
		if !strings.Contains(page, want) {
			t.Errorf("font-split %q: page %q", want, page)
		}
	}
}

func TestBidiPreservesUnequalSpacesAroundLTRGroup(t *testing.T) {
	words := []Word{{Text: "اول", SpaceAfter: 2}, {Text: "API", SpaceAfter: 3}, {Text: "v2", SpaceAfter: 5}, {Text: "بعد"}}
	visual, _ := resolveLineBidi(words, DirectionRTL)
	want := []float64{5, 3, 2}
	for i, gap := range want {
		if visual[i].SpaceAfter != gap {
			t.Errorf("gap %d = %v, want %v", i, visual[i].SpaceAfter, gap)
		}
	}
}
