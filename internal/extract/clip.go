// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import (
	"math"

	"github.com/go-fast-docs/go-fast-pdf/internal/content"
)

// The clip in force, as far as images need it: a picture cropped by a
// layout program is drawn whole, through a path that lets a part of it
// show (W, W*). Of that path the box is kept, and whether it is a
// rectangle.
//
// The paths of a page are not followed for it: most clip nothing, and a
// map has a million. It is noted where in the content a path begins, and
// one that turns out to clip is read again from there: when an image is
// drawn under it, which most clips never see, and once, so that each byte
// of the content is read twice at most.

// heldClip is a clip whose path has not been read yet, or has been, when
// made is set: then box is what it and those it was set under let show.
type heldClip struct {
	path  []byte // the operators, from the first that draws
	more  bool   // clipPath.more
	made  bool
	ctm   matrix
	under int32 // the clip it was set under, in interp.held plus one; 0 for none
	box   clipBox
}

// maxHeldClips is how many clips that are in force together, or were before
// a Q, are held back: past it a path is read when it clips. A variable for
// the tests.
var maxHeldClips = 256

// clipNow returns the clip in force: that of the paths held back, and
// clipTo.
func (in *interp) clipNow() clipBox {
	c := in.gs.clipTo
	if n := in.gs.held; n > 0 {
		if by := in.heldClip(n); by.set {
			c.cut(by)
		}
	}
	return c
}

// heldClip returns what the clip n of interp.held and those it was set
// under let show.
func (in *interp) heldClip(n int32) clipBox {
	h := &in.held[n-1]
	if !h.made {
		if h.under > 0 {
			h.box = in.heldClip(h.under)
		}
		if p := in.readPath(h.path, h.more, &h.ctm); p.open {
			h.box.cut(p.clip())
		}
		h.made = true
	}
	return h.box
}

// dropClips lets go of the clips that were set since the state in force was
// saved: nothing refers to them.
func (in *interp) dropClips() { in.held = in.held[:in.gs.held] }

// clipBox is a clip: the box around what it lets show, on the page, in
// the page's coordinates. set is false where nothing clips. shape is set
// when the clip is not, or may not be, the whole of the box: it is no
// rectangle along the axes of the page.
type clipBox struct {
	box        [4]float64
	set, shape bool
}

// cut makes the clip c what both c and by let show.
func (c *clipBox) cut(by clipBox) {
	if c.set {
		a, b := &c.box, &by.box
		by.box = [4]float64{max(a[0], b[0]), max(a[1], b[1]), min(a[2], b[2]), min(a[3], b[3])}
	}
	by.shape = by.shape || c.shape
	*c = by
}

// maxCorners is how many points of a path are kept to see whether it is a
// rectangle: five when it is closed by a line and then again by h, and
// room for a point given twice.
const maxCorners = 8

// cornerSlack is how far from a corner of its box a point of a path may
// be, in points, for the path to be a rectangle: coordinates are written
// to a few decimals.
const cornerSlack = 0.1

// clipPath is the path being built, as far as a clip needs it.
type clipPath struct {
	// at is where the path begins in the content stream being read, plus
	// one; 0 when no path has begun. follow is set when the path is
	// followed as it is read instead: it began in a stream before.
	at     int
	follow bool
	clips  bool // W or W* was given: the path clips when it ends
	// more is set when anything is drawn after the operator the path begins
	// with: a clip is mostly one re, which is then all that is read again.
	more bool
	// What was read of the path: its subpaths that have a segment, the
	// box around their points on the page, their first points, and how
	// many points they have; bent is set by a curve.
	subs  int
	box   [4]float64
	pts   [maxCorners][2]float64
	n     int
	bent  bool
	start [2]float64 // of the subpath, which counts with its first segment
	open  bool       // there is a current point
	drawn bool       // the subpath has a segment
}

// beginPath notes the beginning of a path, with m or re.
func (in *interp) beginPath(scan *content.Scanner, op string, args []content.Operand) {
	n := 2
	if op == "re" {
		n = 4
	}
	a := last(args, n)
	if a == nil {
		return
	}
	p := &in.path
	if at, ok := scan.Offset(a[0]); ok {
		p.at, p.more = at+1, false
		return
	}
	// Its first operands are in the stream before.
	p.follow = true
	p.add(scan, op, args, &in.gs.ctm)
}

// splitPath is called at the end of a content stream of the page: a path
// may go on in the next.
func (in *interp) splitPath(scan *content.Scanner) {
	if p := &in.path; p.at > 0 {
		clips := p.clips
		*p = in.readPath(scan.Since(p.at-1), p.more, &in.gs.ctm)
		p.clips, p.follow = clips, true
	}
}

// endPath ends the path, which clips from now on if W said so.
func (in *interp) endPath(scan *content.Scanner) {
	p := &in.path
	if !p.clips && !p.follow {
		p.at = 0 // nothing else was noted: the usual case
		return
	}
	if p.clips && in.patternFill == nil {
		switch {
		case p.at > 0 && len(in.held) < maxHeldClips:
			in.held = append(in.held, heldClip{path: scan.Since(p.at - 1), more: p.more, ctm: in.gs.ctm, under: in.gs.held})
			in.gs.held = int32(len(in.held))
			in.heldUsed = max(in.heldUsed, len(in.held))
		case p.at > 0:
			*p = in.readPath(scan.Since(p.at-1), p.more, &in.gs.ctm)
			fallthrough
		default:
			if p.open {
				in.gs.clipTo.cut(p.clip())
			}
		}
	}
	*p = clipPath{}
}

// readPath reads a path again, drawn under the matrix c. more is
// clipPath.more: without it only the first operator draws.
func (in *interp) readPath(path []byte, more bool, c *matrix) (p clipPath) {
	again := &in.pathScan
	again.Reset(path)
	for k := 1; ; k++ {
		op, args, ok := again.Next()
		if !ok {
			return p
		}
		p.add(again, string(op), args, c)
		if !more {
			return p // what follows draws nothing
		}
		if k&1023 == 0 && in.opts.Stop != nil && in.opts.Stop.Load() {
			in.stopped = true
			return p
		}
	}
}

// add adds what a path operator draws, under the matrix c.
func (p *clipPath) add(scan *content.Scanner, op string, args []content.Operand, c *matrix) {
	at := func(x, y content.Operand) [2]float64 {
		px, py := c.apply(finite(scan.Float(x)), finite(scan.Float(y)))
		return [2]float64{finite(px), finite(py)}
	}
	switch op {
	case "m":
		if a := last(args, 2); a != nil {
			p.start, p.open, p.drawn = at(a[0], a[1]), true, false
		}
	case "l":
		if a := last(args, 2); a != nil && p.open {
			p.segment(at(a[0], a[1]))
		}
	case "c", "v", "y":
		n := 6
		if op != "c" {
			n = 4
		}
		if a := last(args, n); a != nil && p.open {
			for i := 0; i < n; i += 2 {
				p.segment(at(a[i], a[i+1])) // the curve is inside these
			}
			p.bent = true
		}
	case "re":
		if a := last(args, 4); a != nil {
			x, y := finite(scan.Float(a[0])), finite(scan.Float(a[1]))
			w, h := finite(scan.Float(a[2])), finite(scan.Float(a[3]))
			for i, v := range [4][2]float64{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}} {
				px, py := c.apply(v[0], v[1])
				if v = [2]float64{finite(px), finite(py)}; i == 0 {
					p.start, p.open, p.drawn = v, true, false
				} else {
					p.segment(v)
				}
			}
			p.drawn = false // what follows is another subpath
		}
	}
	// h draws no point that is not there, and every subpath is closed to
	// clip. What is drawn after it begins another, at the same start.
	if op == "h" {
		p.drawn = false
	}
}

// segment adds a point that is drawn to.
func (p *clipPath) segment(to [2]float64) {
	if !p.drawn {
		p.drawn = true
		p.subs++
		p.point(p.start)
	}
	p.point(to)
}

func (p *clipPath) point(v [2]float64) {
	if p.n == 0 {
		p.box = [4]float64{v[0], v[1], v[0], v[1]}
	}
	b := &p.box
	b[0], b[1], b[2], b[3] = min(b[0], v[0]), min(b[1], v[1]), max(b[2], v[0]), max(b[3], v[1])
	if p.n < maxCorners {
		p.pts[p.n] = v
	}
	if p.n <= maxCorners {
		p.n++
	}
}

// clip returns the clip that the path is. One with no segment lets
// nothing show.
func (p *clipPath) clip() clipBox {
	if p.subs == 0 {
		return clipBox{box: [4]float64{p.start[0], p.start[1], p.start[0], p.start[1]}, set: true}
	}
	return clipBox{box: p.box, set: true, shape: !p.rectangle()}
}

// rectangle reports whether the path is one rectangle along the axes of
// the page: each of its points is a corner of the box around them, each
// side, the last one back to the start included, joins two corners that
// are next to each other, and all four are there.
func (p *clipPath) rectangle() bool {
	if p.subs != 1 || p.bent || p.n > maxCorners {
		return false
	}
	corner := func(v [2]float64) int { // two bits: right, top; -1 for none
		k := 0
		for i := range v {
			switch {
			case math.Abs(v[i]-p.box[i]) <= cornerSlack && v[i]-p.box[i] <= p.box[i+2]-v[i]:
			case math.Abs(v[i]-p.box[i+2]) <= cornerSlack:
				k |= 1 << i
			default:
				return -1
			}
		}
		return k
	}
	seen, before := 0, corner(p.pts[p.n-1])
	for _, v := range p.pts[:p.n] {
		k := corner(v)
		if k < 0 || before < 0 || k^before == 3 {
			return false
		}
		seen |= 1 << k
		before = k
	}
	return seen == 15
}

// clipToBox cuts the clip to a box of user space: the /BBox of a form.
func (in *interp) clipToBox(b [4]float64) {
	p := clipPath{subs: 1}
	for _, v := range [4][2]float64{{b[0], b[1]}, {b[2], b[1]}, {b[2], b[3]}, {b[0], b[3]}} {
		x, y := in.gs.ctm.apply(v[0], v[1])
		p.point([2]float64{finite(x), finite(y)})
	}
	in.gs.clipTo.cut(p.clip())
}
