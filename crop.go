// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"math"
	"slices"

	corepicture "github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
)

// Pictures that the page crops.
//
// A layout program draws a picture whole and lets a part of it show, through
// a clipping path (W, W*) or the /BBox of a form. The picture is given
// whole, as it is stored, and Image.Crop states what is cut off: all but
// the smallest rectangle, along the rows and the columns of the picture,
// around what the box of the clip lets show of it (extract.Image.Clip). Of
// a clip that is no rectangle, the box around it counts. What else hides a
// part of a picture cuts nothing off: the edge of the page, what is painted
// over it, its mask. A picture that tiles an area is shown many times and
// is not cropped.

// cutOf returns what the page cuts off a picture.
func cutOf(img *extract.Image) (c corepicture.Cut) {
	if !img.Clipped || img.Tiled {
		return c
	}
	q, b := &img.Quad, &img.Clip
	if q[0] >= b[0] && q[0] <= b[2] && q[2] >= b[0] && q[2] <= b[2] && q[4] >= b[0] && q[4] <= b[2] && q[6] >= b[0] && q[6] <= b[2] &&
		q[1] >= b[1] && q[1] <= b[3] && q[3] >= b[1] && q[3] <= b[3] && q[5] >= b[1] && q[5] <= b[3] && q[7] >= b[1] && q[7] <= b[3] {
		return c // the clip lets all of it show
	}
	// The corner of its first pixel, and where its rows and columns run to.
	ox, oy := q[6], q[7]
	ux, uy, vx, vy := q[4]-ox, q[5]-oy, q[0]-ox, q[1]-oy
	det := ux*vy - uy*vx
	if det == 0 || math.IsInf(det, 0) || det != det {
		return c // it has no area
	}
	// The box of the clip in parts of the picture, (0, 0) to (1, 1).
	var part [4][2]float64
	for i, p := range [4][2]float64{{b[0], b[1]}, {b[2], b[1]}, {b[2], b[3]}, {b[0], b[3]}} {
		x, y := p[0]-ox, p[1]-oy
		part[i] = [2]float64{(x*vy - y*vx) / det, (ux*y - uy*x) / det}
	}
	// What of it is inside the picture.
	left, top, right, bottom := bounds(part[:])
	if in := withinUnit(part[:]); len(in) > 0 {
		left, top, right, bottom = bounds(in)
	} else if right > 0 && bottom > 0 && left < 1 && top < 1 {
		left = 1 // beside it, though not beside the box around it
	}
	if right > left && bottom > top && img.Width >= 1 && img.Height >= 1 {
		// What shows is a pixel at least, though it be less than half of one.
		left, right = onePixel(left, right, img.Width)
		top, bottom = onePixel(top, bottom, img.Height)
	}
	side := func(v float64) float64 { return min(max(v, 0), 1) }
	return corepicture.Cut{Left: side(left), Top: side(top), Right: side(1 - right), Bottom: side(1 - bottom)}
}

// onePixel returns the part from a to b of n pixels, or that of the pixel
// in its middle where the edges nearest to both are one.
func onePixel(a, b, n float64) (float64, float64) {
	if math.Round(a*n) < math.Round(b*n) {
		return a, b
	}
	p := min(math.Floor((a+b)/2*n), n-1)
	return p / n, (p + 1) / n
}

func bounds(p [][2]float64) (left, top, right, bottom float64) {
	left, top, right, bottom = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, v := range p {
		left, top, right, bottom = min(left, v[0]), min(top, v[1]), max(right, v[0]), max(bottom, v[1])
	}
	return left, top, right, bottom
}

// withinUnit returns the corners of the part of a convex shape that is in
// the square from (0, 0) to (1, 1), none where no area of it is.
func withinUnit(p [][2]float64) [][2]float64 {
	if !slices.ContainsFunc(p, func(v [2]float64) bool { return !(v[0] >= 0 && v[0] <= 1 && v[1] >= 0 && v[1] <= 1) }) {
		return p // nothing is cut off, as mostly
	}
	for side := range 4 {
		axis, most := side/2, side%2 == 1 // at 0 or above; at 1 or below
		in := func(v [2]float64) float64 {
			if most {
				return 1 - v[axis]
			}
			return v[axis]
		}
		var kept [][2]float64
		for i, v := range p {
			was := p[(i+len(p)-1)%len(p)]
			a, b := in(was), in(v)
			if a > 0 && b < 0 || a < 0 && b > 0 {
				f := a / (a - b)
				kept = append(kept, [2]float64{was[0] + f*(v[0]-was[0]), was[1] + f*(v[1]-was[1])})
			}
			if b >= 0 {
				kept = append(kept, v)
			}
		}
		p = kept
	}
	return p
}
