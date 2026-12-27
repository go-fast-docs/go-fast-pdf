// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import "encoding/binary"

// Generic refinement regions (6.3): pixels, each decoded in a context
// made of those before it and of those around its place in a picture
// that is like the one decoded, the reference.

// refinement is what a refinement region decoding procedure is told.
type refinement struct {
	template int  // GRTEMPLATE
	typical  bool // TPGRON
	// at are the movable pixels of template 0: the first among those
	// decoded, the second among those of the reference.
	at []point
	// ref is the reference, and dx, dy where its top left pixel is.
	ref    *bitmap
	dx, dy int64
}

// refineContexts is how many contexts the larger template has.
const refineContexts = 1 << 13

// readRefinementPoints reads the places of the movable pixels of a
// refinement, for the template that has any.
func readRefinementPoints(data []byte, template int) (at []point, rest []byte, err error) {
	if template != 0 {
		return nil, data, nil
	}
	if len(data) < 4 {
		return nil, nil, damaged("%d bytes for the places of 2 pixels", len(data))
	}
	return []point{{int8(data[0]), int8(data[1])}, {int8(data[2]), int8(data[3])}}, data[4:], nil
}

// refine decodes the pixels of dst, which is 0, in the contexts cx. It
// returns how many rows were decoded: of data that is cut short those that
// nothing from beyond its end is in, and what is in the others is a guess.
func (d *decoder) refine(dst *bitmap, p *refinement, ar *arith, cx []byte) (int, error) {
	if p.dx < -2*MaxSide || p.dx > 2*MaxSide || p.dy < -2*MaxSide || p.dy > 2*MaxSide {
		return 0, damaged("a refinement of a picture that is %d, %d away", p.dx, p.dy)
	}
	if p.template == 0 && !p.at[0].before() {
		// Found here and not where the segment is read: there are files with
		// places that mean nothing in segments that then refine nothing.
		return 0, damaged("a context with the pixel at %d, %d, which comes later", p.at[0].x, p.at[0].y)
	}
	dx, dy := int(p.dx), int(p.dy)
	cx = cx[:refineContexts]
	sure := 0
	// The bits of the context in the order of reading, those of the
	// pixels decoded before those of the reference. In both templates they
	// are the three above and the one before; then, in template 0, the
	// three rows of three of the reference, and in template 1 those rows
	// without the corners at the top and at the bottom left.
	var here, there *moved
	fixed := ^uint32(0)
	typical := uint32(1 << 3)
	if p.template == 0 {
		typical = 1 << 4
		// Both nominal places are at -1, -1 and the bits 12 and 8.
		list, mask := movedOf(p.at[:1], []point{{-1, -1}}, []uint{12})
		if len(list) > 0 {
			here = &list[0]
		}
		if p.at[1] != (point{-1, -1}) {
			there = &moved{point: p.at[1]}
			mask &^= 1 << 8
		}
		fixed = mask
	}
	same := false
	for y := 0; y < dst.h; y++ {
		if err := d.work(2*int64(dst.w) + 16 + ar.codes()); err != nil {
			return y, err
		}
		if !ar.beyond() {
			sure = y
		} else if ar.short() {
			return sure, damaged("the data of a refinement ends at row %d of %d", sure, dst.h)
		}
		if p.typical && ar.bit(&cx[typical]) != 0 {
			same = !same
		}
		row, up := dst.row(y), dst.row(y-1)
		ref0, ref1, ref2 := p.ref.row(y-dy-1), p.ref.row(y-dy), p.ref.row(y-dy+1)
		var cur uint64
		for x := 0; x < dst.w; x += chunk {
			n := min(chunk, dst.w-x)
			w := at(up, x-1)
			r0, r1, r2 := at(ref0, x-dx-1), at(ref1, x-dx-1), at(ref2, x-dx-1)
			var hereBits, thereBits uint64
			if here != nil && !here.near {
				hereBits = at(dst.row(y+int(here.y)), x+int(here.x))
			}
			if there != nil {
				thereBits = at(p.ref.row(y-dy+int(there.y)), x-dx+int(there.x))
			}
			for range n {
				t0, t1, t2 := uint32(r0>>61), uint32(r1>>61), uint32(r2>>61)
				r0, r1, r2 = r0<<1, r1<<1, r2<<1
				above := uint32(w >> 61)
				w <<= 1
				if same && t0 == t1 && t1 == t2 && (t0 == 0 || t0 == 7) {
					cur = cur<<1 | uint64(t0&1)
				} else {
					var c uint32
					if p.template == 0 {
						c = (above<<10 | uint32(cur)&1<<9 | t0<<6 | t1<<3 | t2) & fixed
						if here != nil {
							if here.near {
								c |= uint32(cur>>(here.back-1)&1) << 12
							} else {
								c |= uint32(hereBits>>63) << 12
							}
						}
						c |= uint32(thereBits>>63) << 8
					} else {
						c = above<<7 | uint32(cur)&1<<6 | t0>>1&1<<5 | t1<<2 | t2&3
					}
					cur = cur<<1 | ar.bit(&cx[c&(refineContexts-1)])
				}
				hereBits <<= 1
				thereBits <<= 1
			}
			binary.BigEndian.PutUint32(row[x/8:], uint32(cur<<(chunk-n)))
		}
	}
	if ar.short() {
		return sure, damaged("the data of a refinement ends at row %d of %d", sure, dst.h)
	}
	return dst.h, d.work(ar.codes())
}
