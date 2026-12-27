// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"fmt"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestInked: Content.Inked is set on no page with a run that has no ink, and
// on every page of ordinary text.
func TestInked(t *testing.T) {
	for _, c := range []struct {
		content string
		want    bool
	}{
		{"BT /F1 12 Tf 72 700 Td 3 Tr (a) Tj ET", false},
		{"BT /F1 12 Tf 72 700 Td (a) Tj ET", true},
		{"BT /F1 12 Tf 72 700 Td (a) Tj 0 -20 Td 3 Tr (b) Tj 0 Tr 0 -20 Td (c) Tj ET", false},
		{"BT /F1 12 Tf 72 700 Td 7 Tr (a) Tj ET", false},
		{"/Off gs BT /F1 12 Tf 72 700 Td (a) Tj ET", false},
		{"BT /F1 12 Tf 72 700 Td 1 Tr (a) Tj ET", true},
		{"", true},
	} {
		b := pdftest.New()
		font := b.Add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
		doc := pdftest.Doc(pdftest.DocOptions{Base: b}, pdftest.PageSpec{Content: c.content,
			Resources: fmt.Sprintf("/Font << /F1 %d 0 R >> /ExtGState << /Off << /ca 0 >> >>", font)})
		inked, noInk := false, false
		extractAll(t, open(t, doc.Bytes(), file.Limits{}), Options{Use: func(c *Content) {
			inked = c.Inked
			for i := range c.Runs {
				noInk = noInk || c.Runs[i].NoInk()
			}
		}})
		if inked != c.want || noInk && inked {
			t.Errorf("%q: Inked %v, want %v; a run without ink: %v", c.content, inked, c.want, noInk)
		}
	}
}
