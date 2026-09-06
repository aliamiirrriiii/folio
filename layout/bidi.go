// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/bidi"
)

// resolveLineBidi takes a sequence of measured words belonging to a single
// line (in logical / reading order) and a base paragraph direction. It runs
// the Unicode Bidirectional Algorithm (UAX #9) on the concatenated line
// text, then reorders the words into visual order — the order they should
// be painted left-to-right on the page.
//
// The returned direction is the resolved base direction of the paragraph
// (LTR or RTL), which callers use for the default alignment decision.
//
// Reordering operates at word granularity: each word is assigned the bidi
// level of its first character, and words are placed into the visual
// sequence according to the runs returned by bidi.Ordering. Within an
// RTL run, the words appear in reverse logical order. Words with mixed
// bidi levels (e.g. Hebrew+digits in a single token) are pre-split by
// splitMixedBidiWord before reaching this function, so each word here
// is directionally uniform.
//
// If the line contains only LTR text and the base direction is LTR, the
// words are returned unchanged (fast path).
func resolveLineBidi(words []Word, base Direction) ([]Word, Direction) {
	if len(words) == 0 {
		return words, DirectionLTR
	}

	// Skip bidi processing if all words are empty or contain only
	// whitespace/control characters (e.g. lineBreakMarker). The bidi
	// library panics on Order().Direction() for content-free strings.
	// Respect the base direction parameter so that the caller gets
	// RTL alignment even for whitespace-only lines in an RTL paragraph.
	hasContent := false
	for _, w := range words {
		for _, r := range w.Text {
			if r > ' ' {
				hasContent = true
				break
			}
		}
		if hasContent {
			break
		}
	}
	if !hasContent {
		fallback := DirectionLTR
		if base == DirectionRTL {
			fallback = DirectionRTL
		}
		return words, fallback
	}

	// Separate inline-block words (Text=="") from text words. Inline
	// blocks don't participate in bidi — they have no directional text.
	// We record their original indices so we can splice them back into
	// the visual output at the correct positions after reordering.
	type span struct{ start, end int }
	spans := make([]span, len(words))
	inlineAt := make(map[int]bool) // word indices that are inline blocks
	var sb strings.Builder
	runePos := 0
	textWordCount := 0
	for i, w := range words {
		if w.InlineBlock != nil || w.Text == "" {
			// Inline-block or empty word: assign a zero-width span at the
			// current rune position. It won't overlap any bidi run but we
			// handle it in the splice pass below.
			inlineAt[i] = true
			spans[i] = span{runePos, runePos}
			continue
		}
		if textWordCount > 0 {
			sb.WriteByte(' ')
			runePos++
		}
		spans[i].start = runePos
		sb.WriteString(w.Text)
		runePos += utf8.RuneCountInString(w.Text)
		spans[i].end = runePos
		textWordCount++
	}
	lineText := sb.String()

	// Run the bidi algorithm.
	var p bidi.Paragraph
	var opts []bidi.Option
	switch base {
	case DirectionRTL:
		opts = append(opts, bidi.DefaultDirection(bidi.RightToLeft))
	case DirectionLTR:
		opts = append(opts, bidi.DefaultDirection(bidi.LeftToRight))
		// DirectionAuto: no option → auto-detect, LTR fallback.
	}
	if _, err := p.SetString(lineText, opts...); err != nil {
		return words, DirectionLTR
	}

	ord, err := p.Order()
	if err != nil {
		return words, DirectionLTR
	}

	// Resolve the base direction from the Ordering.
	resolved := DirectionLTR
	if ord.Direction() == bidi.RightToLeft {
		resolved = DirectionRTL
	}
	// Ordering.Direction() reports the first run, not the paragraph
	// level: a right-to-left line that merely opens with a numeral -- a
	// numbered Farsi heading, "۴. جدول هزینه‌ها" -- comes back
	// LeftToRight, and the whole line was then laid out from the left
	// edge. Resolve the paragraph direction from the text instead.
	resolved = paragraphDirection(lineText, base)

	// Fast path: single LTR run covering the whole line — no reordering.
	if ord.NumRuns() == 1 {
		r := ord.Run(0)
		if r.Direction() == bidi.LeftToRight {
			return words, resolved
		}
	}

	// Map visual runs back to text words. Each run covers a rune range
	// in lineText; we find which text words overlap that range and
	// collect them in visual order. Within an RTL run the overlapping
	// words are appended in reverse logical order (last first).
	//
	// The bidi library's Order() returns runs in reading order: for an
	// LTR paragraph that is left-to-right (Run 0 = leftmost), but for
	// an RTL paragraph it is right-to-left (Run 0 = rightmost). Since
	// the layout engine always places words at increasing X from the
	// left, we traverse runs in reverse for RTL paragraphs so that the
	// first collected word lands at the page's left edge.
	numRuns := ord.NumRuns()
	visual := make([]Word, 0, len(words))
	// Logical index of each visual word, so inter-word gaps can be
	// reassigned after reordering (see respaceVisual below).
	visualIdx := make([]int, 0, len(words))
	placed := make(map[int]bool, len(words)) // tracks which word indices have been placed

	// Assign every word to exactly one run: the one holding its first
	// rune. Testing for overlap instead put a word in each run it
	// touched, so which run "won" depended on traversal order — a line
	// of standalone Arabic-Indic numerals and operators
	// ("۳ + ۴ = ۷") had its digits collected into one cluster and its
	// operators into another.
	wordRun := make([]int, len(words))
	for i := range wordRun {
		wordRun[i] = -1
	}
	for ri := 0; ri < numRuns; ri++ {
		r := ord.Run(ri)
		rStart, rEnd := r.Pos()
		for wi, sp := range spans {
			if inlineAt[wi] || wordRun[wi] >= 0 {
				continue
			}
			// Run.Pos() is inclusive at both ends -- a single-rune run
			// reports [0,0] -- while spans are half-open.
			if sp.end > sp.start && sp.start >= rStart && sp.start <= rEnd {
				wordRun[wi] = ri
			}
		}
	}

	runStart, runEnd, runStep := 0, numRuns, 1
	if resolved == DirectionRTL {
		runStart, runEnd, runStep = numRuns-1, -1, -1
	}

	for ri := runStart; ri != runEnd; ri += runStep {
		run := ord.Run(ri)
		runDir := run.Direction()

		// Collect indices of text words that overlap this run's rune range.
		var indices []int
		for wi := range spans {
			if inlineAt[wi] {
				continue
			}
			if wordRun[wi] == ri {
				indices = append(indices, wi)
			}
		}

		// A word that straddles a run boundary overlaps both runs, and
		// without this guard it is appended once per run and painted
		// twice: "(۹٪)" between two Farsi words came out as
		// "(۹٪) (۹٪)". Keep the first placement in visual traversal
		// order and skip the rest.
		if runDir == bidi.RightToLeft {
			for j := len(indices) - 1; j >= 0; j-- {
				wi := indices[j]
				if placed[wi] {
					continue
				}
				w := words[wi]
				if !enclosesStrongLTR(w.Text) {
					w.Text = mirrorBrackets(w.Text)
				}
				// The shaper leaves its glyphs in visual order on GIDs.
				// A word it never took — "[...]", "«»", or Arabic the
				// font could not cover — is still logical and is painted
				// left to right, so once mirrored "[...]" showed as
				// "]...[" and "[...]،" put the comma on the wrong side.
				// Reverse it the way the shaper would have.
				if len(w.GIDs) == 0 && !hasStrongLTR([]rune(w.Text)) {
					w.Text = reverseVisual(w.Text)
					w.VisualOrder = true
					if w.OriginalText == "" && w.Text != words[wi].Text {
						w.OriginalText = words[wi].Text
					}
				}
				// Attach any inline-block words that immediately preceded
				// this text word in logical order (they travel with it).
				for ib := wi - 1; ib >= 0 && inlineAt[ib] && !placed[ib]; ib-- {
					visual = append(visual, words[ib])
					visualIdx = append(visualIdx, ib)
					placed[ib] = true
				}
				visual = append(visual, w)
				visualIdx = append(visualIdx, wi)
				placed[wi] = true
				// Attach trailing inline-blocks.
				for ib := wi + 1; ib < len(words) && inlineAt[ib] && !placed[ib]; ib++ {
					visual = append(visual, words[ib])
					visualIdx = append(visualIdx, ib)
					placed[ib] = true
				}
			}
		} else {
			for _, wi := range indices {
				if placed[wi] {
					continue
				}
				// Attach preceding inline-blocks.
				for ib := wi - 1; ib >= 0 && inlineAt[ib] && !placed[ib]; ib-- {
					visual = append(visual, words[ib])
					visualIdx = append(visualIdx, ib)
					placed[ib] = true
				}
				visual = append(visual, words[wi])
				visualIdx = append(visualIdx, wi)
				placed[wi] = true
				// Attach trailing inline-blocks.
				for ib := wi + 1; ib < len(words) && inlineAt[ib] && !placed[ib]; ib++ {
					visual = append(visual, words[ib])
					visualIdx = append(visualIdx, ib)
					placed[ib] = true
				}
			}
		}
	}

	// Append any remaining inline-block words that weren't adjacent to
	// any text word (e.g., a line with only inline elements).
	for i, w := range words {
		if !placed[i] {
			visual = append(visual, w)
		}
	}

	respaceVisual(visual, visualIdx, words)
	return visual, resolved
}

// splitMixedBidiWord checks if a word contains characters at different
// bidi embedding levels (e.g. Hebrew letters mixed with digits or Latin
// characters in a single whitespace-delimited token) OR characters from
// different Unicode scripts per UAX #24 (e.g. Arabic mixed with
// Devanagari). If either kind of transition is found, it splits the word
// into sub-words at the transition points so each emitted sub-word is
// uniform in both bidi bucket and script. Each sub-word inherits all
// styling from the original word; only Text and Width differ. The caller
// must re-measure the sub-words' widths.
//
// Script inheritance follows the left-neighbour rule: Common and
// Inherited runes (including digits, punctuation, combining marks) attach
// to the preceding real script, matching how bidi-neutral runes attach
// to the preceding strong bidi bucket. Leading Common runs attach to the
// first following real script.
//
// Returns nil if the word has uniform bidi level AND uniform script (no
// split needed) or if it has no text content (inline block, empty).
func splitMixedBidiWord(w Word) []Word {
	if w.Text == "" || w.InlineBlock != nil {
		return nil
	}
	runes := []rune(w.Text)
	if len(runes) <= 1 {
		return nil
	}

	// Classify each rune's bidi class quickly. We only care about the
	// distinction between strong-RTL (R, AL, AN) and everything else.
	// If all runes have the same "directionality bucket", no bidi split.
	type bucket int
	const (
		bucketLTR bucket = iota
		bucketRTL
		bucketNeutral
	)
	classifyBidi := func(r rune) bucket {
		props, _ := bidi.LookupRune(r)
		switch props.Class() {
		case bidi.R, bidi.AL, bidi.AN:
			return bucketRTL
		case bidi.L, bidi.EN:
			return bucketLTR
		default:
			return bucketNeutral
		}
	}

	// Walk runes once to detect any transition that would force a split:
	// a change in the strong bidi bucket, or a change in the resolved
	// script. Neutrals / Common runes never trigger a transition on
	// their own — they inherit from the left.
	prevStrong := bucketNeutral
	prevScript := ScriptCommon
	hasTransition := false
	for _, r := range runes {
		b := classifyBidi(r)
		if b != bucketNeutral {
			if prevStrong != bucketNeutral && b != prevStrong {
				hasTransition = true
				break
			}
			prevStrong = b
		}
		sc := ScriptOf(r)
		if sc != ScriptCommon {
			if prevScript != ScriptCommon && sc != prevScript {
				hasTransition = true
				break
			}
			prevScript = sc
		}
	}
	if !hasTransition {
		return nil
	}

	// Split at strong-direction or script transitions. Neutral / Common
	// characters attach to the preceding strong run (or the first strong
	// run if they lead). This produces the smallest number of sub-words
	// while keeping each sub-word uniform in both bidi and script.
	//
	// A split position must additionally land on a grapheme cluster
	// boundary (UAX #29 §3.1.1): a base + combining mark, or any other
	// extended-cluster sequence, must never be torn apart by this pass.
	// If a transition would land mid-cluster (e.g. a Devanagari vowel
	// sign at rune index i after a Latin base), the split is suppressed
	// for that rune and the offending codepoint is absorbed into the
	// preceding sub-word; the tracking state still advances so the next
	// real transition is detected correctly.
	var parts []string
	start := 0
	currentStrong := bucketNeutral
	currentScript := ScriptCommon
	// Map each rune index to its byte offset in w.Text so we can test
	// cluster-boundary alignment against GraphemeBreaks. Rune index N
	// is at byteOffsets[N]; len(runes) is appended so the final slice
	// math works out.
	byteOffsets := make([]int, len(runes)+1)
	{
		bi := 0
		for ri, r := range runes {
			byteOffsets[ri] = bi
			bi += utf8.RuneLen(r)
		}
		byteOffsets[len(runes)] = bi
	}
	for i, r := range runes {
		b := classifyBidi(r)
		sc := ScriptOf(r)
		bidiChange := false
		scriptChange := false
		if b != bucketNeutral {
			if currentStrong == bucketNeutral {
				currentStrong = b
			} else if b != currentStrong {
				bidiChange = true
			}
		}
		if sc != ScriptCommon {
			if currentScript == ScriptCommon {
				currentScript = sc
			} else if sc != currentScript {
				scriptChange = true
			}
		}
		if bidiChange || scriptChange {
			// Only emit the split if it lands on a grapheme cluster
			// boundary. A mid-cluster split would leave a mark or
			// other non-starter character at the head of the next
			// sub-word, which is incorrect per UAX #29. When the
			// split is suppressed the offending codepoint is folded
			// into the preceding sub-word, and the tracking state
			// stays on the preceding sub-word's strong bucket /
			// script so the next real cluster-aligned transition is
			// still detected.
			if isGraphemeBoundary(w.Text, byteOffsets[i]) {
				parts = append(parts, string(runes[start:i]))
				start = i
				if b != bucketNeutral {
					currentStrong = b
				} else {
					currentStrong = bucketNeutral
				}
				if sc != ScriptCommon {
					currentScript = sc
				} else {
					currentScript = ScriptCommon
				}
			}
		}
	}
	parts = append(parts, string(runes[start:]))
	if len(parts) <= 1 {
		return nil
	}

	// Build sub-words inheriting all styling from the original.
	subs := make([]Word, len(parts))
	for i, p := range parts {
		subs[i] = w               // copy all fields
		subs[i].Text = p          // override text
		subs[i].Width = 0         // caller must re-measure
		subs[i].SpaceAfter = 0    // only the last sub-word gets inter-word space
		subs[i].LineBreak = false // only the first inherits the original's LineBreak
	}
	subs[0].LineBreak = w.LineBreak
	subs[len(subs)-1].SpaceAfter = w.SpaceAfter
	return subs
}

// bidiMirrorMap maps opening brackets to closing and vice versa for
// UAX #9 rule L4 (mirrored characters). Only the commonly-used pairs
// are included; the full BidiMirroring.txt has ~550 entries but the
// vast majority are obscure mathematical symbols that rarely appear
// in production documents.
var bidiMirrorMap = map[rune]rune{
	'(':      ')',
	')':      '(',
	'[':      ']',
	']':      '[',
	'{':      '}',
	'}':      '{',
	'<':      '>',
	'>':      '<',
	'\u00AB': '\u00BB', // « → »
	'\u00BB': '\u00AB', // » → «
	'\u2018': '\u2019', // ' → '
	'\u2019': '\u2018', // ' → '
	'\u201C': '\u201D', // " → "
	'\u201D': '\u201C', // " → "
	'\u2039': '\u203A', // ‹ → ›
	'\u203A': '\u2039', // › → ‹
}

// enclosesStrongLTR reports whether s holds a strong left-to-right
// character, which stands in for UAX #9 rule N0 on bracket pairs.
//
// x/text does not implement BD16 (golang/go#72089), so a bracket around
// Latin inside an RTL paragraph resolves to R and L4 then mirrors it:
// "(Docker)" painted as ")Docker(". With N0 the pair would take the
// direction of the strong text it encloses and never be mirrored.
// Checking the word for strong LTR content reaches the same answer for
// the case that actually occurs in Farsi documents — a parenthesised
// English term — without a full BD16 implementation. Digits are AN, not
// strong, so "(۹٪)" still mirrors correctly.
func enclosesStrongLTR(s string) bool {
	hasBracket := false
	for _, r := range s {
		if _, ok := bidiMirrorMap[r]; ok {
			hasBracket = true
			break
		}
	}
	if !hasBracket {
		return false
	}
	for _, r := range s {
		if props, _ := bidi.LookupRune(r); props.Class() == bidi.L {
			return true
		}
	}
	return false
}

// mirrorBrackets substitutes mirrored bracket characters in s per
// UAX #9 rule L4. Called on words within RTL runs so that e.g. "("
// renders as ")" when the visual direction is right-to-left.
func mirrorBrackets(s string) string {
	// Fast path: check if any rune needs mirroring.
	needsMirror := false
	for _, r := range s {
		if _, ok := bidiMirrorMap[r]; ok {
			needsMirror = true
			break
		}
	}
	if !needsMirror {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if m, ok := bidiMirrorMap[r]; ok {
			sb.WriteRune(m)
		} else {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// respaceVisual reassigns inter-word spacing after bidi reordering.
//
// SpaceAfter belongs to the gap between two words, but it is stored on
// the logically earlier one. Reversing a right-to-left run therefore
// carries every gap to the wrong side. It goes unnoticed while all the
// gaps are one space wide; it shows the moment they differ, which is
// what glueAdjacentRuns does at an inline boundary: "با <b>تأکید</b>»"
// lost the space before the bold and gained one after it.
//
// For each adjacent visual pair, the gap is whichever of the two comes
// first in logical order — that is the word the space was recorded on.
func respaceVisual(visual []Word, visualIdx []int, words []Word) {
	if len(visual) != len(visualIdx) {
		return
	}
	spacing := make([]float64, len(visual))
	for i := 0; i+1 < len(visual); i++ {
		a, b := visualIdx[i], visualIdx[i+1]
		if a > b {
			a = b
		}
		if a >= 0 && a < len(words) {
			spacing[i] = words[a].SpaceAfter
		}
	}
	if n := len(visual); n > 0 {
		spacing[n-1] = visual[n-1].SpaceAfter
	}
	for i := range visual {
		visual[i].SpaceAfter = spacing[i]
	}
}

// paragraphDirection is the paragraph embedding direction the words were
// ordered for, which has to be the one x/text used or the runs are
// walked from the wrong end.
//
// An explicit right-to-left base is that direction: despite its doc
// comment, bidi.DefaultDirection(RightToLeft) hands x/text an embedding
// level of 1 and rules P2/P3 never run — the CSS meaning of
// direction:rtl. Resolving the same line from its first strong
// character instead disagreed with the ordering whenever a Farsi
// paragraph opened with a Latin word: "NDA: متن" walked RTL runs in LTR
// order and painted the colon at the far right with "NDA" at the far
// left.
//
// For every other base x/text does run P2 and P3, so the direction is
// that of the first strong character and base is only the fallback
// when the text has none. That includes an explicit left-to-right
// base, for which x/text offers no override: Hebrew set to
// direction:ltr still lays out right to left.
func paragraphDirection(text string, base Direction) Direction {
	if base == DirectionRTL {
		return DirectionRTL
	}
	for _, r := range text {
		props, _ := bidi.LookupRune(r)
		switch props.Class() {
		case bidi.L:
			return DirectionLTR
		case bidi.R, bidi.AL:
			return DirectionRTL
		}
	}
	if base == DirectionRTL {
		return DirectionRTL
	}
	return DirectionLTR
}

// splitTrailingNeutrals peels sentence punctuation off the end of a
// left-to-right word so the bidi pass can place it on its own.
//
// Inside a right-to-left paragraph a trailing neutral takes the
// paragraph direction and belongs at the far left of the line, but while
// it stays glued to the Latin word it is painted at that word's right
// edge -- "متن با CamelCase و snake_case." left the stop stranded in the
// middle of the line. splitMixedBidiWord does not fire here: a Latin
// word plus a neutral has neither a script nor a strong-direction
// transition.
//
// Brackets are deliberately not included. A closing bracket belongs to
// the pair, not to the sentence, and moving it breaks "func(x)".
func splitTrailingNeutrals(w Word) []Word {
	if w.InlineBlock != nil {
		return nil
	}
	runes := []rune(w.Text)
	if len(runes) < 2 {
		return nil
	}
	hasL := false
	for _, r := range runes {
		if props, _ := bidi.LookupRune(r); props.Class() == bidi.L {
			hasL = true
			break
		}
	}
	if !hasL {
		return nil
	}
	i := len(runes)
	for i > 0 && isSentenceNeutral(runes[i-1]) {
		i--
	}
	if i == 0 || i == len(runes) {
		return nil
	}
	head, tail := w, w
	head.Text = string(runes[:i])
	head.SpaceAfter = 0 // only the last sub-word carries the inter-word gap
	tail.Text = string(runes[i:])
	return []Word{head, tail}
}

func isSentenceNeutral(r rune) bool {
	switch r {
	case '.', ',', ';', ':', '!', '?', '\u060c', '\u061b', '\u061f', '\u2026':
		return true
	default:
		return false
	}
}

// hasStrongDirection reports whether the text carries any strong
// directional character, so an all-neutral run does not decide a
// paragraph's direction on its own.
func hasStrongDirection(text string) bool {
	for _, r := range text {
		switch props, _ := bidi.LookupRune(r); props.Class() {
		case bidi.L, bidi.R, bidi.AL:
			return true
		}
	}
	return false
}
