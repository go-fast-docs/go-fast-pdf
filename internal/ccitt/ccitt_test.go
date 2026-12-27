// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package ccitt

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readPBM reads a raw PBM: its width, height and rows, a 1 bit black.
func readPBM(t *testing.T, path string) (w, h int, bits []byte) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data[:20]))
	if fields[0] != "P4" {
		t.Fatal("not a raw PBM")
	}
	var n int
	for i, nl := 0, 0; i < len(data); i++ {
		if data[i] == '\n' {
			if nl++; nl == 2 {
				n = i + 1
				break
			}
		}
	}
	if err := json.Unmarshal([]byte("["+fields[1]+","+fields[2]+"]"), &[]*int{&w, &h}); err != nil {
		t.Fatal(err)
	}
	return w, h, data[n:]
}

// The data coded by libtiff in each way a PDF can give it decodes to
// the image it was coded from.
func TestDecode(t *testing.T) {
	w, h, want := readPBM(t, "testdata/image.pbm")
	names, _ := filepath.Glob("testdata/*.bin")
	if len(names) == 0 {
		t.Fatal("no test data")
	}
	for _, name := range names {
		base := strings.TrimSuffix(name, ".bin")
		t.Run(filepath.Base(base), func(t *testing.T) {
			data, _ := os.ReadFile(name)
			raw, _ := os.ReadFile(base + ".json")
			var p Params
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			if p.Columns != w {
				t.Fatalf("columns %d, image %d", p.Columns, w)
			}
			got, n, err := Decode(data, p, h)
			if err != nil || n != h {
				t.Fatalf("%d rows of %d: %v", n, h, err)
			}
			// libtiff codes the runs of 0 bits as white, and the image
			// was written with 0 bits for its black: read with BlackIs1,
			// a 1 bit is the image's white, which a PBM writes as 0.
			for i := range got {
				got[i] ^= 0xFF
			}
			stride := (w + 7) / 8
			for y := range h {
				g, e := got[y*stride:(y+1)*stride], want[y*stride:(y+1)*stride]
				// The bits past the width are not part of the image.
				last := byte(0xFF) << (stride*8 - w)
				if !bytes.Equal(g[:stride-1], e[:stride-1]) || g[stride-1]&last != e[stride-1]&last {
					t.Fatalf("row %d:\n got %08b\nwant %08b", y, g, e)
				}
			}
		})
	}
}

// No code is the start of another that can be read in its place.
func TestCodes(t *testing.T) {
	for name, set := range map[string][]runCode{
		"white": append(append([]runCode{}, whiteCodes...), longCodes...),
		"black": append(append([]runCode{}, blackCodes...), longCodes...),
		"modes": modeCodes,
	} {
		for i, a := range set {
			for j, b := range set {
				if i != j && strings.HasPrefix(b.bits, a.bits) {
					t.Errorf("%s: %s (%d) starts %s (%d)", name, a.bits, a.run, b.bits, b.run)
				}
			}
		}
	}
}

// Data that ends early gives the rows it holds, the rest white; damaged
// data stops at the damage.
func TestShortAndDamaged(t *testing.T) {
	w, h, _ := readPBM(t, "testdata/image.pbm")
	data, _ := os.ReadFile("testdata/g4.bin")
	p := Params{K: -1, Columns: w, BlackIs1: true}
	full, _, _ := Decode(data, p, h)
	stride := (w + 7) / 8

	got, n, err := Decode(data[:len(data)/2], p, h)
	if n == 0 || n >= h || len(got) != h*stride {
		t.Errorf("half the data: %d rows, %d bytes, %v", n, len(got), err)
	}
	// The rows before the last one decoded are as in the whole image;
	// the rows after it are white (0 with BlackIs1).
	if !bytes.Equal(got[:(n-1)*stride], full[:(n-1)*stride]) {
		t.Error("the rows decoded differ from the whole image's")
	}
	if bytes.Count(got[(n+1)*stride:], []byte{0}) != (h-n-1)*stride {
		t.Error("the rows not decoded are not white")
	}

	bad := append([]byte{}, data...)
	for i := len(bad) / 3; i < len(bad)/3+8; i++ {
		bad[i] = 0 // a run of zeros: no code
	}
	if _, n, err := Decode(bad, p, h); err != ErrDamaged || n >= h {
		t.Errorf("damaged data: %d rows, %v", n, err)
	}
	if _, _, err := Decode(nil, p, h); err != ErrDamaged {
		t.Errorf("no data: %v", err)
	}
	if _, _, err := Decode(data, Params{K: -1, Columns: MaxColumns + 1}, 1); err != ErrDamaged {
		t.Errorf("too wide: %v", err)
	}
}

// A row has at most two changes for each of its pixels: runs of no pixels
// take it no further, and kept without a bound they made a few KB of
// compressed data take 11 bytes of memory for each byte decoded.
func TestRunsOfNoPixels(t *testing.T) {
	// coded packs codes written as 0 and 1.
	coded := func(codes string) []byte {
		out := make([]byte, (len(codes)+7)/8)
		for i := range codes {
			out[i/8] |= (codes[i] - '0') << (7 - i%8)
		}
		return out
	}
	const white0, black0, white1, black1, white8 = "00110101", "0000110111", "000111", "010", "10011"
	const horizontal = "001"
	pair := white0 + black0
	for _, c := range []struct {
		name, codes string
		k           int
		want        byte // the row of 8 pixels, a 1 bit black; 0 where it is damaged
	}{
		{"a change at each pixel", strings.Repeat(white1+black1, 4), 0, 0b01010101},
		{"a change at each pixel, black first", white0 + strings.Repeat(black1+white1, 4), 0, 0b10101010},
		{"a run of none before each pixel", strings.Repeat(pair+white1+black1, 4), 0, 0b01010101},
		{"runs of none without end", strings.Repeat(pair, 1000) + white1 + black1 + white8, 0, 0},
		{"pairs of none", strings.Repeat(horizontal+pair, 2) + horizontal + white1 + black1 + "1", -1, 0b01000000},
		{"pairs of none without end", strings.Repeat(horizontal+pair, 1000) + horizontal + white1 + black1 + "1", -1, 0},
	} {
		out, n, err := Decode(coded(c.codes), Params{K: c.k, Columns: 8, BlackIs1: true}, 1)
		if c.want != 0 && (err != nil || n != 1 || out[0] != c.want) || c.want == 0 && err != ErrDamaged {
			t.Errorf("%s: %d rows, %08b, %v", c.name, n, out, err)
		}
		d := decoder{r: reader{data: coded(c.codes)}, cols: 8}
		var cur []int
		if c.k == 0 {
			cur, _ = d.row1D(nil)
		} else {
			cur, _ = d.row2D([]int{8, 8, 8}, nil)
		}
		if len(cur) > 2*8+6 {
			t.Errorf("%s: %d changes in a row of 8 pixels", c.name, len(cur))
		}
	}
}

func FuzzDecode(f *testing.F) {
	names, _ := filepath.Glob("testdata/*.bin")
	for _, name := range names {
		data, _ := os.ReadFile(name)
		f.Add(data, -1, 203, false)
		f.Add(data, 0, 203, true)
		f.Add(data, 4, 203, false)
	}
	f.Fuzz(func(t *testing.T, data []byte, k, cols int, align bool) {
		if cols <= 0 || cols > 4096 {
			return
		}
		const rows = 64
		out, n, _ := Decode(data, Params{K: k, Columns: cols, EncodedByteAlign: align, EndOfBlock: true}, rows)
		if len(out) != rows*((cols+7)/8) || n < 0 || n > rows {
			t.Fatalf("%d bytes, %d rows", len(out), n)
		}
	})
}

// The place of the reader is counted in bits, and the bits of 256 MiB of
// data are more than an int of 32 bits counts: the count is of 64 bits,
// so that the end of the data is told on any system.
func TestBitPositionPast32Bits(t *testing.T) {
	r := reader{data: []byte{0xFF, 0xFF}}
	r.pos = 1 << 32
	if !r.done() || !r.over() {
		t.Error("a place past the data is not past it")
	}
	if got := r.peek(8); got != 0 {
		t.Errorf("bits past the data: %#x", got)
	}
	r.pos = 8
	r.skip(4)
	r.align()
	if r.pos != 16 || !r.done() || r.over() {
		t.Errorf("at bit %d", r.pos)
	}
}

// Block decodes one block of Group 4 after another from the same data,
// with and without the code for the end, into wider rows, and is given up
// when it is asked to.
func TestBlock(t *testing.T) {
	w, h, image := readPBM(t, "testdata/image.pbm")
	data, err := os.ReadFile("testdata/g4.bin")
	if err != nil {
		t.Fatal(err)
	}
	const stride = 32
	// The image was coded with its black as white: see TestDecode.
	want := make([]byte, stride*h)
	for y := range h {
		row := want[y*stride:][:stride]
		for i, v := range image[y*((w+7)/8):][:(w+7)/8] {
			row[i] = ^v
		}
		row[w/8] &= 0xFF << (8 - w%8)
	}
	var b Blocks // one for all: what one block leaves does not change the next
	for _, c := range []struct {
		data       []byte
		rows, used int
		damaged    bool
	}{
		{append(bytes.Clone(data), data...), h, len(data), false},
		{data, h, len(data), false},
		{data, h + 1, len(data), true},
		{data[:len(data)-3], h, len(data) - 3, false}, // without the end
		{data[:len(data)/2], h, -1, true},
	} {
		dst := make([]byte, stride*c.rows)
		n, used, err := b.Block(dst, stride, w, c.rows, c.data, nil)
		if errors.Is(err, ErrDamaged) != c.damaged || !c.damaged && n != c.rows {
			t.Errorf("%d rows of %d, %v", n, c.rows, err)
		}
		if c.used >= 0 && used != c.used {
			t.Errorf("%d bytes used, want %d", used, c.used)
		}
		if n > h || !bytes.Equal(dst[:n*stride], want[:n*stride]) {
			t.Errorf("other pixels in %d rows", n)
		}
	}
	stop := errors.New("stop")
	if n, _, err := b.Block(make([]byte, stride*h), stride, w, h, data, func(int64) error { return stop }); n != 0 || err != stop {
		t.Errorf("not stopped: %d rows, %v", n, err)
	}
	var told int64
	if _, _, err := b.Block(make([]byte, stride*h), stride, w, h, data, func(n int64) error { told += n; return nil }); err != nil || told != int64(h*(w+rowCost)) {
		t.Errorf("told of %d pixels, %v", told, err)
	}
}

// TestMostChanges: the lists of Blocks are not longer than it says, for
// data that codes as many changes as there can be.
func TestMostChanges(t *testing.T) {
	const w = 1000
	for _, n := range []int{0, 1, 100, 400, 3000} {
		// Horizontal modes of two runs of no pixels: 001, 00110101 and
		// 0000110111.
		var data []byte
		bits := 0
		for range n * 8 / 21 {
			for _, c := range "001001101010000110111" {
				if bits%8 == 0 {
					data = append(data, 0)
				}
				data[bits/8] |= byte(c-'0') << (7 - bits%8)
				bits++
			}
		}
		var b Blocks
		if _, _, err := b.Block(make([]byte, w), w/8, w, 8, data, nil); !errors.Is(err, ErrDamaged) {
			t.Errorf("%d bytes: %v", n, err)
		}
		if most := MostChanges(w, len(data)); len(b.ref) > most || len(b.cur) > most {
			t.Errorf("%d bytes: lists of %d and %d, at most %d", n, len(b.ref), len(b.cur), most)
		}
	}
}
