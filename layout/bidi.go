// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	fullbidi "github.com/carlos7ags/folio/internal/bidi"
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
// Ordering uses the complete UAX #9 embedding levels and L2 permutation.
// Words that cross a resolved-level boundary are split and remeasured;
// whitespace and formatting controls participate in the same permutation.
// This preserves nested isolates and overrides, which parity-only runs
// cannot represent.
func resolveLineBidi(words []Word, base Direction) ([]Word, Direction) {
	lines, direction := resolveParagraphBidi([][]Word{words}, base)
	return lines[0], direction
}

// resolveParagraphBidi retains embeddings, isolates, bracket pairs and weak
// character context across line wrapping. Only UAX #9 L1/L2 run per line.
func resolveParagraphBidi(lines [][]Word, base Direction) ([][]Word, Direction) {
	inputs := make([]bidiLineInput, len(lines))
	starts := make([]int, len(lines))
	var text []rune
	ends := make([]int, len(lines))
	var breaks []int
	for i, words := range lines {
		inputs[i] = makeBidiLineInput(words)
		starts[i] = len(text)
		text = append(text, inputs[i].runes...)
		// Wrapping consumes this gap visually, while UAX #9 still needs its
		// logical separator. Zero-gap fragments must remain adjacent.
		if len(words) > 0 && words[len(words)-1].SpaceAfter > 0 {
			text = append(text, ' ')
		}
		ends[i] = len(text)
		if len(text) > 0 && (len(breaks) == 0 || breaks[len(breaks)-1] < len(text)) {
			breaks = append(breaks, len(text))
		}
	}
	if len(text) == 0 {
		return lines, paragraphDirection("", base)
	}
	level := -1
	if base == DirectionLTR {
		level = 0
	} else if base == DirectionRTL {
		level = 1
	}
	order, levels, paragraphLevel, err := fullbidi.ResolveLines(text, level, breaks)
	if err != nil {
		return lines, paragraphDirection(string(text), base)
	}
	direction := DirectionLTR
	if paragraphLevel%2 == 1 {
		direction = DirectionRTL
	}
	result := make([][]Word, len(lines))
	for i, words := range lines {
		start, end := starts[i], starts[i]+len(inputs[i].runes)
		var lineOrder []int
		for _, pos := range order[start:ends[i]] {
			if pos >= start && pos < end {
				lineOrder = append(lineOrder, pos-start)
			}
		}
		result[i] = applyLineBidi(words, inputs[i], lineOrder, levels[start:end])
	}
	return result, direction
}

type bidiLineInput struct {
	spans  []bidiSpan
	gaps   map[int]float64
	runes  []rune
	owners []int
}

func makeBidiLineInput(words []Word) bidiLineInput {
	spans := make([]bidiSpan, len(words))
	gaps := make(map[int]float64)
	var runes []rune
	var owners []int
	textCount := 0
	for i, w := range words {
		if w.InlineBlock != nil || w.Text == "" {
			spans[i] = bidiSpan{len(runes), len(runes)}
			continue
		}
		if textCount > 0 && i > 0 && words[i-1].SpaceAfter > 0 {
			gaps[len(runes)] = words[i-1].SpaceAfter
			runes = append(runes, ' ')
			owners = append(owners, -1)
		}
		spans[i].start = len(runes)
		for _, r := range w.Text {
			runes = append(runes, r)
			if isBidiFormattingRune(r) {
				owners = append(owners, -1)
			} else {
				owners = append(owners, i)
			}
		}
		spans[i].end = len(runes)
		textCount++
	}
	return bidiLineInput{spans: spans, gaps: gaps, runes: runes, owners: owners}
}

func applyLineBidi(words []Word, input bidiLineInput, order, levels []int) []Word {
	spans, gaps, runes, owners := input.spans, input.gaps, input.runes, input.owners
	// A word can cross resolved levels at a bracket or an override. Split
	// those rune-painted words here so each part can occupy its own visual
	// position. Keeping "[API" indivisible strands the opening bracket at
	// one edge and incorrectly drags API past the next Latin word.
	words, spans, owners = splitWordsAtBidiLevels(words, spans, owners, levels, runes)
	visual := make([]Word, 0, len(words))
	visualIdx := make([]int, 0, len(words))
	placed := make([]bool, len(words))
	appendWord := func(wi int) {
		if placed[wi] {
			return
		}
		placed[wi] = true
		w := words[wi]
		if w.InlineBlock == nil && w.Text != "" {
			text := visualWordText(runes, order, levels, spans[wi])
			if len(w.GIDs) == 0 {
				if w.OriginalText == "" && text != w.Text {
					w.OriginalText = w.Text
				}
				w.Text = text
				w.VisualOrder = true
			} else if hasArabicScript([]rune(w.Text)) {
				reorientArabicGlyphs(&w, levels[spans[wi].start])
			}
		}
		visual = append(visual, w)
		visualIdx = append(visualIdx, wi)
	}
	for _, pos := range order {
		wi := owners[pos]
		if wi < 0 || placed[wi] {
			continue
		}
		for ib := wi - 1; ib >= 0 && spans[ib].start == spans[ib].end && !placed[ib]; ib-- {
			appendWord(ib)
		}
		appendWord(wi)
		for ib := wi + 1; ib < len(words) && spans[ib].start == spans[ib].end && !placed[ib]; ib++ {
			appendWord(ib)
		}
	}
	for i := range words {
		appendWord(i)
	}
	respaceVisual(visual, visualIdx, spans, gaps, order)
	return visual
}

// The Arabic shaper emits its usual RTL glyph order before bidi levels
// are known. Explicit overrides can require the opposite direction. Reorder
// clusters, not raw marks, while preserving the glyph-to-source mapping.
func reorientArabicGlyphs(w *Word, level int) {
	if len(w.GIDRunes) != len(w.GIDs) {
		return
	}
	strongRTL := false
	for _, r := range w.GIDRunes {
		props, _ := bidi.LookupRune(r)
		if props.Class() == bidi.R || props.Class() == bidi.AL {
			strongRTL = true
		}
	}
	if strongRTL && level%2 == 0 {
		// LRO changes the joining direction too. Moving already-shaped
		// glyphs keeps the original contextual forms and disconnects
		// letters. Shape the reversed logical clusters in the shaper's
		// RTL convention to obtain forms for the LTR visual sequence.
		logical := strings.Map(func(r rune) rune {
			if isBidiFormattingRune(r) {
				return -1
			}
			return r
		}, w.Text)
		if gids, src, ok := ShapeArabicWithEmbedded(reverseVisual(logical), w.Embedded); ok {
			w.GIDs, w.GIDRunes = gids, src
			w.Width = w.Embedded.MeasureGIDs(gids, w.FontSize)
			if len(gids) > 1 {
				w.Width += w.LetterSpacing * float64(len(gids)-1)
			}
		} else {
			w.GIDs, w.GIDRunes = reorderArabicVisual(w.GIDRunes, w.GIDs)
		}
	} else if !strongRTL && level%2 == 1 {
		// RLO gives digits an odd level; ordinary RTL numbers remain even.
		// Reverse base/mark clusters here without the number-block exception.
		var starts []int
		for i, r := range w.GIDRunes {
			if i == 0 || !isCombiningRune(r) {
				starts = append(starts, i)
			}
		}
		starts = append(starts, len(w.GIDs))
		var gids []uint16
		var sources []rune
		for i := len(starts) - 2; i >= 0; i-- {
			gids = append(gids, w.GIDs[starts[i]:starts[i+1]]...)
			sources = append(sources, w.GIDRunes[starts[i]:starts[i+1]]...)
		}
		w.GIDs, w.GIDRunes = gids, sources
	}
	// Arabic shaping mirrors punctuation assuming RTL. Even-level runs
	// need the original glyph orientation, including Arabic under LRO.
	if level%2 == 0 && w.Embedded != nil {
		w.GIDs = append([]uint16(nil), w.GIDs...)
		w.GIDRunes = append([]rune(nil), w.GIDRunes...)
		for i, r := range w.GIDRunes {
			if unmirrored, ok := bidiMirrorMap[r]; ok {
				if gid := w.Embedded.Face().GlyphIndex(unmirrored); gid != 0 {
					w.GIDs[i] = gid
					w.GIDRunes[i] = unmirrored
				}
			}
		}
	}
	projectArabicMarkStyles(w, strongRTL && level%2 == 0)

}

func splitWordsAtBidiLevels(words []Word, spans []bidiSpan, owners, levels []int, runes []rune) ([]Word, []bidiSpan, []int) {
	var out []Word
	var outSpans []bidiSpan
	owners = append([]int(nil), owners...)
	for wi, w := range words {
		span := spans[wi]
		cuts := []int{span.start}
		if w.InlineBlock == nil {
			for pos := span.start + 1; pos < span.end; pos++ {
				if levels[pos] != levels[pos-1] && (!isCombiningRune(runes[pos]) || isBidiFormattingRune(runes[pos])) {
					cuts = append(cuts, pos)
				}
			}
		}
		cuts = append(cuts, span.end)
		for j := 0; j+1 < len(cuts); j++ {
			a, b := cuts[j], cuts[j+1]
			sub := w
			if len(cuts) > 2 {
				sub.Text = string(runes[a:b])
				sub.OriginalText = sub.Text
				sub.arabicSourceMarkStyles = sliceArabicSourceMarkStyles(w.arabicSourceMarkStyles, a-span.start, b-span.start)
				sub.arabicMarkStyles, sub.arabicMarkResources = nil, nil
				if j > 0 {
					sub.LineBreak = false
				}
				if j+2 < len(cuts) {
					sub.SpaceAfter = 0
				}
				if sub.Embedded != nil || sub.Font != nil {
					if len(w.GIDs) > 0 {
						sub.GIDs = nil
						sub.GIDRunes = nil
						run := wordToRun(sub)
						shapeAndMeasureWord(&sub, run, runMeasurer(run))
					} else {
						sub.Width = runMeasurer(wordToRun(sub)).MeasureString(sub.Text, sub.FontSize)
						if b-a > 1 {
							sub.Width += sub.LetterSpacing * float64(b-a-1)
						}
					}
				} else if span.end > span.start {
					sub.Width = w.Width * float64(b-a) / float64(span.end-span.start)
				}
			}
			if len(cuts) > 2 {
				projectArabicMarkStyles(&sub, false)
			}
			for pos := a; pos < b; pos++ {
				if !isBidiFormattingRune(runes[pos]) {
					owners[pos] = len(out)
				}
			}
			out = append(out, sub)
			outSpans = append(outSpans, bidiSpan{a, b})
		}
	}
	return out, outSpans, owners
}

// visualWordText applies the actual character permutation, including explicit
// overrides. Combining marks travel with their base (L3); mirrored glyphs are
// chosen from each character's resolved level (L4).
func visualWordText(runes []rune, order, levels []int, span bidiSpan) string {
	cluster := make(map[int]int)
	ends := make(map[int]int)
	for i := span.start; i < span.end; i++ {
		base := i
		if i > span.start && isCombiningRune(runes[i]) && !isBidiFormattingRune(runes[i]) {
			base = cluster[i-1]
		}
		cluster[i] = base
		ends[base] = i + 1
	}
	used := make(map[int]bool)
	var out strings.Builder
	for _, pos := range order {
		if pos < span.start || pos >= span.end {
			continue
		}
		start := cluster[pos]
		if used[start] {
			continue
		}
		used[start] = true
		for i := start; i < ends[start]; i++ {
			r := runes[i]
			if isBidiFormattingRune(r) {
				continue
			}
			if levels[i]%2 == 1 {
				if mirrored, ok := bidiMirrorMap[r]; ok {
					r = mirrored
				}
			}
			out.WriteRune(r)
		}
	}
	return out.String()
}

func isBidiFormattingRune(r rune) bool {
	switch r {
	case 0x061c, 0x200e, 0x200f, 0x202a, 0x202b, 0x202c, 0x202d, 0x202e, 0x2066, 0x2067, 0x2068, 0x2069:
		return true
	}
	return false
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

type bidiSpan struct{ start, end int }

// respaceVisual follows the actual whitespace characters through bidi
// reordering. The logically smaller adjacent word is insufficient: a
// number split across font runs has zero-width internal boundaries, and
// its visual neighbour can be several words away in logical order.
func respaceVisual(visual []Word, visualIdx []int, spans []bidiSpan, gaps map[int]float64, order []int) {
	if len(visual) != len(visualIdx) {
		return
	}
	rank := make(map[int]int, len(order))
	for i, pos := range order {
		rank[pos] = i
	}
	for i := 0; i+1 < len(visual); i++ {
		a, b := visualIdx[i], visualIdx[i+1]
		if spans[a].start == spans[a].end || spans[b].start == spans[b].end {
			continue
		}
		right, left := -1, len(order)
		for pos := spans[a].start; pos < spans[a].end; pos++ {
			if rank[pos] > right {
				right = rank[pos]
			}
		}
		for pos := spans[b].start; pos < spans[b].end; pos++ {
			if rank[pos] < left {
				left = rank[pos]
			}
		}
		visual[i].SpaceAfter = 0
		for pos, width := range gaps {
			if rank[pos] > right && rank[pos] < left {
				visual[i].SpaceAfter += width
			}
		}
	}
}

// paragraphDirection returns the explicit paragraph direction, or applies
// first-strong detection for DirectionAuto. resolveLineBidi gives x/text
// the same explicit base directly to the full Unicode resolver.
func paragraphDirection(text string, base Direction) Direction {
	if base != DirectionAuto {
		return base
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
