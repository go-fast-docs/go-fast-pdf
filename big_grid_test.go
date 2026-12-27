// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf_test

import (
	"bytes"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"

	gofastpdf "github.com/go-fast-docs/go-fast-pdf"
	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// drawing is a page of level and upright rules and of words, with y down.
type drawing struct {
	w, h  float64
	rules [][4]float64
	tiles [][4]float64 // filled boxes, the grounds of cells
	words []string
	at    [][2]float64
}

func (d *drawing) word(x, y float64, s string) {
	d.words, d.at = append(d.words, s), append(d.at, [2]float64{x, y})
}

func (d *drawing) pdf() pdftest.PageSpec {
	var c strings.Builder
	c.WriteString("0.5 w 0.9 g\n")
	for _, t := range d.tiles {
		fmt.Fprintf(&c, "%g %g %g %g re f\n", t[0], d.h-t[3], t[2]-t[0], t[3]-t[1])
	}
	c.WriteString("0 g\n")
	for _, r := range d.rules {
		fmt.Fprintf(&c, "%g %g m %g %g l S\n", r[0], d.h-r[1], r[2], d.h-r[3])
	}
	for i, at := range d.at {
		fmt.Fprintf(&c, "BT /F1 4 Tf %g %g Td (%s) Tj ET\n", at[0], d.h-at[1], d.words[i])
	}
	return pdftest.PageSpec{Content: c.String(), MediaBox: fmt.Sprintf("[0 0 %g %g]", d.w, d.h)}
}

func (d *drawing) xps() string {
	var c strings.Builder
	for _, t := range d.tiles {
		fmt.Fprintf(&c, `<Path Data="M %g,%g L %g,%g L %g,%g L %g,%g Z" Fill="#FFE5E5E5"/>`, t[0], t[1], t[2], t[1], t[2], t[3], t[0], t[3])
	}
	for _, r := range d.rules {
		fmt.Fprintf(&c, `<Path Data="M %g,%g L %g,%g" Stroke="#FF000000" StrokeThickness="0.5"/>`, r[0], r[1], r[2], r[3])
	}
	for i, at := range d.at {
		c.WriteString(xpstest.Glyphs(at[0], at[1], 4, d.words[i], ""))
	}
	return xpstest.Page(xpstest.XPS, d.w, d.h, c.String())
}

// ruledRows is a table drawn with rules: a row of cols cells with a word
// each, over two cells with rows-1 lines each that no rules part. Its grid
// is rows times cols, from few words.
func ruledRows(rows, cols int) *drawing {
	right, end := float64(10+20*cols), float64(30+5*(rows-1)+4)
	d := &drawing{w: right + 10, h: end + 10}
	for _, y := range []float64{10, 30, end} {
		d.rules = append(d.rules, [4]float64{10, y, right, y})
	}
	for k := range cols + 1 {
		x := float64(10 + 20*k)
		d.rules = append(d.rules, [4]float64{x, 10, x, 30})
		if k == 0 || k == cols/2 || k == cols {
			d.rules = append(d.rules, [4]float64{x, 30, x, end})
		}
		if k < cols {
			d.word(x+2, 22, fmt.Sprintf("h%d", k))
		}
	}
	for c := range 2 {
		for r := range rows - 1 {
			d.word(float64(12+20*(cols/2)*c), float64(35+5*r), fmt.Sprintf("%d", 1000*(c+1)+r))
		}
	}
	return d
}

// fewFull is rows lines that line up, of which three have a word in each of
// cols columns and the others one: a grid by how the text lines up, and no
// table.
func fewFull(rows, cols int) *drawing {
	d := &drawing{w: float64(20 + 20*cols), h: float64(30 + 5*rows)}
	for r := range rows {
		for k := range cols {
			if r < 3 || k == 0 {
				d.word(float64(10+20*k), float64(10+5*r), fmt.Sprintf("%d", 1000*(r+1)+k))
			}
		}
	}
	return d
}

const bigGridMessage = "a grid of more than 262144 cells (rows times columns) is not given as a table; its text is laid out as the rest of the page is"

// tableWords is the words of a part, and the cells of the largest of its
// tables, rows times columns.
func tableWords(p *gofastcore.Part) (words []string, cells int) {
	for _, b := range p.Blocks {
		if b.Table == nil {
			words = append(words, strings.Fields(b.Text)...)
			continue
		}
		cells = max(cells, len(b.Table.Rows)*len(b.Table.Rows[0]))
		for _, r := range b.Table.Rows {
			for _, c := range r {
				words = append(words, strings.Fields(c)...)
			}
		}
	}
	return words, cells
}

// A grid of 262,144 cells is a table and one of a cell more is none, in a
// PDF and in an XPS document, with any number of workers: the page says so
// and has each word once, where it has it when no table is looked for by
// rules. That can be a smaller table: of the two wide cells here, whose
// lines line up.
func TestGridOfTooManyCells(t *testing.T) {
	small := ruledRows(5, 4)
	for _, c := range []struct {
		name  string
		d     *drawing
		cells int // of the table that the page has
		big   bool
	}{
		{"rules, 512 x 512", ruledRows(512, 512), 512 * 512, false},
		{"rules, 545 x 481", ruledRows(545, 481), 2 * 544, true},
		{"lined up, 512 x 512", fewFull(512, 512), 0, false},
		{"lined up, 545 x 481", fewFull(545, 481), 0, true},
	} {
		pages := []*drawing{small, c.d, small, c.d, small}
		var specs []pdftest.PageSpec
		var fixed []string
		for _, d := range pages {
			specs, fixed = append(specs, d.pdf()), append(fixed, d.xps())
		}
		for format, data := range map[string][]byte{
			"pdf": pdftest.Doc(pdftest.DocOptions{}, specs...).Bytes(),
			"xps": xpstest.Document(xpstest.XPS, fixed...).Bytes(),
		} {
			name := c.name + ", " + format
			doc := mustExtract(t, data, &gofastcore.Options{Workers: 1, Spans: true})
			if again := mustExtract(t, data, &gofastcore.Options{Workers: 8, Spans: true}); !reflect.DeepEqual(doc, again) {
				t.Errorf("%s: 8 workers give another document than 1", name)
			}
			if _, n := tableWords(&doc.Parts[0]); n != 5*4 || len(doc.Parts[0].Warnings) > 0 {
				t.Errorf("%s: the page before: a table of %d cells, warnings %v", name, n, doc.Parts[0].Warnings)
			}
			e := &gofastpdf.Extractor{NoRuledTables: true}
			f, err := e.OpenBytes(data, &gofastcore.Options{Spans: true})
			if err != nil {
				t.Fatal(err)
			}
			for _, i := range []int{1, 3} {
				part := &doc.Parts[i]
				words, cells := tableWords(part)
				w, warned := warning(part.Warnings, gofastcore.WarnLimitExceeded)
				if cells != c.cells || warned != c.big || warned && w.Message != bigGridMessage {
					t.Errorf("%s: a table of %d cells, want %d, warnings %v", name, cells, c.cells, part.Warnings)
				}
				slices.Sort(words)
				want := slices.Clone(c.d.words)
				slices.Sort(want)
				if !slices.Equal(words, want) {
					t.Errorf("%s: %d words, want %d, each once", name, len(words), len(want))
				}
				if !c.big {
					continue
				}
				p, err := f.Page(i + 1)
				if err != nil {
					t.Fatal(err)
				}
				plain, err := p.Part()
				if err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(part.Blocks, plain.Blocks) {
					t.Errorf("%s: the text is laid out otherwise than without rules", name)
				}
			}
			f.Close()
		}
	}
}

// A page that is laid out again, without a tagged table that it does not
// bear out, says once that it has a grid of too many cells.
func TestGridOfTooManyCellsOnAPageLaidOutTwice(t *testing.T) {
	d := tableDoc()
	// The two rows of the table each in the place of the other.
	c := strings.NewReplacer(" 680 ", " 660 ", " 660 ", " 680 ").Replace(d.Pages[0].Content)
	big := ruledRows(545, 481)
	var sb strings.Builder
	for _, r := range big.rules {
		fmt.Fprintf(&sb, "%g %g m %g %g l S\n", r[0], -r[1], r[2], -r[3])
	}
	for i, at := range big.at {
		fmt.Fprintf(&sb, "BT /F1 4 Tf %g %g Td (%s) Tj ET\n", at[0], -at[1], big.words[i])
	}
	d.Pages[0].Content = c + "0.5 w\n" + sb.String()
	d.Pages[0].Extra += fmt.Sprintf(" /MediaBox [0 %g %g 792]", -big.h, big.w)
	doc := mustExtract(t, d.bytes(), nil)
	for _, b := range doc.Parts[0].Blocks {
		if b.Kind == gofastcore.KindTable && b.Origin == gofastcore.OriginNative {
			t.Errorf("the tagged table is given: the page is laid out once\n%s", tablesOf(doc.Parts[0]))
		}
	}
	if w, ok := warning(doc.Parts[0].Warnings, gofastcore.WarnLimitExceeded); !ok || w.Message != bigGridMessage {
		t.Errorf("warnings %+v", doc.Parts[0].Warnings)
	}
}

// tied is a grid of n rows and n columns of which the first two columns are
// one cell each, with lines of text, and the others are empty: drawn with
// rules, or as boxes that are filled.
func tied(n, lines int, filled bool) *drawing {
	row := math.Ceil(float64(5*lines+10) / float64(n)) // the height of a row
	end, right := 10+row*float64(n), float64(10+20*n)
	d := &drawing{w: right + 10, h: end + 10}
	if filled {
		d.tiles = append(d.tiles, [4]float64{10, 10, 30, end}, [4]float64{30, 10, 50, end})
		for r := range n {
			for k := 2; k < n; k++ {
				x, y := float64(10+20*k), 10+row*float64(r)
				d.tiles = append(d.tiles, [4]float64{x, y, x + 20, y + row})
			}
		}
	} else {
		for r := range n + 1 {
			x, y := 50.0, 10+row*float64(r)
			if r == 0 || r == n {
				x = 10
			}
			d.rules = append(d.rules, [4]float64{x, y, right, y})
		}
		for k := range n + 1 {
			d.rules = append(d.rules, [4]float64{float64(10 + 20*k), 10, float64(10 + 20*k), end})
		}
	}
	for q := range lines {
		d.word(12, float64(16+5*q), fmt.Sprint(q))
		d.word(32, float64(16+5*q), fmt.Sprint(q))
	}
	return d
}

// Cells that a tall one ties together, most of them without text, are no
// table: the page has each word once, where it has it without the grid, and
// no warning, for no grid of its is too large.
func TestCellsTiedTogetherWithoutText(t *testing.T) {
	for name, d := range map[string]*drawing{"rules": tied(40, 100, false), "filled boxes": tied(40, 100, true)} {
		for format, data := range map[string][]byte{
			"pdf": pdftest.Doc(pdftest.DocOptions{}, d.pdf()).Bytes(),
			"xps": xpstest.Document(xpstest.XPS, d.xps()).Bytes(),
		} {
			part := mustExtract(t, data, nil).Parts[0]
			e := &gofastpdf.Extractor{NoRuledTables: true}
			plain, err := e.Extract(t.Context(), bytes.NewReader(data), int64(len(data)), nil)
			if err != nil {
				t.Fatal(err)
			}
			words, _ := tableWords(&part)
			slices.Sort(words)
			want := slices.Clone(d.words)
			slices.Sort(want)
			if !slices.Equal(words, want) || !reflect.DeepEqual(part.Blocks, plain.Parts[0].Blocks) || len(part.Warnings) > 0 {
				t.Errorf("%s, %s: %d words, want %d, as without rules; warnings %v", name, format, len(words), len(want), part.Warnings)
			}
		}
	}
}

// The search for tables holds no more for a page than goes with its text
// and, within the bound on a grid, with one grid. What it holds was a
// product of two things that the page chooses, and each of these held more
// than 120 MiB. An XPS document goes the same way from the rules on.
func TestMemoryOfTheSearchForTables(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("the memory of one worker, which the race detector changes")
	}
	for _, c := range []struct {
		name string
		make func() *drawing
		xps  bool
	}{
		{"rows by columns, of cells over several columns", func() *drawing { return ruledRows(2000, 2000) }, true},
		{"rows by columns, of lines of one word", func() *drawing { return fewFull(2000, 2000) }, true},
		{"rows by columns, most without text", func() *drawing {
			d := &drawing{w: 28020, h: 7100} // three of 1,400 columns have text
			for _, y := range []float64{10, 18, 7050} {
				d.rules = append(d.rules, [4]float64{10, y, 28010, y})
			}
			for k := range 1401 {
				d.rules = append(d.rules, [4]float64{float64(10 + 20*k), 10, float64(10 + 20*k), 7050})
			}
			for k := range 3 {
				for r := range 1400 {
					d.word(float64(12+20*k), float64(15+5*r), fmt.Sprint(r))
				}
			}
			return d
		}, true},
		{"cells by lines, rules", func() *drawing { return tied(60, 1000, false) }, true},
		{"cells by lines, filled boxes", func() *drawing { return tied(60, 1000, true) }, true},
		{"the text of a line by the places it is cut at", func() *drawing {
			d := &drawing{w: 60100, h: 100} // prose in 2,000 columns side by side
			for r := range 8 {
				d.word(10, float64(10+5*r), strings.Repeat("of the big) Tj 30 0 Td (", 2000))
			}
			return d
		}, false},
		{"grids around the same text", func() *drawing {
			d := &drawing{w: 6200, h: 6200}
			for i := range 320 {
				lo, hi := float64(2592-8*i), float64(3592+8*i)
				for _, at := range []float64{lo, hi} {
					d.rules = append(d.rules, [4]float64{lo - 3, at, hi + 3, at}, [4]float64{at, lo - 3, at, hi + 3})
				}
			}
			for r := range 900 {
				d.word(2600, float64(2600+r), strings.Repeat("some words of a line ", 20))
			}
			return d
		}, false},
		{"rules of many widths over the same rows", func() *drawing {
			d := &drawing{w: 3000, h: 3400}
			for i := range 125 {
				a, b := float64(5*i), 1.5*float64(i)
				d.rules = append(d.rules, [4]float64{1300 - a, 990 - b, 1900 + a, 990 - b}, [4]float64{1300 - a, 1900 + b, 1900 + a, 1900 + b})
			}
			for r := range 200 {
				for k := range 40 {
					d.word(float64(1305+14*k), 1000+4.3*float64(r), "12")
				}
			}
			return d
		}, false},
		{"gutters by the rules between rows", func() *drawing {
			d := &drawing{w: 320100, h: 4200}
			for i := range 501 {
				d.rules = append(d.rules, [4]float64{5, float64(10 + 8*i), 320020, float64(10 + 8*i)})
			}
			for r := range 500 {
				for k := range 20000 {
					if r == 499 || k == 0 || k == 19999 {
						d.word(float64(10+16*k), float64(16+8*r), "1")
					}
				}
			}
			return d
		}, false},
	} {
		d := c.make()
		files := map[string][]byte{"pdf": pdftest.Doc(pdftest.DocOptions{}, d.pdf()).Bytes()}
		if c.xps {
			files["xps"] = xpstest.Document(xpstest.XPS, d.xps()).Bytes()
		}
		for format, data := range files {
			t.Run(c.name+", "+format, func(t *testing.T) {
				use := limittest.Measure(func() { mustExtract(t, data, &gofastcore.Options{Workers: 1}) })
				t.Log(use)
				if use.Peak > 120<<20 {
					t.Errorf("%v, want 120 MiB at most", use)
				}
			})
		}
	}
}
