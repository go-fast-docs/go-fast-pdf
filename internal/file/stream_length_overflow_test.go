// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// A /Length that, added to where the stream begins, is more than the
// greatest integer was taken for a length inside the file: the sum is a
// negative number. The reader then looked for endstream at that
// position and went out of the file's bytes, a panic. Such a length is
// past the end of the file, and the stream is ended by its keyword.
func TestStreamLengthNearTheGreatestInteger(t *testing.T) {
	for _, length := range []int64{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64 - 40, math.MaxInt64 / 2, math.MaxInt32, math.MaxInt32 + 1, math.MaxUint32} {
		f := lengthDoc(t, fmt.Sprintf("/Length %d", length), "BT (as written) Tj ET", true)
		if got := content(t, f, 0); got != "BT (as written) Tj ET" {
			t.Errorf("/Length %d: content %q", length, got)
		}
		if got := repairs(t, f); len(got) != 1 || !strings.Contains(got[0], "wrong or missing /Length") {
			t.Errorf("/Length %d: %q", length, got)
		}
	}
}

// The same in an object stream of a file read by scanning, which is
// decoded while the file is opened: the file is read, and its page.
func TestObjectStreamLengthNearTheGreatestInteger(t *testing.T) {
	data := noXRef("14 0 obj\n<< /Type /ObjStm /N 1 /First 5 /Length 9223372036854775807 >>\nstream\n15 0 (in the stream)\nendstream\nendobj\n")
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if got := content(t, f, 0); got != "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET" {
		t.Errorf("content %q", got)
	}
	if got := string(f.Object(15).Data); got != "in the stream" {
		t.Errorf("object 15 of the object stream is %q", got)
	}
}
