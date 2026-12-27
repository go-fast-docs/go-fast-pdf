// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"cmp"
	"fmt"
	"math/bits"
	"slices"
)

// A tile, its components, their resolution levels, the bands and the
// precincts (Annex B), and the order its packets come in.

type tile struct {
	d              *decoder
	x0, y0, x1, y1 int // on the reference grid
	params         params
	comps          []tileComp
	pieces         []piece
	// packets is how many there are, and found how many the data has.
	packets, found int64
	damage         error
}

// tileComp is a component of a tile.
type tileComp struct {
	x0, y0, x1, y1 int
	style          *codingStyle
	quant          *quantisation
	roi            int
	res            []resolution
}

type resolution struct {
	x0, y0, x1, y1 int
	ppx, ppy       uint // exponents of a precinct's sides
	// The precincts, in nw columns and nh rows, the first of which is
	// column px0 and row py0 of those of the whole grid.
	px0, py0, nw, nh int
	bands            []band
	precincts        []*precinct // nil for one without any data
	layers           []uint16    // of each precinct, the layers found
}

type band struct {
	x0, y0, x1, y1 int
	kind           int  // of its contexts: 0 for LL and LH, 1 for HL, 2 for HH
	xcb, ycb       uint // exponents of a code-block's sides
	planes         int  // Mb of Equation E-2
	exp, mant      int
	gain           int // the exponent of its gain (Table E.1)
}

// precinct is what a precinct has of each band of its resolution level.
type precinct [3]precinctBand

// precinctBand is code-blocks: nw columns and nh rows, the first of them
// column cx0 and row cy0 of the band.
type precinctBand struct {
	cx0, cy0, nw, nh int
	blocks           []codeBlock
	inclusion, zeros []tagNode
}

type codeBlock struct {
	first, last int32 // its pieces, -1 for none
	zeros       uint8 // bit-planes that are all zero
	passes      uint8
	lblock      uint8
	included    bool
}

// piece is what a packet has of a codeword segment of a code-block.
type piece struct {
	off, n uint32 // of the codestream
	next   int32
	passes uint8
}

// What the limit counts for a precinct, a code-block with its two nodes
// of the tag trees, and a piece, with what is left behind as the pieces
// grow; for a component of a tile, and one of its resolution levels.
const (
	precinctCost = 448
	blockCost    = 12
	nodeCost     = 4
	pieceCost    = 48
	shareCost    = 24
	compCost     = 512
	levelCost    = 1200
)

// levelWork is the work of making a resolution level of a component of a
// tile, in steps as maxWork has them.
const levelWork = 16

// manySteps is how many things that take next to no time are gone through
// between two looks at Options.Stop.
const manySteps = 1 << 16

// newTile makes the tile with the index i, as the main header and its own
// headers say.
func (d *decoder) newTile(i int, parts []tilePart) (*tile, error) {
	c := d.cs
	p, q := i%c.nx, i/c.nx
	t := &tile{d: d,
		x0: max(c.tx0+p*c.tdx, c.x0), y0: max(c.ty0+q*c.tdy, c.y0),
		x1: int(min(int64(c.tx0)+int64(p+1)*int64(c.tdx), int64(c.x1))),
		y1: int(min(int64(c.ty0)+int64(q+1)*int64(c.tdy), int64(c.y1)))}
	for k, part := range parts {
		for pos := part.header.from; pos < part.header.to; {
			if err := d.tick(); err != nil {
				return nil, err
			}
			mark, seg, next, err := segment(c.data, pos)
			if err != nil {
				return nil, err
			}
			pos = next
			if k > 0 && mark != markPOC {
				continue // only the first has more than POC and PPT
			}
			if err := t.params.read(d, mark, seg, len(c.comps)); err != nil {
				return nil, err
			}
		}
	}
	main := &c.params
	if !t.params.hasCOD {
		t.params.sop, t.params.eph, t.params.order = main.sop, main.eph, main.order
		t.params.layers, t.params.transform = main.layers, main.transform
	}
	if len(t.params.poc) == 0 {
		t.params.poc = main.poc
	}
	if err := d.take(int64(len(c.comps)) * compCost); err != nil {
		return nil, err
	}
	t.comps = make([]tileComp, len(c.comps))
	for i := range t.comps {
		if err := t.newComp(i); err != nil {
			return nil, err
		}
	}
	return t, nil
}

func (t *tile) newComp(i int) error {
	d, main := t.d, &t.d.cs.params
	c, tc := &d.cs.comps[i], &t.comps[i]
	tc.style = cmp.Or(t.params.coc[i], t.params.cod, main.coc[i], main.cod)
	tc.quant = cmp.Or(t.params.qcc[i], t.params.qcd, main.qcc[i], main.qcd)
	if tc.quant == nil {
		return fmt.Errorf("%w: a component without its quantisation", ErrDamaged)
	}
	tc.roi = main.roi[i]
	if s, ok := t.params.roi[i]; ok {
		tc.roi = s
	}
	tc.x0, tc.y0 = ceilDiv(t.x0, c.dx), ceilDiv(t.y0, c.dy)
	tc.x1, tc.y1 = ceilDiv(t.x1, c.dx), ceilDiv(t.y1, c.dy)
	nl := tc.style.levels
	if err := d.work(int64(nl+1) * levelWork); err != nil {
		return err
	}
	if err := d.take(int64(nl+1) * levelCost); err != nil {
		return err
	}
	tc.res = make([]resolution, nl+1)
	bands := make([]band, 3*nl+1)
	for r := range tc.res {
		res := &tc.res[r]
		n := uint(nl - r)
		res.x0, res.y0 = ceilShift(tc.x0, n), ceilShift(tc.y0, n)
		res.x1, res.y1 = ceilShift(tc.x1, n), ceilShift(tc.y1, n)
		res.ppx, res.ppy = uint(tc.style.ppx[r]), uint(tc.style.ppy[r])
		res.px0, res.py0 = res.x0>>res.ppx, res.y0>>res.ppy
		if res.x1 > res.x0 && res.y1 > res.y0 {
			res.nw = ceilShift(res.x1, res.ppx) - res.px0
			res.nh = ceilShift(res.y1, res.ppy) - res.py0
		}
		// The bands, and the sides of their precincts and code-blocks.
		first, count, half := 3*r-2, 3, uint(1)
		if r == 0 {
			first, count, half = 0, 1, 0
		}
		res.bands = bands[first : first+count]
		for k := range res.bands {
			b := &res.bands[k]
			xo, yo, nb := 0, 0, n
			if r > 0 {
				nb = n + 1
				xo, yo = (k+1)&1, (k+1)>>1 // HL, LH, HH
				b.kind = [3]int{1, 0, 2}[k]
				b.gain = xo + yo
			}
			side := func(v, o int) int {
				if o == 1 {
					return int((int64(v) - 1<<(nb-1) + 1<<nb - 1) >> nb)
				}
				return ceilShift(v, nb)
			}
			b.x0, b.y0, b.x1, b.y1 = side(tc.x0, xo), side(tc.y0, yo), side(tc.x1, xo), side(tc.y1, yo)
			b.xcb, b.ycb = min(tc.style.xcb, res.ppx-half), min(tc.style.ycb, res.ppy-half)
			at := first + k
			q := tc.quant
			switch {
			case q.kind == 1:
				b.exp, b.mant = int(q.exp[0])-(nl-int(nb)), int(q.mant[0])
				if b.exp < 0 {
					return errSegment(markQCD)
				}
			case at < q.n:
				b.exp, b.mant = int(q.exp[at]), int(q.mant[at])
			default:
				return fmt.Errorf("%w: a band without its quantisation", ErrDamaged)
			}
			b.planes = q.guard + b.exp - 1
		}
		n64 := int64(res.nw) * int64(res.nh)
		if n64 > d.left/10 {
			return ErrLimit
		}
		if err := d.take(n64 * 10); err != nil {
			return err
		}
		if err := d.work(n64); err != nil {
			return err
		}
		res.precincts = make([]*precinct, n64)
		res.layers = make([]uint16, n64)
		t.packets += n64 * int64(t.params.layers)
	}
	return nil
}

// precinct returns the precinct k of a resolution level, made if it is
// not there.
func (d *decoder) precinct(res *resolution, k int) (*precinct, error) {
	if p := res.precincts[k]; p != nil {
		return p, nil
	}
	if err := d.take(precinctCost); err != nil {
		return nil, err
	}
	p := new(precinct)
	px, py := int64(res.px0+k%res.nw), int64(res.py0+k/res.nw)
	half := uint(btoi(len(res.bands) == 3))
	for i := range res.bands {
		b, pb := &res.bands[i], &p[i]
		pbx, pby := res.ppx-half, res.ppy-half
		x0, x1 := max(px<<pbx, int64(b.x0)), min((px+1)<<pbx, int64(b.x1))
		y0, y1 := max(py<<pby, int64(b.y0)), min((py+1)<<pby, int64(b.y1))
		if x0 >= x1 || y0 >= y1 {
			continue
		}
		pb.cx0, pb.cy0 = int(x0>>b.xcb), int(y0>>b.ycb)
		pb.nw, pb.nh = int((x1-1)>>b.xcb)+1-pb.cx0, int((y1-1)>>b.ycb)+1-pb.cy0
		n := int64(pb.nw) * int64(pb.nh)
		many := 2 * tagNodes(pb.nw, pb.nh)
		if err := d.take(n*blockCost + int64(many)*nodeCost); err != nil {
			return nil, err
		}
		if err := d.work(n); err != nil {
			return nil, err
		}
		pb.blocks = make([]codeBlock, n)
		for i := range pb.blocks {
			if i%manySteps == 0 && d.stopped() {
				return nil, ErrStopped
			}
			pb.blocks[i] = codeBlock{first: -1, last: -1, lblock: 3}
		}
		nodes := make([]tagNode, many)
		pb.inclusion, pb.zeros = nodes[:len(nodes)/2], nodes[len(nodes)/2:]
	}
	res.precincts[k] = p
	return p, nil
}

// A packet is of a component, a resolution level, a precinct and a layer.
// order calls packet for each of the tile, in the order that its data has
// them (B.12), until it returns false.
func (t *tile) order(packet func(c, r, k, layer int) (more bool, err error)) error {
	volumes := t.params.poc
	if len(volumes) == 0 {
		volumes = []progression{{order: t.params.order, layers: t.params.layers, res1: maxLevels + 1, comp1: len(t.comps)}}
	}
	for _, v := range volumes {
		// A volume is counted also where it has no packet, and one that has
		// none is not gone through, for it can say that it is of 65,535
		// layers.
		if err := t.d.work(1 + int64(max(v.comp1-v.comp0, 0))); err != nil {
			return err
		}
		v.layers = min(v.layers, t.params.layers)
		levels := 0
		for i := v.comp0; i < v.comp1; i++ {
			levels = max(levels, len(t.comps[i].res))
		}
		if v.res1 = min(v.res1, levels); v.res0 >= v.res1 || v.comp0 >= v.comp1 {
			continue
		}
		more, err := t.volume(v, packet)
		if err != nil || !more {
			return err
		}
	}
	return nil
}

// volume calls packet for those of a volume, but for the layers that
// were found before.
func (t *tile) volume(v progression, packet func(c, r, k, layer int) (bool, error)) (more bool, err error) {
	// all is the innermost loops of the two orders that begin with the
	// layer and the resolution level.
	all := func(r, layer int) (bool, error) {
		for c := v.comp0; c < v.comp1; c++ {
			if err := t.d.work(1); err != nil {
				return false, err
			}
			if r >= len(t.comps[c].res) {
				continue
			}
			found := t.comps[c].res[r].layers
			for k := range found {
				if k%manySteps == 0 {
					if err := t.d.work(int64(min(len(found)-k, manySteps))); err != nil {
						return false, err
					}
				}
				if int(found[k]) != layer {
					continue
				}
				if more, err := packet(c, r, k, layer); err != nil || !more {
					return false, err
				}
			}
		}
		return true, nil
	}
	switch v.order {
	case 0: // layer, resolution level, component, position
		for l := range v.layers {
			for r := v.res0; r < v.res1; r++ {
				if more, err := all(r, l); err != nil || !more {
					return false, err
				}
			}
		}
	case 1: // resolution level, layer, component, position
		for r := v.res0; r < v.res1; r++ {
			for l := range v.layers {
				if more, err := all(r, l); err != nil || !more {
					return false, err
				}
			}
		}
	case 2: // resolution level, position, component, layer
		for r := v.res0; r < v.res1; r++ {
			if more, err := t.positions(v.comp0, v.comp1, r, r+1, v.layers, packet); err != nil || !more {
				return false, err
			}
		}
	case 3: // position, component, resolution level, layer
		return t.positions(v.comp0, v.comp1, v.res0, v.res1, v.layers, packet)
	case 4: // component, position, resolution level, layer
		for c := v.comp0; c < v.comp1; c++ {
			if more, err := t.positions(c, c+1, v.res0, v.res1, v.layers, packet); err != nil || !more {
				return false, err
			}
		}
	}
	return true, nil
}

// positions goes over the precincts of the components from c0 to c1 and
// their resolution levels from r0 to r1 by where they begin on the
// reference grid: by row, by column, by component, by level. The
// standard tries every place of the grid; here only those are tried
// where a precinct of one of them begins.
func (t *tile) positions(c0, c1, r0, r1, layers int, packet func(c, r, k, layer int) (bool, error)) (bool, error) {
	type level struct {
		c, r         int
		res          *resolution
		stepX, stepY int64 // between precincts, on the grid
		dx, dy       int64 // between samples
		headX, headY bool  // the first begins before the tile
	}
	var all, row []level
	for c := c0; c < c1; c++ {
		if err := t.d.work(1); err != nil {
			return false, err
		}
		tc := &t.comps[c]
		for r := r0; r < min(r1, len(tc.res)); r++ {
			res := &tc.res[r]
			if err := t.d.work(1); err != nil {
				return false, err
			}
			if res.nw == 0 || res.nh == 0 {
				continue
			}
			n := uint(len(tc.res) - 1 - r)
			l := level{c: c, r: r, res: res}
			l.dx, l.dy = int64(t.d.cs.comps[c].dx)<<n, int64(t.d.cs.comps[c].dy)<<n
			l.stepX, l.stepY = l.dx<<res.ppx, l.dy<<res.ppy
			l.headX, l.headY = res.x0&(1<<res.ppx-1) != 0, res.y0&(1<<res.ppy-1) != 0
			all = append(all, l)
		}
	}
	// after is the first multiple of step above v.
	after := func(v, step int64) int64 { return (v/step + 1) * step }
	x0, y0, x1, y1 := int64(t.x0), int64(t.y0), int64(t.x1), int64(t.y1)
	for y := y0; y < y1; {
		next := y1
		row = row[:0]
		for _, l := range all {
			if y%l.stepY == 0 || y == y0 && l.headY {
				row = append(row, l)
			}
			next = min(next, after(y, l.stepY))
		}
		if err := t.d.work(int64(len(all))); err != nil {
			return false, err
		}
		for x := x0; x < x1 && len(row) > 0; {
			nextX := x1
			if err := t.d.work(int64(len(row))); err != nil {
				return false, err
			}
			for i := range row {
				l := &row[i]
				nextX = min(nextX, after(x, l.stepX))
				if x%l.stepX != 0 && (x != x0 || !l.headX) {
					continue
				}
				px := int((x+l.dx-1)/l.dx>>l.res.ppx) - l.res.px0
				py := int((y+l.dy-1)/l.dy>>l.res.ppy) - l.res.py0
				if px < 0 || py < 0 || px >= l.res.nw || py >= l.res.nh {
					continue
				}
				k := py*l.res.nw + px
				for layer := int(l.res.layers[k]); layer < layers; layer++ {
					if more, err := packet(l.c, l.r, k, layer); err != nil || !more {
						return false, err
					}
				}
			}
			x = nextX
		}
		y = next
	}
	return true, nil
}

// tagNode is a node of a tag tree (B.10.2): the value is low, when known
// is set, and not below it otherwise.
type tagNode struct {
	low   uint16
	known bool
}

// tagNodes is how many nodes the tree of a w by h array has.
func tagNodes(w, h int) int {
	n := w * h
	for w > 1 || h > 1 {
		w, h = (w+1)/2, (h+1)/2
		n += w * h
	}
	return n
}

// tagValue reads of a w by h tree as much as says whether the value at
// x, y is below limit, and returns it then.
func tagValue(nodes []tagNode, w, h, x, y, limit int, b *bitReader) (value int, ok bool) {
	var path [32]int32
	n, at := 0, 0
	for {
		path[n] = int32(at + y*w + x)
		n++
		if w == 1 && h == 1 {
			break
		}
		at += w * h
		w, h, x, y = (w+1)/2, (h+1)/2, x/2, y/2
	}
	low := uint16(0)
	for n--; n >= 0; n-- {
		node := &nodes[path[n]]
		node.low = max(node.low, low)
		for !node.known {
			if int(node.low) >= limit || b.over {
				return 0, false
			}
			if b.bit() == 1 {
				node.known = true
			} else {
				node.low++
			}
		}
		low = node.low
	}
	return int(low), int(low) < limit
}

// bitReader reads the bits of a packet header (B.10.1): after a byte
// 0xFF, the first bit of the next is left out.
type bitReader struct {
	data []byte
	pos  int
	buf  uint32
	n    int
	over bool // more was read than there is
}

func (b *bitReader) bit() uint32 {
	if b.n == 0 {
		if b.pos >= len(b.data) {
			b.over = true
			return 0
		}
		b.n = 8
		if b.buf == 0xFF {
			b.n = 7
		}
		b.buf = uint32(b.data[b.pos])
		b.pos++
	}
	b.n--
	return b.buf >> b.n & 1
}

func (b *bitReader) bits(n int) uint32 {
	v := uint32(0)
	for ; n > 0; n-- {
		v = v<<1 | b.bit()
	}
	return v
}

// end passes to the byte after the header.
func (b *bitReader) end() {
	if b.buf == 0xFF {
		if b.pos >= len(b.data) {
			b.over = true
			return
		}
		b.pos++
	}
	b.n, b.buf = 0, 0
}

// passes reads the number of coding passes (Table B.4).
func (b *bitReader) passes() int {
	switch {
	case b.bit() == 0:
		return 1
	case b.bit() == 0:
		return 2
	}
	if v := b.bits(2); v < 3 {
		return 3 + int(v)
	}
	if v := b.bits(5); v < 31 {
		return 6 + int(v)
	}
	return 37 + int(b.bits(7))
}

// share is what a packet has for a code-block: a codeword segment or
// part of one, its body still to come.
type share struct {
	block  *codeBlock
	n      uint32
	passes uint8
}

// readPackets reads the packets of the tile: their headers, and where
// the data of the code-blocks is. What of them cannot be read is said by
// t.damage; an error is for what ends the decoding.
func (t *tile) readPackets(parts []tilePart) error {
	data := t.d.cs.data
	// The packet headers, where they are not with the packets: those of
	// the main header, or of the tile's own.
	var headers *bitReader
	var own []byte
	var ppt []packed
	for _, p := range parts {
		ppt = ppt[:0]
		for pos := p.header.from; pos < p.header.to; {
			if err := t.d.tick(); err != nil {
				return err
			}
			mark, seg, next, err := segment(data, pos)
			if err != nil {
				return err
			}
			pos = next
			if mark == markPPT {
				if ppt, err = add(ppt, mark, seg); err != nil {
					return err
				}
			}
		}
		if p.headers != nil {
			ppt = append(ppt[:0], packed{data: p.headers}) // those of the main header
		}
		var err error
		if own, err = join(t.d, own, ppt); err != nil {
			return err
		}
	}
	if len(own) > 0 || t.d.cs.ppm != nil {
		headers = &bitReader{data: own}
	}
	var shares []share
	body := span{}
	count := 0
	// next makes body the next tile-part with data.
	next := func() bool {
		for body.from >= body.to {
			if len(parts) == 0 {
				return false
			}
			body, parts = parts[0].body, parts[1:]
		}
		return true
	}
	damaged := func(format string, args ...any) (bool, error) {
		t.damage = fmt.Errorf("%w: "+format, append([]any{ErrDamaged}, args...)...)
		return false, nil
	}
	err := t.order(func(c, r, k, layer int) (bool, error) {
		if err := t.d.work(1); err != nil {
			return false, err
		}
		has := next()
		if headers == nil && !has || headers != nil && headers.pos >= len(headers.data) {
			return false, nil
		}
		if body.to-body.from >= 6 && be16(data[body.from:]) == markSOP {
			if n := be16(data[body.from+4:]); n != count&0xFFFF {
				return damaged("packet %d where packet %d is to be", n, count&0xFFFF)
			}
			body.from += 6
		}
		count++
		h := headers
		if h == nil {
			h = &bitReader{data: data[body.from:body.to]}
		}
		res := &t.comps[c].res[r]
		var err error
		shares, err = t.packetHeader(h, &t.comps[c], res, k, layer, shares[:0])
		if err != nil {
			return false, err
		}
		if h.over {
			t.damage = errCut
			return false, nil
		}
		if t.damage != nil {
			return false, nil
		}
		if len(h.data)-h.pos >= 2 && be16(h.data[h.pos:]) == markEPH {
			h.pos += 2
		} else if t.params.eph {
			return damaged("a packet header without its end")
		}
		if headers == nil {
			body.from += h.pos
		}
		for _, s := range shares {
			if int64(s.n) > int64(body.to-body.from) {
				t.damage = errCut
				return false, nil
			}
			if err := t.d.take(pieceCost); err != nil {
				return false, err
			}
			at := int32(len(t.pieces))
			t.pieces = append(t.pieces, piece{off: uint32(body.from), n: s.n, next: -1, passes: s.passes})
			if s.block.last < 0 {
				s.block.first = at
			} else {
				t.pieces[s.block.last].next = at
			}
			s.block.last = at
			body.from += int(s.n)
		}
		res.layers[k]++
		t.found++
		return true, nil
	})
	if t.damage == nil && t.found < t.packets {
		t.damage = errCut // at the end of a packet
	}
	return err
}

// packetHeader reads the header of a packet (B.10) and appends what its
// body has to shares.
func (t *tile) packetHeader(h *bitReader, tc *tileComp, res *resolution, k, layer int, shares []share) ([]share, error) {
	if h.bit() == 0 {
		h.end()
		return shares, nil
	}
	p, err := t.d.precinct(res, k)
	if err != nil {
		return nil, err
	}
	for i := range res.bands {
		pb := &p[i]
		if err := t.d.work(int64(len(pb.blocks))); err != nil {
			return nil, err
		}
		planes := res.bands[i].planes + tc.roi
		for at := range pb.blocks {
			if at%16 == 0 && t.d.stopped() { // the bits of one can be many
				return nil, ErrStopped
			}
			b := &pb.blocks[at]
			x, y := at%pb.nw, at/pb.nw
			if b.included {
				if h.bit() == 0 {
					continue
				}
			} else {
				if _, ok := tagValue(pb.inclusion, pb.nw, pb.nh, x, y, layer+1, h); !ok {
					if h.over {
						return shares, nil
					}
					continue
				}
				zeros, ok := tagValue(pb.zeros, pb.nw, pb.nh, x, y, planes, h)
				if h.over {
					return shares, nil
				}
				if !ok {
					t.damage = fmt.Errorf("%w: a code-block without bit-planes", ErrDamaged)
					return shares, nil
				}
				b.included, b.zeros = true, uint8(zeros)
			}
			n := h.passes()
			if planes-int(b.zeros) > maxPlanes && !h.over {
				return nil, errUnsupported("a code-block of %d bit-planes", planes-int(b.zeros))
			}
			if int(b.passes)+n > 3*(planes-int(b.zeros))-2 {
				if !h.over {
					t.damage = fmt.Errorf("%w: a code-block with too many coding passes", ErrDamaged)
				}
				return shares, nil
			}
			for b.lblock <= 32 && h.bit() == 1 {
				b.lblock++
			}
			for n > 0 {
				// The passes to the end of a codeword segment.
				m := 1
				for m < n && !terminated(int(b.passes)+m-1, tc.style.style) {
					m++
				}
				size := int(b.lblock) + bits.Len(uint(m)) - 1
				if size > 32 {
					t.damage = fmt.Errorf("%w: a length of %d bits", ErrDamaged, size)
					return shares, nil
				}
				if len(shares) == cap(shares) {
					// Counted here: a header can end without having been
					// good for anything.
					more := max(len(shares), 64)
					if err := t.d.take(int64(len(shares)+more) * shareCost); err != nil {
						return nil, err
					}
					shares = slices.Grow(shares, more)
				}
				shares = append(shares, share{b, h.bits(size), uint8(m)})
				b.passes += uint8(m)
				n -= m
			}
			if h.over {
				return shares, nil
			}
		}
	}
	h.end()
	return shares, nil
}
