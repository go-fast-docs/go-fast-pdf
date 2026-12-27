// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"

	gofastcore "github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/file"
	"github.com/go-fast-docs/go-fast-pdf/internal/layout"
)

// Scanned pages that hold their text.
//
// A scan made searchable has the text that a program recognised in it on
// the page, with no ink, or painted before the picture that then covers
// it. Both are read off the page as it is: where its pictures are, what
// was painted before them, and what the file declares of its text. No
// picture is decoded for it, so one that is held back
// (Extractor.SkipScanImages) costs nothing.

// scanShare is how much of a page its pictures cover at least, and how
// much of its characters they hide, or have no ink, for the page to be a
// scan that holds its text. Looked at by eye, on pages of 177 documents,
// shares from 30 to 80 percent of the page tell the same documents apart
// but for a few; half is in the middle.
const scanShare = 0.5

// coveredShare is how much of the characters are to be hidden when most of
// them have ink, and only a picture over them hides them. A scan laid over
// its text hides nearly all of it. On a designed page a photo lies over
// text that was left there, and the rest of the text is the page's own. On
// 1,449 documents the scans hid 94 percent or more, and the designed pages
// with other text 77 percent or less.
const coveredShare = 0.85

// maxUnderPairs bounds the runs of text that are not shown, or can be
// covered, and the pictures, that are compared with each other on one
// page. Past it only the largest pictures are compared, one at least, and
// the page says how many were not (boundUnder).
const maxUnderPairs = 1 << 24

// pageScan is what a page says of being a scan that holds its text.
type pageScan struct {
	cover      float64 // the share of the page that pictures cover
	under, all int     // its characters with no ink or under a picture, and all
	noInk      int     // those of under with no ink
	left       int     // pictures left out of the comparison by maxUnderPairs
}

// is reports whether the page is one.
func (s *pageScan) is() bool {
	return s.cover >= scanShare && s.hidden()
}

// hidden reports whether enough of the text is hidden for the page to be
// a scan.
func (s *pageScan) hidden() bool {
	share := scanShare
	if float64(s.noInk) < scanShare*float64(s.all) {
		share = coveredShare
	}
	return s.under > 0 && float64(s.under) >= share*float64(s.all)
}

// pictureBox is where a picture shows on the page as displayed: its box,
// cut to that of its clip.
type pictureBox struct {
	image          int32 // its index in Content.Images
	x0, y0, x1, y1 float64
	covers         int32 // it covers the runs of the text up to here; 0 for none
	under          int   // the characters with no ink in it, or covered by it
}

func (b *pictureBox) area(page *layout.Page) float64 {
	return max(min(b.x1, page.Width)-max(b.x0, 0), 0) * max(min(b.y1, page.Height)-max(b.y0, 0), 0)
}

// scanOf looks at the pictures and the text of a page, and returns the
// pictures it compared, in their order, with how much text is under
// each. Neither c nor page is kept or changed. White space is not
// counted.
func scanOf(c *extract.Content, page *layout.Page) (s pageScan, boxes []pictureBox) {
	if len(c.Images) == 0 || !(page.Width > 0 && page.Height > 0) {
		return s, nil
	}
	covers := int32(0) // the text that any picture covers is before here
	for i := range c.Images {
		if img := &c.Images[i]; !img.SeeThrough && !img.ClipShape && !img.OptionalOff && !img.NoPaint {
			covers = max(covers, img.After)
		}
	}
	if covers == 0 && c.Inked {
		return s, nil // all of the text has ink, over the pictures: the usual page
	}
	asked := 0 // the runs to compare with the pictures
	for i := range c.Runs {
		if r := &c.Runs[i]; r.Off+r.Len <= covers || !c.Inked && r.NoInk() {
			asked++
		}
	}
	if asked == 0 {
		return s, nil
	}
	m := &page.M
	boxes = make([]pictureBox, 0, len(c.Images))
	largest, sum := 0.0, 0.0
	for i := range c.Images {
		img := &c.Images[i]
		if img.OptionalOff || img.NoPaint {
			continue
		}
		b := pictureBox{image: int32(i), x0: math.Inf(1), y0: math.Inf(1), x1: math.Inf(-1), y1: math.Inf(-1)}
		for k := 0; k < len(img.Quad); k += 2 {
			x, y := m[0]*img.Quad[k]+m[2]*img.Quad[k+1]+m[4], m[1]*img.Quad[k]+m[3]*img.Quad[k+1]+m[5]
			b.x0, b.y0, b.x1, b.y1 = min(b.x0, x), min(b.y0, y), max(b.x1, x), max(b.y1, y)
		}
		if img.Clipped {
			// What shows of it: the part inside the clip.
			c := &img.Clip
			x0, y0, x1, y1 := m[0]*c[0]+m[2]*c[1]+m[4], m[1]*c[0]+m[3]*c[1]+m[5], m[0]*c[2]+m[2]*c[3]+m[4], m[1]*c[2]+m[3]*c[3]+m[5]
			b.x0, b.y0 = max(b.x0, min(x0, x1)), max(b.y0, min(y0, y1))
			b.x1, b.y1 = min(b.x1, max(x0, x1)), min(b.y1, max(y0, y1))
		}
		if !img.SeeThrough && !img.ClipShape {
			b.covers = img.After
		}
		a := b.area(page)
		largest, sum = max(largest, a), sum+a
		boxes = append(boxes, b)
	}
	whole := page.Width * page.Height
	s.cover = largest / whole
	may := sum >= scanShare*whole // together they may cover enough
	every := boxes
	if n := max(maxUnderPairs/asked, 1); len(boxes) > n {
		slices.SortStableFunc(boxes, func(a, b pictureBox) int { return cmp.Compare(b.area(page), a.area(page)) })
		s.left = len(boxes) - n
		boxes = boxes[:n]
		slices.SortFunc(boxes, func(a, b pictureBox) int { return cmp.Compare(a.image, b.image) })
	}
	for i := range c.Runs {
		r := &c.Runs[i]
		n := -1 // its characters, counted when they are needed
		if may {
			n = characters(c.Text[r.Off : r.Off+r.Len])
			s.all += n
		}
		noInk, end := !c.Inked && r.NoInk(), r.Off+r.Len
		if n == 0 || !noInk && end > covers {
			continue
		}
		// The middle of the run, of its baseline and of its height.
		px, py := (r.X0+r.X1)/2+r.Nx*r.Size*0.3, (r.Y0+r.Y1)/2+r.Ny*r.Size*0.3
		x, y := m[0]*px+m[2]*py+m[4], m[1]*px+m[3]*py+m[5]
		under := noInk
		for k := range boxes {
			b := &boxes[k]
			if (noInk || end <= b.covers) && x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 {
				if n < 0 {
					n = characters(c.Text[r.Off:end])
				}
				b.under += n
				under = true
			}
		}
		if under && n > 0 {
			s.under += n
			if noInk {
				s.noInk += n
			}
		}
	}
	// What the pictures cover together is worked out only where the text
	// leaves open whether the page is a scan, and one picture is not all.
	if may && len(every) > 1 && s.cover < 0.99 && s.hidden() {
		s.cover = max(s.cover, coverOf(every, page))
	}
	return s, boxes
}

// characters counts the characters of text that are not white space.
func characters(text []byte) int {
	n := 0
	for i := 0; i < len(text); {
		if c := text[i]; c < utf8.RuneSelf {
			i++
			if c != ' ' && (c < '\t' || c > '\r') {
				n++
			}
			continue
		}
		r, size := utf8.DecodeRune(text[i:])
		i += size
		if !unicode.IsSpace(r) {
			n++
		}
	}
	return n
}

// coverCells is how many cells the page is divided in each way to say how
// much of it several pictures cover together: as many as leave the table
// of coverOf small enough to be on the stack (104 KB).
const coverCells = 160

// coverOf returns the share of the page that boxes cover together, to a
// cell: one is covered when its middle is. Each box is four entries of a
// table that is added up once, however many there are.
func coverOf(boxes []pictureBox, page *layout.Page) float64 {
	const side = coverCells + 1
	var cells [side * side]int32
	// The first cell whose middle is at v or after it.
	cell := func(v, size float64) int {
		return int(min(max(math.Ceil(v/size*coverCells-0.5), 0), coverCells))
	}
	for i := range boxes {
		b := &boxes[i]
		x0, x1 := cell(b.x0, page.Width), cell(b.x1, page.Width)
		y0, y1 := cell(b.y0, page.Height), cell(b.y1, page.Height)
		if x0 >= x1 || y0 >= y1 {
			continue
		}
		cells[y0*side+x0]++
		cells[y0*side+x1]--
		cells[y1*side+x0]--
		cells[y1*side+x1]++
	}
	covered := 0
	for y := range coverCells {
		for x := range coverCells {
			at := y*side + x
			if x > 0 {
				cells[at] += cells[at-1]
			}
			if cells[at] > 0 && y == 0 || y > 0 && cells[at]+cells[at-side] > 0 {
				covered++
			}
		}
		if y > 0 {
			// The rows so far, after the sum along the row is done.
			for x := range coverCells {
				cells[y*side+x] += cells[(y-1)*side+x]
			}
		}
	}
	return float64(covered) / (coverCells * coverCells)
}

// noteScan says on the page whether it is a scan that holds its text, and
// on its image blocks how much text is under each. It decides whether
// the data of the images is held back (Extractor.SkipScanImages).
func (e *Extractor) noteScan(out *pageOut, c *extract.Content, page *layout.Page, lay *layout.Result, opts *gofastcore.Options, limits *file.Cuts) {
	if !lay.HasText {
		return // nothing that the document could hold of it
	}
	s, boxes := scanOf(c, page)
	if s.left > 0 {
		limits.Add(boundUnder, int64(s.left), 0)
	}
	out.scan = s
	out.held = s.is() && opts.Images == gofastcore.ImagesData && e.SkipScanImages > 0 && s.under >= e.SkipScanImages
	if opts.Images == gofastcore.ImagesNone || s.under == 0 {
		return
	}
	for k, i := range lay.Images {
		b := &lay.Blocks[k]
		if i < 0 || b.Image == nil {
			continue
		}
		at, ok := slices.BinarySearchFunc(boxes, i, func(b pictureBox, image int32) int { return cmp.Compare(b.image, image) })
		if ok && boxes[at].under > 0 {
			setAttr(b, gofastcore.AttrTextUnder, strconv.Itoa(boxes[at].under))
		}
		if out.held {
			setAttr(b, gofastcore.AttrNoData, gofastcore.WarnPartImageText)
		}
	}
}

func setAttr(b *gofastcore.Block, key, value string) {
	if b.Attrs == nil {
		b.Attrs = map[string]string{}
	}
	b.Attrs[key] = value
}

// warnScan gives the warning of a page that is a scan with its text.
func warnScan(out *pageOut) {
	s := &out.scan
	if !s.is() {
		return
	}
	what := fmt.Sprintf("pictures cover %d%% of the page; %d of its %d characters have no ink or lie under a picture",
		int(s.cover*100+1e-6), s.under, s.all)
	if out.held {
		what += "; the data of its pictures is held back, as asked (Extractor.SkipScanImages)"
	}
	out.part.Warn(gofastcore.SeverityInfo, gofastcore.WarnPartImageText, what)
}
