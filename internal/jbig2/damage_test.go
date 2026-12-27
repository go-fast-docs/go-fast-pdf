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
	"testing"
)

// What is said of data that is damaged, and that none of it is made up.

// coded is a stream of which one segment is coded arithmetically: make
// puts it on the page with its data as change makes it.
type coded struct {
	what string
	make func(s *stream, change func([]byte) []byte)
}

// codedParts are the parts that can be coded arithmetically, each in a
// picture of 60 by 40 pixels.
func codedParts(r *rand.Rand) []coded {
	glyph := scribble(r, 12, 14)
	d := dictSegment{classes: [][]newSymbol{{{b: glyph}, {b: scribble(r, 9, 14)}}}}
	d.pixels = *nominal(0)
	dict, _ := d.encode()
	text := func(refined bool) []byte {
		x := textSegment{w: 60, h: 40}
		x.corner = topLeft
		x.symbols = []*bitmap{glyph, blank(9, 14)}
		for i := range 2 {
			st := strip{dt: int64(i * 20)}
			for k := range 4 {
				in := instance{ds: 1, id: k % 2}
				if refined {
					in.refined = scribble(r, 12, 14)
					in.id = 0
				}
				st.insts = append(st.insts, in)
			}
			x.strips = append(x.strips, st)
		}
		if refined {
			x.refine = true
			x.refineWith = refinement{template: 1}
		}
		return x.encode()
	}
	b := scribble(r, 60, 40)
	ref := scribble(r, 60, 40)
	patterns := []*bitmap{scribble(r, 16, 16), scribble(r, 16, 16), scribble(r, 16, 16), scribble(r, 16, 16)}
	ht := halftoneSegment{w: 60, h: 40, gridW: 30, gridH: 20, stepX: 2 << 8, patterns: patterns}
	for range ht.gridW * ht.gridH {
		ht.values = append(ht.values, r.IntN(4))
	}
	plain, refined := text(false), text(true)
	return []coded{
		{"generic", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segGeneric, change(genericSegment(b, 0, 0, opOr, nominal(0))))
		}},
		{"refinement", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segGenericKept, genericSegment(ref, 0, 0, opOr, nominal(0)))
			s.segment(2, segRefine, change(refineSegment(b, 0, 0, opOr, &refinement{template: 1, ref: ref})), 1)
		}},
		{"symbols", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segSymbols, change(dict))
			s.segment(2, segText, plain, 1)
		}},
		{"text", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segSymbols, dict)
			s.segment(2, segText, change(plain), 1)
		}},
		{"refined text", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segSymbols, dict)
			s.segment(2, segText, change(refined), 1)
		}},
		{"patterns", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segPatterns, change(patternSegment(patterns, 0, false)))
			s.segment(2, segHalftone, ht.encode(), 1)
		}},
		{"halftone", func(s *stream, change func([]byte) []byte) {
			s.segment(1, segPatterns, patternSegment(patterns, 0, false))
			s.segment(2, segHalftone, change(ht.encode()), 1)
		}},
	}
}

// TestDataLeft: more data than what is coded takes is said, for each part
// that is coded arithmetically; a few bytes after the marker are not.
func TestDataLeft(t *testing.T) {
	for _, part := range codedParts(rand.New(rand.NewPCG(51, 52))) {
		for _, n := range []int{0, maxLeft - 1, maxLeft, 1000} {
			s := page(60, 40)
			part.make(s, func(b []byte) []byte { return append(b, make([]byte, n)...) })
			res, err := Decode(s.b, Params{Width: 60, Height: 40, MaxBytes: testLimit})
			if n < maxLeft && err != nil || n >= maxLeft && (!errors.Is(err, ErrDamaged) || !strings.Contains(err.Error(), "left")) {
				t.Errorf("%s with %d bytes more: %v", part.what, n, err)
			}
			if res.Regions != 1 {
				t.Errorf("%s with %d bytes more: %d regions", part.what, n, res.Regions)
			}
		}
	}
}

// TestNoPixelMadeUp cuts the data of each part at each byte, as a file
// does that is damaged before it is put together, with every length right.
// Nothing is black then that was not coded so, and once more than the
// marker is gone it is said.
func TestNoPixelMadeUp(t *testing.T) {
	for _, part := range codedParts(rand.New(rand.NewPCG(53, 54))) {
		s := page(60, 40)
		size := 0
		part.make(s, func(b []byte) []byte { size = len(b); return b })
		whole, err := Decode(s.b, Params{Width: 60, Height: 40, MaxBytes: testLimit})
		if err != nil {
			t.Fatalf("%s: %v", part.what, err)
		}
		kept := 0 // rows of cut regions
		for n := range size {
			s := page(60, 40)
			part.make(s, func(b []byte) []byte { return b[:n:n] })
			res, err := Decode(s.b, Params{Width: 60, Height: 40, MaxBytes: testLimit})
			if err == nil {
				// All but the marker can be there.
				if n < size-3 {
					t.Errorf("%s: nothing said at %d of %d bytes", part.what, n, size)
				}
				continue
			}
			if !errors.Is(err, ErrDamaged) {
				t.Errorf("%s: at %d bytes: %v", part.what, n, err)
			}
			if strings.Contains(err.Error(), "first byte of the marker") {
				continue // the end can be that of the data: it is as it is read
			}
			// Of a region that is decoded row by row, the rows that it says.
			white := 40
			if part.what == "generic" || part.what == "refinement" {
				if _, rows, ok := strings.Cut(err.Error(), "ends at row "); ok {
					if _, err := fmt.Sscanf(rows, "%d of 40", &white); err != nil {
						t.Fatal(err)
					}
				}
			}
			if bytes.Count(res.Pixels[white*8:], []byte{0xFF}) != (40-white)*8 {
				t.Fatalf("%s: at %d of %d bytes: %v, with black after\n%s", part.what, n, size, err, drawn(res.Pixels, 60, 40))
			}
			for y := range 40 {
				row, want := res.Pixels[y*8:][:8], whole.Pixels[y*8:][:8]
				for i, v := range row {
					if ^v&want[i] != 0 && i < 7 || i == 7 && ^v&want[i]&0xF0 != 0 {
						t.Fatalf("%s: at %d of %d bytes (%v) row %d has black that is not in the picture:\n%s", part.what, n, size, err, y, drawn(res.Pixels, 60, 40))
					}
				}
				if bytes.Equal(row, want) && bytes.Count(row, []byte{0xFF}) < 7 {
					kept++
				}
			}
		}
		if (part.what == "generic" || part.what == "refinement") && kept < 5*size {
			t.Errorf("%s: %d rows kept at %d cuts", part.what, kept, size)
		}
	}
}

// TestBeyond cuts coded bits after each byte: those that are decoded before
// the end is said to be behind are the bits that were coded, also after a
// byte 0xFF.
func TestBeyond(t *testing.T) {
	r := rand.New(rand.NewPCG(65, 66))
	after := 0
	for round := range 3000 {
		coded := make([]int, 3000)
		e, cx := newMQ(), make([]byte, 8)
		for i := range coded {
			// From even chances to one in 128.
			if r.IntN(2<<(i%8)) == 0 {
				coded[i] = 1
			}
			e.encode(&cx[i%8], coded[i])
		}
		data := e.flush()
		for n := 4; n < len(data)-2; n++ {
			if round >= 20 && data[n-1] != 0xFF {
				continue // the others are all alike
			}
			d, cx := newArith(data[:n:n]), make([]byte, 8)
			for i, v := range coded {
				if d.beyond() {
					if d.short() != (data[n-1] != 0xFF || d.past > int64(d.more)+overrun) {
						t.Fatalf("cut at %d of %d after %#x: short %v", n, len(data), data[n-1], d.short())
					}
					break
				}
				if int(d.bit(&cx[i%8])) != v {
					t.Fatalf("cut at %d of %d after %#x: another bit %d", n, len(data), data[n-1], i)
				}
			}
			if data[n-1] == 0xFF {
				after++
			}
		}
	}
	if after < 1000 {
		t.Errorf("%d cuts after 0xFF", after)
	}
}

// TestCutAfterFF: a byte 0xFF is the first of a marker only if there is a
// second one: data that is cut after one of its own is cut.
func TestCutAfterFF(t *testing.T) {
	r := rand.New(rand.NewPCG(55, 56))
	cuts, short := 0, 0
	for range 20 {
		b := scribble(r, 200, 200)
		data := genericSegment(b, 0, 0, opOr, nominal(0))
		for n := len(data) / 4; n < len(data)-20; n++ {
			if data[n-1] != 0xFF {
				continue
			}
			cuts++
			s := page(200, 200)
			s.segment(1, segGeneric, data[:n])
			res, err := Decode(s.b, Params{Width: 200, Height: 200, MaxBytes: testLimit})
			if !errors.Is(err, ErrDamaged) {
				t.Errorf("cut at %d of %d: %v", n, len(data), err)
			} else if !strings.Contains(err.Error(), "ends at row") {
				continue // few bits were guessed, and that is said
			}
			short++
			want := picture(b)
			white := false
			for y := range 200 {
				row := res.Pixels[y*25:][:25]
				white = white || !bytes.Equal(row, want[y*25:][:25])
				if white && bytes.Count(row, []byte{0xFF}) != 25 {
					t.Fatalf("cut at %d of %d: row %d is neither as it was nor white", n, len(data), y)
				}
			}
		}
	}
	if short < 20 {
		t.Errorf("%d cuts, %d of them seen", cuts, short)
	}
}

// TestTextCutAfterFF is TestCutAfterFF for text: that it is cut is said. Of
// the symbols the last can be a guess.
func TestTextCutAfterFF(t *testing.T) {
	const w, h = 300, 300
	r := rand.New(rand.NewPCG(61, 62))
	d := dictSegment{}
	d.pixels = *nominal(0)
	for range 16 {
		d.classes = append(d.classes, []newSymbol{{b: scribble(r, 6, 6)}})
	}
	dict, _ := d.encode()
	cuts := 0
	for range 40 {
		x := textSegment{w: w, h: h}
		x.corner, x.symbols = topLeft, bitmapsOf(d.classes)
		for i := range 20 {
			st := strip{dt: int64(min(i, 1) * 14)}
			for range 20 {
				st.insts = append(st.insts, instance{ds: 1 + int64(r.IntN(8)), id: r.IntN(16)})
			}
			x.strips = append(x.strips, st)
		}
		data := x.encode()
		for n := 50; n < len(data)-10; n++ {
			if data[n-1] != 0xFF {
				continue
			}
			cuts++
			s := page(w, h)
			s.segment(1, segSymbols, dict)
			s.segment(2, segText, data[:n], 1)
			if _, err := Decode(s.b, Params{Width: w, Height: h, MaxBytes: testLimit}); !errors.Is(err, ErrDamaged) {
				t.Errorf("cut at %d of %d: %v", n, len(data), err)
			}
		}
	}
	if cuts < 10 {
		t.Errorf("%d cuts", cuts)
	}
}

// TestRefinedSymbolLeft: among Huffman codes a refinement says how many
// bytes it takes, and more than it needs is said.
func TestRefinedSymbolLeft(t *testing.T) {
	r := rand.New(rand.NewPCG(63, 64))
	p := refinement{template: 1, ref: scribble(r, 20, 20)}
	b := scribble(r, 20, 20)
	e := newMQ()
	e.refine(make([]byte, refineContexts), b, &p)
	data := e.flush()
	for _, more := range []int{0, 20} {
		w := &bitWriter{}
		w.value(standardTable(1), int64(len(data)+more), false)
		w.bytes(append(bytes.Clone(data), make([]byte, more)...))
		d := newDecoder(Params{MaxBytes: testLimit})
		dst := blank(20, 20)
		err := d.refineCoded(dst, &textCoding{huffman: true, refineSize: standardTable(1)}, &p, &bitReader{data: w.out}, nil, make([]byte, refineContexts))
		if err != nil || !bytes.Equal(dst.pix, b.pix) || (d.err != nil) != (more > 0) {
			t.Errorf("%d bytes more: %v, %v", more, err, d.err)
		}
	}
}

// TestHalfAMarker: data that ends with the first byte of the marker for its
// end, as some encoder writes it, is whole, and nothing is said.
func TestHalfAMarker(t *testing.T) {
	for _, part := range codedParts(rand.New(rand.NewPCG(59, 60))) {
		s := page(60, 40)
		part.make(s, func(b []byte) []byte { return b })
		whole, _ := Decode(s.b, Params{Width: 60, Height: 40, MaxBytes: testLimit})
		s = page(60, 40)
		part.make(s, func(b []byte) []byte { return b[:len(b)-1] })
		res, err := Decode(s.b, Params{Width: 60, Height: 40, MaxBytes: testLimit})
		if err != nil || !bytes.Equal(res.Pixels, whole.Pixels) {
			t.Errorf("%s: %v", part.what, err)
		}
	}
}

// TestDamageInside changes bytes inside the data: the picture is another
// one then, and that is said but for few.
func TestDamageInside(t *testing.T) {
	r := rand.New(rand.NewPCG(67, 68))
	other, silent := 0, 0
	b := blank(600, 600)
	for range 400 {
		glyph := scribble(r, 12, 14)
		plainDraw(b, glyph, r.IntN(600), r.IntN(600), opOr)
	}
	data := genericSegment(b, 0, 0, opOr, nominal(0))
	for range 200 {
		d := bytes.Clone(data)
		d[26+r.IntN((len(d)-26)*3/4)] ^= byte(1 + r.IntN(255))
		s := page(600, 600)
		s.segment(1, segGeneric, d)
		res, err := Decode(s.b, Params{Width: 600, Height: 600, MaxBytes: testLimit})
		if !bytes.Equal(res.Pixels, picture(b)) {
			other++
			if err == nil {
				silent++
			}
		}
	}
	if other < 190 || silent > other/10 {
		t.Errorf("%d other pictures, of %d nothing is said", other, silent)
	}
}

// TestFarAfterTheMarker: an encoder can leave out bytes at the end that are
// as they would be read (E.2.10). The picture is whole, however many they
// are. That so many are missing is said, for damage looks the same.
func TestFarAfterTheMarker(t *testing.T) {
	// The picture that a few bytes and then only bits of 1 decode to.
	const w, h = 600, 600
	b := blank(w, h)
	d := newDecoder(Params{MaxBytes: testLimit})
	if _, err := d.genericRows(b, 0, nominal(0), newArith(noise(40)), make([]byte, 1<<16)); err != nil {
		t.Fatal(err)
	}
	data := genericSegment(b, 0, 0, opOr, nominal(0))
	end := len(data) - 2
	for end >= 2 && (data[end-2] == 0xFF && data[end-1] == 0x7F) {
		end -= 2
	}
	t.Logf("%d bytes of %d left out", len(data)-2-end, len(data))
	s := page(w, h)
	s.segment(1, segGeneric, append(bytes.Clone(data[:end]), 0xFF, 0xAC))
	res, err := Decode(s.b, Params{Width: w, Height: h, MaxBytes: testLimit})
	if !bytes.Equal(res.Pixels, picture(b)) {
		t.Error("another picture")
	}
	if !errors.Is(err, ErrDamaged) || !strings.Contains(err.Error(), "ends long before") {
		t.Errorf("error %v", err)
	}
}

// TestOtherDamage: what can only be a mistake is said.
func TestOtherDamage(t *testing.T) {
	r := rand.New(rand.NewPCG(57, 58))
	d := dictSegment{classes: [][]newSymbol{{{b: scribble(r, 5, 5)}}}}
	d.pixels = *nominal(0)
	dict, _ := d.encode()
	// Text of one symbol, with the values in the order in which they are
	// coded, OOB for nil.
	text := func(flags uint16, values func(e *coder)) func(s *stream) {
		return func(s *stream) {
			s.segment(1, segSymbols, dict)
			e := newCoder(false, 0)
			values(e)
			x := binary.BigEndian.AppendUint16(regionBytes(20, 20, 0, 0, opOr), flags|uint16(topLeft)<<4)
			s.segment(2, segText, append(append(x, 0, 0, 0, 1), e.data()...), 1)
		}
	}
	full := genericSegment(scribble(r, 20, 20), 0, 0, opOr, nominal(0))
	extended := bytes.Clone(full[:17])
	extended = append(append(extended, 1<<4), make([]byte, 24)...)
	for i := range 12 {
		extended[18+2*i+1] = 0xFF
	}
	for _, c := range []struct {
		what    string
		regions int
		err     error
		says    string
		make    func(s *stream)
	}{
		{"a first strip OOB", 1, ErrDamaged, "no number", text(0, func(e *coder) {
			e.oob(&e.ints.iadt, nil)
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iafs, nil, 0)
			e.oob(&e.ints.iads, nil)
		})},
		{"a strip OOB", 1, ErrDamaged, "no number", text(0, func(e *coder) {
			e.value(&e.ints.iadt, nil, 0)
			e.oob(&e.ints.iadt, nil)
			e.value(&e.ints.iafs, nil, 0)
			e.oob(&e.ints.iads, nil)
		})},
		{"a first place OOB", 1, ErrDamaged, "no number", text(0, func(e *coder) {
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iadt, nil, 0)
			e.oob(&e.ints.iafs, nil)
			e.oob(&e.ints.iads, nil)
		})},
		{"a place in a strip OOB", 1, ErrDamaged, "no number", text(1<<2, func(e *coder) {
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iafs, nil, 0)
			e.oob(&e.ints.iait, nil)
			e.oob(&e.ints.iads, nil)
		})},
		{"whether refined OOB", 1, ErrDamaged, "refined", text(1<<15|2, func(e *coder) {
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iafs, nil, 0)
			e.oob(&e.ints.iari, nil)
			e.oob(&e.ints.iads, nil)
		})},
		{"the same text", 1, nil, "", text(0, func(e *coder) {
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iadt, nil, 0)
			e.value(&e.ints.iafs, nil, 0)
			e.oob(&e.ints.iads, nil)
		})},
		{"the template of 12 pixels", 0, ErrUnsupported, "template", func(s *stream) {
			s.segment(1, segGeneric, append(extended, 0xFF, 0xAC))
		}},
		{"a second page", 1, ErrDamaged, "second page", func(s *stream) {
			s.segment(1, segGeneric, full)
			s.segment(2, segPage, pageInfo(20, 20, 0, 0))
			s.segment(3, segGeneric, full)
		}},
		{"a page after the end of the file", 1, nil, "", func(s *stream) {
			s.segment(1, segGeneric, full)
			s.segment(2, segPageEnd, nil)
			s.segment(3, segFileEnd, nil)
			s.segment(4, segPage, pageInfo(20, 20, 0, 0))
		}},
		{"padding after the end of the page", 1, nil, "", func(s *stream) {
			s.segment(1, segGeneric, full)
			s.segment(2, segPageEnd, nil)
			s.b = append(s.b, make([]byte, 50)...)
		}},
		{"a page of a height to come, with a region too low", 1, ErrDamaged, "down to row", func(s *stream) {
			s.b = nil
			s.segment(0, segPage, pageInfo(20, unknownHeight, 0, 1<<15|20))
			s.segment(1, segGeneric, genericSegment(scribble(r, 20, 21), 0, 0, opOr, nominal(0)))
		}},
		{"a page of a height to come", 1, nil, "", func(s *stream) {
			s.b = nil
			s.segment(0, segPage, pageInfo(20, unknownHeight, 0, 1<<15|20))
			s.segment(1, segGeneric, full)
		}},
		{"nine tables", 0, ErrDamaged, "tables", func(s *stream) {
			s.segment(1, segTable, tableSegment(customTable))
			s.segment(2, segText, nil, 1, 1, 1, 1, 1, 1, 1, 1, 1)
		}},
	} {
		s := page(20, 20)
		c.make(s)
		res, err := Decode(s.b, Params{Width: 20, Height: 20, MaxBytes: testLimit})
		if !errors.Is(err, c.err) || err != nil && !strings.Contains(err.Error(), c.says) || res.Regions != c.regions {
			t.Errorf("%s: %d regions, %v", c.what, res.Regions, err)
		}
	}
}

// TestBlackPage: a page that begins black is black where it is, and what
// of the picture it does not cover is white.
func TestBlackPage(t *testing.T) {
	for _, size := range [][2]int{{8, 4}, {64, 6}, {70, 4}, {78, 6}, {1, 1}} {
		s := &stream{}
		s.segment(0, segPage, pageInfo(size[0], int64(size[1]), 4, 0))
		want, black := blank(78, 6), blank(size[0], size[1])
		black.blacken()
		plainDraw(want, black, 0, 0, opOr)
		res, err := Decode(s.b, Params{Width: 78, Height: 6, MaxBytes: testLimit})
		if got := drawn(res.Pixels, 78, 6); got != drawn(picture(want), 78, 6) || errors.Is(err, ErrDamaged) != (size != [2]int{78, 6}) {
			t.Errorf("%v: %v\n%s", size, err, got)
		}
		// The same of a text region that begins black and is the page.
		s = &stream{}
		s.segment(0, segPage, pageInfo(size[0], int64(size[1]), 0, 0))
		s.segment(1, segSymbols, emptySymbols(1))
		s.segment(2, segText, append(regionBytes(size[0], size[1], 0, 0, opOr), 2, 0, 0, 0, 0, 0, 0xFF, 0xAC), 1)
		res, _ = Decode(s.b, Params{Width: 78, Height: 6, MaxBytes: testLimit})
		if got := drawn(res.Pixels, 78, 6); got != drawn(picture(want), 78, 6) {
			t.Errorf("text on %v:\n%s", size, got)
		}
	}
}

// TestUnknownLengthAcross finds the end of a region of unknown length in
// data of more than the step in which it is looked for, where the two
// bytes are in two steps.
func TestUnknownLengthAcross(t *testing.T) {
	for _, n := range []int{0, 1, 5, 1<<18 - 2, 1<<18 - 1, 1 << 18, 1<<19 - 1} {
		data := append(make([]byte, 18+n), 0xFF, 0xAC, 0, 0, 0, 1)
		b := budget{max: testLimit}
		if got, err := b.lengthOf(data); got != 18+n+2 || err != nil {
			t.Errorf("%d: %d, %v", n, got, err)
		}
		if got, _ := b.lengthOf(data[:len(data)-1]); got != -1 {
			t.Errorf("%d without the number of rows: %d", n, got)
		}
	}
}
