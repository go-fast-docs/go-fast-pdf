// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import "testing"

// The declarations of a part count once however often it is read: one
// that lies after every one counted so far is counted, and of two counts
// of a part made apart the one that reached further stands.
func TestDoctypesCountAPartOnce(t *testing.T) {
	var d Doctypes
	for range 2 { // the part read twice
		for _, at := range []int64{10, 40, 90} {
			d.note("a", at)
		}
	}
	d.note("b", 5)
	if d["a"] != (DoctypeCount{N: 3, Last: 90}) || d.Total() != 4 || len(d) != 2 {
		t.Errorf("counted %v", d)
	}
	// A page that read less of the part, and one that read more.
	var all Doctypes
	all.Merge(d)
	all.Merge(Doctypes{"a": {N: 2, Last: 40}})
	if all["a"].N != 3 {
		t.Errorf("merged with a shorter reading: %v", all)
	}
	all.Merge(Doctypes{"a": {N: 5, Last: 200}, "c": {N: 1, Last: 7}})
	if all["a"].N != 5 || all.Total() != 7 {
		t.Errorf("merged with a longer reading: %v", all)
	}
	if d["a"].N != 3 {
		t.Errorf("the count merged from was changed: %v", d)
	}
}
