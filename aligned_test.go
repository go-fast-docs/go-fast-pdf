// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	gofastpdf "github.com/go-fast-docs/go-fast-pdf"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// alignedDoc is a page of Courier, with Courier-Bold as /F2, whose
// content is rows: each row a line of cells at the x positions given,
// 14 points apart from y down, in bold when the row says so.
func alignedDoc(y int, xs []int, rows []struct {
	bold  bool
	cells []string
}, before, after string) synthDoc {
	var sb strings.Builder
	sb.WriteString(before)
	for i, r := range rows {
		font := "F1"
		if r.bold {
			font = "F2"
		}
		for k, c := range r.cells {
			if c != "" {
				sb.WriteString(set(font, 10, xs[k], y-14*i, c))
			}
		}
	}
	sb.WriteString(after)
	return synthDoc{Font: fontCourier, Pages: []synthPage{{Content: sb.String(), Fonts: boldFont}}}
}

type row = struct {
	bold  bool
	cells []string
}

// tableBlocks returns the blocks of a document's first page as
// tablesOf describes them.
func tableBlocks(t *testing.T, d synthDoc) string {
	t.Helper()
	doc := mustExtract(t, d.bytes(), nil)
	return tablesOf(doc.Parts[0])
}

func TestAlignedTable(t *testing.T) {
	rows := []row{
		{true, []string{"Station", "Depth", "Count"}},
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
		{false, []string{"East Reef", "15.2", "211"}},
		{false, []string{"West Point", "4.4", "36"}},
	}
	before := para(740, "Text before the table")
	after := para(560, "Text after the table")
	got := tableBlocks(t, alignedDoc(680, []int{72, 200, 300}, rows, before, after))
	want := `paragraph "Text before the table and some more words of the body that go on for a second line of the same paragraph and end on a third line here."
table inferred continued=false header=1 merges=[]
  | Station | Depth | Count |
  | North Bay | 12.5 | 140 |
  | South Cove | 8.0 | 97 |
  | East Reef | 15.2 | 211 |
  | West Point | 4.4 | 36 |
paragraph "Text after the table and some more words of the body that go on for a second line of the same paragraph and end on a third line here."
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	t.Run("columns a space and a half apart", func(t *testing.T) {
		// Narrower than any space a paragraph would leave, wider than one
		// between words; lined up down the rows.
		rows := []row{
			{false, []string{"1939", "1", "647295", "643462"}},
			{false, []string{"1939", "2", "651280", "650013"}},
			{false, []string{"1939", "3", "652650", "681379"}},
			{false, []string{"1939", "4", "585628", "618892"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 111, 132, 183}, rows, "", ""))
		if !strings.HasPrefix(got, "table inferred") || !strings.Contains(got, "| 1939 | 2 | 651280 | 650013 |") {
			t.Errorf("got:\n%s", got)
		}
	})

	t.Run("a cell of two lines", func(t *testing.T) {
		rows := []row{
			{false, []string{"Item", "Use", "Cost"}},
			{false, []string{"Pump", "Moves water", "120"}},
			{false, []string{"", "uphill", ""}},
			{false, []string{"Valve", "Stops flow", "40"}},
			{false, []string{"Gauge", "Reads level", "25"}},
		}
		// The second line of a cell is set closer than the rows are.
		d := alignedDoc(700, []int{72, 200, 330}, rows, "", "")
		d.Pages[0].Content = strings.Replace(d.Pages[0].Content, "200 672 Td (uphill)", "200 676 Td (uphill)", 1)
		got := tableBlocks(t, d)
		if !strings.Contains(got, "| Pump | Moves water uphill | 120 |") || strings.Count(got, "\n  |") != 4 {
			t.Errorf("got:\n%s", got)
		}
	})

	t.Run("rows with the first cell empty, as far apart as the others", func(t *testing.T) {
		// All rows as far apart: a row with its first cell empty is a
		// row, not more lines of the cells of the row over it.
		rows := []row{
			{false, []string{"Korn", "19:15", "Main stage"}},
			{false, []string{"Staind", "14:40", "Main stage"}},
			{false, []string{"Bane", "13:00", "Tent"}},
			{false, []string{"", "15:05", "Tent"}},
			{false, []string{"", "13:45", "Second stage"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 200, 300}, rows, "", ""))
		if !strings.Contains(got, "|  | 15:05 | Tent |") || !strings.Contains(got, "|  | 13:45 | Second stage |") {
			t.Errorf("got:\n%s", got)
		}
	})

	t.Run("tables side by side", func(t *testing.T) {
		// A name and a time for each of two stages, one list longer:
		// two tables, each read down.
		rows := []row{
			{false, []string{"Faith No More", "21:00 - 22:45", "Motley Crue", "20:35 - 21:45"}},
			{false, []string{"Korn", "19:15 - 20:30", "Opeth", "19:10 - 20:00"}},
			{false, []string{"Limp Bizkit", "17:45 - 18:45", "Lacuna Coil", "18:00 - 18:45"}},
			{false, []string{"", "", "Voivod", "16:20 - 16:50"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 200, 330, 450}, rows, "", ""))
		want := `table inferred continued=false header=0 merges=[]
  | Faith No More | 21:00 - 22:45 |
  | Korn | 19:15 - 20:30 |
  | Limp Bizkit | 17:45 - 18:45 |
table inferred continued=false header=0 merges=[]
  | Motley Crue | 20:35 - 21:45 |
  | Opeth | 19:10 - 20:00 |
  | Lacuna Coil | 18:00 - 18:45 |
  | Voivod | 16:20 - 16:50 |
`
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("columns of words and numbers in turn are one table", func(t *testing.T) {
		// The kinds of the columns repeat, but every row is full: one
		// table, not two.
		rows := []row{
			{false, []string{"Ann Baker", "34", "Leeds", "2041"}},
			{false, []string{"Carl Dunn", "51", "York", "1187"}},
			{false, []string{"Eve Fox", "27", "Bath", "3302"}},
			{false, []string{"Gus Hart", "45", "Hull", "2954"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 200, 260, 380}, rows, "", ""))
		if strings.Count(got, "table inferred") != 1 || !strings.Contains(got, "| Ann Baker | 34 | Leeds | 2041 |") {
			t.Errorf("got:\n%s", got)
		}
	})

	t.Run("bold throughout is no header", func(t *testing.T) {
		rows := []row{
			{true, []string{"Alpha", "1", "one"}},
			{true, []string{"Beta", "2", "two"}},
			{true, []string{"Gamma", "3", "three"}},
			{true, []string{"Delta", "4", "four"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 200, 300}, rows, "", ""))
		if !strings.HasPrefix(got, "table inferred continued=false header=0") {
			t.Errorf("got:\n%s", got)
		}
	})

	t.Run("a label of a group in bold is no header", func(t *testing.T) {
		rows := []row{
			{true, []string{"Coast", "", ""}},
			{false, []string{"North Bay", "12.5", "140"}},
			{false, []string{"South Cove", "8.0", "97"}},
			{false, []string{"East Reef", "15.2", "211"}},
		}
		got := tableBlocks(t, alignedDoc(700, []int{72, 200, 300}, rows, "", ""))
		if !strings.Contains(got, "header=0") {
			t.Errorf("got:\n%s", got)
		}
	})
}

// The rows of three tables set side by side, a name and a time in each,
// and where their columns are.
var (
	threeTables = [][6]string{
		{"Faith No More", "21:00", "Motley Crue", "20:35", "Ghost", "22:10"},
		{"Korn", "19:15", "Opeth", "19:10", "Mastodon", "20:40"},
		{"Limp Bizkit", "17:45", "Lacuna Coil", "18:00", "Gojira", "18:30"},
		{"", "", "Voivod", "16:20", "", ""},
	}
	threeTablesAt   = []int{40, 140, 220, 320, 400, 500}
	threeTablesWant = `table inferred continued=false header=0 merges=[]
  | Faith No More | 21:00 |
  | Korn | 19:15 |
  | Limp Bizkit | 17:45 |
table inferred continued=false header=0 merges=[]
  | Motley Crue | 20:35 |
  | Opeth | 19:10 |
  | Lacuna Coil | 18:00 |
  | Voivod | 16:20 |
table inferred continued=false header=0 merges=[]
  | Ghost | 22:10 |
  | Mastodon | 20:40 |
  | Gojira | 18:30 |
`
)

// checkThreeTables reads a page of the three tables and requires them,
// each with a box of its own columns, and lines that are those of the
// part, one for each name and time.
func checkThreeTables(t *testing.T, content string) {
	t.Helper()
	data := synthDoc{Font: fontCourier, Pages: []synthPage{{Content: content}}}.bytes()
	doc := mustExtract(t, data, nil)
	part := &doc.Parts[0]
	if got := tablesOf(*part); got != threeTablesWant {
		t.Fatalf("got:\n%s\nwant:\n%s", got, threeTablesWant)
	}
	for i := 1; i < len(part.Blocks); i++ {
		if a, b := part.Blocks[i-1].Loc.BBox, part.Blocks[i].Loc.BBox; a.X1 >= b.X0 {
			t.Errorf("the boxes of tables %d and %d overlap: %v and %v", i-1, i, a, b)
		}
	}
	f, err := gofastpdf.OpenBytes(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := f.Page(1)
	lines, err := page.Lines()
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 20 {
		t.Errorf("%d lines, want 20: a name or a time each", len(lines))
	}
	if diff := linesAgainstPart(lines, part); diff != "" {
		t.Errorf("the lines: %s\n%s", diff, describe(part))
	}
}

// Tables set side by side are read as one region first, and a line with
// text in two of them is cut where its text passes to the next, so that
// each table has its own lines. The cut was looked for where the segment
// before along the row was of the same line and in another table, which
// holds for a line drawn from left to right by itself. It does not hold
// where a row is two lines whose segments alternate along it, below, nor
// where a line's pieces go back along it, as in the fuzz input
// f16a7306bed52796 (a segment starts where its last piece, drawn behind
// the one before, does); in that input and in the nightly one
// d47c8b5ca69cf52d, text of the part was in two blocks or in none.

// TestTablesSideBySideInTwoPasses: the names of all three tables set in
// one size and drawn first, the times in a larger size drawn after. A
// row is then two lines on one baseline whose cells alternate along it:
// a name, a time, a name, a time, a name, a time. Neither line was cut:
// the tables' boxes covered the others, and Lines gave the same lines to
// more than one table.
func TestTablesSideBySideInTwoPasses(t *testing.T) {
	var sb strings.Builder
	for _, pass := range []struct{ size, first int }{{10, 0}, {12, 1}} {
		for i, r := range threeTables {
			sb.WriteString(fmt.Sprintf("BT /F1 %d Tf ", pass.size))
			for k := pass.first; k < len(r); k += 2 {
				if r[k] != "" {
					sb.WriteString(fmt.Sprintf("1 0 0 1 %d %d Tm (%s) Tj ", threeTablesAt[k], 600-16*i, r[k]))
				}
			}
			sb.WriteString("ET\n")
		}
	}
	checkThreeTables(t, sb.String())
}

// Text set in columns that is not a table stays paragraphs.
func TestAlignedNotTables(t *testing.T) {
	cases := map[string]struct {
		xs   []int
		rows []row
	}{
		"two columns of prose": {[]int{72, 320}, []row{
			{false, []string{"The committee met on the", "Members asked about the"}},
			{false, []string{"first day of the month to", "costs of the new building"}},
			{false, []string{"discuss the budget for the", "and the schedule for its"}},
			{false, []string{"coming year and its plans.", "completion by the spring."}},
		}},
		"a list with bullets": {[]int{72, 90}, []row{
			{false, []string{"\267", "Jackson County"}},
			{false, []string{"\267", "Harrison County"}},
			{false, []string{"\267", "Hancock County"}},
			{false, []string{"\267", "Stone County"}},
		}},
		"a numbered list": {[]int{72, 100}, []row{
			{false, []string{"1.", "Open the valve"}},
			{false, []string{"2.", "Fill the tank"}},
			{false, []string{"3.", "Close the valve"}},
			{false, []string{"4.", "Read the gauge"}},
		}},
		"a table of contents": {[]int{72, 400}, []row{
			{false, []string{"Introduction . . . . . . . .", "1"}},
			{false, []string{"Methods . . . . . . . . . . .", "4"}},
			{false, []string{"Results . . . . . . . . . . .", "9"}},
			{false, []string{"Discussion . . . . . . . . .", "15"}},
		}},
		"names set in columns": {[]int{72, 220, 368}, []row{
			{false, []string{"Ann Baker", "Carl Dunn", "Eve Fox"}},
			{false, []string{"Gus Hart", "Ida Jones", "Kim Lee"}},
			{false, []string{"Max Neal", "Ora Pike", "Quin Ross"}},
			{false, []string{"Sam Tate", "Uma Vale", "Will York"}},
		}},
		"code with its comments": {[]int{72, 250}, []row{
			{false, []string{"mov eax, 1", "// count"}},
			{false, []string{"add eax, ebx", "// add the step"}},
			{false, []string{"cmp eax, 10", "// at the end?"}},
			{false, []string{"jne loop", "// go round"}},
		}},
		"a time scale repeated for each stage": {[]int{72, 200, 330}, []row{
			{false, []string{"11:25", "11:25", "11:25"}},
			{false, []string{"11:30", "11:30", "11:30"}},
			{false, []string{"11:35", "11:35", "11:35"}},
			{false, []string{"11:40", "11:40", "11:40 Trigger"}},
		}},
		"two rows": {[]int{72, 200, 300}, []row{
			{false, []string{"North Bay", "12.5", "140"}},
			{false, []string{"South Cove", "8.0", "97"}},
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := tableBlocks(t, alignedDoc(700, c.xs, c.rows, "", ""))
			if strings.Contains(got, "table") {
				t.Errorf("a table:\n%s", got)
			}
		})
	}
}

// The lines of a table found by alignment are in Page.Lines.
func TestAlignedTableLines(t *testing.T) {
	rows := []row{
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
		{false, []string{"East Reef", "15.2", "211"}},
	}
	d := alignedDoc(700, []int{72, 200, 300}, rows, "", "")
	lines, part := linesOf(t, d.bytes(), &gofastcore.Options{}, 1)
	if len(part.Blocks) != 1 || part.Blocks[0].Table == nil {
		t.Fatalf("%s", tablesOf(part))
	}
	var texts []string
	for _, l := range lines {
		texts = append(texts, fmt.Sprintf("%d %s", l.Block, l.Text))
	}
	if got := strings.Join(texts, "|"); !strings.Contains(got, "North Bay") || !strings.Contains(got, "211") {
		t.Errorf("lines %q", texts)
	}
}

// A table is found among the text of one set of display reasons, never
// across two: what has another reason than its table's stays a block of
// its own with it, as in a tagged table (tables_test.go). Text with no
// reason and text drawn with no ink, as a scan's, have tables; text in
// a layer that is off has none (layout.PageText).
func TestAlignedTableDisplay(t *testing.T) {
	rows := []row{
		{false, []string{"North Bay", "12.5", "140"}},
		{false, []string{"South Cove", "8.0", "97"}},
		{false, []string{"East Reef", "15.2", ""}},
		{false, []string{"West Point", "4.4", "36"}},
	}
	t.Run("a cell drawn with no ink", func(t *testing.T) {
		// The third row's last cell is in render mode 3.
		d := alignedDoc(680, []int{72, 200, 300}, rows, "", "BT 3 Tr /F1 10 Tf 300 652 Td (211) Tj 0 Tr ET\n")
		want := `table inferred continued=false header=0 merges=[]
  | North Bay | 12.5 | 140 |
  | South Cove | 8.0 | 97 |
  | East Reef | 15.2 |  |
  | West Point | 4.4 | 36 |
paragraph no_ink "211"
`
		if got := tableBlocks(t, d); got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("a scan's table, drawn with no ink", func(t *testing.T) {
		full := append([]row(nil), rows...)
		full[2] = row{false, []string{"East Reef", "15.2", "211"}}
		doc := mustExtract(t, alignedDoc(680, []int{72, 200, 300}, full, "3 Tr\n", "").bytes(), nil)
		if b := doc.Parts[0].Blocks; len(b) != 1 || b[0].Table == nil || b[0].Display != gofastcore.DisplayNoInk {
			t.Fatalf("not one table drawn with no ink: %s", tablesOf(doc.Parts[0]))
		}
		want := `table inferred continued=false header=0 merges=[]
  | North Bay | 12.5 | 140 |
  | South Cove | 8.0 | 97 |
  | East Reef | 15.2 | 211 |
  | West Point | 4.4 | 36 |
`
		if got := tablesOf(doc.Parts[0]); got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("a table in a layer that is off", func(t *testing.T) {
		full := append([]row(nil), rows...)
		full[2] = row{false, []string{"East Reef", "15.2", "211"}}
		d := alignedDoc(680, []int{72, 200, 300}, full, "/OC /Layer BDC\n", "EMC\n")
		d.Objects = []string{"<< /Type /OCG /Name (Off) >>"}
		d.Catalog = "/OCProperties << /OCGs [1 0 R] /D << /OFF [1 0 R] >> >>"
		d.Pages[0].Resources = "/Properties << /Layer 1 0 R >>"
		doc := mustExtract(t, d.bytes(), nil)
		var text []string
		for _, b := range doc.Parts[0].Blocks {
			if b.Table != nil || b.Display != gofastcore.DisplayHidden {
				t.Errorf("a %s block with display %q: %q", b.Kind, b.Display, b.Text)
			}
			text = append(text, b.Text)
		}
		if got := strings.Join(text, " "); !strings.Contains(got, "North Bay") || !strings.Contains(got, "211") {
			t.Errorf("the text of the layer: %q", got)
		}
	})
}

// Glyphs whose text is white space that cleaning takes off (here U+3000,
// by the font's ToUnicode map) line up as cells do, but hold nothing:
// they are in no cell. A table of nothing is no table, and the page has
// no block; a row of them in a table is no row of it.
func TestAlignedTableOfNothing(t *testing.T) {
	blank := func(x, y int) string { return set("F3", 10, x, y, "AA") }
	font := []string{pdftest.Stream("", toUnicodeCMap("<00> <FF>", "<41> <3000>"))}
	const fonts = "/F3 << /Type /Font /Subtype /Type1 /BaseFont /Courier /ToUnicode 1 0 R >>"
	t.Run("a table of nothing", func(t *testing.T) {
		var sb strings.Builder
		for i := range 4 {
			for _, x := range []int{72, 200, 300} {
				sb.WriteString(blank(x, 680-14*i))
			}
		}
		doc := mustExtract(t, synthDoc{Font: fontCourier, Objects: font, Pages: []synthPage{{Content: sb.String(), Fonts: fonts}}}.bytes(), nil)
		if got := tablesOf(doc.Parts[0]); got != "" {
			t.Errorf("got:\n%s", got)
		}
	})
	t.Run("a row of nothing in a table", func(t *testing.T) {
		d := alignedDoc(680, []int{72, 200, 300}, []row{
			{false, []string{"North Bay", "12.5", "140"}},
			{false, []string{"South Cove", "8.0", "97"}},
			{false, []string{"East Reef", "15.2", "211"}},
			{false, []string{"West Point", "4.4", "36"}},
		}, "", blank(72, 659)+blank(200, 659)+blank(300, 659))
		d.Objects = font
		d.Pages[0].Fonts += " " + fonts
		want := `table inferred continued=false header=0 merges=[]
  | North Bay | 12.5 | 140 |
  | South Cove | 8.0 | 97 |
  | East Reef | 15.2 | 211 |
  | West Point | 4.4 | 36 |
`
		if got := tablesOf(doc(t, d)); got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	})
}

func doc(t *testing.T, d synthDoc) gofastcore.Part { return mustExtract(t, d.bytes(), nil).Parts[0] }

// Some programs move to the next cell of a row with a space set wide by
// word spacing, and draw the cell where the space ends: no gap is left
// between the strings. The space is the gap; the row is cells, and the
// rows a table.
func TestAlignedTableWideSpaces(t *testing.T) {
	xs := []int{72, 200, 300}
	rows := [][]string{
		{"Station", "Depth", "Count"},
		{"North", "12.5", "140"},
		{"Southern", "8.0", "97"},
		{"East", "15.2", "211"},
		{"Westerly", "4.4", "36"},
	}
	var sb strings.Builder
	sb.WriteString(para(740, "Text before the table"))
	for i, r := range rows {
		fmt.Fprintf(&sb, "BT /F1 10 Tf %d %d Td ", xs[0], 680-14*i)
		for k, c := range r {
			if k+1 < len(r) {
				// The cell, a space, and word spacing up to the next column.
				fmt.Fprintf(&sb, "%d Tw (%s ) Tj ", xs[k+1]-xs[k]-6*len(c)-6, c)
			} else {
				fmt.Fprintf(&sb, "(%s) Tj ", c)
			}
		}
		sb.WriteString("ET\n")
	}
	sb.WriteString("BT 0 Tw ET\n" + para(560, "Text after the table"))
	got := tableBlocks(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: sb.String()}}})
	for _, want := range []string{"table inferred", "Station | Depth | Count", "Southern | 8.0 | 97", "Westerly | 4.4 | 36"} {
		if !strings.Contains(got, want) {
			t.Fatalf("%q is not in:\n%s", want, got)
		}
	}
}

// A program can set the word spacing for one space of a line, the one
// that is a tab, and take it back after each of the others with a move
// in the array. The space left wide is a tab; the others are spaces.
func TestTabByWordSpacing(t *testing.T) {
	content := "BT /F1 10 Tf 60 Tw 72 700 Td [(HWM High )6000(Water )6000(Mark)] TJ ET\n" +
		"BT /F1 10 Tf 66 Tw 72 686 Td [(IA Individual )6600(Assistance)] TJ ET\n" +
		// A justified line: its spaces are all as wide, and stay spaces.
		"BT /F1 10 Tf 30 Tw 72 640 Td (words set far apart) Tj ET\n"
	doc := mustExtract(t, synthDoc{Font: fontCourier, Pages: []synthPage{{Content: content}}}.bytes(), nil)
	var sb strings.Builder
	for _, b := range doc.Parts[0].Blocks {
		sb.WriteString(b.Text + "\n")
	}
	got := sb.String()
	for _, want := range []string{"HWM\tHigh Water Mark", "IA\tIndividual Assistance", "words set far apart"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in:\n%q", want, got)
		}
	}
}

// A table is one table however many rows it has: a region is not ended
// by a count of its rows, and the page's text budget is what bounds it.
// Two pages of 9,000 rows each, read with one worker and with eight.
func TestAlignedTableManyRows(t *testing.T) {
	const n = 9000
	page := func(p int) synthPage {
		var sb strings.Builder
		sb.WriteString("BT /F1 10 Tf\n")
		for i := range n {
			cells := []string{fmt.Sprintf("Item %d-%d", p, i), fmt.Sprintf("%d.5", i%97), fmt.Sprint(i % 1000)}
			for k, c := range cells {
				fmt.Fprintf(&sb, "1 0 0 1 %d %d Tm (%s) Tj\n", 72+k*110, 72+(n-i)*12, c)
			}
		}
		sb.WriteString("ET")
		return synthPage{Content: sb.String(), MediaBox: fmt.Sprintf("[0 0 612 %d]", 144+n*12)}
	}
	data := synthDoc{Font: fontCourier, Pages: []synthPage{page(1), page(2)}}.bytes()
	one := mustExtract(t, data, &gofastcore.Options{Workers: 1})
	for p, part := range one.Parts {
		if len(part.Blocks) != 1 || part.Blocks[0].Table == nil {
			t.Fatalf("page %d: %d blocks, want one table", p+1, len(part.Blocks))
		}
		rows := part.Blocks[0].Table.Rows
		if len(rows) != n || rows[0][0] != fmt.Sprintf("Item %d-0", p+1) || rows[n-1][0] != fmt.Sprintf("Item %d-%d", p+1, n-1) {
			t.Errorf("page %d: %d rows, from %q to %q", p+1, len(rows), rows[0], rows[len(rows)-1])
		}
		if len(part.Warnings) != 0 {
			t.Errorf("page %d: warnings %v", p+1, part.Warnings)
		}
	}
	if diff := sameDocument(one, mustExtract(t, data, &gofastcore.Options{Workers: 8})); diff != "" {
		t.Errorf("one worker and eight: %s", diff)
	}
}
