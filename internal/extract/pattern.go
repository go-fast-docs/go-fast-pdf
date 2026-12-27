// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"bytes"

	"github.com/go-fast-docs/go-fast-pdf/internal/content"
	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// The images of a tiling pattern.
//
// A tiling pattern (ISO 32000-1, 8.7.3) paints an area with copies of a
// cell, a content stream of its own. An image drawn in the cell is an
// image of the page: it is listed once on the page, at the box of the
// largest area the pattern fills there, as an image drawn there would be. Only the
// images of the cell are taken from it; its text and its paths are not
// read (they repeat, at places that the tiling makes).
//
// The pattern is the colour of what is filled: the name scn (or SCN for
// strokes, which paint no area and are not followed) gives after a
// Pattern colour space. The box of the area is that of the path built
// since the last painting, followed only while such a colour is in
// force.

// maxPatternCells bounds the patterns whose cell is read on one page:
// each is read once, and its images take in every area it fills. The
// patterns past it are counted (boundPatterns).
const maxPatternCells = 256

// trackPattern notes the box of the path being built, when the colour
// of a fill is a pattern: what the path operator op with its operands
// adds to it.
func (in *interp) trackPattern(scan *content.Scanner, op string, args []content.Operand) {
	if in.gs.fillPattern == "" {
		return
	}
	add := func(x, y float64) {
		c := in.gs.ctm
		px, py := finite(c[0]*x+c[2]*y+c[4]), finite(c[1]*x+c[3]*y+c[5])
		if !in.pathHave {
			in.pathBox, in.pathHave = [4]float64{px, py, px, py}, true
			return
		}
		b := &in.pathBox
		b[0], b[1], b[2], b[3] = min(b[0], px), min(b[1], py), max(b[2], px), max(b[3], py)
	}
	switch op {
	case "m", "l":
		if a := last(args, 2); a != nil {
			add(scan.Float(a[0]), scan.Float(a[1]))
		}
	case "c", "v", "y":
		n := 6
		if op != "c" {
			n = 4
		}
		if a := last(args, n); a != nil {
			for i := 0; i < n; i += 2 {
				add(scan.Float(a[i]), scan.Float(a[i+1]))
			}
		}
	case "re":
		if a := last(args, 4); a != nil {
			x, y, w, h := scan.Float(a[0]), scan.Float(a[1]), scan.Float(a[2]), scan.Float(a[3])
			add(x, y)
			add(x+w, y)
			add(x, y+h)
			add(x+w, y+h)
		}
	}
}

// fillPattern lists the images of the tiling pattern that fills the
// path just painted, and ends the path. A pattern's images are listed
// once on a page, at the box of the largest area it fills there: a
// pattern that fills the bars of a chart, or the rules of a table, with
// a texture is one image of the page, not one for each bar; and a box
// around all the areas would cover what is between them (a table drawn
// with such rules would be under a picture).
func (in *interp) fillPattern() {
	box, have := in.pathBox, in.pathHave
	in.pathHave = false
	name := in.gs.fillPattern
	if !have || name == "" || in.patternFill != nil || !(box[2] >= box[0]) || !(box[3] >= box[1]) {
		return
	}
	pat := in.tilingPattern([]byte(name))
	if pat.Kind != syntax.Stream || pat.Obj != 0 && in.noImage[pat.Obj] {
		return // no tiling pattern here, or one whose cell has no image
	}
	// A pattern that has filled before: its images move to this area if
	// it is the largest.
	if at, ok := in.patternAt[pat.Obj]; ok && pat.Obj != 0 {
		off, noPaint := in.offDepth > 0, Unpainted(in.gs.fillAlpha)
		for i := at[0]; i < at[1] && i < len(in.images); i++ {
			img := &in.images[i]
			// Listed once for every area the pattern fills, an image is
			// off, or not painted, only when it is in each of them.
			img.OptionalOff = img.OptionalOff && (off || img.innerOff)
			img.NoPaint = img.NoPaint && (noPaint || img.innerNoPaint)
			if r := img.Rect; (box[2]-box[0])*(box[3]-box[1]) > r[2]*r[3] { // x, y, width, height
				fill := matrix{box[2] - box[0], 0, 0, box[3] - box[1], box[0], box[1]}
				img.Rect, img.Quad = [4]float64{box[0], box[1], box[2] - box[0], box[3] - box[1]}, fill.quad([4]float64{0, 0, 1, 1})
				img.Axes = in.base.axes(img.inner)
				img.clip(in)
			}
		}
		return
	}
	if len(in.patternAt) >= maxPatternCells {
		// Its cell is not read: the images it may draw are counted as
		// left out, the pattern once.
		if pat.Obj == 0 || !in.patternsCut[pat.Obj] {
			if in.patternsCut == nil {
				in.patternsCut = map[uint32]bool{}
			}
			in.patternsCut[pat.Obj] = true
			in.cut(boundPatterns, 1, 0)
		}
		return
	}
	first := len(in.images)
	// A cell that can draw no image is not run (mayDrawImage).
	if !in.mayDrawImage(pat, 0) {
		return
	}
	fill := matrix{box[2] - box[0], 0, 0, box[3] - box[1], box[0], box[1]}
	in.patternFill = &fill
	in.patternOffDepth, in.patternNoPaint = in.offDepth, Unpainted(in.gs.fillAlpha)
	follow := in.followPaths
	in.followPaths = false
	// The cell is read in the space of the pattern: its images say which
	// way up they are in it (Image.inner).
	ctm := in.gs.ctm
	in.gs.ctm = identity
	in.drawForm(pat)
	in.gs.ctm = ctm
	in.pathHave = false // a path the cell left is none of the page's
	in.followPaths = follow
	in.patternFill = nil
	// An image that another pattern of the page tiles already (a chart
	// gives each bar a pattern of its own, of one image) is that image:
	// it moves to this area if it is the larger, and is not listed again.
	kept := first
	for i := first; i < len(in.images); i++ {
		img := in.images[i]
		if at, ok := in.patternImage[img.Obj]; ok && img.Obj != 0 {
			if r := in.images[at].Rect; img.Rect[2]*img.Rect[3] > r[2]*r[3] {
				in.images[at].Rect, in.images[at].Quad = img.Rect, img.Quad
				in.images[at].Axes, in.images[at].inner = img.Axes, img.inner
				in.images[at].clip(in)
			}
			// One image for both patterns: off, or not painted, only
			// when it is under each.
			was := &in.images[at]
			was.OptionalOff, was.NoPaint = was.OptionalOff && img.OptionalOff, was.NoPaint && img.NoPaint
			was.innerOff, was.innerNoPaint = was.innerOff && img.innerOff, was.innerNoPaint && img.innerNoPaint
			continue
		}
		if img.Obj != 0 {
			if in.patternImage == nil {
				in.patternImage = map[int64]int{}
			}
			in.patternImage[img.Obj] = kept
		}
		in.images[kept] = img
		kept++
	}
	clear(in.images[kept:])
	in.images = in.images[:kept]
	if pat.Obj != 0 {
		if in.patternAt == nil {
			in.patternAt = map[uint32][2]int{}
		}
		in.patternAt[pat.Obj] = [2]int{first, kept}
	}
}

// maxImageDepth bounds the forms inside forms that mayDrawImage looks
// through.
const maxImageDepth = 8

// mayDrawImage reports whether a pattern's cell, or a form it draws,
// stm, can draw an image: its content names an XObject that is an image
// or a form that can (by its own resources: one without its own uses
// those of what draws it, and is taken to), or has an inline image. What
// it finds of an object is kept for the file's later pages (noImage).
// Where it cannot tell, it says yes, and the cell is run.
func (in *interp) mayDrawImage(stm syntax.Value, depth int) (may bool) {
	if stm.Obj != 0 {
		if no, ok := in.noImage[stm.Obj]; ok {
			return !no
		}
		defer func() {
			if in.noImage == nil {
				in.noImage = map[uint32]bool{}
			}
			in.noImage[stm.Obj] = !may
		}()
	}
	if depth >= maxImageDepth || stm.Kind != syntax.Stream {
		return true
	}
	if in.cellBuf == nil {
		// Never nil: Decode gives the file's own bytes for a nil buffer,
		// which must not be written over.
		in.cellBuf = make([]byte, 0, 4096)
	}
	most := in.f.Limits().MaxStreamBytes
	if !in.opts.Ticket.take(most, nil) {
		in.stopped = true
		return true
	}
	data, err := in.f.Decode(stm, in.cellBuf[:0], most)
	in.opts.Ticket.give(most)
	if cap(data) <= 1<<20 {
		in.cellBuf = data[:0]
	}
	switch {
	case err != nil:
		return true
	case bytes.Contains(data, []byte("BI")):
		return true // an inline image, or what may be one
	case !bytes.Contains(data, []byte("Do")):
		return false
	}
	res := in.f.Resolve(stm.Get("Resources"))
	if !res.IsDict() {
		return true // the resources of what draws it
	}
	xobjs := in.f.Resolve(res.Get("XObject"))
	for i := 0; i < xobjs.Entries(); i++ {
		_, v := xobjs.Entry(i)
		x := in.f.Resolve(v)
		switch sub := in.f.Resolve(x.Get("Subtype")); {
		case sub.IsName("Image"):
			return true
		case sub.IsName("Form") && in.mayDrawImage(x, depth+1):
			return true
		}
	}
	return false
}

// tilingPattern returns the pattern of the resources in force named
// name, when it is a tiling pattern (PatternType 1, a stream); the null
// value otherwise.
func (in *interp) tilingPattern(name []byte) syntax.Value {
	// The one looked up last, by its name in the same resources: a page
	// names its pattern for each fill, and fills with it.
	dict := in.rs[in.level].dict
	var at *syntax.Value
	if len(dict.List) > 0 {
		at = &dict.List[0]
	}
	if c := &in.lastPattern; c.at == at && at != nil && string(name) == c.name {
		return c.pat
	}
	pat := in.f.Resolve(in.f.Resolve(dict.Get("Pattern")).Get(string(name)))
	if t, _ := in.f.Resolve(pat.Get("PatternType")).Integer(); pat.Kind != syntax.Stream || t != 1 {
		pat = syntax.Value{}
	}
	in.lastPattern = lastPattern{at: at, name: string(name), pat: pat}
	return pat
}

// lastPattern is the pattern tilingPattern looked up last: by the first
// entry of the resources it was named in, and its name.
type lastPattern struct {
	at   *syntax.Value
	name string
	pat  syntax.Value
}
