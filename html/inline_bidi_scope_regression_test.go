// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0
package html

import (
	"github.com/carlos7ags/folio/layout"
	"strings"
	"testing"
)

func TestInlineBidiScopesSpanStyledChildren(t *testing.T) {
	for _, tc := range []struct{ markup, want string }{
		{`<bdi dir="ltr">ABC <b>123</b></bdi>`, "\u2066ABC 123\u2069"},
		{`<bdo dir="rtl">ABC <b>123</b></bdo>`, "\u202eABC 123\u202c"},
		{`<span dir="ltr">ABC <b>123</b></span>`, "\u2066ABC 123\u2069"},
		{`<span style="direction:rtl;unicode-bidi:bidi-override">ABC <b>123</b></span>`, "\u202eABC 123\u202c"},
	} {
		elems, err := Convert(`<p>before `+tc.markup+` after</p>`, nil)
		if err != nil {
			t.Fatal(err)
		}
		p, ok := elems[0].(*layout.Paragraph)
		if !ok {
			t.Fatalf("paragraph = %T", elems[0])
		}
		var text strings.Builder
		for _, run := range p.Runs() {
			text.WriteString(run.Text)
		}
		if got := text.String(); got != "before "+tc.want+" after" {
			t.Errorf("%s => %q", tc.markup, got)
		}
	}
}
