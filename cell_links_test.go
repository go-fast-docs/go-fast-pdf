// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"

	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// Links in the cells of tables (Table.Cells): with spans, a cell links
// where a link over its text goes, in tables found by rules, by
// alignment, and of a tagged PDF or an XPS document's story fragments.

// linkAnnot is a link annotation over [x0 y0 x1 y1] to href.
func linkAnnot(x0, y0, x1, y1 int, href string) string {
	return fmt.Sprintf("<< /Type /Annot /Subtype /Link /Rect [%d %d %d %d] /A << /S /URI /URI (%s) >> >>", x0, y0, x1, y1, href)
}

// cellLinksOf describes the links of the cells of the tables of a part,
// "row,col text -> href", and whether any other block has a span that
// links somewhere.
func cellLinksOf(p *gofastcore.Part) (cells []string, other bool) {
	for i := range p.Blocks {
		b := &p.Blocks[i]
		if b.Table != nil {
			for _, c := range b.Table.Cells {
				cells = append(cells, fmt.Sprintf("%d,%d %s -> %s", c.Row, c.Col, b.Table.Rows[c.Row][c.Col], c.Href))
			}
		}
		for _, sp := range b.Spans {
			other = other || sp.Href != ""
		}
	}
	return cells, other
}

func wantCellLinks(t *testing.T, doc *gofastcore.Document, want ...string) {
	t.Helper()
	got, other := cellLinksOf(&doc.Parts[0])
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("cell links:\n%s\nwant:\n%s\nblocks:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"), tablesOf(doc.Parts[0]))
	}
	if other {
		t.Errorf("a link given to a block other than a table's cell:\n%s", tablesOf(doc.Parts[0]))
	}
}

var spansOn = &gofastcore.Options{Spans: true}

// A ruled table of three rows and three columns.
func ruledLinked(annots ...string) synthDoc {
	xs, ys := []int{72, 200, 300, 400}, []int{700, 680, 660, 640}
	rows := []row{
		{true, []string{"Station", "Depth", "Count"}},
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
	}
	d := ruledDoc(ruledGrid(xs, ys) + ruledCells(xs, ys, rows))
	d.Objects = annots
	var refs []string
	for i := range annots {
		refs = append(refs, fmt.Sprintf("%d 0 R", i+1))
	}
	if len(refs) > 0 {
		d.Pages[0].Extra = "/Annots [" + strings.Join(refs, " ") + "]"
	}
	return d
}

func TestCellLinksRuled(t *testing.T) {
	// "North Bay" is set at 76, 668 in Courier of 10 points: 54 wide.
	north := linkAnnot(74, 664, 132, 678, "https://example.com/north")
	doc := mustExtract(t, ruledLinked(north).bytes(), spansOn)
	wantCellLinks(t, doc, "1,0 North Bay -> https://example.com/north")

	// Without spans there are none.
	doc = mustExtract(t, ruledLinked(north).bytes(), nil)
	wantCellLinks(t, doc)

	// A link over two cells goes to the one it covers most: all of
	// "12.5" (24 wide) and of "140" (18 wide).
	doc = mustExtract(t, ruledLinked(linkAnnot(202, 664, 330, 678, "https://example.com/row")).bytes(), spansOn)
	wantCellLinks(t, doc, "1,1 12.5 -> https://example.com/row")

	// Two links over one cell: the cell takes the one that covers most
	// of it, "North" (30 wide) over "Bay" (18 wide), whichever comes
	// first; each other cell keeps its own.
	doc = mustExtract(t, ruledLinked(
		linkAnnot(130, 664, 150, 678, "https://example.com/bay"),
		linkAnnot(74, 664, 107, 678, "https://example.com/the-north"),
		linkAnnot(302, 644, 320, 658, "https://example.com/97"),
	).bytes(), spansOn)
	wantCellLinks(t, doc, "1,0 North Bay -> https://example.com/the-north", "2,2 97 -> https://example.com/97")

	// A link over no cell's text, and a page without links: no cell
	// links anywhere, and the tables are the same.
	plain := mustExtract(t, ruledLinked().bytes(), spansOn)
	wantCellLinks(t, plain)
	doc = mustExtract(t, ruledLinked(linkAnnot(450, 600, 500, 620, "https://example.com/beside")).bytes(), spansOn)
	wantCellLinks(t, doc)
	if a, b := tablesOf(plain.Parts[0]), tablesOf(doc.Parts[0]); a != b || !strings.Contains(a, "| North Bay | 12.5 | 140 |") {
		t.Errorf("the tables differ:\n%s\n%s", a, b)
	}
}

func TestCellLinksAligned(t *testing.T) {
	rows := []row{
		{true, []string{"Station", "Depth", "Count"}},
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
		{false, []string{"East Reef", "15.2", "211"}},
		{false, []string{"West Point", "4.4", "36"}},
	}
	// Row 2 is set at y 652; "South Cove" from 72, 60 wide.
	d := alignedDoc(680, []int{72, 200, 300}, rows, para(740, "Text before the table"), para(560, "Text after the table"))
	d.Objects = []string{linkAnnot(70, 648, 134, 662, "https://example.com/south")}
	d.Pages[0].Extra = "/Annots [1 0 R]"
	doc := mustExtract(t, d.bytes(), spansOn)
	if !strings.Contains(tablesOf(doc.Parts[0]), "| South Cove | 8.0 | 97 |") {
		t.Fatalf("no table:\n%s", tablesOf(doc.Parts[0]))
	}
	wantCellLinks(t, doc, "2,0 South Cove -> https://example.com/south")
}

func TestCellLinksTagged(t *testing.T) {
	// "alpha" is set at 72, 660, 30 wide; "1" at 300, 660.
	d := tableDoc()
	d.Objects = append(d.Objects, linkAnnot(70, 656, 104, 670, "https://example.com/alpha"), linkAnnot(298, 656, 308, 670, "#page=1"))
	d.Pages[0].Extra += fmt.Sprintf(" /Annots [%d 0 R %d 0 R]", len(d.Objects)-1, len(d.Objects))
	doc := mustExtract(t, d.bytes(), spansOn)
	wantCellLinks(t, doc, "1,0 alpha -> https://example.com/alpha", "1,1 1 -> #page=1")
	// The text of the table is as it was.
	if a, b := tablesOf(mustExtract(t, tableDoc().bytes(), spansOn).Parts[0]), tablesOf(doc.Parts[0]); a != b {
		t.Errorf("the tables differ:\n%s\n%s", a, b)
	}
}

func TestCellLinksXPS(t *testing.T) {
	g := xpstest.Glyphs
	n := func(name string) string { return `<NamedElement NameReference="` + name + `"/>` }
	cell := func(name string) string {
		return "<TableCellStructure><ParagraphStructure>" + n(name) + "</ParagraphStructure></TableCellStructure>"
	}
	body := g(96, 300, 14, "Left", `Name="c1"`) + g(300, 300, 14, "Right", `Name="c2"`) +
		g(96, 330, 14, "Below left", `Name="c3"`) + g(300, 330, 14, "Below right", `Name="c4"`) +
		// An area over "Below right", painted with nothing: a link as Word
		// writes one.
		`<Path Data="M 298,316 L 390,316 L 390,334 L 298,334 Z" Fill="#00000000" FixedPage.NavigateUri="https://example.com/below"/>`
	frag := `<StoryFragment StoryName="s" FragmentName="f" FragmentType="Content"><TableStructure>` +
		`<TableRowStructure>` + cell("c1") + cell("c2") + `</TableRowStructure>` +
		`<TableRowStructure>` + cell("c3") + cell("c4") + `</TableRowStructure>` +
		`</TableStructure></StoryFragment>`
	data := xpsStructured([]string{xpstest.Page(xpstest.XPS, 816, 1056, body)}, nil, "", []string{frag}).Bytes()
	doc := xpsExtract(t, spansOn, data)
	wantCellLinks(t, doc, "1,1 Below right -> https://example.com/below")
	doc = xpsExtract(t, nil, data)
	wantCellLinks(t, doc)
}

// A tagged table that is no table on its page (its rows hold no cells,
// its grid is larger than a table may be, or its cells are not where the
// grid says) is paragraphs, laid out as the page sets them: a link over
// a cell's text is a span of the paragraph, as anywhere else. Without
// the link the paragraphs are the same, with no link.
func TestCellLinksTaggedFallback(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(d *synthDoc)
	}{
		{"rows without cells", func(d *synthDoc) {
			for _, i := range []int{8, 9, 10, 11, 12} {
				d.Objects[i] = strings.Replace(strings.Replace(d.Objects[i], "/S /TD", "/S /P", 1), "/S /TH", "/S /P", 1)
			}
		}},
		{"a grid too large", func(d *synthDoc) {
			d.Objects[12] = strings.Replace(d.Objects[12], "/ColSpan 2", "/ColSpan 1024 /RowSpan 1024", 1)
		}},
		{"cells out of place", func(d *synthDoc) {
			// The second row's "1" and the merged cell above the header.
			d.Pages[0].Content = strings.Replace(d.Pages[0].Content, "300 660 Td (1)", "300 690 Td (1)", 1)
			d.Pages[0].Content = strings.Replace(d.Pages[0].Content, "72 636 Td", "72 700 Td", 1)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			read := func(links bool) *gofastcore.Document {
				d := tableDoc()
				d.Objects = append([]string{}, d.Objects...)
				d.Pages = append([]synthPage{}, d.Pages...)
				c.edit(&d)
				if links {
					// "alpha" is set at 72, 660, 30 wide.
					d.Objects = append(d.Objects, linkAnnot(70, 656, 104, 670, "https://example.com/alpha"))
					d.Pages[0].Extra += fmt.Sprintf(" /Annots [%d 0 R]", len(d.Objects))
				}
				return mustExtract(t, d.bytes(), spansOn)
			}
			doc, plain := read(true), read(false)
			var got []string
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind == gofastcore.KindTable {
					t.Fatalf("a table:\n%s", tablesOf(doc.Parts[0]))
				}
				for _, sp := range b.Spans {
					if sp.Href != "" {
						got = append(got, fmt.Sprintf("%s -> %s", b.Text[sp.Start:sp.End], sp.Href))
					}
				}
			}
			if strings.Join(got, "\n") != "alpha -> https://example.com/alpha" {
				t.Errorf("links %q:\n%s", got, tablesOf(doc.Parts[0]))
			}
			if a, b := tablesOf(plain.Parts[0]), tablesOf(doc.Parts[0]); a != b || !strings.Contains(a, "alpha") {
				t.Errorf("the blocks differ:\n%s\n%s", a, b)
			}
			for _, b := range plain.Parts[0].Blocks {
				for _, sp := range b.Spans {
					if sp.Href != "" {
						t.Errorf("a link without one: %q %+v", b.Text, sp)
					}
				}
			}
		})
	}
}
