// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import "sync"

// The Huffman codes of Annex B.

// bitReader reads bits from the high bit of each byte. Past the end of
// the data it reads zeros, and over is set.
type bitReader struct {
	data []byte
	pos  int  // the next byte
	left uint // the bits of the byte before it not yet read
	over bool
}

func (r *bitReader) bit() uint32 {
	if r.left == 0 {
		if r.pos >= len(r.data) {
			r.over = true
			return 0
		}
		r.pos++
		r.left = 8
	}
	r.left--
	return uint32(r.data[r.pos-1]>>r.left) & 1
}

// bits reads n bits, 32 at most.
func (r *bitReader) bits(n uint) uint32 {
	var v uint32
	for ; n > 0; n-- {
		v = v<<1 | r.bit()
	}
	return v
}

// align passes over the bits left of the last byte read.
func (r *bitReader) align() { r.left = 0 }

// bytes takes the next n bytes, after those begun. ok is false when there
// are fewer, and it takes those.
func (r *bitReader) bytes(n int64) (b []byte, ok bool) {
	r.align()
	rest := r.data[r.pos:]
	if n < 0 || n > int64(len(rest)) {
		r.over = true
		r.pos = len(r.data)
		return rest, false
	}
	r.pos += int(n)
	return rest[:n], true
}

// maxCode is the length of the longest code that is read. The standard
// names none for a table of the file's own; those it gives have 9 at the
// most, and its codes of symbols 31.
const maxCode = 32

// prefixCode is a set of codes given by their lengths (B.3). The codes
// of one length follow each other, in the order of what they stand for.
type prefixCode struct {
	first, count, start [maxCode + 1]uint32
	order               []uint32
}

// newPrefixCode makes the codes of the lengths given, 0 for one that is
// not used. It returns nil if there are more of a length than there are
// codes left.
func newPrefixCode(lengths []byte) *prefixCode {
	c := &prefixCode{}
	used := 0
	for _, n := range lengths {
		if n > maxCode {
			return nil
		}
		if n > 0 {
			c.count[n]++
			used++
		}
	}
	code, start := uint64(0), uint32(0)
	for n := 1; n <= maxCode; n++ {
		code = (code + uint64(c.count[n-1])) << 1
		if code+uint64(c.count[n]) > 1<<n {
			return nil
		}
		c.first[n], c.start[n] = uint32(code), start
		start += c.count[n]
	}
	c.order = make([]uint32, used)
	next := c.start
	for i, n := range lengths {
		if n > 0 {
			c.order[next[n]] = uint32(i)
			next[n]++
		}
	}
	return c
}

// read reads a code and returns what it stands for.
func (c *prefixCode) read(r *bitReader) (i int, ok bool) {
	code := uint32(0)
	for n := 1; n <= maxCode && !r.over; n++ {
		code = code<<1 | r.bit()
		if k := code - c.first[n]; code >= c.first[n] && k < c.count[n] {
			return int(c.order[c.start[n]+k]), !r.over
		}
	}
	return 0, false
}

// huffLine is a line of a table: the values from low on that the bits
// after its code count, or down from it, or OOB.
type huffLine struct {
	low      int64
	prefix   byte // the length of its code
	bits     byte
	downward bool
	oob      bool
}

// huffTable is a table of codes for integers (B.2).
type huffTable struct {
	lines []huffLine
	code  *prefixCode
	// hasOOB says whether the table can code OOB.
	hasOOB bool
}

func newHuffTable(lines []huffLine) *huffTable {
	lengths := make([]byte, len(lines))
	for i, l := range lines {
		lengths[i] = l.prefix
	}
	code := newPrefixCode(lengths)
	if code == nil {
		return nil
	}
	t := &huffTable{lines: lines, code: code}
	for _, l := range lines {
		if l.oob && l.prefix > 0 {
			t.hasOOB = true
		}
	}
	return t
}

// read decodes a value (B.4). ok is false for OOB, and for a code that
// is none or data that ended, where r.over is set.
func (t *huffTable) read(r *bitReader) (v int64, ok bool) {
	i, found := t.code.read(r)
	if !found {
		r.over = true
		return 0, false
	}
	l := &t.lines[i]
	if l.oob {
		return 0, false
	}
	v = int64(r.bits(uint(l.bits)))
	if l.downward {
		return l.low - v, !r.over
	}
	return l.low + v, !r.over
}

// readTable reads the table of a code table segment (B.2).
func (b *budget) readTable(data []byte) (*huffTable, error) {
	if len(data) < 9 {
		return nil, damaged("a code table of %d bytes", len(data))
	}
	flags := data[0]
	prefixBits := uint(flags>>1&7) + 1
	rangeBits := uint(flags>>4&7) + 1
	low := int64(int32(be32(data[1:])))
	high := int64(int32(be32(data[5:])))
	r := &bitReader{data: data[9:]}
	var lines []huffLine
	next := low
	for next < high {
		l := huffLine{low: next, prefix: byte(r.bits(prefixBits))}
		n := r.bits(rangeBits)
		if r.over || n > 32 {
			return nil, damaged("a line of a code table")
		}
		l.bits = byte(n)
		next += 1 << n
		lines = append(lines, l)
		// The line in a list that grows, and its code.
		if err := b.take(2*listCost + 8); err != nil {
			return nil, err
		}
	}
	lines = append(lines,
		huffLine{low: low - 1, prefix: byte(r.bits(prefixBits)), bits: 32, downward: true},
		huffLine{low: high, prefix: byte(r.bits(prefixBits)), bits: 32})
	if flags&1 != 0 {
		lines = append(lines, huffLine{prefix: byte(r.bits(prefixBits)), oob: true})
	}
	t := newHuffTable(lines)
	if t == nil || r.over {
		return nil, damaged("the codes of a code table")
	}
	return t, nil
}

// standardTable returns the standard table of B.5 with that number: 1 for
// Table B.1.
func standardTable(n int) *huffTable { return standardTables()[n] }

var standardTables = sync.OnceValue(func() (t [16]*huffTable) {
	const oob = 1 << 30
	// Each line is its lowest value, the length of its code and the bits
	// after it; a line of 32 bits whose value is negative counts down.
	for n, lines := range [16][][3]int{
		1: {{0, 1, 4}, {16, 2, 8}, {272, 3, 16}, {65808, 3, 32}},
		2: {{0, 1, 0}, {1, 2, 0}, {2, 3, 0}, {3, 4, 3}, {11, 5, 6}, {75, 6, 32}, {oob, 6, 0}},
		3: {{-256, 8, 8}, {0, 1, 0}, {1, 2, 0}, {2, 3, 0}, {3, 4, 3}, {11, 5, 6},
			{-257, 8, 32}, {75, 7, 32}, {oob, 6, 0}},
		4: {{1, 1, 0}, {2, 2, 0}, {3, 3, 0}, {4, 4, 3}, {12, 5, 6}, {76, 5, 32}},
		5: {{-255, 7, 8}, {1, 1, 0}, {2, 2, 0}, {3, 3, 0}, {4, 4, 3}, {12, 5, 6},
			{-256, 7, 32}, {76, 6, 32}},
		6: {{-2048, 5, 10}, {-1024, 4, 9}, {-512, 4, 8}, {-256, 4, 7}, {-128, 5, 6}, {-64, 5, 5},
			{-32, 4, 5}, {0, 2, 7}, {128, 3, 7}, {256, 3, 8}, {512, 4, 9}, {1024, 4, 10},
			{-2049, 6, 32}, {2048, 6, 32}},
		7: {{-1024, 4, 9}, {-512, 3, 8}, {-256, 4, 7}, {-128, 5, 6}, {-64, 5, 5}, {-32, 4, 5},
			{0, 4, 5}, {32, 5, 5}, {64, 5, 6}, {128, 4, 7}, {256, 3, 8}, {512, 3, 9}, {1024, 3, 10},
			{-1025, 5, 32}, {2048, 5, 32}},
		8: {{-15, 8, 3}, {-7, 9, 1}, {-5, 8, 1}, {-3, 9, 0}, {-2, 7, 0}, {-1, 4, 0}, {0, 2, 1},
			{2, 5, 0}, {3, 6, 0}, {4, 3, 4}, {20, 6, 1}, {22, 4, 4}, {38, 4, 5}, {70, 5, 6},
			{134, 5, 7}, {262, 6, 7}, {390, 7, 8}, {646, 6, 10}, {-16, 9, 32}, {1670, 9, 32}, {oob, 2, 0}},
		9: {{-31, 8, 4}, {-15, 9, 2}, {-11, 8, 2}, {-7, 9, 1}, {-5, 7, 1}, {-3, 4, 1}, {-1, 3, 1},
			{1, 3, 1}, {3, 5, 1}, {5, 6, 1}, {7, 3, 5}, {39, 6, 2}, {43, 4, 5}, {75, 4, 6},
			{139, 5, 7}, {267, 5, 8}, {523, 6, 8}, {779, 7, 9}, {1291, 6, 11}, {-32, 9, 32},
			{3339, 9, 32}, {oob, 2, 0}},
		10: {{-21, 7, 4}, {-5, 8, 0}, {-4, 7, 0}, {-3, 5, 0}, {-2, 2, 2}, {2, 5, 0}, {3, 6, 0},
			{4, 7, 0}, {5, 8, 0}, {6, 2, 6}, {70, 5, 5}, {102, 6, 5}, {134, 6, 6}, {198, 6, 7},
			{326, 6, 8}, {582, 6, 9}, {1094, 6, 10}, {2118, 7, 11}, {-22, 8, 32}, {4166, 8, 32},
			{oob, 2, 0}},
		11: {{1, 1, 0}, {2, 2, 1}, {4, 4, 0}, {5, 4, 1}, {7, 5, 1}, {9, 5, 2}, {13, 6, 2}, {17, 7, 2},
			{21, 7, 3}, {29, 7, 4}, {45, 7, 5}, {77, 7, 6}, {141, 7, 32}},
		12: {{1, 1, 0}, {2, 2, 0}, {3, 3, 1}, {5, 5, 0}, {6, 5, 1}, {8, 6, 1}, {10, 7, 0}, {11, 7, 1},
			{13, 7, 2}, {17, 7, 3}, {25, 7, 4}, {41, 8, 5}, {73, 8, 32}},
		13: {{1, 1, 0}, {2, 3, 0}, {3, 4, 0}, {4, 5, 0}, {5, 4, 1}, {7, 3, 3}, {15, 6, 1}, {17, 6, 2},
			{21, 6, 3}, {29, 6, 4}, {45, 6, 5}, {77, 7, 6}, {141, 7, 32}},
		14: {{-2, 3, 0}, {-1, 3, 0}, {0, 1, 0}, {1, 3, 0}, {2, 3, 0}},
		15: {{-24, 7, 4}, {-8, 6, 2}, {-4, 5, 1}, {-2, 4, 0}, {-1, 3, 0}, {0, 1, 0}, {1, 3, 0},
			{2, 4, 0}, {3, 5, 1}, {5, 6, 2}, {9, 7, 4}, {-25, 7, 32}, {25, 7, 32}},
	} {
		if n == 0 {
			continue
		}
		table := make([]huffLine, len(lines))
		for i, l := range lines {
			table[i] = huffLine{low: int64(l[0]), prefix: byte(l[1]), bits: byte(l[2]),
				downward: l[2] == 32 && l[0] < 0, oob: l[0] == oob}
		}
		t[n] = newHuffTable(table)
	}
	return t
})
