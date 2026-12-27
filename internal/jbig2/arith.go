// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import "math/bits"

// The adaptive binary arithmetic decoder of Annex E, in the software
// conventions of Annex G, and the decoders of integers of Annex A that
// are built on it.

// A context is one byte: the index of its probability estimate in Table
// E.1 times 2, plus the value that is the more probable (MPS). All are 0
// at the start.

// estimate is what a context leads to.
type estimate struct {
	qe uint64 // Qe, at the place of the interval register
	// The context after the more and after the less probable value.
	mps, lps byte
}

// registerShift is where the 16 bits of the registers A and Chigh of the
// standard are in those of the decoder: at the top, so that the bits of
// Clow below them can be more than the one byte of the standard.
const registerShift = 48

// estimates is Table E.1, for each context. It is as long as what 7 bits
// count, so that an index needs no check.
var estimates = func() (t [128]estimate) {
	rows := [...]struct {
		qe         uint16
		nmps, nlps byte
		swap       byte
	}{
		{0x5601, 1, 1, 1}, {0x3401, 2, 6, 0}, {0x1801, 3, 9, 0}, {0x0AC1, 4, 12, 0},
		{0x0521, 5, 29, 0}, {0x0221, 38, 33, 0}, {0x5601, 7, 6, 1}, {0x5401, 8, 14, 0},
		{0x4801, 9, 14, 0}, {0x3801, 10, 14, 0}, {0x3001, 11, 17, 0}, {0x2401, 12, 18, 0},
		{0x1C01, 13, 20, 0}, {0x1601, 29, 21, 0}, {0x5601, 15, 14, 1}, {0x5401, 16, 14, 0},
		{0x5101, 17, 15, 0}, {0x4801, 18, 16, 0}, {0x3801, 19, 17, 0}, {0x3401, 20, 18, 0},
		{0x3001, 21, 19, 0}, {0x2801, 22, 19, 0}, {0x2401, 23, 20, 0}, {0x2201, 24, 21, 0},
		{0x1C01, 25, 22, 0}, {0x1801, 26, 23, 0}, {0x1601, 27, 24, 0}, {0x1401, 28, 25, 0},
		{0x1201, 29, 26, 0}, {0x1101, 30, 27, 0}, {0x0AC1, 31, 28, 0}, {0x09C1, 32, 29, 0},
		{0x08A1, 33, 30, 0}, {0x0521, 34, 31, 0}, {0x0441, 35, 32, 0}, {0x02A1, 36, 33, 0},
		{0x0221, 37, 34, 0}, {0x0141, 38, 35, 0}, {0x0111, 39, 36, 0}, {0x0085, 40, 37, 0},
		{0x0049, 41, 38, 0}, {0x0025, 42, 39, 0}, {0x0015, 43, 40, 0}, {0x0009, 44, 41, 0},
		{0x0005, 45, 42, 0}, {0x0001, 45, 43, 0}, {0x5601, 46, 46, 0},
	}
	for i, r := range rows {
		for mps := range byte(2) {
			t[2*i+int(mps)] = estimate{
				qe:  uint64(r.qe) << registerShift,
				mps: r.nmps<<1 | mps,
				lps: r.nlps<<1 | mps ^ r.swap,
			}
		}
	}
	return t
}()

// qes is the qe of estimates alone, which is all that most bits need. It
// is as long as a byte counts.
var qes = func() (t [256]uint64) {
	for i, e := range estimates {
		t[i] = e.qe
	}
	return t
}()

// arith decodes the bits of arithmetically coded data.
type arith struct {
	data []byte
	pos  int
	// a is the interval and c the place of the code in it, with the 16
	// bits of the standard's registers at the top; more is how many bits
	// of data c holds below those.
	a, c uint64
	more int
	// ff says that the last byte read was 0xFF, after which a byte holds
	// 7 bits, or is the code of a marker, which ends the data.
	ff bool
	// past counts the bits put in c after the data ended. They are 1, as
	// the standard says, which is 0 in the conventions of Annex G.
	past int64
	// whole says that the data ended with its marker.
	whole bool
	// paid is how many of the bits read are paid for (decoder.codes).
	paid int64
	// steps counts the bits of integers and of numbers of symbols that were
	// decoded and are not paid for. One that its context foretells takes
	// hardly any codes, and time all the same.
	steps int64
}

// codeCost is what a bit of arithmetic codes costs to decode beside the
// pixels it says, in pixels: noise, a bit for each, takes seven times as
// long as a page of text.
const codeCost = 6

// codes is the work of what was read since it was last asked: the bits of
// codes, those after the end of the data too, and those of integers and of
// numbers of symbols, a pixel for each.
func (d *arith) codes() int64 {
	if d == nil {
		return 0
	}
	n := 8*int64(d.pos) + d.past - d.paid
	d.paid += n
	n = codeCost*n + d.steps
	d.steps = 0
	return n
}

func newArith(data []byte) *arith {
	// The first byte starts one bit below the top of the register.
	d := &arith{data: data, a: 0x8000 << registerShift, more: -15}
	d.fill()
	return d
}

// fill puts data in c, from where what it holds ends.
func (d *arith) fill() {
	for d.more <= registerShift-8 {
		if d.pos >= len(d.data) || d.ff && d.data[d.pos] > 0x8F {
			// A coder writes no such code but at the end, where little but
			// the second byte of the marker can be left. That byte is there:
			// 0xFF alone is where data was cut.
			d.whole = d.ff && d.pos < len(d.data) && len(d.data)-d.pos <= markerRoom
			d.past += 8
			d.more += 8
			continue
		}
		b := d.data[d.pos]
		d.pos++
		if d.ff {
			// 7 bits and, above them, one that is added to those before.
			d.more += 7
			d.c += uint64(0x7F-int64(b)) << (registerShift - d.more)
		} else {
			d.more += 8
			d.c += uint64(0xFF-b) << (registerShift - d.more)
		}
		d.ff = b == 0xFF
	}
}

// markerRoom is how many bytes there can be after the first one of the
// marker that ends the data.
const markerRoom = 8

// overrun is how many bits after the end of the data are decoded from
// where it ends with the first byte of a marker: an encoder that left out
// the second one needs no more, for at its end the interval is decided by
// 16 bits.
const overrun = 16

// beyond says that bits after an end that no marker says are among those
// that the next ones are decoded from. What they are is a guess then: an
// encoder leaves out those that are as they would be read, any number of
// them, but writes the marker after (E.2.10).
func (d *arith) beyond() bool { return !d.whole && d.past > int64(d.more) }

// short says that the data was cut short, so that nothing decoded since
// beyond is so is in the file.
func (d *arith) short() bool {
	return d.beyond() && (!d.ff || d.past-int64(d.more) > overrun)
}

// farPast is how many bits after the marker are more than an encoder leaves
// out. It can leave out the pairs of 0x7F and 0xFF at the end (E.2.10). Of
// the 30,012 pieces of data in the scans tested one has 46 bytes of them
// there, 345 bits: this leaves room for nearly three times as many. The
// standard sets no bound, so data made for it can be whole and have more;
// but damaged data nearly always goes on so.
const farPast = 1024

// far says that more bits than that were decoded.
func (d *arith) far() bool { return d.whole && d.past-int64(d.more) > farPast }

// left is how many bytes of the data were not read. The bits that are
// decoded at the end come from bytes read before, and what an encoder
// writes after them is the marker: more than that says that the bits were
// not those that were coded.
func (d *arith) left() int { return len(d.data) - d.pos }

// bit decodes one bit in the context at cx.
func (d *arith) bit(cx *byte) uint64 {
	s := *cx
	e := &estimates[s&127]
	d.a -= e.qe
	if d.c < d.a && d.a>>63 != 0 {
		return uint64(s & 1)
	}
	return d.exchange(cx, e)
}

// exchange is the rest of bit, for the cases in which the interval is
// scaled again: e.qe is already taken from a.
func (d *arith) exchange(cx *byte, e *estimate) uint64 {
	v := uint64(*cx & 1)
	less := d.a < e.qe // the two parts of the interval are exchanged
	if d.c >= d.a {
		d.c -= d.a
		d.a = e.qe
		less = !less
	}
	if less {
		v ^= 1
		*cx = e.lps
	} else {
		*cx = e.mps
	}
	n := bits.LeadingZeros64(d.a)
	d.a <<= n & 63
	d.c <<= n & 63
	if d.more -= n; d.more < 0 {
		d.fill()
	}
	return v
}

// intContext is the contexts of one of the decoders of integers.
type intContext [512]byte

// integer decodes an integer (A.2). ok is false for the value that
// stands outside the integers, OOB.
func (d *arith) integer(cx *intContext) (v int64, ok bool) {
	prev := 1
	next := func(n int) (v int64) {
		d.steps += int64(n)
		for ; n > 0; n-- {
			b := int(d.bit(&cx[prev&511]))
			if prev < 256 {
				prev = prev<<1 | b
			} else {
				prev = (prev<<1|b)&511 | 256
			}
			v = v<<1 | int64(b)
		}
		return v
	}
	negative := next(1) == 1
	switch {
	case next(1) == 0:
		v = next(2)
	case next(1) == 0:
		v = next(4) + 4
	case next(1) == 0:
		v = next(6) + 20
	case next(1) == 0:
		v = next(8) + 84
	case next(1) == 0:
		v = next(12) + 340
	default:
		v = next(32) + 4436
	}
	if negative {
		return -v, v != 0
	}
	return v, true
}

// id decodes the number of a symbol, of n bits (A.3). cx has 1<<n
// contexts.
func (d *arith) id(cx []byte, n uint) int {
	d.steps += int64(n)
	prev := 1
	for range n {
		prev = prev<<1 | int(d.bit(&cx[prev]))
	}
	return prev - 1<<n
}

// intContexts are those of the decoders of integers that a text region
// and a symbol dictionary use, named as in A.1.
type intContexts struct {
	iaai, iadh, iads, iadt, iadw, iaex, iafs, iait intContext
	iardh, iardw, iardx, iardy, iari               intContext
	iaid                                           []byte
}

// intsCost is the bytes of intContexts.
const intsCost = 13*512 + 64
