// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// What opening a file by a scan parses, searches and looks at, all
// added, is at most scanWork times its size and one object more, by
// what the scan does and, past that, by its ending what it looks for
// (File.spent). It was said to be five times, of the bytes parsed
// alone, and two objects that each say they are a catalog, a
// cross-reference stream, an object stream and an encryption
// dictionary, around 20,000 others, were parsed 12.75 times over: each
// was parsed whole for each of the four. Reading every object once
// afterwards is four times more at most: each as far as the next
// header, those that close past it for twice the size of the file
// (pastTimes), and a search for the header after each past those kept.
//
// What is stated (SECURITY.md) is what follows from how the reading is
// made, eight times for reading every object once: each object as far
// as the next header when it is read, and once more when the objects
// are looked at in file order (closes); pastTimes for those looked at
// past the next header, and as much for reading those that close
// there; and a search for the next header past those kept, for the
// reading and for the look.
func TestScanWorkIsBounded(t *testing.T) {
	const words = "/Catalog /XRef /ObjStm /Standard"
	nested := func(nest, inner int) []byte {
		var b strings.Builder
		for i := range nest {
			fmt.Fprintf(&b, "%d 0 obj (%s ", 50000+i, words)
		}
		for i := range inner {
			fmt.Fprintf(&b, "%d 0 obj << /A %d >>\nendobj\n", 100+i, i)
		}
		b.WriteString(strings.Repeat(")", nest) + "\nendobj\n")
		return noXRef(b.String())
	}
	every := func(n int, body string, catalog bool) []byte {
		var b strings.Builder
		b.WriteString("50000 0 obj (" + words + "\n50001 0 obj (" + words + "\n")
		for i := range n {
			fmt.Fprintf(&b, "%d 0 obj %s\n", 100000+i, body)
		}
		b.WriteString("))\nendobj\n")
		if catalog {
			return noXRef(b.String())
		}
		return []byte("%PDF-1.7\n" + b.String())
	}
	for _, c := range []struct {
		name string
		data []byte
		nums [2]int // the objects read after the opening: from, and how many
	}{
		{"2 nested around 20,000", nested(2, 20000), [2]int{100, 20000}},
		{"40 nested around 20,000", nested(40, 20000), [2]int{100, 20000}},
		{"every object says it is all four", every(20000, words, true), [2]int{100000, 20000}},
		{"every object says so and opens a string", every(20000, "<< /Type "+words+" (", true), [2]int{100000, 20000}},
		{"more objects than headers are kept", every(120000, "/XRef", true), [2]int{100000, 120000}},
		{"all four, and no catalog", every(20000, words, false), [2]int{}},
		{"trailers that open strings", noXRef(strings.Repeat("trailer(", 30000)), [2]int{}},
	} {
		f := newFile(c.data, 0, DefaultLimits(), "", nil)
		err := f.rebuild()
		size, s := int64(len(c.data)), &f.rec.scan
		opened := s.work()
		t.Logf("%s: %d bytes; opening it %.2f times its size (%.2f parsed, %.2f searched, %.2f looked at), ended at its bound: %v; %v",
			c.name, size, float64(opened)/float64(size), float64(s.parsed.Load())/float64(size), float64(s.searched.Load())/float64(size), float64(s.looked.Load())/float64(size), f.rec.spent, err)
		if most := (scanWork + 1) * size; opened > most {
			t.Errorf("%s: opening a file of %d bytes parsed and searched %d; want at most %d times its size", c.name, size, opened, scanWork+1)
		}
		if err != nil {
			continue
		}
		for i := range c.nums[1] {
			f.Object(int64(c.nums[0] + i))
		}
		f.Object(50000)
		f.Object(50001)
		read := s.work() - opened
		t.Logf("%s: reading every object once, %.2f times its size more", c.name, float64(read)/float64(size))
		if most := readWork * size; read > most {
			t.Errorf("%s: reading every object once parsed and searched %d more in a file of %d; want at most %d times its size", c.name, read, size, readWork)
		}
	}
}

// readWork is how many times the size of a file reading each of its
// objects once may parse and search, once where its objects begin is
// known (TestScanWorkIsBounded).
const readWork = 2 + 2*pastTimes + 2

// A file whose cross-reference data is usable and wrong about an object
// is scanned for it (index): the two passes for the headers, a look at
// the beginning of each object for whether it says it is an object
// stream, and the parsing of those that do, each as far as the next
// header, or past it within what is looked at past the next header
// for the file. No more than that, for objects that each say they are
// one and are not closed.
func TestScanForAnObjectIsBounded(t *testing.T) {
	for _, body := range []string{
		"<< /Type /ObjStm /N 0 /First 0 /Length 0 >>\nstream\n\nendstream\nendobj\n",
		"<< /Type /ObjStm /N 1 /First 4 /Title (never closed\n",
		"(/ObjStm in a string that is never closed\n",
	} {
		var b bytes.Buffer
		var offs []int
		b.WriteString("%PDF-1.7\n")
		obj := func(s string) { offs = append(offs, b.Len()); b.WriteString(s) }
		obj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
		obj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
		obj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R >>\nendobj\n")
		obj("4 0 obj\n<< /Length 9 >>\nstream\nBT (4) ET\nendstream\nendobj\n")
		offs[3] += 3 // the table is wrong about the content of the page
		for i := range 20000 {
			fmt.Fprintf(&b, "%d 0 obj\n%s", 1000+i, body)
		}
		table := b.Len()
		b.WriteString("xref\n0 5\n0000000000 65535 f \n")
		for _, o := range offs {
			fmt.Fprintf(&b, "%010d 00000 n \n", o)
		}
		fmt.Fprintf(&b, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", table)
		data := b.Bytes()
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt || content(t, f, 0) != "BT (4) ET" || !f.rec.built.Load() {
			t.Fatalf("%.30q: read by scanning as a whole: %v; the scan for an object made: %v", body, rebuilt, f.rec.built.Load())
		}
		size, work := int64(len(data)), f.rec.scan.work()
		t.Logf("%.30q: %d bytes, and %.2f times its size parsed and searched", body, size, float64(work)/float64(size))
		if most := (2 + 1 + readWork) * size; work > most {
			t.Errorf("%.30q: the scan for an object parsed and searched %d in a file of %d; want at most %d times its size", body, work, size, 2+1+readWork)
		}
	}
}

// Past the bound the scan ends what it is looking for: the file is read
// by what was found until then, and says, as a warning, that objects
// of it may not have been found. The bound is lowered here to where a
// file reaches it.
func TestScanEndedAtItsBound(t *testing.T) {
	var b strings.Builder
	b.WriteString("50000 0 obj (/Catalog /XRef /ObjStm /Standard\n50001 0 obj (/Catalog /XRef /ObjStm /Standard\n")
	for i := range 20000 {
		fmt.Fprintf(&b, "%d 0 obj /Catalog /XRef /ObjStm /Standard\n", 100000+i)
	}
	b.WriteString("))\nendobj\n")
	// The objects of the page last: the catalog is looked for from the
	// end of the file.
	data := []byte("%PDF-1.7\n" + b.String() + strings.TrimPrefix(string(noXRef("")), "%PDF-1.7\n"))
	const said = "the scan of the file for its objects read more than"
	open := func() (*File, int64) {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if len(f.Pages()) != 1 || content(t, f, 0) != "BT /F1 12 Tf 72 720 Td (A file read by scanning) Tj ET" {
			t.Errorf("bound %d: the page is not read", scanWork)
		}
		return f, f.rec.scan.work()
	}
	f, whole := open()
	if ws := warned(f, said); len(ws) != 0 || f.rec.spent {
		t.Fatalf("at the bound of %d: %v; the test needs a file that stays within it", scanWork, ws)
	}
	defer func(was int64) { scanWork = was }(scanWork)
	scanWork = 9
	if whole <= scanWork*int64(len(data)) {
		t.Fatalf("the file is opened with %d bytes of work, within %d times its size: the test needs more", whole, scanWork)
	}
	var first string
	for round := range 3 {
		f, work := open()
		ws := warned(f, said)
		if len(ws) != 1 || ws[0].Code != gofastcore.WarnLimitExceeded || ws[0].Severity != gofastcore.SeverityError ||
			!strings.Contains(ws[0].Message, "9 times its size") || !strings.Contains(ws[0].Message, "objects of it may not have been found") {
			t.Fatalf("said %v; want one warning that the scan was ended at 9 times the size of the file", f.Warnings())
		}
		// With the count of the objects found that the look for object
		// streams did not reach: here, all of them but the first.
		if want := fmt.Sprintf("(%d of the %d objects found were not looked at for an object stream)", f.rec.unlooked, f.rec.found); f.rec.unlooked == 0 || f.rec.found < 20000 || !strings.HasSuffix(ws[0].Message, want) {
			t.Errorf("said %q; want it to end with how many objects found were not looked at, %q", ws[0].Message, want)
		}
		if most := (scanWork + 1) * int64(len(data)); work > most {
			t.Errorf("%d bytes of work for a file of %d; want at most %d times its size", work, len(data), scanWork+1)
		}
		// The same every time: the file is opened by one goroutine.
		if got := fmt.Sprint(f.Warnings(), f.Trailer(), work); round == 0 {
			first = got
		} else if got != first {
			t.Errorf("round %d: not what the first opening gave", round)
		}
	}
}
