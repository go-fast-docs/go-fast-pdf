// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// rowsPlaced checks a table's RowLocs: one per row, each a box across
// the table and inside it, one under the other, down the page.
func rowsPlaced(t *testing.T, name string, doc *gofastcore.Document, rows int) {
	t.Helper()
	var tb *gofastcore.Block
	for _, p := range doc.Parts {
		for i := range p.Blocks {
			if p.Blocks[i].Kind == gofastcore.KindTable && tb == nil {
				tb = &p.Blocks[i]
			}
		}
	}
	if tb == nil || tb.Table == nil {
		t.Fatalf("%s: no table", name)
	}
	locs, box := tb.Table.RowLocs, tb.Loc.BBox
	if len(locs) != len(tb.Table.Rows) || len(locs) != rows {
		t.Fatalf("%s: %d row places for %d rows", name, len(locs), len(tb.Table.Rows))
	}
	const tol = 0.01
	for i, l := range locs {
		r := l.BBox
		if r == (gofastcore.Rect{}) {
			t.Errorf("%s: row %d has no box", name, i)
			continue
		}
		if r.X0 != box.X0 || r.X1 != box.X1 || r.Y0 < box.Y0-tol || r.Y1 > box.Y1+tol || r.Y1 <= r.Y0 {
			t.Errorf("%s: row %d box %+v, table %+v", name, i, r, box)
		}
		if i > 0 && r.Y0 < locs[i-1].BBox.Y1-tol {
			t.Errorf("%s: row %d (%+v) not under row %d (%+v)", name, i, r, i-1, locs[i-1].BBox)
		}
	}
}

func TestTableRowPlaces(t *testing.T) {
	rows := []row{
		{true, []string{"Station", "Depth", "Count"}},
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
		{false, []string{"East Reef", "15.2", "211"}},
	}
	t.Run("aligned", func(t *testing.T) {
		rowsPlaced(t, "aligned", mustExtract(t, alignedDoc(680, []int{72, 200, 300}, rows, para(740, "Text before the table"), para(560, "Text after the table")).bytes(), nil), 4)
	})
	t.Run("ruled", func(t *testing.T) {
		xs, ys := []int{72, 200, 300, 400}, []int{700, 680, 660, 640, 620}
		rowsPlaced(t, "ruled", mustExtract(t, ruledDoc(ruledGrid(xs, ys)+ruledCells(xs, ys, rows)).bytes(), nil), 4)
	})
	t.Run("tagged", func(t *testing.T) {
		rowsPlaced(t, "tagged", mustExtract(t, tableDoc().bytes(), nil), 3)
	})
}
