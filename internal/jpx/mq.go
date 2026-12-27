// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jpx

import "math/bits"

// The arithmetic decoder of Annex C, and the reader of the raw bits of
// the selective bypass (D.6).
//
// The standard compares the code register with the probability of the
// less probable symbol, and then the interval with 0x8000, for every
// symbol. Both registers lose that same probability when the more
// probable symbol is decoded, so one number says whether either test
// would end otherwise: the smaller of the two distances. The loops over
// the coefficients keep that number, d, in a register of their own: while
// it stays at or above 0 after the probability is taken from it, the
// symbol is the more probable one and nothing else changes. Everything
// else is done in slow.

const (
	// mqFrac is how many bits the registers hold below the 16 of the
	// standard: bytes are read ahead into them.
	mqFrac = 24
	mqHalf = 0x8000 << mqFrac
)

// The contexts: those of Table D.1 from 0, of Table D.3 from 9, of Table
// D.4 from 14.
const (
	ctxSign   = 9
	ctxRefine = 14
	ctxRun    = 17
	ctxUni    = 18
)

type mqDecoder struct {
	// cx is the state of each context: its probability Qe, as the
	// registers are scaled, above the low 16 bits; its index in Table C.2,
	// twice, in those; and its more probable symbol in the lowest. It has
	// room for 32, so that an index of 5 bits needs no check.
	cx [32]uint64
	// The interval and the code register, less d.
	a, c, d int64
	// low is where the lowest bit of the last byte read stands in c.
	low  int
	data []byte
	pos  int
	ff   bool // the last byte read was 0xFF
	// marker is set when the data has a marker inside, which no coder
	// writes: the data is damaged. past is how many bytes were read after
	// its end.
	marker bool
	past   int
}

// mqStates is Table C.2: Qe, the next index after the more and the less
// probable symbol, and whether the sense of the symbols is switched.
var mqStates = [47]struct {
	qe         uint16
	nmps, nlps uint8
	swtch      uint8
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

// mqNext holds, for each state as cx has it in its low bits, the state
// after the more and after the less probable symbol.
var mqNext [128][2]uint64

// mqState returns the state of a context with the index i and the more
// probable symbol mps.
func mqState(i, mps uint8) uint64 {
	return uint64(mqStates[i].qe)<<(mqFrac+16) | uint64(i)<<1 | uint64(mps)
}

func init() {
	for i, s := range mqStates {
		for mps := range uint8(2) {
			mqNext[i<<1|int(mps)] = [2]uint64{mqState(s.nmps, mps), mqState(s.nlps, mps^s.swtch)}
		}
	}
}

// resetContexts puts the contexts into their first states (Table D.7).
func (m *mqDecoder) resetContexts() {
	for i := range m.cx {
		m.cx[i] = mqState(0, 0)
	}
	m.cx[0] = mqState(4, 0)
	m.cx[ctxRun] = mqState(3, 0)
	m.cx[ctxUni] = mqState(46, 0)
}

// start begins a codeword segment (INITDEC).
func (m *mqDecoder) start(data []byte) {
	m.data, m.pos, m.ff, m.past = data, 0, false, 0
	m.low = mqFrac + 15
	m.c = 0
	m.fill()
	m.settle(mqHalf, m.c)
}

// settle keeps a and c, and the smaller of what they can lose before a
// symbol needs more than that loss.
func (m *mqDecoder) settle(a, c int64) {
	m.d = min(a-mqHalf, c)
	m.a, m.c = a-m.d, c-m.d
}

// fill reads bytes into c while there is room for one (BYTEIN). The byte
// after 0xFF has 7 bits, and adds its eighth to the bit before them: the
// carry. A byte above 0x8F there is a marker, and what comes after the
// data reads as one: ones, without end.
func (m *mqDecoder) fill() {
	for m.low >= 8 {
		switch {
		case !m.ff && m.pos < len(m.data):
			b := m.data[m.pos]
			m.pos++
			m.ff = b == 0xFF
			m.low -= 8
			m.c += int64(b) << m.low
		case m.ff && m.pos < len(m.data) && m.data[m.pos] <= 0x8F:
			m.low -= 7
			m.c += int64(m.data[m.pos]) << m.low
			m.pos++
			m.ff = false
		default:
			if m.ff && m.pos < len(m.data) {
				m.marker = true
			}
			m.past++
			m.ff = true
			m.low -= 8
			m.c += 0xFF << m.low
		}
	}
}

// slow ends the decoding of a symbol of the context cx after d, with the
// probability taken from it, went below 0 (DECODE, with MPS_EXCHANGE,
// LPS_EXCHANGE and RENORMD). It returns the new d and the symbol.
func (m *mqDecoder) slow(d int64, cx uint32) (int64, uint32) {
	e := m.cx[cx&31]
	q := int64(e >> 16)
	a, c := m.a+d, m.c+d
	next := &mqNext[e&127]
	bit := uint32(e & 1)
	if c < 0 {
		// The lower part of the interval, which is the less probable
		// symbol's unless the upper has become the smaller one.
		c += q
		if a < q {
			m.cx[cx&31] = next[0]
		} else {
			m.cx[cx&31] = next[1]
			bit ^= 1
		}
		a = q
	} else if a < q {
		m.cx[cx&31] = next[1]
		bit ^= 1
	} else {
		m.cx[cx&31] = next[0]
	}
	n := bits.LeadingZeros64(uint64(a)) - (64 - 16 - mqFrac)
	a <<= n
	m.c = c << n
	m.low += n
	if m.low > mqFrac {
		m.fill()
	}
	c = m.c
	d = min(a-mqHalf, c)
	m.a, m.c = a-d, c-d
	return d, bit
}

// decode decodes a symbol of the context cx (DECODE).
func (m *mqDecoder) decode(cx uint32) uint32 {
	e := m.cx[cx&31]
	m.d -= int64(e >> 16)
	if m.d >= 0 {
		return uint32(e & 1)
	}
	var bit uint32
	m.d, bit = m.slow(m.d, cx)
	return bit
}

// rawReader reads the bits of a raw codeword segment. The first bit after
// a byte 0xFF is left out; after the data come ones. marker and past are as
// those of mqDecoder.
type rawReader struct {
	data   []byte
	pos    int
	buf    uint32
	n      int
	marker bool
	past   int
}

func (r *rawReader) start(data []byte) { *r = rawReader{data: data} }

func (r *rawReader) bit() uint32 {
	if r.n == 0 {
		r.n = 8
		ff := r.buf == 0xFF
		if ff {
			r.n = 7
		}
		r.buf = 0xFF
		if r.pos < len(r.data) {
			r.buf = uint32(r.data[r.pos])
			r.pos++
			r.marker = r.marker || ff && r.buf > 0x8F
		} else {
			r.past++
		}
	}
	r.n--
	return r.buf >> r.n & 1
}
