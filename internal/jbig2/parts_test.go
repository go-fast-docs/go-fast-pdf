// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
)

// made makes a symbol of the symbols before it: one of them refined, or
// several put together.
func made(r *rand.Rand, s *symbolCoding, all []*bitmap, total, h int) newSymbol {
	t := aggregation(s, all, total)
	if r.IntN(2) == 0 {
		in := instance{id: r.IntN(len(all)), dx: int64(r.IntN(3) - 1), dy: int64(r.IntN(3) - 1)}
		return newSymbol{b: scribble(r, 1+r.IntN(12), h), insts: []strip{{insts: []instance{in}}}}
	}
	b := blank(4+r.IntN(12), h)
	var strips []strip
	for n := range 1 + r.IntN(2) {
		st := strip{dt: t.before()}
		if n > 0 {
			st.dt += int64(r.IntN(4))
		}
		for range 2 + r.IntN(3) {
			in := instance{ds: int64(r.IntN(4)), id: r.IntN(len(all))}
			if o := all[in.id]; r.IntN(3) == 0 {
				in.refined = scribble(r, o.w+1, max(o.h-1, 1))
				in.dx = int64(r.IntN(3) - 1)
			}
			st.insts = append(st.insts, in)
		}
		strips = append(strips, st)
	}
	drawText(b, t, strips)
	return newSymbol{b: b, insts: strips}
}

// side puts the symbols of a page beside each other, with a text region
// for them, and returns the page.
func side(s *stream, number uint32, symbols []*bitmap, refs ...uint32) *bitmap {
	w := 0
	for _, b := range symbols {
		w += b.w
	}
	x := textSegment{w: w, h: 80}
	x.corner, x.symbols, x.offset = topLeft, symbols, 1
	st := strip{}
	for i := range symbols {
		st.insts = append(st.insts, instance{id: i})
	}
	x.strips = []strip{st}
	want := blank(w, 80)
	drawText(want, &x.textCoding, x.strips)
	s.segment(number, segText, x.encode(), refs...)
	return want
}

// TestAggregation makes dictionaries whose symbols are refinements of
// others and others put together, that go on from the contexts of those
// before them, and that export some of their own and some they refer to.
func TestAggregation(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 14))
	for i := range 200 {
		huffman := i&1 != 0
		s := &stream{}
		base := dictSegment{classes: glyphs(r, 2)}
		base.pixels = *nominal(0)
		data, _ := base.encode()
		s.segment(1, segSymbols, data)
		in := bitmapsOf(base.classes)

		template := r.IntN(2)
		at := []point{{-1, -1}, {-1, -1}}
		if i&2 != 0 {
			at = []point{places(r, 1)[0], {2, -1}}
		}
		var carry *coder
		refs := []uint32{1}
		for n := range uint32(3) {
			d := dictSegment{in: in, carry: carry, keep: true}
			d.huffman, d.aggregate = huffman, true
			d.pixels = *nominal(1)
			d.refine = refinement{template: template, typical: false, at: at}
			d.tables = [4]int{pick(r, 4, 5), 3, 1, 1}
			d.deltaHeight, d.deltaWidth = standardTable(d.tables[0]), standardTable(3)
			d.bitmapSize, d.instances = standardTable(1), standardTable(1)
			all := append([]*bitmap(nil), in...)
			sizes := []int{1 + r.IntN(3), 1 + r.IntN(3)}
			h := 0
			for _, size := range sizes {
				h += 1 + r.IntN(8)
				var class []newSymbol
				for range size {
					sym := made(r, &d.symbolCoding, all, len(in)+sizes[0]+sizes[1], h)
					class = append(class, sym)
					all = append(all, sym.b)
				}
				d.classes = append(d.classes, class)
			}
			// All but the first symbol and the last.
			d.exports = []int64{1, int64(len(all) - 2), 1}
			data, carry = d.encode()
			s.segment(2+n, segSymbols, data, refs...)
			in = all[1 : len(all)-1]
			refs = []uint32{2 + n}
		}
		// The page comes after the dictionaries here.
		p := &stream{}
		want := side(p, 9, in, refs...)
		s.segment(8, segPage, pageInfo(want.w, int64(want.h), 0, 0))
		s.b = append(s.b, p.b...)
		check(t, fmt.Sprint("dictionaries ", i), s, want)
	}
}

// TestCarriedContexts: a dictionary that goes on from one that did not
// keep its contexts, or was coded in another way, is not read.
func TestCarriedContexts(t *testing.T) {
	r := rand.New(rand.NewPCG(15, 16))
	for i, change := range []func(d *dictSegment){
		func(*dictSegment) {},
		func(d *dictSegment) { d.pixels = *nominal(1) },
		func(d *dictSegment) { d.pixels.at[0].x = 2 },
	} {
		for _, keep := range []bool{true, false} {
			first := dictSegment{classes: glyphs(r, 2), keep: keep}
			first.pixels = *nominal(0)
			data, carry := first.encode()
			s := &stream{}
			s.segment(1, segSymbols, data)
			second := dictSegment{in: bitmapsOf(first.classes), classes: glyphs(r, 2), carry: carry}
			second.pixels = *nominal(0)
			change(&second)
			second.exports = []int64{0, int64(len(second.in) + len(bitmapsOf(second.classes)))}
			data, _ = second.encode()
			s.segment(2, segSymbols, data, 1)
			want := side(&stream{}, 4, append(second.in, bitmapsOf(second.classes)...), 2)
			s.segment(3, segPage, pageInfo(want.w, int64(want.h), 0, 0))
			side(s, 4, append(second.in, bitmapsOf(second.classes)...), 2)
			if i == 0 && keep {
				check(t, "carried", s, want)
			} else if res, err := Decode(s.b, Params{Width: want.w, Height: want.h, MaxBytes: testLimit}); !errors.Is(err, ErrDamaged) || res.Regions != 0 {
				t.Errorf("change %d, kept %v: %d regions, %v", i, keep, res.Regions, err)
			}
		}
	}
}

// TestSymbolsWithoutPixels: symbols may have no width or no height.
func TestSymbolsWithoutPixels(t *testing.T) {
	r := rand.New(rand.NewPCG(17, 18))
	for _, huffman := range []bool{false, true} {
		d := dictSegment{classes: [][]newSymbol{{{b: blank(0, 3)}, {b: scribble(r, 5, 3)}, {b: blank(0, 3)}}, {{b: scribble(r, 4, 9)}}}}
		d.huffman = huffman
		d.pixels = *nominal(0)
		d.tables = [4]int{4, 3, 1, 1}
		d.deltaHeight, d.deltaWidth, d.bitmapSize = standardTable(4), standardTable(3), standardTable(1)
		data, _ := d.encode()
		want := side(&stream{}, 3, bitmapsOf(d.classes), 1)
		s := page(want.w, want.h)
		s.segment(1, segSymbols, data)
		side(s, 3, bitmapsOf(d.classes), 1)
		check(t, fmt.Sprint("huffman ", huffman), s, want)
	}
}

// TestHalftone makes halftones on grids of every direction, with patterns
// of many sizes and numbers, both codings, and places that are skipped.
func TestHalftone(t *testing.T) {
	r := rand.New(rand.NewPCG(19, 20))
	for i := range 240 {
		x := halftoneSegment{w: 90, h: 60, x: 5, y: 2, region: operator(r.IntN(5)), op: operator(i % 5),
			black: i&1 != 0, mmr: i&2 != 0, template: i >> 3 & 3,
			gridW: 1 + r.IntN(40), gridH: 1 + r.IntN(20),
			gridX: (r.IntN(90) - 20) << 8, gridY: (r.IntN(60) - 20) << 8,
			stepX: r.IntN(1500), stepY: r.IntN(1500)}
		x.skip = i&4 != 0 && !x.mmr
		w, h := 1+r.IntN(9), 1+r.IntN(9)
		for range []int{1, 2, 3, 4, 17, 64}[r.IntN(6)] {
			x.patterns = append(x.patterns, scribble(r, w, h))
		}
		for range x.gridW * x.gridH {
			x.values = append(x.values, r.IntN(len(x.patterns)))
		}
		s := page(100, 70)
		s.segment(1, segPatterns, patternSegment(x.patterns, r.IntN(4), i&8 != 0))
		s.segment(2, segHalftone, x.encode(), 1)
		want := blank(100, 70)
		x.draw(want)
		check(t, fmt.Sprint("halftone ", i), s, want)
	}
}

// TestHalftoneOfMissingPattern: a place with a pattern that there is not
// is left out, and said.
func TestHalftoneOfMissingPattern(t *testing.T) {
	r := rand.New(rand.NewPCG(21, 22))
	x := halftoneSegment{w: 16, h: 4, gridW: 4, gridH: 1, stepX: 4 << 8}
	for range 4 {
		x.patterns = append(x.patterns, scribble(r, 4, 4))
	}
	x.values = []int{0, 1, 3, 2}
	s := page(16, 4)
	s.segment(1, segPatterns, patternSegment(x.patterns[:3], 0, false))
	s.segment(2, segHalftone, x.encode(), 1)
	x.patterns[3] = blank(4, 4)
	want := blank(16, 4)
	x.draw(want)
	res, err := Decode(s.b, Params{Width: 16, Height: 4, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || drawn(res.Pixels, 16, 4) != drawn(picture(want), 16, 4) {
		t.Errorf("%v\n%s", err, drawn(res.Pixels, 16, 4))
	}
}

// TestStripes is a page whose height was not known, in stripes, and
// regions whose length was not known.
func TestStripes(t *testing.T) {
	r := rand.New(rand.NewPCG(23, 24))
	want := scribble(r, 75, 60)
	s := &stream{}
	s.segment(0, segPage, pageInfo(75, unknownHeight, 0, 1<<15|20))
	for i := range 3 {
		part := blank(75, 20)
		plainDraw(part, want, 0, -20*i, opOr)
		p := nominal(i)
		var data []byte
		if i == 1 {
			data = faxSegment(part, 0, 20*i, opOr, true)
			data = append(data, 0, 0)
		} else {
			data = genericSegment(part, 0, 20*i, opOr, p)
		}
		// Higher than it is, as a coder would write it: the number of rows
		// comes at the end.
		binary.BigEndian.PutUint32(data[4:], 1000)
		s.header(uint32(2*i+1), segGeneric, unknownLength)
		s.b = append(s.b, data...)
		s.b = binary.BigEndian.AppendUint32(s.b, 20)
		s.segment(uint32(2*i+2), segStripeEnd, binary.BigEndian.AppendUint32(nil, uint32(20*i+19)))
	}
	check(t, "stripes", s, want)

	s = page(75, 60)
	s.header(1, segGeneric, unknownLength)
	s.b = append(s.b, genericSegment(want, 0, 0, opOr, nominal(0))...)
	res, err := Decode(s.b, Params{Width: 75, Height: 60, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || !bytes.Equal(res.Pixels, picture(want)) {
		t.Errorf("a region that does not end: %d regions, %v", res.Regions, err)
	}
}

// TestHeaders has headers of every form: numbers of segments of each
// size, few and many segments referred to, and a long number of the page.
func TestHeaders(t *testing.T) {
	r := rand.New(rand.NewPCG(25, 26))
	for _, base := range []uint32{1, 250, 300, 65530, 70000, 1 << 31} {
		for _, n := range []int{1, 4, 5, 6, 7, 8, 9, 40} {
			s := &stream{}
			var all []*bitmap
			var refs []uint32
			for i := range n {
				d := dictSegment{classes: glyphs(r, 1)}
				d.pixels = *nominal(3)
				data, _ := d.encode()
				refs = append(refs, base+uint32(i))
				s.segment(refs[i], segSymbols, data)
				all = append(all, bitmapsOf(d.classes)...)
			}
			p := &stream{}
			want := side(p, base+uint32(n), all, refs...)
			s.segment(0, segPage, pageInfo(want.w, int64(want.h), 0, 0))
			s.b = append(s.b, p.b...)
			check(t, fmt.Sprintf("%d from %d", n, base), s, want)
		}
	}

	s := page(20, 10)
	b := scribble(r, 20, 10)
	at := len(s.b)
	s.segment(1, segGeneric, genericSegment(b, 0, 0, opOr, nominal(0)))
	s.b[at+4] |= 0x40 // the page in 4 bytes
	s.b = append(s.b[:at+6:at+6], append([]byte{0, 0, 0}, s.b[at+6:]...)...)
	check(t, "a long page number", s, b)
}

// TestOtherSegments: what says nothing about the pixels is passed over,
// and what is not read is refused.
func TestOtherSegments(t *testing.T) {
	r := rand.New(rand.NewPCG(27, 28))
	b := scribble(r, 20, 10)
	data := genericSegment(b, 0, 0, opOr, nominal(0))
	s := page(20, 10)
	s.segment(1, segExtension, []byte{0x20, 0, 0, 0, 'a', 0, 'b', 0, 0})
	s.segment(2, segProfiles, []byte{0, 0, 0, 1, 1, 1, 1, 1, 1})
	s.segment(3, segGeneric, data)
	s.segment(4, segPageEnd, nil)
	s.segment(5, segFileEnd, nil)
	s.b = append(s.b, "\r\n"...)
	check(t, "other segments", s, b)

	for _, c := range []struct {
		what string
		kind int
		data []byte
		want error
	}{
		{"a necessary extension", segExtension, []byte{0x80, 0, 0, 0}, ErrUnsupported},
		{"a region with a colour", segGeneric, append(append([]byte(nil), data[:16]...), append([]byte{8}, data[17:]...)...), ErrUnsupported},
		{"a type there is not", 30, nil, ErrDamaged},
		{"an operator there is not", segGeneric, append(append([]byte(nil), data[:16]...), append([]byte{5}, data[17:]...)...), ErrDamaged},
		{"a second page", segPage, pageInfo(20, 10, 0, 0), ErrDamaged},
		{"a short page", segPage, nil, ErrDamaged},
	} {
		s := page(20, 10)
		s.segment(1, segGeneric, data)
		s.segment(2, c.kind, c.data)
		res, err := Decode(s.b, Params{Width: 20, Height: 10, MaxBytes: testLimit})
		if !errors.Is(err, c.want) || drawn(res.Pixels, 20, 10) != drawn(picture(b), 20, 10) {
			t.Errorf("%s: %v", c.what, err)
		}
	}
}

// TestSizeOfPage: the page is put in the picture at the top left. One
// that is larger is cut, and one that is smaller is said.
func TestSizeOfPage(t *testing.T) {
	r := rand.New(rand.NewPCG(29, 30))
	b := scribble(r, 40, 30)
	s := page(40, 30)
	s.segment(1, segGeneric, genericSegment(b, 0, 0, opOr, nominal(0)))
	for _, size := range [][2]int{{40, 30}, {39, 30}, {33, 30}, {32, 30}, {40, 29}, {39, 29}, {17, 12}, {40, 31}, {41, 30}, {70, 30}} {
		want := blank(size[0], size[1])
		plainDraw(want, b, 0, 0, opOr)
		res, err := Decode(s.b, Params{Width: want.w, Height: want.h, MaxBytes: testLimit})
		if got := drawn(res.Pixels, want.w, want.h); got != drawn(picture(want), want.w, want.h) {
			t.Errorf("%v:\n%s", size, got)
		}
		if other := size[0] <= 32 || size[0] > 40 || size[1] != 30; errors.Is(err, ErrDamaged) != other {
			t.Errorf("%v: %v", size, err)
		}
	}
}

// TestWrongExports: a dictionary whose runs of exported symbols mean
// nothing is not used, and that is said.
func TestWrongExports(t *testing.T) {
	r := rand.New(rand.NewPCG(39, 40))
	d := dictSegment{classes: glyphs(r, 2), exports: []int64{0, 1 << 20}}
	d.pixels = *nominal(0)
	data, _ := d.encode()
	s := page(50, 50)
	s.segment(1, segSymbols, data)
	res, err := Decode(s.b, Params{Width: 50, Height: 50, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || !strings.Contains(err.Error(), "exported") || res.Regions != 0 {
		t.Errorf("%d regions, %v", res.Regions, err)
	}
}

// BenchmarkDecode decodes a page of 300 dpi: a generic region, as scans
// have, with every template, and text.
func BenchmarkDecode(b *testing.B) {
	r := rand.New(rand.NewPCG(41, 42))
	const w, h = 2480, 3508
	full := blank(w, h)
	// Lines of shapes on white.
	var shapes [][]newSymbol
	for range 40 {
		shapes = append(shapes, []newSymbol{{b: scribble(r, 20+r.IntN(20), 24+len(shapes))}})
	}
	symbols := bitmapsOf(shapes)
	x := textSegment{w: w, h: h}
	x.symbols, x.corner = symbols, topLeft
	for range 45 {
		st := strip{dt: 70}
		for range 60 {
			st.insts = append(st.insts, instance{ds: 8, id: r.IntN(len(symbols))})
		}
		x.strips = append(x.strips, st)
	}
	drawText(full, &x.textCoding, x.strips)
	run := func(name string, s *stream) {
		b.Run(name, func(b *testing.B) {
			b.SetBytes(w * h / 8)
			for b.Loop() {
				if _, err := Decode(s.b, Params{Width: w, Height: h, MaxBytes: testLimit}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	for template := range templates {
		s := page(w, h)
		s.segment(1, segGeneric, genericSegment(full, 0, 0, opOr, nominal(template)))
		run(fmt.Sprint("template", template), s)
	}
	far := nominal(0)
	far.at[0] = point{-40, 0}
	s := page(w, h)
	s.segment(1, segGeneric, genericSegment(full, 0, 0, opOr, far))
	run("moved", s)
	s = page(w, h)
	s.segment(1, segGeneric, faxSegment(full, 0, 0, opOr, true))
	run("fax", s)
	d := dictSegment{classes: shapes}
	d.pixels = *nominal(0)
	data, _ := d.encode()
	s = page(w, h)
	s.segment(1, segSymbols, data)
	s.segment(2, segText, x.encode(), 1)
	run("text", s)
}

// TestGlobals: the segments of a JBIG2Globals stream serve several
// pictures, also at once, and their errors are those of each.
func TestGlobals(t *testing.T) {
	r := rand.New(rand.NewPCG(43, 44))
	d := dictSegment{classes: glyphs(r, 3)}
	d.pixels = *nominal(0)
	data, _ := d.encode()
	ref := scribble(r, 30, 20)
	s := &stream{}
	s.segment(1, segSymbols, data)
	s.segment(2, segGenericKept, genericSegment(ref, 0, 0, opOr, nominal(0)))
	g := readGlobals(t, s.b)

	symbols := bitmapsOf(d.classes)
	p := &stream{}
	want := side(p, 4, symbols, 1)
	picture1 := page(want.w, want.h)
	picture1.b = append(picture1.b, p.b...)
	refined := scribble(r, 30, 20)
	picture2 := page(30, 20)
	picture2.segment(4, segRefine, refineSegment(refined, 0, 0, opOr, &refinement{template: 1, ref: ref}), 2)
	var wait sync.WaitGroup
	for range 4 {
		for _, c := range []struct {
			s    *stream
			want *bitmap
		}{{picture1, want}, {picture2, refined}} {
			wait.Go(func() {
				res, err := Decode(c.s.b, Params{Globals: g, Width: c.want.w, Height: c.want.h, MaxBytes: testLimit})
				if err != nil || !bytes.Equal(res.Pixels, picture(c.want)) {
					t.Errorf("another picture: %v", err)
				}
			})
		}
	}
	wait.Wait()

	s.segment(3, 30, nil) // a type there is not
	res, err := Decode(picture1.b, Params{Globals: readGlobals(t, s.b), Width: want.w, Height: want.h, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || !bytes.Equal(res.Pixels, picture(want)) {
		t.Errorf("damaged globals: %v", err)
	}
	if _, err := ReadGlobals(s.b, Params{MaxBytes: 1 << 10}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("globals of more than the limit: %v", err)
	}
	if _, err := ReadGlobals(s.b, Params{MaxBytes: testLimit, Stop: &stopper{}}); err != nil {
		t.Errorf("small globals: %v", err)
	}
}

// TestTableOfTheFile reads a table whose last range goes past the highest
// value that it says: the range above begins at that value all the same
// (B.2, step 9).
func TestTableOfTheFile(t *testing.T) {
	// Prefixes in 2 bits and ranges in 2, from -1 to 4: ranges of 4 from -1
	// on and from 3 on, then down from -2, up from 4, and OOB, with the
	// codes 00, 01, 10, 110 and 111.
	w := &bitWriter{}
	for _, v := range [][2]int{{2, 2}, {2, 2}, {2, 2}, {2, 2}, {2, 2}, {3, 2}, {3, 2}} {
		w.bits(uint64(v[0]), v[1])
	}
	data := binary.BigEndian.AppendUint32([]byte{1 | 1<<1 | 1<<4}, unknownLength)
	data = append(binary.BigEndian.AppendUint32(data, 4), w.out...)
	b := budget{max: testLimit}
	table, err := b.readTable(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		code string
		v    int64
		ok   bool
	}{
		{"00" + "00", -1, true},
		{"00" + "11", 2, true},
		{"01" + "00", 3, true},
		{"01" + "10", 5, true},
		{"10" + strings.Repeat("0", 32), -2, true},
		{"10" + strings.Repeat("0", 30) + "10", -4, true},
		{"110" + strings.Repeat("0", 32), 4, true},
		{"110" + strings.Repeat("0", 30) + "11", 7, true},
		{"111", 0, false},
	} {
		w := &bitWriter{}
		w.code(c.code)
		r := &bitReader{data: w.out}
		if v, ok := table.read(r); v != c.v || ok != c.ok || r.over {
			t.Errorf("%s: %d, %v", c.code, v, ok)
		}
	}
}
