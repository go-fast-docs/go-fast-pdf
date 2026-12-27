// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"encoding/binary"
	"errors"

	"github.com/go-fast-docs/go-fast-pdf/internal/ccitt"
)

// Generic regions (6.2): pixels, each decoded in a context that the
// pixels before it make.

// point is a place relative to the pixel being decoded.
type point struct{ x, y int8 }

// template is where the pixels of a context are. Their order in the
// context is the order of reading: those two rows up in the high bits,
// then those one row up, then those before the pixel in its row.
type template struct {
	// The pixels two rows up and one row up: the place of the last one,
	// and how many there are as a mask.
	last2, last1 uint
	mask2, mask1 uint32
	// The bits of the context below those.
	shift2, shift1 uint
	mask0          uint32
	// typical is the context in which the bit that says whether a row is
	// like the one above is decoded (figures 8 to 11).
	typical uint32
	// at are the pixels that can be moved, at their nominal places, and
	// bit their bits of the context.
	at  []point
	bit []uint
}

// templates are those of figures 3(a), 4, 5 and 6.
var templates = [4]template{
	{last2: 2, mask2: 0x1F, shift2: 11, last1: 3, mask1: 0x7F, shift1: 4, mask0: 0xF, typical: 0x9B25,
		at: []point{{3, -1}, {-3, -1}, {2, -2}, {-2, -2}}, bit: []uint{4, 10, 11, 15}},
	{last2: 2, mask2: 0xF, shift2: 9, last1: 3, mask1: 0x3F, shift1: 3, mask0: 0x7, typical: 0x0795,
		at: []point{{3, -1}}, bit: []uint{3}},
	{last2: 1, mask2: 0x7, shift2: 7, last1: 2, mask1: 0x1F, shift1: 2, mask0: 0x3, typical: 0x00E5,
		at: []point{{2, -1}}, bit: []uint{2}},
	{last1: 2, mask1: 0x3F, shift1: 4, mask0: 0xF, typical: 0x0195,
		at: []point{{2, -1}}, bit: []uint{4}},
}

// contextsOf is how many contexts a template has.
func contextsOf(index int) int {
	t := &templates[index]
	return int(t.mask2)<<t.shift2 | int(t.mask1)<<t.shift1 | int(t.mask0) + 1
}

// pixels is what is decoded by a generic region decoding procedure.
type pixels struct {
	template int
	typical  bool    // TPGDON
	at       []point // as many as the template has
	skip     *bitmap // the pixels that are not coded, and 0; or nil
}

// readPoints reads the places of the movable pixels of a template.
func readPoints(data []byte, n int) (at []point, rest []byte, err error) {
	if len(data) < 2*n {
		return nil, nil, damaged("%d bytes for the places of %d pixels", len(data), n)
	}
	at = make([]point, n)
	for i := range at {
		at[i] = point{int8(data[2*i]), int8(data[2*i+1])}
		if !at[i].before() {
			return nil, nil, damaged("a context with the pixel at %d, %d, which comes later", at[i].x, at[i].y)
		}
	}
	return at, data[2*n:], nil
}

// before says whether the pixel there is decoded before the current one
// (figure 7).
func (p point) before() bool { return p.y < 0 || p.y == 0 && p.x < 0 }

// chunk is how many pixels are decoded from one look at the rows above.
const chunk = 32

// moved is a movable pixel of a template that is not at its nominal
// place.
type moved struct {
	point
	bit uint // its bit of the context
	// near says that it is one of the pixels of the same row decoded last,
	// back pixels before the current one.
	near bool
	back uint
}

// movedOf returns the pixels that are not at their nominal places, and
// the mask of the bits of the others in the context.
func movedOf(at, nominal []point, bit []uint) (list []moved, mask uint32) {
	mask = ^uint32(0)
	for i, p := range at {
		if p == nominal[i] {
			continue
		}
		m := moved{point: p, bit: bit[i]}
		if p.y == 0 && p.x > -chunk {
			m.near, m.back = true, uint(-int(p.x))
		}
		list = append(list, m)
		mask &^= 1 << bit[i]
	}
	return list, mask
}

// genericRows decodes rows of dst from row first on, all that follow, for
// which nothing of the rows above first is seen. cx are the contexts of
// the template. It returns how many rows were decoded: of data that is cut
// short those that nothing from beyond its end is in, and the others are 0.
func (d *decoder) genericRows(dst *bitmap, first int, p *pixels, ar *arith, cx contexts) (int, error) {
	t := &templates[p.template]
	list, fixed := movedOf(p.at, t.at, t.bit)
	var windows [4]uint64
	cx = cx[:1<<16]
	above := func(y int) []byte {
		if y < first {
			return nil
		}
		return dst.row(y)
	}
	same := false
	// The last of the pixels of the context in the windows below, which
	// begin 8 pixels before the current one.
	shift2, shift1 := 63-8-t.last2, 63-8-t.last1
	// What of the windows the contexts of a chunk hold.
	const around = (1<<(chunk+8) - 1) << (64 - 4 - (chunk + 8))
	cost := int64(dst.w) + 16
	if len(list) > 0 || p.skip != nil {
		// The slow way: pixel by pixel, each of the moved ones.
		cost += int64(dst.w) * int64(2+len(list)) / 2
	}
	sure := first
	for y := first; y < dst.h; y++ {
		if err := d.work(cost + ar.codes()); err != nil {
			return y - first, err
		}
		if !ar.beyond() {
			sure = y
		} else if ar.short() {
			dst.clear(sure, y)
			return sure - first, damaged("the data of a region ends at row %d of %d", sure-first, dst.h-first)
		}
		row, up1, up2 := dst.row(y), above(y-1), above(y-2)
		if p.typical {
			if ar.bit(&cx[t.typical]) != 0 {
				same = !same
			}
			if same {
				if up1 != nil {
					copy(row, up1)
				}
				continue
			}
		}
		var cur uint64 // the pixels of this row, the last one in the low bit
		for x := 0; x < dst.w; x += chunk {
			n := min(chunk, dst.w-x)
			w1 := at(up1, x-8)
			var w2 uint64
			if t.mask2 != 0 {
				w2 = at(up2, x-8)
			}
			if len(list) == 0 && p.skip == nil {
				if (w1|w2)&around == 0 && uint32(cur)&t.mask0 == 0 {
					// White all around: n pixels that are the more probable
					// value of context 0, if that is white, take n times its
					// part from the interval, unless that is to be scaled
					// or the code is not in it.
					if s := cx[0]; s&1 == 0 {
						qe := estimates[s&127].qe
						if uint64(n)*(qe>>registerShift) <= ar.a>>registerShift-0x8000 && ar.c < ar.a-uint64(n)*qe {
							ar.a -= uint64(n) * qe
							cur <<= chunk // row is 0 already
							continue
						}
					}
				}
				if t.mask0 == 0xF && t.mask2 != 0 {
					cur = decode0(ar, cx, cur, w1, w2, n)
				} else {
					cur = t.decode(ar, cx, cur, w1, w2, shift1, shift2, n)
				}
			} else {
				for i, m := range list {
					if !m.near {
						windows[i] = at(dst.rowFrom(y+int(m.y), first), x+int(m.x))
					}
				}
				var skip uint64
				if p.skip != nil {
					skip = at(p.skip.row(y-first), x)
				}
				for ; n > 0; n-- {
					c := (uint32(w2>>(shift2&63))&t.mask2<<t.shift2 |
						uint32(w1>>(shift1&63))&t.mask1<<t.shift1 |
						uint32(cur)&t.mask0) & fixed
					for i := range list {
						m := &list[i]
						if m.near {
							c |= uint32(cur>>(m.back-1)&1) << m.bit
						} else {
							c |= uint32(windows[i]>>63) << m.bit
							windows[i] <<= 1
						}
					}
					w1 <<= 1
					w2 <<= 1
					cur <<= 1
					if skip>>63 == 0 {
						cur |= ar.bit(&cx[c&0xFFFF])
					}
					skip <<= 1
				}
				n = min(chunk, dst.w-x)
			}
			binary.BigEndian.PutUint32(row[x/8:], uint32(cur<<(chunk-n)))
		}
	}
	if ar.short() {
		dst.clear(sure, dst.h)
		return sure - first, damaged("the data of a region ends at row %d of %d", sure-first, dst.h-first)
	}
	return dst.h - first, d.work(ar.codes())
}

// rowFrom is row for a picture that begins at row first.
func (b *bitmap) rowFrom(y, first int) []byte {
	if y < first {
		return nil
	}
	return b.row(y)
}

// decode decodes n pixels after cur, whose contexts are all at their
// nominal places: w1 and w2 are the rows above from 8 pixels before the
// first one on. It is arith.bit and the making of the contexts in one
// loop, where nearly all the time of a scanned page goes.
func (t *template) decode(ar *arith, cx contexts, cur, w1, w2 uint64, shift1, shift2 uint, n int) uint64 {
	a, c := ar.a, ar.c
	mask2, mask1, mask0 := t.mask2, t.mask1, t.mask0
	up2, up1 := t.shift2, t.shift1
	contexts := (*[1 << 16]byte)(cx)
	for ; n > 0; n-- {
		p := &contexts[uint16(uint32(w2>>(shift2&63))&mask2<<(up2&31)|
			uint32(w1>>(shift1&63))&mask1<<(up1&31)|
			uint32(cur)&mask0)]
		w1 <<= 1
		w2 <<= 1
		s := *p
		e := &estimates[s&127]
		a -= e.qe
		if c < a && a>>63 != 0 {
			cur = cur<<1 | uint64(s&1)
			continue
		}
		ar.a, ar.c = a, c
		cur = cur<<1 | ar.exchange(p, e)
		a, c = ar.a, ar.c
	}
	ar.a, ar.c = a, c
	return cur
}

// decode0 is decode for template 0, the one that nearly all files use:
// its shifts are constants, which saves a quarter of the time.
func decode0(ar *arith, cx contexts, cur, w1, w2 uint64, n int) uint64 {
	a, c := ar.a, ar.c
	contexts := (*[1 << 16]byte)(cx)
	for ; n > 0; n-- {
		p := &contexts[uint16(w2>>(53-11)&0xF800|w1>>(52-4)&0x7F0|cur&0xF)]
		w1 <<= 1
		w2 <<= 1
		s := *p
		a -= qes[s]
		if c < a && a>>63 != 0 {
			cur = cur<<1 | uint64(s&1)
			continue
		}
		ar.a, ar.c = a, c
		cur = cur<<1 | ar.exchange(p, &estimates[s&127])
		a, c = ar.a, ar.c
	}
	ar.a, ar.c = a, c
	return cur
}

// genericContexts returns the contexts of a generic region, at their
// beginning. They are those of the region before, made 0 again.
func (d *decoder) genericContexts(index int) (contexts, error) {
	if d.generic == nil {
		if err := d.take(1 << 16); err != nil {
			return nil, err
		}
		d.generic = make(contexts, 1<<16)
	}
	n := contextsOf(index)
	clear(d.generic[:n])
	return d.generic, d.work(int64(n) / 64)
}

// faxCost is what a byte of fax data costs to decode beside the pixels it
// says, in pixels.
const faxCost = 16

// faxRows decodes rows of dst from row first on, all that follow, coded
// as Group 4 fax data (6.2.6). It returns how many rows were decoded and
// how many bytes of data they took.
func (d *decoder) faxRows(dst *bitmap, first int, data []byte) (n, used int, err error) {
	rows := dst.h - first
	if rows == 0 || dst.w == 0 {
		return rows, 0, nil
	}
	// The lists in which two rows are read, which are kept for the next
	// region: what they can come to take, with what they are copied from
	// when they grow.
	if most := 6 * 8 * int64(ccitt.MostChanges(dst.w, len(data))); most > d.faxLists {
		if err := d.take(most - d.faxLists); err != nil {
			return 0, 0, err
		}
		d.faxLists = most
	}
	n, used, err = d.fax.Block(dst.pix[first*dst.stride:], dst.stride, dst.w, rows, data, d.work)
	if errors.Is(err, ccitt.ErrDamaged) {
		err = damaged("the fax data of a region ends at row %d of %d", n, rows)
	}
	if most := d.work(faxCost * int64(used)); most != nil {
		err = most
	}
	return n, used, err
}
