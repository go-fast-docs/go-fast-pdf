// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import "testing"

// The row of a mask for a row of its image is y*height/h, and both the
// image and the mask can be 1<<20 high: on a system of 32 bits the
// product was more than an int holds, and the row a negative number, out
// of range.
func TestMaskRowOfATallImage(t *testing.T) {
	for _, c := range [][4]int{{2048, 1 << 20, 1 << 20, 2048}, {1<<20 - 1, 1 << 20, 1 << 20, 1<<20 - 1}, {5, 3, 10, 1}, {0, 7, 9, 0}} {
		if got := scaled(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("scaled(%d, %d, %d) = %d, want %d", c[0], c[1], c[2], got, c[3])
		}
	}
}
