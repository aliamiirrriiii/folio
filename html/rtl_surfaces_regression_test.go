package html

import (
	"strings"
	"testing"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

func rtlSurfaceNode(t *testing.T, src string, target atom.Atom) *html.Node {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var find func(*html.Node) *html.Node
	find = func(n *html.Node) *html.Node {
		if n.DataAtom == target {
			return n
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if found := find(child); found != nil {
				return found
			}
		}
		return nil
	}
	n := find(doc)
	if n == nil {
		t.Fatalf("missing %s in %s", target, src)
	}
	return n
}

func TestRTLSurfaceAutoUsesFirstStrongOutsideChildScopes(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		want          layout.Direction
	}{
		{"Persian", "۱۲۳ فارسی English", layout.DirectionRTL},
		{"Latin", "123 English فارسی", layout.DirectionLTR},
		{"nested Latin scope", `<span dir="ltr">English</span> فارسی`, layout.DirectionRTL},
		{"nested Persian scope", `<span dir="rtl">فارسی</span> English`, layout.DirectionLTR},
		{"bdi", `<bdi>English</bdi> فارسی`, layout.DirectionRTL},
		{"script", `<script>English</script> فارسی`, layout.DirectionRTL},
		{"style", `<style>English</style> فارسی`, layout.DirectionRTL},
		{"textarea", `<textarea>English</textarea> فارسی`, layout.DirectionRTL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := rtlSurfaceNode(t, `<div dir="auto" style="text-align:start">`+tc.content+`</div>`, atom.Div)
			c := &converter{}
			style := c.computeElementStyle(n, defaultStyle())
			if style.Direction != tc.want {
				t.Fatalf("direction %v, want %v", style.Direction, tc.want)
			}
			wantAlign := layout.AlignLeft
			if tc.want == layout.DirectionRTL {
				wantAlign = layout.AlignRight
			}
			if got := resolveTextAlign(style); got != wantAlign {
				t.Errorf("start alignment %v, want %v", got, wantAlign)
			}
		})
	}
}

func TestRTLSurfaceAutoHonorsCSSAndNeutralInheritance(t *testing.T) {
	c := &converter{}
	parent := defaultStyle()
	parent.Direction = layout.DirectionRTL
	n := rtlSurfaceNode(t, `<p dir="auto">123 (456)</p>`, atom.P)
	if got := c.computeElementStyle(n, parent).Direction; got != layout.DirectionRTL {
		t.Fatalf("neutral auto paragraph lost RTL inheritance: %v", got)
	}
	n = rtlSurfaceNode(t, `<p dir="auto" style="direction:ltr;text-align:start">فارسی</p>`, atom.P)
	style := c.computeElementStyle(n, parent)
	if style.Direction != layout.DirectionLTR || resolveTextAlign(style) != layout.AlignLeft {
		t.Fatalf("explicit CSS must win over auto detection: direction=%v align=%v", style.Direction, resolveTextAlign(style))
	}
}

func TestRTLSurfacePrePreservesFallbackDirectionAndWhitespace(t *testing.T) {
	face, err := font.LoadFont(resolveCJKFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	// This fixture verifies font selection only; glyph coverage is tested
	// separately by the Arabic shaping and rendering tests.
	fallback := font.NewEmbeddedFont(face)
	c := &converter{fallbackFontLoaded: true, fallbackFont: fallback}
	n := rtlSurfaceNode(t, "<pre>فارسی\tمتن\n\nABC  123</pre>", atom.Pre)
	style := defaultStyle()
	style.FontFamily, style.WhiteSpace, style.Direction = "courier", "pre", layout.DirectionRTL
	style.TextAlignKeyword, style.TextAlignSet = "start", true
	elems := c.convertPre(n, style)
	if len(elems) != 1 {
		t.Fatalf("pre elements: %d", len(elems))
	}
	div := elems[0].(*layout.Div)
	if len(div.Children()) != 3 {
		t.Fatalf("pre lost blank line: %d lines", len(div.Children()))
	}
	wantText := []string{"فارسی    متن", " ", "ABC  123"}
	for i, elem := range div.Children() {
		p := elem.(*layout.Paragraph)
		if p.Direction() != layout.DirectionRTL {
			t.Errorf("line %d lost RTL direction", i)
		}
		var text string
		for _, run := range p.Runs() {
			text += run.Text
			if !font.CanEncodeWinAnsi(run.Text) && run.Embedded != fallback {
				t.Errorf("Persian pre run lacks configured fallback: %+v", run)
			}
		}
		if text != wantText[i] {
			t.Errorf("line %d text %q, want %q", i, text, wantText[i])
		}
	}
}

func TestRTLSurfaceMarginFontFallbackIncludesExplicitStandardFonts(t *testing.T) {
	face, err := font.LoadFont(resolveCJKFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	fallback := font.NewEmbeddedFont(face)
	c := &converter{fallbackFontLoaded: true, fallbackFont: fallback}
	for _, box := range []MarginBoxContent{
		{Content: "صفحه ۱"},
		{Content: "صفحه ۱", FontFamily: "helvetica"},
		{Content: "صفحه ۱", FontWeight: 700},
	} {
		std, embedded := c.resolveMarginBoxFont(box, nil)
		if std != nil || embedded != fallback {
			t.Errorf("Persian margin box %+v: standard=%v embedded=%p, want fallback=%p", box, std, embedded, fallback)
		}
	}
	std, embedded := c.resolveMarginBoxFont(MarginBoxContent{Content: "Page 1", FontFamily: "courier"}, nil)
	if std == nil || embedded != nil {
		t.Fatal("Latin margin font should keep its explicit standard face")
	}
	body := font.NewEmbeddedFont(face)
	_, embedded = c.resolveMarginBoxFont(MarginBoxContent{Content: "صفحه ۱"}, body)
	if embedded != body {
		t.Fatal("implicit margin font must preserve the body embedded face")
	}
}
