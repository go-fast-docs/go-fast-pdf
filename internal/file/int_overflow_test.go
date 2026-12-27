// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/pdftest"
)

// The filters that tell "more than the limit" by one byte more did so
// with limit+1, and the greatest integer, which is what no limit is, has
// no successor: the sum is a negative number, every stream was "over",
// and the cut to the limit was a slice out of range.
func TestFiltersWithTheGreatestLimit(t *testing.T) {
	const limit = math.MaxInt64
	if got, err := asciiHexDecode(nil, []byte("4142>"), limit); err != nil || string(got) != "AB" {
		t.Errorf("ASCIIHexDecode: %q, %v", got, err)
	}
	if got, err := ascii85Decode(nil, []byte("87cURD]i,\"Ebo80~>"), limit); err != nil || string(got) != "Hello World!" {
		t.Errorf("ASCII85Decode: %q, %v", got, err)
	}
	if got, err := runLengthDecode(nil, []byte{2, 'B', 'T', ' ', 0x80}, limit); err != nil || string(got) != "BT " {
		t.Errorf("RunLengthDecode: %q, %v", got, err)
	}
	if got, err := lzwDecode(nil, lzwCodes(256, 'a', 'b', 257), limit, true); err != nil || string(got) != "ab" {
		t.Errorf("LZWDecode: %q, %v", got, err)
	}
}

// An offset in the header of an object stream that is more than 32 bits
// hold was cut to them: 4294967296 was 0, and the object was read where
// the first object of the stream is. It is past the stream.
func TestObjectStreamOffsetPast32Bits(t *testing.T) {
	for _, off := range []int64{4294967296, 4294967296 + 4, 2147483648, math.MaxInt64} {
		header := fmt.Sprintf("7 0 8 %d ", off)
		body := header + "(the first) (the second)"
		data := noXRef(fmt.Sprintf("14 0 obj\n<< /Type /ObjStm /N 2 /First %d /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(header), len(body), body))
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if got := string(f.Object(7).Data); got != "the first" {
			t.Errorf("offset %d: object 7 is %q", off, got)
		}
		if v := f.Object(8); !v.IsNull() {
			t.Errorf("offset %d: object 8, which the header puts past the stream, is %v", off, v)
		}
		said := false
		for _, w := range f.Warnings() {
			said = said || strings.Contains(w.Message, "object 8 lies outside its object stream")
		}
		if !said {
			t.Errorf("offset %d: nothing says that object 8 lies outside its object stream: %v", off, f.Warnings())
		}
	}
}

// A generation number that is more than 16 bits hold is the greatest
// they hold, in a table as in a reference: cut to them, 65536 was 0.
func TestGenerationPast16Bits(t *testing.T) {
	for in, want := range map[int64]uint16{0: 0, 7: 7, 65535: 65535, 65536: 65535, 1 << 40: 65535, -1: 0} {
		if got := generation(in); got != want {
			t.Errorf("generation(%d) = %d, want %d", in, got, want)
		}
	}
	b := pdftest.Doc(pdftest.DocOptions{}, pdftest.PageSpec{Content: "BT (x) Tj ET"})
	data := []byte(strings.Replace(string(b.Bytes()), " 00000 n", " 65536 n", 1))
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range f.xref {
		found = found || e.kind == entryOffset && e.gen == 65535
	}
	if !found {
		t.Error("no entry of the table has generation 65535 for one written 65536")
	}
}
