// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package jbig2

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// picture is the rows of a bitmap as Decode gives them.
func picture(b *bitmap) []byte {
	out := make([]byte, 0, (b.w+7)/8*b.h)
	for y := 0; y < b.h; y++ {
		for _, v := range b.row(y)[:(b.w+7)/8] {
			out = append(out, ^v)
		}
	}
	return out
}

// drawn is a picture as text, for messages and to compare with the
// figures of the standard.
func drawn(pix []byte, w, h int) string {
	if pix == nil {
		return "no picture"
	}
	var s strings.Builder
	for y := range h {
		for x := range w {
			if pix[y*((w+7)/8)+x/8]>>(7-x%8)&1 == 0 {
				s.WriteByte('#')
			} else {
				s.WriteByte('.')
			}
		}
		s.WriteByte('\n')
	}
	return s.String()
}

const testLimit = 16 << 20

// check decodes a stream and compares its picture with want.
func check(t *testing.T, what string, s *stream, want *bitmap) {
	t.Helper()
	res, err := Decode(s.b, Params{Width: want.w, Height: want.h, MaxBytes: testLimit})
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
	if w := picture(want); !bytes.Equal(res.Pixels, w) {
		if want.w > 80 || want.h > 80 {
			t.Fatalf("%s: another picture", what)
		}
		t.Fatalf("%s: got\n%swant\n%s", what, drawn(res.Pixels, want.w, want.h), drawn(w, want.w, want.h))
	}
}

// page starts a stream with a page of w by h pixels.
func page(w, h int) *stream {
	s := &stream{}
	s.segment(0, segPage, pageInfo(w, int64(h), 0, 0))
	return s
}

// TestArithmeticCoder is the sequence of H.2, coded and decoded.
func TestArithmeticCoder(t *testing.T) {
	plain, _ := hex.DecodeString("00020051000000C00352872AAAAAAAAA82C02000FCD79EF6BF7FED904F46A3BF")
	coded, _ := hex.DecodeString("84C73BFCE1A1430402200000410DBB86F4317FFF88FF37471ADB6ADFFFAC")
	e, cx := newMQ(), byte(0)
	for i := range 8 * len(plain) {
		e.encode(&cx, int(plain[i/8]>>(7-i%8)&1))
	}
	if got := e.flush(); !bytes.Equal(got, coded) {
		t.Errorf("coded as %X", got)
	}
	d, cx := newArith(coded), 0
	got := make([]byte, len(plain))
	for i := range 8 * len(plain) {
		got[i/8] |= byte(d.bit(&cx)) << (7 - i%8)
	}
	if !bytes.Equal(got, plain) || d.short() {
		t.Errorf("decoded as %X", got)
	}
}

// annexH returns the parts of the file of H.1: the segments of no page,
// and those of each page, as the streams of a PDF would have them.
func annexH(t *testing.T) (globals *Globals, pages [3][]byte) {
	var noPage []byte
	text, err := os.ReadFile("testdata/annex-h.hex")
	if err != nil {
		t.Fatal(err)
	}
	data, err := hex.DecodeString(strings.ReplaceAll(string(text), "\n", ""))
	if err != nil {
		t.Fatal(err)
	}
	data = data[13:] // the header of the file
	for len(data) > 0 {
		h, rest, err := readHeader(data)
		if err != nil {
			t.Fatal(err)
		}
		n := len(data) - len(rest) + int(h.length)
		// The page is the byte before the length.
		switch p := data[len(data)-len(rest)-5]; {
		case h.kind == segFileEnd:
		case p == 0:
			noPage = append(noPage, data[:n]...)
		default:
			pages[p-1] = append(pages[p-1], data[:n]...)
		}
		data = data[n:]
	}
	return readGlobals(t, noPage), pages
}

func readGlobals(t *testing.T, data []byte) *Globals {
	t.Helper()
	g, err := ReadGlobals(data, Params{MaxBytes: testLimit})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// TestAnnexH decodes the file of H.1, which has pages of symbol
// dictionaries, text, patterns, halftones and refinements, coded with
// Huffman codes and as fax on the first, arithmetically on the others.
func TestAnnexH(t *testing.T) {
	globals, pages := annexH(t)
	read := func(name string) string {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	first, third := read("annex-h-1.txt"), read("annex-h-3.txt")
	for i, want := range []string{first, first, third} {
		w := strings.IndexByte(want, '\n')
		h := strings.Count(want, "\n")
		res, err := Decode(pages[i], Params{Globals: globals, Width: w, Height: h, MaxBytes: testLimit})
		if err != nil {
			t.Errorf("page %d: %v", i+1, err)
		}
		if got := drawn(res.Pixels, w, h); got != want {
			t.Errorf("page %d:\n%swant\n%s", i+1, got, want)
		}
		if n := []int{3, 3, 1}[i]; res.Regions != n {
			t.Errorf("page %d: %d regions, want %d", i+1, res.Regions, n)
		}
	}
	// Without the globals the text is not there, and the rest is.
	res, err := Decode(pages[0], Params{Width: 64, Height: 56, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || res.Regions != 2 {
		t.Errorf("without globals: %d regions, %v", res.Regions, err)
	}
	// A file in a PDF, with its header and all its pages: the first one
	// is read, and the header said.
	text := strings.ReplaceAll(read("annex-h.hex"), "\n", "")
	data, _ := hex.DecodeString(text)
	res, err = Decode(data, Params{Width: 64, Height: 56, MaxBytes: testLimit})
	if !errors.Is(err, ErrDamaged) || drawn(res.Pixels, 64, 56) != first {
		t.Errorf("a whole file: %v", err)
	}
}

// TestExampleOfPDF is the example of ISO 32000-1, 7.4.7: a symbol in the
// globals and a text region that puts it on the page.
func TestExampleOfPDF(t *testing.T) {
	globals, _ := hex.DecodeString("0000000000010000000032000003fffdff02fefefe000000" +
		"01000000012ae225aea9a5a538b4d9999c5c8e56ef0f872" + "7f2b53d4e37ef795cc5506dffac")
	data, _ := hex.DecodeString("000000013000010000001300000034000000420000000000" +
		"00000040000000000002062000010000001e000000340000" +
		"004200000000000000000200100000000231db51ce51ffac")
	res, err := Decode(data, Params{Globals: readGlobals(t, globals), Width: 52, Height: 66, MaxBytes: testLimit})
	if err != nil || res.Regions != 1 {
		t.Fatalf("%d regions, %v", res.Regions, err)
	}
	want, err := os.ReadFile("testdata/iso-32000.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := drawn(res.Pixels, 52, 66); got != string(want) {
		t.Errorf("got\n%s", got)
	}
}

// places are places for the movable pixels of a context, near and far.
func places(r *rand.Rand, n int) []point {
	at := make([]point, n)
	for i := range at {
		for {
			p := point{int8(r.IntN(256) - 128), int8(-r.IntN(129))}
			switch r.IntN(4) {
			case 0:
				p = point{int8(r.IntN(9) - 4), int8(-r.IntN(3))}
			case 1:
				p.y = 0
			}
			if at[i] = p; p.before() {
				break
			}
		}
	}
	return at
}

// TestGeneric codes pictures of many widths with every template, and the
// movable pixels where they usually are and elsewhere. The encoder makes
// each context pixel by pixel; those of the nominal places are decoded
// by words, and also the plain way, with a list of places.
func TestGeneric(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for template := range templates {
		for _, w := range []int{1, 2, 7, 8, 9, 31, 32, 33, 63, 64, 65, 96, 127, 128, 129, 200} {
			for i := range 8 {
				b := scribble(r, w, 1+r.IntN(40))
				p := nominal(template)
				p.typical = i&1 != 0
				if i&2 != 0 {
					p.at = places(r, len(p.at))
				}
				what := fmt.Sprintf("template %d of %d by %d, typical %v, at %v", template, b.w, b.h, p.typical, p.at)
				if i&4 != 0 && w > 1 {
					// Not decoded into the page, but put on it.
					s := page(w+70, b.h+3)
					s.segment(1, segGeneric, genericSegment(b, 67, 2, opOr, p))
					want := blank(w+70, b.h+3)
					plainDraw(want, b, 67, 2, opOr)
					check(t, what, s, want)
					continue
				}
				s := page(w, b.h)
				s.segment(1, segGenericLossless, genericSegment(b, 0, 0, opOr, p))
				check(t, what, s, b)

				// The same data the plain way: a skip bitmap that skips
				// nothing has it so.
				e := newMQ()
				e.generic(make([]byte, 1<<16), b, p)
				d := &decoder{budget: budget{max: testLimit}}
				plain := *p
				plain.skip = blank(b.w, b.h)
				got := blank(b.w, b.h)
				if n, err := d.genericRows(got, 0, &plain, newArith(e.flush()), make([]byte, 1<<16)); n != b.h || err != nil || !bytes.Equal(got.pix, b.pix) {
					t.Fatalf("%s: decoded otherwise the plain way: %d rows, %v", what, n, err)
				}
			}
		}
	}
}

// TestWhite has large white parts, which are gone over 32 pixels at a
// time, with black in some places.
func TestWhite(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for template := range templates {
		for _, spots := range []int{0, 1, 5, 60} {
			b := blank(700, 300)
			for range spots {
				b.set(r.IntN(b.w), r.IntN(b.h), 1)
			}
			s := page(b.w, b.h)
			s.segment(1, segGeneric, genericSegment(b, 0, 0, opOr, nominal(template)))
			check(t, fmt.Sprintf("template %d, %d spots", template, spots), s, b)
		}
	}
}

// TestOperators puts regions on a page with each operator, at places
// inside it, across each of its sides and outside, on a white and on a
// black page.
func TestOperators(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for op := opOr; op <= opReplace; op++ {
		for _, flags := range []byte{0, 4} {
			s := &stream{}
			want := blank(130, 50)
			s.segment(0, segPage, pageInfo(want.w, int64(want.h), flags, 0))
			if flags != 0 {
				want.blacken()
			}
			under := scribble(r, 130, 50)
			s.segment(1, segGeneric, genericSegment(under, 0, 0, opXor, nominal(0)))
			plainDraw(want, under, 0, 0, opXor)
			for i, at := range [][2]int{{3, 4}, {-5, 10}, {64, 0}, {100, 30}, {1, -8}, {500, 3}, {-300, 2}, {0, 0}} {
				b := scribble(r, 1+r.IntN(140), 1+r.IntN(40))
				data := genericSegment(b, at[0], at[1], op, nominal(i%4))
				if i%2 == 0 {
					data = faxSegment(b, at[0], at[1], op, i%4 == 0)
				}
				s.segment(uint32(i+2), segGeneric, data)
				plainDraw(want, b, at[0], at[1], op)
			}
			check(t, fmt.Sprintf("operator %d on %d", op, flags), s, want)
		}
	}
}

// TestRefinement refines intermediate regions and the page itself.
func TestRefinement(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 8))
	for i := range 160 {
		w, h := 1+r.IntN(100), 1+r.IntN(30)
		ref := scribble(r, w, h)
		b := blank(w, h)
		plainDraw(b, ref, 0, 0, opOr)
		for range w * h / 10 {
			b.set(r.IntN(w), r.IntN(h), r.IntN(2))
		}
		p := &refinement{template: i & 1, typical: i&2 != 0, at: []point{{-1, -1}, {-1, -1}}, ref: ref}
		if i&4 != 0 {
			p.at = []point{places(r, 1)[0], {int8(r.IntN(256) - 128), int8(r.IntN(256) - 128)}}
		}
		what := fmt.Sprintf("template %d of %d by %d, typical %v, at %v", p.template, w, h, p.typical, p.at)
		want := blank(110, 40)
		s := page(110, 40)
		if i&8 != 0 {
			s.segment(1, segGenericKept, genericSegment(ref, 3, 5, opXor, nominal(0)))
			s.segment(2, segRefine, refineSegment(b, 3, 5, opXor, p), 1)
			plainDraw(want, b, 3, 5, opXor)
		} else {
			s.segment(1, segGeneric, genericSegment(ref, 3, 5, opOr, nominal(0)))
			s.segment(2, segRefineLossless, refineSegment(b, 3, 5, opReplace, p))
			plainDraw(want, b, 3, 5, opReplace)
		}
		check(t, what, s, want)
	}
}

// TestRefinementOfRefinement: a region that was refined can be again.
func TestRefinementOfRefinement(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 10))
	a, b, c := scribble(r, 50, 20), scribble(r, 50, 20), scribble(r, 50, 20)
	s := page(50, 20)
	s.segment(1, segGenericKept, genericSegment(a, 0, 0, opOr, nominal(0)))
	at := []point{{-1, -1}, {-1, -1}}
	s.segment(2, segRefineKept, refineSegment(b, 0, 0, opOr, &refinement{at: at, ref: a}), 1)
	s.segment(3, segRefine, refineSegment(c, 0, 0, opOr, &refinement{template: 1, ref: b}), 2)
	check(t, "twice", s, c)

	// The second is used up then.
	s.segment(4, segRefine, refineSegment(c, 0, 0, opXor, &refinement{template: 1, ref: b}), 2)
	if _, err := Decode(s.b, Params{Width: 50, Height: 20, MaxBytes: testLimit}); !errors.Is(err, ErrDamaged) {
		t.Errorf("a region refined twice: %v", err)
	}
}

// glyphs are symbols in classes of one height.
func glyphs(r *rand.Rand, classes int) [][]newSymbol {
	var out [][]newSymbol
	h := 0
	for range classes {
		h += 1 + r.IntN(6)
		var class []newSymbol
		for range 1 + r.IntN(4) {
			b := scribble(r, 1+r.IntN(12), h)
			class = append(class, newSymbol{b: b})
		}
		// Table B.2 has no widths below the one before.
		slices.SortFunc(class, func(a, b newSymbol) int { return a.b.w - b.b.w })
		out = append(out, class)
	}
	return out
}

func bitmapsOf(classes [][]newSymbol) (out []*bitmap) {
	for _, c := range classes {
		for _, s := range c {
			out = append(out, s.b)
		}
	}
	return out
}

// customTable is a table of a file's own, with an OOB, for any value.
var customTable = []huffLine{
	{low: -20, prefix: 3, bits: 5}, {low: 12, prefix: 2, bits: 3}, {low: 20, prefix: 3, bits: 10},
	{low: -21, prefix: 4, bits: 32, downward: true}, {low: 1044, prefix: 4, bits: 32}, {prefix: 2, oob: true},
}

// tableOf returns the table of a number, 0 for the file's own.
func tableOf(n int) *huffTable {
	if n == 0 {
		return newHuffTable(customTable)
	}
	return standardTable(n)
}

// pick returns one of the numbers of tables.
func pick(r *rand.Rand, tables ...int) int { return tables[r.IntN(len(tables))] }

// randomText makes strips of symbols for a region of w by h pixels.
func randomText(r *rand.Rand, t *textCoding, w, h int) []strip {
	if t.transposed {
		w, h = h, w
	}
	var strips []strip
	at := 0
	for at < h-8 {
		dt := r.IntN(12>>t.logStrips + 1)
		at += dt << t.logStrips
		st := strip{dt: int64(dt)}
		for x, i := 0, 0; x < w; i++ {
			in := instance{ds: int64(r.IntN(9) - 2), t: r.IntN(1 << t.logStrips), id: r.IntN(len(t.symbols))}
			b := t.symbols[in.id]
			if i == 0 && len(strips) == 0 {
				in.ds += 5
			}
			if t.refine && r.IntN(3) == 0 {
				in.refined = scribble(r, max(b.w+r.IntN(4)-2, 1), max(b.h+r.IntN(4)-2, 1))
				in.dx, in.dy = int64(r.IntN(5)-2), int64(r.IntN(5)-2)
			}
			x += b.w + b.h
			st.insts = append(st.insts, in)
		}
		strips = append(strips, st)
	}
	return strips
}

// TestText makes pages of text in every way there is: both codings, each
// corner, along and across, strips of 1 to 8 rows, every operator,
// refinements, offsets, and each Huffman table and one of the file's own.
func TestText(t *testing.T) {
	r := rand.New(rand.NewPCG(11, 12))
	for i := range 512 {
		s := page(120, 90)
		want := blank(120, 90)

		// Two dictionaries, so that the numbers go on from one to the next.
		huffman := i&1 != 0
		var symbols []*bitmap
		s.segment(1, segTable, tableSegment(customTable))
		for n := range 2 {
			d := dictSegment{classes: glyphs(r, 1+r.IntN(3)), collective: r.IntN(3)}
			d.huffman = huffman
			d.pixels = *nominal(r.IntN(4))
			d.tables = [4]int{pick(r, 4, 5, 0), pick(r, 2, 3, 0), pick(r, 1, 0), pick(r, 1, 0)}
			d.deltaHeight, d.deltaWidth, d.bitmapSize = tableOf(d.tables[0]), tableOf(d.tables[1]), tableOf(d.tables[2])
			d.instances = tableOf(d.tables[3])
			data, _ := d.encode()
			refs := []uint32{}
			for _, n := range d.tables {
				if huffman && n == 0 {
					refs = append(refs, 1)
				}
			}
			s.segment(uint32(2+n), segSymbols, data, refs...)
			symbols = append(symbols, bitmapsOf(d.classes)...)
		}

		x := textSegment{w: 100, h: 80, x: 7, y: 3, region: operator(r.IntN(5)), black: i&2 != 0}
		x.huffman, x.refine = huffman, i&4 != 0
		x.logStrips = uint(i >> 3 & 3)
		x.corner = corner(i >> 5 & 3)
		x.transposed = i&128 != 0
		x.op = operator(r.IntN(4))
		x.offset = int64(r.IntN(32) - 16)
		x.symbols = symbols
		x.refineWith = refinement{template: r.IntN(2), at: []point{{-1, -1}, {-1, -1}}}
		if r.IntN(2) == 0 {
			x.refineWith.at = []point{places(r, 1)[0], {int8(r.IntN(9) - 4), int8(r.IntN(9) - 4)}}
		}
		x.tables = [8]int{pick(r, 6, 7, 0), pick(r, 8, 9, 10, 0), pick(r, 11, 12, 13, 0),
			pick(r, 14, 15, 0), pick(r, 14, 15, 0), pick(r, 14, 15, 0), pick(r, 14, 15, 0), pick(r, 1, 0)}
		if !x.refine {
			// Those of refinements are 0 then.
			copy(x.tables[3:], []int{14, 14, 14, 14, 1})
		}
		refs := []uint32{2, 3}
		for k, to := range []**huffTable{&x.firstS, &x.deltaS, &x.deltaT, &x.refineW, &x.refineH, &x.refineX, &x.refineY, &x.refineSize} {
			*to = tableOf(x.tables[k])
			if huffman && x.tables[k] == 0 {
				refs = append(refs, 1)
			}
		}
		x.strips = randomText(r, &x.textCoding, x.w, x.h)
		if huffman && x.tables[2] != 0 {
			// Tables 11 to 13 begin at 1.
			for k := range x.strips {
				x.strips[k].dt++
			}
		}
		s.segment(4, segText, x.encode(), refs...)
		b := blank(x.w, x.h)
		if x.black {
			b.blacken()
		}
		drawText(b, &x.textCoding, x.strips)
		plainDraw(want, b, x.x, x.y, x.region)
		check(t, fmt.Sprint("text ", i), s, want)
	}
}

// TestStandardTables compares the tables and the codes made of them with
// those that Annex B lists: the number of the table, the kind of line,
// its value, the lengths of its code and of the bits after it, and the
// code.
func TestStandardTables(t *testing.T) {
	text, err := os.ReadFile("testdata/annex-b.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := map[int]int{}
	for line := range strings.Lines(string(text)) {
		var n, low, prefix, bits int
		var kind, code string
		if _, err := fmt.Sscan(line, &n, &kind, &low, &prefix, &bits, &code); err != nil {
			t.Fatal(err)
		}
		lines[n]++
		found := false
		for i, l := range standardTable(n).lines {
			if l.oob != (kind == "oob") || !l.oob && (l.low != int64(low) || l.downward != (kind == "down")) {
				continue
			}
			w := &bitWriter{}
			w.prefix(standardTable(n).code, i)
			v := &bitWriter{}
			v.code(code)
			found = int(l.prefix) == prefix && int(l.bits) == bits && bytes.Equal(w.out, v.out) && w.n == v.n && len(code) == prefix
		}
		if !found {
			t.Errorf("not in the table: %s", line)
		}
	}
	for n := 1; n <= 15; n++ {
		if lines[n] != len(standardTable(n).lines) {
			t.Errorf("table %d: %d lines, %d in the standard", n, len(standardTable(n).lines), lines[n])
		}
	}
}
