// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

// Resolve the complete source paragraph, including portions outside a page
// fragment. Discard context lines only after UAX #9 has used their controls,
// strong characters and paired brackets to resolve the current lines.
func (p *Paragraph) resolveBidiLines(lines [][]Word) ([][]Word, Direction) {
	context := make([][]Word, 0, len(lines)+2)
	start := 0
	if len(p.bidiBefore) > 0 {
		context = append(context, p.bidiBefore)
		start = 1
	}
	context = append(context, lines...)
	if len(p.bidiAfter) > 0 {
		context = append(context, p.bidiAfter)
	}
	resolved, direction := resolveParagraphBidi(context, p.direction)
	return resolved[start : start+len(lines)], direction
}

func concatBidiWords(first, second []Word) []Word {
	out := make([]Word, 0, len(first)+len(second))
	out = append(out, first...)
	return append(out, second...)
}

func appendBidiLines(prefix []Word, lines [][]Word) []Word {
	n := len(prefix)
	for _, line := range lines {
		n += len(line)
	}
	out := make([]Word, 0, n)
	out = append(out, prefix...)
	for _, line := range lines {
		out = append(out, line...)
	}
	return out
}
