// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import "math/bits"

// The decoding of a code-block (Annex D): its coefficients, bit-plane by
// bit-plane, each in up to three passes.
//
// The state of the coefficients is kept in one word for each four of a
// column, the group the passes go through them by. Besides the state of
// its four coefficients, a word has what the passes ask for of their
// neighbours, so that they read one word for a column and most often
// nothing else:
//
//	bits 0 to 17   which are significant: of six rows, from the one
//	               above the four to the one below, the coefficient on the
//	               left, the one of this column and the one on the right
//	bits 18 to 30  by three: the sign of the one above and of the four
//	bits 19 to 28  by three: which of the four are coded in this bit-plane
//	bits 20 to 29  by three: which of the four were refined before
//	bit 31         the sign of the one below
//
// All that is of a row stands three bits higher than the same of the row
// above, so a row is named by its shift: 0, 3, 6 or 9.
const (
	sigBits = 1<<18 - 1 // what is significant, neighbours included
	rowBits = 1 | 1<<3 | 1<<6 | 1<<9

	selfShift    = 4  // a coefficient's own significance
	signShift    = 21 // its sign
	codedShift   = 19
	refinedShift = 20
	belowSign    = 31

	codedBits = rowBits << codedShift
)

// maxPlanes is the most bit-planes of a code-block that are decoded: a
// coefficient is a word of 32 bits that holds its sign and, below its
// last bit, half a step.
const maxPlanes = 30

// maxPast is how many bytes may be read after the end of a codeword
// segment, and maxUnread how many of it may be left when its last pass is
// decoded, before it is taken to be damaged. A coder ends a segment where a
// few bytes more decide its last symbols (D.4), and the decoder reads some
// bytes ahead. In 1.3 million segments of 12,773 pictures of real files it
// read at most 9 past the end and left at most 2; in the conformance
// streams of ITU-T T.803, 13 and 2.
const (
	maxPast   = 16
	maxUnread = 8
)

// The coding styles of a code-block (Table A.19).
const (
	styleBypass = 1 << iota
	styleReset
	styleTermAll
	styleCausal
	stylePredictable
	styleSegSym
)

// zeroCtx gives the context of Table D.1 for the significance of the
// three by three coefficients around one: for the bands LL and LH, for
// HL, and for HH.
var zeroCtx [3][512]uint8

// signCtx gives the context of Table D.3 and, in its high bit, the bit
// the symbol is changed by. It is looked up by the significance (bits 1,
// 3, 5 and 7) and the sign (bits 0, 2, 4 and 6) of the coefficients above,
// on the left, on the right and below.
var signCtx [256]uint8

func init() {
	for i := range 512 {
		h := i>>3&1 + i>>5&1
		v := i>>1&1 + i>>7&1
		d := i&1 + i>>2&1 + i>>6&1 + i>>8&1
		zeroCtx[0][i] = lineCtx(h, v, d)
		zeroCtx[1][i] = lineCtx(v, h, d)
		var c uint8
		switch hv := h + v; {
		case d >= 3:
			c = 8
		case d == 2:
			c = 6 + uint8(min(hv, 1))
		case d == 1:
			c = 3 + uint8(min(hv, 2))
		default:
			c = uint8(min(hv, 2))
		}
		zeroCtx[2][i] = c
	}
	for i := range 256 {
		part := func(k int) int { return i >> (2*k + 1) & 1 * (1 - 2*(i>>(2*k)&1)) }
		v := min(max(part(0)+part(3), -1), 1)
		h := min(max(part(1)+part(2), -1), 1)
		var flip uint8
		if h < 0 || h == 0 && v < 0 {
			h, v, flip = -h, -v, 0x80
		}
		signCtx[i] = ctxSign + uint8(3*h+v) | flip
	}
}

// lineCtx is the context of Table D.1 in the bands that are not HH: h
// and v are the significant neighbours along and across the lines that
// the band holds, d those at the corners.
func lineCtx(h, v, d int) uint8 {
	switch {
	case h == 2:
		return 8
	case h == 1 && v >= 1:
		return 7
	case h == 1 && d >= 1:
		return 6
	case h == 1:
		return 5
	case v == 2:
		return 4
	case v == 1:
		return 3
	}
	return uint8(min(d, 2))
}

// blockDecoder decodes code-blocks, one after another.
type blockDecoder struct {
	mq  mqDecoder
	raw rawReader
	// coef are the coefficients of the block, row after row: the sign in
	// the high bit and, below it, the magnitude as far as it is known and
	// half of its last step, in halves of a step.
	coef []uint32
	// flags are the words of state, with one around on every side.
	flags  []uint32
	stride int // of flags
	w, h   int
	zero   *[512]uint8
	causal bool
	seg    []byte // a codeword segment that packets have in pieces
}

// init makes the state of a block of w by h whose contexts are of kind.
func (b *blockDecoder) init(w, h, kind int, style uint8) {
	b.w, b.h, b.stride = w, h, w+2
	b.zero = &zeroCtx[kind]
	b.causal = style&styleCausal != 0
	n := w * h
	if cap(b.coef) < n {
		b.coef = make([]uint32, n)
	}
	b.coef = b.coef[:n]
	clear(b.coef)
	n = b.stride * ((h+3)/4 + 2)
	if cap(b.flags) < n {
		b.flags = make([]uint32, n)
	}
	b.flags = b.flags[:n]
	clear(b.flags)
	b.mq.resetContexts()
	b.mq.marker, b.mq.past, b.raw = false, 0, rawReader{}
}

// become makes the coefficient at row k of the word i significant, with
// its sign, in its own word and in its neighbours'.
func (b *blockDecoder) become(i int, k uint, neg uint32) {
	fl := b.flags
	fl[i-1] |= 1 << (k + 5)
	fl[i] |= 1<<(k+selfShift) | neg<<(k+signShift)
	fl[i+1] |= 1 << (k + 3)
	if k == 0 && !b.causal {
		up := fl[i-b.stride-1:][:3]
		up[0] |= 1 << 17
		up[1] |= 1<<16 | neg<<belowSign
		up[2] |= 1 << 15
	}
	if k == 9 {
		down := fl[i+b.stride-1:][:3]
		down[0] |= 1 << 2
		down[1] |= 1<<1 | neg<<(signShift-3)
		down[2] |= 1
	}
}

// signOf returns the entry of signCtx for the coefficient at row k of the
// word i, which is f.
func (b *blockDecoder) signOf(f uint32, i int, k uint) uint8 {
	below := k + signShift + 3
	if k == 9 {
		below = belowSign
	}
	return signCtx[uint8(f>>k&0xAA|
		f>>(k+signShift-3)&1|
		b.flags[i-1]>>(k+signShift)&1<<2|
		b.flags[i+1]>>(k+signShift)&1<<4|
		f>>(below&31)&1<<6)]
}

// stripe returns how the rows of the stripe s are gone through: which of
// the four there are, where its words begin and where its coefficients.
func (b *blockDecoder) stripe(s int) (rows uint32, words, coefs int) {
	rows = rowBits
	if left := b.h - 4*s; left < 4 {
		rows &= 1<<(3*left) - 1
	}
	return rows, (s+1)*b.stride + 1, 4 * s * b.w
}

// significance is the significance propagation pass (D.3.1) of the
// bit-plane whose half step is half.
func (b *blockDecoder) significance(half uint32) {
	m := &b.mq
	zero := b.zero
	d := m.d
	w := b.w
	for s := 0; 4*s < b.h; s++ {
		rows, words, coefs := b.stripe(s)
		for x, f := range b.flags[words:][:w] {
			if f&sigBits == 0 {
				continue
			}
			i := words + x
			// The rows with a significant neighbour that are not
			// significant themselves. The coefficient's own bit is in
			// what is gathered, but then it is one of those left out.
			t := f & sigBits
			t |= t>>1 | t>>2
			todo := (t | t>>3 | t>>6) &^ (f >> selfShift) & rows
			for todo != 0 {
				k := uint(bits.TrailingZeros32(todo)) & 15
				todo &= todo - 1
				f |= 1 << (k + codedShift)
				cx := uint32(zero[f>>k&511])
				e := m.cx[cx&31]
				d -= int64(e >> 16)
				bit := uint32(e & 1)
				if d < 0 {
					d, bit = m.slow(d, cx)
				}
				if bit == 0 {
					continue
				}
				sc := b.signOf(f, i, k)
				cx = uint32(sc)
				e = m.cx[cx&31]
				d -= int64(e >> 16)
				bit = uint32(e & 1)
				if d < 0 {
					d, bit = m.slow(d, cx)
				}
				neg := bit ^ uint32(sc>>7)
				b.flags[i] = f
				b.become(i, k, neg)
				f = b.flags[i]
				b.coef[coefs+x+int(k/3)*w] = 3*half | neg<<31
				// The next row has a significant neighbour now.
				todo |= 8 << k &^ (f >> selfShift) & rows
			}
			b.flags[i] = f
		}
	}
	m.d = d
}

// rawSignificance is significance with the bits as they are (D.6).
func (b *blockDecoder) rawSignificance(half uint32) {
	for s := 0; 4*s < b.h; s++ {
		rows, words, coefs := b.stripe(s)
		for x := range b.w {
			i := words + x
			for k := uint(0); k < 12 && rows>>k&1 != 0; k += 3 {
				f := b.flags[i]
				if f>>(k+selfShift)&1 != 0 || f>>k&511 == 0 {
					continue
				}
				b.flags[i] = f | 1<<(k+codedShift)
				if b.raw.bit() != 0 {
					neg := b.raw.bit()
					b.become(i, k, neg)
					b.coef[coefs+x+int(k/3)*b.w] = 3*half | neg<<31
				}
			}
		}
	}
}

// refinement is the magnitude refinement pass (D.3.3).
func (b *blockDecoder) refinement(half uint32) {
	m := &b.mq
	d := m.d
	w := b.w
	for s := 0; 4*s < b.h; s++ {
		rows, words, coefs := b.stripe(s)
		line := b.flags[words:][:w]
		for x, f := range line {
			todo := f >> selfShift &^ (f >> codedShift) & rows
			if todo == 0 {
				continue
			}
			line[x] = f | todo<<refinedShift
			for ; todo != 0; todo &= todo - 1 {
				k := uint(bits.TrailingZeros32(todo)) & 15
				cx := uint32(ctxRefine)
				if f>>(k+refinedShift)&1 != 0 {
					cx = ctxRefine + 2
				} else if f>>k&0x1EF != 0 {
					cx = ctxRefine + 1
				}
				e := m.cx[cx&31]
				d -= int64(e >> 16)
				bit := uint32(e & 1)
				if d < 0 {
					d, bit = m.slow(d, cx)
				}
				// Half of the last step was in: it becomes this bit and
				// half of this step.
				b.coef[coefs+x+int(k/3)*w] += half*2*bit - half
			}
		}
	}
	m.d = d
}

// rawRefinement is refinement with the bits as they are.
func (b *blockDecoder) rawRefinement(half uint32) {
	for s := 0; 4*s < b.h; s++ {
		rows, words, coefs := b.stripe(s)
		for x, f := range b.flags[words:][:b.w] {
			todo := f >> selfShift &^ (f >> codedShift) & rows
			b.flags[words+x] = f | todo<<refinedShift
			for ; todo != 0; todo &= todo - 1 {
				k := bits.TrailingZeros32(todo)
				b.coef[coefs+x+k/3*b.w] += half*2*b.raw.bit() - half
			}
		}
	}
}

// cleanup is the cleanup pass (D.3.4), which ends a bit-plane: what was
// coded in it is forgotten.
func (b *blockDecoder) cleanup(half uint32) {
	m := &b.mq
	zero := b.zero
	d := m.d
	w := b.w
	for s := 0; 4*s < b.h; s++ {
		rows, words, coefs := b.stripe(s)
		for x := range w {
			i := words + x
			f := b.flags[i]
			var k uint
			var todo uint32
			if f&(sigBits|codedBits) == 0 && rows == rowBits {
				// Four coefficients with nothing around them: one symbol
				// says whether they all stay so, two where they do not.
				e := m.cx[ctxRun]
				d -= int64(e >> 16)
				bit := uint32(e & 1)
				if d < 0 {
					d, bit = m.slow(d, ctxRun)
				}
				if bit == 0 {
					continue
				}
				m.d = d
				k = 6 * uint(m.decode(ctxUni))
				k += 3 * uint(m.decode(ctxUni))
				d = m.d
				todo = rows &^ (1<<(k+1) - 1)
			} else {
				todo = rows &^ (f>>selfShift | f>>codedShift)
				if todo == 0 {
					b.flags[i] = f &^ codedBits
					continue
				}
				k = 16
			}
			for {
				if k == 16 {
					// The significance of the next one, if any is left.
					if todo == 0 {
						break
					}
					k = uint(bits.TrailingZeros32(todo)) & 15
					todo &= todo - 1
					cx := uint32(zero[f>>k&511])
					e := m.cx[cx&31]
					d -= int64(e >> 16)
					bit := uint32(e & 1)
					if d < 0 {
						d, bit = m.slow(d, cx)
					}
					if bit == 0 {
						k = 16
						continue
					}
				}
				sc := b.signOf(f, i, k)
				cx := uint32(sc)
				e := m.cx[cx&31]
				d -= int64(e >> 16)
				bit := uint32(e & 1)
				if d < 0 {
					d, bit = m.slow(d, cx)
				}
				neg := bit ^ uint32(sc>>7)
				b.become(i, k, neg)
				f = b.flags[i]
				b.coef[coefs+x+int(k/3)*w] = 3*half | neg<<31
				k = 16
			}
			b.flags[i] = f &^ codedBits
		}
	}
	m.d = d
}

// terminated says that a codeword segment ends with the pass i of a
// code-block, the first being 0 (Tables D.8 and D.9).
func terminated(i int, style uint8) bool {
	return style&styleTermAll != 0 || style&styleBypass != 0 && i >= 9 && (i+2)%3 != 0
}

// decode decodes a code-block of planes bit-planes from its pieces in the
// packets. It returns false when what it finds shows that the data is
// damaged; b.coef then has the passes up to the one where that was seen, or
// all where data was left over. An error is for what ends the decoding.
func (b *blockDecoder) decode(t *tile, first int32, planes int, style uint8) (bool, error) {
	good := true
	pass := 0
	code := t.d.cs.data
	for at := first; at >= 0; {
		// A codeword segment: to the pass that ends one, or to the last.
		p := &t.pieces[at]
		n := int(p.passes)
		data := code[p.off:][:p.n]
		at = p.next
		if at >= 0 && !terminated(pass+n-1, style) {
			size := len(data)
			for i, m := at, n; i >= 0 && !terminated(pass+m-1, style); i = t.pieces[i].next {
				size += int(t.pieces[i].n)
				m += int(t.pieces[i].passes)
			}
			if size > cap(b.seg) {
				size = max(size, 2*cap(b.seg))
				if err := t.d.take(int64(size)); err != nil {
					return false, err
				}
				b.seg = make([]byte, 0, size)
			}
			b.seg = append(b.seg[:0], data...)
			for at >= 0 && !terminated(pass+n-1, style) {
				p = &t.pieces[at]
				n += int(p.passes)
				b.seg = append(b.seg, code[p.off:][:p.n]...)
				at = p.next
			}
			data = b.seg
		}
		raw := style&styleBypass != 0 && pass >= 10 && (pass+2)%3 != 2
		if raw {
			b.raw.start(data)
		} else {
			b.mq.start(data)
		}
		for ; n > 0; n-- {
			half := uint32(1) << (planes - 1 - (pass+2)/3)
			switch kind := (pass + 2) % 3; {
			case kind == 0 && raw:
				b.rawSignificance(half)
			case kind == 0:
				b.significance(half)
			case kind == 1 && raw:
				b.rawRefinement(half)
			case kind == 1:
				b.refinement(half)
			default:
				b.cleanup(half)
				if style&styleSegSym != 0 {
					v := b.mq.decode(ctxUni) << 3
					v |= b.mq.decode(ctxUni) << 2
					v |= b.mq.decode(ctxUni) << 1
					v |= b.mq.decode(ctxUni)
					if v != 0xA {
						return false, nil
					}
				}
			}
			if b.mq.marker || b.mq.past > maxPast || b.raw.marker || b.raw.past > maxPast {
				return false, nil
			}
			if style&styleReset != 0 {
				b.mq.resetContexts()
			}
			pass++
		}
		// What is left was not needed for the passes there are. They stay,
		// and so do those of the segments after it.
		read := b.mq.pos
		if raw {
			read = b.raw.pos
		}
		good = good && len(data)-read <= maxUnread
	}
	return good, nil
}
