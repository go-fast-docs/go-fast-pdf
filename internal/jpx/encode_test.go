// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"encoding/binary"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
)

// An encoder for the tests, of everything in Part 1 that a decoder has to
// read. It is not for use: it is as plain as the standard says things,
// and slow. The passes of the code-blocks, the arithmetic coder, the tag
// trees and the forward wavelets are written apart from the decoder's, so
// that the one tests the other. Where the tiles, the bands and the
// precincts are, the order of the packets and which header holds for a tile
// it has from the decoder: those are tested by what OpenJPEG makes of its
// streams (TestReferences), by the files of other encoders in testdata,
// and by those of ITU-T T.803 (TestConformance).

// picture is what is encoded, and how.
type picture struct {
	x0, y0, x1, y1     int // on the reference grid
	tx0, ty0, tdx, tdy int // tiles; tdx 0 for one tile
	comps              []component
	samples            [][]int // of each component, from 0 up even when signed

	levels       int
	xcb, ycb     int // exponents; 0 for 6
	style        uint8
	irreversible bool
	transform    bool
	layers       int // 0 for 1
	order        uint8
	precincts    []uint8 // for each level, PPy<<4|PPx; nil for none
	sop, eph     bool
	derived      bool // quantisation
	mant         int
	guard        int // 0 for 2
	roi          int // the component of a region of interest plus 1
	poc          []progression
	pocInTile    bool
	parts        int // tile-parts of a tile, 0 for 1
	ppm, ppt     bool
	backwards    bool              // their marker segments come in the order of the index turned round
	more         buffer            // marker segments for the main header, after the others
	tiles        map[[2]int]buffer // and for that of a part of a tile
	coc          bool              // the last component has a style of its own
	noEnd        bool              // no EOC, and the length of the last tile-part 0
	// spoil, when there, changes the data of each codeword segment.
	spoil func(data []byte, raw bool) []byte
	// filled, when there, is the data of every code-block, for as many
	// passes as can be.
	filled []byte
}

func (p *picture) clean() {
	if p.tdx == 0 {
		p.tdx, p.tdy = p.x1-p.tx0, p.y1-p.ty0
	}
	if p.xcb == 0 {
		p.xcb = 6
	}
	if p.ycb == 0 {
		p.ycb = 6
	}
	p.layers, p.parts = max(p.layers, 1), max(p.parts, 1)
	if p.guard == 0 {
		p.guard = 2
	}
}

type buffer []byte

func (b *buffer) u8(v int)  { *b = append(*b, byte(v)) }
func (b *buffer) u16(v int) { *b = binary.BigEndian.AppendUint16(*b, uint16(v)) }
func (b *buffer) u32(v int) { *b = binary.BigEndian.AppendUint32(*b, uint32(v)) }

// segment writes a marker segment.
func (b *buffer) segment(mark int, body buffer) {
	b.u16(mark)
	b.u16(len(body) + 2)
	*b = append(*b, body...)
}

// exps are the exponents of the steps of a component's bands.
func (p *picture) exps(c, levels int) []int {
	// The irreversible steps are of about one part in 16 of a unit, for
	// samples of 8 bits; a component transform needs one bit more.
	extra := btoi(p.transform && c < 3)
	if p.irreversible {
		extra = 4
	}
	if p.filled != nil {
		extra = 31 - p.guard - p.comps[c].depth
	}
	out := []int{p.comps[c].depth + extra}
	for range levels {
		e, more := out[0], btoi(p.filled == nil)
		out = append(out, e+more, e+more, e+2*more)
	}
	if p.irreversible {
		out[0] += levels // so that the derived ones are not below 0
	}
	return out
}

func (p *picture) compStyle(c int) (levels, xcb, ycb int) {
	if p.coc && c == len(p.comps)-1 {
		return max(p.levels-1, 0), 5, 3
	}
	return p.levels, p.xcb, p.ycb
}

func (p *picture) quantSegment(c int) buffer {
	levels, _, _ := p.compStyle(c)
	var q buffer
	exps := p.exps(c, levels)
	switch {
	case !p.irreversible:
		q.u8(p.guard << 5)
		for _, e := range exps {
			q.u8(e << 3)
		}
	case p.derived:
		q.u8(p.guard<<5 | 1)
		q.u16(exps[0]<<11 | p.mant)
	default:
		q.u8(p.guard<<5 | 2)
		for _, e := range exps {
			q.u16(e<<11 | p.mant)
		}
	}
	return q
}

func (p *picture) pocSegment() buffer {
	var b buffer
	num := func(v int) {
		if len(p.comps) > 256 {
			b.u16(v)
		} else {
			b.u8(v)
		}
	}
	for _, v := range p.poc {
		b.u8(v.res0)
		num(v.comp0)
		b.u16(v.layers)
		b.u8(v.res1)
		num(v.comp1)
		b.u8(int(v.order))
	}
	return b
}

// encode writes the codestream.
func (p *picture) encode() []byte {
	p.clean()
	var out buffer
	out.u16(markSOC)
	var s buffer
	s.u16(0)
	for _, v := range []int{p.x1, p.y1, p.x0, p.y0, p.tdx, p.tdy, p.tx0, p.ty0} {
		s.u32(v)
	}
	s.u16(len(p.comps))
	for _, c := range p.comps {
		s.u8(c.depth - 1 | btoi(c.signed)<<7)
		s.u8(c.dx)
		s.u8(c.dy)
	}
	out.segment(markSIZ, s)
	s = nil
	s.u8(btoi(p.precincts != nil) | btoi(p.sop)<<1 | btoi(p.eph)<<2)
	s.u8(int(p.order))
	s.u16(p.layers)
	s.u8(btoi(p.transform))
	style := func(b *buffer, levels, xcb, ycb int) {
		b.u8(levels)
		b.u8(xcb - 2)
		b.u8(ycb - 2)
		b.u8(int(p.style))
		b.u8(btoi(!p.irreversible))
		if p.precincts != nil {
			for r := range levels + 1 {
				b.u8(int(p.precincts[min(r, len(p.precincts)-1)]))
			}
		}
	}
	style(&s, p.levels, p.xcb, p.ycb)
	out.segment(markCOD, s)
	out.segment(markQCD, p.quantSegment(0))
	for c := 1; c < len(p.comps); c++ {
		var b buffer
		if len(p.comps) > 256 {
			b.u16(c)
		} else {
			b.u8(c)
		}
		out.segment(markQCC, append(b, p.quantSegment(c)...))
		if l, x, y := p.compStyle(c); p.coc && c == len(p.comps)-1 {
			b = b[:1+btoi(len(p.comps) > 256)]
			b.u8(btoi(p.precincts != nil))
			style(&b, l, x, y)
			out.segment(markCOC, b)
		}
	}
	if p.roi > 0 {
		out.segment(markRGN, buffer{byte(p.roi - 1), 0, byte(p.roiShift())})
	}
	if p.poc != nil && !p.pocInTile {
		out.segment(markPOC, p.pocSegment())
	}
	out = append(out, p.more...)
	out.segment(0xFF64, buffer("\x00\x01made for a test")) // COM

	// The decoder's own reading of that says where everything is.
	d := &decoder{left: 1 << 40, steps: 1 << 40, cs: &codestream{data: append(out[:len(out):len(out)], 0xFF, markSOT&0xFF, 0, 10, 0, 0, 0, 0, 0, 0, 0, 0)}}
	if err := d.cs.readMain(d); err != nil {
		panic(err)
	}
	type part struct{ header, headers, body buffer }
	var all [][]part
	for i := range d.cs.nx * d.cs.ny {
		var head buffer
		if p.poc != nil && p.pocInTile {
			head.segment(markPOC, p.pocSegment())
		}
		heads := append(head[:len(head):len(head)], p.tiles[[2]int{i, 0}]...)
		spans := []tilePart{{header: span{0, len(heads)}}}
		for k := 1; k < p.parts; k++ {
			from := len(heads)
			heads = append(heads, p.tiles[[2]int{i, k}]...)
			spans = append(spans, tilePart{header: span{from, len(heads)}})
		}
		code := d.cs.data
		d.cs.data = heads
		t, err := d.newTile(i, spans)
		if err != nil {
			panic(err)
		}
		d.cs.data = code
		packets := p.packets(t)
		parts := make([]part, p.parts)
		for k, s := range spans {
			parts[k].header = heads[s.header.from:s.header.to:s.header.to]
		}
		for k, pk := range packets {
			at := &parts[k*p.parts/len(packets)]
			if p.sop {
				at.body.segment(markSOP, buffer{byte(k >> 8), byte(k)})
			}
			if p.ppm || p.ppt {
				at.headers = append(at.headers, pk.header...)
			} else {
				at.body = append(at.body, pk.header...)
			}
			at.body = append(at.body, pk.body...)
		}
		all = append(all, parts)
	}
	if p.ppm {
		var b buffer
		for k := range p.parts {
			for _, parts := range all {
				b.u32(len(parts[k].headers))
				b = append(b, parts[k].headers...)
			}
		}
		p.packed(&out, markPPM, b, 40, 0) // wherever that cuts
	}
	next := make([]int, len(all)) // the index of PPT segments
	for k := range p.parts {
		for i, parts := range all {
			at := &parts[k]
			if p.ppt {
				next[i] = p.packed(&at.header, markPPT, at.headers, 30, next[i])
			}
			size := 12 + len(at.header) + 2 + len(at.body)
			if p.noEnd && k == p.parts-1 && i == len(all)-1 {
				size = 0
			}
			var b buffer
			b.u16(i)
			b.u32(size)
			b.u8(k)
			b.u8(btoi(k == 0) * p.parts)
			out.segment(markSOT, b)
			out = append(out, at.header...)
			out.u16(markSOD)
			out = append(out, at.body...)
		}
	}
	if !p.noEnd {
		out.u16(markEOC)
	}
	return out
}

// packed writes packet headers into marker segments of n bytes with an
// index from z, and returns the next index.
func (p *picture) packed(out *buffer, mark int, b buffer, n, z int) int {
	var list []buffer
	for len(b) > 0 {
		m := min(len(b), n)
		list = append(list, append(buffer{byte(z + len(list))}, b[:m]...))
		b = b[m:]
	}
	if p.backwards {
		slices.Reverse(list)
	}
	for _, body := range list {
		out.segment(mark, body)
	}
	return z + len(list)
}

// roiShift is what the coefficients of the region are moved up by: above
// all bits of the others.
func (p *picture) roiShift() int {
	levels, _, _ := p.compStyle(p.roi - 1)
	s := 0
	for _, e := range p.exps(p.roi-1, levels) {
		s = max(s, p.guard+e-1)
	}
	return s
}

type packet struct{ header, body buffer }

// coded is a code-block: its passes, where each layer ends, and the
// codeword segments.
type coded struct {
	first    int // the layer it comes in with, the number of them for none
	zeros    int
	upto     []int // passes, for each layer
	segments []codeword
	sent     int // passes
	lblock   int
}

type codeword struct {
	passes int
	data   []byte
	sent   int // bytes
	had    int // passes
}

// packets encodes a tile.
func (p *picture) packets(t *tile) []packet {
	type key struct{ c, r, k int }
	blocks := map[key][][]*coded{} // for each band
	random := rand.New(rand.NewPCG(1, uint64(t.x0*7+t.y0)))
	for c, coefs := range p.coefficients(t) {
		tc := &t.comps[c]
		for r := range tc.res {
			res := &tc.res[r]
			for k := range res.precincts {
				var bands [][]*coded
				pr, err := t.d.precinct(res, k)
				if err != nil {
					panic(err)
				}
				for i := range res.bands {
					b, pb := &res.bands[i], &pr[i]
					w := b.x1 - b.x0
					var list []*coded
					for at := range pb.blocks {
						cx, cy := pb.cx0+at%pb.nw, pb.cy0+at/pb.nw
						x0, x1 := max(cx<<b.xcb, b.x0), min((cx+1)<<b.xcb, b.x1)
						y0, y1 := max(cy<<b.ycb, b.y0), min((cy+1)<<b.ycb, b.y1)
						var v [][]int
						for y := y0; y < y1; y++ {
							v = append(v, coefs[r][i][(y-b.y0)*w:][x0-b.x0:x1-b.x0])
						}
						list = append(list, p.codeBlock(v, b, tc, t.params.layers, random))
					}
					bands = append(bands, list)
				}
				blocks[key{c, r, k}] = bands
			}
		}
	}
	type trees struct{ inclusion, zeros *tree }
	made := map[key][]trees{}
	var out []packet
	err := t.order(func(c, r, k, layer int) (bool, error) {
		res := &t.comps[c].res[r]
		at := key{c, r, k}
		if made[at] == nil {
			for i, list := range blocks[at] {
				pb := &res.precincts[k][i]
				var in, zeros []int
				for _, b := range list {
					in, zeros = append(in, b.first), append(zeros, b.zeros)
				}
				made[at] = append(made[at], trees{newTree(pb.nw, pb.nh, in), newTree(pb.nw, pb.nh, zeros)})
			}
			if made[at] == nil {
				made[at] = []trees{}
			}
		}
		var h bitWriter
		var pk packet
		some := false
		for _, list := range blocks[at] {
			for _, b := range list {
				some = some || b.upto[layer] > b.sent
			}
		}
		if !some && (k+layer)%2 == 0 {
			// A packet without data can also say so for each code-block.
			h.bit(0)
		} else {
			h.bit(1)
			for i, list := range blocks[at] {
				for n, b := range list {
					h.block(b, layer, res.precincts[k][i].nw, n, made[at][i].inclusion, made[at][i].zeros, &pk.body)
				}
			}
		}
		pk.header = h.end()
		if p.eph {
			pk.header.u16(markEPH)
		}
		out = append(out, pk)
		res.layers[k]++
		return true, nil
	})
	if err != nil {
		panic(err)
	}
	if int64(len(out)) != t.packets {
		panic("the progression leaves packets out")
	}
	return out
}

// bitWriter writes a packet header (B.10.1).
type bitWriter struct {
	out buffer
	buf int
	n   int
	ff  bool
}

func (w *bitWriter) bit(b int) {
	w.buf = w.buf<<1 | b
	w.n++
	if w.n == 8-btoi(w.ff) {
		w.out.u8(w.buf)
		w.ff = w.buf == 0xFF
		w.buf, w.n = 0, 0
	}
}

func (w *bitWriter) bits(v, n int) {
	for n--; n >= 0; n-- {
		w.bit(v >> n & 1)
	}
}

func (w *bitWriter) end() buffer {
	for w.n > 0 || w.ff {
		w.bit(0)
	}
	return w.out
}

// block writes what a packet says of a code-block, and its data to body.
func (w *bitWriter) block(b *coded, layer, nw, at int, inclusion, zeros *tree, body *buffer) {
	n := b.upto[layer] - b.sent
	if b.sent > 0 {
		w.bit(btoi(n > 0))
	} else {
		inclusion.write(w, at%nw, at/nw, layer+1)
		if n > 0 {
			zeros.write(w, at%nw, at/nw, 1<<20)
		}
	}
	if n == 0 {
		return
	}
	switch { // Table B.4
	case n == 1:
		w.bit(0)
	case n == 2:
		w.bits(2, 2)
	case n <= 5:
		w.bits(3<<2|(n-3), 4)
	case n <= 36:
		w.bits(0xF<<5|(n-6), 9)
	default:
		w.bits(0x1FF<<7|(n-37), 16)
	}
	// What of which codeword segments.
	type share struct{ passes, size int }
	var shares []share
	var data []byte
	b.sent += n
	for i := range b.segments {
		s := &b.segments[i]
		m := min(n, s.passes-s.had)
		if m == 0 {
			continue
		}
		s.had += m
		n -= m
		size := len(s.data) * s.had / s.passes // wherever that is
		shares = append(shares, share{m, size - s.sent})
		data = append(data, s.data[s.sent:size]...)
		s.sent = size
	}
	for {
		fits := true
		for _, s := range shares {
			fits = fits && s.size < 1<<(b.lblock+bits.Len(uint(s.passes))-1)
		}
		if fits {
			break
		}
		w.bit(1)
		b.lblock++
	}
	w.bit(0)
	for _, s := range shares {
		w.bits(s.size, b.lblock+bits.Len(uint(s.passes))-1)
	}
	*body = append(*body, data...)
}

// tree is a tag tree (B.10.2).
type tree struct {
	w, h   []int
	values [][]int
	low    [][]int
	known  [][]bool
}

func newTree(w, h int, values []int) *tree {
	t := &tree{}
	for {
		t.w, t.h, t.values = append(t.w, w), append(t.h, h), append(t.values, values)
		t.low, t.known = append(t.low, make([]int, w*h)), append(t.known, make([]bool, w*h))
		if w*h <= 1 {
			return t
		}
		up := make([]int, (w+1)/2*((h+1)/2))
		for i := range up {
			up[i] = math.MaxInt
		}
		for i, v := range values {
			at := i/w/2*((w+1)/2) + i%w/2
			up[at] = min(up[at], v)
		}
		w, h, values = (w+1)/2, (h+1)/2, up
	}
}

// write says of the value at x, y whether it is below limit, and what it
// is then.
func (t *tree) write(w *bitWriter, x, y, limit int) {
	low := 0
	for l, v := range slices.Backward(t.w) {
		i := y>>l*v + x>>l
		low = max(low, t.low[l][i])
		for low < limit && !t.known[l][i] {
			if t.values[l][i] == low {
				w.bit(1)
				t.known[l][i] = true
			} else {
				w.bit(0)
				low++
			}
		}
		t.low[l][i] = low
	}
}

// coefficients gives, for each component, level and band, the quantised
// coefficients, moved up for the region of interest.
func (p *picture) coefficients(t *tile) [][][][]int {
	values := make([][]float64, len(p.comps))
	for c := range p.comps {
		comp, tc := p.comps[c], &t.comps[c]
		w := ceilDiv(p.x1, comp.dx) - ceilDiv(p.x0, comp.dx)
		x0, y0 := ceilDiv(p.x0, comp.dx), ceilDiv(p.y0, comp.dy)
		for y := tc.y0; y < tc.y1; y++ {
			for x := tc.x0; x < tc.x1; x++ {
				values[c] = append(values[c], float64(p.samples[c][(y-y0)*w+x-x0]-1<<(comp.depth-1)))
			}
		}
	}
	if t.params.transform {
		for i := range values[0] {
			r, g, b := values[0][i], values[1][i], values[2][i]
			if !t.comps[0].style.reversible {
				values[0][i] = 0.299*r + 0.587*g + 0.114*b
				values[1][i] = -0.16875*r - 0.33126*g + 0.5*b
				values[2][i] = 0.5*r - 0.41869*g - 0.08131*b
			} else {
				values[0][i], values[1][i], values[2][i] = math.Floor((r+2*g+b)/4), b-g, r-g
			}
		}
	}
	out := make([][][][]int, len(p.comps))
	for c := range p.comps {
		tc := &t.comps[c]
		out[c] = make([][][]int, len(tc.res))
		v := values[c]
		for r := len(tc.res) - 1; r >= 0; r-- {
			res := &tc.res[r]
			var bands [][]float64
			if r > 0 {
				v, bands = p.analyse(v, res, !tc.style.reversible)
			} else {
				bands = [][]float64{v}
			}
			for i, band := range bands {
				b := &res.bands[i]
				step := math.Ldexp(1+float64(b.mant)/2048, p.comps[c].depth+b.gain-b.exp)
				if tc.style.reversible {
					step = 1
				}
				q := make([]int, len(band))
				for k, x := range band {
					n := int(math.Abs(x) / step)
					if tc.roi > 0 && k%3 == 0 {
						n <<= tc.roi
					}
					if x < 0 {
						n = -n
					}
					q[k] = n
				}
				out[c][r] = append(out[c][r], q)
			}
		}
	}
	return out
}

// analyse does a decomposition (F.4) of a level: it gives the one below
// and the bands HL, LH and HH.
func (p *picture) analyse(v []float64, res *resolution, irreversible bool) (low []float64, bands [][]float64) {
	w, h := res.x1-res.x0, res.y1-res.y0
	for x := range w {
		col := make([]float64, h)
		for y := range h {
			col[y] = v[y*w+x]
		}
		p.filter(col, res.y0, irreversible)
		for y := range h {
			v[y*w+x] = col[y]
		}
	}
	for y := range h {
		p.filter(v[y*w:][:w], res.x0, irreversible)
	}
	bands = make([][]float64, 4)
	for i, x := range v {
		k := (res.x0+i%w)&1 | (res.y0+i/w)&1<<1
		bands[k] = append(bands[k], x)
	}
	return bands[0], bands[1:]
}

// filter is the one-dimensional decomposition of a row that begins at i0.
func (p *picture) filter(v []float64, i0 int, irreversible bool) {
	n := len(v)
	if n == 1 {
		if i0&1 != 0 {
			v[0] *= 2
		}
		return
	}
	at := func(i int) float64 {
		if i < 0 {
			i = -i
		}
		if i >= n {
			i = 2*(n-1) - i
		}
		return v[i]
	}
	lift := func(odd int, f func(x, sum float64) float64) {
		for i := range n {
			if (i+i0)&1 == odd {
				v[i] = f(v[i], at(i-1)+at(i+1))
			}
		}
	}
	if !irreversible {
		lift(1, func(x, sum float64) float64 { return x - math.Floor(sum/2) })
		lift(0, func(x, sum float64) float64 { return x + math.Floor((sum+2)/4) })
		return
	}
	for k, f := range []float64{alpha, beta, gamma, delta} {
		lift(1-k&1, func(x, sum float64) float64 { return x + f*sum })
	}
	for i := range v {
		if (i+i0)&1 == 1 {
			v[i] *= kappa
		} else {
			v[i] /= kappa
		}
	}
}

// codeBlock encodes a code-block of a band, and spreads its passes over
// the layers.
func (p *picture) codeBlock(v [][]int, in *band, tc *tileComp, layers int, random *rand.Rand) *coded {
	planes, style := in.planes+tc.roi, tc.style.style
	h, w := len(v), len(v[0])
	top := 0
	for _, row := range v {
		for _, x := range row {
			top = max(top, bits.Len(uint(max(x, -x))))
		}
	}
	b := &coded{first: layers, zeros: planes - top, lblock: 3, upto: make([]int, layers)}
	if p.filled != nil {
		const passes = 3*maxPlanes - 2
		b.first, b.zeros = 0, planes-maxPlanes
		from := 0
		for i := range passes {
			if i == passes-1 || terminated(i, style) {
				b.segments = append(b.segments, codeword{passes: i + 1 - from, data: p.filled})
				from = i + 1
			}
		}
		for l := range b.upto {
			b.upto[l] = passes * (l + 1) / layers
		}
		return b
	}
	if top == 0 {
		return b
	}
	if top > planes {
		panic("a coefficient of more bits than the band has")
	}
	e := &blockCoder{v: v, w: w, h: h, kind: in.kind, causal: style&styleCausal != 0}
	for range h {
		e.sig, e.seen, e.refined = append(e.sig, make([]bool, w)), append(e.seen, make([]bool, w)), append(e.refined, make([]bool, w))
	}
	e.reset()
	passes := 3*top - 2
	from := 0
	e.start()
	for i := range passes {
		plane := top - 1 - (i+2)/3
		switch (i + 2) % 3 {
		case 0:
			e.raw = style&styleBypass != 0 && i >= 10
			e.significance(plane)
		case 1:
			e.raw = style&styleBypass != 0 && i >= 10
			e.refinement(plane)
		default:
			e.raw = false
			e.cleanup(plane)
			if style&styleSegSym != 0 {
				for _, s := range []int{1, 0, 1, 0} {
					e.code(s, ctxUni)
				}
			}
		}
		if style&styleReset != 0 {
			e.reset()
		}
		// D.4.2 and D.6: where a codeword segment ends.
		end := i == passes-1 || style&styleTermAll != 0 ||
			style&styleBypass != 0 && (i >= 9 && (i+2)%3 == 2 || i >= 10 && (i+2)%3 == 1)
		if end {
			data := e.finish()
			if p.spoil != nil {
				data = p.spoil(data, e.raw)
			}
			b.segments = append(b.segments, codeword{passes: i + 1 - from, data: data})
			from = i + 1
			e.start()
		}
	}
	for l := range b.upto {
		b.upto[l] = passes
		if l < layers-1 {
			b.upto[l] = random.IntN(passes + 1)
			if l > 0 {
				b.upto[l] = max(b.upto[l], b.upto[l-1])
			}
		}
	}
	for l := layers - 1; l >= 0; l-- {
		if b.upto[l] > 0 {
			b.first = l
		}
	}
	return b
}

// blockCoder codes the passes of a code-block (Annex D).
type blockCoder struct {
	v                  [][]int
	w, h, kind         int
	causal             bool
	sig, seen, refined [][]bool
	raw                bool
	bits               bitWriter

	// The arithmetic coder (C.2).
	index [19]uint8
	mps   [19]int
	a, c  uint32
	ct    int
	out   []byte // with a byte before the first
}

func (e *blockCoder) reset() {
	e.index, e.mps = [19]uint8{}, [19]int{}
	e.index[0], e.index[ctxRun], e.index[ctxUni] = 4, 3, 46
}

func (e *blockCoder) start() {
	e.a, e.c, e.ct, e.out = 0x8000, 0, 12, []byte{0}
	e.bits = bitWriter{}
}

func (e *blockCoder) finish() []byte {
	if len(e.bits.out) > 0 || e.bits.n > 0 {
		return e.bits.end()
	}
	// FLUSH.
	t := e.c + e.a
	e.c |= 0xFFFF
	if e.c >= t {
		e.c -= 0x8000
	}
	e.c <<= e.ct
	e.byteOut()
	e.c <<= e.ct
	e.byteOut()
	if e.out[len(e.out)-1] == 0xFF {
		e.out = e.out[:len(e.out)-1]
	}
	return e.out[min(1, len(e.out)):]
}

func (e *blockCoder) byteOut() {
	last := &e.out[len(e.out)-1]
	if *last != 0xFF && e.c >= 0x8000000 {
		*last++
		e.c &= 0x7FFFFFF
		if *last != 0xFF {
			e.out = append(e.out, byte(e.c>>19))
			e.c &= 0x7FFFF
			e.ct = 8
			return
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

// code codes a symbol, ENCODE, or writes it as it is.
func (e *blockCoder) code(bit, cx int) {
	if e.raw {
		e.bits.bit(bit)
		return
	}
	s := mqStates[e.index[cx]]
	q := uint32(s.qe)
	e.a -= q
	if bit == e.mps[cx] {
		if e.a&0x8000 != 0 {
			e.c += q
			return
		}
		if e.a < q {
			e.a = q
		} else {
			e.c += q
		}
		e.index[cx] = s.nmps
	} else {
		if e.a < q {
			e.c += q
		} else {
			e.a = q
		}
		e.mps[cx] ^= int(s.swtch)
		e.index[cx] = s.nlps
	}
	for {
		e.a <<= 1
		e.c <<= 1
		e.ct--
		if e.ct == 0 {
			e.byteOut()
		}
		if e.a&0x8000 != 0 {
			return
		}
	}
}

// is gives 1 for a significant neighbour of a coefficient in row y, and
// its sign.
func (e *blockCoder) is(x, y, dx, dy int) (n, sign int) {
	if e.causal && dy == 1 && y%4 == 3 {
		return 0, 0
	}
	x, y = x+dx, y+dy
	if x < 0 || y < 0 || x >= e.w || y >= e.h || !e.sig[y][x] {
		return 0, 0
	}
	if e.v[y][x] < 0 {
		return 1, -1
	}
	return 1, 1
}

func (e *blockCoder) around(x, y int) (h, v, d int) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			n, _ := e.is(x, y, dx, dy)
			switch {
			case dx == 0 && dy == 0:
			case dy == 0:
				h += n
			case dx == 0:
				v += n
			default:
				d += n
			}
		}
	}
	return h, v, d
}

// zero is the context of Table D.1.
func (e *blockCoder) zero(x, y int) int {
	h, v, d := e.around(x, y)
	if e.kind == 2 {
		hv := min(h+v, 2)
		return [4][3]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 7}, {8, 8, 8}}[min(d, 3)][hv]
	}
	if e.kind == 1 {
		h, v = v, h
	}
	switch {
	case h == 2:
		return 8
	case h == 1:
		if v > 0 {
			return 7
		}
		return 5 + min(d, 1)
	case v > 0:
		return 2 + v
	}
	return min(d, 2)
}

func (e *blockCoder) sign(x, y int) {
	neg := btoi(e.v[y][x] < 0)
	if e.raw {
		e.bits.bit(neg)
	} else {
		sum := func(dx, dy int) int {
			_, a := e.is(x, y, dx, dy)
			_, b := e.is(x, y, -dx, -dy)
			return min(max(a+b, -1), 1)
		}
		h, v := sum(1, 0), sum(0, 1)
		// Table D.3, from h, v = -1, -1.
		cx := [9]int{13, 12, 11, 10, 9, 10, 11, 12, 13}[3*(h+1)+v+1]
		flip := btoi(h < 0 || h == 0 && v < 0)
		e.code(neg^flip, cx)
	}
	e.sig[y][x] = true
}

// each calls f for each coefficient, in the order of the passes.
func (e *blockCoder) each(f func(x, y int)) {
	for s := 0; s < e.h; s += 4 {
		for x := range e.w {
			for y := s; y < min(s+4, e.h); y++ {
				f(x, y)
			}
		}
	}
}

func (e *blockCoder) bit(x, y, plane int) int {
	return max(e.v[y][x], -e.v[y][x]) >> plane & 1
}

func (e *blockCoder) significance(plane int) {
	e.each(func(x, y int) {
		h, v, d := e.around(x, y)
		if e.sig[y][x] || h+v+d == 0 {
			return
		}
		b := e.bit(x, y, plane)
		e.code(b, e.zero(x, y))
		e.seen[y][x] = true
		if b == 1 {
			e.sign(x, y)
		}
	})
}

func (e *blockCoder) refinement(plane int) {
	e.each(func(x, y int) {
		if !e.sig[y][x] || e.seen[y][x] {
			return
		}
		h, v, d := e.around(x, y)
		cx := 14 + min(h+v+d, 1)
		if e.refined[y][x] {
			cx = 16
		}
		e.code(e.bit(x, y, plane), cx)
		e.refined[y][x] = true
	})
}

func (e *blockCoder) cleanup(plane int) {
	for s := 0; s < e.h; s += 4 {
		for x := range e.w {
			y := s
			if s+4 <= e.h {
				run := true
				for y := s; y < s+4; y++ {
					h, v, d := e.around(x, y)
					run = run && !e.sig[y][x] && !e.seen[y][x] && h+v+d == 0
				}
				if run {
					for y < s+4 && e.bit(x, y, plane) == 0 {
						y++
					}
					e.code(btoi(y < s+4), ctxRun)
					if y == s+4 {
						continue
					}
					e.code((y-s)>>1, ctxUni)
					e.code((y-s)&1, ctxUni)
					e.sign(x, y)
					y++
				}
			}
			for ; y < min(s+4, e.h); y++ {
				if e.sig[y][x] || e.seen[y][x] {
					continue
				}
				b := e.bit(x, y, plane)
				e.code(b, e.zero(x, y))
				if b == 1 {
					e.sign(x, y)
				}
			}
		}
	}
	for _, row := range e.seen {
		clear(row)
	}
}

// scene makes samples that have smooth parts, edges, noise and flat
// parts.
func scene(w, h, depth int, seed uint64) []int {
	random := rand.New(rand.NewPCG(seed, 9))
	top := 1<<depth - 1
	out := make([]int, 0, w*h)
	for y := range h {
		for x := range w {
			v := 0.5 + 0.4*math.Sin(float64(x)/9+float64(seed))*math.Cos(float64(y)/7)
			switch {
			case (x/16+y/16)%4 == int(seed%4):
				v = random.Float64()
			case x > w/2 && y > h/2 && (x+y)%11 < 3:
				v = 1
			case x < w/4:
				v = 0.25
			}
			out = append(out, int(math.Round(v*float64(top))))
		}
	}
	return out
}

// simple returns a picture of w by h with n components of depth bits.
func simple(w, h, n, depth int) *picture {
	p := &picture{x1: w, y1: h, levels: 3}
	for range n {
		p.comps = append(p.comps, component{depth: depth, dx: 1, dy: 1})
	}
	p.fill()
	return p
}

// fill makes the samples of the components, as large as each is.
func (p *picture) fill() {
	p.samples = nil
	for i, c := range p.comps {
		w, h := ceilDiv(p.x1, c.dx)-ceilDiv(p.x0, c.dx), ceilDiv(p.y1, c.dy)-ceilDiv(p.y0, c.dy)
		p.samples = append(p.samples, scene(w, h, c.depth, uint64(i)))
	}
}
