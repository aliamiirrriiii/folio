# Full Unicode bidi levels

`core.go` and `bracket.go` are copied unchanged from
`golang.org/x/text v0.38.0`, `unicode/bidi`, distributed under the BSD license
in `LICENSE`. Their original copyright notices are preserved. The upstream
core is a port of the Unicode Java reference implementation.

`resolve.go` bridges the existing x/text Unicode-property tables and exposes
both embedding levels and the complete UAX #9 L2 visual permutation. It also
supplies canonical opening-bracket identifiers for both sides of a pair,
as required by BD16; the public x/text Paragraph supplies unequal identifiers
for opening and closing brackets. Unicode-equivalent angle brackets are
canonicalized before pairing.

The public x/text Ordering API groups adjacent characters only by level parity
and discards the full nesting levels. Sorting or reversing those runs cannot
correctly order nested RTL text containing LTR islands, isolates, or overrides.
The Folio layout adapter consumes this package's full permutation for both
painted text and inter-word spaces. Controls affect layout without becoming
painted anchors. Combining marks remain with their bases. Arabic text under an LTR override is
reshaped for its overridden joining direction, and RTL-overridden digits are
reordered without disturbing ordinary LTR numeric runs.

## Verification

The layout regression fixtures include Chromium-reference nested direction,
isolation, and override cases, plus actual PDF paint-command assertions.
The Unicode 17.0.0 BidiCharacterTest corpus passed all **91,707** cases for
resolved paragraph direction, embedding levels, and visual permutation.
That corpus checks the algorithm through L2; shaping and glyph positioning
are separately tested and visually inspected at the PDF layer.

To repeat the standards check, download the official corpus outside the
repository, then run:

```sh
curl -fL https://www.unicode.org/Public/17.0.0/ucd/BidiCharacterTest.txt -o /tmp/BidiCharacterTest.txt
go test -v ./internal/bidi -run TestUnicodeCharacterConformance -args -bidi-corpus=/tmp/BidiCharacterTest.txt
```

Source: https://cs.opensource.google/go/x/text/+/refs/tags/v0.38.0:unicode/bidi/
Standard and corpus: https://www.unicode.org/reports/tr9/
