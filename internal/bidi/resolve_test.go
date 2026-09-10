// Copyright 2026 Carlos Munoz and the Folio Authors
// SPDX-License-Identifier: Apache-2.0
package bidi

import (
	"bufio"
	"flag"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

var corpusPath = flag.String("bidi-corpus", "", "path to Unicode BidiCharacterTest.txt")

func TestUnicodeCharacterConformance(t *testing.T) {
	if *corpusPath == "" {
		t.Skip("pass -bidi-corpus to run the official Unicode corpus")
	}
	file, err := os.Open(*corpusPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	scan := bufio.NewScanner(file)
	scan.Buffer(make([]byte, 4096), 4<<20)
	count := 0
	for scan.Scan() {
		line := strings.TrimSpace(strings.SplitN(scan.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) < 5 {
			t.Fatal("invalid corpus line")
		}
		var runes []rune
		for _, hex := range strings.Fields(fields[0]) {
			v, e := strconv.ParseInt(hex, 16, 32)
			if e != nil {
				t.Fatal(e)
			}
			runes = append(runes, rune(v))
		}
		base, _ := strconv.Atoi(strings.TrimSpace(fields[1]))
		if base == 2 {
			base = -1
		}
		wantBase, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
		order, levels, gotBase, e := Resolve(runes, base)
		if e != nil {
			t.Fatal(e)
		}
		levelsWant := strings.Fields(fields[3])
		keep := make(map[int]bool)
		for i, w := range levelsWant {
			if w == "x" {
				continue
			}
			keep[i] = true
			v, _ := strconv.Atoi(w)
			if levels[i] != v {
				t.Fatalf("case %d %q: level %d=%d, want %d", count, string(runes), i, levels[i], v)
			}
		}
		var filtered, want []int
		for _, i := range order {
			if keep[i] {
				filtered = append(filtered, i)
			}
		}
		for _, w := range strings.Fields(fields[4]) {
			v, _ := strconv.Atoi(w)
			want = append(want, v)
		}
		if gotBase != wantBase || !reflect.DeepEqual(filtered, want) {
			t.Fatalf("case %d %q: base %d order %v, want base %d order %v", count, string(runes), gotBase, filtered, wantBase, want)
		}
		count++
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("passed %d official Unicode bidi character cases", count)
}
