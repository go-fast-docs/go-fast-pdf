// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import (
	"errors"
	"fmt"
)

// From the rows of the components to the pixels: the component transforms
// and the level shift (Annex G), and the channels.

// decode decodes the picture, tile by tile.
func (d *decoder) decode() (*Image, error) {
	img := &Image{Info: d.info, stop: d.stop}
	pixels := int64(img.Width) * int64(img.Height)
	size := int64(img.Colours) * int64(1+btoi(img.Depth > 8)) // of a pixel
	if pixels > d.left/size {
		return nil, ErrLimit
	}
	n := pixels * size
	// The pixels are fewer than the limit, so that none of this is past 64
	// bits.
	d.steps = min(pixels, maxWork)*pixelWork + int64(len(d.cs.data))*byteWork + anyWork
	d.steps = min(d.steps, maxWork)
	if err := d.take(n); err != nil {
		return nil, err
	}
	if d.alpha != nil {
		if err := d.take(pixels); err != nil {
			return nil, err
		}
	}
	var err error
	if len(d.cs.packed) > 0 {
		if d.cs.ppm, err = join(d, []byte{}, d.cs.packed); err != nil {
			return nil, err
		}
	}
	parts, damage, err := d.tileParts()
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		if damage == nil {
			damage = errCut
		}
		return nil, damage
	}
	d.damaged(damage)
	img.Samples = make([]byte, n)
	if d.alpha != nil {
		img.Opacity = make([]byte, pixels)
	}
	out, err := d.newWriter(img)
	if err != nil {
		return nil, err
	}
	left := d.left
	for i := range d.cs.nx * d.cs.ny {
		if d.stopped() {
			return nil, ErrStopped
		}
		d.left = left // what the tile before took is let go
		t, err := d.newTile(i, parts[i])
		if err == nil {
			err = t.readPackets(parts[i])
			d.damaged(t.damage)
		}
		if errors.Is(err, ErrDamaged) {
			// Nothing of this tile can be read.
			d.damaged(err)
			d.left = left
			t, err = d.newTile(i, nil)
		}
		if err != nil {
			return nil, err
		}
		if err := t.paint(out); err != nil {
			return nil, err
		}
	}
	return img, nil
}

// source gives the rows of a component of a tile, as samples from 0.
type source struct {
	comp  component
	tc    *tileComp
	whole *level[int32]   // of the reversible transform
	float *level[float32] // of the other
	y     int             // the row that row has
	row   []int32
	half  int32 // what the level shift adds, or a signed sample is moved by
	max   int32
}

// newSource makes the source of the component c, or nil if the tile has
// nothing of it.
func (t *tile) newSource(c int) (*source, error) {
	tc, comp := &t.comps[c], t.d.cs.comps[c]
	if tc.x0 >= tc.x1 || tc.y0 >= tc.y1 {
		return nil, nil
	}
	s := &source{comp: comp, tc: tc, y: tc.y0 - 1, half: 1 << (comp.depth - 1), max: 1<<comp.depth - 1}
	w := tc.x1 - tc.x0
	if err := t.d.take(int64(w) * 4); err != nil {
		return nil, err
	}
	s.row = make([]int32, w)
	var err error
	if tc.style.reversible {
		s.whole, err = newLevels(t, tc, comp.depth, reversible)
	} else {
		s.float, err = newLevels(t, tc, comp.depth, irreversible)
	}
	return s, err
}

// next makes the next row.
func (s *source) next() error {
	s.y++
	if s.whole != nil {
		row, err := s.whole.next()
		if err != nil {
			return err
		}
		out := s.row[:len(row)]
		for i, v := range row {
			out[i] = min(max(v+s.half, 0), s.max)
		}
		return nil
	}
	row, err := s.float.next()
	if err != nil {
		return err
	}
	out := s.row[:len(row)]
	half, top := float32(s.half)+0.5, float32(s.max)
	for i, v := range row {
		out[i] = round(v, half, top)
	}
	return nil
}

// round returns v+half as a whole number from 0 to top; half has in it
// the half that rounds. What Go makes of a number too large for an int32
// is not the same on every system, so nothing outside the range is made
// into one: nor what is no number, as where two infinities meet.
func round(v, half, top float32) int32 {
	v += half
	if !(v > 0) {
		return 0
	}
	if v >= top {
		return int32(top)
	}
	return int32(v)
}

// together makes the next row of the first three components, which one
// transform has made into one another (G.2 and G.3).
func together(s *[3]*source) error {
	for _, c := range s {
		c.y++
	}
	n := len(s[0].row)
	r, g, b := s[0].row[:n], s[1].row[:n], s[2].row[:n]
	half, top := s[0].half, s[0].max
	if s[0].whole != nil {
		var rows [3][]int32
		for i, c := range s {
			var err error
			if rows[i], err = c.whole.next(); err != nil {
				return err
			}
		}
		y, u, v := rows[0][:n], rows[1][:n], rows[2][:n]
		for i := range r {
			green := y[i] - (u[i]+v[i])>>2 + half
			r[i] = min(max(v[i]+green, 0), top)
			g[i] = min(max(green, 0), top)
			b[i] = min(max(u[i]+green, 0), top)
		}
		return nil
	}
	var rows [3][]float32
	for i, c := range s {
		var err error
		if rows[i], err = c.float.next(); err != nil {
			return err
		}
	}
	y, u, v := rows[0][:n], rows[1][:n], rows[2][:n]
	fhalf, ftop := float32(half)+0.5, float32(top)
	for i := range r {
		r[i], g[i], b[i] = rgb(y[i], u[i], v[i], fhalf, ftop)
	}
	return nil
}

// writer puts the samples of the channels into the image.
type writer struct {
	d        *decoder
	img      *Image
	dx, dy   int // of the pixels on the reference grid
	x0, y0   int // the first pixel
	channels []channel
	row      []int32 // for a component of fewer samples than pixels
	// tables gives, for each channel, the sample for each value of its
	// component; nil where it is the value.
	tables [][]uint16
}

// tableEntries is how many entries of a table are a step of work.
const tableEntries = 8

func (d *decoder) newWriter(img *Image) (*writer, error) {
	w := &writer{d: d, img: img, dx: 255, dy: 255, channels: d.wanted()}
	w.tables = make([][]uint16, 0, len(w.channels))
	for i, c := range w.channels {
		if d.stopped() {
			return nil, ErrStopped
		}
		comp := d.cs.comps[c.comp]
		w.dx, w.dy = min(w.dx, comp.dx), min(w.dy, comp.dy)
		depth := img.Depth
		if i == len(d.channels) {
			depth = 8 // the opacity
		}
		var table []uint16
		if c.column >= 0 || c.depth != depth {
			if err := d.work(1 << comp.depth / tableEntries); err != nil {
				return nil, err
			}
			if err := d.take(2 << comp.depth); err != nil {
				return nil, err
			}
			top, full := 1<<c.depth-1, 1<<depth-1
			table = make([]uint16, 1<<comp.depth)
			p := d.file.palette
			for v := range table {
				s := v
				if c.column >= 0 {
					s = int(p.entries[min(v, p.n-1)*len(p.depths)+c.column])
				}
				table[v] = uint16((int64(s)*int64(full) + int64(top/2)) / int64(top))
			}
		}
		w.tables = append(w.tables, table)
	}
	w.x0, w.y0 = ceilDiv(d.cs.x0, w.dx), ceilDiv(d.cs.y0, w.dy)
	if err := d.take(int64(img.Width) * 4); err != nil {
		return nil, err
	}
	w.row = make([]int32, img.Width)
	return w, nil
}

// paint makes the pixels of the tile.
func (t *tile) paint(w *writer) error {
	x0, x1 := ceilDiv(t.x0, w.dx), ceilDiv(t.x1, w.dx)
	y0, y1 := ceilDiv(t.y0, w.dy), ceilDiv(t.y1, w.dy)
	if x0 >= x1 || y0 >= y1 {
		return nil
	}
	// The components that the channels are made of.
	sources := make([]*source, len(t.comps))
	made := make([]bool, len(t.comps))
	use := func(c int) (err error) {
		if !made[c] {
			made[c] = true
			sources[c], err = t.newSource(c)
		}
		return err
	}
	for _, c := range w.channels {
		if err := use(c.comp); err != nil {
			return err
		}
	}
	var three *[3]*source
	if t.params.transform && len(t.comps) >= 3 && (made[0] || made[1] || made[2]) {
		// Looked at before anything is made of them: one that is not asked
		// for can be many times larger.
		alike := true
		for c := 1; c < 3; c++ {
			alike = alike && t.d.cs.comps[c] == t.d.cs.comps[0] &&
				t.comps[c].style.reversible == t.comps[0].style.reversible
		}
		if !alike {
			t.d.damaged(fmt.Errorf("%w: a component transform of components that are not alike", ErrDamaged))
		} else {
			for c := range 3 {
				if err := use(c); err != nil {
					return err
				}
			}
			if sources[0] != nil {
				three = &[3]*source{sources[0], sources[1], sources[2]}
			}
		}
	}
	// The first three channels are those three as they are, of a byte each:
	// put together.
	img := w.img
	pixels := three != nil && len(w.channels) >= 3 && img.Colours == 3 && img.Depth <= 8 && three[0].comp.dx == w.dx && !everyBand
	for i := 0; i < 3 && pixels; i++ {
		pixels = w.channels[i].comp == i && w.tables[i] == nil
	}
	// A tile the file has nothing of is of one colour: its rows are the
	// first one again. But not where a channel is taken from the tiles next
	// to it (put).
	empty := t.found == 0 && !everyBand
	for i := range w.channels {
		empty = empty && sources[w.channels[i].comp] != nil
	}
	for y := y0; y < y1; y++ {
		for i := range w.channels {
			if t.d.stopped() {
				return ErrStopped
			}
			c := w.channels[i].comp
			s := sources[c]
			if s == nil {
				w.put(i, x0, x1, y, nil)
				continue
			}
			// The last row of the component at or above the pixels.
			at := min(max(y*w.dy/s.comp.dy, s.tc.y0), s.tc.y1-1)
			for s.y < at {
				var err error
				if three != nil && c < 3 {
					err = together(three)
				} else {
					err = s.next()
				}
				if err != nil {
					return err
				}
			}
			if !pixels || i > 2 {
				w.put(i, x0, x1, y, s)
			} else if i == 0 {
				out := img.Samples[3*((y-w.y0)*img.Width+x0-w.x0):][:3*(x1-x0)]
				r := three[0].row[:x1-x0]
				g, b := three[1].row[:len(r)], three[2].row[:len(r)]
				for x, v := range r {
					p := out[3*x : 3*x+3 : 3*x+3]
					p[0], p[1], p[2] = byte(v), byte(g[x]), byte(b[x])
				}
			}
		}
		if empty {
			return w.repeat(x0, x1, y0, y1)
		}
	}
	return nil
}

// repeat copies the row y0 of the pixels from x0 to x1 to those under it,
// up to y1.
func (w *writer) repeat(x0, x1, y0, y1 int) error {
	img := w.img
	for _, p := range [2]struct {
		all []byte
		n   int // bytes of a pixel
	}{{img.Samples, img.Colours * (1 + btoi(img.Depth > 8))}, {img.Opacity, 1}} {
		if p.all == nil {
			continue
		}
		from := ((y0-w.y0)*img.Width + x0 - w.x0) * p.n
		row := p.all[from:][:(x1-x0)*p.n]
		for y := y0 + 1; y < y1; y++ {
			if (y-y0)&63 == 0 && w.d.stopped() {
				return ErrStopped
			}
			from += img.Width * p.n
			copy(p.all[from:], row)
		}
	}
	return nil
}

// put writes the samples of the channel i to the pixels from x0 to x1 of
// the row y: those of s, or the nearest ones written before when that is
// nil.
func (w *writer) put(i, x0, x1, y int, s *source) {
	img := w.img
	table := w.tables[i]
	n := img.Colours
	wide := img.Depth > 8
	all := img.Samples
	if i == len(w.d.channels) {
		n, wide, i, all = 1, false, 0, img.Opacity
	}
	size := 1 + btoi(wide)
	at := (y-w.y0)*img.Width + x0 - w.x0
	out := all[(at*n+i)*size:]
	if s == nil {
		// The tile is so small that it has no sample of the component: the
		// one on the left of its pixels is in another tile, or else above.
		from := at - 1
		if x0 == w.x0 {
			from = at - img.Width
		}
		for x := range x1 - x0 {
			if from >= 0 {
				copy(out[x*n*size:][:size], all[(from*n+i)*size:])
			}
		}
		return
	}
	row := s.row
	if s.comp.dx != w.dx {
		row = w.row[:x1-x0]
		for x := range row {
			row[x] = s.row[min(max((x0+x)*w.dx/s.comp.dx, s.tc.x0), s.tc.x1-1)-s.tc.x0]
		}
	}
	switch {
	case table == nil && !wide:
		for x, v := range row {
			out[x*n] = byte(v)
		}
	case !wide:
		for x, v := range row {
			out[x*n] = byte(table[v])
		}
	default:
		for x, v := range row {
			if table != nil {
				v = int32(table[v])
			}
			out[2*x*n], out[2*x*n+1] = byte(v>>8), byte(v)
		}
	}
}

// YCCToRGB makes sRGB of the samples of a picture in sYCC (IEC 61966-2-1,
// Amendment 1), where they are, and does nothing to any other. It ends with
// ErrStopped, and the samples partly made, once the Options.Stop that the
// picture was decoded with holds true.
func (img *Image) YCCToRGB() error {
	if img.Space != SpaceYCC || img.Colours != 3 {
		return nil
	}
	img.Space = SpaceRGB
	row := img.Width * 3 * (1 + btoi(img.Depth > 8))
	for s := img.Samples; len(s) > 0; s = s[row:] {
		if img.stop != nil && img.stop.Load() {
			return ErrStopped
		}
		img.rowToRGB(s[:row])
	}
	return nil
}

func (img *Image) rowToRGB(s []byte) {
	top, half := float32(int(1)<<img.Depth-1), float32(int(1)<<(img.Depth-1))
	if img.Depth <= 8 {
		for ; len(s) >= 3; s = s[3:] {
			r, g, b := rgb(float32(s[0]), float32(s[1])-half, float32(s[2])-half, 0.5, top)
			s[0], s[1], s[2] = byte(r), byte(g), byte(b)
		}
		return
	}
	for ; len(s) >= 6; s = s[6:] {
		r, g, b := rgb(float32(be16(s)), float32(be16(s[2:]))-half, float32(be16(s[4:]))-half, 0.5, top)
		s[0], s[1], s[2], s[3], s[4], s[5] = byte(r>>8), byte(r), byte(g>>8), byte(g), byte(b>>8), byte(b)
	}
}

// rgb makes red, green and blue of a brightness and two differences,
// which the irreversible component transform and sYCC do alike; half is
// for round.
func rgb(y, cb, cr, half, top float32) (r, g, b int32) {
	return round(y+float32(1.402*cr), half, top),
		round(y-float32(0.34413*cb)-float32(0.71414*cr), half, top),
		round(y+float32(1.772*cb), half, top)
}
