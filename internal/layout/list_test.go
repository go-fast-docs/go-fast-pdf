// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"strings"
	"testing"
)

func TestListMarker(t *testing.T) {
	for text, want := range map[string]string{
		"• First item":          "•|First item|false",
		"•\tTabbed item":        "•|Tabbed item|false",
		"\uf0b7 Symbol bullet":  "\uf0b7|Symbol bullet|false",
		"- A dash item":         "-|A dash item|false",
		"1. Numbered":           "1.|Numbered|true",
		"12) Numbered":          "12)|Numbered|true",
		"(3) In brackets":       "(3)|In brackets|true",
		"a. Lettered":           "a.|Lettered|true",
		"b) Lettered":           "b)|Lettered|true",
		"(A) Capital":           "(A)|Capital|true",
		"A) Capital":            "A)|Capital|true",
		"[12] A. Author":        "[12]|A. Author|true",
		"[a] A note":            "",
		"[2011] A year":         "",
		"[12]":                  "",
		"[12], and":             "",
		"iv. Roman":             "iv.|Roman|true",
		"(iv) Roman":            "(iv)|Roman|true",
		"4.2.1 The Contractor":  "4.2.1|The Contractor|true",
		"4.2. The Contractor":   "4.2.|The Contractor|true",
		"3.5 million people":    "",
		"2001. The year":        "",
		"J. Smith said":         "",
		"- 5 degrees":           "",
		"— which is":            "",
		"* A note":              "",
		"\uf8eb bracket piece":  "",
		"- production\t656.3":   "",
		"6. Options\t. . . 6-1": "",
		"Text without a marker": "",
		// Spaces outside ASCII after the marker are not the item's text
		// (found by FuzzOpen: an item that started with U+00A0).
		"1. \u00a0First":           "1.|First|true",
		"(a)\t\u2003Second":        "(a)|Second|true",
		"\u2022 \u00a0\u3000Third": "\u2022|Third|false",
		"1. \u00a0":                "",
		"1.":                       "",
		"•":                        "",
		"1.Numbered":               "",
	} {
		marker, rest, ordered, ok := ListMarker(text)
		got := ""
		if ok {
			got = marker + "|" + rest + "|" + map[bool]string{true: "true", false: "false"}[ordered]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// The marker of a text known to be an item: also a capital letter or a
// capital Roman number before a full stop, and whatever tabs follow.
func TestItemMarker(t *testing.T) {
	for text, want := range map[string]string{
		"1. Numbered":           "1.|Numbered|true",
		"C. BCRA, which":        "C.|BCRA, which|true",
		"IV. Fourth":            "IV.|Fourth|true",
		"III.\tThe Ability":     "III.|The Ability|true",
		"- production\t656.3":   "-|production\t656.3|false",
		"6. Options\t. . . 6-1": "6.|Options\t. . . 6-1|true",
		"VIX. Letters of Roman": "VIX.|Letters of Roman|true",
		"IVXIVX. Too long":      "",
		". A full stop":         "",
		"Text without a marker": "",
		"3.5 million people":    "",
	} {
		marker, rest, ordered, ok := ItemMarker(text)
		got := ""
		if ok {
			got = marker + "|" + rest + "|" + map[bool]string{true: "true", false: "false"}[ordered]
		}
		if got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	// A list found by its markers is read as before.
	if _, _, _, ok := ListMarker("C. BCRA, which"); ok {
		t.Error("ListMarker reads a capital before a full stop")
	}
}

// A marker that counts is of a list when the next or the one before it, in
// the same form, is on the page; by itself it can be one before a letter.
func TestMarkers(t *testing.T) {
	for _, c := range []struct {
		on           string // the markers of the page
		marker, rest string
		counts, item bool
	}{
		{"1. 2.", "2.", "2010", true, true},
		{"1. 2.", "1.", "2010", true, true},
		{"1. 3.", "3.", "Text", false, true},
		{"1. 3.", "3.", "2010", false, false},
		{"2. 2.", "2.", "2010", false, false},
		{"1. (2) 3)", "(2)", "2010", false, false}, // another form
		{"(515) (802)", "(515)", "281-8373", false, false},
		{"(9) (10)", "(10)", "2010", true, true},
		{"0. 1.", "0.", "2010", true, true},
		{"998. 999.", "999.", "2010", true, true},
		{"(a) (b)", "(b)", "“Quoted”", true, true},
		{"(A) (b)", "(b)", "“Quoted”", false, false},
		{"(A) (B)", "(A)", "“Quoted”", true, true},
		{"h. i.", "i.", "2010", true, true},  // the letter
		{"i. ii.", "i.", "2010", true, true}, // the Roman number
		{"iii) iv)", "iv)", "2010", true, true},
		{"iv. v.", "v.", "2010", true, true},
		{"viii. ix. x.", "ix.", "2010", true, true},
		{"xxxxx.", "xxxxx.", "2010", false, false},
		{"z. A) 999)", "z.", "2010", false, false}, // the ends of the kinds do not meet
		{"4.2.1", "4.2.1", "2010", true, true},
		{"v.", "v.", "Brown", false, true},
		{"[1] [2]", "[2]", "2010", true, true},
		{"[1] [3]", "[3]", "Author", false, false}, // never by itself
		{"(1) 2. 3)", "[2]", "Author", false, false},
		{"v.", "v.", ")", false, false},
		{"1.", "1.", "", false, false},
	} {
		var m Markers
		for s := range strings.FieldsSeq(c.on) {
			m.Add(s)
		}
		if counts, item := m.Counts(c.marker), m.Item(c.marker, c.rest); counts != c.counts || item != c.item {
			t.Errorf("%q before %q on a page with %s: counts %v, item %v; want %v, %v", c.marker, c.rest, c.on, counts, item, c.counts, c.item)
		}
	}
	// No two markers of different kinds are next to each other.
	for _, form := range [...]string{"(%s)", "%s)", "%s.", "[%s]"} {
		var m Markers
		for _, s := range []string{"0", "999", "a", "z", "i", "xxxxx"} {
			m.Add(strings.Replace(form, "%s", s, 1))
		}
		if form != "%s." {
			m.Add(strings.Replace(form, "%s", "A", 1))
			m.Add(strings.Replace(form, "%s", "Z", 1))
		}
		for _, s := range []string{"0", "999", "a", "z", "xxxxx"} {
			if marker := strings.Replace(form, "%s", s, 1); m.Counts(marker) {
				t.Errorf("%q counts on from a marker of another kind", marker)
			}
		}
	}
}
