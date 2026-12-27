// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"math/bits"
	"testing"
)

// wrongIndexDoc is a file with a cross-reference stream and one object
// stream, object 5, that holds n objects numbered from 100: strings
// that say their number. index gives the index that the
// cross-reference stream states for the object that is at index i.
func wrongIndexDoc(n int, index func(i int) int) []byte {
	var out bytes.Buffer
	offs := map[int]int{}
	obj := func(num int, body string) {
		offs[num] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	out.WriteString("%PDF-1.5\n")
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>")
	obj(4, "<< /Length 2 >>\nstream\nBT\nendstream")
	var header, body bytes.Buffer
	for i := range n {
		fmt.Fprintf(&header, "%d %d ", 100+i, body.Len())
		fmt.Fprintf(&body, "(object %d) ", 100+i)
	}
	obj(5, fmt.Sprintf("<< /Type /ObjStm /N %d /First %d /Length %d >>\nstream\n%s%s\nendstream", n, header.Len(), header.Len()+body.Len(), header.Bytes(), body.Bytes()))
	// Rows of one byte of type, four of offset or stream number, two of
	// generation or index.
	var rows bytes.Buffer
	row := func(typ, a, b int) {
		rows.Write([]byte{byte(typ), byte(a >> 24), byte(a >> 16), byte(a >> 8), byte(a), byte(b >> 8), byte(b)})
	}
	row(0, 0, 0)
	for num := 1; num <= 5; num++ {
		row(1, offs[num], 0)
	}
	row(1, out.Len(), 0) // object 6, the cross-reference stream itself
	for i := range n {
		row(2, 5, index(i))
	}
	xref := out.Len()
	obj(6, fmt.Sprintf("<< /Type /XRef /Size %d /W [1 4 2] /Index [0 7 100 %d] /Root 1 0 R /Length %d >>\nstream\n%s\nendstream", 100+n, n, rows.Len(), rows.Bytes()))
	fmt.Fprintf(&out, "startxref\n%d\n%%%%EOF\n", xref)
	return out.Bytes()
}

// The cross-reference data says at which index of its object stream an
// object is. When the stream has another object there, or none, the
// object is found by its number in the stream's header. That was a walk
// through the header for every object, objects squared for a stream of
// many, and nothing said that the index was wrong.
func TestObjectStreamWithWrongIndexes(t *testing.T) {
	for _, c := range []struct {
		name  string
		index func(i, n int) int
		moved bool
	}{
		{"right", func(i, n int) int { return i }, false},
		{"each the next object's", func(i, n int) int { return (i + 1) % n }, true},
		{"reversed", func(i, n int) int { return n - 1 - i }, true},
		{"past the end", func(i, n int) int { return 65535 }, true},
	} {
		for _, n := range []int{1000, 4000, 16000} {
			f := open(t, wrongIndexDoc(n, func(i int) int { return c.index(i, n) }))
			// From the last to the first: the walk was longest for the last.
			for i := n - 1; i >= 0; i-- {
				if got, want := string(f.Object(int64(100+i)).Data), fmt.Sprintf("object %d", 100+i); got != want {
					t.Fatalf("%s, %d objects: object %d is %q, want %q", c.name, n, 100+i, got, want)
				}
			}
			s := f.stms.stms[5]
			if s == nil {
				t.Fatalf("%s, %d objects: the object stream is not kept", c.name, n)
			}
			probes, most := s.probes.Load(), int64(n)*int64(bits.Len(uint(n))+1)
			switch {
			case !c.moved && (probes != 0 || s.byNum != nil):
				t.Errorf("%s, %d objects: %d entries of the header looked at, want none", c.name, n, probes)
			case c.moved && probes > most:
				t.Errorf("%s, %d objects: %d entries of the header looked at to find them, want at most %d", c.name, n, probes, most)
			}
			got := repairs(t, f)
			switch {
			case !c.moved && len(got) != 0:
				t.Errorf("%s, %d objects: input.repaired %q", c.name, n, got)
			case c.moved && (len(got) != 1 || got[0] != movedInStm.Message):
				t.Errorf("%s, %d objects: input.repaired %q, want %q", c.name, n, got, movedInStm.Message)
			}
		}
	}
}

// Of two entries of the header with one number, the first is the
// object, as it was when the header was walked.
func TestObjectStreamFindTakesTheFirst(t *testing.T) {
	s := &objStm{nums: []int64{7, 3, 7, 3, 9, 7}}
	for num, want := range map[int64]int{7: 0, 3: 1, 9: 4, 8: -1, 0: -1} {
		if got := s.find(num); got != want {
			t.Errorf("find(%d) = %d, want %d", num, got, want)
		}
	}
}
