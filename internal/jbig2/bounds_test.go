// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// Work without pixels, and how long a decoding goes on after it is given
// up. Each loop whose count comes from the data has a stream here that
// makes it long.

// clock is a Params.Stop that measures the longest time between two looks
// at it, and gives up after a while.
type clock struct {
	start, last time.Time
	longest     time.Duration
	most        time.Duration // 0 to go on to the end
}

func (c *clock) Err() error {
	now := time.Now()
	c.longest = max(c.longest, now.Sub(c.last))
	c.last = now
	if c.most > 0 && now.Sub(c.start) > c.most {
		return errStopped
	}
	return nil
}

// promptly is how soon a decoding is to end once it is given up, on a
// machine that decodes the picture of pace in usualPace. A slower one has
// as much more time.
const (
	promptly  = 50 * time.Millisecond
	usualPace = 20 * time.Millisecond
)

// pace is how long this machine takes, now, for a picture of noise of 4
// million pixels.
func pace(t *testing.T) time.Duration {
	t.Helper()
	const side = 2048
	s := page(side, side)
	s.segment(1, segGeneric, append(append(append(regionBytes(side, side, 0, 0, opOr), 0), pointBytes(templates[0].at)...), noise(64)...))
	start := time.Now()
	if _, err := Decode(s.b, Params{Width: side, Height: side, MaxBytes: 64 << 20}); !errors.Is(err, ErrDamaged) {
		t.Fatal(err)
	}
	return time.Since(start)
}

// checkPrompt decodes b until it ends or for most, and fails if it goes on
// for longer than promptly at any time without asking whether it is given
// up. What else the machine does is not the fault of the decoder: of some
// tries the best counts, each against the pace of its time.
func checkPrompt(t *testing.T, b bomb, limit int64, most time.Duration) {
	t.Helper()
	best, what := 1e9, "" // of what there is time for
	for try := 0; try < 8 && best > 1; try++ {
		now := time.Now()
		c := &clock{start: now, last: now, most: most}
		res, err := Decode(b.data, Params{Width: b.w, Height: b.h, MaxBytes: limit, Stop: c})
		_ = c.Err()
		all := time.Since(now)
		bound := promptly
		if c.longest > bound {
			bound = max(bound, promptly*pace(t)/usualPace)
		}
		if part := c.longest.Seconds() / bound.Seconds(); part < best {
			best, what = part, fmt.Sprintf("%6.1f ms without asking, of %v; %v in all, used %d KiB: %.80v", c.longest.Seconds()*1000, bound, all.Round(time.Millisecond), res.Used>>10, err)
		}
	}
	t.Logf("%-44s %7d bytes: %s", b.what, len(b.data), what)
	if best > 1 {
		t.Errorf("%s: %s", b.what, what)
	}
}

// emptySymbols is a dictionary of n symbols without pixels.
func emptySymbols(n int) []byte {
	e := newMQ()
	var dh, dw, ex intContext
	e.integer(&dh, 0, false)
	for range n {
		e.integer(&dw, 0, false)
	}
	e.integer(&dw, 0, true)
	e.integer(&ex, 0, false)
	e.integer(&ex, int64(n), false)
	data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
	data = binary.BigEndian.AppendUint32(data, uint32(n))
	data = binary.BigEndian.AppendUint32(data, uint32(n))
	return append(data, e.flush()...)
}

// hostile are streams in which a count of the file makes a loop long that
// goes over no pixels, or over more of them than the data is long. side is
// that of the pages that have one.
func hostile(side int) []bomb {
	u32 := binary.BigEndian.AppendUint32
	end := []byte{0xFF, 0xAC}
	var out []bomb
	add := func(what string, w, h int, make func(s *stream)) {
		s := page(w, h)
		make(s)
		out = append(out, bomb{what, s.b, w, h})
	}
	// Height classes of Huffman codes, the first as high as can be.
	for _, per := range []int{0, 1, 2} {
		add(fmt.Sprintf("high classes of %d symbols without width", per), 8, 8, func(s *stream) {
			w := &bitWriter{}
			for i := range 4000 {
				dh := int64(0)
				if i == 0 {
					dh = MaxSide
				}
				w.value(standardTable(5), dh, false)
				for range per {
					w.value(standardTable(2), 0, false)
				}
				w.value(standardTable(2), 0, true)
				w.value(standardTable(1), 0, false)
				w.n = 0
			}
			data := u32(u32([]byte{0, 1 | 1<<2}, 1<<20), 1<<20)
			s.segment(1, segSymbols, append(data, w.out...))
		})
	}
	add("high symbols of one pixel in a class", 8, 8, func(s *stream) {
		w := &bitWriter{}
		w.value(standardTable(5), MaxSide, false)
		for i := range 64 {
			w.value(standardTable(2), int64(1-min(i, 1)), false)
		}
		w.value(standardTable(2), 0, true)
		w.value(standardTable(1), 4, false)
		w.n = 0
		w.bytes(make([]byte, 4))
		data := u32(u32([]byte{0, 1 | 1<<2}, 64), 64)
		s.segment(1, segSymbols, append(data, w.out...))
	})
	for _, wide := range []int64{0, 1} {
		add(fmt.Sprintf("high symbols %d pixels wide", wide), 8, 8, func(s *stream) {
			e := newMQ()
			var dh, dw intContext
			e.integer(&dh, MaxSide, false)
			e.integer(&dw, wide, false)
			for range 1 << 12 {
				e.integer(&dw, 0, false)
			}
			data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
			s.segment(1, segSymbols, append(u32(u32(data, 1<<20), 1<<20), e.flush()...))
		})
		add(fmt.Sprintf("high refined symbols %d pixels wide", wide), 8, 8, func(s *stream) {
			s.segment(1, segSymbols, emptySymbols(1))
			c := newCoder(false, 13)
			p := &refinement{template: 1, ref: blank(0, 0)}
			b := blank(int(wide), MaxSide)
			c.mq.integer(&c.ints.iadh, MaxSide, false)
			c.mq.integer(&c.ints.iadw, wide, false)
			for range 8 {
				c.mq.integer(&c.ints.iaai, 1, false)
				c.mq.id(c.ints.iaid, 13, 0)
				c.mq.integer(&c.ints.iardx, 0, false)
				c.mq.integer(&c.ints.iardy, 0, false)
				if wide > 0 {
					c.mq.refine(c.refine, b, p)
				}
				c.mq.integer(&c.ints.iadw, 0, false)
			}
			data := append([]byte{1 << 4, 2}, pointBytes(templates[0].at)...)
			s.segment(2, segSymbols, append(u32(u32(data, 1<<13-1), 1<<13-1), c.mq.flush()...), 1)
		})
	}
	add("classes without symbols", 8, 8, func(s *stream) {
		e := newMQ()
		var dh, dw intContext
		for range 1 << 16 {
			e.integer(&dh, 0, false)
			e.integer(&dw, 0, true)
		}
		data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
		s.segment(1, segSymbols, append(u32(u32(data, 1), 1), e.flush()...))
	})
	add("runs of no exported symbol", 8, 8, func(s *stream) {
		e := newMQ()
		var dh, dw, ex intContext
		e.integer(&dh, 0, false)
		e.integer(&dw, 0, false)
		e.integer(&dw, 0, true)
		for range 1 << 16 {
			e.integer(&ex, 0, false)
		}
		data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
		s.segment(1, segSymbols, append(u32(u32(data, 1), 1), e.flush()...))
	})
	// References.
	for _, kind := range []int{segSymbols, segText, 63} {
		add(fmt.Sprintf("a long list of symbols for segments of type %d", kind), 8, 8, func(s *stream) {
			s.segment(1, segSymbols, emptySymbols(40000))
			s.segment(2, segSymbols, emptySymbols(1))
			for range 5000 {
				s.segment(3, kind, nil, 1, 2)
			}
		})
	}
	add("dictionaries that begin with a long list", 8, 8, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(40000))
		data := append(append([]byte{0, 0}, pointBytes(templates[0].at)...), make([]byte, 8)...)
		for range 5000 {
			s.segment(2, segSymbols, data, 1)
		}
	})
	add("references to one table", 8, 8, func(s *stream) {
		s.segment(1, segTable, tableSegment(customTable))
		refs := make([]uint32, 1<<20)
		for i := range refs {
			refs[i] = 1
		}
		s.segment(2, segText, nil, refs...)
	})
	add("references to empty dictionaries", 8, 8, func(s *stream) {
		refs := make([]uint32, 1<<19)
		for i := range uint32(200) {
			s.segment(i+1, segSymbols, emptySymbols(0))
		}
		for i := range refs {
			refs[i] = uint32(i*7919)%200 + 1
		}
		for range 4 {
			s.segment(0, segText, nil, refs...)
		}
	})
	add("a table of many lines for many segments", 8, 8, func(s *stream) {
		// Prefixes of 1 bit and ranges of 1 bit, all 0, but for OOB.
		const lines = 1 << 18
		body := make([]byte, lines/4+1)
		body[lines/4] = 0x20
		s.segment(1, segTable, append(u32(u32([]byte{1}, 0), lines), body...))
		txt := append(regionBytes(1, 1, 0, 0, opOr), 0, 1, 0, 3<<2, 0, 0, 0, 0)
		for range 20000 {
			s.segment(2, segText, txt, 1)
		}
	})
	add("a table of as many lines as there can be", 8, 8, func(s *stream) {
		s.segment(1, segTable, append(u32(u32([]byte{0}, 0), 1<<31-1), make([]byte, 1<<19)...))
	})
	add("codes for many symbols", 8, 8, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(1<<17))
		// The lengths of the runs: 11 to 138 zeros has a code of 1 bit.
		w := &bitWriter{}
		for i := range 35 {
			w.bits(uint64(i/34), 4)
		}
		for range 1<<17/11 + 1 {
			w.bits(0, 8)
		}
		txt := append(regionBytes(1, 1, 0, 0, opOr), 0, 1, 0, 0, 0, 0, 0, 1)
		for i := range uint32(500) {
			s.segment(i+2, segText, append(bytes.Clone(txt), w.out...), 1)
		}
	})
	// Rows without pixels, or with one.
	for _, wide := range []int{0, 1} {
		add(fmt.Sprintf("regions of high rows %d pixels wide", wide), 8, 8, func(s *stream) {
			at := pointBytes(templates[0].at)
			for i := range uint32(200) {
				s.segment(3*i+1, segGenericKept, append(append(append(regionBytes(wide, MaxSide, 0, 0, opOr), 8), at...), end...))
				s.segment(3*i+2, segRefineKept, append(append(regionBytes(wide, MaxSide, 0, 0, opOr), 3), end...), 3*i+1)
				s.segment(3*i+3, segGenericKept, append(append(regionBytes(wide, MaxSide, 0, 0, opOr), 1), bytes.Repeat([]byte{0xFF}, 1<<10)...))
			}
		})
	}
	// Fax rows with as many changes as there can be: of no pixels, and of
	// one.
	add("fax rows of runs of no pixels", side, side, func(s *stream) {
		w := &bitWriter{}
		for range side {
			for range side {
				w.code("001001101010000110111")
				if len(w.out) > 1<<21 {
					break
				}
			}
			w.code("1")
		}
		s.segment(1, segGeneric, append(append(regionBytes(side, side, 0, 0, opOr), 1), w.out...))
	})
	// The longest that nothing is asked. With a higher limit than that of
	// TestAsksToStop a row can be twice as wide.
	add("a wide fax row of runs of no pixels", 8, 8, func(s *stream) {
		w := &bitWriter{}
		for range MaxSide / 2 {
			w.code("001001101010000110111")
		}
		w.code("1")
		s.segment(1, segGenericKept, append(append(regionBytes(MaxSide/2, 1, 0, 0, opOr), 1), w.out...))
	})
	for _, wide := range []int{1, 2, 8, 64} {
		add(fmt.Sprintf("fax rows %d pixels wide that change at each", wide), 8, 8, func(s *stream) {
			b := blank(wide, 1<<19/wide)
			for y := range b.h {
				for x := range b.w {
					b.set(x, y, (x+y)&1)
				}
			}
			data := append(append(regionBytes(b.w, b.h, 0, 0, opOr), 1), fax(b, false)...)
			for i := range uint32(4) {
				s.segment(i+1, segGenericKept, data)
			}
		})
	}
	// Halftones.
	grid := func(w, h uint32, flags byte, at, step uint32, data []byte) []byte {
		b := append(regionBytes(64, 64, 0, 0, opOr), flags)
		b = u32(u32(u32(u32(b, w), h), at), at)
		return append(append(b, byte(step>>8), byte(step), 0, 0), data...)
	}
	for _, size := range [][2]uint32{{1 << 15, 1 << 10}, {1, 1 << 20}, {1 << 20, 1}, {0, 1 << 20}, {1 << 20, 0}} {
		for _, flags := range []byte{8, 0, 1} {
			add(fmt.Sprintf("a grid of %d by %d outside, flags %d", size[0], size[1], flags), 64, 64, func(s *stream) {
				s.segment(1, segPatterns, patternSegment([]*bitmap{blank(8, 8), blank(8, 8)}, 0, false))
				for i := range uint32(200) {
					s.segment(i+2, segHalftone, grid(size[0], size[1], flags, 1<<30, 1, append(bytes.Repeat([]byte{0xFF}, 64), end...)), 1)
				}
			})
		}
	}
	add("a grid outside without its data", 64, 64, func(s *stream) {
		s.segment(1, segPatterns, patternSegment([]*bitmap{blank(8, 8), blank(8, 8)}, 0, false))
		for i := range uint32(20) {
			s.segment(i+2, segHalftone, grid(1<<15, 1<<10, 8, 1<<30, 1, nil), 1)
		}
	})
	add("a large grid outside", 64, 64, func(s *stream) {
		s.segment(1, segPatterns, patternSegment([]*bitmap{blank(8, 8), blank(8, 8)}, 0, false))
		s.segment(2, segHalftone, grid(1<<14, 1<<14, 8, 1<<30, 1, nil), 1)
	})
	add("a wide row of fax data with many changes", 8, 8, func(s *stream) {
		s.segment(1, segGenericKept, append(append(regionBytes(MaxSide, 1, 0, 0, opOr), 1), make([]byte, 1<<18)...))
	})
	add("patterns that are all there can be", 64, 64, func(s *stream) {
		for range 4 {
			s.segment(1, segPatterns, append(u32([]byte{0, 1, 1}, MaxSide-1), end...))
			s.segment(2, segHalftone, grid(1000, 1000, 0, 0, 0, end), 1)
		}
	})
	// Text: symbols without pixels, and symbols as high as can be.
	add("many symbols without pixels", 8, 8, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(1))
		e := newCoder(false, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iafs, nil, 0)
		for range 1 << 16 {
			e.mq.integer(&e.ints.iads, 0, false)
		}
		s.segment(2, segText, append(append(regionBytes(8, 8, 0, 0, opOr), 0, 0, 1, 0, 0, 0), e.data()...), 1)
	})
	add("strips of one symbol", 8, 8, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(1))
		e := newCoder(false, 0)
		e.value(&e.ints.iadt, nil, 0)
		for range 1 << 16 {
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iafs, nil, 0)
			e.mq.integer(&e.ints.iads, 0, true)
		}
		s.segment(2, segText, append(append(regionBytes(8, 8, 0, 0, opOr), 0, 0, 1, 0, 0, 0), e.data()...), 1)
	})
	// Integers of 32 bits that the contexts foretell, so that they take
	// hardly any codes, the longest and the least of them: in text regions, in refined symbols of text regions
	// and of dictionaries, and in height classes.
	const long, least = 4436 + 1<<32 - 1, 4436
	for _, refined := range []bool{false, true} {
		what, flags := "symbols at long distances", byte(3<<2)
		if refined {
			what, flags = "symbols refined from long distances", flags|2
		}
		add(what, 8, 8, func(s *stream) {
			s.segment(1, segSymbols, emptySymbols(1<<12))
			c := newCoder(false, 12)
			c.value(&c.ints.iadt, nil, 0)
			c.value(&c.ints.iadt, nil, 0)
			c.value(&c.ints.iafs, nil, 0)
			for i := range int64(1 << 16) {
				c.value(&c.ints.iait, nil, long)
				c.mq.id(c.ints.iaid, 12, 0)
				if refined {
					c.value(&c.ints.iari, nil, 1)
					c.value(&c.ints.iardw, nil, least)
					c.value(&c.ints.iardh, nil, 0)
					c.value(&c.ints.iardx, nil, least)
					c.value(&c.ints.iardy, nil, least)
				}
				c.value(&c.ints.iads, nil, long-2*long*(i%2))
			}
			data := append(regionBytes(8, 8, 0, 0, opOr), 0x80, flags)
			s.segment(2, segText, append(u32(data, 1<<17), c.data()...), 1)
		})
	}
	add("a dictionary of symbols refined from long distances", 8, 8, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(1))
		c := newCoder(false, 13)
		c.value(&c.ints.iadh, nil, 0)
		for range 1<<13 - 1 {
			c.value(&c.ints.iadw, nil, 0)
			c.value(&c.ints.iaai, nil, 1)
			c.mq.id(c.ints.iaid, 13, 0)
			c.value(&c.ints.iardx, nil, least)
			c.value(&c.ints.iardy, nil, least)
		}
		data := append([]byte{1 << 4, 2}, pointBytes(templates[0].at)...)
		s.segment(2, segSymbols, append(u32(u32(data, 1<<13-1), 1<<13-1), c.data()...), 1)
	})
	add("classes of far heights without symbols", 8, 8, func(s *stream) {
		e := newMQ()
		var dh, dw intContext
		for i := range int64(1 << 16) {
			e.integer(&dh, least-2*least*(i%2), false)
			e.integer(&dw, 0, true)
		}
		data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
		s.segment(1, segSymbols, append(u32(u32(data, 1), 1), e.flush()...))
	})
	// And in Huffman codes, where every bit is in the data.
	const far = 1 << 30
	for _, refined := range []bool{false, true} {
		what, flags := "symbols at long distances in Huffman codes", []byte{0, 3<<2 | 1, 0, 0}
		if refined {
			what, flags = "refined symbols at long distances in Huffman codes", []byte{0x80, 3<<2 | 3, 0x15, 0x40}
		}
		add(what, 8, 8, func(s *stream) {
			s.segment(1, segSymbols, emptySymbols(2))
			w := &bitWriter{}
			for i := range 35 {
				n := uint64(0)
				if i == 1 {
					n = 1 // the one length that the symbols have
				}
				w.bits(n, 4)
			}
			w.bits(0, 2)
			w.n = 0
			w.value(standardTable(11), 1, false)
			w.value(standardTable(11), 1, false)
			w.value(standardTable(6), 0, false)
			for i := range int64(1 << 16) {
				w.bits(7, 3)
				w.bits(0, 1)
				if refined {
					w.bits(1, 1)
					w.value(standardTable(15), 0, false)
					w.value(standardTable(15), 0, false)
					w.value(standardTable(15), least, false)
					w.value(standardTable(15), least, false)
					w.value(standardTable(1), int64(len(end)), false)
					w.bytes(end)
				}
				w.value(standardTable(8), far-2*far*(i%2), false)
			}
			data := append(regionBytes(8, 8, 0, 0, opOr), flags...)
			s.segment(2, segText, append(u32(data, 1<<17), w.out...), 1)
		})
	}
	// Contexts, and segments that are nothing.
	add("contexts handed on", 8, 8, func(s *stream) {
		dict := func(flags uint16) []byte {
			data := append(binary.BigEndian.AppendUint16(nil, flags), pointBytes(templates[0].at)...)
			return append(append(data, make([]byte, 8)...), end...)
		}
		s.segment(1, segSymbols, dict(1<<9))
		for i := range uint32(50000) {
			s.segment(i+2, segSymbols, dict(1<<8), 1)
		}
	})
	for _, kind := range []int{segText, segPageEnd, segRefine, 63} {
		add(fmt.Sprintf("segments of type %d with no data", kind), 8, 8, func(s *stream) {
			for range 300000 {
				s.segment(1, kind, nil)
			}
		})
	}
	// Data of unknown length that is looked through for its end.
	add("a region of unknown length without an end", 8, 8, func(s *stream) {
		s.header(1, segGeneric, unknownLength)
		s.b = append(s.b, regionBytes(8, 8, 0, 0, opOr)...)
		s.b = append(append(s.b, 0), bytes.Repeat([]byte{0xFF}, 1<<24)...)
	})
	// Pages and regions as large as the limit allows: what goes over them
	// as a whole.
	for _, flags := range []byte{0, 4} {
		add(fmt.Sprintf("a page of flags %d", flags), side, side, func(s *stream) {
			s.b = nil
			s.segment(0, segPage, pageInfo(side, int64(side), flags, 0))
		})
	}
	add("a high black page", 1, MaxSide, func(s *stream) {
		s.b = nil
		s.segment(0, segPage, pageInfo(1, MaxSide, 4, 0))
	})
	for _, op := range []operator{opAnd, opXnor} {
		add(fmt.Sprintf("regions of the page with operator %d", op), side, side, func(s *stream) {
			at := pointBytes(templates[0].at)
			for i := range uint32(100) {
				s.segment(i+1, segGeneric, append(append(append(regionBytes(side, side, 1, 1, op), 8), at...), end...))
			}
		})
	}
	add("a black text region over and over", side, side, func(s *stream) {
		s.segment(1, segSymbols, emptySymbols(1))
		for i := range uint32(100) {
			s.segment(i+2, segText, append(append(regionBytes(side, side, 0, 0, opXor), 2, 0, 0, 0, 0, 0), end...), 1)
		}
	})
	add("a symbol as large as the page, over and over", side, side, func(s *stream) {
		d := dictSegment{classes: [][]newSymbol{{{b: blank(side, 256)}}}}
		d.pixels = *nominal(3)
		data, _ := d.encode()
		s.segment(1, segSymbols, data)
		e := newCoder(false, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iafs, nil, 0)
		for range 10000 {
			e.mq.integer(&e.ints.iads, 1-int64(side), false)
		}
		s.segment(2, segText, append(append(regionBytes(side, side, 0, 0, opOr), 0, 1<<4, 0, 0, 0x27, 0x10), e.data()...), 1)
	})
	return out
}

// TestAsksToStop: whatever is decoded, with the limit that a PDF has by
// default, it ends soon after it is given up.
func TestAsksToStop(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one goroutine, which the race detector makes many times slower")
	}
	const side, most = 4096, 100 * time.Millisecond
	for _, list := range [][]bomb{hostile(side), bombs(side)} {
		for _, b := range list {
			checkPrompt(t, b, 64<<20, most)
		}
	}
}

// TestPaidFor: what makes a loop long is paid for by what it costs, so that
// the limit ends it.
func TestPaidFor(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one goroutine, which the race detector makes many times slower")
	}
	streams := map[string]bomb{}
	for _, b := range hostile(1024) {
		streams[b.what] = b
	}
	for what, limit := range map[string]int64{
		"high symbols 0 pixels wide":                          1 << 20,
		"high refined symbols 0 pixels wide":                  1 << 20,
		"classes without symbols":                             1 << 20,
		"runs of no exported symbol":                          1 << 20,
		"a long list of symbols for segments of type 6":       16 << 20,
		"dictionaries that begin with a long list":            16 << 20,
		"references to empty dictionaries":                    4 << 20,
		"a table of as many lines as there can be":            4 << 20,
		"codes for many symbols":                              64 << 20,
		"regions of high rows 0 pixels wide":                  1 << 20,
		"a grid of 1048576 by 1 outside, flags 8":             4 << 20,
		"a grid of 1 by 1048576 outside, flags 8":             9 << 20,
		"a grid outside without its data":                     64 << 20,
		"a wide row of fax data with many changes":            64 << 20,
		"many symbols without pixels":                         1 << 20,
		"strips of one symbol":                                1 << 20,
		"symbols at long distances":                           1 << 20,
		"symbols refined from long distances":                 1 << 20,
		"a dictionary of symbols refined from long distances": 200 << 10,
		"classes of far heights without symbols":              1300 << 10,
		"contexts handed on":                                  1 << 20,
		"segments of type 6 with no data":                     4 << 20,
		"segments of type 63 with no data":                    4 << 20,
		"a black text region over and over":                   1 << 20,
		"a symbol as large as the page, over and over":        1 << 20,
	} {
		b, ok := streams[what]
		if !ok {
			t.Errorf("no stream %q", what)
		}
		if _, err := Decode(b.data, Params{Width: b.w, Height: b.h, MaxBytes: limit}); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// High classes without width: 128 pixels each, and little else.
	b := streams["high classes of 0 symbols without width"]
	if res, _ := Decode(b.data, Params{Width: 8, Height: 8, MaxBytes: 16 << 20}); res.Used < 4000*128/8 {
		t.Errorf("%s: used %d", b.what, res.Used)
	}
}

// TestGlobalsNotCopied: what a picture does not use of the globals costs it
// nothing, and a segment of its own comes before one of the globals.
func TestGlobalsNotCopied(t *testing.T) {
	s := &stream{}
	for i := range uint32(5000) {
		s.segment(i+2, segTable, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF})
	}
	s.segment(1, segSymbols, emptySymbols(1))
	g := readGlobals(t, s.b)
	if g.Used < 5000*keepCost {
		t.Errorf("used %d for 5000 tables", g.Used)
	}
	res, err := Decode(page(8, 8).b, Params{Globals: g, Width: 8, Height: 8, MaxBytes: testLimit})
	if err != nil || res.Used > 1000 {
		t.Errorf("used %d, %v", res.Used, err)
	}
	n := len(g.results)
	for _, own := range []int{0, 1} {
		s := page(8, 8)
		if own > 0 {
			s.segment(1, segTable, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF})
		}
		s.segment(9000, segSymbols, emptySymbols(0), 1)
		d := newDecoder(Params{Globals: g, Width: 8, Height: 8, MaxBytes: testLimit})
		if err := d.segments(s.b, false); err != nil {
			t.Fatal(err)
		}
		refs, err := d.references(&header{refs: []byte{1}, width: 1})
		if err != nil || len(refs.symbols) != 1-own || len(refs.tables) != own {
			t.Errorf("%d of its own: %d symbols, %d tables, %v", own, len(refs.symbols), len(refs.tables), err)
		}
	}
	if len(g.results) != n {
		t.Errorf("%d results of the globals, not %d", len(g.results), n)
	}
}

// noise is data that codes nothing.
func noise(n int) []byte {
	r := rand.New(rand.NewPCG(5, 5))
	b := make([]byte, n, n+2)
	for i := range b {
		b[i] = byte(r.IntN(255))
	}
	return append(b, 0xFF, 0xAC)
}

// BenchmarkWorst decodes what takes the longest for a limit: noise, a bit
// of data for each pixel, and one of the pixels of the context moved. The
// time it takes is in SECURITY.md.
func BenchmarkWorst(b *testing.B) {
	for _, limit := range []int64{8 << 20, 64 << 20} {
		const w = 8192
		h := int(limit * 8 / w / 10) // one that just fits the limit
		n := noise(w * h / 8)
		for _, moved := range []bool{false, true} {
			p := nominal(0)
			if moved {
				p.at[0] = point{4, -1}
			}
			s := page(w, h)
			s.segment(1, segGeneric, append(append(append(regionBytes(w, h, 0, 0, opOr), 0), pointBytes(p.at)...), n...))
			b.Run(fmt.Sprintf("%dMiB/moved=%v", limit>>20, moved), func(b *testing.B) {
				var used int64
				for b.Loop() {
					res, err := Decode(s.b, Params{Width: w, Height: h, MaxBytes: limit})
					if !errors.Is(err, ErrDamaged) { // the noise is longer
						b.Fatal(err)
					}
					used += res.Used
				}
				b.ReportMetric(b.Elapsed().Seconds()*(1<<30)/float64(used), "s/GiB")
			})
		}
	}
}
