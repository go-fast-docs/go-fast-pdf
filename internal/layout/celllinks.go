// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"cmp"
	"slices"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// Links of the cells of tables (Table.Cells).
//
// With the links of the page (Options.Links, which spans ask for), a
// cell of a table links where a link over its text goes. A word of a
// cell is text of a link by the rule that makes a word of a paragraph
// one (Linked), and the link covers of the cell the area of its boxes
// over such words. A link over several cells goes to the cell it covers
// most; a cell that several links go to takes the one that covers most
// of it. Of equals, the first: of the cells in their order, of the
// links in the order of the page. A merged cell's link is at its top
// left, where its text is.

// cellLinks returns where each of n cells links to, "" for a cell that
// links nowhere; nil when none does or the page has no links. words
// gives fn the box of each word of cell k.
func (b *builder) cellLinks(n int, words func(k int, fn func(w gofastcore.Rect))) []string {
	links := b.opts.Links
	if len(links) == 0 || n == 0 {
		return nil
	}
	// The cell each link covers most, and how much of it. No more is kept:
	// each of many links can lie over each of many cells.
	best, most := make([]int32, len(links)), make([]float64, len(links))
	area := make([]float64, len(links)) // of the links over cell k
	var touched []int32                 // those links
	found := false
	for k := 0; k < n && !b.stopped(); k++ {
		words(k, func(w gofastcore.Rect) {
			if b.stopped() {
				return
			}
			b.stats.LinkWords++
			for i := range links {
				for _, r := range links[i].Boxes {
					if !Linked(w, r) {
						continue
					}
					if area[i] == 0 {
						touched = append(touched, int32(i))
					}
					area[i] += (min(w.X1, r.X1) - max(w.X0, r.X0)) * (min(w.Y1, r.Y1) - max(w.Y0, r.Y0))
					break
				}
			}
		})
		for _, i := range touched {
			if area[i] > most[i] {
				best[i], most[i] = int32(k), area[i]
			}
			area[i], found = 0, true
		}
		touched = touched[:0]
	}
	if !found {
		return nil
	}
	// Of the links that go to a cell, the one that covers most of it.
	hrefs := make([]string, n)
	took := make([]float64, n)
	for i := range links {
		if c := best[i]; most[i] > took[c] {
			took[c], hrefs[c] = most[i], links[i].Href
		}
	}
	return hrefs
}

// stopped reports whether the page was called off (Options.Stop).
func (b *builder) stopped() bool { return b.opts.Stop != nil && b.opts.Stop.Load() }

// ended is stopped for the loops of the search for tables, asked before each
// n steps: it looks once in stopEvery of them, which take well under a
// millisecond, so that a page of small tables does not pay for it.
func (b *builder) ended(n int) bool {
	b.steps += n
	return b.steps > stopEvery && b.lookStopped()
}

func (b *builder) lookStopped() bool {
	if stopHook != nil {
		stopHook()
	}
	if b.stopped() {
		return true // and at the next question: steps stays
	}
	b.steps = 0
	return false
}

// stopEvery and stopHook, called at each look, are variables for the tests.
var (
	stopEvery = 1 << 15
	stopHook  func()
)

// segWords gives fn the box of each word of segment s.
func (b *builder) segWords(s seg, fn func(w gofastcore.Rect)) {
	ln := b.lines[s.line]
	ln.lo, ln.hi = s.lo, s.hi
	b.wordsOf(&ln, true, fn)
}

// lineWords gives fn the box of each word of line li.
func (b *builder) lineWords(li int32, fn func(w gofastcore.Rect)) {
	b.wordsOf(&b.lines[li], false, fn)
}

// wordsOf gives fn the box of each word of ln; with build, its text is
// made first, as of a line of its pieces alone, and not kept.
func (b *builder) wordsOf(ln *line, build bool, fn func(w gofastcore.Rect)) {
	if ln.hi <= ln.lo {
		return
	}
	n := len(b.text)
	if build {
		stats := b.stats
		b.lineText(ln)
		b.stats = stats
	}
	b.atomBuf = b.atoms(b.atomBuf[:0], ln)
	b.eachWord(b.text[ln.tlo:ln.thi], b.atomBuf, ln, func(_, _ int, box gofastcore.Rect, _ gofastcore.Style) { fn(box) })
	if build {
		b.text = b.text[:n]
	}
}

// tableCellLinks gives t the links of its cells: hrefs[k] is where the
// cell at(k) links to, its row and its column in t. A cell without text
// in t has none, and a cell that two of hrefs are at has the first.
func tableCellLinks(t *gofastcore.Table, hrefs []string, at func(k int) (row, col int)) {
	for k, h := range hrefs {
		if h == "" {
			continue
		}
		r, c := at(k)
		if r < 0 || r >= len(t.Rows) || c < 0 || c >= len(t.Rows[r]) || t.Rows[r][c] == "" {
			continue
		}
		t.Cells = append(t.Cells, gofastcore.CellDetail{Row: r, Col: c, Href: h})
	}
	slices.SortStableFunc(t.Cells, func(a, c gofastcore.CellDetail) int {
		if d := cmp.Compare(a.Row, c.Row); d != 0 {
			return d
		}
		return cmp.Compare(a.Col, c.Col)
	})
	// One entry for a cell: the first.
	t.Cells = slices.CompactFunc(t.Cells, func(a, c gofastcore.CellDetail) bool { return a.Row == c.Row && a.Col == c.Col })
	if len(t.Cells) == 0 {
		t.Cells = nil
	}
}
