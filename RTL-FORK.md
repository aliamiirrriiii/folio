# Why this fork exists

Upstream Folio advertises "Right-to-left (Arabic, Hebrew, Farsi) — UAX #9
bidi, Arabic contextual shaping (init/medi/fina/isol) via GSUB". In the HTML
pipeline none of that runs, and Persian output is unreadable.

Feed upstream a `dir="rtl"` Persian paragraph and every word comes out with
its letters reversed. `الف` paints as `ﻒﻟﺍ`.

## Current RTL validation (September 2026)

The `rtl` branch now includes the engine changes tested by the local Persian
PDF fixture suite. These changes extend the initial fixes described below:

- Full paragraph-level UAX #9 levels and ordering, including explicit LTR,
  isolates, overrides, balanced brackets, dates and numeric separators.
  Logical context survives wrapped lines and page/list continuations.
- Arabic joining and mark placement across font/style boundaries; styled
  combining marks retain their logical identity after bidi reordering.
  Font fallback preserves bold styling and logical Unicode glyph mappings.
- RTL HTML surfaces, lists, unequal table columns and borders, justified
  final lines, continuation widths and spacing. Font/style fragments inside
  a word stay together, including a terminal period after Persian text.
- A test-only correction makes malformed CBC padding deterministic; the
  encryption and decryption implementation is unchanged.

Validation used 22 fixture PDFs containing 28 pages, with every page visually
reviewed and key cases compared with Chromium using the same fonts. Each of
22 stdin conversions matched its file-input counterpart in decoded RGB
pixels. Encoding checks produced 16 pixel matches and passed four rejection
checks. The complete engine Go suite and HTML wrapper tests passed. The
Unicode 17 bidi character corpus passed all 91,707 cases. Engine Go/module
files were compared byte-for-byte with that tested source before committing.

This is a broad regression matrix, not a guarantee for every possible input,
font or PDF reader. The bundled Noto Naskh fonts do not cover all emoji or
supplementary symbols. Copy/search behavior involving PDF ActualText still
varies by reader. Split fragments can repeat a bottom border where Chromium
uses a different fragment-decoration behavior. The integration repository
keeps the fixture sources, rendered evidence and detailed validation report.

The bidi core is pinned to `golang.org/x/text` v0.38.0 with its original BSD
license and provenance in `internal/bidi/`. The existing `v0.10.1-rtl.2` tag
predates these changes; integrations should pin the validated commit of this
`rtl` branch through their module replacement.

## The original cause

Arabic was the only complex script still on the rune path.

Devanagari is routed through `ShapeIndicWithEmbedded`, which returns glyph IDs
into `Word.GIDs`, emitted by `draw.go` through `EncodeGIDs`. Arabic went
through `ShapeArabic` — the *fontless* Presentation Forms-B substitution
table. `ShapeArabicWithFont`, the GSUB-aware entry point, had **no callers**
anywhere in the library.

Folio then reorders whole *words* for right-to-left and draws each word's
runes strictly left to right. Nothing reverses the letters inside a word, so
the shaping is correct and the order is not.

This fork gives Arabic the pipeline Devanagari already had, then fixes the
ordering defects that were sitting underneath.

## Initial fixes (through v0.10.1-rtl.2)

These historical notes describe the initial implementation. The paragraph-wide
resolver above supersedes the earlier run and bracket heuristics.

| Area | Defect |
|---|---|
| `layout/arabic_gid.go` (new) | Arabic now shapes to glyph IDs in visual order via the font's own GSUB, falling back to Presentation Forms-B only where the font has no table. Digits stay left-to-right inside the run and a separator between two digits keeps the number whole (UAX #9 W4), so `۱۲،۵۰۰` and `۱۴۰۴/۰۶/۰۷` survive. Combining marks travel with their base letter. |
| `layout/bidi.go` | Paragraph direction came from `Ordering.Direction()`, which reports the *first run* rather than the paragraph level — a heading opening with a numeral (`۴. جدول هزینه‌ها`) resolved LTR and laid out from the left edge. Now UAX #9 P2/P3, with the caller's direction as a fallback, so Hebrew set to `direction:ltr` still lays out RTL. |
| `layout/bidi.go` | A word overlapping two runs was appended once per run and painted twice — `(۹٪)` between two Persian words came out as `(۹٪) (۹٪)`. `Run.Pos()` is also inclusive at both ends while spans are half-open. |
| `layout/bidi.go` | `SpaceAfter` is stored on the logically earlier word, so reversing an RTL run carried every gap to the wrong side. Invisible while gaps are equal; visible the moment one differs, as at an inline boundary (`با <b>تأکید</b>»`). |
| `layout/bidi.go` | x/text omits rule N0 ([golang/go#72089](https://github.com/golang/go/issues/72089)), so a bracket pair around Latin inside Arabic resolved R and L4 mirrored it: `(Docker)` painted as `)Docker(`. |
| `layout/bidi.go` | Trailing sentence punctuation on a Latin word stayed glued to it; in an RTL paragraph a trailing neutral takes the paragraph direction and belongs at the far side of the line. |
| `layout/list.go` | `drawTextLine` consults `align` only for justification; every other alignment must arrive applied to `x`. The RTL branch passed `absX` with `AlignRight`, stranding items at the left margin with the bullet a column away. |
| `layout/table.go` | The RTL cell-x loop subtracts `colWidths[len-1-c]` — the widths of the *last* columns rather than the preceding ones. Correct only when every column is equally wide. |
| `font/embed.go` | `EncodeGIDs` maps every glyph in a run to the word's first rune, so `الف` extracted as `ااا`. Harmless for Indic clusters, which have no one-to-one mapping; not for a script that does. `EncodeGIDsMapped` takes the per-glyph source runes. |
| `layout/bidi.go`, `layout/arabic_gid.go` | The shaper puts each word it takes into visual order on `GIDs`; a word it never took — `[...]`, `«»`, Hebrew, Arabic the font cannot cover — stayed logical and was painted left to right, so `[...]` showed as `]...[` and `[...]،` put the comma on the wrong side. Such a word is now reversed by the same block rule (`reverseVisual`), with ASCII digits kept as a number (`ماده12` painted as `ماده21`) and every Mn/Me mark on its base. |
| `layout/kashida.go` | A tatweel written into `Text` never reaches a word painted from `GIDs`: only the width grew and the line opened a blank gap. Shaped and page-ordered words are skipped. |
| `layout/draw.go` | Justification slack was shared over every word boundary, including the zero-width cuts at a script or bidi boundary, pulling `(Know-How)،` apart while real spaces barely moved. Only boundaries with `SpaceAfter > 0` stretch. |
| `layout/paragraph_split.go` | The unstretched last line of a justified paragraph fell through to the default offset, so every justified Persian paragraph ended with a short line at the left margin. It now sits at the start edge — the right one — unless `text-align-last` says otherwise. |
| `layout/bidi.go` | `bidi.DefaultDirection(RightToLeft)` is an override in x/text, not a fallback: the embedding level is forced to 1 and P2/P3 never run. Resolving the paragraph from its first strong character disagreed with that ordering whenever a `dir="rtl"` paragraph opened with a Latin word — `NDA: متن` painted the colon at the far right and `NDA` at the far left. An explicit RTL base is now the paragraph direction; LTR still resolves from the text, as x/text offers no override there. |

The current branch also changes shared layout paths used by mixed LTR and RTL
text. The complete Go test suite passes.

## Original reading-order harness

Reading rendered bidirectional text to judge it does not work: whatever
displays the transcription reorders it a second time. Several confident
readings during this work were flatly contradicted by the glyph geometry.

`layout/rtl_reading_order_test.go` pins the behaviour to a browser instead.
Forty-two Persian lines, each with its expected reading order captured by
wrapping every character in a span, reading its on-screen x, and listing the
characters by descending x — the line in reading order out of a mature UAX #9
implementation. The test replays both halves of the pipeline and compares
codepoints, never an image.

It covers ZWNJ verbs and plurals, numerals opening a heading, thousands
separators, dates, percentages, parenthesised Latin, email addresses,
harakat, and bare arithmetic.

That harness earned its place twice: it found the last two defects, and it
caught a fix that regressed *English* punctuation — a trailing-neutral split
that applied to every paragraph and turned `Hello, Folio!` into
`Hello , Folio !` in the text stream, failing upstream's own `hello` and
`legal-numbering` examples. No amount of looking at Persian pages would have
surfaced that.

## Using the previously released tag

The module path is unchanged, so this drops in through a `replace`:

```
// go.mod
require github.com/carlos7ags/folio v0.10.1

replace github.com/carlos7ags/folio => github.com/aliamiirrriiii/folio v0.10.1-rtl.2
```

Arabic script needs a font that carries it — the standard PDF fonts do not.
Embed one with `@font-face` and point `Options.BaseFS` at the asset root, or
set `Options.FallbackFontPath`. If the font fails to load, Folio logs a
warning and carries on with the fallback face, and `splitTextByFont` then
splits every run at the WinAnsi boundary — which looks exactly like a bidi
bug. Set `Options.Logger` so that failure is visible.

## Contributing back

Two of these are general fixes with no RTL flavour in their cause and have
been offered upstream:

- the RTL table cell-x arithmetic
- the ToUnicode CMap collapsing a run onto one rune

The rest are proposed as a group, since they only make sense together.

## Licence

Apache 2.0, same as upstream, except the explicitly licensed BSD bidi core.
Copyright 2026 Carlos Munoz and the Folio Authors; modifications copyright
2026 Ali Pouladkhan. See `NOTICE` for changed files and `internal/bidi/LICENSE`
for the vendored core's license.
