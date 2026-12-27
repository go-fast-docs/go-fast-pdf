// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import "math/bits"

// Text regions (6.4, 7.4.3): symbols and where they stand.

// corner is the corner of a symbol that its coordinates place. Bit 0 is
// set for one at the top, and bit 1 for one at the right.
type corner byte

const (
	bottomLeft corner = iota
	topLeft
	bottomRight
	topRight
)

// textCoding is how a text region is coded.
type textCoding struct {
	huffman    bool // SBHUFF
	refine     bool // SBREFINE
	logStrips  uint // LOGSBSTRIPS
	corner     corner
	transposed bool
	op         operator // SBCOMBOP
	offset     int64    // SBDSOFFSET
	refineWith refinement

	symbols []*bitmap
	codeLen uint        // SBSYMCODELEN, and that of the codes of 6.5.8.2.3
	codes   *prefixCode // SBSYMCODES; nil where they are numbers of codeLen bits

	firstS, deltaS, deltaT                         *huffTable
	refineW, refineH, refineX, refineY, refineSize *huffTable
}

// bitsFor is the number of bits that numbers below n need.
func bitsFor(n int64) uint {
	if n <= 1 {
		return 0
	}
	return uint(bits.Len64(uint64(n - 1)))
}

// integer reads an integer: by the Huffman table t, or arithmetically in
// the contexts cx.
func (t *textCoding) integer(r *bitReader, ar *arith, cx *intContext, table *huffTable) (int64, bool) {
	if t.huffman {
		return table.read(r)
	}
	return ar.integer(cx)
}

// id reads the number of a symbol, -1 for a code that is none.
func (t *textCoding) id(r *bitReader, ar *arith, ints *intContexts) int {
	switch {
	case !t.huffman:
		return ar.id(ints.iaid, t.codeLen)
	case t.codes == nil:
		return int(r.bits(t.codeLen))
	}
	i, ok := t.codes.read(r)
	if !ok {
		return -1
	}
	return i
}

// farthest bounds the coordinates of symbols: farther than any region
// reaches, and few enough bits that sums of them stay within an int64.
const farthest = 1 << 40

// text puts n symbols on dst: the text region decoding procedure (6.4.5).
// refine are the contexts of the refinements.
func (d *decoder) text(dst *bitmap, t *textCoding, n int64, r *bitReader, ar *arith, ints *intContexts, refine []byte) error {
	strips := int64(1) << t.logStrips
	stripT, ok := t.integer(r, ar, &ints.iadt, t.deltaT)
	stripT *= -strips
	firstS := int64(0)
	errPlace := func(i int64) error {
		return damaged("symbol %d of %d of a text region, whose place is no number", i, n)
	}
	ended := func(i int64) error {
		if t.huffman && r.over || !t.huffman && ar.short() {
			return damaged("the data of a text region ends at symbol %d of %d", i, n)
		}
		return nil
	}
	for i := int64(0); i < n; {
		dt, ok1 := t.integer(r, ar, &ints.iadt, t.deltaT)
		dfs, ok2 := t.integer(r, ar, &ints.iafs, t.firstS)
		if err := ended(i); err != nil {
			return err
		}
		if !ok || !ok1 || !ok2 {
			return errPlace(i)
		}
		stripT += dt * strips
		firstS += dfs
		s := firstS
		for {
			if s < -farthest || s > farthest || stripT < -farthest || stripT > farthest {
				return damaged("a symbol at %d, %d", s, stripT)
			}
			across := stripT
			if t.logStrips > 0 {
				if t.huffman {
					across += int64(r.bits(t.logStrips))
				} else {
					v, ok := ar.integer(&ints.iait)
					if !ok {
						return errPlace(i)
					}
					across += v
				}
			}
			id := t.id(r, ar, ints)
			if err := ended(i); err != nil {
				return err
			}
			if id < 0 || id >= len(t.symbols) {
				return damaged("symbol number %d of %d", id, len(t.symbols))
			}
			b := t.symbols[id]
			if t.refine {
				var err error
				if b, err = d.instance(t, b, r, ar, ints, refine); err != nil {
					return err
				}
			}
			if err := d.work(ar.codes()); err != nil {
				return err
			}
			if err := d.place(dst, b, t, &s, across); err != nil {
				return err
			}
			if i++; i > n {
				return damaged("a text region with more symbols than the %d it says", n)
			}
			ds, ok := t.integer(r, ar, &ints.iads, t.deltaS)
			if err := ended(i); err != nil {
				return err
			}
			if !ok {
				break // the end of the strip
			}
			if i == n {
				return damaged("a text region with more symbols than the %d it says", n)
			}
			s += ds + t.offset
		}
	}
	return nil
}

// place puts the symbol b on dst, s along the strip and across from its
// beginning, and moves s to the end of the symbol (6.4.5, steps vi to
// xi).
func (d *decoder) place(dst, b *bitmap, t *textCoding, s *int64, across int64) error {
	w, h := int64(b.w), int64(b.h)
	right, top := t.corner&2 != 0, t.corner&1 != 0
	length := w - 1
	atEnd := right // the corner is where the symbol ends along the strip
	if t.transposed {
		length = h - 1
		atEnd = !top
	}
	if atEnd {
		*s += length
	}
	x, y := *s, across
	if t.transposed {
		x, y = across, *s
	}
	if right {
		x -= w - 1
	}
	if !top {
		y -= h - 1
	}
	// What is drawn is paid for where it is.
	if err := d.work(64); err != nil {
		return err
	}
	if err := d.draw(dst, b, x, y, b.h, t.op); err != nil {
		return err
	}
	if !atEnd {
		*s += length
	}
	return nil
}

// instance returns the symbol b as it stands in a region whose symbols
// can be refined (6.4.11).
func (d *decoder) instance(t *textCoding, b *bitmap, r *bitReader, ar *arith, ints *intContexts, cx []byte) (*bitmap, error) {
	if t.huffman {
		if r.bit() == 0 {
			return b, nil
		}
	} else if v, ok := ar.integer(&ints.iari); !ok {
		return nil, damaged("a symbol of which it is not said whether it is refined")
	} else if v == 0 {
		return b, nil
	}
	dw, ok1 := t.integer(r, ar, &ints.iardw, t.refineW)
	dh, ok2 := t.integer(r, ar, &ints.iardh, t.refineH)
	dx, ok3 := t.integer(r, ar, &ints.iardx, t.refineX)
	dy, ok4 := t.integer(r, ar, &ints.iardy, t.refineY)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil, damaged("the size of a refined symbol")
	}
	p := t.refineWith
	p.ref = b
	// Table 12, halves rounded down.
	p.dx, p.dy = dw>>1+dx, dh>>1+dy
	dst, err := d.newBitmap(int64(b.w)+dw, int64(b.h)+dh)
	if err != nil {
		return nil, err
	}
	return dst, d.refineCoded(dst, t, &p, r, ar, cx)
}

// refineCoded decodes a refinement inside Huffman codes, where it is a
// number of bytes of its own, or in the arithmetic codes ar.
func (d *decoder) refineCoded(dst *bitmap, t *textCoding, p *refinement, r *bitReader, ar *arith, cx []byte) error {
	if t.huffman {
		size, ok := t.refineSize.read(r)
		if !ok {
			return damaged("the size of the data of a refined symbol")
		}
		data, ok := r.bytes(size)
		if !ok {
			return damaged("the data of a refined symbol ends early")
		}
		ar = newArith(data)
	}
	_, err := d.refine(dst, p, ar, cx)
	if t.huffman {
		d.readAll(ar, err)
	}
	return err
}

// textRegion decodes the data of a text region segment after its region
// information.
func (d *decoder) textRegion(data []byte, info *regionInfo, refs *references) (*bitmap, error) {
	if len(data) < 2 {
		return nil, damaged("a text region without its flags")
	}
	flags := be16(data)
	data = data[2:]
	t := textCoding{
		huffman: flags&1 != 0, refine: flags&2 != 0, logStrips: uint(flags >> 2 & 3),
		corner: corner(flags >> 4 & 3), transposed: flags>>6&1 != 0, op: operator(flags >> 7 & 3),
		offset:  int64(int8(flags>>10<<3) >> 3),
		symbols: refs.symbols, codeLen: bitsFor(int64(len(refs.symbols))),
	}
	if t.huffman {
		if len(data) < 2 {
			return nil, damaged("a text region without its tables")
		}
		f := be16(data)
		data = data[2:]
		pick := tablePicker{refs: refs}
		t.firstS = pick.table(f&3, 6, 7, 0)
		t.deltaS = pick.table(f>>2&3, 8, 9, 10)
		t.deltaT = pick.table(f>>4&3, 11, 12, 13)
		t.refineW = pick.table(f>>6&3, 14, 15, 0)
		t.refineH = pick.table(f>>8&3, 14, 15, 0)
		t.refineX = pick.table(f>>10&3, 14, 15, 0)
		t.refineY = pick.table(f>>12&3, 14, 15, 0)
		t.refineSize = pick.table(f>>14&1*3, 1, 0, 0)
		if err := pick.done(); err != nil {
			return nil, err
		}
		if !t.deltaS.hasOOB {
			return nil, damaged("a table of distances without an end")
		}
	}
	if t.refine {
		t.refineWith.template = int(flags >> 15)
		var err error
		if t.refineWith.at, data, err = readRefinementPoints(data, t.refineWith.template); err != nil {
			return nil, err
		}
	}
	if len(data) < 4 {
		return nil, damaged("a text region without its number of symbols")
	}
	n := int64(be32(data))
	data = data[4:]

	var (
		r      *bitReader
		ar     *arith
		refine []byte
	)
	if err := d.take(intsCost); err != nil {
		return nil, err
	}
	ints := &intContexts{}
	if t.huffman {
		r = &bitReader{data: data}
		var err error
		if t.codes, err = d.symbolCodes(r, len(t.symbols)); err != nil {
			return nil, err
		}
	} else {
		ar = newArith(data)
		if err := d.take(1 << t.codeLen); err != nil {
			return nil, err
		}
		ints.iaid = make([]byte, 1<<t.codeLen)
	}
	if t.refine {
		if err := d.take(refineContexts); err != nil {
			return nil, err
		}
		refine = make([]byte, refineContexts)
	}
	dst, err := d.canvas(info)
	if err != nil {
		return nil, err
	}
	if flags>>9&1 != 0 {
		if err := d.fill(dst); err != nil {
			return nil, err
		}
	}
	err = d.text(dst, &t, n, r, ar, ints, refine)
	if ar != nil {
		d.readAll(ar, err)
	}
	return dst, err
}

// symbolCodes reads the codes of n symbols (7.4.3.1.7): their lengths,
// themselves coded.
func (d *decoder) symbolCodes(r *bitReader, n int) (*prefixCode, error) {
	runs := make([]byte, 35)
	for i := range runs {
		runs[i] = byte(r.bits(4))
	}
	code := newPrefixCode(runs)
	if code == nil || r.over {
		return nil, damaged("the codes of the lengths of the codes of symbols")
	}
	if err := d.take(5*int64(n) + 2048); err != nil {
		return nil, err
	}
	lengths := make([]byte, 0, n)
	for len(lengths) < n {
		v, ok := code.read(r)
		if !ok {
			return nil, damaged("the lengths of the codes of symbols end at %d of %d", len(lengths), n)
		}
		count, length := 1, byte(v)
		switch v {
		case 32:
			if len(lengths) == 0 {
				return nil, damaged("the length of a code repeated before the first")
			}
			count, length = int(r.bits(2))+3, lengths[len(lengths)-1]
		case 33:
			count, length = int(r.bits(3))+3, 0
		case 34:
			count, length = int(r.bits(7))+11, 0
		}
		if count > n-len(lengths) {
			return nil, damaged("the lengths of the codes of more than %d symbols", n)
		}
		if err := d.work(int64(16 + count)); err != nil {
			return nil, err
		}
		for ; count > 0; count-- {
			lengths = append(lengths, length)
		}
	}
	r.align()
	codes := newPrefixCode(lengths)
	if codes == nil || r.over {
		return nil, damaged("the codes of symbols")
	}
	return codes, nil
}
