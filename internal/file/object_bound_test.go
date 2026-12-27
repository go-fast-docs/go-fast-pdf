// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package file

import (
	"bytes"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-pdf/internal/syntax"
)

// byTable is a one-page file with a cross-reference table that names
// every object: those of the page, numbered 1 to 5, and bodies, each
// written after its header as it is, numbered from 10.
func byTable(bodies []string) []byte { return byTableLed(bodies, "") }

// byTableLed is byTable with lead written before the header of each of
// the bodies, where the table says the object is.
func byTableLed(bodies []string, lead string) []byte {
	var b bytes.Buffer
	offs := map[int]int{}
	obj := func(n int, s string) {
		offs[n] = b.Len()
		if n >= 10 {
			b.WriteString(lead)
		}
		fmt.Fprintf(&b, "%d 0 obj\n%s", n, s)
	}
	b.WriteString("%PDF-1.7\n")
	const content = "BT /F1 12 Tf 72 720 Td (A file read by its table) Tj ET"
	obj(1, "<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	obj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	obj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n")
	obj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream\nendobj\n", len(content), content))
	obj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")
	for i, body := range bodies {
		obj(10+i, body)
	}
	table := b.Len()
	size := 10 + len(bodies)
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", size)
	for n := 1; n < size; n++ {
		if off, ok := offs[n]; ok {
			fmt.Fprintf(&b, "%010d 00000 n \n", off)
		} else {
			b.WriteString("0000000000 65535 f \n")
		}
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", size, table)
	return b.Bytes()
}

// Objects that a sound cross-reference table leads to, and that each
// open a string and never close it, were each read to the end of the
// file: 8,000 of them in 534 KB took 1.3 s, their number times the
// size of the file. An object ends where the next that the table names
// begins: reading all of them parses the file once, and nothing scans
// it.
func TestUnclosedObjectsByTableCostTheSizeOfTheFile(t *testing.T) {
	for _, n := range []int{2000, 8000, 32000} {
		bodies := make([]string, n)
		for i := range bodies {
			bodies[i] = fmt.Sprintf("(object %d is a string that is never closed\n", 10+i)
		}
		data := byTable(bodies)
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt || content(t, f, 0) != "BT /F1 12 Tf 72 720 Td (A file read by its table) Tj ET" {
			t.Fatalf("%d objects: rebuilt %v; the test is of a file read by its table", n, rebuilt)
		}
		for i := range bodies {
			want := bodies[i][1:]
			if i == n-1 {
				// The last runs into the table, where no header follows.
				want = want + string(data[bytes.Index(data, []byte("xref\n")):])
			}
			if got := string(f.Object(int64(10 + i)).Data); got != want {
				t.Fatalf("%d objects: object %d is %.60q (%d bytes), want %.60q (%d bytes)", n, 10+i, got, len(got), want, len(want))
			}
		}
		// Each object as far as the next: the file once.
		if parsed := f.bounds.parsed.Load(); parsed > int64(len(data)) || f.rec.scan.work() != 0 || f.rec.scanned.Load() {
			t.Errorf("%d objects: a file of %d bytes, %d bytes parsed by the places of the table, %d for a scan; want the size of the file at most, and no scan", n, len(data), parsed, f.rec.scan.work())
		}
		// The first is named, with where it begins and where the table
		// puts the next object.
		first := fmt.Sprintf("(%d objects; the first, object 10 at byte %d, was read as far as byte %d)", n-1,
			bytes.Index(data, []byte("10 0 obj")), bytes.Index(data, []byte("11 0 obj")))
		short, lost := warned(f, saidTableShort), warned(f, saidLost)
		if len(short) != 1 || !strings.HasSuffix(short[0].Message, first) || len(lost) != 0 || len(warned(f, saidShort)) != 0 {
			t.Errorf("%d objects: said %v and %v; want %d objects not closed where the next begins, and nothing lost", n, short, lost, n-1)
		}
	}
}

// What an object is does not depend on which objects were read before
// it. The places that the table gives are put in order when an object
// is first found not closed, or holding what reads as a header; the
// objects read before that were read as they stand, and those after it
// by the next place of the table. The two ways give the same.
func TestObjectsByTableEndAtTheNext(t *testing.T) {
	long := strings.Repeat("0123456789abcde\n", longObject/16+10)
	bodies := []string{
		"<< /Sound true >>\nendobj\n",
		"(a string that holds 5 0 obj in it)\nendobj\n",
		"<< /Title (as written in 9 0 obj of the old file) /Author (Someone) >>\nendobj\n",
		"(never closed\n",
		"<< /After (the unclosed string) >>\nendobj\n",
		"[ 1 2 3\n",
		"(" + long + ")\nendobj\n",
		"<< /A (closed, and then what is no end of an object 7 0 obj text) >> junk\nendobj\n",
		"12",
		"<< /Last true >>\nendobj\n",
	}
	data := byTable(bodies)
	type result struct {
		values   []string
		warnings string
	}
	read := func(order []int) result {
		f, err := Open(data, Limits{})
		if err != nil {
			t.Fatal(err)
		}
		r := result{values: make([]string, len(bodies))}
		for _, i := range order {
			r.values[i] = fmt.Sprint(f.Object(int64(10 + i)))
		}
		for i := range bodies {
			// Again, whatever is kept.
			if got := fmt.Sprint(f.Object(int64(10 + i))); got != r.values[i] {
				t.Errorf("order %v: object %d read again is not what it was", order, 10+i)
			}
		}
		r.warnings = fmt.Sprint(f.Warnings())
		return r
	}
	inOrder := make([]int, len(bodies))
	for i := range inOrder {
		inOrder[i] = i
	}
	first := read(inOrder)
	rng := rand.New(rand.NewSource(3))
	for round := range 40 {
		order := rng.Perm(len(bodies))
		if got := read(order); fmt.Sprint(got.values) != fmt.Sprint(first.values) || got.warnings != first.warnings {
			for i := range bodies {
				if got.values[i] != first.values[i] {
					t.Errorf("round %d, order %v: object %d is %.80s, and %.80s read in file order", round, order, 10+i, got.values[i], first.values[i])
				}
			}
			if got.warnings != first.warnings {
				t.Errorf("round %d, order %v: said\n%s\nand in file order\n%s", round, order, got.warnings, first.warnings)
			}
		}
	}

	f, err := Open(data, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	text := func(i int, key string) string {
		v := f.Object(int64(10 + i))
		if key != "" {
			v = v.Get(key)
		}
		return string(v.Data)
	}
	// Sound objects, and objects that hold what reads as a header and
	// end as an object does, are what they were.
	if got := text(1, ""); got != "a string that holds 5 0 obj in it" {
		t.Errorf("object 11 is %q", got)
	}
	if got := text(2, "Title") + "|" + text(2, "Author"); got != "as written in 9 0 obj of the old file|Someone" {
		t.Errorf("object 12 is %q", got)
	}
	if got := text(6, ""); got != long {
		t.Errorf("object 16, longer than is read at first, has %d bytes; want %d", len(got), len(long))
	}
	if !f.Object(10).Has("Sound") || !f.Object(19).Has("Last") {
		t.Errorf("objects 10 and 19 are %v and %v", f.Object(10), f.Object(19))
	}
	// Objects that are not closed end where the next begins: they were
	// read on through the objects after them.
	if got := text(3, ""); got != "never closed\n" {
		t.Errorf("object 13 is %q", got)
	}
	if got := text(4, "After"); got != "the unclosed string" {
		t.Errorf("object 14 /After is %q", got)
	}
	if v := f.Object(15); v.Kind != syntax.Array || len(v.List) != 3 {
		t.Errorf("object 15 is %v", v)
	}
	// One that closes before the next object, and holds what reads as a
	// header, is whole: what reads as a header ends nothing.
	if got := text(7, "A"); got != "closed, and then what is no end of an object 7 0 obj text" {
		t.Errorf("object 17 /A is %q", got)
	}
	// The table puts object 19 inside the number that object 18 is
	// (1219 0 obj): no header stands alone there, and the number is
	// read as it is written, as it was before objects were bounded.
	if v, ok := f.Object(18).Integer(); !ok || v != 1219 {
		t.Errorf("object 18 is %v", f.Object(18))
	}
	if ws := warned(f, saidTableShort); len(ws) != 1 || !strings.Contains(ws[0].Message, "(2 objects; the first, object ") {
		t.Errorf("said %v; want 2 objects not closed where the next begins", ws)
	}
}

// The cross-reference data can lead to a comment or to white space
// before the header of an object, as some writers make it: the object
// is the one the parser reads there, and ends where the table puts the
// object after it, whatever the comment says.
func TestObjectsByTableAfterAComment(t *testing.T) {
	bodies := []string{
		"<< /Sound true >>\nendobj\n",
		"(never closed\n",
		"<< /Title (as written in 9 0 obj of the old file) >>\nendobj\n",
		"[ 1 2 3\n",
		"<< /Last true >>\nendobj\n",
	}
	for _, lead := range []string{"% a writer's note\n", "  \n", "% 77 0 obj in a comment\n"} {
		f, err := Open(byTableLed(bodies, lead), Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if rebuilt, _ := f.Rebuilt(); rebuilt {
			t.Fatalf("lead %q: the file is read by scanning", lead)
		}
		got := fmt.Sprintf("%v|%q|%q|%d|%v", f.Object(10).Has("Sound"), f.Object(11).Data, f.Object(12).Get("Title").Data, len(f.Object(13).List), f.Object(14).Has("Last"))
		if want := `true|"never closed\n"|"as written in 9 0 obj of the old file"|3|true`; got != want {
			t.Errorf("lead %q: the objects are %s, want %s", lead, got, want)
		}
		if ws := warned(f, "some objects could not be read where the cross-reference data says"); len(ws) != 0 {
			t.Errorf("lead %q: said %v of objects that are where the table says", lead, ws)
		}
		data := byTableLed(bodies, lead)
		first := fmt.Sprintf("(2 objects; the first, object 11 at byte %d, was read as far as byte %d)",
			bytes.Index(data, []byte(bodies[0]))+len(bodies[0]), bytes.Index(data, []byte(bodies[1]))+len(bodies[1]))
		if ws := warned(f, saidTableShort); len(ws) != 1 || !strings.HasSuffix(ws[0].Message, first) {
			t.Errorf("lead %q: said %v; want 2 objects not closed where the next begins, the first %s", lead, f.Warnings(), first)
		}
	}
}

// A file read by its table is not scanned for where its objects begin:
// the places of the table say it. The reader's function is asked once,
// for the object, and the object is kept.
func TestHeadsOfAFileByTableNotScanned(t *testing.T) {
	bodies := make([]string, 3000)
	for i := range bodies {
		bodies[i] = fmt.Sprintf("(object %d is a string that is never closed\n", 10+i)
	}
	f, err := Open(byTable(bodies), Limits{})
	if err != nil {
		t.Fatal(err)
	}
	v, calls := f.View(), 0
	v.StopBy(stopFunc(func() error { calls++; return nil }))
	if got := string(v.Object(500).Data); got != bodies[490][1:] || v.GaveUp() || calls != 1 {
		t.Errorf("the reader has %q, gave up: %v, asked %d times", got, v.GaveUp(), calls)
	}
	if f.objs[500].slot.Load() == nil || f.rec.built.Load() || f.rec.scanned.Load() {
		t.Errorf("kept: %v; scanned: %v, %v", f.objs[500].slot.Load() != nil, f.rec.built.Load(), f.rec.scanned.Load())
	}
}
