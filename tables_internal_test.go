// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"math"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"

	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
)

// A table of a tagged PDF that has no grid to give is a paragraph of the
// text of its cells, and a cell that links somewhere is a span over its
// text there. The grids that reach fill are bounded before the page is
// laid out, so no file makes one; the table is made here.
func TestTableWithoutGridKeepsCellLinks(t *testing.T) {
	pt := &pageTables{
		cells:     []int64{1, 2, 3},
		cellTable: []int32{0, 0, 0},
		grids: []*tableGrid{{
			cells: map[int64]gridCell{1: {0, 0, 1, 1}, 2: {0, 1, 1, 1}, 3: {1, 0, 1, 1}},
			// Two rows of this many columns are more than a table may be.
			rows: 2, cols: maxTableCells,
		}},
	}
	for _, c := range []struct {
		name  string
		hrefs []string
		want  []gofastcore.Span
	}{
		{"links", []string{"", "https://example.com/beta", "#page=2"},
			[]gofastcore.Span{{Start: 6, End: 16, Href: "https://example.com/beta"}, {Start: 17, End: 22, Href: "#page=2"}}},
		{"no links", nil, nil},
	} {
		lay := &layout.Result{Tables: []int32{0}, CellText: []string{"alpha", "beta gamma", "delta"},
			CellBox: make([]gofastcore.Rect, 3), CellHref: c.hrefs}
		blocks := []gofastcore.Block{{Kind: gofastcore.KindTable}}
		pt.fill(blocks, lay, 1<<20)
		b := blocks[0]
		if b.Kind != gofastcore.KindParagraph || b.Table != nil || b.Text != "alpha\nbeta gamma\ndelta" {
			t.Fatalf("%s: %s %q %v", c.name, b.Kind, b.Text, b.Table)
		}
		if len(b.Spans) != len(c.want) {
			t.Fatalf("%s: spans %+v, want %+v", c.name, b.Spans, c.want)
		}
		for i := range c.want {
			if b.Spans[i] != c.want[i] {
				t.Errorf("%s: span %d %+v, want %+v", c.name, i, b.Spans[i], c.want[i])
			}
		}
	}
}

// The tables of a page are made until they pass the limit on text: the one
// that does has its rows, to be counted, and none of its text, and those
// after it are not made. One that has its grid before is counted too.
func TestFillStopsAtTheLimitOnText(t *testing.T) {
	const rows, cols = 5, 7
	grid := &tableGrid{cells: map[int64]gridCell{1: {0, 0, 1, 1}, 2: {1, 0, rows - 1, cols}}, rows: rows, cols: cols, header: make([]bool, rows)}
	pt := &pageTables{cells: []int64{1, 2, 1, 2, 1, 2, 1, 2}, cellTable: []int32{0, 0, 1, 1, 2, 2, 3, 3}, grids: []*tableGrid{grid, grid, grid, grid}}
	lay := &layout.Result{Tables: []int32{0, 1, 2, 3}, CellText: []string{"a", "b", "a", "b", "a", "b", "a", "b"}, CellBox: make([]gofastcore.Rect, 8)}
	const base = rows * (gofastcore.RowCost + cols*gofastcore.CellCost)
	const whole = gofastcore.BlockCost + base + 2
	found := gofastcore.Block{Kind: gofastcore.KindTable, Table: &gofastcore.Table{Rows: [][]string{{"x", "y"}}}}
	first := int64(whole + blockBytes(&found))
	for _, c := range []struct {
		limit int64
		want  string // of each declared table: whole, only its rows, not made
	}{
		{base - 1, "r---"},
		{base, "w---"},
		{whole, "w---"}, // the one found does not fit
		{first - 1, "w---"},
		{first, "wr--"},
		{first + base - 1, "wr--"},
		{first + base, "ww--"},
		{first + whole, "wwr-"},
		{first + 3*whole, "wwww"},
		{math.MaxInt64, "wwww"},
	} {
		blocks := []gofastcore.Block{{Kind: gofastcore.KindTable}, found, {Kind: gofastcore.KindTable}, {Kind: gofastcore.KindTable}, {Kind: gofastcore.KindTable}}
		pt.fill(blocks, lay, c.limit)
		got := ""
		for k, b := range blocks {
			switch {
			case k == 1:
			case b.Table == nil:
				got += "-"
			case len(b.Table.Rows) != rows || len(b.Table.Rows[rows-1]) != cols:
				got += "?"
			case b.Table.Rows[0][0] == "a" && blockBytes(&b) == whole:
				got += "w"
			case blockBytes(&b) == gofastcore.BlockCost+base:
				got += "r"
			default:
				got += "?"
			}
		}
		if got != c.want {
			t.Errorf("limit %d: %s, want %s", c.limit, got, c.want)
		}
	}
}
