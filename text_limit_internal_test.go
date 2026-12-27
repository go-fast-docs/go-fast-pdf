// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"bytes"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The bound on the outline and on the text of one page before it is laid
// out, and the budget of a page read by itself, are the limit on text of
// the document, which grows with the size of the file where the caller
// set none.
func TestTextLimitOfAPageGrowsWithTheFile(t *testing.T) {
	// With no cross-reference table the objects are found by a scan.
	data := append([]byte("%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n"+
		"2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n"+
		"3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 100 100]>>endobj\n"+
		"trailer<</Root 1 0 R>>\n"), bytes.Repeat([]byte("% padding\n"), 1<<17)...)
	for _, c := range []struct{ set, want int64 }{
		{0, 256<<20 + 8*int64(len(data))},
		{1000, 1000},
	} {
		f, err := OpenBytes(data, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: c.set}})
		if err != nil {
			t.Fatal(err)
		}
		if got := f.newState().text.Left(); f.textLimit != c.want || got != c.want {
			t.Errorf("with MaxTextBytes %d: a limit of %d, and %d for a page read by itself, want %d", c.set, f.textLimit, got, c.want)
		}
	}
}
