// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package font

import "testing"

// Offsets and lengths of a font program are 31 bits of the file, and
// were added to others before they were compared with the length of the
// program: on a system of 32 bits the sum is a negative number, the
// comparison passed, and the slice was out of range. These pass on a
// system of 64 bits with or without the fix; the tests of GOARCH=386 are
// where they failed.
func TestTableOffsetsNearTheGreatestInt(t *testing.T) {
	// A collection whose first font is at 0x7FFFFFF4.
	ttc := []byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x7F\xFF\xFF\xF4")
	if f := NewFace(ttc, 0); f != nil {
		t.Errorf("a face of a collection whose font is past the data: %+v", f)
	}
	for _, at := range []int{0x7FFFFFF4, 0x7FFFFFFF} {
		if tablesPast(ttc, at) {
			t.Errorf("tablesPast(%#x)", at)
		}
		if got := sfntTablesAt(ttc, at); got != nil {
			t.Errorf("sfntTablesAt(%#x) = %v", at, got)
		}
	}
	// A table at 12 that says it is 0x7FFFFFFF long: what there is of it.
	sfnt := []byte("\x00\x01\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00" + "head" + "\x00\x00\x00\x00" + "\x00\x00\x00\x0C" + "\x7F\xFF\xFF\xFF")
	if got := sfntTables(sfnt)["head"]; len(got) != len(sfnt)-12 {
		t.Errorf("sfntTables: head of %d bytes, want %d", len(got), len(sfnt)-12)
	}
	// The same in a collection.
	both := append([]byte("ttcf\x00\x01\x00\x00\x00\x00\x00\x01\x00\x00\x00\x10"), sfnt...)
	both[16+12+8+3] = 0x10
	if got := sfntTablesAt(both, 16)["head"]; len(got) != len(both)-16 {
		t.Errorf("sfntTablesAt: head of %d bytes, want %d", len(got), len(both)-16)
	}
}
