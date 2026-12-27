// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import "fmt"

// The inverse wavelet transform (Annex F), a row at a time.
//
// A resolution level gives its rows from the top, each made of a row of
// the level below and one of the band HL, or of one of each of the bands
// LH and HH: the two are put together along the row, and the steps of
// the filter are then done between the rows, each as soon as the rows it
// needs are there. So a level holds eight rows and not the whole
// picture, and its bands one row of code-blocks each, which are decoded
// when the first of their rows is asked for.

// sample is what the transforms reckon in: integers for the reversible
// one, 32-bit floating point for the other.
//
// A product is converted to float32 by name before anything is added to
// it: without that, Go may do both in one step on the processors that can,
// and the picture would not be the same on all of them.
type sample interface{ int32 | float32 }

const sampleSize = 4

// The steps of the irreversible filter (Table F.4).
const (
	alpha = -1.586134342059924
	beta  = -0.052980118572961
	gamma = 0.882911075530934
	delta = 0.443506852043971
	kappa = 1.230174104914001
)

// level gives the rows of a resolution level.
type level[T sample] struct {
	low   *level[T] // the level below, nil for the lowest
	bands []bandRows[T]
	// The level's columns and rows.
	x0, y0, x1, y1 int
	// rows are the last eight, by the low bits of their number; those up
	// to at are put together, and the filter has done with those up to
	// at-steps.
	rows  [8][]T
	zero  [8]bool // which of them were nothing but 0 when put together
	at    int
	out   int // the row that is given next
	steps int
	k     kernel[T]
	near  [6][]T // what kernel.all is given
}

// kernel is a transform.
type kernel[T sample] struct {
	steps int
	// join puts a row together of its low and high samples and filters
	// it; odd says that the first sample is a high one.
	join func(row, low, high []T, odd bool)
	// step does the step i of the filter on a row, with the rows above
	// and below it.
	step func(i int, row, above, below []T)
	// all does all the steps that the row r[0] lets be done: the first on
	// the row before it, r[1], the next on the one before that.
	all func(r *[6][]T)
	// low is join for high samples that are all 0, and between is all for
	// rows r[0] and r[2] that are: with the same results (but for the sign
	// of a 0), for less. nil where there is no such way.
	low     func(row, low []T, odd bool)
	between func(r *[6][]T)
	// alone is for a single row that is a high one.
	alone func(row []T)
}

// A picture that holds little detail, as the ink of a scanned page is
// often stored, has nothing in most of its bands: their samples are 0, and
// what is made of them alone is too.
var reversible = kernel[int32]{steps: 2, join: join53, step: step53, all: all53, alone: half53}

// The samples of a single row or column are scaled with the steps of the
// bands (scales).
var irreversible = kernel[float32]{steps: 4, join: join97, step: step97, all: all97, low: low97, between: between97, alone: func([]float32) {}}

// everyBand is a switch for tests: bands with nothing in them are gone through
// as any other.
var everyBand bool

// next returns the next row, which holds until the one after it is asked
// for.
func (l *level[T]) next() ([]T, error) {
	if l.x0 == l.x1 {
		return nil, nil // the component is so narrow that this level has nothing
	}
	v := l.out
	l.out++
	if l.low == nil {
		return l.bands[0].row(v)
	}
	if l.y1-l.y0 == 1 {
		row, err := l.load(v)
		if v&1 != 0 {
			l.k.alone(row)
		}
		return row, err
	}
	for ; l.at < v+l.steps; l.at++ {
		s := l.at + 1
		if s < l.y1 {
			if _, err := l.load(s); err != nil {
				return nil, err
			}
		}
		if s&1 == 0 {
			continue
		}
		// The step i is on the row s-1-i, which are rows of the kind it is
		// for: the first is on even rows, and s is odd.
		if s < l.y1 && s-l.steps-1 >= l.y0 {
			for i := range l.steps + 2 {
				l.near[i] = l.rows[(s-i)&7]
			}
			if l.k.between != nil && l.zero[s&7] && l.zero[(s-2)&7] {
				l.k.between(&l.near)
			} else {
				l.k.all(&l.near)
			}
			continue
		}
		for i := range l.steps {
			t := s - 1 - i
			if t < l.y0 || t >= l.y1 {
				continue
			}
			// Past its ends, the picture is mirrored.
			above, below := t-1, t+1
			if above < l.y0 {
				above = below
			}
			if below >= l.y1 {
				below = above
			}
			l.k.step(i, l.rows[t&7], l.rows[above&7], l.rows[below&7])
		}
	}
	return l.rows[v&7], nil
}

// load puts the row s together.
func (l *level[T]) load(s int) ([]T, error) {
	var low, high []T
	var err error
	of, lowZero := &l.bands[0], false
	if s&1 == 0 {
		low, err = l.low.next()
	} else {
		of = &l.bands[2]
		low, err = l.bands[1].row(s >> 1)
		lowZero = !l.bands[1].some
	}
	if err == nil {
		high, err = of.row(s >> 1)
	}
	if err != nil {
		return nil, err
	}
	row, highZero := l.rows[s&7], !of.some
	l.zero[s&7] = lowZero && highZero && !everyBand
	switch {
	case l.zero[s&7]:
		clear(row)
	case highZero && l.k.low != nil && len(row) >= 9 && !everyBand:
		l.k.low(row, low, l.x0&1 != 0)
	default:
		l.k.join(row, low, high, l.x0&1 != 0)
	}
	return row, nil
}

// bandRows gives the rows of a band: it decodes a row of code-blocks at a
// time.
type bandRows[T sample] struct {
	t     *tile
	tc    *tileComp
	res   *resolution
	b     *band
	at    int     // which of the level's bands it is
	scale float32 // of a coefficient as it is decoded, in halves of a step
	rows  []T
	cy    int // the row of code-blocks that rows has
	has   bool
	some  bool // one of the code-blocks of that row has data
	dirty bool // rows has something in it
}

// row returns the row y of the band.
func (r *bandRows[T]) row(y int) ([]T, error) {
	w := r.b.x1 - r.b.x0
	if w == 0 {
		return nil, nil
	}
	cy := y >> r.b.ycb
	top := max(cy<<r.b.ycb, r.b.y0)
	if !r.has || r.cy != cy {
		r.cy, r.has = cy, true
		if err := r.decode(cy, top); err != nil {
			return nil, err
		}
	}
	return r.rows[(y-top)*w:][:w], nil
}

// decode decodes the row cy of code-blocks, whose first row of
// coefficients is top.
func (r *bandRows[T]) decode(cy, top int) error {
	b, d := r.b, r.t.d
	if r.dirty {
		for rows := r.rows; len(rows) > 0; rows = rows[min(len(rows), manySteps):] {
			if d.stopped() {
				return ErrStopped
			}
			clear(rows[:min(len(rows), manySteps)])
		}
	}
	r.dirty, r.some = false, false
	half := uint(btoi(len(r.res.bands) == 3))
	py := cy>>(r.res.ppy-half-b.ycb) - r.res.py0
	w := b.x1 - b.x0
	planes := b.planes + r.tc.roi
	for _, p := range r.res.precincts[py*r.res.nw:][:r.res.nw] {
		if p == nil || p[r.at].nw == 0 {
			continue
		}
		pb := &p[r.at]
		for i := range pb.nw {
			cb := &pb.blocks[(cy-pb.cy0)*pb.nw+i]
			if cb.first < 0 {
				continue
			}
			r.dirty, r.some = true, true
			if d.stopped() {
				return ErrStopped
			}
			left := max((pb.cx0+i)<<b.xcb, b.x0)
			bw := min((pb.cx0+i+1)<<b.xcb, b.x1) - left
			bh := min((cy+1)<<b.ycb, b.y1) - top
			n := planes - int(cb.zeros)
			d.block.init(bw, bh, b.kind, r.tc.style.style)
			good, err := d.block.decode(r.t, cb.first, n, r.tc.style.style)
			if err != nil {
				return err
			}
			if !good {
				d.damaged(fmt.Errorf("%w: the data of a code-block", ErrDamaged))
			}
			coef := d.block.coef
			if r.tc.roi > 0 {
				unshift(coef, uint(r.tc.roi))
			}
			for y := range bh {
				put(r.rows[y*w+left-b.x0:][:bw], coef[y*bw:], r.scale)
			}
		}
	}
	return nil
}

// put turns coefficients as a blockDecoder has them into samples.
func put[T sample](dst []T, src []uint32, scale float32) {
	src = src[:len(dst)]
	switch dst := any(dst).(type) {
	case []int32:
		src = src[:len(dst)]
		for i, v := range src {
			sign := int32(v) >> 31
			dst[i] = (int32(v&0x7FFFFFFF>>1) ^ sign) - sign
		}
	case []float32:
		src = src[:len(dst)]
		for i, v := range src {
			m := float32(int32(v & 0x7FFFFFFF))
			if int32(v) < 0 {
				m = -m
			}
			dst[i] = m * scale
		}
	}
}

// unshift takes the coefficients of a region of interest, which stand s
// bits higher than the others, back to their place (H.1).
func unshift(coef []uint32, s uint) {
	for i, v := range coef {
		if m := v & 0x7FFFFFFF; m>>(s+1) != 0 {
			// A bit that goes out below says that the coefficient was
			// decoded to its last step: half a step is left in its place.
			coef[i] = v&0x80000000 | m>>s | uint32(btoi(m&(2<<s-1) != 0))
		}
	}
}

// newLevels makes what gives the rows of a component of a tile.
func newLevels[T sample](t *tile, tc *tileComp, depth int, k kernel[T]) (*level[T], error) {
	d := t.d
	var l *level[T]
	scale := tc.scales(depth)
	for r := range tc.res {
		res := &tc.res[r]
		l = &level[T]{low: l, x0: res.x0, y0: res.y0, x1: res.x1, y1: res.y1,
			at: res.y0 - 1, out: res.y0, steps: k.steps, k: k}
		w, h := res.x1-res.x0, res.y1-res.y0
		l.bands = make([]bandRows[T], len(res.bands))
		for i := range res.bands {
			b := &res.bands[i]
			bh := min(b.y1-b.y0, 1<<b.ycb)
			n := int64(b.x1-b.x0) * int64(bh)
			if err := d.take(n * sampleSize); err != nil {
				return nil, err
			}
			l.bands[i] = bandRows[T]{t: t, tc: tc, res: res, b: b, at: i, rows: make([]T, n), scale: scale[3*r-2*btoi(r > 0)+i]}
		}
		if r > 0 {
			n := min(h, 8)
			if err := d.take(int64(w) * int64(n) * sampleSize); err != nil {
				return nil, err
			}
			all := make([]T, w*n)
			for i := range n {
				l.rows[(res.y0+i)&7] = all[i*w:][:w:w]
			}
		}
	}
	return l, nil
}

// scales gives, for each band, what its coefficients are multiplied by
// in the irreversible transform: the step of its quantisation (E-3), of
// which a coefficient holds halves, and the factors K of the first two
// steps of the filter (F-7), which are the same for all the samples of a
// band and go through all the levels above it.
func (tc *tileComp) scales(depth int) []float32 {
	out := make([]float32, 3*len(tc.res)-2)
	// along is the factors of the low and the high samples in a row or a
	// column of n: one sample alone is not filtered, but halved if it is
	// a high one.
	along := func(n int) (low, high float64) {
		if n == 1 {
			return 1, 0.5
		}
		return kappa, 1 / kappa
	}
	f := 1.0
	for r := len(tc.res) - 1; r >= 0; r-- {
		res := &tc.res[r]
		lx, hx := along(res.x1 - res.x0)
		ly, hy := along(res.y1 - res.y0)
		factor := [3]float64{hx * ly, lx * hy, hx * hy}
		if r == 0 {
			factor[0] = 1
		}
		for i := range res.bands {
			b := &res.bands[i]
			step := float64(2048+b.mant) / 4096 // in halves
			for e := depth + b.gain - b.exp; e != 0; {
				if e > 0 {
					step *= 2
					e--
				} else {
					step /= 2
					e++
				}
			}
			out[3*r-2*btoi(r > 0)+i] = float32(step * f * factor[i])
		}
		f *= lx * ly
	}
	return out
}

// join53 puts a row together and does the steps of F-5 and F-6 along it.
func join53(row, low, high []int32, odd bool) {
	if len(row) == 1 {
		if odd {
			row[0] = high[0] >> 1
		} else {
			row[0] = low[0]
		}
		return
	}
	// even is the last even sample that is done, and h the high one after
	// it, which the next even one has to be known for. Past its ends, the
	// row is mirrored.
	var even int32
	h := high[0]
	high = high[1:]
	if odd {
		next := h
		if len(high) > 0 {
			next = high[0]
		}
		even = low[0] - (h+next+2)>>2
		row[0], row[1] = h+even, even
		if len(high) == 0 {
			return
		}
		h, high, row = next, high[1:], row[2:]
	} else {
		even = low[0] - (h+h+2)>>2
		row[0] = even
		row = row[1:]
	}
	low = low[1:]
	m := min(len(low), len(high))
	pairs := row[:2*m]
	lows := low[:m]
	for i, next := range high[:m] {
		e := lows[i] - (h+next+2)>>2
		pairs[2*i] = h + (even+e)>>1
		pairs[2*i+1] = e
		h, even = next, e
	}
	row = row[2*m:]
	if len(low) == m {
		row[0] = h + even
		return
	}
	e := low[m] - (h+h+2)>>2
	row[0], row[1] = h+(even+e)>>1, e
}

// step53 does a step of F-5 and F-6 on a row.
func step53(i int, row, above, below []int32) {
	above, below = above[:len(row)], below[:len(row)]
	if i == 0 {
		for x := range row {
			row[x] -= (above[x] + below[x] + 2) >> 2
		}
		return
	}
	for x := range row {
		row[x] += (above[x] + below[x]) >> 1
	}
}

func all53(r *[6][]int32) {
	r0 := r[0]
	r1, r2, r3 := r[1][:len(r0)], r[2][:len(r0)], r[3][:len(r0)]
	for x, v := range r0 {
		h := r2[x]
		e := r1[x] - (h+v+2)>>2
		r1[x] = e
		r2[x] = h + (r3[x]+e)>>1
	}
}

func half53(row []int32) {
	for x := range row {
		row[x] >>= 1
	}
}

// join97 puts a row together and does the steps 3 to 6 of F-7 along it.
func join97(row, low, high []float32, odd bool) {
	n := len(row)
	if n == 1 {
		if odd {
			low = high
		}
		row[0] = low[0]
		return
	}
	if n < 9 {
		// Put together first, and then a step after another.
		a, b := row, row[1:]
		if odd {
			a, b = b, a
		}
		for i, v := range low {
			a[2*i] = v
		}
		for i, v := range high {
			b[2*i] = v
		}
		for i, f := range [4]float32{delta, gamma, beta, alpha} {
			lift97(row, (btoi(odd)+i)&1, f)
		}
		return
	}
	// All four steps at once: each is done on a sample as soon as the next
	// one has had the step before it. What a sample needs of the ones
	// before is h, the last high sample as it came, a after the first
	// step, b after the second, c after the third, and d, which is done.
	var h, a, b, c, d float32
	if odd {
		// The row begins with a high sample, and is mirrored at it.
		h = high[0]
		a = low[0] - float32(delta*float32(h+high[1]))
		b = h - float32(gamma*float32(a+a))
		h = high[1]
		a1 := low[1] - float32(delta*float32(h+high[2]))
		b1 := h - float32(gamma*float32(a+a1))
		h = high[2]
		c = a - float32(beta*float32(b+b1))
		d = b - float32(alpha*float32(c+c))
		a, b = a1, b1
		row[0], row[1] = d, c
		low, high, row = low[2:], high[3:], row[2:]
	} else {
		h = high[0]
		a = low[0] - float32(delta*float32(h+h))
		a1 := low[1] - float32(delta*float32(h+high[1]))
		b = h - float32(gamma*float32(a+a1))
		h = high[1]
		c = a - float32(beta*float32(b+b))
		a = a1
		row[0] = c
		low, high, row = low[2:], high[2:], row[1:]
	}
	// Now row begins with the high sample that b is, less its last step.
	m := min(len(low), len(high))
	pairs := row[:2*m]
	lows := low[:m]
	for i, next := range high[:m] {
		a1 := lows[i] - float32(delta*float32(h+next))
		b1 := h - float32(gamma*float32(a+a1))
		c1 := a - float32(beta*float32(b+b1))
		pairs[2*i] = b - float32(alpha*float32(c+c1))
		pairs[2*i+1] = c1
		h, a, b, c = next, a1, b1, c1
	}
	row = row[2*m:]
	if len(low) == m {
		// The row ends with the high sample h.
		b1 := h - float32(gamma*float32(a+a))
		c1 := a - float32(beta*float32(b+b1))
		row[0] = b - float32(alpha*float32(c+c1))
		row[1] = c1
		row[2] = b1 - float32(alpha*float32(c1+c1))
		return
	}
	// It ends with one low sample more.
	a1 := low[m] - float32(delta*float32(h+h))
	b1 := h - float32(gamma*float32(a+a1))
	c1 := a - float32(beta*float32(b+b1))
	row[0] = b - float32(alpha*float32(c+c1))
	row[1] = c1
	c2 := a1 - float32(beta*float32(b1+b1))
	row[2] = b1 - float32(alpha*float32(c1+c2))
	row[3] = c2
}

// low97 is join97 for a row of nine samples or more whose high ones are 0:
// its steps, less what they would add of those.
func low97(row, low []float32, odd bool) {
	n := len(row)
	var a, b, c, d float32
	highs := n / 2
	if odd {
		highs = n - n/2
		a = low[0]
		b = -float32(gamma * float32(a+a))
		a1 := low[1]
		b1 := -float32(gamma * float32(a+a1))
		c = a - float32(beta*float32(b+b1))
		d = b - float32(alpha*float32(c+c))
		a, b = a1, b1
		row[0], row[1] = d, c
		low, highs, row = low[2:], highs-3, row[2:]
	} else {
		a = low[0]
		a1 := low[1]
		b = -float32(gamma * float32(a+a1))
		c = a - float32(beta*float32(b+b))
		a = a1
		row[0] = c
		low, highs, row = low[2:], highs-2, row[1:]
	}
	m := min(len(low), highs)
	pairs := row[:2*m]
	for i, a1 := range low[:m] {
		b1 := -float32(gamma * float32(a+a1))
		c1 := a - float32(beta*float32(b+b1))
		pairs[2*i] = b - float32(alpha*float32(c+c1))
		pairs[2*i+1] = c1
		a, b, c = a1, b1, c1
	}
	row = row[2*m:]
	if len(low) == m {
		b1 := -float32(gamma * float32(a+a))
		c1 := a - float32(beta*float32(b+b1))
		row[0] = b - float32(alpha*float32(c+c1))
		row[1] = c1
		row[2] = b1 - float32(alpha*float32(c1+c1))
		return
	}
	a1 := low[m]
	b1 := -float32(gamma * float32(a+a1))
	c1 := a - float32(beta*float32(b+b1))
	row[0] = b - float32(alpha*float32(c+c1))
	row[1] = c1
	c2 := a1 - float32(beta*float32(b1+b1))
	row[2] = b1 - float32(alpha*float32(c1+c2))
	row[3] = c2
}

// lift97 takes f times the sum of both neighbours from every other sample
// of the row, from the first on.
func lift97(row []float32, first int, f float32) {
	last := len(row) - 1
	for i := first; i <= last; i += 2 {
		before, after := i-1, i+1
		if i == 0 {
			before = after
		}
		if i == last {
			after = before
		}
		row[i] -= float32(f * float32(row[before]+row[after]))
	}
}

func step97(i int, row, above, below []float32) {
	above, below = above[:len(row)], below[:len(row)]
	f := [4]float32{delta, gamma, beta, alpha}[i]
	for x := range row {
		row[x] -= float32(f * float32(above[x]+below[x]))
	}
}

func all97(r *[6][]float32) {
	r0 := r[0]
	r1, r2, r3 := r[1][:len(r0)], r[2][:len(r0)], r[3][:len(r0)]
	r4, r5 := r[4][:len(r0)], r[5][:len(r0)]
	for x, v := range r0 {
		a, b, c, d := r1[x], r2[x], r3[x], r4[x]
		a -= float32(delta * float32(b+v))
		b -= float32(gamma * float32(c+a))
		c -= float32(beta * float32(d+b))
		d -= float32(alpha * float32(r5[x]+c))
		r1[x], r2[x], r3[x], r4[x] = a, b, c, d
	}
}

// between97 is all97 where r[0] and r[2] are 0.
func between97(r *[6][]float32) {
	r1 := r[1]
	r2, r3 := r[2][:len(r1)], r[3][:len(r1)]
	r4, r5 := r[4][:len(r1)], r[5][:len(r1)]
	for x, a := range r1 {
		c, d := r3[x], r4[x]
		b := -float32(gamma * float32(c+a))
		c -= float32(beta * float32(d+b))
		d -= float32(alpha * float32(r5[x]+c))
		r2[x], r3[x], r4[x] = b, c, d
	}
}
