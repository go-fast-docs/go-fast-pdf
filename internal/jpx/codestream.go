// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// The codestream: its markers (Annex A).

const (
	markSOC = 0xFF4F
	markCAP = 0xFF50
	markSIZ = 0xFF51
	markCOD = 0xFF52
	markCOC = 0xFF53
	markQCD = 0xFF5C
	markQCC = 0xFF5D
	markRGN = 0xFF5E
	markPOC = 0xFF5F
	markPPM = 0xFF60
	markPPT = 0xFF61
	markSOT = 0xFF90
	markSOP = 0xFF91
	markEPH = 0xFF92
	markSOD = 0xFF93
	markEOC = 0xFFD9
)

// What the limit counts for what the headers say of a component: that it
// is there, its coding style, its quantisation and its region of interest,
// each with its place in a map that grows; and for a change of the
// progression order.
const (
	sizeCost   = 48
	styleCost  = 224
	quantCost  = 448
	roiCost    = 128
	volumeCost = 160
)

// maxPacked is how many PPM or PPT marker segments of a header their index
// can tell apart.
const maxPacked = 256

const (
	// maxSide bounds the reference grid, so that a place on it, and what
	// is reckoned of it, is an int on any system.
	maxSide = 1<<30 - 1
	// maxTiles is how many the index of a tile can tell apart.
	maxTiles = 1<<16 - 1
	// maxComponents is the standard's own bound.
	maxComponents = 1 << 14
	// maxLevels is the most decomposition levels there can be.
	maxLevels = 32
	maxBands  = 3*maxLevels + 1
	// maxVolumes bounds the changes of the progression order of a tile,
	// of which the standard says no number: each is of some layers, levels
	// and components, so thousands make no sense.
	maxVolumes = 1 << 12
)

// component is what the SIZ marker segment says of a component.
type component struct {
	depth  int
	signed bool
	dx, dy int // the distance of its samples on the reference grid
}

// codingStyle is how the code-blocks and the transform of a component
// are, of a COD or a COC marker segment.
type codingStyle struct {
	levels     int
	xcb, ycb   uint // exponents of a code-block's sides
	style      uint8
	reversible bool
	ppx, ppy   [maxLevels + 1]uint8
}

// quantisation is what a QCD or QCC marker segment says.
type quantisation struct {
	kind  uint8 // 0 none, 1 derived, 2 expounded
	guard int
	n     int // steps given
	exp   [maxBands]uint8
	mant  [maxBands]uint16
}

// progression is a volume of packets and their order (B.12.2).
type progression struct {
	order        uint8
	layers       int
	res0, res1   int
	comp0, comp1 int
}

// params are what the headers say of the coding: the main header for the
// whole image, a tile's for the tile.
type params struct {
	hasCOD, sop, eph bool
	order            uint8
	layers           int
	transform        bool // of the first three components into one another
	cod              *codingStyle
	coc              map[int]*codingStyle
	qcd              *quantisation
	qcc              map[int]*quantisation
	roi              map[int]int
	poc              []progression
}

// tilePart is a tile-part: its header, after SOT, up to SOD, its data,
// and the packet headers that the main header has for it.
type tilePart struct {
	header, body span
	headers      []byte
}

// span is a stretch of the codestream.
type span struct{ from, to int }

// partCost is what the limit counts for a tile-part, with what is kept
// of its tile and what a slice that grows leaves.
const partCost = 256

type codestream struct {
	data []byte
	// The image and the tiles on the reference grid.
	x0, y0, x1, y1     int
	tx0, ty0, tdx, tdy int
	nx, ny             int // tiles
	comps              []component
	params             params
	after              int      // where the main header ends
	packed             []packed // the PPM marker segments
	ppm                []byte   // what they hold, the packet headers of the tile-parts; nil for none
}

// packed is a PPM or PPT marker segment: its index and what it holds.
type packed struct {
	z    byte
	data []byte
}

// add adds a PPM or PPT marker segment to those of its header.
func add(list []packed, mark int, seg []byte) ([]packed, error) {
	if len(seg) < 1 || len(list) == maxPacked {
		return nil, errSegment(mark)
	}
	return append(list, packed{seg[0], seg[1:]}), nil
}

// join appends what the marker segments hold to out, in the order of their
// index.
func join(d *decoder, out []byte, list []packed) ([]byte, error) {
	slices.SortStableFunc(list, func(a, b packed) int { return cmp.Compare(a.z, b.z) })
	for _, p := range list {
		if d.stopped() {
			return nil, ErrStopped
		}
		// Twice, for how a slice grows.
		if err := d.take(2 * int64(len(p.data))); err != nil {
			return nil, err
		}
		out = append(out, p.data...)
	}
	return out, nil
}

func be16(b []byte) int { return int(binary.BigEndian.Uint16(b)) }

// ceilDiv is a/b rounded up, for a not below 0.
func ceilDiv(a, b int) int { return int((int64(a) + int64(b) - 1) / int64(b)) }

// ceilShift is a/2^n rounded up; a can be below 0.
func ceilShift(a int, n uint) int { return int((int64(a) + 1<<n - 1) >> n) }

// readMain reads the main header.
func (c *codestream) readMain(d *decoder) error {
	if len(c.data) < 4 || be16(c.data) != markSOC || be16(c.data[2:]) != markSIZ {
		return fmt.Errorf("%w: no codestream", ErrDamaged)
	}
	pos := 2
	for {
		if err := d.tick(); err != nil {
			return err
		}
		mark, seg, next, err := segment(c.data, pos)
		if err != nil {
			return err
		}
		if mark == markSOT {
			break
		}
		pos = next
		switch mark {
		case markSIZ:
			if c.comps != nil {
				return fmt.Errorf("%w: a second image size", ErrDamaged)
			}
			err = c.readSize(d, seg)
		case markPPM:
			c.packed, err = add(c.packed, mark, seg)
		case markSOD, markEOC:
			err = fmt.Errorf("%w: no tile", ErrDamaged)
		default:
			err = c.params.read(d, mark, seg, len(c.comps))
		}
		if err != nil {
			return err
		}
	}
	c.after = pos
	if c.params.cod == nil || c.params.qcd == nil && len(c.params.qcc) < len(c.comps) {
		return fmt.Errorf("%w: a header without its coding style or quantisation", ErrDamaged)
	}
	return nil
}

// segment reads the marker at pos and its segment, without its length.
func segment(d []byte, pos int) (mark int, seg []byte, next int, err error) {
	if len(d)-pos < 2 {
		return 0, nil, 0, fmt.Errorf("%w: a header that ends early", ErrDamaged)
	}
	mark = be16(d[pos:])
	pos += 2
	switch {
	case mark < 0xFF01:
		return 0, nil, 0, fmt.Errorf("%w: %#04x where a marker is to be", ErrDamaged, mark)
	case mark >= 0xFF70 && mark <= 0xFF7F, mark == 0xFF5A, mark == 0xFF5B:
		// Those of Part 2: what they say changes what is decoded.
		return 0, nil, 0, errUnsupported("marker segment %#04x, of Part 2", mark)
	case mark >= 0xFF30 && mark <= 0xFF3F, mark == markSOD, mark == markEOC, mark == markSOC, mark == markEPH:
		return mark, nil, pos, nil // markers alone
	}
	if len(d)-pos < 2 {
		return 0, nil, 0, errSegment(mark)
	}
	n := be16(d[pos:])
	if n < 2 || n > len(d)-pos {
		return 0, nil, 0, errSegment(mark)
	}
	return mark, d[pos+2 : pos+n], pos + n, nil
}

func errSegment(mark int) error {
	return fmt.Errorf("%w: marker segment %#04x", ErrDamaged, mark)
}

func errUnsupported(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrUnsupported}, args...)...)
}

// readSize reads the SIZ marker segment.
func (c *codestream) readSize(d *decoder, seg []byte) error {
	if len(seg) < 36+3 || (len(seg)-36)%3 != 0 {
		return errSegment(markSIZ)
	}
	if be16(seg)&0x8000 != 0 {
		return errUnsupported("capabilities %#04x, of Part 2", be16(seg))
	}
	var v [8]int
	for i := range v {
		n := binary.BigEndian.Uint32(seg[2+4*i:])
		if i >= 4 && i < 6 {
			n = min(n, maxSide) // a tile of any size, as wide as the grid
		}
		if n > maxSide {
			return errUnsupported("an image on a grid of %d", n)
		}
		v[i] = int(n)
	}
	c.x1, c.y1, c.x0, c.y0, c.tdx, c.tdy, c.tx0, c.ty0 = v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7]
	n := be16(seg[34:])
	switch {
	case n != (len(seg)-36)/3 || n > maxComponents,
		c.x0 >= c.x1 || c.y0 >= c.y1 || c.tdx == 0 || c.tdy == 0,
		c.tx0 > c.x0 || c.ty0 > c.y0 || c.tx0+c.tdx <= c.x0 || c.ty0+c.tdy <= c.y0:
		return errSegment(markSIZ)
	}
	c.nx, c.ny = ceilDiv(c.x1-c.tx0, c.tdx), ceilDiv(c.y1-c.ty0, c.tdy)
	if int64(c.nx)*int64(c.ny) > maxTiles {
		return fmt.Errorf("%w: %d by %d tiles", ErrDamaged, c.nx, c.ny)
	}
	if err := d.take(int64(n) * sizeCost); err != nil {
		return err
	}
	c.comps = make([]component, n)
	for i := range c.comps {
		s := seg[36+3*i:]
		c.comps[i] = component{depth: int(s[0]&0x7F) + 1, signed: s[0]&0x80 != 0, dx: int(s[1]), dy: int(s[2])}
		if s[1] == 0 || s[2] == 0 || c.comps[i].depth > 38 {
			return errSegment(markSIZ)
		}
	}
	return nil
}

// read reads a marker segment of a header of an image of n components.
// Those that only inform are passed over. One that is there again takes the
// place of the one before.
func (p *params) read(d *decoder, mark int, seg []byte, n int) error {
	bad := func() error { return errSegment(mark) }
	// index reads the number of a component, of one byte or two.
	index := func() int {
		wide := btoi(n > 256)
		if len(seg) < 1+wide {
			return -1
		}
		i := int(seg[0])
		if wide == 1 {
			i = be16(seg)
		}
		seg = seg[1+wide:]
		return i
	}
	switch mark {
	case markCAP:
		// The only capability there is, of Part 15, is other code-blocks.
		// A code-block's style says so too; the bit of the profile that
		// says whether it can be done without is not always right.
	case markCOD:
		if len(seg) < 10 {
			return bad()
		}
		if seg[0]&^7 != 0 {
			return errUnsupported("coding style %#02x", seg[0])
		}
		style, err := readStyle(seg[5:], seg[0]&1 != 0)
		if err != nil {
			return err
		}
		if p.cod == nil {
			if err := d.take(styleCost); err != nil {
				return err
			}
			p.cod = new(codingStyle)
		}
		p.hasCOD, *p.cod = true, style
		p.sop, p.eph = seg[0]&2 != 0, seg[0]&4 != 0
		p.order, p.layers = seg[1], be16(seg[2:])
		p.transform = seg[4] == 1
		if p.order > 4 || p.layers == 0 {
			return bad()
		}
		if seg[4] > 1 {
			return errUnsupported("component transform %d", seg[4])
		}
	case markCOC:
		i := index()
		if i < 0 || i >= n || len(seg) < 6 {
			return bad()
		}
		style, err := readStyle(seg[1:], seg[0]&1 != 0)
		if err != nil {
			return err
		}
		if p.coc == nil {
			p.coc = map[int]*codingStyle{}
		}
		if p.coc[i] == nil {
			if err := d.take(styleCost); err != nil {
				return err
			}
			p.coc[i] = new(codingStyle)
		}
		*p.coc[i] = style
	case markQCD, markQCC:
		i := 0
		if mark == markQCC {
			i = index()
		}
		if i < 0 || i >= n || len(seg) < 2 {
			return bad()
		}
		q := quantisation{kind: seg[0] & 31, guard: int(seg[0] >> 5)}
		size := 2
		switch q.kind {
		case 0:
			size = 1
		case 1, 2:
		default:
			return errUnsupported("quantisation %d", q.kind)
		}
		seg = seg[1:]
		for ; len(seg) >= size && q.n < maxBands; q.n++ {
			q.exp[q.n] = seg[0] >> 3
			if size == 2 {
				q.mant[q.n] = uint16(be16(seg) & 0x7FF)
			}
			seg = seg[size:]
		}
		if q.n == 0 {
			return bad()
		}
		at := p.qcd
		if mark == markQCC {
			at = p.qcc[i]
		}
		if at == nil {
			if err := d.take(quantCost); err != nil {
				return err
			}
			at = new(quantisation)
			if p.qcc == nil {
				p.qcc = map[int]*quantisation{}
			}
			if mark == markQCC {
				p.qcc[i] = at
			} else {
				p.qcd = at
			}
		}
		*at = q
	case markRGN:
		i := index()
		if i < 0 || i >= n || len(seg) < 2 {
			return bad()
		}
		if seg[0] != 0 {
			return errUnsupported("region of interest of style %d", seg[0])
		}
		if p.roi == nil {
			p.roi = map[int]int{}
		}
		if _, ok := p.roi[i]; !ok {
			if err := d.take(roiCost); err != nil {
				return err
			}
		}
		p.roi[i] = int(seg[1])
	case markPOC:
		wide := 1 + btoi(n > 256)
		for size := 5 + 2*wide; len(seg) >= size; seg = seg[size:] {
			at := func(i int) int {
				if wide == 2 {
					return be16(seg[i:])
				}
				return int(seg[i])
			}
			v := progression{res0: int(seg[0]), comp0: at(1), layers: be16(seg[1+wide:]), res1: int(seg[3+wide]),
				comp1: at(4 + wide), order: seg[4+2*wide]}
			if v.comp1 == 0 {
				v.comp1 = n
			}
			v.comp1 = min(v.comp1, n)
			v.res1 = min(v.res1, maxLevels+1)
			if v.order > 4 {
				return bad()
			}
			if len(p.poc) == maxVolumes {
				return bad()
			}
			if err := d.take(volumeCost); err != nil {
				return err
			}
			p.poc = append(p.poc, v)
		}
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// readStyle reads the parameters of Table A.15.
func readStyle(seg []byte, precincts bool) (c codingStyle, err error) {
	c = codingStyle{levels: int(seg[0]), xcb: uint(seg[1]&15) + 2, ycb: uint(seg[2]&15) + 2, style: seg[3], reversible: seg[4] == 1}
	if c.levels > maxLevels || c.xcb > 10 || c.ycb > 10 || c.xcb+c.ycb > 12 {
		return c, errSegment(markCOD)
	}
	if c.style&^0x3F != 0 {
		return c, errUnsupported("code-blocks of style %#02x", c.style)
	}
	if seg[4] > 1 {
		return c, errUnsupported("wavelet transform %d", seg[4])
	}
	seg = seg[5:]
	if precincts && len(seg) <= c.levels {
		return c, errSegment(markCOD)
	}
	for r := range c.levels + 1 {
		c.ppx[r], c.ppy[r] = 15, 15
		if precincts {
			c.ppx[r], c.ppy[r] = seg[r]&15, seg[r]>>4
			if r > 0 && (c.ppx[r] == 0 || c.ppy[r] == 0) {
				return c, errSegment(markCOD)
			}
		}
	}
	return c, nil
}

// tileParts finds the tile-parts of the tiles that the codestream has,
// in the order of their data. The first error says that it is damaged or
// ends early, what was found being returned with it; the second ends the
// decoding.
//
// Where the length of a tile-part is wrong, it ends where the next one
// begins, or with the data.
func (d *decoder) tileParts() (map[int][]tilePart, error, error) {
	c := d.cs
	parts := map[int][]tilePart{}
	ppm := c.ppm
	var damage error
	total := map[int]int{} // the tile-parts a tile says it has
	pos := c.after
	last := -1  // the tile of the last tile-part, if that was good
	from := pos // where the one after it can begin
	for {
		if err := d.tick(); err != nil {
			return nil, nil, err
		}
		if len(c.data)-pos >= 2 && be16(c.data[pos:]) == markEOC {
			break
		}
		if pos == len(c.data) {
			break // without the marker for its end, all the data can be there
		}
		if err := d.take(partCost); err != nil {
			return nil, nil, err
		}
		h := c.data[pos:]
		if len(h) < 12 || be16(h) != markSOT || be16(h[2:]) != 10 {
			damage = cmp.Or(damage, fmt.Errorf("%w: no tile-part where one is to be", ErrDamaged))
			next, err := d.nextPart(from)
			if err != nil {
				return nil, nil, err
			}
			end := next
			if next < 0 {
				end = len(c.data)
			}
			if last >= 0 {
				parts[last][len(parts[last])-1].body.to = end
			}
			if next < 0 {
				break
			}
			pos, from, last = next, next+2, -1
			continue
		}
		t, size, index := be16(h[4:]), int64(binary.BigEndian.Uint32(h[6:])), int(h[10])
		end := int64(pos) + size
		if size == 0 {
			end = int64(len(c.data))
		}
		last, from = -1, pos+12
		if size != 0 && size < 14 || end > int64(len(c.data)) {
			damage = cmp.Or(damage, errCut)
			next, err := d.nextPart(from)
			if err != nil {
				return nil, nil, err
			}
			if end = int64(next); next < 0 {
				end = int64(len(c.data))
			}
		}
		p := tilePart{header: span{pos + 12, 0}, body: span{0, int(end)}}
		at, err := pos+12, error(nil)
		for mark := 0; mark != markSOD; {
			// Counted, and not only looked at: tile-parts can be said to be
			// within the header of one another.
			if err := d.work(1); err != nil {
				return nil, nil, err
			}
			mark, _, at, err = segment(c.data[:end], at)
			if err != nil {
				break
			}
		}
		// The packet headers that a PPM has for it.
		if len(ppm) >= 4 {
			n := int64(binary.BigEndian.Uint32(ppm))
			ppm = ppm[4:]
			n = min(n, int64(len(ppm)))
			p.headers, ppm = ppm[:n], ppm[n:]
		}
		if errors.Is(err, ErrUnsupported) {
			return nil, nil, err
		} else if err != nil {
			damage = cmp.Or(damage, err)
		} else if t >= c.nx*c.ny || index != len(parts[t]) {
			damage = cmp.Or(damage, fmt.Errorf("%w: tile-part %d of tile %d is out of order", ErrDamaged, index, t))
		} else {
			p.header.to, p.body.from = at-2, at
			parts[t] = append(parts[t], p)
			total[t] = max(total[t], int(h[11]))
			last, from = t, at
		}
		pos = int(end)
	}
	// A tile that has fewer than it says has lost some. One that has more
	// has not, though the number is wrong: there are programs that write it
	// so, of pictures that are whole.
	for t, n := range total {
		if len(parts[t]) < n {
			damage = cmp.Or(damage, errCut)
		}
	}
	if len(parts) < c.nx*c.ny {
		damage = cmp.Or(damage, fmt.Errorf("%w: %d of %d tiles are missing", ErrDamaged, c.nx*c.ny-len(parts), c.nx*c.ny))
	}
	return parts, damage, nil
}

// nextPart finds the next tile-part from pos: its marker, with the length
// of its segment, cannot be in the data of packets. It returns -1 for none.
func (d *decoder) nextPart(pos int) (int, error) {
	const step = 1 << 20
	for data := d.cs.data; pos < len(data); pos += step {
		if d.stopped() {
			return 0, ErrStopped
		}
		if i := bytes.Index(data[pos:min(pos+step+3, len(data))], []byte{0xFF, markSOT & 0xFF, 0, 10}); i >= 0 {
			return pos + i, nil
		}
	}
	return -1, nil
}
