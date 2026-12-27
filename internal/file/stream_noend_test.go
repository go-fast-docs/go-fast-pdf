// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"testing"
)

// A stream with a /Length inside the file, no endstream where it ends
// and none after it (a file cut off, or a keyword left out) is read as
// long as its /Length says. Nothing said so.
func TestStreamWithoutEndstream(t *testing.T) {
	const want = "some streams are not followed by an endstream keyword, where their /Length says they end or anywhere after; they were read as long as their /Length says"
	const body = "BT (the content) Tj ET"
	f := lengthDoc(t, fmt.Sprintf("/Length %d", len(body)), body, false)
	if got := content(t, f, 0); got != body {
		t.Errorf("content %q, want %q", got, body)
	}
	if got := repairs(t, f); len(got) != 1 || got[0] != want {
		t.Errorf("input.repaired %q, want %q", got, want)
	}
	// With the keyword, nothing is said.
	f = lengthDoc(t, fmt.Sprintf("/Length %d", len(body)), body, true)
	if got := repairs(t, f); content(t, f, 0) != body || len(got) != 0 {
		t.Errorf("with endstream: input.repaired %q", got)
	}
}
