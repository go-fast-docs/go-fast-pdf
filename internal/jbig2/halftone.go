// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

// Pattern dictionaries (6.7, 7.4.4) and halftone regions (6.6, 7.4.5):
// small pictures on a grid, which is how a photograph is printed in
// black and white.

// patternDict is a decoded pattern dictionary: patterns of one size.
type patternDict struct {
	patterns []*bitmap
	w, h     int
}

// patterns decodes the data of a pattern dictionary segment.
func (d *decoder) patterns(data []byte) (*patternDict, error) {
	if len(data) < 7 {
		return nil, damaged("a pattern dictionary of %d bytes", len(data))
	}
	fax, index := data[0]&1 != 0, int(data[0]>>1&3)
	w, h := int(data[1]), int(data[2])
	n := int64(be32(data[3:])) + 1
	data = data[7:]
	if w == 0 || h == 0 {
		return nil, damaged("patterns of %d by %d pixels", w, h)
	}
	// One picture holds all of them, side by side.
	all, err := d.newBitmap(n*int64(w), int64(h))
	if err != nil {
		return nil, err
	}
	if fax {
		_, _, err = d.faxRows(all, 0, data)
	} else {
		// The first movable pixel is in the pattern before (table 27).
		p := pixels{template: index, at: append([]point(nil), templates[index].at...)}
		p.at[0] = point{int8(max(-w, -128)), 0}
		if w > 128 {
			return nil, damaged("patterns %d pixels wide, with a context as far away", w)
		}
		var cx contexts
		if cx, err = d.genericContexts(index); err == nil {
			ar := newArith(data)
			_, err = d.genericRows(all, 0, &p, ar, cx)
			d.readAll(ar, err)
		}
	}
	if err != nil {
		return nil, err
	}
	dict := &patternDict{w: w, h: h}
	for x := 0; x < all.w; x += w {
		b, err := d.newBitmap(int64(w), int64(h))
		if err != nil {
			return nil, err
		}
		if err := d.take(listCost); err != nil {
			return nil, err
		}
		if err := d.work(symbolCost); err != nil {
			return nil, err
		}
		if err := d.columns(b, all, x); err != nil {
			return nil, err
		}
		dict.patterns = append(dict.patterns, b)
	}
	return dict, nil
}

// halftone decodes the data of a halftone region segment after its
// region information.
func (d *decoder) halftone(data []byte, info *regionInfo, refs *references) (*bitmap, error) {
	dict := refs.patterns
	if dict == nil {
		return nil, damaged("a halftone region without patterns")
	}
	if len(data) < 21 {
		return nil, damaged("a halftone region without its grid")
	}
	flags := data[0]
	fax, index, skipping, op := flags&1 != 0, int(flags>>1&3), flags>>3&1 != 0, operator(flags>>4&7)
	if op > opReplace {
		return nil, damaged("a halftone region with operator %d", op)
	}
	gridW, gridH := int64(be32(data[1:])), int64(be32(data[5:]))
	gridX, gridY := int64(int32(be32(data[9:]))), int64(int32(be32(data[13:])))
	stepX, stepY := int64(be16(data[17:])), int64(be16(data[19:]))
	data = data[21:]

	dst, err := d.canvas(info)
	if err != nil {
		return nil, err
	}
	// Where no grid comes to be drawn on it, dst is not touched: it can be
	// the page.
	if gridW == 0 || gridH == 0 {
		if flags>>7 != 0 {
			err = d.fill(dst)
		}
		return dst, err
	}
	if gridW > MaxSide || gridH > MaxSide {
		return nil, damaged("a grid of %d by %d patterns", gridW, gridH)
	}
	// The place of the pattern of column m and row n of the grid.
	place := func(m, n int64) (x, y int64) {
		return (gridX + n*stepY + m*stepX) >> 8, (gridY + n*stepX - m*stepY) >> 8
	}
	outside := func(x, y int64) bool {
		return x+int64(dict.w) <= 0 || x >= info.w || y+int64(dict.h) <= 0 || y >= info.h
	}
	var skip *bitmap
	if skipping {
		if skip, err = d.newBitmap(gridW, gridH); err != nil {
			return nil, err
		}
		for n := range gridH {
			if err := d.work(2*gridW + 16); err != nil {
				return nil, err
			}
			row := skip.row(int(n))
			for m := range gridW {
				if outside(place(m, n)) {
					row[m/8] |= 0x80 >> (m % 8)
				}
			}
		}
	}

	// The number of the pattern of each place of the grid, a bit of all of
	// them after the other, the highest first (Annex C). Each is coded as
	// its difference from the one before.
	planes := make([]*bitmap, bitsFor(int64(len(dict.patterns))))
	p := pixels{template: index, at: templates[index].at, skip: skip}
	var ar *arith
	var cx contexts
	if !fax {
		ar = newArith(data)
		if cx, err = d.genericContexts(index); err != nil {
			return nil, err
		}
	}
	for i := range planes {
		b, err := d.newBitmap(gridW, gridH)
		if err != nil {
			return nil, err
		}
		if fax {
			var used int
			_, used, err = d.faxRows(b, 0, data)
			data = data[used:]
		} else {
			_, err = d.genericRows(b, 0, &p, ar, cx)
		}
		if err != nil {
			// Without one of its bits no number is known.
			return nil, err
		}
		if i > 0 {
			if err := d.draw(b, planes[i-1], 0, 0, b.h, opXor); err != nil {
				return nil, err
			}
		}
		planes[i] = b
	}

	if ar != nil {
		d.readAll(ar, nil)
	}

	if flags>>7 != 0 {
		if err := d.fill(dst); err != nil {
			return nil, err
		}
	}
	wrong := 0
	for n := range gridH {
		if err := d.work(gridW*int64(len(planes)+2) + 16); err != nil {
			return dst, err
		}
		for m := range gridW {
			x, y := place(m, n)
			if outside(x, y) {
				continue
			}
			v := 0
			for _, b := range planes {
				v = v<<1 | int(b.pix[int(n)*b.stride+int(m/8)]>>(7-m%8)&1)
			}
			if v >= len(dict.patterns) {
				wrong++
				continue
			}
			if err := d.work(8); err != nil {
				return dst, err
			}
			if err := d.draw(dst, dict.patterns[v], x, y, dict.h, op); err != nil {
				return dst, err
			}
		}
	}
	if wrong > 0 {
		return dst, damaged("%d places of a halftone region with a pattern that there is not", wrong)
	}
	return dst, nil
}
