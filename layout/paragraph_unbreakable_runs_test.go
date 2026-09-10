// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0
package layout

import (
	"github.com/carlos7ags/folio/font"
	"strings"
	"testing"
)

func TestFarsiPeriodStaysWithWordAcrossFontBoundary(t *testing.T) {
	p := NewStyledParagraph(TextRun{Text: "قبل پایان", Embedded: newMockArabicEmbedded(), FontSize: 12}, TextRun{Text: ".", Font: font.Helvetica, FontSize: 12}).SetDirection(DirectionRTL)
	words, _ := p.measureWords(500)
	if len(words) != 3 {
		t.Fatalf("want separate font fragments: %+v", words)
	}
	width := words[0].Width + words[0].SpaceAfter + words[1].Width + words[2].Width/2
	assertTerminalWordTogether(t, p, width, "پایان")
}

func assertTerminalWordTogether(t *testing.T, p *Paragraph, width float64, terminal string) {
	t.Helper()
	words, _ := p.measureWords(width)
	logical := p.wrapWords(words, width)
	if len(logical) != 2 {
		t.Fatalf("want2lines got%d", len(logical))
	}
	if len(logical[1]) != 2 || logical[1][1].Text != "." {
		t.Fatalf("period detached from final word: %+v", logical)
	}
	for _, line := range p.Layout(width) {
		text := ""
		for _, w := range line.Words {
			if w.OriginalText != "" {
				text += w.OriginalText
			} else {
				text += w.Text
			}
		}
		if strings.Contains(text, ".") && !strings.Contains(text, terminal) {
			t.Fatalf("render layout detached period: %q", text)
		}
	}
	plan := p.PlanLayout(LayoutArea{Width: width, Height: 15})
	tail, ok := plan.Overflow.(*Paragraph)
	if !ok {
		t.Fatal("fixture must split across pages")
	}
	tailWords, _ := tail.measureWords(width)
	tailLines := tail.wrapWords(tailWords, width)
	if len(tailLines) != 1 || len(tailLines[0]) != 2 {
		t.Fatalf("continuation detached terminal punctuation: %+v", tailLines)
	}
}

func TestStyledInlineWordMovesAsWholeGroup(t *testing.T) {
	p := NewStyledParagraph(TextRun{Text: "prefix ab", Font: font.Helvetica, FontSize: 12}, TextRun{Text: "cd", Font: font.HelveticaBold, FontSize: 12})
	words, _ := p.measureWords(500)
	width := words[0].Width + words[0].SpaceAfter + words[1].Width + words[2].Width/2
	logical := p.wrapWords(words, width)
	if len(logical) != 2 || len(logical[1]) != 2 {
		t.Fatalf("styled word broken at font boundary: %+v", logical)
	}
	if lines := p.Layout(width); len(lines) != 2 || len(lines[1].Words) != 2 {
		t.Fatalf("Layout disagrees with wrapWords: %+v", lines)
	}
}

func TestStyledInlineWordKeepsEmergencyAndBreakAllOpportunities(t *testing.T) {
	for _, mode := range []string{"normal", "break-all"} {
		p := NewStyledParagraph(TextRun{Text: "abcd", Font: font.Helvetica, FontSize: 12}, TextRun{Text: "efgh", Font: font.HelveticaBold, FontSize: 12}).SetWordBreak(mode)
		lines := p.Layout(20)
		if len(lines) < 2 {
			t.Fatalf("%s suppressed emergency breaking", mode)
		}
		for _, line := range lines {
			if line.Width > 20.01 {
				t.Fatalf("%s group overflow: %f", mode, line.Width)
			}
		}
	}
}

func TestStyledCJKBoundaryRemainsBreakable(t *testing.T) {
	p := NewStyledParagraph(TextRun{Text: "中文", Font: font.Helvetica, FontSize: 12}, TextRun{Text: "漢字", Font: font.HelveticaBold, FontSize: 12})
	words, _ := p.measureWords(500)
	if len(words) != 4 {
		t.Fatalf("want CJKtokens got%d", len(words))
	}
	for i, w := range words {
		if i > 0 && w.NoBreakBefore {
			t.Fatalf("CJK boundary%d suppressed", i)
		}
	}
}
