// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import "testing"

func TestEndsSentence(t *testing.T) {
	for s, want := range map[string]bool{
		"The first paragraph ends here.": true,
		"Is it over?":                    true,
		"Quelle surprise !":              true, // French spacing
		"« C’est fini. »":                true,
		"He said, “that is all.”":        true,
		"(see the annex.)":               true,
		"The items are these:":           true,
		"one item;":                      true,
		"文が終わる。":                         true,
		"هل انتهى؟":                      true,
		"वाक्य समाप्त हुआ।": true,
		"outside the first":                  false,
		"A. L. Compere; W. L. Griffith; and": false,
		"Communications Director":            false,
		"three, four,":                       false,
		"…":                                  false,
		"":                                   false,
		"   ":                                false,
	} {
		if got := endsSentence([]byte(s)); got != want {
			t.Errorf("endsSentence(%q) = %v, want %v", s, got, want)
		}
	}
}
