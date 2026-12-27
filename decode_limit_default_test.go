// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"context"
	"math"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The default limit on decoded bytes (Limits.MaxDecodedBytes) grows with
// the size of the file, 1 GiB and 8 times its bytes, in the opening of
// the file and in a reading of it. One that is set is used as it is, a
// negative one is none, and a document embedded in another has no more
// than that has left.
func TestDecodeLimitGrowsWithTheFile(t *testing.T) {
	for _, c := range []struct{ size, want int64 }{
		{-1, 1 << 30}, {0, 1 << 30}, {1, 1<<30 + 8}, {400 << 20, 1<<30 + 3200<<20},
		{(math.MaxInt64 - 1<<30) / 8, 1<<30 + (math.MaxInt64-1<<30)/8*8},
		{(math.MaxInt64-1<<30)/8 + 1, math.MaxInt64}, {math.MaxInt64, math.MaxInt64},
	} {
		if got := defaultDecoded(c.size); got != c.want {
			t.Errorf("a file of %d bytes: %d, want %d", c.size, got, c.want)
		}
	}
	// With no cross-reference table the objects are found by a scan.
	data := append([]byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n"+
		"2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n"+
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]>>endobj\n"+
		"trailer<</Root 1 0 R>>\n"), bytes.Repeat([]byte("% padding\n"), 1<<17)...)
	for _, c := range []struct{ set, want int64 }{
		{0, 1<<30 + 8*int64(len(data))}, {5000, 5000}, {-1, math.MaxInt64},
	} {
		f, err := OpenBytes(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: c.set}})
		if err != nil {
			t.Fatal(err)
		}
		if _, st := f.begin(context.Background()); f.budget != c.want || st.dec.Left() != c.want {
			t.Errorf("with MaxDecodedBytes %d: a limit of %d, and %d for a reading, want %d", c.set, f.budget, st.dec.Left(), c.want)
		}
		ctx, _ := gofastcore.WithDecodeBudget(context.Background(), gofastcore.Limits{MaxDecodedBytes: 2000}, 0)
		if _, st := f.begin(ctx); st.dec.Left() != 2000 {
			t.Errorf("with MaxDecodedBytes %d, in a document that has 2000 left: %d", c.set, st.dec.Left())
		}
	}
}
