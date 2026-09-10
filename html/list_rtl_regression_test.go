// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0

package html

import (
	"regexp"
	"strconv"
	"testing"
)

func TestNestedListDirectionInheritanceAndOverride(t *testing.T) {
	for _, tc := range []struct {
		name, attrs string
		wantRTL     bool
	}{
		{"inherited", "", true},
		{"explicit-ltr", `dir="ltr"`, false},
		{"css-ltr", `style="direction:ltr"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			elems, err := Convert(`<ol dir="rtl"><li>parent<ol `+tc.attrs+`><li>child</li></ol></li></ol>`, nil)
			if err != nil {
				t.Fatal(err)
			}
			stream := renderStreamText(t, elems)
			matches := regexp.MustCompile(`([-0-9.]+) [-0-9.]+ Td\s+\(1\.\) Tj`).FindAllStringSubmatch(stream, -1)
			if len(matches) != 2 {
				t.Fatalf("want two ordered markers, got %d:\n%s", len(matches), stream)
			}
			parentX, _ := strconv.ParseFloat(matches[0][1], 64)
			childX, _ := strconv.ParseFloat(matches[1][1], 64)
			if tc.wantRTL {
				if parentX-childX < 17.9 || parentX-childX > 18.1 {
					t.Fatalf("nested RTL marker must indent left by 18pt: parent=%v child=%v", parentX, childX)
				}
			} else if childX >= parentX/2 {
				t.Fatalf("explicit nested LTR marker must be near the left edge: parent=%v child=%v", parentX, childX)
			}
		})
	}
}
