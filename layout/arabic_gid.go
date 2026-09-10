// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"unicode"

	"github.com/carlos7ags/folio/font"
	"golang.org/x/text/unicode/bidi"
)

// Arabic shaping to glyph IDs, in visual order.
//
// The rune-returning shapers (ShapeArabic, ShapeArabicWithFont) have to
// map every substituted glyph back to a codepoint. That only works for
// glyphs that have one, so a font's contextual forms outside
// Presentation Forms-B are silently dropped, and the caller is handed
// text it still has to order itself. Since paragraph drawing paints a
// word's runes left to right, callers ended up reversing the string —
// which fights the line-level bidi pass reordering the same text.
//
// This path mirrors ShapeIndicWithEmbedded instead: it returns the
// font's own GIDs, already in visual order, for Word.GIDs. EncodeGIDs
// carries the logical text in /ActualText, so copy-paste and search
// still yield reading order.

// ShapeArabicWithEmbedded shapes an Arabic-script run to glyph IDs in
// visual (right-to-left) order, together with the source rune behind
// each glyph so the caller can build a faithful ToUnicode CMap.
// Returns ok=false when the run is not Arabic, the font is missing, or
// a character has no glyph — the caller then falls back to the rune
// path rather than painting notdef boxes.
func ShapeArabicWithEmbedded(s string, ef *font.EmbeddedFont) ([]uint16, []rune, bool) {
	if ef == nil || s == "" {
		return nil, nil, false
	}
	face := ef.Face()
	if face == nil {
		return nil, nil, false
	}
	runes := []rune(s)
	if !hasArabicScript(runes) || hasStrongLTR(runes) {
		return nil, nil, false
	}

	// L4: the run is right-to-left by construction, so mirror before
	// the glyph lookup. resolveLineBidi mirrors Word.Text, which this
	// path no longer draws from.
	for i, r := range runes {
		if m, ok := bidiMirrorMap[r]; ok {
			runes[i] = m
		}
	}

	// applyLamAlef merges a pair into one ligature rune, so the rune
	// slice it returns is what the glyphs correspond to one-for-one.
	runes = applyLamAlef(runes)

	gids := make([]uint16, 0, len(runes))
	sources := make([]rune, 0, len(runes))
	for i, r := range runes {
		// Controls still participate in joining above, but are not ink.
		// Fonts commonly omit their cmap entries; that must not reject an
		// otherwise shapeable run. OriginalText retains them for extraction.
		if isArabicFormatControl(r) {
			continue
		}
		gid, ok := arabicGlyphFor(runes, i, r, face)
		if !ok {
			return nil, nil, false
		}
		gids = append(gids, gid)
		sources = append(sources, r)
	}
	gids, src := reorderArabicVisual(sources, gids)
	return gids, src, true
}

// Unicode format controls carry layout semantics rather than visible ink.
// Their effects are resolved by bidi/joining before the glyph stream is built.
func isArabicFormatControl(r rune) bool {
	return unicode.Is(unicode.Cf, r)
}

// hasStrongLTR reports a strong left-to-right character. A word mixing
// Arabic with Latin has to keep folio's bidi split: reordering it as one
// right-to-left run would paint the Latin backwards.
func hasStrongLTR(runes []rune) bool {
	for _, r := range runes {
		if isArabicFormatControl(r) {
			continue
		}
		if props, _ := bidi.LookupRune(r); props.Class() == bidi.L {
			return true
		}
	}
	return false
}

// ArabicShapesWholeWord reports whether the Arabic shaper will take this
// word as a single run. splitMixedBidiWord must then leave it alone:
// splitting first hands the shaper fragments, which breaks joining across
// the cut and tears numbers apart — ۱۰۰٬۰۰۰ came out as three words with
// the separator stranded.
func ArabicShapesWholeWord(text string, ef *font.EmbeddedFont) bool {
	if ef == nil || text == "" || ef.Face() == nil {
		return false
	}
	runes := []rune(text)
	return hasArabicScript(runes) && !hasStrongLTR(runes)
}

func hasArabicScript(runes []rune) bool {
	for _, r := range runes {
		if unicode.Is(unicode.Arabic, r) {
			return true
		}
	}
	return false
}

// arabicGlyphFor resolves one character to a glyph, preferring the
// font's own GSUB substitution for the positional form and falling
// back to the Presentation Forms-B codepoint when the font carries no
// GSUB table for that feature.
func arabicGlyphFor(runes []rune, i int, r rune, face font.Face) (uint16, bool) {
	base := face.GlyphIndex(r)
	jt := getJoiningType(r)
	if jt == jtNone || jt == jtTransparent {
		return base, base != 0
	}

	joinsRight := prevJoinsLeft(runes, i)
	joinsLeft := nextJoinsRight(runes, i)
	var feature font.GSUBFeature
	switch {
	case joinsRight && joinsLeft && jt == jtDual:
		feature = font.GSUBMedi
	case joinsRight:
		feature = font.GSUBFina
	case joinsLeft && jt == jtDual:
		feature = font.GSUBInit
	default:
		feature = font.GSUBIsol
	}

	if gsub := face.GSUB(); gsub != nil && base != 0 {
		if table, ok := gsub.Single[feature]; ok {
			if sub, found := table[base]; found {
				return sub, true
			}
		}
	}

	// No GSUB for this feature: take the positional codepoint from the
	// static table and look that up instead. Falling back to the base
	// glyph would paint the letter in isolated form mid-word.
	if forms, ok := arabicFormsTable[r]; ok {
		var shaped rune
		switch feature {
		case font.GSUBMedi:
			shaped = forms.medial
		case font.GSUBFina:
			shaped = forms.final
		case font.GSUBInit:
			shaped = forms.initial
		default:
			shaped = forms.isolated
		}
		if shaped != 0 {
			if gid := face.GlyphIndex(shaped); gid != 0 {
				return gid, true
			}
		}
	}
	return base, base != 0
}

// reorderArabicVisual turns logical order into visual order for a run
// that is right-to-left overall.
//
// Reversing outright would also reverse numbers: ۱۴۰۴ would paint as
// ۴۰۴۱. Digits are AN and run left-to-right inside right-to-left text,
// so a digit sequence — together with any separator sitting between two
// digits, per UAX #9 W4, which is what holds ۱۲،۵۰۰ and ۱۴۰۴/۰۶/۰۷
// together — is emitted as one block in logical order, and only the
// blocks are reversed. A combining mark travels with the letter it
// sits on rather than becoming its own block.
func reorderArabicVisual(runes []rune, gids []uint16) ([]uint16, []rune) {
	blocks := visualBlocks(runes)
	out := make([]uint16, 0, len(gids))
	src := make([]rune, 0, len(gids))
	for i := len(blocks) - 1; i >= 0; i-- {
		out = append(out, gids[blocks[i].start:blocks[i].end]...)
		src = append(src, runes[blocks[i].start:blocks[i].end]...)
	}
	return out, src
}

// reverseVisual is reorderArabicVisual for a word that never reached
// the glyph shaper: the same blocks, reversed in the string itself.
func reverseVisual(s string) string {
	runes := []rune(s)
	if len(runes) < 2 {
		return s
	}
	blocks := visualBlocks(runes)
	out := make([]rune, 0, len(runes))
	for i := len(blocks) - 1; i >= 0; i-- {
		out = append(out, runes[blocks[i].start:blocks[i].end]...)
	}
	return string(out)
}

// runeBlock is a half-open range of rune indices that stays in logical
// order when the word around it is reversed.
type runeBlock struct{ start, end int }

// visualBlocks cuts runes into the units reorderArabicVisual reverses:
// a run of digits with its inner separators, or one base with its
// combining marks. Both ASCII and Arabic-Indic digits count — EN and AN
// alike read left to right, and ماده12 was painting as ماده21.
func visualBlocks(runes []rune) []runeBlock {
	var blocks []runeBlock
	for i := 0; i < len(runes); {
		if isDigitRune(runes[i]) {
			j := i + 1
			for j < len(runes) {
				if isDigitRune(runes[j]) {
					j++
					continue
				}
				// A separator only stays in the number when a digit
				// follows it; a trailing ٪ or ، belongs to the RTL flow.
				if isNumberSeparator(runes[j]) && j+1 < len(runes) && isDigitRune(runes[j+1]) {
					j += 2
					continue
				}
				break
			}
			blocks = append(blocks, runeBlock{i, j})
			i = j
			continue
		}
		// One base plus its combining marks.
		j := i + 1
		for j < len(runes) && isCombiningRune(runes[j]) {
			j++
		}
		blocks = append(blocks, runeBlock{i, j})
		i = j
	}
	return blocks
}

func isDigitRune(r rune) bool {
	return r >= '0' && r <= '9' || isArabicDigitRune(r)
}

// isCombiningRune covers the Arabic marks the shaper knows as
// transparent and every other nonspacing mark, so a word that skipped
// the shaper keeps its marks on their base too.
func isCombiningRune(r rune) bool {
	return getJoiningType(r) == jtTransparent || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}

func isArabicDigitRune(r rune) bool {
	return r >= 0x0660 && r <= 0x0669 || r >= 0x06F0 && r <= 0x06F9
}

func isNumberSeparator(r rune) bool {
	switch r {
	case ',', '.', '/', ':', '،', '٫', '٬':
		return true
	default:
		return false
	}
}
