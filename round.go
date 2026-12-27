// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofastpdf

import (
	"math"

	"github.com/go-fast-docs/go-fast-core"
)

// Coordinates are given to two decimals, 0.01 point: under a pixel at
// any resolution a page is shown at, and without the error the
// arithmetic of placing text leaves in the last digits (32.30000000000005).
// They are rounded as a part is finished, after the layout has used them
// in full.
func round2(v float64) float64 {
	r := math.Round(v*100) / 100
	if r == 0 {
		return 0 // not -0
	}
	return r
}

func roundRect(r *gofastcore.Rect) {
	r.X0, r.Y0, r.X1, r.Y1 = round2(r.X0), round2(r.Y0), round2(r.X1), round2(r.Y1)
}

func roundLocs(locs []gofastcore.Location) {
	for i := range locs {
		roundRect(&locs[i].BBox)
	}
}

// roundPart rounds the coordinates of a part: its size, and the boxes of
// its blocks and of their tables' rows and columns.
func roundPart(p *gofastcore.Part) {
	p.Width, p.Height = round2(p.Width), round2(p.Height)
	for i := range p.Blocks {
		b := &p.Blocks[i]
		roundRect(&b.Loc.BBox)
		if t := b.Table; t != nil {
			roundLocs(t.RowLocs)
			roundLocs(t.ColLocs)
		}
	}
}
