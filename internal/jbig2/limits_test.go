// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"runtime"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// everything is a small stream with each kind of segment, for the tests
// that damage one.
func everything(r *rand.Rand, huffman bool) (data []byte, w, h int) {
	w, h = 60, 40
	s := &stream{}
	s.segment(0, segTable, tableSegment(customTable))
	first := dictSegment{classes: glyphs(r, 2), collective: 2}
	first.huffman = huffman
	first.pixels = *nominal(0)
	first.deltaHeight, first.deltaWidth, first.bitmapSize = tableOf(0), tableOf(0), standardTable(1)
	first.tables = [4]int{0, 0, 1, 1}
	refs := []uint32{}
	if huffman {
		refs = []uint32{0, 0}
	}
	data, _ = first.encode()
	s.segment(1, segSymbols, data, refs...)
	in := bitmapsOf(first.classes)

	second := dictSegment{in: in, keep: true}
	second.huffman, second.aggregate = huffman, true
	second.pixels = *nominal(0)
	second.refine = refinement{at: []point{{-1, -1}, {-1, -1}}}
	second.tables = [4]int{4, 3, 1, 1}
	second.deltaHeight, second.deltaWidth, second.instances = standardTable(4), standardTable(3), standardTable(1)
	all := append([]*bitmap(nil), in...)
	for range 3 {
		sym := made(r, &second.symbolCoding, all, len(in)+3, 9+len(all)-len(in))
		second.classes = append(second.classes, []newSymbol{sym})
		all = append(all, sym.b)
	}
	data, _ = second.encode()
	s.segment(2, segSymbols, data, 1)
	in = all[len(in):]

	s.segment(3, segPage, pageInfo(w, unknownHeight, 0, 1<<15|uint16(h)))
	x := textSegment{w: w - 5, h: h - 5, x: 2, y: 2}
	x.huffman, x.refine, x.symbols, x.corner = huffman, true, in, topLeft
	x.refineWith = second.refine
	x.tables = [8]int{6, 8, 11, 15, 15, 15, 15, 1}
	x.firstS, x.deltaS, x.deltaT = standardTable(6), standardTable(8), standardTable(11)
	x.refineW, x.refineH, x.refineX, x.refineY, x.refineSize = tableOf(15), tableOf(15), tableOf(15), tableOf(15), tableOf(1)
	x.strips = randomText(r, &x.textCoding, x.w, x.h)
	for i := range x.strips {
		x.strips[i].dt += x.before()
	}
	s.segment(4, segText, x.encode(), 2)

	ht := halftoneSegment{w: 30, h: 20, x: 25, y: 15, region: opXor, gridW: 8, gridH: 6, stepX: 4 << 8, stepY: 100, mmr: huffman, skip: !huffman}
	for range 5 {
		ht.patterns = append(ht.patterns, scribble(r, 4, 4))
	}
	for range ht.gridW * ht.gridH {
		ht.values = append(ht.values, r.IntN(5))
	}
	s.segment(5, segPatterns, patternSegment(ht.patterns, 1, huffman))
	s.segment(6, segHalftone, ht.encode(), 5)

	ref := scribble(r, 20, 12)
	s.segment(7, segGenericKept, genericSegment(ref, 1, 20, opOr, nominal(2)))
	s.segment(8, segRefine, refineSegment(scribble(r, 20, 12), 1, 20, opOr, &refinement{template: 1, typical: true, ref: ref}), 7)
	s.header(9, segGeneric, unknownLength)
	p := nominal(0)
	p.typical = true
	s.b = append(s.b, genericSegment(scribble(r, w, 9), 0, 31, opOr, p)...)
	s.b = binary.BigEndian.AppendUint32(s.b, 9)
	s.segment(10, segStripeEnd, []byte{0, 0, 0, byte(h - 1)})
	return s.b, w, h
}

// TestCutShort cuts streams at every byte: what comes before is the same
// as in the whole, and the cut is said.
func TestCutShort(t *testing.T) {
	r := rand.New(rand.NewPCG(31, 32))
	for _, huffman := range []bool{false, true} {
		data, w, h := everything(r, huffman)
		p := Params{Width: w, Height: h, MaxBytes: testLimit}
		whole, err := Decode(data, p)
		if err != nil || whole.Regions != 4 {
			t.Fatalf("huffman %v: %d regions, %v", huffman, whole.Regions, err)
		}
		// Where each segment begins.
		starts := map[int]bool{}
		for rest := data; len(rest) > 0; {
			starts[len(data)-len(rest)] = true
			head, after, err := readHeader(rest)
			if err != nil {
				t.Fatal(err)
			}
			n := int(head.length)
			if head.length == unknownLength {
				if n, err = (&budget{max: testLimit}).lengthOf(after); err != nil {
					t.Fatal(err)
				}
				n += 4
			}
			rest = after[n:]
		}
		for n := range data {
			res, err := Decode(data[:n:n], p)
			// The first bytes of the number of a segment are 0, as what
			// fills up a stream can be.
			if err == nil && !starts[n] && !starts[n-1] && !starts[n-2] && !starts[n-3] && !starts[n-4] {
				t.Errorf("huffman %v: no error at %d of %d bytes", huffman, n, len(data))
			}
			if err != nil && !errors.Is(err, ErrDamaged) {
				t.Errorf("huffman %v: at %d bytes: %v", huffman, n, err)
			}
			if res.Regions > whole.Regions {
				t.Errorf("huffman %v: %d regions at %d bytes", huffman, res.Regions, n)
			}
		}
		// Each byte changed: no panic, and a picture of the size asked for
		// or none.
		for i := range data {
			for _, x := range []byte{1, 0x80, 0xFF} {
				d := bytes.Clone(data)
				d[i] ^= x
				res, _ := Decode(d, p)
				if res.Pixels != nil && len(res.Pixels) != (w+7)/8*h {
					t.Fatalf("%d bytes of picture", len(res.Pixels))
				}
			}
		}
	}
}

// TestRowsBeforeTheCut: of a region that is cut short the rows before the
// cut are given as they are.
func TestRowsBeforeTheCut(t *testing.T) {
	r := rand.New(rand.NewPCG(33, 34))
	b := scribble(r, 300, 400)
	for _, fax := range []bool{false, true} {
		s := page(300, 400)
		if fax {
			s.segment(1, segGeneric, faxSegment(b, 0, 0, opOr, true))
		} else {
			s.segment(1, segGeneric, genericSegment(b, 0, 0, opOr, nominal(0)))
		}
		res, err := Decode(s.b[:len(s.b)/2], Params{Width: 300, Height: 400, MaxBytes: testLimit})
		if !errors.Is(err, ErrDamaged) {
			t.Errorf("fax %v: %v", fax, err)
		}
		want, stride := picture(b), 38
		same := 0
		for same < 400 && bytes.Equal(res.Pixels[same*stride:][:stride], want[same*stride:][:stride]) {
			same++
		}
		if same < 150 {
			t.Errorf("fax %v: %d rows as they are", fax, same)
		}
		// Not many rows of what is made from nothing, then white.
		last := 400
		for last > 0 && bytes.Count(res.Pixels[(last-1)*stride:][:stride], []byte{0xFF}) == stride {
			last--
		}
		if last > same+20 {
			t.Errorf("fax %v: pixels to row %d, after %d rows as they are", fax, last, same)
		}
	}
}

// watch runs f, and ends the test if it takes more than most bytes of
// memory at a time or more than a minute.
func watch(t *testing.T, most uint64, f func()) (peak uint64, took time.Duration) {
	t.Helper()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	base, start := m.HeapInuse, time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	for {
		select {
		case <-done:
			return peak, time.Since(start)
		case <-time.After(time.Millisecond):
		}
		runtime.ReadMemStats(&m)
		if m.HeapInuse > base {
			peak = max(peak, m.HeapInuse-base)
		}
		if peak > most {
			panic(fmt.Sprintf("%s: the heap grew by %d bytes", t.Name(), peak))
		}
		if time.Since(start) > time.Minute {
			panic(t.Name() + ": a minute")
		}
	}
}

// bomb is a small stream that asks for much.
type bomb struct {
	what string
	data []byte
	w, h int
}

func bombs(side int) []bomb {
	end := []byte{0xFF, 0xAC}
	u32 := func(b []byte, v ...uint32) []byte {
		for _, x := range v {
			b = binary.BigEndian.AppendUint32(b, x)
		}
		return b
	}
	var out []bomb
	add := func(what string, w, h int, make func(s *stream)) {
		s := page(w, h)
		make(s)
		out = append(out, bomb{what, s.b, w, h})
	}
	// Data that means nothing, so that each bit is as costly as it gets.
	r := rand.New(rand.NewPCG(35, 36))
	noise := make([]byte, 1<<16)
	for i := range noise {
		noise[i] = byte(r.IntN(0xFF))
	}
	generic := func(flags byte, at []point, data []byte) []byte {
		return append(append(append(regionBytes(side, side, 0, 0, opOr), flags), pointBytes(at)...), data...)
	}
	add("regions of a few bytes", side, side, func(s *stream) {
		for i := range uint32(1000) {
			s.segment(i+1, segGeneric, generic(0, templates[0].at, end))
		}
	})
	add("regions of noise", side, side, func(s *stream) {
		for i := range uint32(100) {
			s.segment(i+1, segGeneric, generic(0, templates[0].at, append(bytes.Clone(noise), end...)))
		}
	})
	add("regions with far pixels", side, side, func(s *stream) {
		at := places(r, 4)
		for i := range uint32(1000) {
			s.segment(i+1, segGeneric, generic(0, at, append(bytes.Clone(noise[:256]), end...)))
		}
	})
	add("fax regions of white rows", side, side, func(s *stream) {
		for i := range uint32(1000) {
			s.segment(i+1, segGeneric, append(append(regionBytes(side, side, 0, 0, opOr), 1), bytes.Repeat([]byte{0xFF}, 1024)...))
		}
	})
	add("refinements of the page", side, side, func(s *stream) {
		for i := range uint32(1000) {
			s.segment(i+1, segRefine, append(append(regionBytes(side, side, 0, 0, opReplace), 1), append(bytes.Clone(noise[:256]), end...)...))
		}
	})
	add("a refinement of a refinement", side/2, side/2, func(s *stream) {
		s.segment(1, segGenericKept, append(append(append(regionBytes(side/2, side/2, 0, 0, opOr), 0), pointBytes(templates[0].at)...), end...))
		for i := range uint32(2000) {
			s.segment(i+2, segRefineKept, append(append(regionBytes(side/2, side/2, 0, 0, opOr), 1), end...), i+1)
		}
	})
	// A symbol as large as can be, as often as can be.
	dictionary := func(w, h int) []byte {
		d := dictSegment{classes: [][]newSymbol{{{b: blank(w, h)}}}}
		d.pixels = *nominal(0)
		data, _ := d.encode()
		return data
	}
	text := func(n uint32, flags uint16, data []byte) []byte {
		b := regionBytes(side, side, 0, 0, opOr)
		b = binary.BigEndian.AppendUint16(b, flags)
		return append(u32(b, n), data...)
	}
	many := func(n int, refined *bitmap, ds int64) []byte {
		// What comes after these is read as more of the same.
		e := newCoder(false, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iadt, nil, 0)
		e.value(&e.ints.iafs, nil, 0)
		for range n {
			if refined != nil {
				e.mq.integer(&e.ints.iari, 1, false)
				for _, cx := range []*intContext{&e.ints.iardw, &e.ints.iardh, &e.ints.iardx, &e.ints.iardy} {
					e.mq.integer(cx, 0, false)
				}
				e.refinement(refined, &refinement{template: 1, ref: refined}, nil)
			}
			e.mq.integer(&e.ints.iads, ds, false)
		}
		return e.data()
	}
	for _, size := range []int{1, 64, 1024} {
		add(fmt.Sprintf("a symbol of %d pixels everywhere", size), side, side, func(s *stream) {
			s.segment(1, segSymbols, dictionary(size, size))
			s.segment(2, segText, text(1<<31, uint16(topLeft)<<4, many(4000, nil, 1-int64(size))), 1)
		})
	}
	for _, size := range []int{1, 64, 512} {
		add(fmt.Sprintf("a refined symbol of %d pixels everywhere", size), side, side, func(s *stream) {
			s.segment(1, segSymbols, dictionary(size, size))
			s.segment(2, segText, text(1<<31, 1<<15|2|uint16(topLeft)<<4, many(1+4000/size, blank(size, size), 1-int64(size))), 1)
		})
	}
	add("symbols without pixels", 64, 64, func(s *stream) {
		e := newMQ()
		var dh, dw intContext
		e.integer(&dh, 0, false)
		for range 1 << 20 {
			e.integer(&dw, 0, false)
		}
		data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
		data = append(u32(data, 1<<31, 1<<31), e.flush()...)
		s.segment(1, segSymbols, data)
	})
	add("numbers as large as can be", 64, 64, func(s *stream) {
		e := newMQ()
		var dh, dw intContext
		e.integer(&dh, MaxSide, false)
		e.integer(&dw, MaxSide, false)
		data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
		data = append(u32(data, unknownLength, unknownLength), e.flush()...)
		s.segment(1, segSymbols, data)
		s.segment(2, segText, text(unknownLength, 0, end), 1)
		s.segment(3, segGeneric, append(append(append(regionBytes(-1, -1, -1, -1, opOr), 0), pointBytes(templates[0].at)...), end...))
		s.segment(4, segPatterns, u32([]byte{0, 255, 255}, unknownLength))
		s.segment(5, segTable, u32([]byte{0x7E}, 1<<31, 1<<31-1, 0, 0, 0))
	})
	add("dictionaries of dictionaries", 64, 64, func(s *stream) {
		// Each exports twice what the one before does.
		s.segment(1, segSymbols, dictionary(1, 1))
		n := uint32(1)
		for i := range uint32(40) {
			e := newMQ()
			var ex intContext
			e.integer(&ex, 0, false)
			e.integer(&ex, int64(min(2*n, 1<<31)), false)
			n = min(2*n, 1<<31)
			data := append([]byte{0, 0}, pointBytes(templates[0].at)...)
			data = append(u32(data, n, 0), e.flush()...)
			s.segment(i+2, segSymbols, data, i+1, i+1)
		}
	})
	add("a halftone of a large grid", side, side, func(s *stream) {
		p := make([]*bitmap, 256)
		for i := range p {
			p[i] = blank(8, 8)
		}
		s.segment(1, segPatterns, patternSegment(p, 0, false))
		for i := range uint32(100) {
			b := append(regionBytes(side, side, 0, 0, opOr), 0)
			b = u32(b, uint32(side), uint32(side), 0, 0)
			b = append(b, 1, 0, 0, 0)
			s.segment(i+2, segHalftone, append(b, append(bytes.Clone(noise[:256]), end...)...), 1)
		}
	})
	add("a halftone of large patterns", side, side, func(s *stream) {
		s.segment(1, segPatterns, patternSegment([]*bitmap{blank(100, 255), blank(100, 255)}, 0, false))
		for i := range uint32(100) {
			b := append(regionBytes(side, side, 0, 0, opOr), 0)
			b = u32(b, uint32(side), uint32(side), 0, 0)
			b = append(b, 1, 0, 0, 0)
			s.segment(i+2, segHalftone, append(b, end...), 1)
		}
	})
	add("tables of nothing", 64, 64, func(s *stream) {
		for i := range uint32(100000) {
			s.segment(i+1, segTable, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0xFF})
		}
	})
	add("segments of nothing", 64, 64, func(s *stream) {
		for i := range uint32(100000) {
			s.segment(i+1, segSymbols, append(append([]byte{0, 0}, pointBytes(templates[0].at)...), make([]byte, 10)...))
		}
	})
	return out
}

// TestBombs decodes streams of a few bytes that ask for all the memory
// and time there is. Both are bounded by the limit: measured, the time
// is written by -v.
func TestBombs(t *testing.T) {
	if pdftest.RaceEnabled {
		t.Skip("one goroutine, which the race detector makes many times slower")
	}
	limits := []int64{1 << 20, 2 << 20}
	if testing.Short() {
		limits = limits[:1]
	}
	for _, limit := range limits {
		for _, b := range append(bombs(2048), hostile(2048)...) {
			var res Result
			var err error
			peak, took := watch(t, uint64(3*limit+32<<20), func() {
				res, err = Decode(b.data, Params{Width: b.w, Height: b.h, MaxBytes: limit})
			})
			t.Logf("limit %2d MiB, %-40s %6d KiB, %4d ms, used %d KiB: %v", limit>>20, b.what, peak>>10, took.Milliseconds(), res.Used>>10, err)
			if res.Used > limit+limit/8 {
				t.Errorf("%s: used %d of %d", b.what, res.Used, limit)
			}
		}
	}
}

// stopper gives up after being asked a number of times.
type stopper struct{ left int }

var errStopped = errors.New("stopped")

func (s *stopper) Err() error {
	if s.left--; s.left < 0 {
		return errStopped
	}
	return nil
}

// TestStop: Params.Stop ends a decoding, whatever is being decoded.
func TestStop(t *testing.T) {
	for _, b := range bombs(2048) {
		res, err := Decode(b.data, Params{Width: b.w, Height: b.h, MaxBytes: 64 << 20, Stop: &stopper{left: 2}})
		if errors.Is(err, errStopped) {
			if res.Used > 32<<20 {
				t.Errorf("%s: stopped after %d", b.what, res.Used)
			}
		} else if err == nil || res.Used > 64<<20 {
			t.Errorf("%s: %v", b.what, err)
		}
	}
}

// TestUsed: a page that is one region counts for little more than its
// pixels, though its decoding takes more memory, and a page with nothing
// on it for its pixels.
func TestUsed(t *testing.T) {
	const w, h = 1728, 2200
	s := page(w, h)
	res, err := Decode(s.b, Params{Width: w, Height: h, MaxBytes: testLimit})
	if err != nil || res.Used != w/8*h {
		t.Errorf("an empty page: used %d of %d, %v", res.Used, w/8*h, err)
	}
	s.segment(1, segGeneric, genericSegment(blank(w, h), 0, 0, opOr, nominal(0)))
	res, err = Decode(s.b, Params{Width: w, Height: h, MaxBytes: testLimit})
	if err != nil || res.Used < w/8*h || res.Used > w/8*h*5/4 {
		t.Errorf("a region of the page: used %d of %d, %v", res.Used, w/8*h, err)
	}
}

// FuzzDecode decodes what it is given, with small limits.
func FuzzDecode(f *testing.F) {
	r := rand.New(rand.NewPCG(37, 38))
	for _, huffman := range []bool{false, true} {
		data, w, h := everything(r, huffman)
		f.Add(data, []byte(nil), uint16(w), uint16(h))
	}
	s := page(9, 9)
	s.segment(1, segGeneric, faxSegment(scribble(r, 9, 9), 0, 0, opOr, true))
	f.Add(s.b, []byte(nil), uint16(9), uint16(9))
	f.Fuzz(func(t *testing.T, data, globals []byte, w, h uint16) {
		const limit = 1 << 20
		g, err := ReadGlobals(globals, Params{MaxBytes: limit})
		if err != nil && !errors.Is(err, ErrTooLarge) || g.Used > limit+limit/2 {
			t.Fatalf("globals: used %d, %v", g.Used, err)
		}
		res, err := Decode(data, Params{Globals: g, Width: int(w), Height: int(h), MaxBytes: limit})
		if res.Pixels != nil && len(res.Pixels) != (int(w)+7)/8*int(h) {
			t.Fatalf("%d bytes for %d by %d pixels", len(res.Pixels), w, h)
		}
		if res.Pixels == nil && err == nil {
			t.Fatal("no picture and no error")
		}
		if res.Used > limit+limit/2 {
			t.Fatalf("used %d", res.Used)
		}
	})
}
