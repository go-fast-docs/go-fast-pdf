// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"testing"
)

// What two counts have both counted by the same id is counted once
// when one is added to the other: an object that two pages read, each
// with a count of its own, is one object, as it is when one count reads
// both pages. It was counted twice, so the numbers of a message depended
// on how the pages were divided among the workers.
func TestCutsAddAllCountsAnIDOnce(t *testing.T) {
	b := &Bound{Key: "test", Message: func(n, bytes int64) string { return fmt.Sprintf("%d things, %d bytes", n, bytes) }}
	said := func(c *Cuts) string {
		w := c.Warnings()
		if len(w) != 1 {
			t.Fatalf("%d warnings, want 1", len(w))
		}
		return w[0].Message
	}

	var one Cuts
	one.AddOnce(b, "2", 1, 3)
	one.AddOnce(b, "5", 1, 20)
	one.AddOnce(b, "2", 1, 3)
	one.Add(b, 2, 100)

	// The same, counted by two and joined; and joined a second time.
	var first, second, joined Cuts
	first.AddOnce(b, "2", 1, 3)
	first.Add(b, 2, 100)
	second.AddOnce(b, "5", 1, 20)
	second.AddOnce(b, "2", 1, 3)
	joined.AddAll(&first)
	joined.AddAll(&second)
	if got, want := said(&joined), said(&one); got != want {
		t.Errorf("counted by two and joined: %q; counted by one: %q", got, want)
	}
	if got, want := said(&one), "4 things, 123 bytes"; got != want {
		t.Errorf("counted by one: %q, want %q", got, want)
	}
	var again Cuts
	again.AddAll(&second)
	again.AddAll(&second)
	if got, want := said(&again), "2 things, 23 bytes"; got != want {
		t.Errorf("the same count added twice: %q, want %q", got, want)
	}
}
