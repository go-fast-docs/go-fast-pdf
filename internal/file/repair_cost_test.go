// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// noXRef is a one-page file with no cross-reference data and no trailer,
// which can only be read by scanning it for its objects, followed by
// tail.
func noXRef(tail string) []byte {
	const content = "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET"
	return []byte("%PDF-1.7\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n" +
		fmt.Sprintf("4 0 obj\n<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content) +
		"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n" +
		tail)
}

// scanTimes is how many times the size of the files of these tests may
// be parsed, by the scan and by reading each of their objects once:
// twice for the passes of the scan over what they look at; once for
// looking at the objects before one that is not closed at the next
// header, each as far as that header; and pastTimes for parsing such
// objects past it. Their objects each say they are one thing the scan
// looks for, at most. It is no bound for every file: an object that
// says it is all four, and closes past the next header, is parsed for
// each (12.75 times the size of the file, for two of them around
// 20,000 others). The bound is on all that a scan parses and searches
// (scanWork, TestScanWorkIsBounded).
const scanTimes = 2 + 1 + pastTimes

// unclosed is n objects, numbered from 10, that each open a string and
// never close it, after the word that makes the scan look at them.
func unclosed(n int, word string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "%d 0 obj (%s\n", 10+i, word)
	}
	return b.String()
}

// A file with unusable cross-reference data is scanned for its objects.
// What the scan parsed then, a trailer dictionary after every "trailer",
// and every object that says it is a catalog, a cross-reference stream,
// an encryption dictionary or an object stream, it parsed as far as the
// parser went: a string that is opened and never closed runs to the end
// of the file, so a file of many such trailers or objects cost their
// number times its size (320 KB took seconds). A parse of the scan now
// ends where the next thing the scan found begins, and what the scan
// parses is within a few times the size of the file, whatever is in it.
func TestScanCostIsLinear(t *testing.T) {
	// How many times the size of the file may be parsed (scanTimes).
	// These files have something for one pass of the scan each, and
	// were parsed 1.0 times their size when an object ended at the next
	// header whatever it held; they are parsed 3.0 times their size
	// now that an object not closed there is looked at further.
	const passes = scanTimes
	for _, c := range []struct {
		name string
		tail func(n int) string
		ns   []int
	}{
		{"trailer(", func(n int) string { return strings.Repeat("trailer(", n) }, []int{7500, 15000, 30000}},
		{"trailer<", func(n int) string { return strings.Repeat("trailer<", n) }, []int{7500, 15000, 30000}},
		{"trailer/N(", func(n int) string { return strings.Repeat("trailer/N(", n) }, []int{7500, 15000, 30000}},
		{"trailer<<", func(n int) string { return strings.Repeat("trailer<<", n) }, []int{7500, 15000, 30000}},
		{"N 0 obj (/Catalog", func(n int) string { return unclosed(n, "/Catalog") }, []int{5000, 10000, 20000}},
		{"N 0 obj (/XRef", func(n int) string { return unclosed(n, "/XRef") }, []int{5000, 10000, 20000}},
		{"N 0 obj (/ObjStm", func(n int) string { return unclosed(n, "/ObjStm") }, []int{5000, 10000, 20000}},
		{"N 0 obj (/Standard", func(n int) string { return unclosed(n, "/Standard") }, []int{5000, 10000, 20000}},
		{"N 0 obj << /Type /XRef /W (", func(n int) string { return unclosed(n, "")[:0] + strings.Repeat("9 0 obj << /Type /XRef /W (\n", n) }, []int{5000, 10000, 20000}},
	} {
		for _, n := range c.ns {
			data := noXRef(c.tail(n))
			f, err := Open(data, Limits{})
			if err != nil {
				t.Fatalf("%d x %q: %v", n, c.name, err)
			}
			if rebuilt, _ := f.Rebuilt(); !rebuilt || len(f.Pages()) != 1 || content(t, f, 0) != "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET" {
				t.Errorf("%d x %q: rebuilt %v, %d pages; want the page read by scanning", n, c.name, rebuilt, len(f.Pages()))
			}
			if parsed, most := f.rec.scan.parsed.Load(), int64(passes*len(data)); parsed > most {
				t.Errorf("%d x %q: a file of %d bytes, and %d bytes parsed by the scan; want at most %d", n, c.name, len(data), parsed, most)
			}
		}
	}

	// A file with no catalog: every object is looked at for one, and the
	// file is refused.
	for _, n := range []int{5000, 10000, 20000} {
		data := []byte("%PDF-1.7\n" + unclosed(n, "/Other"))
		f := newFile(data, 0, DefaultLimits(), "", nil)
		if err := f.rebuild(); !errors.Is(err, gofastcore.ErrMalformed) {
			t.Fatalf("%d objects and no catalog: %v", n, err)
		}
		if parsed, most := f.rec.scan.parsed.Load(), int64(passes*len(data)); parsed > most {
			t.Errorf("%d objects and no catalog: a file of %d bytes, and %d bytes parsed by the scan; want at most %d", n, len(data), parsed, most)
		}
	}
}

// An object that the scan found is read as far as the next object, and
// no further: what was a string to the end of the file is a string to
// the next header.
func TestScannedObjectEndsAtTheNext(t *testing.T) {
	f, err := Open(noXRef("10 0 obj (never closed\n11 0 obj << /After (the unclosed string) >>\nendobj\n"), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(f.Object(10).Data); got != "never closed\n" {
		t.Errorf("object 10 is %q", got)
	}
	if got := string(f.Object(11).Get("After").Data); got != "the unclosed string" {
		t.Errorf("object 11 /After is %q", got)
	}
}

// A file read by its cross-reference data is not scanned: an object
// that is closed, and holds nothing that reads as a header, is closed
// before the next object wherever that is. An object that holds such
// text is read whole as it was: the places of the table, put in order
// for it, say where the next object begins
// (TestObjectsByTableEndAtTheNext).
func TestObjectByTableWithNoScan(t *testing.T) {
	f := open(t, doc(nil, "one").Bytes())
	for num := int64(1); num <= 5; num++ { // those the table names
		f.Object(num)
	}
	if got := f.rec.scan.work(); got != 0 || f.rec.scanned.Load() {
		t.Errorf("a file of sound objects: scanned %v, %d bytes counted for a scan", f.rec.scanned.Load(), got)
	}
	b := doc(nil, "one")
	n := b.Add("(a string that holds 5 0 obj in it)")
	f = open(t, b.Bytes())
	if got := string(f.Object(int64(n)).Data); got != "a string that holds 5 0 obj in it" {
		t.Errorf("object %d is %q", n, got)
	}
	if f.rec.scanned.Load() || !f.bounds.built.Load() {
		t.Errorf("an object that holds what reads as a header: scanned %v, the places of the table in order %v", f.rec.scanned.Load(), f.bounds.built.Load())
	}
	if ws := append(warned(f, saidShort), warned(f, saidLost)...); len(ws) != 0 {
		t.Errorf("said %v of an object that is closed", ws)
	}
}

// The scan can be given up: the function given to OpenStop is asked
// while the objects are looked at, and its error ends the reading.
func TestScanIsStopped(t *testing.T) {
	data := noXRef(unclosed(20000, "/XRef"))
	gaveUp := errors.New("given up")
	for _, after := range []int{0, 1, 5, 50} {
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
	// Asked often: once for every 64 objects of each pass at least.
	calls := 0
	if _, err := OpenStop(data, Limits{}, "", nil, func() error { calls++; return nil }); err != nil || calls < 20000/64 {
		t.Errorf("not given up: %v, asked %d times; want at least %d", err, calls, 20000/64)
	}
	// A file that needs no scan asks for each object that is read.
	calls = 0
	if _, err := OpenStop(doc(nil, "one").Bytes(), Limits{}, "", nil, func() error { calls++; return gaveUp }); err != gaveUp || calls != 1 {
		t.Errorf("a file with its cross-reference data: %v, asked %d times", err, calls)
	}
}

// An object of a file read by scanning that is not closed where the
// next object begins is read as far as there, and the file says so,
// with how many: what it had past that point, if it was meant to have
// any, is not in it.
func TestScannedObjectCutShortIsSaid(t *testing.T) {
	const said = "some objects have a string, an array or a dictionary that is not closed where the next object begins; they were read as far as there"
	for _, c := range []struct {
		name, tail string
		objects    int
	}{
		{"a string", "10 0 obj (never closed\n11 0 obj << /After 10 0 R >>\nendobj\n", 1},
		{"a hex string", "10 0 obj <0102\n11 0 obj << /After 10 0 R >>\nendobj\n", 1},
		{"an array and a dictionary", "10 0 obj [1 2\n11 0 obj << /After 10 0 R\n12 0 obj null\nendobj\n", 2},
		// The last object of the file ends with the file, as it does in a
		// file read by its cross-reference data.
		{"at the end of the file", "10 0 obj << /Closed true >>\nendobj\n11 0 obj (never closed", 0},
		{"closed, with no endobj", "10 0 obj << /Closed true >>11 0 obj [1 2]12 0 obj (closed)\n", 0},
	} {
		f, err := Open(noXRef(c.tail), Limits{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for num := int64(1); num <= 12; num++ {
			f.Object(num)
		}
		var got []string
		for _, w := range f.Warnings() {
			if strings.HasPrefix(w.Message, said) {
				if w.Code != gofastcore.WarnInputRepaired || w.Severity != gofastcore.SeverityInfo {
					t.Errorf("%s: said as %s (%s), want input.repaired (info)", c.name, w.Code, w.Severity)
				}
				got = append(got, strings.TrimPrefix(w.Message, said))
			}
		}
		want := []string(nil)
		if c.objects > 0 {
			want = []string{fmt.Sprintf(" (%d objects)", c.objects)}
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: said %q, want %q", c.name, got, want)
		}
	}
}
