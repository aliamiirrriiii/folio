package html

import (
	"testing"

	"github.com/carlos7ags/folio/font"
	"github.com/carlos7ags/folio/layout"
)

func TestRTLFallbackPreservesBoldWhileLatinKeepsAuthorFamily(t *testing.T) {
	face, err := font.LoadFont(resolveCJKFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	regular, bold := font.NewEmbeddedFont(face), font.NewEmbeddedFont(face)
	c := &converter{fallbackFontLoaded: true, fallbackFont: regular,
		embeddedFonts: map[string]*font.EmbeddedFont{
			"fallback|400|normal": regular, "fallback|700|normal": bold,
		}}
	style := defaultStyle()
	style.FontFamily, style.FontWeight = "courier", 700
	runs := c.splitTextByFont("فارسی ABC", style)
	if len(runs) != 2 || runs[0].Embedded != bold {
		t.Fatalf("Persian bold run must use fallback bold sibling: %+v", runs)
	}
	if runs[1].Font == nil || runs[1].Font.Name() != "Courier-Bold" || runs[1].Embedded != nil {
		t.Fatalf("author Latin font must remain Courier-Bold: %+v", runs[1])
	}
	style.FontWeight = 400
	if got := c.getFallbackFontForStyle(style); got != regular {
		t.Fatal("regular fallback changed weight")
	}
	style.FontWeight, style.FontStyle = 700, "italic"
	if got := c.getFallbackFontForStyle(style); got != bold {
		t.Fatal("missing italic sibling should retain the requested bold weight")
	}
	custom := font.NewEmbeddedFont(face)
	c.embeddedFonts["custom|700|normal"] = custom
	style.FontFamily, style.FontStyle = "custom", "normal"
	_, selected := c.resolveFontForText(style, "فارسی")
	if selected != custom {
		t.Fatal("explicit embedded font family must take precedence over fallback")
	}
}

func TestRTLFallbackWithoutDeclaredSiblingsKeepsConfiguredFace(t *testing.T) {
	face, err := font.LoadFont(resolveCJKFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	regular := font.NewEmbeddedFont(face)
	c := &converter{fallbackFontLoaded: true, fallbackFont: regular}
	style := defaultStyle()
	style.FontWeight = 700
	if got := c.getFallbackFontForStyle(style); got != regular {
		t.Fatal("absence of declared variants must preserve the configured fallback")
	}
}

func TestRTLIsolateWithAutomaticDirectionUsesFSI(t *testing.T) {
	got := applyUnicodeBidi("فارسی", computedStyle{UnicodeBidi: "isolate", Direction: layout.DirectionAuto})
	if got != "\u2068فارسی\u2069" {
		t.Fatalf("auto isolate must use FSI/PDI: %q", got)
	}
}
