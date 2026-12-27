// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
)

// besideTheTable is a file whose cross-reference table is right about
// the objects it names and does not name the others: n objects numbered
// from 1000, and object 900, which root says is the catalog when it is
// set, and which the page has as its content otherwise.
func besideTheTable(n int, root bool) []byte {
	var b bytes.Buffer
	var offs []int
	b.WriteString("%PDF-1.7\n")
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	catalog, contents := "<< /Type /Catalog /Pages 2 0 R >>", "900 0 R"
	if root {
		contents = "4 0 R"
	}
	obj("1 0 obj\n" + catalog + "\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents " + contents + " >>\nendobj\n")
	obj("4 0 obj\n<< /Length 9 >>\nstream\nBT (4) ET\nendstream\nendobj\n")
	if root {
		b.WriteString("900 0 obj\n" + catalog + "\nendobj\n")
	} else {
		b.WriteString("900 0 obj\n<< /Length 11 >>\nstream\nBT (900) ET\nendstream\nendobj\n")
	}
	for i := range n {
		fmt.Fprintf(&b, "%d 0 obj\n<< /Type /ObjStm /N 0 /First 0 /Length 0 >>\nstream\n\nendstream\nendobj\n", 1000+i)
	}
	table := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	rootRef := "1 0 R"
	if root {
		rootRef = "900 0 R"
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root %s >>\nstartxref\n%d\n%%%%EOF\n", rootRef, table)
	return b.Bytes()
}

// A file whose cross-reference data does not name an object that is
// needed is scanned for it, and its object streams are looked at. While
// the file is opened that scan was made with no look at the function
// given to OpenStop, and the error of the look at the object streams
// was dropped: a deadline did not end it. The function is asked, and
// its error is the error of the opening.
func TestScanForAnObjectIsStoppedWhileOpening(t *testing.T) {
	data := besideTheTable(3000, true)
	gaveUp := errors.New("given up")
	for _, after := range []int{0, 1, 2, 10, 40} {
		calls := 0
		f, err := OpenStop(data, Limits{}, "", nil, func() error {
			if calls++; calls > after {
				return gaveUp
			}
			return nil
		})
		if err != gaveUp || f != nil {
			t.Errorf("given up at call %d: file %v, error %v; want the error of the function", after+1, f != nil, err)
		}
		if calls != after+1 {
			t.Errorf("given up at call %d: asked %d times; want none after it said so", after+1, calls)
		}
	}
	calls := 0
	f, err := OpenStop(data, Limits{}, "", nil, func() error { calls++; return nil })
	if err != nil || len(f.Pages()) != 1 {
		t.Fatalf("not given up: %v", err)
	}
	if rebuilt, _ := f.Rebuilt(); rebuilt {
		t.Error("the file was read by scanning it as a whole; the test is of one read by its table")
	}
	// The scan for headers, twice, and the look at the object streams.
	if calls < 3000/64 {
		t.Errorf("not given up: asked %d times; want at least %d", calls, 3000/64)
	}
}

// After the file is opened the scan is set off by the reader that first
// needs an object the table does not name: a page. A page that is given
// up gives up the scan (StopBy); nothing of it is kept, and the next
// reader makes it.
func TestScanForAnObjectIsStoppedByItsReader(t *testing.T) {
	data := besideTheTable(3000, false)
	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if f.rec.built.Load() {
		t.Fatal("the scan was made while the file was opened; the test needs it later")
	}
	gaveUp := errors.New("given up")
	for _, after := range []int{0, 2, 40} {
		v, calls := f.View(), 0
		v.StopBy(stopFunc(func() error {
			if calls++; calls > after {
				return gaveUp
			}
			return nil
		}))
		if got := v.Object(900); !got.IsNull() || f.rec.built.Load() {
			t.Errorf("given up at call %d: object 900 is %v, the index kept: %v", after+1, got, f.rec.built.Load())
		}
		if calls != after+1 {
			t.Errorf("given up at call %d: asked %d times", after+1, calls)
		}
	}
	v := f.View()
	if got, err := v.Decode(v.Object(900), nil, 0); err != nil || string(got) != "BT (900) ET" {
		t.Errorf("the next reader: %q, %v", got, err)
	}
	if !f.rec.built.Load() {
		t.Error("the index of the next reader is not kept")
	}
}

// wrongInTheTable is a file whose cross-reference table names every
// object, and gives the content stream of its page, object 4, an
// offset that is three bytes off: the object is found by scanning.
// After it come n objects that the table does not name.
func wrongInTheTable(n int) []byte {
	var b bytes.Buffer
	var offs []int
	b.WriteString("%PDF-1.7\n")
	obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
	obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")
	obj("4 0 obj\n<< /Length 9 >>\nstream\nBT (4) ET\nendstream\nendobj\n")
	offs[3] += 3
	for i := range n {
		fmt.Fprintf(&b, "%d 0 obj\n<< /Type /ObjStm /N 0 /First 0 /Length 0 >>\nstream\n\nendstream\nendobj\n", 1000+i)
	}
	table := b.Len()
	b.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", table)
	return b.Bytes()
}

// An object that the table names at a wrong offset is kept for all the
// readers of the file once it is read. A reader that gave up the scan
// for it was told that the file does not have it, and that was kept:
// every reader after it had a null object, with no scan made and
// nothing given up. What is read through a view that was given up is
// not kept, and the view says that it was given up.
func TestObjectOfAScanGivenUpIsNotKept(t *testing.T) {
	data := wrongInTheTable(3000)
	gaveUp := errors.New("given up")
	for _, after := range []int{0, 2, 40} {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if f.rec.built.Load() {
			t.Fatal("the scan was made while the file was opened; the test needs it later")
		}
		v, calls := f.View(), 0
		v.StopBy(stopFunc(func() error {
			if calls++; calls > after {
				return gaveUp
			}
			return nil
		}))
		if got := v.Object(4); !got.IsNull() {
			t.Errorf("given up at call %d: object 4 is %v", after+1, got)
		}
		if !v.GaveUp() {
			t.Errorf("given up at call %d: the view does not say so", after+1)
		}
		if len(v.Warnings()) != 0 {
			t.Errorf("given up at call %d: the view says %v of an object it did not read", after+1, v.Warnings())
		}
		if f.objs[4].slot.Load() != nil {
			t.Errorf("given up at call %d: an object 4 is kept for the other readers", after+1)
		}
		// The view reads no object afterwards, and keeps none.
		f.objs[3].slot.Store(nil) // kept since the file was opened
		if got := v.Object(3); !got.IsNull() || f.objs[3].slot.Load() != nil {
			t.Errorf("given up at call %d: object 3 read after it is %v, kept: %v", after+1, got, f.objs[3].slot.Load() != nil)
		}
		next := f.View()
		if got, err := next.Decode(next.Object(4), nil, 0); err != nil || string(got) != "BT (4) ET" {
			t.Errorf("given up at call %d: the next reader has %q, %v; want the stream", after+1, got, err)
		}
		if next.GaveUp() || f.objs[4].slot.Load() == nil {
			t.Errorf("given up at call %d: the next reader gave up: %v; its object kept: %v", after+1, next.GaveUp(), f.objs[4].slot.Load() != nil)
		}
	}
}
