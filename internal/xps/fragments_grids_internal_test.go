// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-core/xmlscan"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// gridsBefore places the cells as they were placed before: for each
// table, by going through the cells of all the tables.
func gridsBefore(m *Marks, cellRow []int32) (looked int) {
	for t := range m.Tables {
		var covered []int32
		row := int32(-1)
		col := int32(0)
		for i := range m.Cells {
			looked++
			c := &m.Cells[i]
			if int(c.Table) != t {
				continue
			}
			if r := cellRow[i]; r != row {
				row, col = r, 0
			}
			for int(col) < len(covered) && covered[col] >= row {
				col++
			}
			c.Row, c.Col = row, col
			for k := col; k < col+c.Cols; k++ {
				for int(k) >= len(covered) {
					covered = append(covered, -1)
				}
				covered[k] = row + c.Rows - 1
			}
			col += c.Cols
			m.Tables[t].Rows = max(m.Tables[t].Rows, row+1)
			m.Tables[t].Cols = max(m.Tables[t].Cols, col)
		}
	}
	return looked
}

// The cells of the tables of a page's story fragments were placed table
// by table, each table going through the cells of all of them: 10,000
// empty tables beside one of 65,536 cells looked at 655 million cells,
// for a part of some 13,000 bytes compressed. Each cell is looked at
// once, and is placed where it was: over random tables with cells that
// span rows and columns, tables without cells among them.
func TestCellsOfFragmentsArePlacedInOnePass(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for round := range 300 {
		var cells []Cell
		var cellRow []int32
		tables := 1 + rng.Intn(12)
		for tb := range tables {
			if rng.Intn(4) == 0 {
				continue // a table with no cell
			}
			row := int32(-1)
			for r, rows := 0, 1+rng.Intn(5); r < rows; r++ {
				row += 1 + int32(rng.Intn(2)) // a row with no cell now and then
				for c, n := 0, rng.Intn(5); c < n; c++ {
					cells = append(cells, Cell{Table: int32(tb), Rows: 1 + int32(rng.Intn(3)), Cols: 1 + int32(rng.Intn(3))})
					cellRow = append(cellRow, row)
				}
			}
		}
		want := &Marks{Cells: append([]Cell(nil), cells...), Tables: make([]Grid, tables)}
		gridsBefore(want, cellRow)
		f := fragments{m: &Marks{Cells: append([]Cell(nil), cells...), Tables: make([]Grid, tables)}, cellRow: cellRow}
		f.grids()
		if fmt.Sprint(f.m.Cells) != fmt.Sprint(want.Cells) || fmt.Sprint(f.m.Tables) != fmt.Sprint(want.Tables) {
			t.Fatalf("round %d:\ncells  %v\nwere   %v\ntables %v\nwere   %v", round, f.m.Cells, want.Cells, f.m.Tables, want.Tables)
		}
		if f.placed != len(cells) {
			t.Fatalf("round %d: %d cells looked at for %d", round, f.placed, len(cells))
		}
	}
	// Many tables with no cell, and one with many.
	const tables, n = 10000, 4096
	m := &Marks{Tables: make([]Grid, tables), Cells: make([]Cell, n)}
	cellRow := make([]int32, n)
	for i := range m.Cells {
		m.Cells[i] = Cell{Table: 7, Rows: 1, Cols: 1}
		cellRow[i] = int32(i / 64)
	}
	f := fragments{m: m, cellRow: cellRow}
	f.grids()
	if f.placed != n || m.Tables[7] != (Grid{Rows: 64, Cols: 64}) || m.Tables[8] != (Grid{}) || m.Cells[n-1].Row != 63 || m.Cells[n-1].Col != 63 {
		t.Errorf("%d cells looked at for %d cells in %d tables (it was %d); table %+v, last cell %+v", f.placed, n, tables, tables*n, m.Tables[7], m.Cells[n-1])
	}
}

// The story fragments of a page are read no further once the page is
// called off: they were read to their end, and their cells placed,
// whatever Options.Stop said.
func TestStoryFragmentsAreCalledOff(t *testing.T) {
	const elements = 40000
	frag := `<StoryFragment StoryName="s" FragmentName="f" FragmentType="Content">` +
		strings.Repeat(`<ParagraphStructure><NamedElement NameReference="a"/></ParagraphStructure>`, elements) + `</StoryFragment>`
	pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, xpstest.Glyphs(96, 120, 16, "Text.", `Name="a"`)))
	pkg.Add("Documents/1/Pages/_rels/1.fpage.rels", []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="R1" Type="`+
		xpstest.XPS+`/storyfragments" Target="/Documents/1/Structure/Fragments/1.frag"/></Relationships>`))
	part := `<StoryFragments xmlns="` + xpstest.XPS + `/documentstructure">` + frag + `</StoryFragments>`
	pkg.Add("Documents/1/Structure/Fragments/1.frag", []byte(part))
	data := pkg.Bytes()
	d, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	var stop atomic.Bool
	var s xmlscan.Scanner
	// What is read of the parts is counted to the page.
	info := PageInfo{limit: d.limit}
	m, damaged, relsDamaged := d.marks(d.Pages[0].Part, &s, &info, &stop)
	if m == nil || len(m.Marks) != 1 || damaged || relsDamaged || info.Decoded < int64(len(part)) {
		t.Fatalf("not called off: marks %v, damaged %v, %v, %d bytes read of %d", m, damaged, relsDamaged, info.Decoded, len(part))
	}
	stop.Store(true)
	info = PageInfo{limit: d.limit}
	m, damaged, relsDamaged = d.marks(d.Pages[0].Part, &s, &info, &stop)
	// A start tag and an end tag are two tokens: the look comes after
	// stopEvery tokens, a few hundred elements of the 40,000.
	if m != nil || damaged || relsDamaged || info.Decoded > int64(len(part))/4 {
		t.Errorf("called off: marks %v, damaged %v, %v, %d bytes read of %d", m, damaged, relsDamaged, info.Decoded, len(part))
	}
}
