// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import "testing"

// The field Limits.MaxDecodedBytes is named where it set the limit that
// the page has used, and not where the limit of every page did: raising
// the field would read no more of that page.
func TestLimitNamesItsField(t *testing.T) {
	for limit, want := range map[int64]string{
		-1:                 "nothing is left of the limit on decoded bytes (Limits.MaxDecodedBytes)",
		30000:              "the page has used the 30000 bytes of its limit on decoded bytes (Limits.MaxDecodedBytes)",
		MaxPageDecoded - 1: "the page has used the 536870911 bytes of its limit on decoded bytes (Limits.MaxDecodedBytes)",
		MaxPageDecoded:     "the page has used the 536870912 bytes of its limit on decoded bytes",
	} {
		in := &interp{opts: Options{MaxDecodedBytes: limit}}
		if got := in.usedUp(); got != want {
			t.Errorf("limit %d: %q, want %q", limit, got, want)
		}
	}
}
