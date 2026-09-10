// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

// Package bidi exposes the complete UAX #9 levels and visual permutation.
// core.go and bracket.go are the BSD-licensed x/text v0.38.0 reference core.
package bidi

import xbidi "golang.org/x/text/unicode/bidi"

type Class uint

const unknownClass Class = ^Class(0)

const (
	L   Class = Class(xbidi.L)
	R   Class = Class(xbidi.R)
	AL  Class = Class(xbidi.AL)
	EN  Class = Class(xbidi.EN)
	ES  Class = Class(xbidi.ES)
	ET  Class = Class(xbidi.ET)
	AN  Class = Class(xbidi.AN)
	CS  Class = Class(xbidi.CS)
	NSM Class = Class(xbidi.NSM)
	BN  Class = Class(xbidi.BN)
	B   Class = Class(xbidi.B)
	S   Class = Class(xbidi.S)
	WS  Class = Class(xbidi.WS)
	ON  Class = Class(xbidi.ON)
	LRE Class = Class(xbidi.LRE)
	LRO Class = Class(xbidi.LRO)
	RLE Class = Class(xbidi.RLE)
	RLO Class = Class(xbidi.RLO)
	PDF Class = Class(xbidi.PDF)
	LRI Class = Class(xbidi.LRI)
	RLI Class = Class(xbidi.RLI)
	FSI Class = Class(xbidi.FSI)
	PDI Class = Class(xbidi.PDI)
)

// Resolve returns a visual-to-logical rune permutation, per-rune levels,
// and the resolved paragraph level. base is -1 for auto, 0 for LTR, 1 for RTL.
func Resolve(runes []rune, base int) (order []int, levels []int, paragraphLevel int, err error) {
	return ResolveLines(runes, base, []int{len(runes)})
}

// ResolveLines applies paragraph-wide resolution and per-line L1/L2 ordering.
// Line ends are exclusive rune offsets; the final end must equal len(runes).
func ResolveLines(runes []rune, base int, lineEnds []int) (order []int, levels []int, paragraphLevel int, err error) {
	if len(runes) == 0 {
		return nil, nil, 0, nil
	}
	types := make([]Class, len(runes))
	pairs := make([]bracketType, len(runes))
	values := make([]rune, len(runes))
	for i, r := range runes {
		props, _ := xbidi.LookupRune(r)
		types[i] = Class(props.Class())
		if props.IsOpeningBracket() {
			pairs[i] = bpOpen
			values[i] = r
		} else if props.IsBracket() {
			pairs[i] = bpClose
			// Both sides must identify the canonical opening bracket (BD16).
			// x/text's public Paragraph accidentally gives the closing rune its
			// own identity, which prevents bracket pairs from matching.
			values[i] = []rune(xbidi.ReverseString(string(r)))[0]
		}
		if values[i] == 0x2329 {
			values[i] = 0x3008
		}
	}
	p, e := newParagraph(types, pairs, values, level(base))
	if e != nil {
		return nil, nil, 0, e
	}
	if err := validateLineBreaks(lineEnds, len(runes)); err != nil {
		return nil, nil, 0, err
	}
	raw := p.getLevels(lineEnds)
	levels = make([]int, len(raw))
	for i, v := range raw {
		levels[i] = int(v)
	}
	return p.getReordering(lineEnds), levels, int(p.embeddingLevel), nil
}
