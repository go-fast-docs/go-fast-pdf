// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"encoding/binary"
	"math/rand/v2"
)

// An encoder of JBIG2 for the tests. It is written to be plain, not fast:
// the context of each pixel is made from the list of the places of the
// standard's figures, one pixel at a time, so that it has nothing in
// common with the way the decoder does it.

func (b *bitmap) get(x, y int) int {
	if x < 0 || y < 0 || x >= b.w || y >= b.h {
		return 0
	}
	return int(b.pix[y*b.stride+x/8] >> (7 - x%8) & 1)
}

func (b *bitmap) set(x, y, v int) {
	if x < 0 || y < 0 || x >= b.w || y >= b.h {
		return
	}
	m := byte(0x80) >> (x % 8)
	b.pix[y*b.stride+x/8] &^= m
	if v != 0 {
		b.pix[y*b.stride+x/8] |= m
	}
}

func (b *bitmap) blacken() {
	for y := range b.h {
		for x := range b.w {
			b.set(x, y, 1)
		}
	}
}

func blank(w, h int) *bitmap {
	s := strideOf(w)
	return &bitmap{w: w, h: h, stride: s, pix: make([]byte, s*h)}
}

// scribble makes a picture that has runs and edges, as a scan has, with
// some rows that are the same as the one before.
func scribble(r *rand.Rand, w, h int) *bitmap {
	b := blank(w, h)
	for y := range h {
		switch k := r.IntN(8); {
		case k == 0 && y > 0 || k == 1 && y > 0:
			copy(b.row(y), b.row(y-1))
			continue
		case k == 2:
			continue
		}
		v := r.IntN(2)
		for x := range w {
			switch {
			case y > 0 && r.IntN(4) != 0:
				v = b.get(x, y-1)
			case r.IntN(5) == 0:
				v = 1 - v
			}
			b.set(x, y, v)
		}
	}
	return b
}

// mq is the encoder of E.2.
type mq struct {
	a, c uint32
	ct   int
	out  []byte // with a byte before the first
}

func newMQ() *mq { return &mq{a: 0x8000, ct: 12, out: []byte{0}} }

func (e *mq) encode(cx *byte, d int) {
	est := estimates[*cx]
	qe := uint32(est.qe >> registerShift)
	e.a -= qe
	if d == int(*cx&1) {
		if e.a&0x8000 != 0 {
			e.c += qe
			return
		}
		if e.a < qe {
			e.a = qe
		} else {
			e.c += qe
		}
		*cx = est.mps
	} else {
		if e.a < qe {
			e.c += qe
		} else {
			e.a = qe
		}
		*cx = est.lps
	}
	for {
		e.a <<= 1
		e.c <<= 1
		if e.ct--; e.ct == 0 {
			e.byteOut()
		}
		if e.a&0x8000 != 0 {
			return
		}
	}
}

func (e *mq) byteOut() {
	last := &e.out[len(e.out)-1]
	if *last != 0xFF && e.c >= 0x8000000 {
		*last++
		if *last == 0xFF {
			e.c &= 0x7FFFFFF
		}
	}
	if *last == 0xFF {
		e.out = append(e.out, byte(e.c>>20))
		e.c &= 0xFFFFF
		e.ct = 7
		return
	}
	e.out = append(e.out, byte(e.c>>19))
	e.c &= 0x7FFFF
	e.ct = 8
}

// flush ends the data (E.2.9) and returns it with its marker.
func (e *mq) flush() []byte {
	t := e.c + e.a
	e.c |= 0xFFFF
	if e.c >= t {
		e.c -= 0x8000
	}
	e.c <<= e.ct
	e.byteOut()
	e.c <<= e.ct
	e.byteOut()
	if e.out[len(e.out)-1] != 0xFF {
		e.out = append(e.out, 0xFF)
	}
	return append(e.out, 0xAC)[1:]
}

// integer encodes an integer (A.2); oob is OOB.
func (e *mq) integer(cx *intContext, v int64, oob bool) {
	prev := 1
	put := func(v uint64, n int) {
		for n--; n >= 0; n-- {
			b := int(v >> n & 1)
			e.encode(&cx[prev], b)
			if prev < 256 {
				prev = prev<<1 | b
			} else {
				prev = (prev<<1|b)&511 | 256
			}
		}
	}
	if oob {
		put(1, 1)
		put(0, 1)
		put(0, 2)
		return
	}
	if v < 0 {
		put(1, 1)
		v = -v
	} else {
		put(0, 1)
	}
	u := uint64(v)
	switch {
	case u < 4:
		put(0, 1)
		put(u, 2)
	case u < 20:
		put(2, 2)
		put(u-4, 4)
	case u < 84:
		put(6, 3)
		put(u-20, 6)
	case u < 340:
		put(14, 4)
		put(u-84, 8)
	case u < 4436:
		put(30, 5)
		put(u-340, 12)
	default:
		put(31, 5)
		put(u-4436, 32)
	}
}

func (e *mq) id(cx []byte, n uint, id int) {
	prev := 1
	for i := int(n) - 1; i >= 0; i-- {
		b := id >> i & 1
		e.encode(&cx[prev], b)
		prev = prev<<1 | b
	}
}

// The places of the pixels of each template, in the order of their bits
// of the context from the highest on, and which of them are movable, by
// their number from 1 on.
type place struct{ x, y, at int }

var naiveTemplates = [5][]place{
	{{-2, -2, 4}, {-1, -2, 0}, {0, -2, 0}, {1, -2, 0}, {2, -2, 3},
		{-3, -1, 2}, {-2, -1, 0}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {2, -1, 0}, {3, -1, 1},
		{-4, 0, 0}, {-3, 0, 0}, {-2, 0, 0}, {-1, 0, 0}},
	{{-1, -2, 0}, {0, -2, 0}, {1, -2, 0}, {2, -2, 0},
		{-2, -1, 0}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {2, -1, 0}, {3, -1, 1},
		{-3, 0, 0}, {-2, 0, 0}, {-1, 0, 0}},
	{{-1, -2, 0}, {0, -2, 0}, {1, -2, 0},
		{-2, -1, 0}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {2, -1, 1},
		{-2, 0, 0}, {-1, 0, 0}},
	{{-3, -1, 0}, {-2, -1, 0}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {2, -1, 1},
		{-4, 0, 0}, {-3, 0, 0}, {-2, 0, 0}, {-1, 0, 0}},
	{{-2, -2, 11}, {-1, -2, 4}, {0, -2, 2}, {1, -2, 5}, {2, -2, 9},
		{-3, -1, 12}, {-2, -1, 3}, {-1, -1, 0}, {0, -1, 0}, {1, -1, 0}, {2, -1, 6}, {3, -1, 10},
		{-4, 0, 8}, {-3, 0, 7}, {-2, 0, 1}, {-1, 0, 0}},
}

func naiveContext(b *bitmap, template int, at []point, x, y int) int {
	c := 0
	for _, p := range naiveTemplates[template] {
		if p.at > 0 {
			p.x, p.y = int(at[p.at-1].x), int(at[p.at-1].y)
		}
		c = c<<1 | b.get(x+p.x, y+p.y)
	}
	return c
}

var naiveTypical = [5]int{0x9B25, 0x0795, 0x00E5, 0x0195, 0x9B25}

// generic encodes a picture as a generic region.
func (e *mq) generic(cx []byte, b *bitmap, p *pixels) {
	same := 0
	for y := 0; y < b.h; y++ {
		if p.typical {
			like := 1
			for x := 0; x < b.w; x++ {
				if b.get(x, y) != b.get(x, y-1) {
					like = 0
				}
			}
			e.encode(&cx[naiveTypical[p.template]], like^same)
			if same = like; same == 1 {
				continue
			}
		}
		for x := 0; x < b.w; x++ {
			if p.skip != nil && p.skip.get(x, y) == 1 {
				continue
			}
			e.encode(&cx[naiveContext(b, p.template, p.at, x, y)], b.get(x, y))
		}
	}
}

// refine encodes a picture as the refinement of another.
func (e *mq) refine(cx []byte, b *bitmap, p *refinement) {
	ref := func(x, y int) int { return p.ref.get(x-int(p.dx), y-int(p.dy)) }
	implied := func(x, y int) bool {
		v := ref(x, y)
		for i := range 9 {
			if ref(x+i%3-1, y+i/3-1) != v {
				return false
			}
		}
		return true
	}
	same := 0
	for y := 0; y < b.h; y++ {
		if p.typical {
			like := 1
			for x := 0; x < b.w; x++ {
				if implied(x, y) && b.get(x, y) != ref(x, y) {
					like = 0
				}
			}
			t := 0x10
			if p.template == 1 {
				t = 0x08
			}
			e.encode(&cx[t], like^same)
			same = like
		}
		for x := 0; x < b.w; x++ {
			if same == 1 && implied(x, y) {
				continue
			}
			c := 0
			add := func(v int) { c = c<<1 | v }
			if p.template == 0 {
				add(b.get(x+int(p.at[0].x), y+int(p.at[0].y)))
			} else {
				add(b.get(x-1, y-1))
			}
			add(b.get(x, y-1))
			add(b.get(x+1, y-1))
			add(b.get(x-1, y))
			if p.template == 0 {
				add(ref(x+int(p.at[1].x), y+int(p.at[1].y)))
				for i := 1; i < 9; i++ {
					add(ref(x+i%3-1, y+i/3-1))
				}
			} else {
				for _, q := range [][2]int{{0, -1}, {-1, 0}, {0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					add(ref(x+q[0], y+q[1]))
				}
			}
			e.encode(&cx[c], b.get(x, y))
		}
	}
}

// bitWriter writes Huffman codes.
type bitWriter struct {
	out []byte
	n   int // bits used of the last byte
}

func (w *bitWriter) bits(v uint64, n int) {
	for n--; n >= 0; n-- {
		if w.n == 0 {
			w.out = append(w.out, 0)
		}
		w.out[len(w.out)-1] |= byte(v>>n&1) << (7 - w.n)
		w.n = (w.n + 1) % 8
	}
}

func (w *bitWriter) code(s string) {
	for _, c := range s {
		w.bits(uint64(c-'0'), 1)
	}
}

func (w *bitWriter) bytes(b []byte) {
	w.n = 0
	w.out = append(w.out, b...)
}

// prefix writes the code of the i-th thing that c codes.
func (w *bitWriter) prefix(c *prefixCode, i int) {
	for n := 1; n <= maxCode; n++ {
		for k := uint32(0); k < c.count[n]; k++ {
			if c.order[c.start[n]+k] == uint32(i) {
				w.bits(uint64(c.first[n]+k), n)
				return
			}
		}
	}
	panic("no code")
}

func (w *bitWriter) value(t *huffTable, v int64, oob bool) {
	for i, l := range t.lines {
		switch {
		case l.prefix == 0 || l.oob != oob:
			continue
		case oob:
			w.prefix(t.code, i)
			return
		case l.downward && v <= l.low:
			w.prefix(t.code, i)
			w.bits(uint64(l.low-v), int(l.bits))
			return
		case !l.downward && v >= l.low && v-l.low < 1<<l.bits:
			w.prefix(t.code, i)
			w.bits(uint64(v-l.low), int(l.bits))
			return
		}
	}
	panic("a value that the table does not have")
}

// fax encodes a picture as Group 4, with the codes of runs up to 8
// pixels: a longer one is made of several, with runs of none between.
func fax(b *bitmap, end bool) []byte {
	white := []string{"00110101", "000111", "0111", "1000", "1011", "1100", "1110", "1111", "10011"}
	black := []string{"0000110111", "010", "11", "10", "011", "0011", "0010", "00011", "000101"}
	w := &bitWriter{}
	for y := 0; y < b.h; y++ {
		x, v := 0, 0
		run := func() int {
			n := 0
			for x < b.w && n < 8 && b.get(x, y) == v {
				x++
				n++
			}
			v = 1 - v
			return n
		}
		for x < b.w {
			w.code("001")
			w.code(white[run()])
			w.code(black[run()])
		}
	}
	if end {
		w.bits(0x001001, 24)
	}
	return w.out
}

// coder writes the values of a text region or a symbol dictionary, with
// Huffman codes or arithmetically.
type coder struct {
	huffman bool
	w       *bitWriter
	mq      *mq
	ints    *intContexts
	generic []byte
	refine  []byte
}

func newCoder(huffman bool, idBits uint) *coder {
	return &coder{huffman: huffman, w: &bitWriter{}, mq: newMQ(), ints: &intContexts{iaid: make([]byte, 1<<idBits)},
		generic: make([]byte, 1<<16), refine: make([]byte, refineContexts)}
}

func (c *coder) value(cx *intContext, t *huffTable, v int64) {
	if c.huffman {
		c.w.value(t, v, false)
	} else {
		c.mq.integer(cx, v, false)
	}
}

func (c *coder) oob(cx *intContext, t *huffTable) {
	if c.huffman {
		c.w.value(t, 0, true)
	} else {
		c.mq.integer(cx, 0, true)
	}
}

func (c *coder) data() []byte {
	if c.huffman {
		return c.w.out
	}
	return c.mq.flush()
}

// refinement encodes the bits of a refined symbol.
func (c *coder) refinement(b *bitmap, p *refinement, size *huffTable) {
	if !c.huffman {
		c.mq.refine(c.refine, b, p)
		return
	}
	e := newMQ()
	e.refine(c.refine, b, p)
	data := e.flush()
	c.w.value(size, int64(len(data)), false)
	c.w.bytes(data)
}

// instance is a symbol in a text region.
type instance struct {
	ds int64 // from the end of the one before, or of the first of the strip before
	t  int   // in the strip
	id int
	// refined is the symbol refined, nil if it is not, and dx, dy its
	// offset.
	refined *bitmap
	dx, dy  int64
}

// strip is the symbols of a strip and how far it is from the one before.
type strip struct {
	dt    int64
	insts []instance
}

// before is how many strips above the region the first one is counted
// from: 1 where the table of their distances has no 0.
func (t *textCoding) before() int64 {
	if t.huffman && t.deltaT.lines[0].low > 0 {
		return 1
	}
	return 0
}

// text encodes the strips of a text region.
func (c *coder) text(t *textCoding, strips []strip) {
	c.value(&c.ints.iadt, t.deltaT, t.before())
	for _, s := range strips {
		c.value(&c.ints.iadt, t.deltaT, s.dt)
		for i, in := range s.insts {
			if i == 0 {
				c.value(&c.ints.iafs, t.firstS, in.ds)
			} else {
				c.value(&c.ints.iads, t.deltaS, in.ds)
			}
			if t.logStrips > 0 {
				if c.huffman {
					c.w.bits(uint64(in.t), int(t.logStrips))
				} else {
					c.mq.integer(&c.ints.iait, int64(in.t), false)
				}
			}
			switch {
			case !c.huffman:
				c.mq.id(c.ints.iaid, t.codeLen, in.id)
			case t.codes == nil:
				c.w.bits(uint64(in.id), int(t.codeLen))
			default:
				c.w.prefix(t.codes, in.id)
			}
			if !t.refine {
				continue
			}
			refined := uint64(0)
			if in.refined != nil {
				refined = 1
			}
			if c.huffman {
				c.w.bits(refined, 1)
			} else {
				c.mq.integer(&c.ints.iari, int64(refined), false)
			}
			if in.refined == nil {
				continue
			}
			b := t.symbols[in.id]
			dw, dh := int64(in.refined.w-b.w), int64(in.refined.h-b.h)
			c.value(&c.ints.iardw, t.refineW, dw)
			c.value(&c.ints.iardh, t.refineH, dh)
			c.value(&c.ints.iardx, t.refineX, in.dx)
			c.value(&c.ints.iardy, t.refineY, in.dy)
			p := t.refineWith
			p.ref, p.dx, p.dy = b, floorHalf(dw)+in.dx, floorHalf(dh)+in.dy
			c.refinement(in.refined, &p, t.refineSize)
		}
		c.oob(&c.ints.iads, t.deltaS)
	}
}

func floorHalf(v int64) int64 {
	if v < 0 {
		return -((1 - v) / 2)
	}
	return v / 2
}

// drawText is what the strips of a text region make of dst, pixel by
// pixel, after the steps of 6.4.5.
func drawText(dst *bitmap, t *textCoding, strips []strip) {
	stripT, firstS := -int(t.before())<<t.logStrips, 0
	for _, s := range strips {
		stripT += int(s.dt) << t.logStrips
		curS := 0
		for i, in := range s.insts {
			if i == 0 {
				firstS += int(in.ds)
				curS = firstS
			} else {
				curS += int(in.ds) + int(t.offset)
			}
			b := t.symbols[in.id]
			if in.refined != nil {
				b = in.refined
			}
			if !t.transposed && (t.corner == topRight || t.corner == bottomRight) {
				curS += b.w - 1
			} else if t.transposed && (t.corner == bottomLeft || t.corner == bottomRight) {
				curS += b.h - 1
			}
			x, y := curS, stripT+in.t
			if t.transposed {
				x, y = y, x
			}
			if t.corner == topRight || t.corner == bottomRight {
				x -= b.w - 1
			}
			if t.corner == bottomLeft || t.corner == bottomRight {
				y -= b.h - 1
			}
			plainDraw(dst, b, x, y, t.op)
			if !t.transposed && (t.corner == topLeft || t.corner == bottomLeft) {
				curS += b.w - 1
			} else if t.transposed && (t.corner == topLeft || t.corner == topRight) {
				curS += b.h - 1
			}
		}
	}
}

// plainDraw is bitmap.draw, pixel by pixel.
func plainDraw(dst, src *bitmap, x, y int, op operator) {
	for sy := 0; sy < src.h; sy++ {
		for sx := 0; sx < src.w; sx++ {
			s, d := src.get(sx, sy), dst.get(x+sx, y+sy)
			switch op {
			case opOr:
				d |= s
			case opAnd:
				d &= s
			case opXor:
				d ^= s
			case opXnor:
				d = 1 - d ^ s
			case opReplace:
				d = s
			}
			dst.set(x+sx, y+sy, d)
		}
	}
}

// newSymbol is a symbol to be put in a dictionary: its bitmap, and where
// the dictionary is one of aggregations, what it is made of: one symbol
// refined, with the offsets in insts, or several put together.
type newSymbol struct {
	b     *bitmap
	insts []strip
}

// dictionary encodes the symbols of a dictionary after its flags. They
// are in classes of one height.
func (c *coder) dictionary(s *symbolCoding, in []*bitmap, classes [][]newSymbol, collective int, exports []int64) {
	height := 0
	all := append([]*bitmap(nil), in...)
	total := len(in) + int(s.defined)
	for _, class := range classes {
		c.value(&c.ints.iadh, s.deltaHeight, int64(class[0].b.h-height))
		height = class[0].b.h
		width, sum := 0, 0
		for _, n := range class {
			c.value(&c.ints.iadw, s.deltaWidth, int64(n.b.w-width))
			width = n.b.w
			sum += width
			if s.aggregate {
				t := aggregation(s, all, total)
				count := 0
				for _, s := range n.insts {
					count += len(s.insts)
				}
				c.value(&c.ints.iaai, s.instances, int64(count))
				if count > 1 {
					c.text(t, n.insts)
				} else {
					i := n.insts[0].insts[0]
					if c.huffman {
						c.w.bits(uint64(i.id), int(t.codeLen))
					} else {
						c.mq.id(c.ints.iaid, t.codeLen, i.id)
					}
					c.value(&c.ints.iardx, t.refineX, i.dx)
					c.value(&c.ints.iardy, t.refineY, i.dy)
					p := s.refine
					p.ref, p.dx, p.dy = all[i.id], i.dx, i.dy
					c.refinement(n.b, &p, t.refineSize)
				}
			} else if !c.huffman {
				c.mq.generic(c.generic, n.b, &s.pixels)
			}
			all = append(all, n.b)
		}
		c.oob(&c.ints.iadw, s.deltaWidth)
		if c.huffman && !s.aggregate {
			b := blank(sum, height)
			x := 0
			for _, n := range class {
				plainDraw(b, n.b, x, 0, opOr)
				x += n.b.w
			}
			if collective == 0 {
				c.w.value(s.bitmapSize, 0, false)
				c.w.n = 0
				for y := 0; y < b.h; y++ {
					c.w.bytes(b.row(y)[:(b.w+7)/8])
				}
			} else {
				data := fax(b, collective == 2)
				c.w.value(s.bitmapSize, int64(len(data)), false)
				c.w.bytes(data)
			}
		}
	}
	for _, n := range exports {
		c.value(&c.ints.iaex, standardTable(1), n)
	}
}

// aggregation is how the symbols of an aggregation are coded (table 17).
func aggregation(s *symbolCoding, all []*bitmap, total int) *textCoding {
	t := &textCoding{huffman: s.huffman, refine: true, corner: topLeft, op: opOr, refineWith: s.refine,
		symbols: all, codeLen: bitsFor(int64(total)),
		firstS: standardTable(6), deltaS: standardTable(8), deltaT: standardTable(11),
		refineW: standardTable(15), refineH: standardTable(15), refineX: standardTable(15), refineY: standardTable(15),
		refineSize: standardTable(1)}
	if s.huffman {
		t.codeLen = max(t.codeLen, 1)
	}
	return t
}

// stream makes a sequence of segments.
type stream struct {
	b []byte
}

// segment adds a segment.
func (s *stream) segment(number uint32, kind int, data []byte, refs ...uint32) {
	s.header(number, kind, uint32(len(data)), refs...)
	s.b = append(s.b, data...)
}

func (s *stream) header(number uint32, kind int, length uint32, refs ...uint32) {
	s.b = binary.BigEndian.AppendUint32(s.b, number)
	s.b = append(s.b, byte(kind))
	if len(refs) <= 4 {
		s.b = append(s.b, byte(len(refs))<<5)
	} else {
		s.b = binary.BigEndian.AppendUint32(s.b, 7<<29|uint32(len(refs)))
		s.b = append(s.b, make([]byte, (len(refs)+8)/8)...)
	}
	for _, r := range refs {
		switch {
		case number <= 256:
			s.b = append(s.b, byte(r))
		case number <= 65536:
			s.b = binary.BigEndian.AppendUint16(s.b, uint16(r))
		default:
			s.b = binary.BigEndian.AppendUint32(s.b, r)
		}
	}
	s.b = append(s.b, 1)
	s.b = binary.BigEndian.AppendUint32(s.b, length)
}

func pageInfo(w int, h int64, flags byte, striping uint16) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(w))
	b = binary.BigEndian.AppendUint32(b, uint32(h))
	b = append(b, make([]byte, 8)...)
	b = append(b, flags)
	return binary.BigEndian.AppendUint16(b, striping)
}

func regionBytes(w, h, x, y int, op operator) []byte {
	var b []byte
	for _, v := range []int{w, h, x, y} {
		b = binary.BigEndian.AppendUint32(b, uint32(int32(v)))
	}
	return append(b, byte(op))
}

func pointBytes(at []point) (b []byte) {
	for _, p := range at {
		b = append(b, byte(p.x), byte(p.y))
	}
	return b
}

// genericSegment is the data of a generic region segment.
func genericSegment(b *bitmap, x, y int, op operator, p *pixels) []byte {
	out := regionBytes(b.w, b.h, x, y, op)
	flags := byte(p.template) << 1
	if p.typical {
		flags |= 8
	}
	out = append(out, flags)
	out = append(out, pointBytes(p.at)...)
	e := newMQ()
	e.generic(make([]byte, 1<<16), b, p)
	return append(out, e.flush()...)
}

func faxSegment(b *bitmap, x, y int, op operator, end bool) []byte {
	return append(append(regionBytes(b.w, b.h, x, y, op), 1), fax(b, end)...)
}

// refineSegment is the data of a refinement region segment.
func refineSegment(b *bitmap, x, y int, op operator, p *refinement) []byte {
	out := regionBytes(b.w, b.h, x, y, op)
	flags := byte(p.template)
	if p.typical {
		flags |= 2
	}
	out = append(out, flags)
	if p.template == 0 {
		out = append(out, pointBytes(p.at)...)
	}
	e := newMQ()
	e.refine(make([]byte, refineContexts), b, p)
	return append(out, e.flush()...)
}

// choice is what the flags of a segment say of a Huffman table, by its
// number, for the tables that the field can choose; 3 for one of the
// file's own, 0 here.
func choice(table int, standard ...int) uint16 {
	for i, n := range standard {
		if n == table {
			return uint16(i)
		}
	}
	return 3
}

// dictSegment is a symbol dictionary as the tests describe it.
type dictSegment struct {
	symbolCoding
	in      []*bitmap
	classes [][]newSymbol
	// The numbers of the standard tables, 0 for one of the file's own.
	tables     [4]int
	collective int // how bitmaps of a class are coded: 0 raw, 1 fax, 2 fax with an end
	// carry is the coder of the dictionary whose contexts go on; keep
	// says that those of this one are kept.
	carry   *coder
	keep    bool
	exports []int64 // runs; nil for all the new ones
}

func (s *dictSegment) encode() ([]byte, *coder) {
	s.defined = 0
	for _, c := range s.classes {
		s.defined += uint32(len(c))
	}
	if s.exports == nil {
		s.exports = []int64{int64(len(s.in)), int64(s.defined)}
	}
	s.exported = 0
	for i, n := range s.exports {
		if i%2 == 1 {
			s.exported += uint32(n)
		}
	}
	var flags uint16
	if s.huffman {
		flags |= 1 | choice(s.tables[0], 4, 5)<<2 | choice(s.tables[1], 2, 3)<<4 | choice(s.tables[2], 1)&1<<6 | choice(s.tables[3], 1)&1<<7
	} else {
		flags |= uint16(s.pixels.template) << 10
	}
	if s.aggregate {
		flags |= 2 | uint16(s.refine.template)<<12
	}
	c := newCoder(s.huffman, bitsFor(int64(len(s.in))+int64(s.defined)))
	if s.carry != nil {
		flags |= 1 << 8
		copy(c.generic, s.carry.generic)
		copy(c.refine, s.carry.refine)
	}
	if s.keep {
		flags |= 1 << 9
	}
	out := binary.BigEndian.AppendUint16(nil, flags)
	if !s.huffman {
		out = append(out, pointBytes(s.pixels.at)...)
	}
	if s.aggregate && s.refine.template == 0 {
		out = append(out, pointBytes(s.refine.at)...)
	}
	out = binary.BigEndian.AppendUint32(out, s.exported)
	out = binary.BigEndian.AppendUint32(out, s.defined)
	c.dictionary(&s.symbolCoding, s.in, s.classes, s.collective, s.exports)
	return append(out, c.data()...), c
}

// textSegment is a text region as the tests describe it.
type textSegment struct {
	textCoding
	w, h, x, y int
	region     operator
	black      bool // SBDEFPIXEL
	tables     [8]int
	strips     []strip
}

func (s *textSegment) encode() []byte {
	out := regionBytes(s.w, s.h, s.x, s.y, s.region)
	flags := uint16(s.logStrips)<<2 | uint16(s.corner)<<4 | uint16(s.op)<<7 | uint16(s.offset&31)<<10
	if s.huffman {
		flags |= 1
	}
	if s.refine {
		flags |= 2 | uint16(s.refineWith.template)<<15
	}
	if s.transposed {
		flags |= 1 << 6
	}
	if s.black {
		flags |= 1 << 9
	}
	out = binary.BigEndian.AppendUint16(out, flags)
	if s.huffman {
		out = binary.BigEndian.AppendUint16(out, choice(s.tables[0], 6, 7)|choice(s.tables[1], 8, 9, 10)<<2|
			choice(s.tables[2], 11, 12, 13)<<4|choice(s.tables[3], 14, 15)<<6|choice(s.tables[4], 14, 15)<<8|
			choice(s.tables[5], 14, 15)<<10|choice(s.tables[6], 14, 15)<<12|choice(s.tables[7], 1)&1<<14)
	}
	if s.refine && s.refineWith.template == 0 {
		out = append(out, pointBytes(s.refineWith.at)...)
	}
	n := 0
	for _, st := range s.strips {
		n += len(st.insts)
	}
	out = binary.BigEndian.AppendUint32(out, uint32(n))
	s.codeLen = bitsFor(int64(len(s.symbols)))
	c := newCoder(s.huffman, s.codeLen)
	if s.huffman {
		// Codes of symbols: all of one length but the first two, with a
		// run of the length before for the rest, and the runs coded in 3
		// bits: 1 for the last two, 32 for the repeats.
		lengths := symbolLengths(len(s.symbols))
		runs := make([]byte, 35)
		for _, l := range lengths {
			runs[l] = 3
		}
		runs[32], runs[0] = 3, 3
		for _, l := range runs {
			c.w.bits(uint64(l), 4)
		}
		code := newPrefixCode(runs)
		for i := 0; i < len(lengths); {
			k := i + 1
			for k < len(lengths) && lengths[k] == lengths[i] {
				k++
			}
			c.w.prefix(code, int(lengths[i]))
			i++
			for k-i >= 3 {
				m := min(k-i, 6)
				c.w.prefix(code, 32)
				c.w.bits(uint64(m-3), 2)
				i += m
			}
		}
		c.w.n = 0
		s.codes = newPrefixCode(lengths)
	}
	c.text(&s.textCoding, s.strips)
	return append(out, c.data()...)
}

// symbolLengths are lengths of codes for n symbols: short ones for the
// first, and one length for all others.
func symbolLengths(n int) []byte {
	l := make([]byte, n)
	for i := range l {
		switch {
		case i == 0 && n > 1:
			l[i] = 1
		case i == 1 && n > 2:
			l[i] = 2
		default:
			l[i] = byte(2 + bitsFor(int64(n)))
		}
	}
	return l
}

func patternSegment(patterns []*bitmap, template int, mmr bool) []byte {
	w, h := patterns[0].w, patterns[0].h
	all := blank(w*len(patterns), h)
	for i, p := range patterns {
		plainDraw(all, p, i*w, 0, opOr)
	}
	flags := byte(template) << 1
	if mmr {
		flags |= 1
	}
	out := []byte{flags, byte(w), byte(h)}
	out = binary.BigEndian.AppendUint32(out, uint32(len(patterns)-1))
	if mmr {
		return append(out, fax(all, false)...)
	}
	p := nominal(template)
	p.at[0] = point{int8(-w), 0}
	e := newMQ()
	e.generic(make([]byte, 1<<16), all, p)
	return append(out, e.flush()...)
}

// nominal is a template with its movable pixels where they usually are.
func nominal(template int) *pixels {
	return &pixels{template: template, at: append([]point(nil), templates[template].at...)}
}

// halftoneSegment is a halftone region as the tests describe it.
type halftoneSegment struct {
	w, h, x, y   int
	region, op   operator
	black, skip  bool
	mmr          bool
	template     int
	gridW, gridH int
	gridX, gridY int
	stepX, stepY int
	patterns     []*bitmap
	values       []int // of the grid
}

func (s *halftoneSegment) place(m, n int) (x, y int) {
	return (s.gridX + n*s.stepY + m*s.stepX) >> 8, (s.gridY + n*s.stepX - m*s.stepY) >> 8
}

func (s *halftoneSegment) encode() []byte {
	out := regionBytes(s.w, s.h, s.x, s.y, s.region)
	flags := byte(s.template)<<1 | byte(s.op)<<4
	if s.mmr {
		flags |= 1
	}
	if s.skip {
		flags |= 8
	}
	if s.black {
		flags |= 0x80
	}
	out = append(out, flags)
	for _, v := range []int{s.gridW, s.gridH, s.gridX, s.gridY} {
		out = binary.BigEndian.AppendUint32(out, uint32(int32(v)))
	}
	out = binary.BigEndian.AppendUint16(out, uint16(s.stepX))
	out = binary.BigEndian.AppendUint16(out, uint16(s.stepY))
	p := nominal(s.template)
	if s.skip {
		p.skip = blank(s.gridW, s.gridH)
		for n := 0; n < s.gridH; n++ {
			for m := 0; m < s.gridW; m++ {
				x, y := s.place(m, n)
				if x+s.patterns[0].w <= 0 || x >= s.w || y+s.patterns[0].h <= 0 || y >= s.h {
					p.skip.set(m, n, 1)
				}
			}
		}
	}
	e := newMQ()
	cx := make([]byte, 1<<16)
	for bit := int(bitsFor(int64(len(s.patterns)))) - 1; bit >= 0; bit-- {
		plane := blank(s.gridW, s.gridH)
		for i, v := range s.values {
			if p.skip != nil && p.skip.get(i%s.gridW, i/s.gridW) == 1 {
				continue
			}
			v ^= v >> 1
			plane.set(i%s.gridW, i/s.gridW, v>>bit&1)
		}
		if s.mmr {
			out = append(out, fax(plane, true)...)
		} else {
			e.generic(cx, plane, p)
		}
	}
	if s.mmr {
		return out
	}
	return append(out, e.flush()...)
}

// draw is what the region makes of dst.
func (s *halftoneSegment) draw(dst *bitmap) {
	b := blank(s.w, s.h)
	if s.black {
		b.blacken()
	}
	for n := 0; n < s.gridH; n++ {
		for m := 0; m < s.gridW; m++ {
			x, y := s.place(m, n)
			plainDraw(b, s.patterns[s.values[n*s.gridW+m]], x, y, s.op)
		}
	}
	plainDraw(dst, b, s.x, s.y, s.region)
}

// tableSegment is the data of a code table segment of the lines given:
// those of values that follow each other from low on, the one below them,
// the one above, and OOB if there is one.
func tableSegment(lines []huffLine) []byte {
	// Prefix lengths in 4 bits, range lengths in 6.
	flags := byte(3<<1 | 5<<4)
	w := &bitWriter{}
	low, high := lines[0].low, lines[0].low
	for i, l := range lines {
		w.bits(uint64(l.prefix), 4)
		switch {
		case l.oob:
			flags |= 1
		case i < len(lines)-3 || i < len(lines)-2 && !lines[len(lines)-1].oob:
			w.bits(uint64(l.bits), 6)
			high += 1 << l.bits
		}
	}
	out := []byte{flags}
	out = binary.BigEndian.AppendUint32(out, uint32(int32(low)))
	out = binary.BigEndian.AppendUint32(out, uint32(int32(high)))
	return append(out, w.out...)
}
