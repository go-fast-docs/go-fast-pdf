// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// TestControlsCountedOnce checks that each control character of a page
// is counted once in its warning, whether the lines it is in are weighed
// as a table and found to be none (two columns of prose), or make a
// table, however it is found. A ToUnicode map says ~ is BEL. On the
// main branch the columns of prose said 2 and the table between level
// rules 3.
func TestControlsCountedOnce(t *testing.T) {
	cmap := "1 begincodespacerange <00> <FF> endcodespacerange 1 beginbfchar <7E> <0007> endbfchar"
	count := func(t *testing.T, lines []textLine) string {
		t.Helper()
		d := synthDoc{
			Objects: []string{pdftest.Stream("", cmap)},
			Font:    "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /ToUnicode 1 0 R >>",
			Pages:   []synthPage{{Content: draw(10, lines...)}},
		}
		w, _ := warning(mustExtract(t, d.bytes(), nil).Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs)
		return w.Message
	}
	const one = "1 characters on the page are control characters and appear as U+FFFD"
	t.Run("two columns of prose", func(t *testing.T) {
		left := cat(stack(72, 700, 12, paraA...), stack(72, 650, 12, paraB...))
		c := []string{paraC[0], "send their~remarks in writing", paraC[2]}
		right := cat(stack(320, 700, 12, c...), stack(320, 650, 12, paraA...))
		if got := count(t, cat(left, right)); got != one {
			t.Errorf("got %q, want %q", got, one)
		}
	})
	t.Run("a table", func(t *testing.T) {
		table := cat(
			stack(72, 700, 14, "Region", "North", "South", "East", "West"),
			stack(250, 700, 14, "Sales", "12.5", "8.0", "4~1", "7.25"),
			stack(400, 700, 14, "Staff", "140", "97", "31", "66"),
		)
		d := synthDoc{
			Objects: []string{pdftest.Stream("", cmap)},
			Font:    "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /ToUnicode 1 0 R >>",
			Pages:   []synthPage{{Content: draw(10, table...)}},
		}
		tables := 0
		for _, bl := range mustExtract(t, d.bytes(), nil).Parts[0].Blocks {
			if bl.Kind == gofastcore.KindTable {
				tables++
			}
		}
		if tables != 1 {
			t.Fatalf("%d tables, want 1", tables)
		}
		if got := count(t, table); got != one {
			t.Errorf("got %q, want %q", got, one)
		}
	})
	t.Run("a table drawn with rules", func(t *testing.T) {
		grid := "0.5 w 72 700 m 400 700 l S 72 680 m 400 680 l S 72 660 m 400 660 l S 72 640 m 400 640 l S " +
			"72 700 m 72 640 l S 200 700 m 200 640 l S 300 700 m 300 640 l S 400 700 m 400 640 l S " +
			"BT /F1 10 Tf 76 688 Td (Region) Tj 128 0 Td (Sales) Tj 100 0 Td (Staff) Tj ET " +
			"BT /F1 10 Tf 76 668 Td (North) Tj 128 0 Td (12.5) Tj 100 0 Td (140) Tj ET " +
			"BT /F1 10 Tf 76 648 Td (South) Tj 128 0 Td (8~0) Tj 100 0 Td (97) Tj ET"
		d := synthDoc{
			Objects: []string{pdftest.Stream("", cmap)},
			Font:    "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /ToUnicode 1 0 R >>",
			Pages:   []synthPage{{Content: grid}},
		}
		doc := mustExtract(t, d.bytes(), nil)
		tables := 0
		for _, bl := range doc.Parts[0].Blocks {
			if bl.Kind == gofastcore.KindTable {
				tables++
			}
		}
		if tables != 1 {
			t.Fatalf("%d tables, want 1", tables)
		}
		if w, _ := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); w.Message != one {
			t.Errorf("got %q, want %q", w.Message, one)
		}
	})
	t.Run("a table between level rules", func(t *testing.T) {
		content := "0.5 w 72 720 m 400 720 l S 72 702 m 400 702 l S 72 630 m 400 630 l S " +
			"BT /F1 10 Tf 76 708 Td (Region) Tj 160 0 Td (Sales) Tj 120 0 Td (Staff) Tj ET " +
			"BT /F1 10 Tf 76 688 Td (North) Tj 160 0 Td (12.5) Tj 120 0 Td (140) Tj ET " +
			"BT /F1 10 Tf 76 674 Td (South) Tj 160 0 Td (8~0) Tj 120 0 Td (97) Tj ET " +
			"BT /F1 10 Tf 76 660 Td (East) Tj 160 0 Td (4.1) Tj 120 0 Td (31) Tj ET " +
			"BT /F1 10 Tf 76 646 Td (West) Tj 160 0 Td (7.25) Tj 120 0 Td (66) Tj ET"
		d := synthDoc{
			Objects: []string{pdftest.Stream("", cmap)},
			Font:    "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /ToUnicode 1 0 R >>",
			Pages:   []synthPage{{Content: content}},
		}
		doc := mustExtract(t, d.bytes(), nil)
		tables := 0
		for _, bl := range doc.Parts[0].Blocks {
			if bl.Kind == gofastcore.KindTable {
				tables++
			}
		}
		if tables != 1 {
			t.Fatalf("%d tables, want 1", tables)
		}
		if w, _ := warning(doc.Parts[0].Warnings, gofastcore.WarnTextUnmappedGlyphs); w.Message != one {
			t.Errorf("got %q, want %q", w.Message, one)
		}
	})
	t.Run("one paragraph", func(t *testing.T) {
		if got := count(t, stack(72, 700, 12, paraC[0], "send their~remarks in writing", paraC[2])); got != one {
			t.Errorf("got %q, want %q", got, one)
		}
	})
}
