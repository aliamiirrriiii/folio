// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"unicode"
	"unicode/utf8"

	"github.com/carlos7ags/folio/font"
)

// runMeasurer returns the text measurer for a run, defaulting to
// Helvetica if no font is set (defensive).
func runMeasurer(run TextRun) font.TextMeasurer {
	return resolveMeasurer(run.Embedded, run.Font, font.Helvetica)
}

// computeBaseline returns the distance from the top of the line box to the
// text baseline using CSS half-leading (CSS 2.1 §10.8.1):
//
//	leading = lineH - (ascent + descent)
//	half-leading = leading / 2
//	baseline from top = half-leading + ascent = (lineH + ascent - descent) / 2
//
// When a line has mixed font sizes, the largest baseline wins so that all
// text on the line shares a common baseline position.
func computeBaseline(words []Word, lineH float64) float64 {
	baseline := 0.0
	for _, w := range words {
		if w.InlineBlock != nil {
			continue
		}
		var ascent, descent float64
		if w.Font != nil {
			ascent = w.Font.Ascent(w.FontSize)
			descent = w.Font.Descent(w.FontSize)
		} else if w.Embedded != nil {
			face := w.Embedded.Face()
			upem := float64(face.UnitsPerEm())
			ascent = float64(face.Ascent()) / upem * w.FontSize
			descent = -float64(face.Descent()) / upem * w.FontSize
		}
		if ascent > 0 {
			wb := (lineH + ascent - descent) / 2
			if wb > baseline {
				baseline = wb
			}
		}
	}
	if baseline == 0 {
		baseline = lineH * 0.8
	}
	return baseline
}

// runsAdjacent returns true when run at index i directly abuts the previous
// run with no whitespace between them. This happens with inline elements like
// <sub>/<sup> where "C<sub>8</sub>" produces runs ["C", "8"] with no space.
// When true, the last word of the previous run should have SpaceAfter = 0
// so the words render flush against each other.
func runsAdjacent(runs []TextRun, i int) bool {
	if i <= 0 || len(runs) <= i {
		return false
	}
	cur := runs[i]
	prev := runs[i-1]
	// Skip inline element runs — they have their own spacing logic.
	if cur.InlineElement != nil || prev.InlineElement != nil {
		return false
	}
	if cur.Text == "" || prev.Text == "" {
		return false
	}
	// If previous run ends without whitespace and current starts without
	// whitespace, the runs are adjacent (no inter-word space).
	lastChar := prev.Text[len(prev.Text)-1]
	firstChar := cur.Text[0]
	return !isASCIISpace(lastChar) && !isASCIISpace(firstChar)
}

// isASCIISpace checks for ASCII whitespace. HTML parsers normalize most
// whitespace to ASCII, so this covers the practical cases. Non-ASCII
// whitespace (e.g. \u00A0 non-breaking space) is not treated as a
// separator, which matches browser behavior (NBSP doesn't break words).
func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// glueAdjacentRuns zeroes SpaceAfter on the last measured word when the
// current run directly abuts the previous run with no whitespace.
func glueAdjacentRuns(measured []Word, runs []TextRun, runIdx int) {
	if runsAdjacent(runs, runIdx) && len(measured) > 0 {
		measured[len(measured)-1].SpaceAfter = 0
	}
}

// measureInlineElement measures an inline element run and returns a Word
// representing it as an inline-block in the paragraph's word stream.
// Both Layout() and measureWords() use this to keep measurement logic
// in one place.
func measureInlineElement(run TextRun, maxWidth float64, measured []Word, runs []TextRun, runIdx int) Word {
	plan := run.InlineElement.PlanLayout(LayoutArea{
		Width: maxWidth, Height: 1e6,
	})
	var iw, ih float64
	if plan.Status != LayoutNothing && len(plan.Blocks) > 0 {
		iw = plan.Blocks[0].Width
		ih = plan.Consumed
	}
	return Word{
		InlineBlock:  run.InlineElement,
		InlineWidth:  iw,
		InlineHeight: ih,
		Width:        iw,
		SpaceAfter:   inlineSpaceAfter(measured, runs, runIdx),
	}
}

// inlineSpaceAfter computes the space-after width for an inline element word.
// It uses surrounding text metrics when available: first from already-measured
// words (preceding context), then by scanning forward in the runs for the
// next text run (following context). When no text context exists at all
// (e.g. a paragraph of only inline elements), it returns 0 so the elements
// sit flush against each other.
func inlineSpaceAfter(measured []Word, runs []TextRun, currentIdx int) float64 {
	// Preceding word has known metrics — inherit its spacing.
	if len(measured) > 0 {
		return measured[len(measured)-1].SpaceAfter
	}
	// Look ahead for the next text run to derive font-based spacing.
	for j := currentIdx + 1; j < len(runs); j++ {
		r := runs[j]
		if r.InlineElement != nil {
			continue
		}
		return runMeasurer(r).MeasureString(" ", r.FontSize) + r.WordSpacing + 2*r.LetterSpacing
	}
	// No text context at all — flush spacing.
	return 0
}

// MinWidth implements Measurable. Returns the width of the longest word
// (the narrowest the paragraph can be without clipping).
func (p *Paragraph) MinWidth() float64 {
	if p.minWValid {
		return p.cachedMinW
	}
	maxWordW := 0.0
	for _, run := range p.runs {
		measurer := runMeasurer(run)
		for _, w := range splitWords(run.Text) {
			ww := measurer.MeasureString(w, run.FontSize)
			if run.LetterSpacing != 0 {
				if n := utf8.RuneCountInString(w); n > 1 {
					ww += run.LetterSpacing * float64(n-1)
				}
			}
			if ww > maxWordW {
				maxWordW = ww
			}
		}
	}
	p.cachedMinW = maxWordW
	p.minWValid = true
	return maxWordW
}

// MaxWidth implements Measurable. Returns the width of all text on a single
// line (the natural width without wrapping).
func (p *Paragraph) MaxWidth() float64 {
	if p.maxWValid {
		return p.cachedMaxW
	}
	total := 0.0
	for _, run := range p.runs {
		// Inline elements (e.g. a nested inline-block) participate in the
		// same line as adjacent text. Treat them like a non-breaking word
		// that contributes its own max-content width plus the same
		// inter-run space the text branch adds below, so a fit-content
		// parent measures wide enough to contain the nested chip.
		if run.InlineElement != nil {
			total += inlineElementMaxWidth(run.InlineElement)
			// Add a space after the inline element (mirrors the per-run
			// trailing space added for text runs).
			total += inlineRunSpace(p.runs, run)
			continue
		}
		measurer := runMeasurer(run)
		words := splitWords(run.Text)
		spaceW := measurer.MeasureString(" ", run.FontSize) + 2*run.LetterSpacing
		for i, w := range words {
			ww := measurer.MeasureString(w, run.FontSize)
			if run.LetterSpacing != 0 {
				if n := utf8.RuneCountInString(w); n > 1 {
					ww += run.LetterSpacing * float64(n-1)
				}
			}
			total += ww
			if i < len(words)-1 {
				total += spaceW
			}
		}
		// Add a space between runs.
		if len(words) > 0 {
			total += spaceW
		}
	}
	p.cachedMaxW = total
	p.maxWValid = true
	return total
}

// inlineElementMaxWidth reports the max-content width of an inline element
// run. It prefers the element's own Measurable.MaxWidth(); otherwise it
// falls back to measuring via PlanLayout at a large width and reading the
// first block's width (mirroring how measureInlineElement extracts width).
func inlineElementMaxWidth(el Element) float64 {
	if m, ok := el.(Measurable); ok {
		return m.MaxWidth()
	}
	plan := el.PlanLayout(LayoutArea{Width: 1e6, Height: 1e6})
	if plan.Status != LayoutNothing && len(plan.Blocks) > 0 {
		return plan.Blocks[0].Width
	}
	return 0
}

// inlineRunSpace returns the inter-run trailing space to add after an inline
// element run, consistent with the per-run space the text branch of MaxWidth
// adds. It derives the space width from a measurer; inline element runs carry
// no font, so a fallback FontSize is used when none is present.
func inlineRunSpace(runs []TextRun, run TextRun) float64 {
	// An inline-element run typically has no font; derive the space width
	// from the run's own font metrics when available, otherwise fall back
	// to a neighboring text run's measurer.
	if run.Font != nil || run.Embedded != nil {
		return runMeasurer(run).MeasureString(" ", runFontSize(run))
	}
	for _, r := range runs {
		if r.InlineElement == nil && (r.Font != nil || r.Embedded != nil) {
			return runMeasurer(r).MeasureString(" ", r.FontSize)
		}
	}
	return 0
}

// runFontSize returns a non-zero font size for measuring, defaulting to a
// reasonable value when the run carries none.
func runFontSize(run TextRun) float64 {
	if run.FontSize > 0 {
		return run.FontSize
	}
	return 12
}

// MeasureLines reports how many wrapped lines this paragraph produces at
// maxWidth. Equivalent to len(p.Layout(maxWidth)). Useful for clamp
// decisions ("if MeasureLines > 8 then split") without inspecting words.
//
// Safe to call concurrently with other read methods (Layout, MeasureHeight)
// as long as no goroutine is mutating the paragraph through setters.
func (p *Paragraph) MeasureLines(maxWidth float64) int {
	return len(p.Layout(maxWidth))
}

// MeasureHeight reports the rendered height (in points) of this paragraph
// at maxWidth — the sum of each line's Height. Does NOT include
// SpaceBefore or SpaceAfter; the caller adds those if relevant.
//
// Safe to call concurrently with other read methods (Layout, MeasureLines)
// as long as no goroutine is mutating the paragraph through setters.
func (p *Paragraph) MeasureHeight(maxWidth float64) float64 {
	total := 0.0
	for _, line := range p.Layout(maxWidth) {
		total += line.Height
	}
	return total
}

// measureWords flattens all runs into measured words.
//
// When a run's text starts with punctuation and no leading whitespace
// (e.g. ". Then" after a bold run), the leading punctuation characters
// are appended to the last word of the previous run. This produces
// "here." as one word instead of "here" + "." as two, matching standard
// typographic behavior at style boundaries.
func (p *Paragraph) measureWords(maxWidth float64) ([]Word, float64) {
	var measured []Word
	var maxFontSize float64

	nextLineBreakFromBr := false
	for i, run := range p.runs {
		if run.InlineElement != nil {
			glueAdjacentRuns(measured, p.runs, i)
			measured = append(measured, measureInlineElement(run, maxWidth, measured, p.runs, i))
			continue
		}
		if run.IsLineBreak {
			nextLineBreakFromBr = true
			continue
		}

		// Zero the previous word's SpaceAfter when this run abuts it
		// with no whitespace (e.g. "C" + "<sub>8</sub>").
		glueAdjacentRuns(measured, p.runs, i)

		measurer := runMeasurer(run)
		// Letter-spacing also widens the inter-word gap: a single space has
		// two adjacent-character boundaries (before and after it).
		spaceW := measurer.MeasureString(" ", run.FontSize) + run.WordSpacing + 2*run.LetterSpacing
		text := run.Text

		// If the run starts with punctuation (no leading space) and we
		// already have words, append the punctuation to the previous word.
		// The punctuation renders in the previous word's font, which is
		// visually correct — "here." should look like one word.
		// Skip merging when the previous word has different styling (font size
		// or baseline shift), as the punctuation should use the current run's
		// styling, not the previous word's. This prevents "th" (superscript)
		// from absorbing "!" (normal) in "7<sup>th</sup>! works".
		if len(measured) > 0 && len(text) > 0 && !isSpace(rune(text[0])) {
			prev := &measured[len(measured)-1]
			sameStyle := prev.Font == run.Font && prev.Embedded == run.Embedded &&
				prev.FontSize == run.FontSize && prev.BaselineShift == run.BaselineShift
			if sameStyle {
				punct, rest := splitLeadingPunct(text)
				if punct != "" {
					prev.Text += punct
					prevMeasurer := wordMeasurer(*prev)
					prevMeasureText := prev.Text
					if hasCounterPlaceholder(prevMeasureText) {
						prevMeasureText = expandCountersForMeasure(prevMeasureText)
					}
					prev.Width = prevMeasurer.MeasureString(prevMeasureText, prev.FontSize)
					if prev.LetterSpacing != 0 {
						prev.Width += prev.LetterSpacing * float64(utf8.RuneCountInString(prevMeasureText)-1)
					}
					text = rest
				}
			}
		}

		words := splitWords(text)
		adjacent := runsAdjacent(p.runs, i) && text == run.Text && len(measured) > 0
		if adjacent {
			adjacent = noBreakAtTextBoundary(measured[len(measured)-1].Text, text)
		}
		nextLineBreak := nextLineBreakFromBr
		nextLineBreakFromBr = false
		for _, w := range words {
			if w == lineBreakMarker {
				if nextLineBreak {
					measured = append(measured, Word{
						Font:      run.Font,
						Embedded:  run.Embedded,
						FontSize:  run.FontSize,
						LineBreak: true,
					})
				}
				nextLineBreak = true
				continue
			}
			// Build the word from the unshaped text first so the bidi
			// split sees the original codepoints; each piece is then
			// shaped and its pre-shape text recorded for /ActualText.
			word := Word{
				Text:            w,
				Font:            run.Font,
				Embedded:        run.Embedded,
				FontSize:        run.FontSize,
				Color:           run.Color,
				Decoration:      run.Decoration,
				DecorationColor: run.DecorationColor,
				DecorationStyle: run.DecorationStyle,
				SpaceAfter:      spaceW,
				LetterSpacing:   run.LetterSpacing,
				WordSpacing:     run.WordSpacing,
				BaselineShift:   run.BaselineShift,
				LinkURI:         run.LinkURI,
				TextShadow:      run.TextShadow,
				BackgroundColor: run.BackgroundColor,
				LineBreak:       nextLineBreak,
				NoBreakBefore:   adjacent && !nextLineBreak,
			}
			subs := splitMixedBidiWord(word)
			// Only in a right-to-left paragraph. There the trailing
			// neutral takes the paragraph direction and belongs at the
			// far left; in a left-to-right one it already sits where it
			// should, and splitting would put "Hello ," in the text
			// stream for no gain.
			if subs == nil && p.rtlContext() {
				subs = splitTrailingNeutrals(word)
			}
			if ArabicShapesWholeWord(word.Text, word.Embedded) {
				subs = nil
			}
			if subs != nil {
				for si, sub := range subs {
					shapeAndMeasureWord(&sub, run, measurer)
					if si == 0 {
						sub.LineBreak = nextLineBreak
					} else {
						sub.NoBreakBefore = noBreakAtTextBoundary(subs[si-1].Text, sub.Text)
					}
					measured = append(measured, sub)
				}
			} else {
				shapeAndMeasureWord(&word, run, measurer)
				measured = append(measured, word)
			}
			nextLineBreak = false
			adjacent = false
		}
		if run.FontSize > maxFontSize {
			maxFontSize = run.FontSize
		}
	}

	measured = attachArabicBoundaryMarks(measured)
	shapeAdjacentArabicWords(measured)
	if p.wordBreak != "keep-all" {
		measured = breakCJKWords(measured)
	}
	// Mirror the dispatch in measureWords (above): word-break:break-all
	// requires every word be split at character boundaries, not just the
	// over-long ones. Calling only breakLongWords here let break-all
	// silently degrade to default break behavior whenever re-measurement
	// was performed by this code path.
	if p.wordBreak == "break-all" {
		measured = breakAllWords(measured, maxWidth)
		for i := range measured {
			measured[i].NoBreakBefore = false
		}
	} else {
		measured = breakLongWords(measured, maxWidth)
	}
	allowEmergencyGroupBreaks(measured, maxWidth)
	return measured, maxFontSize
}

// attachArabicBoundaryMarks restores grapheme clusters split by inline
// markup. Moving their source text onto the preceding base avoids giving
// an NSM its own word origin. Per-mark styles survive as glyph overrides.
func attachArabicBoundaryMarks(words []Word) []Word {
	var out []Word
	for _, word := range words {
		text := word.OriginalText
		if text == "" {
			text = word.Text
		}
		runes := []rune(text)
		count := 0
		for count < len(runes) && (unicode.Is(unicode.Mn, runes[count]) || unicode.Is(unicode.Me, runes[count])) {
			count++
		}
		if count == 0 || len(out) == 0 || word.LineBreak || word.Embedded == nil || word.Embedded.Face().GPOS() == nil {
			out = append(out, word)
			continue
		}
		prev := &out[len(out)-1]
		original := prev.OriginalText
		if original == "" {
			original = prev.Text
		}
		prior := []rune(original)
		base := len(prior) - 1
		for base >= 0 && (unicode.Is(unicode.Mn, prior[base]) || unicode.Is(unicode.Me, prior[base])) {
			base--
		}
		if prev.SpaceAfter != 0 || prev.InlineBlock != nil || prev.Embedded == nil || prev.Embedded.Face().GPOS() == nil || base < 0 ||
			!unicode.Is(unicode.Arabic, prior[base]) || !unicode.IsLetter(prior[base]) {
			out = append(out, word)
			continue
		}
		combined := original + string(runes[:count])
		gids, sources, ok := ShapeArabicWithEmbedded(combined, prev.Embedded)
		if !ok {
			out = append(out, word)
			continue
		}
		if prev.arabicSourceMarkStyles == nil {
			prev.arabicSourceMarkStyles = make(map[int]TextRun)
		}
		// Source positions remain stable when bidi reshapes visual glyphs.
		for j := 0; j < count; j++ {
			prev.arabicSourceMarkStyles[len(prior)+j] = TextRun{
				Embedded: word.Embedded, FontSize: word.FontSize, Color: word.Color,
				BaselineShift: word.BaselineShift,
			}
		}
		prev.Text, prev.OriginalText, prev.GIDs, prev.GIDRunes = combined, combined, gids, sources
		projectArabicMarkStyles(prev, false)
		prev.Width = prev.Embedded.MeasureGIDs(gids, prev.FontSize)
		if len(gids) > 1 {
			prev.Width += prev.LetterSpacing * float64(len(gids)-1)
		}
		if count == len(runes) {
			prev.SpaceAfter = word.SpaceAfter
			continue
		}
		word.Text, word.OriginalText = string(runes[count:]), ""
		word.GIDs, word.GIDRunes = nil, nil
		shapeAndMeasureWord(&word, TextRun{FontSize: word.FontSize, LetterSpacing: word.LetterSpacing}, wordMeasurer(word))
		out = append(out, word)
	}
	return out
}

// splitArabicMarkWords reverses the temporary cluster merge when source
// runs are reconstructed for a page continuation. Normalization must see
// the styled marks as their original runs, not compose them into the base.
func splitArabicMarkWords(words []Word) []Word {
	var out []Word
	for _, word := range words {
		if len(word.arabicSourceMarkStyles) == 0 {
			out = append(out, word)
			continue
		}
		runes := []rune(word.OriginalText)
		start, first := 0, len(out)
		appendPart := func(text string, style *TextRun) {
			if text == "" {
				return
			}
			part := word
			part.Text, part.OriginalText = text, text
			part.GIDs, part.GIDRunes, part.arabicMarkStyles, part.arabicMarkResources = nil, nil, nil, nil
			part.arabicSourceMarkStyles = nil
			part.SpaceAfter = 0
			if len(out) > first {
				part.LineBreak = false
			}
			if style != nil {
				part.Font, part.Embedded, part.FontSize, part.Color = nil, style.Embedded, style.FontSize, style.Color
				part.BaselineShift = style.BaselineShift
			}
			out = append(out, part)
		}
		for i := 0; i < len(runes); i++ {
			if style, ok := word.arabicSourceMarkStyles[i]; ok {
				appendPart(string(runes[start:i]), nil)
				appendPart(string(runes[i]), &style)
				start = i + 1
			}
		}
		appendPart(string(runes[start:]), nil)
		if len(out) > first {
			out[len(out)-1].SpaceAfter = word.SpaceAfter
		}
	}
	return out
}

// shapeAdjacentArabicWords supplies joining context across inline style
// boundaries, such as س<b>لام</b>. Each fragment retains its font, color,
// links and logical extraction text; only its endpoint glyph forms change.
// ZWJ is a temporary shaping hint, removed by the Arabic GID shaper. ZWNJ,
// whitespace, inline objects and forced line breaks still prevent joining.
func shapeAdjacentArabicWords(words []Word) {
	logicalText := func(w Word) string {
		if w.OriginalText != "" {
			return w.OriginalText
		}
		return w.Text
	}
	for start := 0; start < len(words); {
		end := start + 1
		for end < len(words) && words[end-1].SpaceAfter == 0 &&
			!words[end].LineBreak && words[end-1].InlineBlock == nil && words[end].InlineBlock == nil {
			end++
		}
		if end-start > 1 {
			var context []rune
			offsets := make([]int, end-start+1)
			for i := start; i < end; i++ {
				offsets[i-start] = len(context)
				context = append(context, []rune(logicalText(words[i]))...)
			}
			offsets[end-start] = len(context)
			for i := start; i < end; i++ {
				w := &words[i]
				text := logicalText(*w)
				if !ArabicShapesWholeWord(text, w.Embedded) || text == "" {
					continue
				}
				contextual := text
				from, to := offsets[i-start], offsets[i-start+1]
				if from > 0 && prevJoinsLeft(context, from) {
					contextual = "\u200D" + contextual
				}
				if to < len(context) && nextJoinsRight(context, to-1) {
					contextual += "\u200D"
				}
				if contextual == text {
					continue
				}
				if gids, src, ok := ShapeArabicWithEmbedded(contextual, w.Embedded); ok {
					w.GIDs, w.GIDRunes = gids, src
					w.Width = w.Embedded.MeasureGIDs(gids, w.FontSize)
					if len(gids) > 1 {
						w.Width += w.LetterSpacing * float64(len(gids)-1)
					}
					w.OriginalText = text
					projectArabicMarkStyles(w, false)
				}
			}
		}
		start = end
	}
}

// wordMeasurer returns a TextMeasurer for the given word's font.
// Fallback w.Font preserves the historical typed-nil return when unset.
func wordMeasurer(w Word) font.TextMeasurer {
	return resolveMeasurer(w.Embedded, w.Font, w.Font)
}

// sliceArabicSourceMarkStyles keeps logical mark identities through word splits.
func sliceArabicSourceMarkStyles(styles map[int]TextRun, from, to int) map[int]TextRun {
	var result map[int]TextRun
	for offset, style := range styles {
		if offset >= from && offset < to {
			if result == nil {
				result = make(map[int]TextRun)
			}
			result[offset-from] = style
		}
	}
	return result
}

// projectArabicMarkStyles follows the same cluster reversals as the shaper.
// Logical offsets distinguish identical marks belonging to different bases.
func projectArabicMarkStyles(w *Word, reversed bool) {
	w.arabicMarkStyles, w.arabicMarkResources = nil, nil
	if len(w.arabicSourceMarkStyles) == 0 {
		return
	}
	source := w.OriginalText
	if source == "" {
		source = w.Text
	}
	var input []rune
	var offsets []int
	for i, r := range []rune(source) {
		if reversed && isBidiFormattingRune(r) {
			continue
		}
		input, offsets = append(input, r), append(offsets, i)
	}
	if reversed {
		var rr []rune
		var oo []int
		blocks := visualBlocks(input)
		for i := len(blocks) - 1; i >= 0; i-- {
			b := blocks[i]
			rr = append(rr, input[b.start:b.end]...)
			oo = append(oo, offsets[b.start:b.end]...)
		}
		input, offsets = rr, oo
	}
	var markOffsets []int
	for i, r := range input {
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
			markOffsets = append(markOffsets, offsets[i])
		}
	}
	shaped := applyLamAlef(input)
	var glyphRunes []rune
	var glyphSources []int
	m := 0
	for _, r := range shaped {
		if isArabicFormatControl(r) {
			continue
		}
		offset := -1
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) {
			offset = markOffsets[m]
			m++
		}
		glyphRunes = append(glyphRunes, r)
		glyphSources = append(glyphSources, offset)
	}
	var visualMarks []int
	blocks := visualBlocks(glyphRunes)
	for i := len(blocks) - 1; i >= 0; i-- {
		for j := blocks[i].start; j < blocks[i].end; j++ {
			if glyphSources[j] >= 0 {
				visualMarks = append(visualMarks, glyphSources[j])
			}
		}
	}
	m = 0
	original := []rune(source)
	for i, r := range w.GIDRunes {
		if !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Me, r) {
			continue
		}
		if m >= len(visualMarks) {
			return
		}
		offset := visualMarks[m]
		m++
		if style, ok := w.arabicSourceMarkStyles[offset]; ok && original[offset] == r {
			if w.arabicMarkStyles == nil {
				w.arabicMarkStyles = make(map[int]TextRun)
			}
			w.arabicMarkStyles[i] = style
		}
	}
}

// A font/style boundary is not a line-break opportunity inside a word.
// Keep the established CJK tokenizer's legal boundaries when scripts meet.
func noBreakAtTextBoundary(before, after string) bool {
	if before == "" || after == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(after)
	return len(splitCJKToken(string([]rune{last, first}))) <= 1
}

// A styled word wider than a complete line still needs emergency breaking.
// Individual oversized fragments have already been split by breakLongWords.
func allowEmergencyGroupBreaks(words []Word, maxWidth float64) {
	for start := 0; start < len(words); {
		end := start + 1
		width := words[start].Width
		for end < len(words) && words[end].NoBreakBefore && !words[end].LineBreak {
			width += words[end-1].SpaceAfter + words[end].Width
			end++
		}
		if width > maxWidth {
			for i := start + 1; i < end; i++ {
				words[i].NoBreakBefore = false
			}
		}
		start = end
	}
}
