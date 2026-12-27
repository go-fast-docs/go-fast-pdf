// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"strconv"
	"strings"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// Inline spans: bold and italic, and links (Options.Spans).
//
// The layout makes the spans (layout.spansOf): bold and italic by the
// fonts of the words, and links by the words that a link covers, a word
// as a whole. The links are the link annotations of the page, read
// here: the boxes of each (its quadrilaterals, or its rectangle) and its
// target, the address of a URI action, or, for a destination in the
// document, "#page=N", the open parameter of a PDF for page N. A link
// that goes to another file, launches something or is hidden has no
// span; an address longer than maxHrefBytes neither. Link targets count
// against the limit on text with the block they are in.

// maxHrefBytes is the longest address of a link that is kept.
const maxHrefBytes = 4096

// pageLink is the link that annotation a of a page makes, if it makes
// one: an address, or a page of the document, and where it is. The
// control characters removed from an address that is kept are counted
// in rm.
func pageLink(f *file.File, a syntax.Value, m [6]float64, dests *destinations, limits *file.Cuts, rm *removed) (layout.Link, bool) {
	if !a.IsDict() || !f.Resolve(a.Get("Subtype")).IsName("Link") {
		return layout.Link{}, false
	}
	const hidden, noView = 1 << 1, 1 << 5
	if flags, _ := f.Resolve(a.Get("F")).Integer(); flags&(hidden|noView) != 0 {
		return layout.Link{}, false
	}
	href := ""
	var controls int64
	act := f.Resolve(a.Get("A"))
	switch {
	case act.IsDict() && f.Resolve(act.Get("S")).IsName("URI"):
		if uri := f.Resolve(act.Get("URI")); uri.Kind == syntax.String {
			if plainHref(uri.Data) {
				href = string(uri.Data) // nothing to remove or trim
			} else {
				href, controls = cleanCounted(strings.ToValidUTF8(string(uri.Data), ""))
				href = strings.TrimSpace(href)
			}
		}
	case a.Has("Dest") || act.IsDict() && f.Resolve(act.Get("S")).IsName("GoTo"):
		if dests != nil {
			if part, _ := dests.target(a); part > 0 {
				href = "#page=" + strconv.Itoa(part)
			}
		}
	}
	if href == "" {
		return layout.Link{}, false
	}
	if len(href) > maxHrefBytes {
		limits.Add(boundHref, 1, 0)
		return layout.Link{}, false
	}
	l := layout.Link{Href: href}
	if q := f.Resolve(a.Get("QuadPoints")).Elems(); len(q) >= 8 && len(q)%8 == 0 {
		for i := 0; i+8 <= len(q) && len(l.Boxes) < 64; i += 8 {
			var r gofastcore.Rect
			for k := range 4 {
				x, y := f.Resolve(q[i+2*k]).Number(), f.Resolve(q[i+2*k+1]).Number()
				dx, dy := m[0]*x+m[2]*y+m[4], m[1]*x+m[3]*y+m[5]
				if k == 0 {
					r = gofastcore.Rect{X0: dx, Y0: dy, X1: dx, Y1: dy}
				}
				r = gofastcore.Rect{X0: min(r.X0, dx), Y0: min(r.Y0, dy), X1: max(r.X1, dx), Y1: max(r.Y1, dy)}
			}
			if r.X0 == r.X0 && r.Y0 == r.Y0 && r.X1 == r.X1 && r.Y1 == r.Y1 { // not NaN
				l.Boxes = append(l.Boxes, r)
			}
		}
	}
	if len(l.Boxes) == 0 {
		if r := rectOnPage(f, a.Get("Rect"), m); r.X1 > r.X0 && r.Y1 > r.Y0 {
			l.Boxes = append(l.Boxes, r)
		}
	}
	if len(l.Boxes) == 0 {
		return l, false
	}
	rm.add(int(controls))
	return l, true
}

// plainHref reports whether an address is printable ASCII, without a
// space: what pageLink removes from an address (bytes that are not
// UTF-8, control characters) and trims from its ends (white space) is
// not in it, and it is kept as it is written.
func plainHref(b []byte) bool {
	for _, c := range b {
		if c <= ' ' || c >= 0x7F {
			return false
		}
	}
	return true
}

// cutSpans keeps the spans of a block whose first n bytes of text were
// taken away: the marker of a list item or of a note. b.Text is what is
// left, the tail of the text the spans were made for.
func cutSpans(b *gofastcore.Block, n int) {
	if b.Spans = gofastcore.AppendSpansIn(b.Spans[:0], b.Spans, n, n+len(b.Text), b.Text); len(b.Spans) == 0 {
		b.Spans = nil
	}
}

// blockBytes is what a block takes from the limit on text: its cost, its
// text, its marker, the targets of its links, its anchor, its page
// label, the target of its image when the image is a link (Image.Href)
// and the rows and the cells of its table, with the details of its cells
// and the targets of their links, and the page labels of its rows and
// columns.
func blockBytes(b *gofastcore.Block) int {
	n := gofastcore.BlockCost + len(b.Text) + len(b.Marker) + len(b.Loc.Anchor) + len(b.Loc.PageLabel)
	if b.Image != nil {
		n += len(b.Image.Href)
	}
	if t := b.Table; t != nil {
		n += gofastcore.RowCost*len(t.Rows) + gofastcore.DetailCost*len(t.Cells)
		for _, row := range t.Rows {
			for _, cell := range row {
				n += gofastcore.CellCost + len(cell)
			}
		}
	}
	for i := range b.Spans {
		n += len(b.Spans[i].Href)
	}
	if t := b.Table; t != nil {
		for i := range t.Cells {
			n += len(t.Cells[i].Href)
		}
		for i := range t.RowLocs {
			n += len(t.RowLocs[i].PageLabel)
		}
		for i := range t.ColLocs {
			n += len(t.ColLocs[i].PageLabel)
		}
	}
	return n
}
