// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"testing"
)

// wrongPages is a file whose page tree root, object 2, is at a wrong
// offset in the table, with streams object streams that each decode to
// each bytes: the scan for object 2 decodes them all.
func wrongPages(streams, each int) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	offs := map[int]int{}
	obj := func(n int, s string) { offs[n] = b.Len(); fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, s) }
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] >>")
	var z bytes.Buffer
	w, _ := zlib.NewWriterLevel(&z, 9)
	w.Write([]byte("1000 0 "))
	w.Write(make([]byte, each))
	w.Close()
	for i := range streams {
		obj(10+i, fmt.Sprintf("<< /Type /ObjStm /N 1 /First 7 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", z.Len(), z.String()))
	}
	size := 10 + streams
	table := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for n := 1; n < size; n++ {
		o, ok := offs[n]
		switch {
		case !ok:
			b.WriteString("0000000000 65535 f \n")
			continue
		case n == 2:
			o += 3 // inside the header: the object is not there
		}
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", size, table)
	return b.Bytes()
}

// The page tree is read at the end of the opening. It was read after the
// stop of the opening was let go: the scan that a page tree object at a
// wrong offset sets off, and the object streams it decodes, did not ask
// it, and a deadline of 1 ms ended the opening after 57 ms. The stop is
// asked there, and before each object stream that a scan decodes.
func TestOpeningStopsWhileThePageTreeIsRead(t *testing.T) {
	data := wrongPages(20, 64<<10)
	f, err := Open(data, Limits{})
	if err != nil || len(f.Pages()) != 1 {
		t.Fatalf("the file without a stop: %v, %v", f, err)
	}
	gaveUp := errors.New("given up")
	for _, after := range []int{0, 1, 5} {
		calls := 0
		f, err := OpenStop(data, Limits{}, "", nil, func() error {
			if calls++; calls > after {
				return gaveUp
			}
			return nil
		})
		if f != nil || !errors.Is(err, gaveUp) {
			t.Errorf("given up at call %d: opened %v, error %v, asked %d times; want the error of the stop", after+1, f != nil, err, calls)
		}
		if calls != after+1 {
			t.Errorf("given up at call %d: asked %d times", after+1, calls)
		}
	}
}
