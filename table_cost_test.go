// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// sharedTable is a file of so many pages that all show one table of the
// structure tree, of rows rows of cells cells. Every cell has the text;
// where text is empty, only those of the first and the last row have one,
// and with no cells those two rows have one cell. With links, each cell
// is a link.
func sharedTable(pages, rows, cells int, text string, links bool) []byte {
	b := pdftest.New()
	b.Root = b.Add("<< /Type /Catalog /Pages 2 0 R /StructTreeRoot 3 0 R /MarkInfo << /Marked true >> >>")
	for range 3 {
		b.Reserve() // 2 the pages, 3 the tree, 4 the table
	}
	font := b.Add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	step := 12.0
	if text == "" {
		step = 4000 / float64(rows) // only two rows have text
	}
	height := step*float64(rows) + 40
	var content, trs, parents, annots strings.Builder
	n := 0
	cell := func(r, c int, t string) {
		x, y := 10+12*float64(c), height-20-step*float64(r)
		fmt.Fprintf(&content, "/TD << /MCID %d >> BDC BT /F 8 Tf 1 0 0 1 %g %g Tm (%s) Tj ET EMC\n", n, x, y, t)
		ref := b.Add(fmt.Sprintf("<< /S /TD /P 4 0 R /K %d >>", n))
		fmt.Fprintf(&parents, "%d 0 R ", ref)
		fmt.Fprintf(&trs, "%d 0 R ", ref)
		if links {
			fmt.Fprintf(&annots, "<< /Subtype /Link /Rect [%g %g %g %g] /A << /S /URI /URI (u) >> >> ", x, y, x+5, y+7)
		}
		n++
	}
	for r := range rows {
		edge := r == 0 || r == rows-1
		trs.WriteString("<< /S /TR /K [")
		for c := range max(cells, 1) {
			switch {
			case text != "":
				cell(r, c, text)
			case edge:
				cell(r, c, "e")
			case cells > 0:
				trs.WriteString("<< /S /TD >> ")
			}
		}
		trs.WriteString("] >>\n")
	}
	draws := b.AddFlate("", []byte(content.String()))
	marked := b.Add("[" + parents.String() + "]")
	annotations := b.Add("[" + annots.String() + "]")
	var kids, nums strings.Builder
	for i := range pages {
		p := b.Add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 800 %g] /Contents %d 0 R /StructParents %d /Annots %d 0 R /Resources << /Font << /F %d 0 R >> >> >>",
			height, draws, i, annotations, font))
		fmt.Fprintf(&kids, "%d 0 R ", p)
		fmt.Fprintf(&nums, "%d %d 0 R ", i, marked)
	}
	b.Set(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pages))
	b.Set(3, fmt.Sprintf("<< /Type /StructTreeRoot /K 4 0 R /ParentTree << /Nums [%s] >> >>", nums.String()))
	b.Set(4, "<< /S /Table /P 3 0 R /K ["+trs.String()+"] >>")
	return b.Bytes()
}

// readTables reads a file under a limit on text and returns its tables. It
// reads with four workers: each page being read holds the table it has
// made before that is counted, so what is held besides the document goes
// with the workers.
func readTables(data []byte, limit int64) ([]*gofastcore.Table, error) {
	doc, err := gofastpdf.Extract(context.Background(), bytes.NewReader(data), int64(len(data)),
		&gofastcore.Options{Spans: true, Workers: 4, Limits: gofastcore.Limits{MaxTextBytes: limit}})
	if err != nil {
		return nil, err
	}
	var tables []*gofastcore.Table
	for i := range doc.Parts {
		for _, b := range doc.Parts[i].Blocks {
			if b.Table != nil {
				tables = append(tables, b.Table)
			}
		}
	}
	return tables, nil
}

// TestTableRowsCost and TestTableDetailsCost: a small file whose pages
// all show one table of many small rows, or of cells that are links,
// keeps no more of them than the limit on text holds, each row counted
// as gofastcore.RowCost and each link as gofastcore.DetailCost beside its
// cell.
func TestTableRowsCost(t *testing.T) {
	limittest.CheckRows(t, "a tagged table", func(r limittest.Rows, limit int64) (kept int, err error) {
		per := 4096
		if r.Text != "" {
			per = 1024
		}
		tables, err := readTables(sharedTable(r.Count/per, per, r.Cells, r.Text, false), limit)
		for _, table := range tables {
			kept += len(table.Rows)
		}
		return kept, err
	})
}

func TestTableDetailsCost(t *testing.T) {
	limittest.CheckDetails(t, "a tagged table", func(r limittest.Rows, limit int64) ([]*gofastcore.Table, error) {
		// Few links on a page: each cell is compared with each of them.
		per := 256 / r.Cells
		return readTables(sharedTable(r.Count/per, per, r.Cells, r.Text, true), limit)
	})
}
