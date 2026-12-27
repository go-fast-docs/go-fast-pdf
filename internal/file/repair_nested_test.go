// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// nestedBeforeARun is a file read by scanning with more headers than
// are kept, then nested objects that each open a string, the
// parentheses that close them, and a long run with no header.
func nestedBeforeARun(headers, nested, run int) []byte {
	var b strings.Builder
	for range headers {
		b.WriteString("7 0 obj\n")
	}
	for i := range nested {
		fmt.Fprintf(&b, "%d 0 obj (", 100+i)
	}
	b.WriteString(strings.Repeat(")", nested))
	b.WriteString(strings.Repeat("x", run))
	return noXRef(b.String())
}

// Whether an object that closes past the next header ends there as an
// object does was asked of the scan, as where the next header after
// that place begins: past the headers kept, a search of the file as
// far as the next header. Objects nested in one another, each closing
// one byte after the other before a long run with no header, cost that
// run each: one object read searched 194 times the size of a file of
// 1.6 MB, and 1,083 times that of one of 11.6 MB. Whether a header
// begins at a place is read there.
func TestNestedObjectsBeforeARunWithNoHeader(t *testing.T) {
	data := nestedBeforeARun(70000, 1500, 1<<20)
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	s := &f.rec.scan
	if s.all {
		t.Fatalf("every header of the file is kept (%d): the test needs more", len(s.small))
	}
	before := s.searched.Load()
	// It closes before the run, which is no end of an object: it is
	// read as far as the next header, an empty string.
	if got := f.Object(100 + 1400); got.Kind != syntax.String || len(got.Data) != 0 {
		t.Errorf("object 1500 is %v", got)
	}
	// The objects before it are looked at in file order, each as far as
	// the next header: one search of the file. And the run once.
	if got, most := s.searched.Load()-before, int64(2*len(data)); got > most {
		t.Errorf("one object read: %d bytes searched for headers in a file of %d (%.1f times), want at most %d", got, len(data), float64(got)/float64(len(data)), most)
	}
	for i := range 1500 {
		f.Object(int64(100 + i))
	}
	if got, most := s.searched.Load(), int64(3*len(data)); got > most {
		t.Errorf("every object read: %d bytes searched for headers in a file of %d, want at most %d", got, len(data), most)
	}
}

// Looking for where the objects of a scanned file close is given up
// when the reader's function says so: the search of the file for a
// header past those kept, and the look at the objects in file order.
// Nothing is kept of it, and the next reader has the object.
func TestLookingForWhereObjectsCloseIsGivenUp(t *testing.T) {
	data := nestedBeforeARun(70000, 1500, 1<<20)
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	const num = 100 + 1400
	errGone := errors.New("given up")
	want := f.View().Object(num)
	if want.Kind != syntax.String {
		t.Fatalf("object %d is %v", num, want)
	}
	for _, after := range []int{0, 1, 5, 20} {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		v, calls := f.View(), 0
		v.StopBy(stopFunc(func() error {
			if calls++; calls > after {
				return errGone
			}
			return nil
		}))
		searched := f.rec.scan.searched.Load()
		got := v.Object(num)
		if !v.GaveUp() || !got.IsNull() {
			t.Errorf("given up at call %d: the reader gave up: %v, and has %v", after+1, v.GaveUp(), got)
		}
		if calls > after+1 {
			t.Errorf("given up at call %d: asked %d times; want none after it said so", after+1, calls)
		}
		// What was searched until then: far from the whole of it.
		if got := f.rec.scan.searched.Load() - searched; got > int64(len(data))/2 {
			t.Errorf("given up at call %d: %d bytes searched of %d", after+1, got, len(data))
		}
		next := f.View()
		if got := next.Object(num); next.GaveUp() || got.Kind != want.Kind || string(got.Data) != string(want.Data) {
			t.Errorf("given up at call %d: the next reader gave up: %v, and has %v, want %v", after+1, next.GaveUp(), got, want)
		}
	}
}
