// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import "testing"

func TestHasName(t *testing.T) {
	for raw, want := range map[string]bool{
		"<< /Type /Pagination /Subtype /Header >>": true,
		"<</Type/Pagination/Subtype/Footer>>":      true,
		"/Type /Pagination":                        true,
		"<< /Type /PaginationX >>":                 false,
		"<< /Type /Layout >>":                      false,
		"<< /Alt (Pagination) >>":                  false,
		"":                                         false,
	} {
		if got := hasName([]byte(raw), "Pagination"); got != want {
			t.Errorf("hasName(%q) = %v, want %v", raw, got, want)
		}
	}
}
