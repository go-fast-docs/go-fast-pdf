// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xps

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/extract"
	"github.com/go-fast-docs/go-fast-pdf/internal/font"
	"github.com/go-fast-docs/go-fast-pdf/internal/xpstest"
)

// overlappingTTC returns a font collection of n faces that all have one
// table directory, whose hmtx, vmtx and cmap tables are one region of
// blob bytes: tables that overlap, each as long as the region. The cmap
// is a format 12 subtable whose groups fill the region.
func overlappingTTC(n, blob int) []byte {
	be16 := func(b []byte, v int) []byte { return binary.BigEndian.AppendUint16(b, uint16(v)) }
	be32 := func(b []byte, v int) []byte { return binary.BigEndian.AppendUint32(b, uint32(v)) }
	const tables = 7
	dir := 12 + 4*n
	at := dir + 12 + 16*tables
	head := make([]byte, 54)
	binary.BigEndian.PutUint16(head[18:], 1000)
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint16(hhea[4:], 800)
	binary.BigEndian.PutUint16(hhea[6:], 0x10000-200)
	binary.BigEndian.PutUint16(hhea[34:], 0xFFFF)
	maxp := make([]byte, 6)
	binary.BigEndian.PutUint16(maxp[4:], 0xFFFF)
	vhea := append([]byte(nil), hhea...)
	region := make([]byte, blob)
	cmap := be16(be16(nil, 0), 1)
	cmap = be32(be16(be16(cmap, 3), 10), 12)
	cmap = be16(be16(cmap, 12), 0)
	cmap = be32(be32(cmap, blob-12), 0)
	cmap = be32(cmap, (blob-28)/12)
	copy(region, cmap)

	out := []byte("ttcf\x00\x01\x00\x00")
	out = be32(out, n)
	for range n {
		out = be32(out, dir)
	}
	out = be32(out, 0x00010000)
	out = be16(be16(be16(be16(out, tables), 0), 0), 0)
	record := func(tag string, off, length int) {
		out = append(out, tag...)
		out = be32(be32(be32(out, 0), off), length)
	}
	small := [][]byte{head, hhea, maxp, vhea}
	off := at
	for i, tag := range []string{"head", "hhea", "maxp", "vhea"} {
		record(tag, off, len(small[i]))
		off += len(small[i])
	}
	for _, tag := range []string{"hmtx", "vmtx", "cmap"} {
		record(tag, off, blob)
	}
	for _, t := range small {
		out = append(out, t...)
	}
	return append(out, region...)
}

func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// TestFacesCounted: what a face keeps is counted against the bound on
// the fonts a document keeps, and is no more than what it reads. A
// collection of 64 faces whose tables overlap in one region of 1 MiB
// held 3 MiB for each face, uncounted: 192 MiB for a program of 1 MiB.
// Now a face keeps its advances as far as the program says it has them
// and its cmap subtable as far as its groups reach, and the faces past
// the bound (8 MiB here) are left out, with their count on the page.
func TestFacesCounted(t *testing.T) {
	b := Bounds()
	b.Bytes = 8 << 20
	defer SetFontBounds(b)()
	const faces = 64
	var body strings.Builder
	for k := range faces {
		body.WriteString(strings.Replace(xpstest.Glyphs(96, float64(20+12*k), 10, "a", ""), xpstest.FontName, fmt.Sprintf("/Resources/c.ttc#%d", k), 1))
	}
	pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, body.String()))
	pkg.Add("Resources/c.ttc", overlappingTTC(faces, 1<<20))
	data := pkg.Bytes()

	before := heapInUse()
	d, err := Open(bytes.NewReader(data), int64(len(data)), Limits{MaxDecodedBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	var w Worker
	var res extract.Result
	var info PageInfo
	if err := d.ReadPage(0, extract.Options{Use: func(*extract.Content) {}}, &res, &w, &info, false); err != nil {
		t.Fatal(err)
	}
	w = Worker{}
	res, info.Asks = extract.Result{}, nil
	held := int64(heapInUse()) - int64(before)
	runtime.KeepAlive(d)
	kept := 0
	for _, e := range d.fonts.faces {
		if e.kept {
			kept++
			if c := e.face.Bytes(); c > 2<<20 {
				t.Errorf("a face keeps %d bytes", c)
			}
		}
	}
	if d.fonts.bytes > b.Bytes || kept == 0 || kept == faces || info.FontsCut != faces-kept {
		t.Fatalf("%d bytes counted, %d faces kept, %d left out", d.fonts.bytes, kept, info.FontsCut)
	}
	// What the document holds is what it counts, and some for the rest
	// of the document.
	if held > d.fonts.bytes+(2<<20) {
		t.Errorf("the document holds %d bytes, of which %d are counted", held, d.fonts.bytes)
	}
}

// TestLongProgram: a program longer than font.MaxFaceBytes is read as far
// as that, and a face of it is used only when every table the face
// reads lies there: it is then the face of the whole program. One with a
// table past it is left out, and counted on the page.
func TestLongProgram(t *testing.T) {
	prog := xpstest.Font(nil)
	long := append(append([]byte(nil), prog...), make([]byte, font.MaxFaceBytes)...)
	// The same program with its hmtx table moved past MaxFaceBytes.
	moved := append([]byte(nil), long...)
	n := int(binary.BigEndian.Uint16(moved[4:]))
	for i := range n {
		rec := 12 + 16*i
		if string(moved[rec:rec+4]) != "hmtx" {
			continue
		}
		off := int(binary.BigEndian.Uint32(moved[rec+8:]))
		length := int(binary.BigEndian.Uint32(moved[rec+12:]))
		to := len(moved) - length
		copy(moved[to:], moved[off:off+length])
		binary.BigEndian.PutUint32(moved[rec+8:], uint32(to))
	}
	for _, c := range []struct {
		name string
		prog []byte
		cut  int
	}{
		{"tables at the start", long, 0},
		{"a table past the bound", moved, 1},
	} {
		page := strings.Replace(xpstest.Glyphs(96, 120, 16, "Some text.", ""), xpstest.FontName, "/Resources/long.ttf", 1)
		pkg := xpstest.Document(xpstest.XPS, xpstest.Page(xpstest.XPS, 816, 1056, page))
		pkg.Add("Resources/long.ttf", c.prog)
		got := read(t, pkg)
		if got.info.FontsCut != c.cut || got.text != "Some text." {
			t.Errorf("%s: %d fonts left out, text %q", c.name, got.info.FontsCut, got.text)
		}
		if len(got.info.Fonts) != 1 || got.info.Fonts[0].Bytes != int64(font.MaxFaceBytes)+1 {
			t.Errorf("%s: fonts %+v", c.name, got.info.Fonts)
		}
	}
}
