// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// declaredTables is pages with n tables each that the file declares, with a
// paragraph before, between and after them, as a PDF and as an XPS document.
// A table is two cells, one of them a link, over one that spans rows and
// cols: so many empty cells for three with text. In the XPS document a row
// is one only with a cell of its own, which is in the last column. After the first comes one
// that is drawn with rules and not declared.
func declaredTables(pages, n, rows, cols int) map[string][]byte {
	var (
		objects  = []string{"", "", ""} // the root, the document, the parent tree
		kids     []string
		parents  strings.Builder
		pdfPages []synthPage
		xpsPages []string
		frags    []string
	)
	height := float64(100*n + 200)
	for p := range pages {
		var content, annots, body, frag strings.Builder
		var marks []string
		content.WriteString("0.5 w\n")
		// at puts a text at a place from the top, as content elem of the page.
		at := func(x, y float64, text string, elem int, link string) {
			fmt.Fprintf(&content, "/Span << /MCID %d >> BDC BT /F1 10 Tf %g %g Td (%s) Tj ET EMC\n", len(marks), x, height-y, text)
			marks = append(marks, fmt.Sprintf("%d 0 R", elem))
			attrs := fmt.Sprintf(`Name="m%d"`, len(marks))
			if link != "" {
				fmt.Fprintf(&annots, "<< /Type /Annot /Subtype /Link /Rect [%g %g %g %g] /A << /S /URI /URI (%s) >> >>", x, height-y-2, x+60, height-y+9, link)
				attrs += fmt.Sprintf(` FixedPage.NavigateUri="%s"`, link)
			}
			body.WriteString(xpstest.Glyphs(x, y, 10, text, attrs))
		}
		named := func() string {
			return fmt.Sprintf(`<ParagraphStructure><NamedElement NameReference="m%d"/></ParagraphStructure>`, len(marks))
		}
		paragraph := func(y float64, text string) {
			objects = append(objects, fmt.Sprintf("<< /Type /StructElem /S /P /P 2 0 R /K %d >>", len(marks)))
			kids = append(kids, fmt.Sprintf("%d 0 R", len(objects)))
			at(72, y, text, len(objects), "")
			frag.WriteString(named())
		}
		paragraph(60, "Text before the tables.")
		for k := range n {
			y := float64(100 + 100*k)
			table, mark := len(objects)+1, len(marks)
			kids = append(kids, fmt.Sprintf("%d 0 R", table))
			objects = append(objects,
				fmt.Sprintf("<< /Type /StructElem /S /Table /P 2 0 R /K [%d 0 R %d 0 R] >>", table+1, table+2),
				fmt.Sprintf("<< /Type /StructElem /S /TR /P %d 0 R /K [%d 0 R %d 0 R] >>", table, table+3, table+4),
				fmt.Sprintf("<< /Type /StructElem /S /TR /P %d 0 R /K %d 0 R >>", table, table+5),
				fmt.Sprintf("<< /Type /StructElem /S /TD /P %d 0 R /K %d >>", table+1, mark),
				fmt.Sprintf("<< /Type /StructElem /S /TD /P %d 0 R /K %d >>", table+1, mark+1),
				fmt.Sprintf("<< /Type /StructElem /S /TD /P %d 0 R /K %d /A << /O /Table /RowSpan %d /ColSpan %d >> >>", table+2, mark+2, rows, cols))
			frag.WriteString("<TableStructure><TableRowGroupStructure><TableRowStructure>")
			cell := func(x, y float64, text string, elem int, link, span string) {
				at(x, y, text, elem, link)
				frag.WriteString("<TableCellStructure" + span + ">" + named() + "</TableCellStructure>")
			}
			cell(72, y, fmt.Sprintf("Left %d", k), table+3, "", "")
			cell(300, y, fmt.Sprintf("Right %d", k), table+4, fmt.Sprintf("https://example.com/%d", k), "")
			frag.WriteString("</TableRowStructure><TableRowStructure>")
			cell(72, y+20, fmt.Sprintf("Below both %d", k), table+5, "", fmt.Sprintf(` RowSpan="%d" ColumnSpan="%d"`, rows, cols-1))
			frag.WriteString("</TableRowStructure>" + strings.Repeat("<TableRowStructure><TableCellStructure/></TableRowStructure>", rows-1) + "</TableRowGroupStructure></TableStructure>")
			paragraph(y+50, fmt.Sprintf("Text after table %d.", k))
			if k == 0 { // two rows and columns with rules
				for i := range 3 {
					h, v := y+60+12*float64(i), 350+50*float64(i)
					for _, r := range [][4]float64{{350, h, 450, h}, {v, y + 60, v, y + 84}} {
						fmt.Fprintf(&content, "%g %g m %g %g l S\n", r[0], height-r[1], r[2], height-r[3])
						fmt.Fprintf(&body, `<Path Data="M %g,%g L %g,%g" Stroke="#FF000000" StrokeThickness="0.5"/>`, r[0], r[1], r[2], r[3])
					}
				}
				for i := range 4 {
					x, y := 355+50*float64(i%2), y+70+12*float64(i/2)
					fmt.Fprintf(&content, "BT /F1 8 Tf %g %g Td (r%d) Tj ET\n", x, height-y, i)
					body.WriteString(xpstest.Glyphs(x, y, 8, fmt.Sprintf("r%d", i), ""))
				}
			}
		}
		fmt.Fprintf(&parents, "%d [%s] ", p, strings.Join(marks, " "))
		pdfPages = append(pdfPages, synthPage{Content: content.String(), MediaBox: fmt.Sprintf("[0 0 600 %g]", height),
			Extra: fmt.Sprintf("/StructParents %d /Annots [%s]", p, annots.String())})
		xpsPages = append(xpsPages, xpstest.Page(xpstest.XPS, 600, height, body.String()))
		frags = append(frags, `<StoryFragment StoryName="s" FragmentName="f" FragmentType="Content">`+frag.String()+`</StoryFragment>`)
	}
	objects[0] = "<< /Type /StructTreeRoot /K 2 0 R /ParentTree 3 0 R >>"
	objects[1] = "<< /Type /StructElem /S /Document /P 1 0 R /K [" + strings.Join(kids, " ") + "] >>"
	objects[2] = "<< /Nums [" + parents.String() + "] >>"
	return map[string][]byte{
		"pdf": synthDoc{Font: fontCourier, Objects: objects, Pages: pdfPages,
			Catalog: "/StructTreeRoot 1 0 R /MarkInfo << /Marked true >>"}.bytes(),
		"xps": xpsStructured(xpsPages, nil, "", frags).Bytes(),
	}
}

// blockCost is what a block takes from the limit on text.
func blockCost(b *gofastcore.Block) int64 {
	n := gofastcore.BlockCost + len(b.Text) + len(b.Loc.Anchor)
	if t := b.Table; t != nil {
		n += gofastcore.RowCost * len(t.Rows)
		for _, r := range t.Rows {
			for _, c := range r {
				n += gofastcore.CellCost + len(c)
			}
		}
		for _, c := range t.Cells {
			n += gofastcore.DetailCost + len(c.Href)
		}
	}
	return int64(n)
}

// A page whose tables alone pass the limit on text is cut where it is cut
// with all of them made: before the first block that does not fit. At every
// limit around each table the document is that of no limit up to there.
func TestTextLimitAtDeclaredTables(t *testing.T) {
	for format, data := range declaredTables(2, 4, 30, 40) {
		whole := mustExtract(t, data, &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: -1}})
		var declared, found int
		var limits []int64
		sum := int64(0)
		for _, p := range whole.Parts {
			for i := range p.Blocks {
				b := &p.Blocks[i]
				n := blockCost(b)
				if b.Table != nil && b.Origin == gofastcore.OriginNative && len(b.Table.Rows) == 31 && len(b.Table.Cells) == 1 {
					declared++
					grid := int64(31 * (gofastcore.RowCost + 40*gofastcore.CellCost))
					limits = append(limits, sum-1, sum, sum+1, sum+grid-1, sum+grid, sum+grid+1, sum+n-1, sum+n, sum+n+1)
				} else if b.Table != nil {
					found++
				}
				sum += n
			}
		}
		if declared != 8 || found != 2 {
			t.Fatalf("%s: %d tables declared and %d found, want 8 and 2", format, declared, found)
		}
		for _, limit := range limits {
			if limit < 10_000 {
				continue // the page is cut before it is laid out, by the pieces of its text
			}
			for _, workers := range []int{1, 8} {
				name := fmt.Sprintf("%s, limit %d, %d workers", format, limit, workers)
				opts := &gofastcore.Options{Spans: true, Workers: workers, Limits: gofastcore.Limits{MaxTextBytes: limit}}
				doc := mustExtract(t, data, opts)
				checkCut(t, name, whole.Parts, doc.Parts, limit)
				if limitWarning(doc.Warnings) != (limit < sum) {
					t.Errorf("%s: the document says %v", name, doc.Warnings)
				}
				// Each page by itself.
				f, err := gofastpdf.OpenBytes(data, opts)
				if err != nil {
					t.Fatal(err)
				}
				for i := range whole.Parts {
					p, err := f.Page(i + 1)
					if err != nil {
						t.Fatal(err)
					}
					part, err := p.Part()
					if err != nil {
						t.Fatal(err)
					}
					checkCut(t, name+", by itself", whole.Parts[i:i+1], []gofastcore.Part{part}, limit)
				}
				f.Close()
			}
		}
	}
}

// checkCut compares parts with the whole ones as far as limit goes.
func checkCut(t *testing.T, name string, whole, parts []gofastcore.Part, limit int64) {
	t.Helper()
	for i := range whole {
		kept, left := 0, limit
		for kept < len(whole[i].Blocks) {
			if left -= blockCost(&whole[i].Blocks[kept]); left < 0 {
				break
			}
			kept++
		}
		if i >= len(parts) {
			t.Errorf("%s: %d parts, want more", name, len(parts))
			return
		}
		cut := kept < len(whole[i].Blocks)
		got := parts[i].Blocks
		if len(got) != kept || kept > 0 && !reflect.DeepEqual(got, whole[i].Blocks[:kept]) {
			t.Errorf("%s: part %d has %d blocks, want the first %d", name, i+1, len(got), kept)
		}
		w, warned := warning(parts[i].Warnings, gofastcore.WarnLimitExceeded)
		if warned != cut || warned && w.Message != gofastcore.TextLimitMessage("this part is cut there") {
			t.Errorf("%s: part %d, cut %v, says %v", name, i+1, cut, parts[i].Warnings)
		}
		if cut {
			if len(parts) != i+1 {
				t.Errorf("%s: %d parts, want %d", name, len(parts), i+1)
			}
			return
		}
		limit = left
	}
}

// The tables that a page declares hold no more than the limit on text, and
// one table past it, however many they are.
func TestMemoryOfDeclaredTables(t *testing.T) {
	for format, data := range declaredTables(1, 24, 499, 500) {
		use := limittest.Measure(func() {
			mustExtract(t, data, &gofastcore.Options{Workers: 1, Limits: gofastcore.Limits{MaxTextBytes: 8 << 20}})
		})
		t.Log(format, use)
		if use.Peak > 48<<20 {
			t.Errorf("%s: %v, want 48 MiB at most", format, use)
		}
	}
}
