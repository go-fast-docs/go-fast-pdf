// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// layPage lays a page of this content out, in letters of one point.
func layPage(t *testing.T, content string, opts Options) (res Result) {
	t.Helper()
	f, err := file.Open(pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "0.1 w " + content}).Bytes(), file.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	extract.Page(f, &f.Pages()[0], extract.Options{Rules: true, Use: func(c *extract.Content) {
		res = Build(Page{M: [6]float64{1, 0, 0, -1, 0, 792}, Width: 612, Height: 792}, c, opts)
	}})
	return res
}

// A table found by how its text lines up, between level rules too, or
// several side by side, whose grid is at the bound on cells is a table. With
// a bound of one cell less it is none: its text is laid out as with no
// search for tables, each word once and row by row, and the page says so.
func TestGridPastTheBoundOnCells(t *testing.T) {
	t.Cleanup(func() { tableCells = MaxTableCells })
	const rows, cols = 6, 8
	var text, rules strings.Builder
	var words []string
	number := func(r, k int) string { return fmt.Sprint(1000*(r+1) + k) }
	pair := func(r, k int) string { // each two columns with the same header
		if r == 0 {
			return []string{"item", "number"}[k%2]
		}
		if k%2 == 1 {
			return number(r, k)
		}
		return "name" + string(rune('a'+r)) + string(rune('a'+k))
	}
	write := func(cell func(r, k int) string) (string, []string) {
		text.Reset()
		words = nil
		for r := range rows {
			fmt.Fprintf(&text, "BT /F1 1 Tf 10 %g Td ", 700-1.5*float64(r))
			for k := range cols {
				words = append(words, cell(r, k))
				fmt.Fprintf(&text, "(%s) Tj 9 0 Td ", cell(r, k))
			}
			text.WriteString("ET\n")
		}
		return text.String(), words
	}
	for r := range rows + 1 {
		y := 701.05 - 1.5*float64(r)
		fmt.Fprintf(&rules, "9 %g m 90 %g l S\n", y, y)
	}
	for _, c := range []struct {
		name, rules string
		cell        func(r, k int) string
		tables      int
	}{
		{"lined up", "", number, 1},
		{"between level rules", rules.String(), number, 1},
		{"side by side", "", pair, cols / 2},
	} {
		content, words := write(c.cell)
		grids := func(res Result) (n int) {
			for _, bl := range res.Blocks {
				if bl.Table != nil {
					n++
				}
			}
			return n
		}
		tableCells = rows * cols
		if res := layPage(t, c.rules+content, Options{}); grids(res) != c.tables || res.BigGrid {
			t.Errorf("%s, at the bound: %d tables, want %d; a grid is too large: %v", c.name, grids(res), c.tables, res.BigGrid)
		}
		tableCells--
		res := layPage(t, c.rules+content, Options{})
		if grids(res) != 0 || !res.BigGrid {
			t.Errorf("%s, past the bound: %d tables; a grid is too large: %v", c.name, grids(res), res.BigGrid)
		}
		var got []string
		for _, bl := range res.Blocks {
			got = append(got, strings.Fields(bl.Text)...)
		}
		if !reflect.DeepEqual(got, words) {
			t.Errorf("%s, past the bound: the words are\n%q, want\n%q", c.name, got, words)
		}
		if plain := layPage(t, c.rules+content, Options{NoTables: true}); !reflect.DeepEqual(res.Blocks, plain.Blocks) {
			t.Errorf("%s, past the bound: laid out otherwise than without tables", c.name)
		}
	}
}

// What is written of a line that is cut at each of its columns grows with
// the columns, not with their square: each part is written once.
func TestLineCutAcrossIsWrittenOnce(t *testing.T) {
	written := func(cols int) int {
		var text strings.Builder
		for r := range 8 {
			fmt.Fprintf(&text, "BT /F1 1 Tf 10 %d Td ", 700-r)
			text.WriteString(strings.Repeat("(of the big) Tj 9 0 Td ", cols))
			text.WriteString("ET\n")
		}
		var w Worker
		if res := layPage(t, text.String(), Options{Worker: &w}); len(res.Blocks) < cols {
			t.Fatalf("%d columns: %d blocks, the lines are not cut", cols, len(res.Blocks))
		}
		return len(w.b.text)
	}
	one, two := written(40), written(80)
	if one < 8*40*len("of the big") || 10*two > 22*one {
		t.Errorf("%d bytes are written for 40 columns and %d for 80, want about twice as many", one, two)
	}
}

// Rows of text between two rules are rows of the table, but not where two
// cells over one another would have their text in the same row of one
// column: a line of the one reaches over the rule between them. The rows
// that the rules make are kept there, also where one of the two cells is
// wider than the other.
func TestRowsAreNotSplitWhereCellsMeet(t *testing.T) {
	for _, c := range []struct {
		name string
		y    int // of the line in the lower cell
		wide bool
		want int // rows
	}{
		{"apart", 652, false, 5},
		{"in one row", 667, false, 3},
		{"in one row, of a cell over two columns", 667, true, 3},
	} {
		// Five columns under a row of names: three with a word on each of
		// four lines, one without text, and one of two cells.
		content := "10 720 m 510 720 l S 10 700 m 510 700 l S 10 620 m 510 620 l S 410 671 m 510 671 l S "
		for k := range 6 {
			end := 620
			if k == 4 && c.wide {
				end = 671
				content += "310 671 m 410 671 l S "
			}
			content += fmt.Sprintf("%d 720 m %d %d l S ", 10+100*k, 10+100*k, end)
		}
		for k, s := range []string{"One", "Two", "Three", "Four", "Five"} {
			content += fmt.Sprintf("BT /F1 10 Tf %d 706 Td (%s) Tj ET ", 14+100*k, s)
			for r := range 4 {
				if k < 3 {
					content += fmt.Sprintf("BT /F1 10 Tf %d %d Td (%s%d) Tj ET ", 14+100*k, 688-18*r, s[:1], r)
				}
			}
		}
		low := 414
		if c.wide {
			low = 314
		}
		content += fmt.Sprintf("BT /F1 10 Tf 414 670 Td (up) Tj ET BT /F1 10 Tf %d %d Td (low) Tj ET ", low, c.y)
		var rows [][]string
		for _, bl := range layPage(t, content, Options{}).Blocks {
			if bl.Table != nil {
				rows = append(rows, bl.Table.Rows...)
			}
		}
		if len(rows) != c.want {
			t.Errorf("%s: %d rows, want %d: %q", c.name, len(rows), c.want, rows)
		}
	}
}
