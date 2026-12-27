// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package extract

import "github.com/go-fast-docs/go-fast-pdf/internal/content"

// Drawn is what is painted under one marked-content identifier with paths
// and shadings: a chart or a logo made of lines and areas, which is neither
// text nor an image.
type Drawn struct {
	MCID int32
	// Box is the box, on the page, around the points of its paths, kept
	// inside the clip in force where each is painted; Boxed is false when
	// there is only a shading that nothing clips. A curve is inside its
	// points; the width of a line is not counted.
	Box   [4]float64
	Boxed bool
	// OptionalOff and NoPaint are as an image has them (Image), each set
	// when it holds for all that is painted.
	OptionalOff, NoPaint bool
}

// outline is the path being built under an identifier that
// Options.Drawn asks for: the box of its points, on the page.
type outline struct {
	on, have bool
	box      [4]float64
}

// grow makes box hold another one too; have is false when it is none yet.
func grow(box *[4]float64, have bool, x0, y0, x1, y1 float64) {
	if !have {
		*box = [4]float64{x0, y0, x1, y1}
		return
	}
	*box = [4]float64{min(box[0], x0), min(box[1], y0), max(box[2], x1), max(box[3], y1)}
}

// setMCID makes n the identifier in force.
func (in *interp) setMCID(n int32) {
	in.mcid = n
	in.outline = outline{on: n >= 0 && in.opts.Drawn != nil && in.opts.Drawn(n)}
}

// outlinePath takes the points of an operator that builds a path.
func (in *interp) outlinePath(scan *content.Scanner, op byte, args []content.Operand) {
	n := 0
	switch op {
	case 'm', 'l':
		n = 2
	case 'v', 'y', 'r':
		n = 4
	case 'c':
		n = 6
	}
	a := last(args, n)
	if n == 0 || a == nil {
		return
	}
	point := func(x, y float64) {
		x, y = in.gs.ctm.apply(x, y)
		x, y = finite(x), finite(y)
		grow(&in.outline.box, in.outline.have, x, y, x, y)
		in.outline.have = true
	}
	var v [6]float64
	for i := range n {
		v[i] = finite(scan.Float(a[i]))
	}
	if op == 'r' {
		x0, y0, x1, y1 := v[0], v[1], v[0]+v[2], v[1]+v[3]
		point(x0, y0)
		point(x1, y0)
		point(x0, y1)
		point(x1, y1)
		return
	}
	for i := 0; i < n; i += 2 {
		point(v[i], v[i+1])
	}
}

// outlined records what is painted under an identifier that is asked for:
// the path, or what the clip lets show of a shading. What a pattern's cell
// paints is the pattern's.
func (in *interp) outlined(shading, noPaint bool) {
	o := &in.outline
	box, have := o.box, o.have
	o.have = false
	if in.patternFill != nil {
		return
	}
	if c := in.clipNow(); c.set {
		if shading {
			box, have = c.box, true
		} else if have {
			for i := range box { // one outside the clip is at its edge
				box[i] = max(min(box[i], c.box[i&1+2]), c.box[i&1])
			}
		}
	}
	off := in.offDepth > 0
	n := len(in.drawn)
	if n == 0 || in.drawn[n-1].MCID != in.mcid {
		in.drawn = append(in.drawn, Drawn{MCID: in.mcid, OptionalOff: off, NoPaint: noPaint})
		n++
	}
	d := &in.drawn[n-1]
	d.OptionalOff, d.NoPaint = d.OptionalOff && off, d.NoPaint && noPaint
	if have {
		grow(&d.Box, d.Boxed, box[0], box[1], box[2], box[3])
		d.Boxed = true
	}
}
